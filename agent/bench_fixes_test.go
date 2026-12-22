package agent

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/core"
	"github.com/KakkoiDev/clai/internal/testws"
)

// 22 benchmark runs filtered with `.due!=null and .due<="..."` and counted undated tasks, which printed "due":"".
func TestMissingDueDateIsNull(t *testing.T) {
	dir := testws.New(t, 1)
	testws.Put(t, dir, core.CreateSpec{Title: "Dated", Assignee: "bob", Due: "2026-12-20"})
	const dated = `[.. | objects | select(has("due")) | select(.due!=null and .due<="2026-12-24") | .id] | join(",")`
	for _, argv := range [][]string{
		{"list", "--jq", dated}, {"list", "--full", "--jq", dated}, {"export", "--jq", dated}, {"search", "Task", "Dated", "--jq", dated},
	} {
		if out, e, code := run(t, dir, argv...); code != 0 || strings.TrimSpace(out) != `"T-0002"` {
			t.Errorf("%v: %d %q %s", argv, code, out, e)
		}
	}
	for _, argv := range [][]string{{"show", "T-0001", "--jq", ".due"}, {"raw", "get", "T-0001", "due"}, {"update", "T-0002", "--due", "none", "--jq", ".. | objects | .due"}} {
		if out, e, code := run(t, dir, argv...); code != 0 || strings.TrimSpace(out) != "null" {
			t.Errorf("%v: %d %q %s", argv, code, out, e)
		}
	}
}

func TestIDsJoinedInOneWord(t *testing.T) {
	for _, features := range []string{"all", v6} {
		feat(t, features)
		dir := testws.New(t, 3)
		for _, argv := range [][]string{
			{"move", "doing", "T-0001 T-0002"}, {"assign", "carol", "T-0001 T-0002"}, {"comment", "T-0001 T-0002", "-m", "Handover"},
			{"archive", "T-0001 T-0002"},
		} {
			if features == "all" {
				argv = append(argv, "--yes")
			}
			if _, e, code := run(t, dir, argv...); code != 0 {
				t.Errorf("%s %v: %d %s", features, argv, code, e)
			}
		}
		for _, id := range []string{"T-0001", "T-0002"} {
			if g := testws.Get(t, dir, id); g.Status != "doing" || g.Assignee != "carol" || !g.Archived || len(g.Comments) != 1 {
				t.Errorf("%s %s: %+v", features, id, g)
			}
		}
		if g := testws.Get(t, dir, "T-0003"); g.Status != "todo" || g.Archived || len(g.Comments) != 0 {
			t.Errorf("T-0003 changed: %+v", g)
		}
	}
}

func TestRepeatedCommentIsNotAddedTwice(t *testing.T) {
	feat(t, v6)
	dir := testws.New(t, 2)
	for _, argv := range [][]string{
		{"comment", "T-0001", "Checked"},
		{"comment", "T-0001", "T-0002", "-m", "Checked"},
	} {
		_, e, code := run(t, dir, argv...)
		if code != 0 {
			t.Fatalf("%v: %d %s", argv, code, e)
		}
		if len(argv) == 5 && (!strings.Contains(e, `"existing":true`) || !strings.Contains(e, "T-0001") || !strings.Contains(e, "--allow-duplicate") || strings.Contains(e, "T-0002")) {
			t.Fatalf("notice does not name the skipped task and the flag: %s", e)
		}
	}
	for _, id := range []string{"T-0001", "T-0002"} {
		if n := len(testws.Get(t, dir, id).Comments); n != 1 {
			t.Fatalf("%s has %d comments", id, n)
		}
	}
	if _, e, code := run(t, dir, "comment", "T-0001", "Checked", "--allow-duplicate"); code != 0 || len(testws.Get(t, dir, "T-0001").Comments) != 2 {
		t.Fatalf("--allow-duplicate: %d %s", code, e)
	}
}

func TestStatusOpen(t *testing.T) {
	feat(t, v6)
	dir := testws.New(t, 4)
	run(t, dir, "move", "doing", "T-0002")
	run(t, dir, "move", "blocked", "T-0003")
	run(t, dir, "move", "done", "T-0004")
	if out, e, code := run(t, dir, "list", "--status", "open", "-q"); code != 0 || out != "T-0001\nT-0002\nT-0003\n" {
		t.Fatalf("%d %q %s", code, out, e)
	}
	if _, e, code := run(t, dir, "move", "open", "T-0004"); code != 1 || !strings.Contains(e, "invalid status") {
		t.Fatalf("open is a filter, not a status to set: %d %s", code, e)
	}
	if h, _, _ := run(t, dir, "help", "list"); !strings.Contains(h, "open") {
		t.Fatalf("help does not name open:\n%s", h)
	}
}
