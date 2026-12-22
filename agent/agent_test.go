package agent

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/internal/spec"
	"github.com/KakkoiDev/clai/internal/testws"
)

func run(t *testing.T, dir string, argv ...string) (string, string, int) {
	t.Helper()
	var out, errw bytes.Buffer
	a := &app{out: &out, errw: &errw, cwd: dir}
	code := a.run(argv)
	return out.String(), errw.String(), code
}

// `$(tsk list -q)` feeds ids to another command, so -q prints plain lines when piped.
func TestQuietPrintsPlainIDs(t *testing.T) {
	dir := testws.New(t, 2)
	out, _, _ := run(t, dir, "list", "-q")
	if out != "T-0001\nT-0002\n" {
		t.Fatalf("got %q", out)
	}
}

// ids for piping are never cut at the default page size.
func TestQuietIsNotTruncated(t *testing.T) {
	dir := testws.New(t, 25)
	out, _, _ := run(t, dir, "list", "-q")
	if n := strings.Count(out, "\n"); n != 25 {
		t.Fatalf("got %d ids", n)
	}
}

// Task 02: `| head` and `| grep` drop a stderr notice; the total lives in stdout, first line.
func TestListTotalInStdoutFirstLine(t *testing.T) {
	dir := testws.New(t, 25)
	out, _, _ := run(t, dir, "list")
	first := strings.SplitN(out, "\n", 2)[0]
	if !strings.Contains(first, `"total":25`) || !strings.Contains(first, "--all") {
		t.Fatalf("first line %q", first)
	}
	var env struct {
		Total    int               `json:"total"`
		Returned int               `json:"returned"`
		Items    []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatal(err)
	}
	if env.Total != 25 || env.Returned != 20 || len(env.Items) != 20 {
		t.Fatalf("%+v", env)
	}
}

// One task per line: head -N shows N tasks, grep -c '"id"' counts tasks.
func TestListOneTaskPerLine(t *testing.T) {
	dir := testws.New(t, 3)
	out, _, _ := run(t, dir, "list")
	n := 0
	for _, l := range strings.Split(out, "\n") {
		n += strings.Count(l, `"id"`)
		if strings.Count(l, `"id"`) > 1 {
			t.Fatalf("two tasks on one line: %q", l)
		}
	}
	if n != 3 || strings.Count(out, "\n") > 6 {
		t.Fatalf("%d ids over %d lines:\n%s", n, strings.Count(out, "\n"), out)
	}
}

// feat compiles in only the named v3 changes for one test.
func feat(t *testing.T, f string) {
	old := Features
	Features = f
	t.Cleanup(func() { Features = old })
}

// zsh does not split `$ids`: one argument holds every id.
func TestIDsInOneArgument(t *testing.T) {
	feat(t, "")
	dir := testws.New(t, 3)
	if _, e, code := run(t, dir, "archive", "T-0001 T-0002\nT-0003"); code != 0 {
		t.Fatalf("code %d: %s", code, e)
	}
	for _, id := range []string{"T-0001", "T-0002", "T-0003"} {
		if !testws.Get(t, dir, id).Archived {
			t.Fatalf("%s not archived", id)
		}
	}
	if _, e, code := run(t, dir, "assign", "none", "T-0001 T-0002"); code != 0 {
		t.Fatalf("assign code %d: %s", code, e)
	}
}

func TestGuessedCommands(t *testing.T) {
	dir := testws.New(t, 2)
	if _, e, code := run(t, dir, "done", "T-0001"); code != 0 || testws.Get(t, dir, "T-0001").Status != "done" {
		t.Fatalf("done: %d %s", code, e)
	}
	if _, e, code := run(t, dir, "label", "add", "T-0001", "q1"); code != 0 || !testws.Get(t, dir, "T-0001").HasLabel("q1") {
		t.Fatalf("label add: %d %s", code, e)
	}
	if _, e, code := run(t, dir, "label", "T-0002", "q2"); code != 0 || !testws.Get(t, dir, "T-0002").HasLabel("q2") {
		t.Fatalf("label: %d %s", code, e)
	}
	for _, argv := range [][]string{{"comment", "list", "T-0001"}, {"comments", "T-0001"}} {
		out, e, code := run(t, dir, argv...)
		if code != 0 || !strings.Contains(out, `"T-0001"`) {
			t.Fatalf("%v: %d %s", argv, code, e)
		}
	}
	if n := len(testws.Get(t, dir, "T-0001").Comments); n != 0 {
		t.Fatalf("reading comments added %d", n)
	}
}

