package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Only the same author's same text, posted within the last ten minutes, counts as a retry.
func TestCommentRetryWindow(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		last Comment
		want bool
	}{
		{"same", Comment{At: now.Add(-9 * time.Minute), Author: "alice", Text: "Checked"}, false},
		{"older", Comment{At: now.Add(-11 * time.Minute), Author: "alice", Text: "Checked"}, true},
		{"other author", Comment{At: now, Author: "bob", Text: "Checked"}, true},
		{"other text", Comment{At: now, Author: "alice", Text: "Checked again"}, true},
	} {
		if got := !repeats([]Comment{c.last, {At: now, Author: "carol", Text: "Thanks"}}, Comment{At: now, Author: "alice", Text: "Checked"}); got != c.want {
			t.Errorf("%s: added %v, want %v", c.name, got, c.want)
		}
	}
}

// A comment that was saved but reported as timed out is retried by the caller: the retry adds nothing.
func TestCommentRetryAfterTimeout(t *testing.T) {
	s1 := seeded(t, 1)
	const id = "T-0001"
	if err := os.WriteFile(filepath.Join(s1.Root, "config"), []byte("user: alice\nclock: 2026-12-17T10:00:00Z\nfault: commit-then-timeout\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := reopen(t, s1)
	if _, _, err := s.Comment(id, "Checked", false); err == nil || AsError(err).Kind != KindTimeout {
		t.Fatalf("no timeout: %v", err)
	}
	got, added, err := s.Comment(id, "Checked", false)
	if err != nil || added || len(got.Comments) != 1 {
		t.Fatalf("retry: added=%v err=%v comments=%v", added, err, got.Comments)
	}
}
