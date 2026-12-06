package room

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"wavelength/server/internal/score"
)

const (
	maxSeats           = 30
	maxNameRunes       = 24
	disconnectTimeout  = 8 * time.Second
	clueTimeout        = 2 * time.Minute
	maxClueRunes       = 80
	errAdminOnly       = "admin only"
	errNotInRoom       = "not in this room"
	errBadPhase        = "not allowed in this phase"
	errPaused          = "game is paused"
	errRoomFull        = "room is full"
	errNameTaken       = "name is already taken"
	errNameLength      = "name must be between 1 and 24 characters"
	errSeatMissing     = "seat not found"
	errAlreadySeated   = "already in a room"
	errNeedPlayers     = "at least 2 players are required"
	errEmptySet        = "question set is empty"
	errRoundRange      = "round count is out of range"
	errNoRoundsLeft    = "no rounds left"
	errQuestionsNeeded = "questions are required"
	errQuestionsEmpty  = "questions must not be empty"
	errLeftRequired    = "left is required"
	errRightRequired   = "right is required"
	errPsychicNeedle   = "psychic cannot set a needle"
	errPsychicLock     = "psychic cannot lock a guess"
	errLocked          = "guess is locked"
	errNeedleFirst     = "set a needle before locking"
	errAngleRequired   = "angle is required"
	errRoomClosed      = "room closed"
	errClueLength      = "clue must be between 1 and 80 characters"
	errCluePole        = "clue cannot be either pole"
	errNotPsychic      = "only the psychic can give the clue"
)

// Kind identifies a command applied by the room actor.
type Kind int

const (
	KindJoin Kind = iota + 1
	KindRejoin
	KindSetRoundCount
	KindSetTrial
	KindUpdateQuestions
	KindStart
	KindSetNeedle
	KindLock
	KindEndRound
	KindEndGame
	KindNext
	KindReturnLobby
	KindDisconnect
	KindTimeout
	KindClueTimeout
	KindSubmitClue
	KindSnapshot
)

// Command is a single mutation or read applied in order by the room actor.
type Command struct {
	Kind      Kind
	Conn      Conn
	Name      string
	SeatID    string
	Count     int
	Trial     bool
	Angle     *float64
	Questions []Question
	Text      string
	Admin     bool
	Gen       uint64
	resp      chan Result
}

// Result is the actor's reply. States is a snapshot taken after the command.
type Result struct {
	Err      error
	SeatID   string
	States   map[string]SeatState
	timerGen uint64
}

// Conn receives outbound frames. Send must not block the caller.
type Conn interface {
	Send([]byte)
}

type seat struct {
	id          string
	name        string
	admin       bool
	connected   bool
	total       int
	locked      bool
	angle       *float64
	roundPoints *int
	conn        Conn
}

// Room is an actor. Only its goroutine reads or writes game fields.
type Room struct {
	code           string
	phase          string
	paused         bool
	seats          []*seat
	psychicIdx     int
	questions      []Question
	questionIndex  int
	roundCount     int
	roundNumber    int
	roundCancelled bool
	trial          bool
	target         *float64
	clue           string
	clueDeadline   time.Time
	clueGen        uint64
	clueLimit      time.Duration
	timerGen       uint64
	timeout        time.Duration
	rng            func() float64

	cmds      chan Command
	quit      chan struct{}
	closeOnce sync.Once
}

func newRoom(code string, questions []Question) *Room {
	qs := make([]Question, len(questions))
	copy(qs, questions)
	if qs == nil {
		qs = []Question{}
	}
	roundCount := len(qs)
	return &Room{
		code:       code,
		phase:      PhaseLobby,
		questions:  qs,
		roundCount: roundCount,
		cmds:       make(chan Command, 64),
		quit:       make(chan struct{}),
	}
}

func (r *Room) start() {
	go r.loop()
}

// Close stops the actor. In-flight timers exit without applying.
func (r *Room) Close() {
	r.closeOnce.Do(func() {
		close(r.quit)
	})
}