func TestSearchAcceptsAll(t *testing.T) {
	dir := testws.New(t, 2)
	if _, e, code := run(t, dir, "search", "task", "--all"); code != 0 {
		t.Fatalf("%d %s", code, e)
	}
}

// H2: "my" tasks; help says who "me" is.
func TestHelpNamesCurrentUser(t *testing.T) {
	dir := testws.New(t, 1)
	out, _, _ := run(t, dir)
	if !strings.Contains(out, "alice") || !strings.Contains(out, "--assignee me --overdue") {
		t.Fatalf("help:\n%s", out)
	}
}

// v3 guide: one call gives a task-oriented cheat sheet; every command in it exists.
func TestGuide(t *testing.T) {
	dir := testws.New(t, 1)
	out, e, code := run(t, dir, "guide")
	if code != 0 {
		t.Fatalf("code %d: %s", code, e)
	}
	ls := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(ls) > 30 {
		t.Fatalf("%d lines", len(ls))
	}
	for _, want := range []string{"--assignee me", "--dry-run", "--if-not-exists", "tsk activity", "tsk comment", "-q", "tsk delete"} {
		if !strings.Contains(out, want) {
			t.Fatalf("guide lacks %q:\n%s", want, out)
		}
	}
	for _, l := range ls {
		i := strings.Index(l, "tsk ")
		if i < 0 {
			continue
		}
		name := strings.Fields(l[i+4:])[0]
		if _, ok := spec.Lookup(name, true); !ok {
			t.Fatalf("guide names unknown command %q in %q", name, l)
		}
	}
	help, _, _ := run(t, dir)
	if !strings.Contains(strings.SplitN(help, "\n", 2)[0], "tsk guide") {
		t.Fatalf("help first line lacks tsk guide:\n%s", help)
	}
}

func lastLine(s string) string {
	ls := strings.Split(strings.TrimRight(s, "\n"), "\n")
	return ls[len(ls)-1]
}

// v3 totals: list-shaped output also ends with the totals and a next command, and stays one JSON value.
func TestListsEndWithTotalsAndNext(t *testing.T) {
	dir := testws.New(t, 25)
	run(t, dir, "comment", "T-0003", "first note")
	for _, c := range []struct {
		argv []string
		want []string
	}{
		{[]string{"list"}, []string{`"total":25`, `"returned":20`, `"next":"tsk list --all --cursor 20"`}},
		{[]string{"list", "--text", "Task 3"}, []string{`"total":1`, `"next":"tsk show T-0003"`}},
		{[]string{"list", "--assignee", "carol"}, []string{`"total":0`, `"next":"`}},
		{[]string{"search", "note"}, []string{`"total":1`, `"next":"tsk show T-0003"`}},
		{[]string{"activity", "--all"}, []string{`"total":26`, `"next":"`}},
	} {
		out, e, code := run(t, dir, c.argv...)
		if code != 0 {
			t.Fatalf("%v: %d %s", c.argv, code, e)
		}
		end := lastLine(out)
		for _, w := range c.want {
			if !strings.Contains(end, w) {
				t.Fatalf("%v: last line %q lacks %s", c.argv, end, w)
			}
		}
		var v map[string]any
		if err := json.Unmarshal([]byte(out), &v); err != nil {
			t.Fatalf("%v: not one JSON value: %v\n%s", c.argv, err, out)
		}
	}
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			m[p] = string(b)
		}
		return nil
	})
	return m
}

// v3 preview: --dry-run on every write shows field from/to and writes nothing.
func TestDryRunOnEveryWrite(t *testing.T) {
	dir := testws.New(t, 3)
	before := snapshot(t, dir)
	for _, c := range []struct {
		argv []string
		want []string
	}{
		{[]string{"update", "T-0001", "--status", "doing", "--due", "2026-12-24", "--dry-run"}, []string{`"field":"status"`, `"from":"todo"`, `"to":"doing"`, `"to":"2026-12-24"`}},
		{[]string{"move", "done", "T-0001", "T-0002", "--dry-run"}, []string{`"id":"T-0001"`, `"id":"T-0002"`, `"to":"done"`}},
		{[]string{"assign", "dave", "T-0003", "--dry-run"}, []string{`"from":"bob"`, `"to":"dave"`}},
		{[]string{"comment", "T-0001", "hello", "--dry-run"}, []string{`"field":"comment"`, `"to":"hello"`}},
		{[]string{"archive", "T-0002", "--dry-run"}, []string{`"field":"archived"`, `"to":"true"`}},
		{[]string{"create", "New thing", "--assignee", "me", "--dry-run"}, []string{`"field":"created"`, `"id":"T-0004"`}},
		{[]string{"delete", "T-0003", "--dry-run"}, []string{`"field":"deleted"`, `"from":"Task 3"`}},
		{[]string{"bulk", "update", "--assignee", "bob", "--set-status", "blocked", "--dry-run"}, []string{`"id":"T-0003"`, `"to":"blocked"`}},
	} {
		out, e, code := run(t, dir, c.argv...)
		if code != 0 {
			t.Fatalf("%v: %d %s", c.argv, code, e)
		}
		if !strings.Contains(out, `"dry_run":true`) || !strings.Contains(out, `"run":"tsk `) {
			t.Fatalf("%v: %s", c.argv, out)
		}
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Fatalf("%v: lacks %s:\n%s", c.argv, w, out)
			}
		}
		if strings.Contains(out, "--dry-run") {
			t.Fatalf("%v: run command keeps --dry-run: %s", c.argv, out)
		}
	}
	after := snapshot(t, dir)
	if len(after) != len(before) {
		t.Fatalf("files %d -> %d", len(before), len(after))
	}
	for p, b := range before {
		if after[p] != b {
			t.Fatalf("%s changed", p)
		}
	}
}

