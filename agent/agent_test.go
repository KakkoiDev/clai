package agent

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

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

// zsh does not split `$ids`: one argument holds every id.
func TestIDsInOneArgument(t *testing.T) {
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
	if !strings.Contains(out, "mika") || !strings.Contains(out, "--assignee me --overdue") {
		t.Fatalf("help:\n%s", out)
	}
}