// Submit runs cmd on the actor and waits for the snapshot.
func (r *Room) Submit(ctx context.Context, cmd Command) Result {
	resp := make(chan Result, 1)
	cmd.resp = resp
	select {
	case <-r.quit:
		return Result{Err: errors.New(errRoomClosed)}
	case <-ctx.Done():
		return Result{Err: ctx.Err()}
	case r.cmds <- cmd:
	}
	select {
	case <-r.quit:
		return Result{Err: errors.New(errRoomClosed)}
	case <-ctx.Done():
		return Result{Err: ctx.Err()}
	case res := <-resp:
		return res
	}
}

func (r *Room) loop() {
	for {
		select {
		case <-r.quit:
			return
		case cmd := <-r.cmds:
			err, broadcast := r.apply(cmd)
			states := r.states()
			if err == nil && broadcast {
				r.broadcast(states)
			}
			if cmd.resp != nil {
				seatID := ""
				if s := r.seatByConn(cmd.Conn); s != nil {
					seatID = s.id
				}
				cmd.resp <- Result{Err: err, SeatID: seatID, States: states, timerGen: r.timerGen}
			}
		}
	}
}

func (r *Room) apply(cmd Command) (error, bool) {
	switch cmd.Kind {
	case KindSnapshot:
		return nil, false
	case KindDisconnect:
		return r.applyDisconnect(cmd)
	case KindTimeout:
		return r.applyTimeout(cmd)
	case KindClueTimeout:
		return r.applyClueTimeout(cmd)
	default:
		err := r.applyClient(cmd)
		return err, err == nil
	}
}

func (r *Room) applyClient(cmd Command) error {
	switch cmd.Kind {
	case KindJoin:
		return r.applyJoin(cmd)
	case KindRejoin:
		return r.applyRejoin(cmd)
	case KindSetRoundCount:
		return r.applyRoundCount(cmd)
	case KindSetTrial:
		return r.applyTrial(cmd)
	case KindUpdateQuestions:
		return r.applyUpdateQuestions(cmd)
	case KindStart:
		return r.applyStart(cmd)
	case KindSubmitClue:
		return r.applySubmitClue(cmd)
	case KindSetNeedle:
		return r.applySetNeedle(cmd)
	case KindLock:
		return r.applyLock(cmd)
	case KindEndRound:
		return r.applyEnd(cmd)
	case KindEndGame:
		return r.applyEndGame(cmd)
	case KindNext:
		return r.applyNext(cmd)
	case KindReturnLobby:
		return r.applyReturn(cmd)
	default:
		return errors.New("unknown command")
	}
}

func (r *Room) applyJoin(cmd Command) error {
	name, err := normalizeName(cmd.Name)
	if err != nil {
		return err
	}
	if r.seatByConn(cmd.Conn) != nil {
		return errors.New(errAlreadySeated)
	}
	if len(r.seats) >= maxSeats {
		return errors.New(errRoomFull)
	}
	for _, s := range r.seats {
		if s.name == name {
			return errors.New(errNameTaken)
		}
	}
	r.seats = append(r.seats, &seat{
		id:        newID(),
		name:      name,
		admin:     cmd.Admin,
		connected: true,
		conn:      cmd.Conn,
	})
	return nil
}

func (r *Room) applyRejoin(cmd Command) error {
	if r.seatByConn(cmd.Conn) != nil {
		return errors.New(errAlreadySeated)
	}
	s := r.seatByID(cmd.SeatID)
	if s == nil {
		return errors.New(errSeatMissing)
	}
	if s.conn != nil && s.conn != cmd.Conn {
		s.conn.Send(ErrorFrame("connected elsewhere"))
	}
	s.conn = cmd.Conn
	s.connected = true
	if (r.phase == PhaseGuessing || r.phase == PhaseClue) && r.isPsychic(s) && r.paused {
		r.paused = false
		r.timerGen++
		if r.phase == PhaseClue {
			r.armClueTimer()
		}
	}
	r.maybeAutoEnd()
	return nil
}

func (r *Room) applyDisconnect(cmd Command) (error, bool) {
	s := r.seatByConn(cmd.Conn)
	if s == nil {
		return nil, false
	}
	s.conn = nil
	s.connected = false
	if (r.phase == PhaseGuessing || r.phase == PhaseClue) && r.isPsychic(s) {
		r.paused = true
		if r.phase == PhaseClue {
			r.clueGen++
			r.clueDeadline = time.Time{}
		}
		r.armTimer()
	}
	r.maybeAutoEnd()
	return nil, true
}

