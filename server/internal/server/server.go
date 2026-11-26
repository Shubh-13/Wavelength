// Package server exposes the catalog HTTP API and the room WebSocket.
package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"wavelength/server/internal/catalog"
	"wavelength/server/internal/room"
)

// Server wires the durable catalog to in-memory rooms.
type Server struct {
	cat *catalog.Catalog
	hub *room.Hub
}

// New returns a server that serves catalog and room traffic.
func New(cat *catalog.Catalog) *Server {
	return &Server{cat: cat, hub: room.NewHub(catalogSource{cat: cat})}
}

// Handler is the HTTP and WebSocket mux with open CORS for local development.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/sets", s.listSets)
	mux.HandleFunc("POST /api/sets", s.createSet)
	mux.HandleFunc("PUT /api/sets/{id}", s.updateSet)
	mux.HandleFunc("POST /api/sets/{id}/duplicate", s.duplicateSet)
	mux.HandleFunc("DELETE /api/sets/{id}", s.deleteSet)
	mux.HandleFunc("GET /ws", s.serveWS)
	return withCORS(mux)
}

func (s *Server) listSets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		Sets []catalog.Set `json:"sets"`
	}{Sets: s.cat.List()})
}

func (s *Server) createSet(w http.ResponseWriter, r *http.Request) {
	name, questions, err := decodeSet(w, r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	set, err := s.cat.Create(name, questions)
	if err != nil {
		writeCatalogErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, set)
}

func (s *Server) updateSet(w http.ResponseWriter, r *http.Request) {
	name, questions, err := decodeSet(w, r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	set, err := s.cat.Update(r.PathValue("id"), name, questions)
	if err != nil {
		writeCatalogErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, set)
}

func (s *Server) duplicateSet(w http.ResponseWriter, r *http.Request) {
	set, err := s.cat.Duplicate(r.PathValue("id"))
	if err != nil {
		writeCatalogErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, set)
}

func (s *Server) deleteSet(w http.ResponseWriter, r *http.Request) {
	if err := s.cat.Delete(r.PathValue("id")); err != nil {
		writeCatalogErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeSet(w http.ResponseWriter, r *http.Request) (string, []catalog.QuestionIn, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var body struct {
		Name      string `json:"name"`
		Questions *[]struct {
			Left  string `json:"left"`
			Right string `json:"right"`
		} `json:"questions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return "", nil, errors.New("invalid JSON")
	}
	if body.Questions == nil {
		return "", nil, errors.New("questions are required")
	}
	in := make([]catalog.QuestionIn, len(*body.Questions))
	for i, q := range *body.Questions {
		in[i] = catalog.QuestionIn{Left: q.Left, Right: q.Right}
	}
	return body.Name, in, nil
}

func writeCatalogErr(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, catalog.ErrNotFound) {
		status = http.StatusNotFound
	}
	writeErr(w, status, err)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type catalogSource struct {
	cat *catalog.Catalog
}

func (s catalogSource) CopyQuestions(id string) ([]room.Question, error) {
	qs, err := s.cat.CopyQuestions(id)
	if err != nil {
		return nil, err
	}
	out := make([]room.Question, len(qs))
	for i, q := range qs {
		out[i] = room.Question{Left: q.Left, Right: q.Right}
	}
	return out, nil
}

func normalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}
