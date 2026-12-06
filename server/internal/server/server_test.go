package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"wavelength/server/internal/catalog"
	"wavelength/server/internal/room"
)

type pipeConn struct{ id int }

func (p *pipeConn) Send([]byte) {}

func TestSetsAPI(t *testing.T) {
	srv, ts := newTestServer(t)
	defer ts.Close()
	_ = srv

	res := postJSON(t, ts.URL+"/api/sets", `{"name":"  ","questions":[]}`)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body(t, res), "name is required") {
		t.Fatalf("blank name: %d", res.StatusCode)
	}
	res = postJSON(t, ts.URL+"/api/sets", `{"name":"Office","questions":[{"left":" ","right":"Cold"}]}`)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body(t, res), "left is required") {
		t.Fatalf("blank left: %d %s", res.StatusCode, body(t, res))
	}

	res = postJSON(t, ts.URL+"/api/sets", `{"name":" Office ","questions":[{"left":" Hot ","right":"Cold"},{"left":"Quiet","right":"Loud"}]}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("create: %d %s", res.StatusCode, body(t, res))
	}
	if res.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("missing CORS header")
	}
	var created catalog.Set
	if err := json.Unmarshal([]byte(body(t, res)), &created); err != nil {
		t.Fatal(err)
	}
	if created.Name != "Office" || created.Questions[0].Left != "Hot" || created.Questions[0].ID == "" {
		t.Fatalf("created = %+v", created)
	}

	res = get(t, ts.URL+"/api/sets")
	var list struct {
		Sets []catalog.Set `json:"sets"`
	}
	if err := json.Unmarshal([]byte(body(t, res)), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Sets) != 1 || list.Sets[0].ID != created.ID {
		t.Fatalf("list = %+v", list.Sets)
	}

	res = postJSON(t, ts.URL+"/api/sets/"+created.ID+"/duplicate", ``)
	var dup catalog.Set
	if err := json.Unmarshal([]byte(body(t, res)), &dup); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || dup.ID == created.ID || dup.Name != "Office copy" {
		t.Fatalf("duplicate status %d set %+v", res.StatusCode, dup)
	}

	res = putJSON(t, ts.URL+"/api/sets/"+dup.ID, `{"name":"Office copy","questions":[{"left":"Warm","right":"Cool"}]}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update: %d %s", res.StatusCode, body(t, res))
	}
	res = get(t, ts.URL+"/api/sets")
	if err := json.Unmarshal([]byte(body(t, res)), &list); err != nil {
		t.Fatal(err)
	}
	for _, set := range list.Sets {
		if set.ID == created.ID && (set.Questions[0].Left != "Hot" || len(set.Questions) != 2) {
			t.Fatalf("original changed: %+v", set)
		}
	}

	res = deleteReq(t, ts.URL+"/api/sets/"+dup.ID)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	res = deleteReq(t, ts.URL+"/api/sets/"+dup.ID)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("second delete: %d", res.StatusCode)
	}
}

