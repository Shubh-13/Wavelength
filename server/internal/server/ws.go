package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"wavelength/server/internal/room"
)

type session struct {
	room   *room.Room
	seatID string
}

type clientMsg struct {
	Type      string          `json:"type"`
	Name      string          `json:"name"`
	SetID     string          `json:"setId"`
	Code      string          `json:"code"`
	SeatID    string          `json:"seatId"`
	Count     *int            `json:"count"`
	Trial     bool            `json:"trial"`
	Angle     *float64        `json:"angle"`
	Text      string          `json:"text"`
	Questions []room.Question `json:"questions"`
}

type wsClient struct {
	conn   *websocket.Conn
	send   chan []byte
	mu     sync.Mutex
	closed bool
}

func newWSClient(conn *websocket.Conn) *wsClient {
	return &wsClient{conn: conn, send: make(chan []byte, 8)}
}

func (c *wsClient) Send(msg []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	select {
	case c.send <- msg:
	default:
	}
}

func (c *wsClient) close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	close(c.send)
	c.mu.Unlock()
	c.conn.Close(websocket.StatusGoingAway, "")
}

func (c *wsClient) writeLoop() {
	for msg := range c.send {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := c.conn.Write(ctx, websocket.MessageText, msg)
		cancel()
		if err != nil {
			c.close()
			return
		}
	}
}

func (s *Server) serveWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	conn.SetReadLimit(1 << 20)
	client := newWSClient(conn)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go client.writeLoop()
	s.readLoop(ctx, client)
}

func (s *Server) readLoop(ctx context.Context, client *wsClient) {
	sess := &session{}
	defer func() {
		if sess.room != nil {
			dctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			sess.room.Submit(dctx, room.Command{Kind: room.KindDisconnect, Conn: client, SeatID: sess.seatID})
			cancel()
		}
		client.close()
	}()
	for {
		_, data, err := client.conn.Read(ctx)
		if err != nil {
			return
		}
		s.handle(ctx, client, sess, data)
	}
}

func (s *Server) handle(ctx context.Context, client *wsClient, sess *session, data []byte) {
	var msg clientMsg
	if err := json.Unmarshal(data, &msg); err != nil {
		client.Send(room.ErrorFrame("invalid message"))
		return
	}
	switch msg.Type {
	case "create_room":
		s.onCreate(ctx, client, sess, msg)
	case "join_room":
		s.onJoin(ctx, client, sess, msg)
	case "rejoin":
		s.onRejoin(ctx, client, sess, msg)
	default:
		if sess.room == nil {
			client.Send(room.ErrorFrame("not in a room"))
			return
		}
		cmd, err := msg.command()
		if err != nil {
			client.Send(room.ErrorFrame(err.Error()))
			return
		}
		cmd.Conn = client
		res := sess.room.Submit(ctx, cmd)
		if res.Err != nil {
			client.Send(room.ErrorFrame(res.Err.Error()))
		}
	}
}

func (s *Server) onCreate(ctx context.Context, client *wsClient, sess *session, msg clientMsg) {
	if sess.room != nil {
		client.Send(room.ErrorFrame("already in a room"))
		return
	}
	rm, res, err := s.hub.CreateRoom(ctx, client, msg.Name, msg.SetID)
	if err != nil {
		client.Send(room.ErrorFrame(err.Error()))
		return
	}
	sess.room = rm
	sess.seatID = res.SeatID
}

func (s *Server) onJoin(ctx context.Context, client *wsClient, sess *session, msg clientMsg) {
	if sess.room != nil {
		client.Send(room.ErrorFrame("already in a room"))
		return
	}
	rm, res, err := s.hub.JoinRoom(ctx, client, normalizeCode(msg.Code), msg.Name)
	if err != nil {
		client.Send(room.ErrorFrame(err.Error()))
		return
	}
	sess.room = rm
	sess.seatID = res.SeatID
}

func (s *Server) onRejoin(ctx context.Context, client *wsClient, sess *session, msg clientMsg) {
	if sess.room != nil {
		client.Send(room.ErrorFrame("already in a room"))
		return
	}
	rm, res, err := s.hub.Dispatch(ctx, normalizeCode(msg.Code), room.Command{
		Kind:   room.KindRejoin,
		Conn:   client,
		SeatID: msg.SeatID,
	})
	if err != nil {
		client.Send(room.ErrorFrame(err.Error()))
		return
	}
	sess.room = rm
	sess.seatID = res.SeatID
}

func (m clientMsg) command() (room.Command, error) {
	switch m.Type {
	case "set_round_count":
		count := 0
		if m.Count != nil {
			count = *m.Count
		}
		return room.Command{Kind: room.KindSetRoundCount, Count: count}, nil
	case "set_trial":
		return room.Command{Kind: room.KindSetTrial, Trial: m.Trial}, nil
	case "update_room_questions":
		if m.Questions == nil {
			return room.Command{}, errors.New("questions are required")
		}
		return room.Command{Kind: room.KindUpdateQuestions, Questions: m.Questions}, nil
	case "start_game":
		return room.Command{Kind: room.KindStart}, nil
	case "submit_clue":
		return room.Command{Kind: room.KindSubmitClue, Text: m.Text}, nil
	case "set_needle":
		return room.Command{Kind: room.KindSetNeedle, Angle: m.Angle}, nil
	case "lock_guess":
		return room.Command{Kind: room.KindLock}, nil
	case "end_round":
		return room.Command{Kind: room.KindEndRound}, nil
	case "end_game":
		return room.Command{Kind: room.KindEndGame}, nil
	case "next_round":
		return room.Command{Kind: room.KindNext}, nil
	case "return_to_lobby":
		return room.Command{Kind: room.KindReturnLobby}, nil
	default:
		return room.Command{}, errors.New("unknown command")
	}
}