// The commit-then-timeout fault must not fire on a preview: the real write after it still sees the fault.
func TestDryRunDoesNotConsumeFault(t *testing.T) {
	dir := testws.New(t, 1)
	os.WriteFile(filepath.Join(dir, ".tsk", "config"), []byte("user: alice\nclock: 2026-12-17T10:00:00Z\nfault: commit-then-timeout\n"), 0o644)
	if _, e, code := run(t, dir, "comment", "T-0001", "x", "--dry-run"); code != 0 {
		t.Fatalf("dry run: %d %s", code, e)
	}
	if _, _, code := run(t, dir, "comment", "T-0001", "x"); code != 5 {
		t.Fatalf("real write after preview: code %d, want 5 (timeout)", code)
	}
}

// With no v3 change compiled in, the binary behaves as v2.
func TestFeaturesOffIsV2(t *testing.T) {
	feat(t, "")
	dir := testws.New(t, 3)
	if _, _, code := run(t, dir, "guide"); code != 1 {
		t.Fatalf("guide exists with features off")
	}
	for _, w := range []string{"guide", "gide"} {
		if _, e, _ := run(t, dir, w); strings.Contains(e, "did_you_mean") {
			t.Fatalf("%s suggests a command that is compiled out: %s", w, e)
		}
	}
	if help, _, _ := run(t, dir); strings.Contains(help, "guide") {
		t.Fatalf("help mentions guide:\n%s", help)
	}
	if out, _, _ := run(t, dir, "list"); lastLine(out) != "]}" {
		t.Fatalf("list tail %q", lastLine(out))
	}
	if out, _, _ := run(t, dir, "search", "task"); !strings.HasPrefix(out, "[") {
		t.Fatalf("search not a bare array: %s", out)
	}
	if out, _, _ := run(t, dir, "activity"); !strings.HasPrefix(out, "[") {
		t.Fatalf("activity not a bare array: %s", out)
	}
	if _, _, code := run(t, dir, "update", "T-0001", "--status", "doing", "--dry-run"); code != 1 {
		t.Fatalf("update accepts --dry-run with features off")
	}
	if out, _, _ := run(t, dir, "bulk", "update", "--assignee", "bob", "--set-status", "blocked", "--dry-run"); !strings.Contains(out, `"would_update"`) {
		t.Fatalf("bulk dry run not v2: %s", out)
	}
	if _, e, code := run(t, dir, "archive", "T-0001", "T-0002"); code != 0 {
		t.Fatalf("multi-id archive refused: %s", e)
	}
}

