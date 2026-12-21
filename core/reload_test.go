package core

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func seeded(t *testing.T, n int) *Store {
	t.Helper()
	s := ws(t, "")
	for i := 1; i <= n; i++ {
		if _, _, err := s.Create(CreateSpec{Title: fmt.Sprintf("Task %d", i)}, false); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestWritesReuseTheLoadWhenNoOtherWriterWrote(t *testing.T) {
	s := seeded(t, 3)
	before := loads
	user := "sora"
	for _, id := range []string{"T-0001", "T-0002", "T-0003"} {
		if _, err := s.Update(id, Patch{Assignee: &user}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Comment(id, "handover"); err != nil {
			t.Fatal(err)
		}
	}
	if got := loads - before; got != 0 {
		t.Fatalf("6 writes with no other writer re-read the workspace %d times, want 0", got)
	}
}

func TestWriteSeesAnotherWritersChange(t *testing.T) {
	s1 := seeded(t, 2)
	s2, err := Open(filepath.Dir(s1.Root))
	if err != nil {
		t.Fatal(err)
	}
	title := "Renamed by s2"
	if _, err := s2.Update("T-0001", Patch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	user := "sora"
	got, err := s1.Update("T-0001", Patch{Assignee: &user})
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != title || got.Assignee != "sora" {
		t.Fatalf("lost update: %+v", got)
	}
	if _, err := s2.Delete("T-0002", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s1.Update("T-0002", Patch{Assignee: &user}); AsError(err) == nil || AsError(err).Kind != KindNotFound {
		t.Fatalf("write to a task another writer deleted: want not_found, got %v", err)
	}
}

func TestWriteAfterAFailedWriteByAnotherWriterSeesItsSavedChange(t *testing.T) {
	s1 := seeded(t, 1)
	if err := os.WriteFile(filepath.Join(s1.Root, "config"), []byte("user: mika\nclock: 2026-12-17T10:00:00Z\nfault: commit-then-timeout\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(filepath.Dir(s1.Root))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s2.Comment("T-0001", "saved, then timed out"); AsError(err) == nil || AsError(err).Kind != KindTimeout {
		t.Fatalf("want the injected timeout, got %v", err)
	}
	got, err := s1.Comment("T-0001", "second")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Comments) != 2 {
		t.Fatalf("lost the comment saved before the timeout: %+v", got.Comments)
	}
}
