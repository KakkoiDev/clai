package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBodySurvivesReloadAndMutation(t *testing.T) {
	for _, body := range []string{"  indented 日本語\n\n", "before\n## Comments\nordinary Markdown\nafter", "## Comments\n- not a stored comment"} {
		t.Run(body, func(t *testing.T) {
			s := ws(t, "")
			a, _, err := s.Create(CreateSpec{Title: "Body", Body: body}, false)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := reopen(t, s).Comment(a.ID, "Real comment", false); err != nil {
				t.Fatal(err)
			}
			got, err := reopen(t, s).Get(a.ID)
			if err != nil || got.Body != body || len(got.Comments) != 1 || got.Comments[0].Text != "Real comment" {
				t.Fatalf("body/comment data lost: body=%q task=%+v err=%v", body, got, err)
			}
		})
	}
}

func TestLegacyTaskStillParses(t *testing.T) {
	in := Task{ID: "T-0001", Title: "Legacy", Status: "todo", Body: "body", Labels: []string{}, Comments: []Comment{}}
	text := "---\nid: T-0001\ntitle: Legacy\nstatus: todo\n---\nbody\n"
	got, err := ParseTask(text)
	if err != nil || !reflect.DeepEqual(in, got) {
		t.Fatalf("legacy task: %+v %v", got, err)
	}
}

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
	if a.ID == b.ID || len(tasks(t, reopen(t, s))) != 2 {
		t.Fatalf("independent creates overwrote a task: %s, %s", a.ID, b.ID)
	}
}

