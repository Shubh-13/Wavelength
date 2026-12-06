// Package room runs each game as an actor.
// Handlers submit commands. Only the room goroutine mutates phase, seats, and scores.
package room

// Phases of a room.
const (
	PhaseLobby    = "lobby"
	PhaseClue     = "clue"
	PhaseGuessing = "guessing"
	PhaseReveal   = "reveal"
	PhaseFinished = "finished"
)

// Question is one spectrum copied into a room. It has no catalog id.
type Question struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

// View is the public snapshot for one socket.
type View struct {
	Code           string     `json:"code"`
	Phase          string     `json:"phase"`
	Paused         bool       `json:"paused"`
	You            You        `json:"you"`
	Players        []Player   `json:"players"`
	PsychicSeatID  *string    `json:"psychicSeatId"`
	PsychicName    *string    `json:"psychicName"`
	Question       *Question  `json:"question"`
	QuestionIndex  int        `json:"questionIndex"`
	RoundCount     int        `json:"roundCount"`
	RoundNumber    int        `json:"roundNumber"`
	RoundCancelled bool       `json:"roundCancelled"`
	Trial          bool       `json:"trial"`
	Questions      []Question `json:"questions"`
	Target         *float64   `json:"target"`
	Needles        []Needle   `json:"needles"`
	Clue           *string    `json:"clue"`
	ClueDeadline   *int64     `json:"clueDeadline"`
}

// You is the recipient's own seat.
type You struct {
	SeatID      string   `json:"seatId"`
	Name        string   `json:"name"`
	IsAdmin     bool     `json:"isAdmin"`
	IsPsychic   bool     `json:"isPsychic"`
	Total       int      `json:"total"`
	Locked      bool     `json:"locked"`
	Angle       *float64 `json:"angle"`
	RoundPoints *int     `json:"roundPoints"`
}

// Player is a seat as seen by everyone. It never includes a needle angle.
type Player struct {
	SeatID      string `json:"seatId"`
	Name        string `json:"name"`
	IsAdmin     bool   `json:"isAdmin"`
	Connected   bool   `json:"connected"`
	Total       int    `json:"total"`
	Locked      bool   `json:"locked"`
	RoundPoints *int   `json:"roundPoints"`
}

// Needle is a revealed guess. It is omitted from the public view until reveal.
type Needle struct {
	SeatID string   `json:"seatId"`
	Name   string   `json:"name"`
	Angle  *float64 `json:"angle"`
	Points int      `json:"points"`
	Locked bool     `json:"locked"`
}

// Private is delivered only to the psychic during guessing.
type Private struct {
	Target float64 `json:"target"`
}

// SeatState is the pair of payloads for one seat.
type SeatState struct {
	View    View
	Private *Private
}
