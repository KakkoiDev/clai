package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/core"
	"github.com/KakkoiDev/clai/internal/testws"
)

// L4-3: `.created` on a comment is null in jq; the run picked wrong owners with no sign of it.
// L4-4: the day's changes from every person, with no way to ask for one person's.
// L3-8, L4-8: triage proposed an owner named only in the description, without saying so.
// L3-10: the ids printed by one command were retyped by hand into the next.
// L4-14: "my open tasks" answered over the whole board; the list did not say how many were mine.
// Help names the JSON fields, so a jq filter can use the right ones.
func TestJQUnknownFieldNotice(t *testing.T) {
	feat(t, bench)
	dir := testws.New(t, 1)
	testws.Put(t, dir, core.CreateSpec{Title: "Talked", Assignee: "erin"}, "first")
	_, e, code := run(t, dir, "list", "--full", "--jq", `.items[] | .comments[] | {a: .author, t: .created} | .a`)
	if code != 0 {
		t.Fatalf("code %d: %s", code, e)
	}
	var n struct {
		Notice struct {
			Unknown []string `json:"unknown_fields"`
			Known   []string `json:"fields"`
		} `json:"notice"`
	}
	if err := json.Unmarshal([]byte(e), &n); err != nil {
		t.Fatalf("no notice: %q", e)
	}
	if strings.Join(n.Notice.Unknown, ",") != "created" {
		t.Fatalf("unknown %v", n.Notice.Unknown)
	}
	if !strings.Contains(strings.Join(n.Notice.Known, ","), "at") {
		t.Fatalf("known fields %v", n.Notice.Known)
	}
	if _, e, _ := run(t, dir, "list", "--full", "--jq", `.items[] | .comments[] | {a: .author} | .a`); e != "" {
		t.Fatalf("notice for known fields: %s", e)
	}
}

func TestHelpNamesJSONFields(t *testing.T) {
	feat(t, bench)
	dir := testws.New(t, 0)
	for cmd, want := range map[string]string{"show": "comments[]: at, author, text", "activity": "at, id, actor, field, from, to"} {
		if out, _, _ := run(t, dir, "help", cmd); !strings.Contains(out, want) {
			t.Fatalf("help %s lacks %q:\n%s", cmd, want, out)
		}
	}
}

func TestJQFieldPathsAndProjections(t *testing.T) {
	data := map[string]any{"created": "task date", "comments": []any{map[string]any{"at": "comment date", "author": "alice"}}}
	for expr, want := range map[string]string{
		`.created`: "", `.comments[].at`: "", `.comments[] | .created // .at`: "created",
		`.comments[] | {"a": .author} | .a`: "", `.comments[] | {author} | .author`: "",
		`".madeup"`: "", `.comments[] | map(.anything)`: "",
	} {
		got, _ := unknownFields(expr, data)
		if strings.Join(got, ",") != want {
			t.Errorf("%s: %v want %s", expr, got, want)
		}
	}
}
