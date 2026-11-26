package catalog

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTripAndDuplicateDoesNotAlias(t *testing.T) {
	path := filepath.Join(t.TempDir(), "question-sets.json")
	c, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	created, err := c.Create("Party", []QuestionIn{{Left: " hot ", Right: " cold "}})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Questions[0].ID == "" {
		t.Fatal("server did not assign ids")
	}
	if created.Name != "Party" || created.Questions[0].Left != "hot" || created.Questions[0].Right != "cold" {
		t.Fatalf("stored set = %+v", created)
	}

	reloaded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reloaded.Get(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Party" || len(got.Questions) != 1 || got.Questions[0].Left != "hot" || got.Questions[0].Right != "cold" || got.Questions[0].ID != created.Questions[0].ID {
		t.Fatalf("reloaded = %+v", got)
	}

	dup, err := reloaded.Duplicate(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if dup.ID == created.ID {
		t.Fatal("duplicate reused the set id")
	}
	if dup.Name != "Party copy" {
		t.Fatalf("duplicate name = %q", dup.Name)
	}
	if dup.Questions[0].ID == created.Questions[0].ID {
		t.Fatal("duplicate reused a question id")
	}

	var storedOrig, storedDup *Set
	for i := range reloaded.sets {
		switch reloaded.sets[i].ID {
		case created.ID:
			storedOrig = &reloaded.sets[i]
		case dup.ID:
			storedDup = &reloaded.sets[i]
		}
	}
	if storedOrig == nil || storedDup == nil {
		t.Fatal("missing stored sets")
	}
	storedOrig.Questions[0].Left = "in-place"
	if storedDup.Questions[0].Left == "in-place" {
		t.Fatal("duplicate aliases the original question storage")
	}
	storedOrig.Questions[0].Left = "hot"

	if _, err := reloaded.Update(dup.ID, dup.Name, []QuestionIn{{Left: "left2", Right: "right2"}}); err != nil {
		t.Fatal(err)
	}
	orig, err := reloaded.Get(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if orig.Questions[0].Left != "hot" || orig.Questions[0].Right != "cold" || len(orig.Questions) != 1 {
		t.Fatalf("original changed after duplicate update: %+v", orig)
	}

	// Mutating a returned value must not touch the stored set.
	orig.Questions[0].Left = "hacked"
	orig.Questions = append(orig.Questions, Question{Left: "x", Right: "y"})
	fresh, err := reloaded.Get(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Questions[0].Left != "hot" || len(fresh.Questions) != 1 {
		t.Fatalf("Get returned an alias: %+v", fresh)
	}

	persisted, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	list := persisted.List()
	if len(list) != 2 {
		t.Fatalf("persisted sets = %d", len(list))
	}
}