func (r *Room) applyTimeout(cmd Command) (error, bool) {
	if cmd.Gen != r.timerGen || !r.paused {
		return nil, false
	}
	if r.phase != PhaseGuessing && r.phase != PhaseClue {
		return nil, false
	}
	n := len(r.seats)
	next := -1
	for step := 1; step <= n; step++ {
		idx := (r.psychicIdx + step) % n
		if r.seats[idx].connected {
			next = idx
			break
		}
	}
	if next < 0 {
		return nil, false
	}
	r.psychicIdx = next
	r.clearNeedles()
	if r.phase == PhaseClue {
		r.openClue()
		return nil, true
	}
	r.paused = false
	return nil, true
}

func (r *Room) applyClueTimeout(cmd Command) (error, bool) {
	if cmd.Gen != r.clueGen || r.phase != PhaseClue || r.paused {
		return nil, false
	}
	r.openGuessing()
	return nil, true
}

func (r *Room) applyRoundCount(cmd Command) error {
	if _, err := r.requireAdmin(cmd.Conn); err != nil {
		return err
	}
	if r.phase != PhaseLobby {
		return errors.New(errBadPhase)
	}
	// Out of range is rejected. 1..len(questions) is accepted as-is.
	if cmd.Count < 1 || cmd.Count > len(r.questions) {
		return errors.New(errRoundRange)
	}
	r.roundCount = cmd.Count
	return nil
}

func (r *Room) applyTrial(cmd Command) error {
	if _, err := r.requireAdmin(cmd.Conn); err != nil {
		return err
	}
	if r.phase != PhaseLobby {
		return errors.New(errBadPhase)
	}
	r.trial = cmd.Trial
	return nil
}

func (r *Room) applyUpdateQuestions(cmd Command) error {
	if _, err := r.requireAdmin(cmd.Conn); err != nil {
		return err
	}
	if r.phase != PhaseLobby {
		return errors.New(errBadPhase)
	}
	qs, err := normalizeQuestions(cmd.Questions)
	if err != nil {
		return err
	}
	r.questions = qs
	if r.roundCount > len(qs) {
		r.roundCount = len(qs)
	}
	return nil
}

func (r *Room) applyStart(cmd Command) error {
	if _, err := r.requireAdmin(cmd.Conn); err != nil {
		return err
	}
	if r.phase != PhaseLobby {
		return errors.New(errBadPhase)
	}
	if len(r.seats) < 2 {
		return errors.New(errNeedPlayers)
	}
	if len(r.questions) == 0 {
		return errors.New(errEmptySet)
	}
	if r.roundCount < 1 || r.roundCount > len(r.questions) {
		return errors.New(errRoundRange)
	}
	r.questionIndex = 0
	r.roundNumber = 1
	r.roundCancelled = false
	r.psychicIdx = 0
	if r.trial {
		for i, s := range r.seats {
			if s.admin {
				r.psychicIdx = i
				break
			}
		}
	}
	r.clearNeedles()
	for _, s := range r.seats {
		s.total = 0
	}
	r.target = r.rollTarget()
	r.timerGen++
	r.openClue()
	return nil
}

func (r *Room) applySubmitClue(cmd Command) error {
	s := r.seatByConn(cmd.Conn)
	if s == nil {
		return errors.New(errNotInRoom)
	}
	if r.phase != PhaseClue {
		return errors.New(errBadPhase)
	}
	if !r.isPsychic(s) {
		return errors.New(errNotPsychic)
	}
	if r.paused {
		return errors.New(errPaused)
	}
	text, err := normalizeClue(cmd.Text, r.currentQuestion())
	if err != nil {
		return err
	}
	r.clue = text
	r.openGuessing()
	return nil
}

func (r *Room) applySetNeedle(cmd Command) error {
	s := r.seatByConn(cmd.Conn)
	if s == nil {
		return errors.New(errNotInRoom)
	}
	if r.phase != PhaseGuessing {
		return errors.New(errBadPhase)
	}
	if r.isPsychic(s) {
		return errors.New(errPsychicNeedle)
	}
	if r.paused {
		return errors.New(errPaused)
	}
	if s.locked {
		return errors.New(errLocked)
	}
	if cmd.Angle == nil || math.IsNaN(*cmd.Angle) || math.IsInf(*cmd.Angle, 0) {
		return errors.New(errAngleRequired)
	}
	v := clamp01(*cmd.Angle)
	s.angle = &v
	return nil
}