// Each change can be compiled in alone.
func TestFeaturesOneAtATime(t *testing.T) {
	dir := testws.New(t, 3)
	feat(t, "guide")
	g, _, code := run(t, dir, "guide")
	if code != 0 {
		t.Fatal("guide off with Features=guide")
	}
	if strings.Contains(g, "to any write") || strings.Contains(g, "last line") || strings.Contains(g, "need --yes") {
		t.Fatalf("guide-only build teaches features it lacks:\n%s", g)
	}
	for _, l := range strings.Split(g, "\n") {
		if strings.Contains(l, "--dry-run") && !strings.Contains(l, "tsk bulk") {
			t.Fatalf("guide-only build teaches --dry-run outside bulk: %q", l)
		}
	}
	feat(t, "all")
	if g, _, _ := run(t, dir, "guide"); !strings.Contains(g, "need --yes") || !strings.Contains(g, "last line") {
		t.Fatalf("full guide lacks confirm or end notes:\n%s", g)
	}
	feat(t, "guide")
	if out, _, _ := run(t, dir, "list"); lastLine(out) != "]}" {
		t.Fatal("end on with Features=guide")
	}
	feat(t, "end")
	if out, _, _ := run(t, dir, "list"); !strings.Contains(lastLine(out), `"end"`) {
		t.Fatal("end off with Features=end")
	}
	if _, _, code := run(t, dir, "update", "T-0001", "--status", "doing", "--dry-run"); code != 1 {
		t.Fatal("dryrun on with Features=end")
	}
	feat(t, "dryrun")
	if out, _, code := run(t, dir, "update", "T-0001", "--status", "doing", "--dry-run"); code != 0 || !strings.Contains(out, `"dry_run":true`) {
		t.Fatal("dryrun off with Features=dryrun")
	}
	if _, _, code := run(t, dir, "guide"); code != 1 {
		t.Fatal("guide on with Features=dryrun")
	}
}

// v3 confirm: a write that touches several tasks echoes them and writes nothing until --yes.
func TestConfirmBeforeMultiTaskWrite(t *testing.T) {
	feat(t, "confirm")
	dir := testws.New(t, 3)
	before := snapshot(t, dir)
	for _, argv := range [][]string{
		{"archive", "T-0001", "T-0002"},
		{"move", "done", "T-0001 T-0002"},
		{"assign", "dave", "T-0001", "T-0003"},
		{"bulk", "update", "--assignee", "bob", "--set-status", "blocked"},
	} {
		_, e, code := run(t, dir, argv...)
		if code != 1 || !strings.Contains(e, "--yes") || !strings.Contains(e, "T-0001") {
			t.Fatalf("%v: code %d stderr %s", argv, code, e)
		}
	}
	after := snapshot(t, dir)
	for p, b := range before {
		if after[p] != b {
			t.Fatalf("%s changed without --yes", p)
		}
	}
	if _, e, code := run(t, dir, "archive", "T-0001"); code != 0 {
		t.Fatalf("single-task write needs confirm: %s", e)
	}
	if _, e, code := run(t, dir, "move", "done", "T-0002", "T-0003", "--yes"); code != 0 || testws.Get(t, dir, "T-0003").Status != "done" {
		t.Fatalf("--yes refused: %s", e)
	}
	if _, e, code := run(t, dir, "bulk", "update", "--assignee", "bob", "--set-status", "blocked", "--yes"); code != 0 {
		t.Fatalf("bulk --yes refused: %s", e)
	}
}

