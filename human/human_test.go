package human

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/internal/testws"
)

func run(t *testing.T, dir string, argv ...string) (string, string, int) {
	t.Helper()
	var out, errw bytes.Buffer
	a := &app{stdin: strings.NewReader(""), out: &out, errw: &errw, cwd: dir}
	code := a.run(argv)
	return out.String(), errw.String(), code
}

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
}

// H1/12: `tsk move T-0022 doing`, `tsk assign T-0005 bob`.
func TestValueAfterIDs(t *testing.T) {
	dir := testws.New(t, 2)
	if _, e, code := run(t, dir, "move", "T-0001", "doing"); code != 0 || testws.Get(t, dir, "T-0001").Status != "doing" {
		t.Fatalf("move: %d %s", code, e)
	}
	if _, e, code := run(t, dir, "assign", "T-0002", "carol"); code != 0 || testws.Get(t, dir, "T-0002").Assignee != "carol" {
		t.Fatalf("assign: %d %s", code, e)
	}
}

// clig: suggest the command, do not run it.
func TestGuessedCommandSuggestsCanonical(t *testing.T) {
	dir := testws.New(t, 1)
	_, e, code := run(t, dir, "done", "T-0001")
	if code != 2 || !strings.Contains(e, "tsk move done T-0001") {
		t.Fatalf("%d %q", code, e)
	}
	if testws.Get(t, dir, "T-0001").Status == "done" {
		t.Fatal("ran the guessed command")
	}
	_, e, code = run(t, dir, "comment", "list", "T-0001")
	if code != 2 || !strings.Contains(e, "tsk show T-0001") {
		t.Fatalf("comment list: %d %q", code, e)
	}
}

func TestDeleteAcceptsYes(t *testing.T) {
	dir := testws.New(t, 1)
	if _, e, code := run(t, dir, "delete", "T-0001", "--yes"); code != 0 {
		t.Fatalf("%d %s", code, e)
	}
}

func TestUnknownFlagSuggestsCanonicalForAlias(t *testing.T) {
	dir := testws.New(t, 1)
	_, e, code := run(t, dir, "activity", "--since", "monday")
	if code != 2 || !strings.Contains(e, "--modified-after") {
		t.Fatalf("%d %q", code, e)
	}
}

func TestSearchAcceptsAll(t *testing.T) {
	dir := testws.New(t, 2)
	if _, e, code := run(t, dir, "search", "task", "--all"); code != 0 {
		t.Fatalf("%d %s", code, e)
	}
}

func TestQuietIsNotTruncated(t *testing.T) {
	dir := testws.New(t, 25)
	out, _, _ := run(t, dir, "list", "-q")
	if n := strings.Count(out, "\n"); n != 25 {
		t.Fatalf("got %d ids", n)
	}
}

func TestHelpNamesCurrentUser(t *testing.T) {
	dir := testws.New(t, 1)
	out, _, _ := run(t, dir)
	if !strings.Contains(out, "alice") || !strings.Contains(out, "--assignee me --overdue") {
		t.Fatalf("help:\n%s", out)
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

// `comment ID ID -m TEXT` commented the first id and silently ignored the rest. It now refuses and changes nothing;
// without -m the words after the id are still the comment text.
func TestCommentRefusesExtraIDs(t *testing.T) {
	dir := testws.New(t, 2)
	if _, e, code := run(t, dir, "comment", "T-0001", "T-0002", "-m", "hi"); code == 0 || !strings.Contains(e, "one task id") {
		t.Fatalf("comment with two ids: code %d %s", code, e)
	}
	if g := testws.Get(t, dir, "T-0001"); len(g.Comments) != 0 {
		t.Fatalf("T-0001 changed: %+v", g.Comments)
	}
	if _, e, code := run(t, dir, "comment", "T-0001", "looks", "good"); code != 0 || len(testws.Get(t, dir, "T-0001").Comments) != 1 {
		t.Fatalf("comment text as words: code %d %s", code, e)
	}
}
