package room

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

type nopConn struct{ id int }

func (n *nopConn) Send([]byte) {}

func newTestRoom(t *testing.T, qs []Question, rng func() float64) *Room {
	t.Helper()
	r := newRoom("ABCD", qs)
	r.rng = rng
	r.start()
	t.Cleanup(r.Close)
	return r
}

func submit(t *testing.T, r *Room, cmd Command) Result {
	t.Helper()
	res := r.Submit(context.Background(), cmd)
	if res.Err != nil {
		t.Fatalf("%v: %v", cmd.Kind, res.Err)
	}
	return res
}

func giveClue(t *testing.T, r *Room, conn Conn) Result {
	t.Helper()
	return submit(t, r, Command{Kind: KindSubmitClue, Conn: conn, Text: "Coffee"})
}

func viewOf(t *testing.T, res Result, seatID string) SeatState {
	t.Helper()
	st, ok := res.States[seatID]
	if !ok {
		t.Fatalf("missing state for %s", seatID)
	}
	return st
}

func assertHidden(t *testing.T, view View) {
	t.Helper()
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	var probe struct {
		Players []map[string]json.RawMessage `json:"players"`
		Needles json.RawMessage              `json:"needles"`
		Target  json.RawMessage              `json:"target"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatal(err)
	}
	if string(probe.Target) != "null" {
		t.Fatalf("public target = %s", probe.Target)
	}
	if string(probe.Needles) != "null" {
		t.Fatalf("needles = %s", probe.Needles)
	}
	for _, p := range probe.Players {
		if _, ok := p["angle"]; ok {
			t.Fatalf("player angle leaked: %s", raw)
		}
	}
}

func TestRoundHidesTargetUntilEveryoneLocks(t *testing.T) {
	qs := []Question{{Left: "Hot", Right: "Cold"}, {Left: "Quiet", Right: "Loud"}}
	r := newTestRoom(t, qs, func() float64 { return 0 })
	ada := &nopConn{id: 1}
	bea := &nopConn{id: 2}
	cam := &nopConn{id: 3}
	adaID := submit(t, r, Command{Kind: KindJoin, Conn: ada, Name: " Ada ", Admin: true}).SeatID
	beaID := submit(t, r, Command{Kind: KindJoin, Conn: bea, Name: "Bea"}).SeatID
	camID := submit(t, r, Command{Kind: KindJoin, Conn: cam, Name: "Cam"}).SeatID

	started := submit(t, r, Command{Kind: KindStart, Conn: ada})
	psychic := viewOf(t, started, adaID)
	if psychic.Private == nil || psychic.Private.Target != 0 {
		t.Fatalf("psychic private = %+v", psychic.Private)
	}
	if psychic.View.You.IsPsychic != true || psychic.View.Target != nil {
		t.Fatalf("psychic public = %+v", psychic.View)
	}
	assertHidden(t, psychic.View)
	for _, id := range []string{beaID, camID} {
		st := viewOf(t, started, id)
		if st.Private != nil {
			t.Fatal("guesser received the target")
		}
		if st.View.You.IsPsychic {
			t.Fatal("guesser marked psychic")
		}
		assertHidden(t, st.View)
	}

	giveClue(t, r, ada)
	beaAngle := 0.04
	camAngle := 0.18
	set := submit(t, r, Command{Kind: KindSetNeedle, Conn: bea, Angle: &beaAngle})
	set = submit(t, r, Command{Kind: KindSetNeedle, Conn: cam, Angle: &camAngle})
	if viewOf(t, set, beaID).View.You.Angle == nil || *viewOf(t, set, beaID).View.You.Angle != 0.04 {
		t.Fatal("guesser cannot see their own needle")
	}
	if viewOf(t, set, adaID).View.You.Angle != nil {
		t.Fatal("psychic has a needle")
	}
	assertHidden(t, viewOf(t, set, adaID).View)
	assertHidden(t, viewOf(t, set, camID).View)
	if viewOf(t, set, camID).View.You.Angle == nil || *viewOf(t, set, camID).View.You.Angle != 0.18 {
		t.Fatal("second guesser lost their needle")
	}

	partial := submit(t, r, Command{Kind: KindLock, Conn: bea})
	if partial.States[beaID].View.Phase != PhaseGuessing {
		t.Fatalf("phase after one lock = %s", partial.States[beaID].View.Phase)
	}
	// Second lock from the same guesser is a success and does not end the round.
	again := submit(t, r, Command{Kind: KindLock, Conn: bea})
	if again.States[beaID].View.Phase != PhaseGuessing {
		t.Fatal("duplicate lock changed the phase")
	}
	if res := r.Submit(context.Background(), Command{Kind: KindSetNeedle, Conn: bea, Angle: &beaAngle}); res.Err == nil || !strings.Contains(res.Err.Error(), "locked") {
		t.Fatalf("set_needle after lock: %v", res.Err)
	}

	revealed := submit(t, r, Command{Kind: KindLock, Conn: cam})
	for _, id := range []string{adaID, beaID, camID} {
		st := viewOf(t, revealed, id)
		if st.View.Phase != PhaseReveal {
			t.Fatalf("%s phase = %s", id, st.View.Phase)
		}
		if st.Private != nil {
			t.Fatal("private target leaked after reveal")
		}
		if st.View.Target == nil || *st.View.Target != 0 {
			t.Fatalf("public target = %v", st.View.Target)
		}
		if st.View.Needles == nil || len(st.View.Needles) != 2 {
			t.Fatalf("needles = %+v", st.View.Needles)
		}
	}
	if viewOf(t, revealed, beaID).View.You.Total != 4 || viewOf(t, revealed, camID).View.You.Total != 2 {
		t.Fatalf("totals bea=%d cam=%d", viewOf(t, revealed, beaID).View.You.Total, viewOf(t, revealed, camID).View.You.Total)
	}
	if viewOf(t, revealed, adaID).View.You.Total != 0 || viewOf(t, revealed, adaID).View.You.RoundPoints != nil {
		t.Fatal("psychic was scored")
	}
	if viewOf(t, revealed, beaID).View.You.RoundPoints == nil || *viewOf(t, revealed, beaID).View.You.RoundPoints != 4 {
		t.Fatal("bea round points missing")
	}

	if res := r.Submit(context.Background(), Command{Kind: KindNext, Conn: bea}); res.Err == nil {
		t.Fatal("non-admin next_round succeeded")
	}
	next := submit(t, r, Command{Kind: KindNext, Conn: ada})
	if next.States[beaID].View.Phase != PhaseClue || next.States[beaID].View.RoundNumber != 2 {
		t.Fatalf("next round = %+v", next.States[beaID].View)
	}
	if next.States[beaID].View.Question == nil || next.States[beaID].View.Question.Left != "Quiet" {
		t.Fatalf("question = %+v", next.States[beaID].View.Question)
	}
	if !next.States[beaID].View.You.IsPsychic || next.States[beaID].Private == nil {
		t.Fatal("rotation did not make Bea the psychic")
	}
	if next.States[adaID].Private != nil || next.States[adaID].View.You.Angle != nil {
		t.Fatal("previous psychic still has a private target or a needle")
	}
	assertHidden(t, next.States[adaID].View)

	giveClue(t, r, bea)
	finished := submit(t, r, Command{Kind: KindEndRound, Conn: ada})
	if finished.States[adaID].View.Phase != PhaseFinished {
		t.Fatalf("phase = %s", finished.States[adaID].View.Phase)
	}
	if res := r.Submit(context.Background(), Command{Kind: KindNext, Conn: ada}); res.Err == nil {
		t.Fatal("next_round after the last round succeeded")
	}
	back := submit(t, r, Command{Kind: KindReturnLobby, Conn: ada})
	lobby := viewOf(t, back, adaID).View
	if lobby.Phase != PhaseLobby || lobby.RoundNumber != 0 || lobby.You.Total != 0 {
		t.Fatalf("lobby = %+v", lobby)
	}
	if len(lobby.Questions) != 2 || lobby.Questions[0].Left != "Hot" || lobby.Players[0].Total != 0 {
		t.Fatalf("snapshot/scores not kept clean: %+v", lobby)
	}
	if lobby.Target != nil || lobby.Question != nil || lobby.PsychicSeatID != nil {
		t.Fatal("lobby still exposes the round")
	}
}

func TestQuestionsHiddenFromGuests(t *testing.T) {
	r := newTestRoom(t, []Question{{Left: "Hot", Right: "Cold"}, {Left: "Quiet", Right: "Loud"}}, func() float64 { return 0.5 })
	ada := &nopConn{id: 1}
	bea := &nopConn{id: 2}
	adaID := submit(t, r, Command{Kind: KindJoin, Conn: ada, Name: "Ada", Admin: true}).SeatID
	joined := submit(t, r, Command{Kind: KindJoin, Conn: bea, Name: "Bea"})
	host := viewOf(t, joined, adaID).View
	guest := viewOf(t, joined, joined.SeatID).View
	if len(host.Questions) != 2 || host.Questions[0].Left != "Hot" {
		t.Fatalf("host questions = %+v", host.Questions)
	}
	if len(guest.Questions) != 0 {
		t.Fatalf("guest questions = %+v", guest.Questions)
	}

	started := submit(t, r, Command{Kind: KindStart, Conn: ada})
	psychic := viewOf(t, started, adaID).View
	if psychic.ClueDeadline == nil {
		t.Fatal("clue clock missing")
	}
	left := time.Until(time.UnixMilli(*psychic.ClueDeadline))
	if left < 90*time.Second || left > 2*time.Minute+time.Second {
		t.Fatalf("clue window = %s", left)
	}
	playing := viewOf(t, started, joined.SeatID).View
	if len(playing.Questions) != 0 {
		t.Fatalf("guest question list = %+v", playing.Questions)
	}
	if playing.Question == nil || playing.Question.Left != "Hot" {
		t.Fatalf("current spectrum = %+v", playing.Question)
	}
}

func TestTrialRoundUsesHostAndDoesNotScore(t *testing.T) {
	r := newTestRoom(t, []Question{{Left: "Hot", Right: "Cold"}, {Left: "Quiet", Right: "Loud"}}, func() float64 { return 0.5 })
	bea := &nopConn{id: 1}
	ada := &nopConn{id: 2}
	beaID := submit(t, r, Command{Kind: KindJoin, Conn: bea, Name: "Bea"}).SeatID
	adaID := submit(t, r, Command{Kind: KindJoin, Conn: ada, Name: "Ada", Admin: true}).SeatID
	if res := r.Submit(context.Background(), Command{Kind: KindSetTrial, Conn: bea, Trial: true}); res.Err == nil {
		t.Fatal("guest enabled the trial")
	}
	enabled := submit(t, r, Command{Kind: KindSetTrial, Conn: ada, Trial: true})
	if !enabled.States[adaID].View.Trial || !enabled.States[beaID].View.Trial {
		t.Fatal("trial setting was not shared")
	}

	started := submit(t, r, Command{Kind: KindStart, Conn: ada})
	if !started.States[adaID].View.You.IsPsychic || started.States[beaID].View.You.IsPsychic {
		t.Fatal("trial did not make the host the psychic")
	}
	if res := r.Submit(context.Background(), Command{Kind: KindSetTrial, Conn: ada, Trial: false}); res.Err == nil {
		t.Fatal("trial changed after the game started")
	}
	giveClue(t, r, ada)
	angle := 0.5
	submit(t, r, Command{Kind: KindSetNeedle, Conn: bea, Angle: &angle})
	revealed := submit(t, r, Command{Kind: KindLock, Conn: bea})
	if revealed.States[beaID].View.Phase != PhaseReveal {
		t.Fatalf("phase = %s", revealed.States[beaID].View.Phase)
	}
	if got := revealed.States[beaID].View.You; got.Total != 0 || got.RoundPoints == nil || *got.RoundPoints != 4 {
		t.Fatalf("trial score = %+v", got)
	}

	next := submit(t, r, Command{Kind: KindNext, Conn: ada})
	if next.States[beaID].View.RoundNumber != 2 || !next.States[beaID].View.You.IsPsychic {
		t.Fatalf("round after trial = %+v", next.States[beaID].View)
	}
	giveClue(t, r, bea)
	submit(t, r, Command{Kind: KindSetNeedle, Conn: ada, Angle: &angle})
	scored := submit(t, r, Command{Kind: KindLock, Conn: ada})
	if scored.States[adaID].View.You.Total != 4 || scored.States[beaID].View.You.Total != 0 {
		t.Fatalf("scored totals ada=%d bea=%d", scored.States[adaID].View.You.Total, scored.States[beaID].View.You.Total)
	}
}

func TestNonAdminEndRoundRejected(t *testing.T) {
	r := newTestRoom(t, []Question{{Left: "Hot", Right: "Cold"}, {Left: "A", Right: "B"}}, func() float64 { return 0 })
	ada := &nopConn{id: 1}
	bea := &nopConn{id: 2}
	adaID := submit(t, r, Command{Kind: KindJoin, Conn: ada, Name: "Ada", Admin: true}).SeatID
	beaID := submit(t, r, Command{Kind: KindJoin, Conn: bea, Name: "Bea"}).SeatID
	submit(t, r, Command{Kind: KindStart, Conn: ada})
	giveClue(t, r, ada)
	angle := 0.0
	submit(t, r, Command{Kind: KindSetNeedle, Conn: bea, Angle: &angle})

	res := r.Submit(context.Background(), Command{Kind: KindEndRound, Conn: bea})
	if res.Err == nil || !strings.Contains(res.Err.Error(), "admin") {
		t.Fatalf("end_round error = %v", res.Err)
	}
	if viewOf(t, res, adaID).View.Phase != PhaseGuessing {
		t.Fatal("rejected end_round changed the phase")
	}

	ended := submit(t, r, Command{Kind: KindEndRound, Conn: ada})
	st := viewOf(t, ended, beaID)
	if st.View.Phase != PhaseReveal {
		t.Fatalf("phase = %s", st.View.Phase)
	}
	if st.View.Target == nil || *st.View.Target != 0 {
		t.Fatal("public target missing")
	}
	if st.View.You.Total != 0 || st.View.You.RoundPoints == nil || *st.View.You.RoundPoints != 0 {
		t.Fatalf("unlocked guess scored %+v", st.View.You)
	}
}

func TestEndRoundDuringClue(t *testing.T) {
	r := newRoom("ABCD", []Question{{Left: "Hot", Right: "Cold"}, {Left: "A", Right: "B"}})
	r.clueLimit = 20 * time.Millisecond
	r.rng = func() float64 { return 0.5 }
	r.start()
	t.Cleanup(r.Close)
	admin := &nopConn{id: 1}
	guest := &nopConn{id: 2}
	adminID := submit(t, r, Command{Kind: KindJoin, Conn: admin, Name: "Ada", Admin: true}).SeatID
	guestID := submit(t, r, Command{Kind: KindJoin, Conn: guest, Name: "Bea"}).SeatID
	submit(t, r, Command{Kind: KindStart, Conn: admin})
	if res := r.Submit(context.Background(), Command{Kind: KindEndRound, Conn: guest}); res.Err == nil {
		t.Fatal("guest ended the round")
	}
	ended := submit(t, r, Command{Kind: KindEndRound, Conn: admin})
	for _, id := range []string{adminID, guestID} {
		view := viewOf(t, ended, id).View
		if view.Phase != PhaseReveal || view.Target == nil || view.ClueDeadline != nil || view.RoundCancelled {
			t.Fatalf("end during clue: %+v", view)
		}
	}
	if got := ended.States[guestID].View.You; got.Total != 0 || got.RoundPoints == nil || *got.RoundPoints != 0 {
		t.Fatalf("unplayed round awarded points: %+v", got)
	}
	time.Sleep(50 * time.Millisecond)
	if view := submit(t, r, Command{Kind: KindSnapshot}).States[guestID].View; view.Phase != PhaseReveal {
		t.Fatalf("stale clue timeout changed phase: %s", view.Phase)
	}
}

func TestEndGameDiscardsUnfinishedRoundAndKeepsScores(t *testing.T) {
	r := newTestRoom(t, []Question{{Left: "Hot", Right: "Cold"}, {Left: "A", Right: "B"}}, func() float64 { return 0.5 })
	admin, bea, cam := &nopConn{id: 1}, &nopConn{id: 2}, &nopConn{id: 3}
	adminID := submit(t, r, Command{Kind: KindJoin, Conn: admin, Name: "Ada", Admin: true}).SeatID
	beaID := submit(t, r, Command{Kind: KindJoin, Conn: bea, Name: "Bea"}).SeatID
	camID := submit(t, r, Command{Kind: KindJoin, Conn: cam, Name: "Cam"}).SeatID
	submit(t, r, Command{Kind: KindStart, Conn: admin})
	giveClue(t, r, admin)
	angle := 0.5
	submit(t, r, Command{Kind: KindSetNeedle, Conn: bea, Angle: &angle})
	submit(t, r, Command{Kind: KindLock, Conn: bea})
	submit(t, r, Command{Kind: KindEndRound, Conn: admin})
	submit(t, r, Command{Kind: KindNext, Conn: admin})
	giveClue(t, r, bea)
	submit(t, r, Command{Kind: KindSetNeedle, Conn: cam, Angle: &angle})
	submit(t, r, Command{Kind: KindLock, Conn: cam})
	if res := r.Submit(context.Background(), Command{Kind: KindEndGame, Conn: bea}); res.Err == nil {
		t.Fatal("guest ended the game")
	}
	ended := submit(t, r, Command{Kind: KindEndGame, Conn: admin})
	for _, id := range []string{adminID, beaID, camID} {
		state := viewOf(t, ended, id)
		if state.View.Phase != PhaseFinished || !state.View.RoundCancelled || state.View.Target != nil || state.View.Needles != nil || state.Private != nil || state.View.ClueDeadline != nil {
			t.Fatalf("end game state = %+v", state)
		}
	}
	if got := ended.States[beaID].View.You.Total; got != 4 {
		t.Fatalf("completed score = %d, want 4", got)
	}
	if got := ended.States[camID].View.You.Total; got != 0 {
		t.Fatalf("unfinished guess scored %d", got)
	}
	if res := r.Submit(context.Background(), Command{Kind: KindEndGame, Conn: admin}); res.Err == nil {
		t.Fatal("ended an already finished game")
	}
	back := submit(t, r, Command{Kind: KindReturnLobby, Conn: admin})
	if back.States[adminID].View.RoundCancelled {
		t.Fatal("cancelled flag persisted in lobby")
	}
}

func TestEndGameDuringClueOrReveal(t *testing.T) {
	for _, phase := range []string{PhaseClue, PhaseReveal} {
		t.Run(phase, func(t *testing.T) {
			r := newTestRoom(t, []Question{{Left: "Hot", Right: "Cold"}, {Left: "A", Right: "B"}}, func() float64 { return 0.5 })
			admin, guest := &nopConn{id: 1}, &nopConn{id: 2}
			adminID := submit(t, r, Command{Kind: KindJoin, Conn: admin, Name: "Ada", Admin: true}).SeatID
			guestID := submit(t, r, Command{Kind: KindJoin, Conn: guest, Name: "Bea"}).SeatID
			if res := r.Submit(context.Background(), Command{Kind: KindEndGame, Conn: admin}); res.Err == nil {
				t.Fatal("ended game before it started")
			}
			submit(t, r, Command{Kind: KindStart, Conn: admin})
			if phase == PhaseReveal {
				giveClue(t, r, admin)
				angle := 0.5
				submit(t, r, Command{Kind: KindSetNeedle, Conn: guest, Angle: &angle})
				submit(t, r, Command{Kind: KindLock, Conn: guest})
			}
			ended := submit(t, r, Command{Kind: KindEndGame, Conn: admin})
			view := ended.States[adminID].View
			if view.Phase != PhaseFinished || view.RoundCancelled != (phase == PhaseClue) {
				t.Fatalf("end from %s: %+v", phase, view)
			}
			if phase == PhaseReveal && (view.Target == nil || ended.States[guestID].View.You.Total != 4) {
				t.Fatal("end from reveal did not preserve completed round")
			}
		})
	}
}

func TestHostCanEndWhilePsychicDisconnected(t *testing.T) {
	for _, action := range []Kind{KindEndRound, KindEndGame} {
		t.Run(fmt.Sprint(action), func(t *testing.T) {
			r := newTestRoom(t, []Question{{Left: "Hot", Right: "Cold"}, {Left: "A", Right: "B"}}, func() float64 { return 0.5 })
			admin, guest := &nopConn{id: 1}, &nopConn{id: 2}
			adminID := submit(t, r, Command{Kind: KindJoin, Conn: admin, Name: "Ada", Admin: true}).SeatID
			submit(t, r, Command{Kind: KindJoin, Conn: guest, Name: "Bea"})
			submit(t, r, Command{Kind: KindStart, Conn: admin})
			submit(t, r, Command{Kind: KindEndRound, Conn: admin})
			submit(t, r, Command{Kind: KindNext, Conn: admin})
			paused := submit(t, r, Command{Kind: KindDisconnect, Conn: guest})
			if !paused.States[adminID].View.Paused {
				t.Fatal("expected paused round")
			}
			ended := submit(t, r, Command{Kind: action, Conn: admin})
			if view := ended.States[adminID].View; view.Phase != PhaseFinished || view.Paused {
				t.Fatalf("phase after host action = %+v", view)
			}
			stale := submit(t, r, Command{Kind: KindTimeout, Gen: paused.timerGen})
			if stale.States[adminID].View.Phase != PhaseFinished {
				t.Fatal("stale disconnect timer changed the phase")
			}
		})
	}
}

func TestDisconnectedGuesserDoesNotBlock(t *testing.T) {
	r := newTestRoom(t, []Question{{Left: "Hot", Right: "Cold"}, {Left: "A", Right: "B"}}, func() float64 { return 0 })
	ada := &nopConn{id: 1}
	bea := &nopConn{id: 2}
	cam := &nopConn{id: 3}
	adaID := submit(t, r, Command{Kind: KindJoin, Conn: ada, Name: "Ada", Admin: true}).SeatID
	beaID := submit(t, r, Command{Kind: KindJoin, Conn: bea, Name: "Bea"}).SeatID
	camID := submit(t, r, Command{Kind: KindJoin, Conn: cam, Name: "Cam"}).SeatID
	submit(t, r, Command{Kind: KindStart, Conn: ada})
	giveClue(t, r, ada)
	angle := 0.0
	submit(t, r, Command{Kind: KindSetNeedle, Conn: bea, Angle: &angle})
	submit(t, r, Command{Kind: KindLock, Conn: bea})
	ended := submit(t, r, Command{Kind: KindDisconnect, Conn: cam})
	if ended.States[adaID].View.Phase != PhaseReveal {
		t.Fatalf("phase = %s", ended.States[adaID].View.Phase)
	}
	if ended.States[beaID].View.You.Total != 4 {
		t.Fatalf("bea total = %d", ended.States[beaID].View.You.Total)
	}
	if ended.States[camID].View.You.RoundPoints == nil || *ended.States[camID].View.You.RoundPoints != 0 {
		t.Fatalf("cam points = %v", ended.States[camID].View.You.RoundPoints)
	}
	if ended.States[camID].View.Players[2].Connected {
		t.Fatal("cam still connected")
	}
}

func TestPsychicDisconnectPromotesAndRejoinCancels(t *testing.T) {
	qs := []Question{{Left: "Hot", Right: "Cold"}, {Left: "A", Right: "B"}}
	r := newTestRoom(t, qs, func() float64 { return 0.42 })
	ada := &nopConn{id: 1}
	bea := &nopConn{id: 2}
	adaID := submit(t, r, Command{Kind: KindJoin, Conn: ada, Name: "Ada", Admin: true}).SeatID
	beaID := submit(t, r, Command{Kind: KindJoin, Conn: bea, Name: "Bea"}).SeatID
	submit(t, r, Command{Kind: KindStart, Conn: ada})
	giveClue(t, r, ada)
	angle := 0.2
	submit(t, r, Command{Kind: KindSetNeedle, Conn: bea, Angle: &angle})

	paused := submit(t, r, Command{Kind: KindDisconnect, Conn: ada})
	if !paused.States[beaID].View.Paused || paused.States[adaID].View.You.IsPsychic != true {
		t.Fatal("disconnect did not pause on the psychic")
	}
	if res := r.Submit(context.Background(), Command{Kind: KindSetNeedle, Conn: bea, Angle: &angle}); res.Err == nil {
		t.Fatal("needle accepted while paused")
	}

	ada2 := &nopConn{id: 3}
	back := submit(t, r, Command{Kind: KindRejoin, Conn: ada2, SeatID: adaID})
	if back.States[adaID].View.Paused || !back.States[adaID].View.You.IsPsychic {
		t.Fatalf("rejoin = paused %v psychic %v", back.States[adaID].View.Paused, back.States[adaID].View.You.IsPsychic)
	}
	if back.States[beaID].View.You.Angle == nil || *back.States[beaID].View.You.Angle != 0.2 {
		t.Fatal("rejoin cleared needles")
	}
	stale := submit(t, r, Command{Kind: KindTimeout, Gen: paused.timerGen})
	if !stale.States[adaID].View.You.IsPsychic || stale.States[adaID].View.Paused {
		t.Fatal("cancelled psychic timeout still fired")
	}

	gone := submit(t, r, Command{Kind: KindDisconnect, Conn: ada2})
	replaced := submit(t, r, Command{Kind: KindTimeout, Gen: gone.timerGen})
	if replaced.States[beaID].View.Paused || !replaced.States[beaID].View.You.IsPsychic {
		t.Fatal("next connected player was not promoted")
	}
	if replaced.States[beaID].Private == nil || replaced.States[beaID].Private.Target != 0.42 {
		t.Fatalf("target changed: %+v", replaced.States[beaID].Private)
	}
	if replaced.States[beaID].View.You.Angle != nil || replaced.States[adaID].View.You.IsPsychic {
		t.Fatal("promotion did not clear needles or kept the old psychic")
	}
	assertHidden(t, replaced.States[adaID].View)
}

func TestPsychicTimeoutFires(t *testing.T) {
	r := newRoom("ABCD", []Question{{Left: "Hot", Right: "Cold"}, {Left: "A", Right: "B"}})
	r.rng = func() float64 { return 0.25 }
	r.timeout = 20 * time.Millisecond
	r.start()
	t.Cleanup(r.Close)
	ada := &nopConn{id: 1}
	bea := &nopConn{id: 2}
	adaID := submit(t, r, Command{Kind: KindJoin, Conn: ada, Name: "Ada", Admin: true}).SeatID
	beaID := submit(t, r, Command{Kind: KindJoin, Conn: bea, Name: "Bea"}).SeatID
	submit(t, r, Command{Kind: KindStart, Conn: ada})
	submit(t, r, Command{Kind: KindDisconnect, Conn: ada})

	deadline := time.Now().Add(2 * time.Second)
	for {
		snap := submit(t, r, Command{Kind: KindSnapshot})
		if snap.States[beaID].View.You.IsPsychic && !snap.States[beaID].View.Paused {
			if snap.States[beaID].Private == nil || snap.States[beaID].Private.Target != 0.25 {
				t.Fatalf("target = %+v", snap.States[beaID].Private)
			}
			if snap.States[adaID].View.You.IsPsychic {
				t.Fatal("old psychic kept the role")
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("psychic disconnect timer did not fire")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestNoConnectedReplacementStaysPaused(t *testing.T) {
	r := newTestRoom(t, []Question{{Left: "Hot", Right: "Cold"}}, func() float64 { return 0.5 })
	ada := &nopConn{id: 1}
	bea := &nopConn{id: 2}
	adaID := submit(t, r, Command{Kind: KindJoin, Conn: ada, Name: "Ada", Admin: true}).SeatID
	submit(t, r, Command{Kind: KindJoin, Conn: bea, Name: "Bea"})
	submit(t, r, Command{Kind: KindStart, Conn: ada})
	submit(t, r, Command{Kind: KindDisconnect, Conn: bea})
	gone := submit(t, r, Command{Kind: KindDisconnect, Conn: ada})
	stayed := submit(t, r, Command{Kind: KindTimeout, Gen: gone.timerGen})
	if !stayed.States[adaID].View.Paused || !stayed.States[adaID].View.You.IsPsychic {
		t.Fatal("room left the paused psychic with nobody to promote")
	}
	if stayed.States[adaID].View.Phase != PhaseClue {
		t.Fatalf("phase = %s", stayed.States[adaID].View.Phase)
	}
}

func TestJoinLimitsAndRoundCount(t *testing.T) {
	qs := []Question{{Left: "Hot", Right: "Cold"}, {Left: "A", Right: "B"}}
	r := newTestRoom(t, qs, func() float64 { return 0 })
	admin := &nopConn{id: 1}
	adminID := submit(t, r, Command{Kind: KindJoin, Conn: admin, Name: strings.Repeat("a", 24), Admin: true}).SeatID
	if res := r.Submit(context.Background(), Command{Kind: KindJoin, Conn: &nopConn{id: 99}, Name: strings.Repeat("b", 25)}); res.Err == nil {
		t.Fatal("accepted a 25 character name")
	}
	if res := r.Submit(context.Background(), Command{Kind: KindJoin, Conn: admin, Name: "Other"}); res.Err == nil {
		t.Fatal("same socket joined twice")
	}
	var last *nopConn
	for i := 1; i < maxSeats; i++ {
		last = &nopConn{id: i + 1}
		submit(t, r, Command{Kind: KindJoin, Conn: last, Name: fmt.Sprintf("p%02d", i)})
	}
	if res := r.Submit(context.Background(), Command{Kind: KindJoin, Conn: &nopConn{id: 1000}, Name: "overflow"}); res.Err == nil || !strings.Contains(res.Err.Error(), "full") {
		t.Fatalf("31st join = %v", res.Err)
	}
	if got := len(r.Submit(context.Background(), Command{Kind: KindSnapshot}).States); got != maxSeats {
		t.Fatalf("seats = %d", got)
	}

	if res := r.Submit(context.Background(), Command{Kind: KindSetRoundCount, Conn: last, Count: 1}); res.Err == nil {
		t.Fatal("non-admin set the round count")
	}
	if res := r.Submit(context.Background(), Command{Kind: KindSetRoundCount, Conn: admin, Count: 0}); res.Err == nil {
		t.Fatal("accepted round count 0")
	}
	if res := r.Submit(context.Background(), Command{Kind: KindSetRoundCount, Conn: admin, Count: 3}); res.Err == nil {
		t.Fatal("accepted round count past the snapshot")
	}
	counted := submit(t, r, Command{Kind: KindSetRoundCount, Conn: admin, Count: 1})
	if counted.States[adminID].View.RoundCount != 1 {
		t.Fatalf("roundCount = %d", counted.States[adminID].View.RoundCount)
	}
	updated := submit(t, r, Command{Kind: KindUpdateQuestions, Conn: admin, Questions: []Question{{Left: " Only ", Right: " One "}}})
	view := updated.States[adminID].View
	if view.RoundCount != 1 || len(view.Questions) != 1 || view.Questions[0].Left != "Only" {
		t.Fatalf("updated snapshot = %+v", view)
	}
	if res := r.Submit(context.Background(), Command{Kind: KindUpdateQuestions, Conn: admin, Questions: nil}); res.Err == nil {
		t.Fatal("accepted a missing question list")
	}
	if res := r.Submit(context.Background(), Command{Kind: KindUpdateQuestions, Conn: admin, Questions: []Question{}}); res.Err == nil {
		t.Fatal("accepted an empty question list")
	}
}

func TestHubCopiesQuestions(t *testing.T) {
	src := &aliasSource{qs: []Question{{Left: "Hot", Right: "Cold"}, {Left: "A", Right: "B"}}}
	h := NewHub(src)
	conn := &nopConn{id: 1}
	rm, res, err := h.CreateRoom(context.Background(), conn, "Ada", "set-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rm.Close)
	src.qs[0].Left = "Changed"
	snap := submit(t, rm, Command{Kind: KindSnapshot, Conn: conn})
	if snap.States[res.SeatID].View.Questions[0].Left != "Hot" {
		t.Fatalf("room kept the caller's slice: %+v", snap.States[res.SeatID].View.Questions)
	}
	src.err = errors.New("question set not found")
	if _, _, err := h.CreateRoom(context.Background(), &nopConn{id: 2}, "Bea", "missing"); err == nil {
		t.Fatal("missing set created a room")
	}
	src.err = nil
	src.qs = nil
	if _, _, err := h.CreateRoom(context.Background(), &nopConn{id: 3}, "Cam", "empty"); err == nil {
		t.Fatal("empty set created a room")
	}
}

type aliasSource struct {
	qs  []Question
	err error
}

func (a *aliasSource) CopyQuestions(string) ([]Question, error) {
	if a.err != nil {
		return nil, a.err
	}
	return a.qs, nil
}

func TestClueSubmitAndTimeout(t *testing.T) {
	r := newRoom("ABCD", []Question{{Left: "Hot", Right: "Cold"}})
	r.rng = func() float64 { return 0.5 }
	r.start()
	t.Cleanup(r.Close)
	ada := &nopConn{id: 1}
	bea := &nopConn{id: 2}
	adaID := submit(t, r, Command{Kind: KindJoin, Conn: ada, Name: "Ada", Admin: true}).SeatID
	beaID := submit(t, r, Command{Kind: KindJoin, Conn: bea, Name: "Bea"}).SeatID
	started := submit(t, r, Command{Kind: KindStart, Conn: ada})
	if started.States[adaID].View.Phase != PhaseClue || started.States[beaID].View.Clue != nil {
		t.Fatalf("clue phase = %+v", started.States[adaID].View)
	}
	if res := r.Submit(context.Background(), Command{Kind: KindSubmitClue, Conn: bea, Text: "Tea"}); res.Err == nil {
		t.Fatal("guesser submitted a clue")
	}
	if res := r.Submit(context.Background(), Command{Kind: KindSubmitClue, Conn: ada, Text: "  Hot "}); res.Err == nil {
		t.Fatal("accepted a pole as the clue")
	}

	r2 := newRoom("EFGH", []Question{{Left: "Hot", Right: "Cold"}})
	r2.rng = func() float64 { return 0.5 }
	r2.clueLimit = 20 * time.Millisecond
	r2.start()
	t.Cleanup(r2.Close)
	ada2 := &nopConn{id: 3}
	bea2 := &nopConn{id: 4}
	ada2ID := submit(t, r2, Command{Kind: KindJoin, Conn: ada2, Name: "Ada", Admin: true}).SeatID
	submit(t, r2, Command{Kind: KindJoin, Conn: bea2, Name: "Bea"})
	submit(t, r2, Command{Kind: KindStart, Conn: ada2})
	deadline := time.Now().Add(2 * time.Second)
	for {
		snap := submit(t, r2, Command{Kind: KindSnapshot})
		view := snap.States[ada2ID].View
		if view.Phase == PhaseGuessing {
			if view.Clue == nil || *view.Clue != "" {
				t.Fatalf("timed out clue = %v", view.Clue)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("clue timer did not open guessing")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRoomCodeAlphabet(t *testing.T) {
	for i := 0; i < 40; i++ {
		code := randomCode()
		if len(code) != 4 {
			t.Fatal(code)
		}
		for _, c := range code {
			if !strings.ContainsRune(codeAlphabet, c) {
				t.Fatalf("code %q contains %q", code, c)
			}
		}
	}
}