// v3 me: line 1 of list names the current user and today, so "my" needs no help call.
func TestListHeaderNamesUser(t *testing.T) {
	dir := testws.New(t, 3)
	feat(t, "me")
	out, _, _ := run(t, dir, "list")
	first := strings.SplitN(out, "\n", 2)[0]
	if !strings.Contains(first, `"you":"alice"`) || !strings.Contains(first, `"today":"2026-12-17 Thursday"`) {
		t.Fatalf("first line %q", first)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	feat(t, "")
	if out, _, _ := run(t, dir, "list"); strings.Contains(out, `"you"`) {
		t.Fatalf("me on with features off: %s", out)
	}
}

// v3 hint: bare help, per-command help and every error name the next step: tsk guide.
func TestNextHintToGuide(t *testing.T) {
	dir := testws.New(t, 1)
	feat(t, "guide,hint")
	help, _, _ := run(t, dir)
	if !strings.Contains(lastLine(help), "tsk guide") {
		t.Fatalf("help last line %q", lastLine(help))
	}
	if h, _, _ := run(t, dir, "list", "--help"); !strings.Contains(lastLine(h), "tsk guide") {
		t.Fatalf("list --help last line %q", lastLine(h))
	}
	for _, argv := range [][]string{{"nosuch"}, {"list", "--nosuch"}, {"show", "T-9999"}, {"update", "T-0001"}} {
		_, e, code := run(t, dir, argv...)
		if code == 0 || !strings.Contains(e, `"next":"tsk guide`) {
			t.Fatalf("%v: code %d stderr %s", argv, code, e)
		}
	}
	feat(t, "guide")
	if _, e, _ := run(t, dir, "nosuch"); strings.Contains(e, `"next"`) {
		t.Fatalf("hint on with Features=guide: %s", e)
	}
	if h, _, _ := run(t, dir, "list", "--help"); strings.Contains(h, "tsk guide") {
		t.Fatalf("list --help mentions guide with Features=guide")
	}
}

// v3 onearg: `set -- $pair` in zsh passes "T-0002 T-0001" as one word; archiving both kept tasks silently was the
// dedupe failure. Space-joined ids in one argument are refused on writes; newline-joined ($(tsk list -q)) still split.
func TestSpaceJoinedIDsRefused(t *testing.T) {
	dir := testws.New(t, 3)
	feat(t, "onearg")
	_, out, code := run(t, dir, "archive", "T-0002 T-0001")
	if code == 0 || !strings.Contains(out, "bad_input") || !strings.Contains(out, "tsk archive T-0002 T-0001") {
		t.Fatalf("code %d: %s", code, out)
	}
	for _, id := range []string{"T-0001", "T-0002"} {
		if testws.Get(t, dir, id).Archived {
			t.Fatalf("%s archived despite refusal", id)
		}
	}
	if _, e, code := run(t, dir, "archive", "T-0001\nT-0002"); code != 0 {
		t.Fatalf("newline-joined ids refused: %d %s", code, e)
	}
	feat(t, "")
	if _, e, code := run(t, dir, "archive", "T-0003 T-0002"); code != 0 || !testws.Get(t, dir, "T-0003").Archived {
		t.Fatalf("v2 split broken: %d %s", code, e)
	}
}

// v3 manyc: one comment on many tasks in one call (a 178-task handover timed out at one call per comment). v2 comments
// only the first id and silently ignores the rest.
func TestCommentOnManyTasks(t *testing.T) {
	dir := testws.New(t, 3)
	feat(t, "manyc")
	if _, e, code := run(t, dir, "comment", "T-0001", "T-0002", "-m", "Handover from erin"); code != 0 {
		t.Fatalf("code %d: %s", code, e)
	}
	for _, id := range []string{"T-0001", "T-0002"} {
		cs := testws.Get(t, dir, id).Comments
		if len(cs) == 0 || cs[len(cs)-1].Text != "Handover from erin" {
			t.Fatalf("%s comments %v", id, cs)
		}
	}
	if len(testws.Get(t, dir, "T-0003").Comments) != 0 {
		t.Fatalf("T-0003 commented")
	}
	if out, _, _ := run(t, dir, "comment", "--help"); !strings.Contains(out, "tsk comment ID... -m TEXT") {
		t.Fatalf("help does not show many ids:\n%s", out)
	}
	feat(t, "")
	run(t, dir, "comment", "T-0003", "T-0001", "-m", "v2")
	if cs := testws.Get(t, dir, "T-0001").Comments; cs[len(cs)-1].Text == "v2" {
		t.Fatalf("features off should comment only the first id, as v2 does")
	}
	if out, _, _ := run(t, dir, "comment", "--help"); strings.Contains(out, "ID...") {
		t.Fatalf("v2 help changed:\n%s", out)
	}
}

// v3 manyu: one update on many tasks in one call (200 per-task due changes timed out at L4). v2 updates only the
// first id and silently ignores the rest.
func TestUpdateManyTasks(t *testing.T) {
	dir := testws.New(t, 3)
	feat(t, "manyu")
	if _, e, code := run(t, dir, "update", "T-0001", "T-0002", "--due", "2027-01-15", "--add-label", "x"); code != 0 {
		t.Fatalf("code %d: %s", code, e)
	}
	for _, id := range []string{"T-0001", "T-0002"} {
		if g := testws.Get(t, dir, id); g.Due != "2027-01-15" || !strings.Contains(strings.Join(g.Labels, ","), "x") {
			t.Fatalf("%s due %s labels %v", id, g.Due, g.Labels)
		}
	}
	if testws.Get(t, dir, "T-0003").Due == "2027-01-15" {
		t.Fatalf("T-0003 updated")
	}
	if out, _, _ := run(t, dir, "update", "--help"); !strings.Contains(out, "tsk update ID... --due DATE") {
		t.Fatalf("help does not show many ids:\n%s", out)
	}
	feat(t, "")
	run(t, dir, "update", "T-0003", "T-0001", "--due", "2027-02-01")
	if testws.Get(t, dir, "T-0001").Due == "2027-02-01" {
		t.Fatalf("features off should update only the first id, as v2 does")
	}
}

// Help reads only the config, not every task file: on a large board the header costs no task read.
func TestHelpReadsNoTaskFile(t *testing.T) {
	dir := testws.New(t, 1)
	if err := os.WriteFile(filepath.Join(dir, ".tsk", "tasks", "T-0002.md"), []byte("not a task"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, _ := run(t, dir)
	if !strings.Contains(out, "You are alice") {
		t.Fatalf("help read the task files:\n%s", out)
	}
}
