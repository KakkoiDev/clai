package core

import (
	"path/filepath"
	"testing"
)

func reopen(t *testing.T, s *Store) *Store {
	t.Helper()
	other, err := Open(filepath.Dir(s.Root))
	if err != nil {
		t.Fatal(err)
	}
	return other
}

func TestIndependentWritersPreserveTasks(t *testing.T) {
	s := ws(t, "")
	other := reopen(t, s)
	a, _, err := s.Create(CreateSpec{Title: "First"}, false)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := other.Create(CreateSpec{Title: "Second"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID || len(reopen(t, s).All()) != 2 {
		t.Fatalf("independent creates overwrote a task: %s, %s", a.ID, b.ID)
	}
}

func TestIndependentWritersPreserveChanges(t *testing.T) {
	s := ws(t, "")
	a, _, _ := s.Create(CreateSpec{Title: "Shared"}, false)
	other := reopen(t, s)
	if _, err := s.Comment(a.ID, "First comment"); err != nil {
		t.Fatal(err)
	}
	status := "doing"
	if _, err := other.Update(a.ID, Patch{Status: &status}); err != nil {
		t.Fatal(err)
	}
	if got, _ := reopen(t, s).Get(a.ID); len(got.Comments) != 1 || got.Status != "doing" {
		t.Fatalf("update lost another writer's comment: %+v", got)
	}
	if _, err := s.Comment(a.ID, "Second comment"); err != nil {
		t.Fatal(err)
	}
	if got, _ := reopen(t, s).Get(a.ID); len(got.Comments) != 2 || got.Status != "doing" {
		t.Fatalf("comment lost another writer's update: %+v", got)
	}
}

func TestStaleWriterCannotResurrectDeletedTask(t *testing.T) {
	s := ws(t, "")
	a, _, _ := s.Create(CreateSpec{Title: "Deleted"}, false)
	other := reopen(t, s)
	if _, err := s.Delete(a.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := other.Comment(a.ID, "Resurrected"); err == nil || AsError(err).Kind != KindNotFound {
		t.Fatalf("stale comment recreated deleted task: %v", err)
	}
}
