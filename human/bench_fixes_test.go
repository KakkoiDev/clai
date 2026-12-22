package human

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/core"
	"github.com/KakkoiDev/clai/internal/testws"
)

func TestJSONMissingDueDateIsNull(t *testing.T) {
	dir := testws.New(t, 1)
	testws.Put(t, dir, core.CreateSpec{Title: "Dated", Due: "2026-12-20"})
	for _, argv := range [][]string{{"list", "--json"}, {"export"}} {
		out, e, code := run(t, dir, argv...)
		var ts []map[string]any
		if err := json.Unmarshal([]byte(out), &ts); err != nil || code != 0 || len(ts) != 2 {
			t.Fatalf("%v: %d %v %s", argv, code, err, e)
		}
		if ts[0]["due"] != nil || ts[1]["due"] != "2026-12-20" {
			t.Errorf("%v: due %v and %v", argv, ts[0]["due"], ts[1]["due"])
		}
	}
	if out, _, _ := run(t, dir, "show", "T-0001"); strings.Contains(out, "null") {
		t.Fatalf("text output changed:\n%s", out)
	}
}

func TestRepeatedCommentIsNotAddedTwice(t *testing.T) {
	dir := testws.New(t, 1)
	run(t, dir, "comment", "T-0001", "Checked")
	out, e, code := run(t, dir, "comment", "T-0001", "Checked")
	if code != 0 || len(testws.Get(t, dir, "T-0001").Comments) != 1 {
		t.Fatalf("%d %q %q", code, out, e)
	}
	if strings.Contains(out, "Commented") || !strings.Contains(e, "--allow-duplicate") {
		t.Fatalf("does not say that nothing was added: %q %q", out, e)
	}
	if out, _, code := run(t, dir, "comment", "T-0001", "Checked", "--json"); code != 0 || !json.Valid([]byte(out)) {
		t.Fatalf("--json: %d %q", code, out)
	}
	if out, e, code := run(t, dir, "comment", "T-0001", "Checked", "--allow-duplicate"); code != 0 || len(testws.Get(t, dir, "T-0001").Comments) != 2 {
		t.Fatalf("--allow-duplicate: %d %q %q", code, out, e)
	}
}

func TestStatusOpen(t *testing.T) {
	dir := testws.New(t, 4)
	run(t, dir, "move", "doing", "T-0002")
	run(t, dir, "move", "blocked", "T-0003")
	run(t, dir, "move", "done", "T-0004")
	if out, e, code := run(t, dir, "list", "--status", "open", "-q"); code != 0 || out != "T-0001\nT-0002\nT-0003\n" {
		t.Fatalf("%d %q %s", code, out, e)
	}
	if _, e, code := run(t, dir, "move", "open", "T-0004"); code != 2 || !strings.Contains(e, "invalid status") {
		t.Fatalf("open is a filter, not a status to set: %d %s", code, e)
	}
	if h, _, _ := run(t, dir, "help", "list"); !strings.Contains(h, "open") {
		t.Fatalf("help does not name open:\n%s", h)
	}
}