func (r *Room) applyLock(cmd Command) error {
	s := r.seatByConn(cmd.Conn)
	if s == nil {
		return errors.New(errNotInRoom)
	}
	if r.phase != PhaseGuessing {
		return errors.New(errBadPhase)
	}
	if r.isPsychic(s) {
		return errors.New(errPsychicLock)
	}
	if s.locked {
		return nil
	}
	if r.paused {
		return errors.New(errPaused)
	}
	if s.angle == nil {
		return errors.New(errNeedleFirst)
	}
	s.locked = true
	r.maybeAutoEnd()
	return nil
}

func (r *Room) applyEnd(cmd Command) error {
	if _, err := r.requireAdmin(cmd.Conn); err != nil {
		return err
	}
	if r.phase != PhaseClue && r.phase != PhaseGuessing {
		return errors.New(errBadPhase)
	}
	r.scoreRound()
	return nil
}

func (r *Room) applyEndGame(cmd Command) error {
	if _, err := r.requireAdmin(cmd.Conn); err != nil {
		return err
	}
	if r.phase != PhaseClue && r.phase != PhaseGuessing && r.phase != PhaseReveal {
		return errors.New(errBadPhase)
	}
	if r.phase == PhaseClue || r.phase == PhaseGuessing {
		r.roundCancelled = true
		r.clearNeedles()
		r.target = nil
		r.clue = ""
	}
	r.phase = PhaseFinished
	r.paused = false
	r.timerGen++
	r.clueGen++
	r.clueDeadline = time.Time{}
	return nil
}

func (r *Room) applyNext(cmd Command) error {
	if _, err := r.requireAdmin(cmd.Conn); err != nil {
		return err
	}
	if r.phase == PhaseFinished || (r.phase == PhaseReveal && r.roundNumber >= r.roundCount) {
		return errors.New(errNoRoundsLeft)
	}
	if r.phase != PhaseReveal {
		return errors.New(errBadPhase)
	}
	r.questionIndex++
	r.roundNumber++
	if len(r.seats) > 0 {
		r.psychicIdx = (r.psychicIdx + 1) % len(r.seats)
	}
	r.clearNeedles()
	r.target = r.rollTarget()
	r.timerGen++
	r.openClue()
	return nil
}

func (r *Room) applyReturn(cmd Command) error {
	if _, err := r.requireAdmin(cmd.Conn); err != nil {
		return err
	}
	if r.phase != PhaseReveal && r.phase != PhaseFinished {
		return errors.New(errBadPhase)
	}
	r.phase = PhaseLobby
	r.paused = false
	r.timerGen++
	r.clueGen++
	r.clue = ""
	r.clueDeadline = time.Time{}
	r.roundNumber = 0
	r.roundCancelled = false
	r.questionIndex = 0
	r.psychicIdx = 0
	r.target = nil
	for _, s := range r.seats {
		s.total = 0
		s.locked = false
		s.angle = nil
		s.roundPoints = nil
	}
	return nil
}

func (r *Room) maybeAutoEnd() {
	if r.phase != PhaseGuessing || r.paused {
		return
	}
	connected := 0
	for i, s := range r.seats {
		if i == r.psychicIdx || !s.connected {
			continue
		}
		connected++
		if !s.locked {
			return
		}
	}
	if connected < 1 {
		return
	}
	r.scoreRound()
}

func (r *Room) scoreRound() {
	for i, s := range r.seats {
		if i == r.psychicIdx {
			s.roundPoints = nil
			continue
		}
		pts := 0
		if s.locked && s.angle != nil && r.target != nil {
			pts = score.Score(*s.angle, *r.target)
		}
		p := pts
		s.roundPoints = &p
		if !(r.trial && r.roundNumber == 1) {
			s.total += pts
		}
	}
	r.paused = false
	r.timerGen++
	r.clueGen++
	r.clueDeadline = time.Time{}
	if r.roundNumber >= r.roundCount {
		r.phase = PhaseFinished
	} else {
		r.phase = PhaseReveal
	}
}

func (r *Room) clearNeedles() {
	for _, s := range r.seats {
		s.locked = false
		s.angle = nil
		s.roundPoints = nil
	}
}

