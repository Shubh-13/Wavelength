// Package catalog stores question sets in a JSON file.
// Rooms keep their own copy of a set; this package never sees room state.
package catalog

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	errNameRequired       = "name is required"
	errLeftRequired       = "left is required"
	errRightRequired      = "right is required"
	errQuestionsRequired  = "questions are required"
	errSetNotFound        = "set not found"
	errQuestionSetMissing = "question set not found"
)

// ErrNotFound is returned when a set id does not exist.
var ErrNotFound = errors.New(errSetNotFound)

// Question is one spectrum in a saved set.
type Question struct {
	ID    string `json:"id"`
	Left  string `json:"left"`
	Right string `json:"right"`
}

// Set is a named list of questions.
type Set struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Questions []Question `json:"questions"`
}

// QuestionIn is a question before the server assigns an id.
type QuestionIn struct {
	Left  string
	Right string
}

type fileData struct {
	Sets []Set `json:"sets"`
}

// Catalog is the durable set list. Methods are safe for concurrent use.
type Catalog struct {
	mu   sync.Mutex
	path string
	sets []Set
}

// Open loads the catalog at path, creating an empty file when it is missing.
func Open(path string) (*Catalog, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	c := &Catalog{path: path}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			c.sets = []Set{}
			if err := c.saveLocked(); err != nil {
				return nil, err
			}
			return c, nil
		}
		return nil, err
	}
	var file fileData
	if err := json.Unmarshal(b, &file); err != nil {
		return nil, err
	}
	if file.Sets == nil {
		file.Sets = []Set{}
	}
	for i := range file.Sets {
		if file.Sets[i].Questions == nil {
			file.Sets[i].Questions = []Question{}
		}
	}
	c.sets = file.Sets
	return c, nil
}

// List returns a deep copy of every set.
func (c *Catalog) List() []Set {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Set, len(c.sets))
	for i, s := range c.sets {
		out[i] = cloneSet(s)
	}
	return out
}

// Get returns a deep copy of one set.
func (c *Catalog) Get(id string) (Set, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := c.indexOf(id)
	if i < 0 {
		return Set{}, ErrNotFound
	}
	return cloneSet(c.sets[i]), nil
}

// CopyQuestions returns a deep copy of a set's questions for a room snapshot.
func (c *Catalog) CopyQuestions(id string) ([]Question, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := c.indexOf(id)
	if i < 0 {
		return nil, errors.New(errQuestionSetMissing)
	}
	src := c.sets[i].Questions
	out := make([]Question, len(src))
	copy(out, src)
	return out, nil
}

// Create appends a set. questions may be empty; nil is rejected.
func (c *Catalog) Create(name string, questions []QuestionIn) (Set, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Set{}, errors.New(errNameRequired)
	}
	if questions == nil {
		return Set{}, errors.New(errQuestionsRequired)
	}
	qs, err := buildQuestions(questions)
	if err != nil {
		return Set{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Set{ID: newID(), Name: name, Questions: qs}
	c.sets = append(c.sets, s)
	if err := c.saveLocked(); err != nil {
		c.sets = c.sets[:len(c.sets)-1]
		return Set{}, err
	}
	return cloneSet(s), nil
}

// Update replaces the name and questions of a set. Question ids are reassigned.
func (c *Catalog) Update(id, name string, questions []QuestionIn) (Set, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Set{}, errors.New(errNameRequired)
	}
	if questions == nil {
		return Set{}, errors.New(errQuestionsRequired)
	}
	qs, err := buildQuestions(questions)
	if err != nil {
		return Set{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	i := c.indexOf(id)
	if i < 0 {
		return Set{}, ErrNotFound
	}
	prev := c.sets[i]
	c.sets[i].Name = name
	c.sets[i].Questions = qs
	if err := c.saveLocked(); err != nil {
		c.sets[i] = prev
		return Set{}, err
	}
	return cloneSet(c.sets[i]), nil
}

// Duplicate stores a new set with a new id, new question ids, and the name
// suffixed with " copy". The new set does not share storage with the original.
func (c *Catalog) Duplicate(id string) (Set, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := c.indexOf(id)
	if i < 0 {
		return Set{}, ErrNotFound
	}
	src := c.sets[i]
	qs := make([]Question, len(src.Questions))
	for n, q := range src.Questions {
		qs[n] = Question{ID: newID(), Left: q.Left, Right: q.Right}
	}
	dup := Set{ID: newID(), Name: src.Name + " copy", Questions: qs}
	c.sets = append(c.sets, dup)
	if err := c.saveLocked(); err != nil {
		c.sets = c.sets[:len(c.sets)-1]
		return Set{}, err
	}
	return cloneSet(dup), nil
}

// Delete removes a set.
func (c *Catalog) Delete(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := c.indexOf(id)
	if i < 0 {
		return ErrNotFound
	}
	prev := make([]Set, len(c.sets))
	copy(prev, c.sets)
	c.sets = append(c.sets[:i], c.sets[i+1:]...)
	if err := c.saveLocked(); err != nil {
		c.sets = prev
		return err
	}
	return nil
}

func (c *Catalog) indexOf(id string) int {
	for i := range c.sets {
		if c.sets[i].ID == id {
			return i
		}
	}
	return -1
}

func (c *Catalog) saveLocked() error {
	payload, err := json.MarshalIndent(fileData{Sets: c.sets}, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	dir := filepath.Dir(c.path)
	tmp, err := os.CreateTemp(dir, ".question-sets-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, c.path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func buildQuestions(in []QuestionIn) ([]Question, error) {
	out := make([]Question, 0, len(in))
	for _, q := range in {
		left := strings.TrimSpace(q.Left)
		right := strings.TrimSpace(q.Right)
		if left == "" {
			return nil, errors.New(errLeftRequired)
		}
		if right == "" {
			return nil, errors.New(errRightRequired)
		}
		out = append(out, Question{ID: newID(), Left: left, Right: right})
	}
	return out, nil
}

func cloneSet(s Set) Set {
	out := Set{ID: s.ID, Name: s.Name, Questions: make([]Question, len(s.Questions))}
	copy(out.Questions, s.Questions)
	return out
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand: " + err.Error())
	}
	return hex.EncodeToString(b[:])
}