func TestIndependentWritersPreserveChanges(t *testing.T) {
	s := ws(t, "")
	a, _, _ := s.Create(CreateSpec{Title: "Shared"}, false)
	other := reopen(t, s)
	if _, _, err := s.Comment(a.ID, "First comment", false); err != nil {
		t.Fatal(err)
	}
	status := "doing"
	if _, err := other.Update(a.ID, Patch{Status: &status}); err != nil {
		t.Fatal(err)
	}
	if got, _ := reopen(t, s).Get(a.ID); len(got.Comments) != 1 || got.Status != "doing" {
		t.Fatalf("update lost another writer's comment: %+v", got)
	}
	if _, _, err := s.Comment(a.ID, "Second comment", false); err != nil {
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
	if _, _, err := other.Comment(a.ID, "Resurrected", false); err == nil || AsError(err).Kind != KindNotFound {
		t.Fatalf("stale comment recreated deleted task: %v", err)
	}
}

func TestCreateNoneIsUnassignedAndActivityCanFilterIt(t *testing.T) {
	s := ws(t, "")
	a, _, err := s.Create(CreateSpec{Title: "Unassigned", Assignee: "none"}, false)
	if err != nil || a.Assignee != "" {
		t.Fatalf("none stored as a username: %+v %v", a, err)
	}
	got, err := s.Query(Filter{Assignee: "none"})
	if err != nil || len(got) != 1 {
		t.Fatalf("unassigned query: %+v %v", got, err)
	}
	evs, err := s.Activity(nil, "none", "")
	if err != nil || len(evs) != 1 || evs[0].ID != a.ID {
		t.Fatalf("unassigned activity: %+v %v", evs, err)
	}
}

func TestUnassignedActivityIncludesOnlyUnassigned(t *testing.T) {
	s := ws(t, "")
	a, _, _ := s.Create(CreateSpec{Title: "Unassigned"}, false)
	s.Create(CreateSpec{Title: "Assigned", Assignee: "bob"}, false)
	evs, err := s.Activity(nil, "none", "")
	if err != nil || len(evs) != 1 || evs[0].ID != a.ID {
		t.Fatalf("unassigned activity: %+v %v", evs, err)
	}
}

func TestDeletedIDsAreNotReused(t *testing.T) {
	s := ws(t, "")
	a, _, _ := s.Create(CreateSpec{Title: "Original"}, false)
	if _, err := s.Delete(a.ID, true); err != nil {
		t.Fatal(err)
	}
	b, _, err := s.Create(CreateSpec{Title: "Replacement"}, false)
	if err != nil || b.ID == a.ID {
		t.Fatalf("reused deleted id %s: %+v %v", a.ID, b, err)
	}
	if _, err := s.Get(a.ID); err == nil {
		t.Fatal("old id resolves to unrelated task")
	}
}

func TestLongActivityDoesNotHideLaterChanges(t *testing.T) {
	s := ws(t, "")
	a, _, _ := s.Create(CreateSpec{Title: "Long activity"}, false)
	if _, _, err := s.Comment(a.ID, strings.Repeat("日", 30000), false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Comment(a.ID, "Last event", false); err != nil {
		t.Fatal(err)
	}
	evs, err := s.Events()
	if err != nil || len(evs) != 3 || evs[2].To != "Last event" {
		t.Fatalf("activity truncated after %d events", len(evs))
	}
}

func TestSearchFindsUnicodeWords(t *testing.T) {
	s := ws(t, "")
	a, _, _ := s.Create(CreateSpec{Title: "日本語の修正 café résumé"}, false)
	for _, q := range []string{"日本語", "CAFÉ", "résumé"} {
		hits, err := s.Search(q)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 1 || hits[0].Task.ID != a.ID {
			t.Errorf("search %q: %+v", q, hits)
		}
	}
}

func TestReadRejectsCorruptTaskIdentityAndMetadata(t *testing.T) {
	for name, content := range map[string]string{
		"mismatched filename": "id: T-0002\ntitle: Test\nstatus: todo",
		"traversal id":        "id: ../config\ntitle: Test\nstatus: todo",
		"invalid status":      "id: T-0001\ntitle: Test\nstatus: invalid",
		"invalid timestamp":   "id: T-0001\ntitle: Test\nstatus: todo\ncreated: invalid",
		"invalid archived":    "id: T-0001\ntitle: Test\nstatus: todo\narchived: invalid",
	} {
		t.Run(name, func(t *testing.T) {
			s := ws(t, "")
			if err := os.WriteFile(filepath.Join(s.Root, "tasks", "T-0001.md"), []byte("---\n"+content+"\n---\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			unavailableOnRead(t, filepath.Dir(s.Root), "corrupt task was accepted")
		})
	}
}

func TestMetadataCannotInjectTaskFields(t *testing.T) {
	for _, c := range []CreateSpec{
		{Title: "User injection", Assignee: "bob\nstatus: done"},
		{Title: "Label injection", Labels: []string{"infra\narchived: true"}},
	} {
		s := ws(t, "")
		if _, _, err := s.Create(c, false); err == nil || AsError(err).Kind != KindBadInput {
			t.Errorf("unsafe metadata accepted: %+v %v", c, err)
		}
		if len(tasks(t, reopen(t, s))) != 0 {
			t.Error("invalid create changed workspace")
		}
	}
	s := ws(t, "")
	a, _, _ := s.Create(CreateSpec{Title: "Safe"}, false)
	user := "bob\nstatus: done"
	for _, p := range []Patch{{Assignee: &user}, {AddLabels: []string{"infra\narchived: true"}}} {
		if _, err := s.Update(a.ID, p); err == nil || AsError(err).Kind != KindBadInput {
			t.Errorf("unsafe patch accepted: %v", err)
		}
	}
	got, _ := reopen(t, s).Get(a.ID)
	if got.Status != "todo" || got.Archived {
		t.Fatalf("metadata changed other fields: %+v", got)
	}
}

func TestReadReportsWorkspaceReadErrors(t *testing.T) {
	for _, entry := range []string{"config", "tasks"} {
		t.Run(entry, func(t *testing.T) {
			s := ws(t, "")
			path := filepath.Join(s.Root, entry)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if entry == "config" {
				if err := os.Mkdir(path, 0o755); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(path, []byte("not a directory"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			unavailableOnRead(t, filepath.Dir(s.Root), "read error ignored")
		})
	}
}

func TestCreateRefusesExhaustedIDRange(t *testing.T) {
	s := ws(t, "")
	last := Task{ID: "T-999999", Title: "Last ID", Status: "todo", Created: s.Now(), Updated: s.Now()}
	if err := os.WriteFile(s.path(last.ID), []byte(FormatTask(last)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, created, err := s.Create(CreateSpec{Title: "Overflow"}, false); err == nil || created {
		t.Fatalf("created an unresolvable task: created=%v err=%v", created, err)
	}
	if got := tasks(t, reopen(t, s)); len(got) != 1 {
		t.Fatalf("exhausted create wrote tasks: %+v", got)
	}
}

func TestActivityReadFailuresAreNotEmptyResults(t *testing.T) {
	for _, malformed := range []bool{false, true} {
		s := ws(t, "")
		log := filepath.Join(s.Root, "activity.log")
		if malformed {
			if err := os.WriteFile(log, []byte("invalid event\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		} else if err := os.Mkdir(log, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Activity(nil, "", ""); err == nil || AsError(err).Kind != KindUnavailable {
			t.Errorf("activity error ignored: %v", err)
		}
		since := s.Now()
		if _, err := s.Query(Filter{ModifiedAfter: &since}); err == nil || AsError(err).Kind != KindUnavailable {
			t.Errorf("modified filter error ignored: %v", err)
		}
		if _, created, err := s.Create(CreateSpec{Title: "Must not lose history"}, false); err == nil || created {
			t.Errorf("created with unreadable ID history: created=%v err=%v", created, err)
		}
		if len(tasks(t, s)) != 0 {
			t.Error("failed create wrote a task")
		}
	}
}

// unavailableOnRead requires Open, or else listing every task and reading T-0001 by id, to fail as unavailable.
func unavailableOnRead(t *testing.T, dir, what string) {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		if AsError(err).Kind != KindUnavailable {
			t.Fatalf("%s: %v", what, err)
		}
		return
	}
	if _, err := s.All(); err == nil || AsError(err).Kind != KindUnavailable {
		t.Fatalf("%s by a full read: %v", what, err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("T-0001"); err == nil || AsError(err).Kind != KindUnavailable {
		t.Fatalf("%s by a read of T-0001: %v", what, err)
	}
}