func (r *Room) armTimer() {
	r.timerGen++
	gen := r.timerGen
	d := r.timeout
	if d <= 0 {
		d = disconnectTimeout
	}
	time.AfterFunc(d, func() {
		select {
		case <-r.quit:
		case r.cmds <- Command{Kind: KindTimeout, Gen: gen}:
		}
	})
}

func (r *Room) openClue() {
	r.phase = PhaseClue
	r.clue = ""
	r.paused = false
	r.armClueTimer()
}

func (r *Room) openGuessing() {
	r.phase = PhaseGuessing
	r.clueGen++
	r.clueDeadline = time.Time{}
	r.paused = false
}

func (r *Room) armClueTimer() {
	r.clueGen++
	gen := r.clueGen
	d := r.clueDelay()
	r.clueDeadline = time.Now().Add(d)
	time.AfterFunc(d, func() {
		select {
		case <-r.quit:
		case r.cmds <- Command{Kind: KindClueTimeout, Gen: gen}:
		}
	})
}

func (r *Room) clueDelay() time.Duration {
	if r.clueLimit > 0 {
		return r.clueLimit
	}
	return clueTimeout
}

func (r *Room) currentQuestion() *Question {
	if r.questionIndex < 0 || r.questionIndex >= len(r.questions) {
		return nil
	}
	q := r.questions[r.questionIndex]
	return &q
}

func (r *Room) publicClue() *string {
	if r.phase == PhaseLobby || r.phase == PhaseClue {
		return nil
	}
	s := r.clue
	return &s
}

func (r *Room) publicDeadline() *int64 {
	if r.phase != PhaseClue || r.paused || r.clueDeadline.IsZero() {
		return nil
	}
	ms := r.clueDeadline.UnixMilli()
	return &ms
}

func normalizeClue(text string, question *Question) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > maxClueRunes {
		return "", errors.New(errClueLength)
	}
	if question != nil {
		if strings.EqualFold(text, question.Left) || strings.EqualFold(text, question.Right) {
			return "", errors.New(errCluePole)
		}
	}
	return text, nil
}

func (r *Room) rollTarget() *float64 {
	v := randomUnit()
	if r.rng != nil {
		v = r.rng()
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0.5
	}
	v = clamp01(v)
	return &v
}

func (r *Room) isPsychic(s *seat) bool {
	if r.phase == PhaseLobby || s == nil || len(r.seats) == 0 {
		return false
	}
	if r.psychicIdx < 0 || r.psychicIdx >= len(r.seats) {
		return false
	}
	return r.seats[r.psychicIdx] == s
}

func (r *Room) requireAdmin(c Conn) (*seat, error) {
	s := r.seatByConn(c)
	if s == nil {
		return nil, errors.New(errNotInRoom)
	}
	if !s.admin {
		return nil, errors.New(errAdminOnly)
	}
	return s, nil
}

func (r *Room) seatByConn(c Conn) *seat {
	if c == nil {
		return nil
	}
	for _, s := range r.seats {
		if s.conn == c {
			return s
		}
	}
	return nil
}

func (r *Room) seatByID(id string) *seat {
	for _, s := range r.seats {
		if s.id == id {
			return s
		}
	}
	return nil
}

func (r *Room) states() map[string]SeatState {
	out := make(map[string]SeatState, len(r.seats))
	for _, s := range r.seats {
		view, private := r.viewFor(s)
		out[s.id] = SeatState{View: view, Private: private}
	}
	return out
}