func TestUpdatingCatalogDoesNotChangeRoom(t *testing.T) {
	srv, ts := newTestServer(t)
	defer ts.Close()
	res := postJSON(t, ts.URL+"/api/sets", `{"name":"Office","questions":[{"left":"Hot","right":"Cold"},{"left":"Quiet","right":"Loud"}]}`)
	var created catalog.Set
	if err := json.Unmarshal([]byte(body(t, res)), &created); err != nil {
		t.Fatal(err)
	}
	conn := &pipeConn{id: 1}
	rm, joined, err := srv.hub.CreateRoom(context.Background(), conn, "Ada", created.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rm.Close)
	if joined.States[joined.SeatID].View.Questions[0].Left != "Hot" {
		t.Fatalf("copied = %+v", joined.States[joined.SeatID].View.Questions)
	}

	res = putJSON(t, ts.URL+"/api/sets/"+created.ID, `{"name":"Office","questions":[{"left":"Warm","right":"Cool"},{"left":"Soft","right":"Harsh"}]}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update: %d %s", res.StatusCode, body(t, res))
	}
	snap := rm.Submit(context.Background(), room.Command{Kind: room.KindSnapshot, Conn: conn})
	if snap.Err != nil {
		t.Fatal(snap.Err)
	}
	got := snap.States[joined.SeatID].View.Questions
	if len(got) != 2 || got[0].Left != "Hot" || got[0].Right != "Cold" || got[1].Left != "Quiet" {
		t.Fatalf("room snapshot changed: %+v", got)
	}
	res = get(t, ts.URL+"/api/sets")
	if !strings.Contains(body(t, res), "Warm") {
		t.Fatalf("catalog did not update: %s", body(t, res))
	}
}

func TestWebSocketRound(t *testing.T) {
	_, ts := newTestServer(t)
	defer ts.Close()
	res := postJSON(t, ts.URL+"/api/sets", `{"name":"Office","questions":[{"left":"Hot","right":"Cold"},{"left":"Quiet","right":"Loud"}]}`)
	var created catalog.Set
	if err := json.Unmarshal([]byte(body(t, res)), &created); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ada, _, err := websocket.Dial(ctx, ts.URL+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ada.Close(websocket.StatusNormalClosure, "")
	bea, _, err := websocket.Dial(ctx, ts.URL+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer bea.Close(websocket.StatusNormalClosure, "")

	writeMsg(t, ctx, ada, map[string]any{"type": "create_room", "name": "Ada", "setId": created.ID})
	createdState := readEnv(t, ctx, ada)
	if createdState["type"] != "state" || createdState["private"] != nil {
		t.Fatalf("create = %#v", createdState)
	}
	view := asMap(t, createdState["view"])
	you := asMap(t, view["you"])
	if view["phase"] != "lobby" || view["target"] != nil || view["needles"] != nil {
		t.Fatalf("lobby view = %#v", view)
	}
	if you["isAdmin"] != true || you["seatId"] == "" || you["name"] != "Ada" {
		t.Fatalf("you = %#v", you)
	}
	if _, ok := view["roundCount"]; !ok {
		t.Fatal("missing roundCount")
	}
	questions := view["questions"].([]any)
	if asMap(t, questions[0])["left"] != "Hot" {
		t.Fatalf("questions = %#v", questions)
	}
	code := view["code"].(string)
	if len(code) != 4 {
		t.Fatalf("code = %q", code)
	}

	writeMsg(t, ctx, bea, map[string]any{"type": "join_room", "code": strings.ToLower(code), "name": "Bea"})
	readEnv(t, ctx, ada)
	if join := readEnv(t, ctx, bea); asMap(t, join["view"])["phase"] != "lobby" {
		t.Fatalf("join = %#v", join)
	}

	writeMsg(t, ctx, bea, map[string]any{"type": "end_round"})
	rejected := readEnv(t, ctx, bea)
	if rejected["type"] != "error" || !strings.Contains(rejected["message"].(string), "admin") {
		t.Fatalf("non-admin end_round = %#v", rejected)
	}

	writeMsg(t, ctx, ada, map[string]any{"type": "start_game"})
	psychic := readEnv(t, ctx, ada)
	guesser := readEnv(t, ctx, bea)
	if asMap(t, psychic["view"])["phase"] != "clue" {
		t.Fatalf("start phase = %#v", asMap(t, psychic["view"])["phase"])
	}
	private := asMap(t, psychic["private"])
	target := private["target"].(float64)
	if asMap(t, psychic["view"])["target"] != nil {
		t.Fatal("psychic public view included the target")
	}
	if guesser["private"] != nil || asMap(t, guesser["view"])["target"] != nil {
		t.Fatalf("guesser saw the target: %#v", guesser)
	}
	assertNoAngles(t, asMap(t, guesser["view"]))

	writeMsg(t, ctx, ada, map[string]any{"type": "submit_clue", "text": "Coffee"})
	if asMap(t, readEnv(t, ctx, ada)["view"])["clue"] != "Coffee" {
		t.Fatal("psychic did not receive the clue")
	}
	if asMap(t, readEnv(t, ctx, bea)["view"])["clue"] != "Coffee" {
		t.Fatal("guesser did not receive the clue")
	}

	writeMsg(t, ctx, bea, map[string]any{"type": "set_needle", "angle": target})
	writeMsg(t, ctx, bea, map[string]any{"type": "lock_guess"})
	psychicEnd := readUntilPhase(t, ctx, ada, "reveal")
	guesserEnd := readUntilPhase(t, ctx, bea, "reveal")
	for _, env := range []map[string]any{psychicEnd, guesserEnd} {
		endView := asMap(t, env["view"])
		if endView["target"] != target {
			t.Fatalf("public target = %v want %v", endView["target"], target)
		}
		if env["private"] != nil {
			t.Fatal("private payload remained after reveal")
		}
		needles := endView["needles"].([]any)
		if len(needles) != 1 {
			t.Fatalf("needles = %#v", needles)
		}
	}
	if asMap(t, asMap(t, guesserEnd["view"])["you"])["total"] != float64(4) {
		t.Fatalf("score = %#v", asMap(t, guesserEnd["view"])["you"])
	}

	writeMsg(t, ctx, ada, map[string]any{"type": "next_round"})
	readUntilPhase(t, ctx, ada, "clue")
	readUntilPhase(t, ctx, bea, "clue")
	writeMsg(t, ctx, bea, map[string]any{"type": "end_game"})
	if rejected := readEnv(t, ctx, bea); rejected["type"] != "error" {
		t.Fatalf("guest end_game = %#v", rejected)
	}
	writeMsg(t, ctx, ada, map[string]any{"type": "end_game"})
	for _, conn := range []*websocket.Conn{ada, bea} {
		finished := readUntilPhase(t, ctx, conn, "finished")
		view := asMap(t, finished["view"])
		if view["roundCancelled"] != true || view["target"] != nil || view["needles"] != nil || view["clueDeadline"] != nil {
			t.Fatalf("end game = %#v", finished)
		}
	}
}

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	cat, err := catalog.Open(filepath.Join(t.TempDir(), "question-sets.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := New(cat)
	ts := httptest.NewServer(srv.Handler())
	return srv, ts
}

func postJSON(t *testing.T, url, payload string) *http.Response {
	t.Helper()
	res, err := http.Post(url, "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func putJSON(t *testing.T, url, payload string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url, strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func get(t *testing.T, url string) *http.Response {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func deleteReq(t *testing.T, url string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func body(t *testing.T, res *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(bytes.TrimSpace(b))
}

func writeMsg(t *testing.T, ctx context.Context, c *websocket.Conn, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatal(err)
	}
}

func readEnv(t *testing.T, ctx context.Context, c *websocket.Conn) map[string]any {
	t.Helper()
	_, data, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var env map[string]any
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatal(err)
	}
	return env
}

func readUntilPhase(t *testing.T, ctx context.Context, c *websocket.Conn, phase string) map[string]any {
	t.Helper()
	for i := 0; i < 6; i++ {
		env := readEnv(t, ctx, c)
		if env["type"] == "error" {
			t.Fatalf("error while waiting for %s: %#v", phase, env)
		}
		if env["type"] == "state" && asMap(t, env["view"])["phase"] == phase {
			return env
		}
	}
	t.Fatalf("did not reach %s", phase)
	return nil
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("expected object, got %#v", v)
	}
	return m
}

func assertNoAngles(t *testing.T, view map[string]any) {
	t.Helper()
	players, ok := view["players"].([]any)
	if !ok {
		t.Fatalf("players = %#v", view["players"])
	}
	for _, p := range players {
		if _, ok := asMap(t, p)["angle"]; ok {
			t.Fatalf("player angle leaked: %#v", p)
		}
	}
	if view["needles"] != nil || view["target"] != nil {
		t.Fatalf("revealed fields visible: %#v", view)
	}
}
