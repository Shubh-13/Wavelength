package room

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"sync"
)

const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// QuestionSource loads a set's questions for a new room.
// The hub copies the slice before the room keeps it.
type QuestionSource interface {
	CopyQuestions(setID string) ([]Question, error)
}

// Hub is the in-memory room registry. The mutex guards the map only.
type Hub struct {
	mu    sync.Mutex
	rooms map[string]*Room
	src   QuestionSource
}

// NewHub returns an empty registry.
func NewHub(src QuestionSource) *Hub {
	return &Hub{rooms: map[string]*Room{}, src: src}
}

// CreateRoom copies the set into a new room and seats the creator as admin.
func (h *Hub) CreateRoom(ctx context.Context, conn Conn, name, setID string) (*Room, Result, error) {
	qs, err := h.src.CopyQuestions(setID)
	if err != nil {
		return nil, Result{}, err
	}
	if len(qs) == 0 {
		return nil, Result{}, errors.New(errEmptySet)
	}
	owned := make([]Question, len(qs))
	copy(owned, qs)

	h.mu.Lock()
	defer h.mu.Unlock()
	code := h.uniqueCodeLocked()
	r := newRoom(code, owned)
	r.start()
	h.rooms[code] = r
	res := r.Submit(ctx, Command{Kind: KindJoin, Conn: conn, Name: name, Admin: true})
	if res.Err != nil {
		delete(h.rooms, code)
		r.Close()
		return nil, res, res.Err
	}
	return r, res, nil
}

// JoinRoom seats a new player.
func (h *Hub) JoinRoom(ctx context.Context, conn Conn, code, name string) (*Room, Result, error) {
	r := h.get(code)
	if r == nil {
		return nil, Result{}, errors.New("room not found")
	}
	res := r.Submit(ctx, Command{Kind: KindJoin, Conn: conn, Name: name})
	if res.Err != nil {
		return r, res, res.Err
	}
	return r, res, nil
}

// Dispatch sends cmd to the room with that code.
func (h *Hub) Dispatch(ctx context.Context, code string, cmd Command) (*Room, Result, error) {
	r := h.get(code)
	if r == nil {
		return nil, Result{}, errors.New("room not found")
	}
	res := r.Submit(ctx, cmd)
	if res.Err != nil {
		return r, res, res.Err
	}
	return r, res, nil
}

func (h *Hub) get(code string) *Room {
	code = strings.ToUpper(strings.TrimSpace(code))
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rooms[code]
}

func (h *Hub) uniqueCodeLocked() string {
	for {
		code := randomCode()
		if _, ok := h.rooms[code]; !ok {
			return code
		}
	}
}

func randomCode() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "WAVE"
	}
	out := make([]byte, 4)
	for i := range out {
		out[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(out)
}