func (r *Room) viewFor(s *seat) (View, *Private) {
	psychic := r.isPsychic(s)
	you := You{
		SeatID:    s.id,
		Name:      s.name,
		IsAdmin:   s.admin,
		IsPsychic: psychic,
		Total:     s.total,
	}
	if psychic {
		you.Locked = false
		you.Angle = nil
		you.RoundPoints = nil
	} else {
		you.Locked = s.locked
		you.Angle = cloneFloat(s.angle)
		you.RoundPoints = cloneInt(s.roundPoints)
	}

	players := make([]Player, 0, len(r.seats))
	for _, p := range r.seats {
		locked := p.locked
		var points *int
		if r.isPsychic(p) {
			locked = false
		} else {
			points = cloneInt(p.roundPoints)
		}
		players = append(players, Player{
			SeatID:      p.id,
			Name:        p.name,
			IsAdmin:     p.admin,
			Connected:   p.connected,
			Total:       p.total,
			Locked:      locked,
			RoundPoints: points,
		})
	}

	var psychicID, psychicName *string
	var question *Question
	if r.phase != PhaseLobby && r.psychicIdx >= 0 && r.psychicIdx < len(r.seats) {
		p := r.seats[r.psychicIdx]
		id := p.id
		name := p.name
		psychicID = &id
		psychicName = &name
	}
	if r.phase != PhaseLobby && r.questionIndex >= 0 && r.questionIndex < len(r.questions) {
		q := r.questions[r.questionIndex]
		question = &q
	}

	var target *float64
	var needles []Needle
	if (r.phase == PhaseReveal || r.phase == PhaseFinished) && !r.roundCancelled {
		target = cloneFloat(r.target)
		needles = r.needles()
	}

	var private *Private
	if (r.phase == PhaseGuessing || r.phase == PhaseClue) && psychic && r.target != nil {
		private = &Private{Target: *r.target}
	}

	qs := []Question{}
	if s.admin {
		qs = make([]Question, len(r.questions))
		copy(qs, r.questions)
	}
	return View{
		Code:           r.code,
		Phase:          r.phase,
		Paused:         r.paused,
		You:            you,
		Players:        players,
		PsychicSeatID:  psychicID,
		PsychicName:    psychicName,
		Question:       question,
		QuestionIndex:  r.questionIndex,
		RoundCount:     r.roundCount,
		RoundNumber:    r.roundNumber,
		RoundCancelled: r.roundCancelled,
		Trial:          r.trial,
		Questions:      qs,
		Target:         target,
		Needles:        needles,
		Clue:           r.publicClue(),
		ClueDeadline:   r.publicDeadline(),
	}, private
}

func (r *Room) needles() []Needle {
	out := make([]Needle, 0, len(r.seats))
	for i, s := range r.seats {
		if i == r.psychicIdx {
			continue
		}
		pts := 0
		if s.roundPoints != nil {
			pts = *s.roundPoints
		}
		out = append(out, Needle{
			SeatID: s.id,
			Name:   s.name,
			Angle:  cloneFloat(s.angle),
			Points: pts,
			Locked: s.locked,
		})
	}
	return out
}

func (r *Room) broadcast(states map[string]SeatState) {
	for _, s := range r.seats {
		if s.conn == nil {
			continue
		}
		st, ok := states[s.id]
		if !ok {
			continue
		}
		s.conn.Send(StateFrame(st.View, st.Private))
	}
}

func normalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	if n < 1 || n > maxNameRunes {
		return "", errors.New(errNameLength)
	}
	return name, nil
}

func normalizeQuestions(in []Question) ([]Question, error) {
	if in == nil {
		return nil, errors.New(errQuestionsNeeded)
	}
	if len(in) == 0 {
		return nil, errors.New(errQuestionsEmpty)
	}
	out := make([]Question, len(in))
	for i, q := range in {
		left := strings.TrimSpace(q.Left)
		right := strings.TrimSpace(q.Right)
		if left == "" {
			return nil, errors.New(errLeftRequired)
		}
		if right == "" {
			return nil, errors.New(errRightRequired)
		}
		out[i] = Question{Left: left, Right: right}
	}
	return out, nil
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func cloneFloat(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneInt(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func randomUnit() float64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0.5
	}
	return float64(binary.BigEndian.Uint64(b[:])) / float64(math.MaxUint64)
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand: " + err.Error())
	}
	return hex.EncodeToString(b[:])
}

// StateFrame is the JSON text sent to one socket.
func StateFrame(view View, private *Private) []byte {
	b, err := json.Marshal(struct {
		Type    string   `json:"type"`
		View    View     `json:"view"`
		Private *Private `json:"private"`
	}{Type: "state", View: view, Private: private})
	if err != nil {
		return ErrorFrame("internal error")
	}
	return b
}

// ErrorFrame is the JSON text for a rejected command.
func ErrorFrame(message string) []byte {
	b, err := json.Marshal(struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}{Type: "error", Message: message})
	if err != nil {
		return []byte(`{"type":"error","message":"internal error"}`)
	}
	return b
}
