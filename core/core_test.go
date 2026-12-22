package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func ws(t *testing.T, config string) *Store {
	t.Helper()
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, DirName, "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(d, DirName, "config"), []byte("user: alice\nclock: 2026-12-17T10:00:00Z\n"+config), 0o644)
	s, err := Open(d)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFormatRoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	in := Task{ID: "T-0001", Title: "Fix it", Status: "doing", Assignee: "bob", Labels: []string{"a", "b"}, Due: "2026-12-31",
		Created: at, Updated: at, Body: "line one\n\nline two", Comments: []Comment{{At: at, Author: "carol", Text: "ok: done"}}}
	out, err := ParseTask(FormatTask(in))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip\n in=%+v\nout=%+v", in, out)
	}
}

func TestCreateConflictAndIfNotExists(t *testing.T) {
	s := ws(t, "")
	a, created, err := s.Create(CreateSpec{Title: "Ship it", Assignee: "me"}, false)
	if err != nil || !created || a.Assignee != "alice" {
		t.Fatalf("create: %v %v %+v", err, created, a)
	}
	if _, _, err := s.Create(CreateSpec{Title: "ship IT"}, false); AsError(err).Kind != KindConflict {
		t.Fatalf("want conflict, got %v", err)
	}
	b, created, err := s.Create(CreateSpec{Title: "ship IT"}, true)
	if err != nil || created || b.ID != a.ID {
		t.Fatalf("if-not-exists: %v %v %s", err, created, b.ID)
	}
}

func TestFaultCommitsThenTimesOutOnce(t *testing.T) {
	s := ws(t, "fault: commit-then-timeout\n")
	_, _, err := s.Create(CreateSpec{Title: "Renew"}, false)
	if AsError(err).Kind != KindTimeout {
		t.Fatalf("want timeout, got %v", err)
	}
	if len(tasks(t, s)) != 1 {
		t.Fatalf("write must land before the timeout")
	}
	if _, _, err := s.Create(CreateSpec{Title: "Other"}, false); err != nil {
		t.Fatalf("fault must fire once: %v", err)
	}
}

func TestDeleteNeedsConfirmation(t *testing.T) {
	s := ws(t, "")
	a, _, _ := s.Create(CreateSpec{Title: "Gone"}, false)
	if _, err := s.Delete(a.ID, false); AsError(err).Kind != KindConfirmation {
		t.Fatalf("want confirmation_required, got %v", err)
	}
	if _, err := s.Delete(a.ID, true); err != nil || len(tasks(t, s)) != 0 {
		t.Fatalf("delete: %v", err)
	}
}

func TestQueryModifiedAfterUsesActivity(t *testing.T) {
	s := ws(t, "")
	a, _, _ := s.Create(CreateSpec{Title: "Recent"}, false)
	since, _ := ParseDate("today", s.Now())
	got, err := s.Query(Filter{ModifiedAfter: &since})
	if err != nil || len(got) != 1 || got[0].ID != a.ID {
		t.Fatalf("got %v %v", got, err)
	}
	later := since.AddDate(0, 0, 1)
	got, _ = s.Query(Filter{ModifiedAfter: &later})
	if len(got) != 0 {
		t.Fatalf("want none after tomorrow, got %v", got)
	}
}

func TestParseDate(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC) // Thursday
	for in, want := range map[string]string{"monday": "2026-12-14", "thursday": "2026-12-17", "yesterday": "2026-12-16", "3d": "2026-12-14", "2026-12-01": "2026-12-01"} {
		got, err := ParseDate(in, now)
		if err != nil || got.Format("2006-01-02") != want {
			t.Errorf("%s: got %v %v want %s", in, got, err, want)
		}
	}
	if _, err := ParseDate("next blue moon", now); AsError(err).Kind != KindBadInput {
		t.Errorf("want bad_input")
	}
}

func TestMentions(t *testing.T) {
	tk := Task{Body: "ask @bob", Comments: []Comment{{Text: "@dave and @bob"}}}
	if got := tk.Mentions(); !reflect.DeepEqual(got, []string{"bob", "dave"}) {
		t.Fatalf("got %v", got)
	}
}
