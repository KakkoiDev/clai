package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/internal/args"
	"github.com/KakkoiDev/clai/internal/spec"
	"github.com/KakkoiDev/clai/internal/testws"
)

const v6 = "me,onearg,manyc,topics,outfile"

func TestDocsIndexListsBasicsAndTopicsOnly(t *testing.T) {
	feat(t, v6)
	dir := testws.New(t, 1)
	idx, e, code := run(t, dir, "docs", "agents", "--index")
	if code != 0 {
		t.Fatalf("code %d: %s", code, e)
	}
	for _, tp := range topics {
		if !strings.Contains(idx, "`"+tp.Name+"`") {
			t.Errorf("index lacks topic %s", tp.Name)
		}
	}
	for _, w := range []string{"Exit codes", "--jq", "-o FILE", "tsk docs agents TOPIC"} {
		if !strings.Contains(idx, w) {
			t.Errorf("index lacks %q", w)
		}
	}
	if strings.Contains(idx, "## tsk ") {
		t.Error("index prints command sections")
	}
	full, _, _ := run(t, dir, "docs", "agents")
	if len(idx)*2 > len(full) {
		t.Errorf("index is %d bytes, full reference %d", len(idx), len(full))
	}
}

func TestDocsTopicPrintsOnlyItsCommands(t *testing.T) {
	feat(t, v6)
	dir := testws.New(t, 1)
	for _, tp := range topics {
		out, e, code := run(t, dir, "docs", "agents", tp.Name)
		if code != 0 {
			t.Fatalf("%s: code %d: %s", tp.Name, code, e)
		}
		in := map[string]bool{}
		for _, c := range tp.Commands {
			in[c] = true
		}
		for _, c := range spec.Commands {
			if has := strings.Contains(out, "## tsk "+c.Name+" "); has != in[c.Name] {
				t.Errorf("topic %s: section for %s present=%v, want %v", tp.Name, c.Name, has, in[c.Name])
			}
		}
	}
}

// The full reference is reachable by topic: no command is left out or listed twice.
func TestEveryCommandHasOneTopic(t *testing.T) {
	n := map[string]int{}
	for _, tp := range topics {
		for _, c := range tp.Commands {
			n[c]++
		}
	}
	for _, c := range spec.Commands {
		want := 1
		if c.Name == "docs" || c.Name == "help" || c.Name == "guide" {
			want = 0
		}
		if n[c.Name] != want {
			t.Errorf("%s is in %d topics, want %d", c.Name, n[c.Name], want)
		}
		delete(n, c.Name)
	}
	for c := range n {
		t.Errorf("topic names unknown command %q", c)
	}
}

func TestDocsUnknownTopicSuggests(t *testing.T) {
	feat(t, v6)
	dir := testws.New(t, 1)
	_, e, code := run(t, dir, "docs", "agents", "find-task")
	if code != 1 || !strings.Contains(e, `"did_you_mean":["find-tasks"]`) || !strings.Contains(e, "tsk docs agents --index") {
		t.Fatalf("code %d: %s", code, e)
	}
	if _, _, code := run(t, dir, "docs", "agents", "find-tasks", "extra"); code != 1 {
		t.Fatal("extra argument ignored")
	}
}

func TestUsageRoutesToTopics(t *testing.T) {
	feat(t, v6)
	dir := testws.New(t, 1)
	if out, _, _ := run(t, dir); !strings.Contains(out, "tsk docs agents --index") {
		t.Fatalf("usage does not name the index:\n%s", out)
	}
}

func TestOutputWritesResultToFile(t *testing.T) {
	feat(t, v6)
	dir := testws.New(t, 3)
	for _, argv := range [][]string{{"list"}, {"show", "T-0001"}, {"search", "task"}, {"activity"}, {"export"}, {"triage"}, {"standup"}, {"list", "-q"}, {"list", "--jq", ".total"}} {
		want, _, _ := run(t, dir, argv...)
		for _, fl := range []string{"-o", "--output"} {
			f := filepath.Join(t.TempDir(), "out.json")
			out, e, code := run(t, dir, append(append([]string{}, argv...), fl, f)...)
			if code != 0 || out != "" {
				t.Fatalf("%v %s: code %d stdout %q stderr %s", argv, fl, code, out, e)
			}
			b, err := os.ReadFile(f)
			if err != nil || string(b) != want {
				t.Fatalf("%v: file %q, want %q (%v)", argv, b, want, err)
			}
			var n struct {
				Notice struct{ Status, Path string }
			}
			if err := json.Unmarshal([]byte(lastLine(e)), &n); err != nil || n.Notice.Status != "written" || n.Notice.Path != f {
				t.Fatalf("%v: notice %q (%v)", argv, e, err)
			}
		}
	}
}

func TestOutputRelativePathIsInWorkingDirectory(t *testing.T) {
	feat(t, v6)
	dir := testws.New(t, 1)
	if _, e, code := run(t, dir, "export", "-o", "all.json"); code != 0 {
		t.Fatal(e)
	}
	if _, err := os.Stat(filepath.Join(dir, "all.json")); err != nil {
		t.Fatal(err)
	}
}

// A failed command leaves an existing file as it was.
func TestOutputUntouchedOnError(t *testing.T) {
	feat(t, v6)
	dir := testws.New(t, 1)
	f := filepath.Join(t.TempDir(), "keep.json")
	os.WriteFile(f, []byte("old"), 0o600)
	if _, _, code := run(t, dir, "show", "T-9999", "-o", f); code != 3 {
		t.Fatalf("code %d", code)
	}
	if b, _ := os.ReadFile(f); string(b) != "old" {
		t.Fatalf("file now %q", b)
	}
	if _, e, code := run(t, dir, "list", "-o", filepath.Join(dir, "absent", "x.json")); code != exitUnavailable || !strings.Contains(e, "absent") {
		t.Fatalf("code %d: %s", code, e)
	}
}

// `-o json` is a format in kubectl and gh; here it would create a file named json.
func TestOutputRejectsFormatName(t *testing.T) {
	feat(t, v6)
	dir := testws.New(t, 1)
	for _, v := range []string{"json", "table"} {
		_, e, code := run(t, dir, "list", "-o", v)
		if code != 1 || !strings.Contains(e, "--format "+v) {
			t.Fatalf("code %d: %s", code, e)
		}
		if _, err := os.Stat(filepath.Join(dir, v)); err == nil {
			t.Fatalf("created a file named %s", v)
		}
	}
}

// Writes do not take -o: the change must not depend on whether a file can be written.
func TestOutputNotOnWrites(t *testing.T) {
	feat(t, v6)
	dir := testws.New(t, 1)
	before := snapshot(t, dir)
	if _, _, code := run(t, dir, "move", "done", "T-0001", "-o", "x.json"); code != 1 {
		t.Fatalf("code %d", code)
	}
	after := snapshot(t, dir)
	for k, v := range before {
		if after[k] != v {
			t.Fatalf("%s changed", k)
		}
	}
}

func TestTopicsAndOutfileOffKeepOldSurface(t *testing.T) {
	feat(t, "me,onearg,manyc")
	dir := testws.New(t, 1)
	for _, argv := range [][]string{{"docs", "agents", "find-tasks"}, {"docs", "agents", "--index"}} {
		if _, _, code := run(t, dir, argv...); code != 1 {
			t.Errorf("%v accepted", argv)
		}
	}
	out, _, code := run(t, dir, "list", "--output", "json")
	if code != 0 || !strings.HasPrefix(out, `{"you"`) {
		t.Errorf("--output is no longer an alias of --format: %d %s", code, out)
	}
	if h, _, _ := run(t, dir); strings.Contains(h, "--index") {
		t.Error("usage names the index")
	}
	if h, _, _ := run(t, dir, "help", "list"); strings.Contains(h, "--output") {
		t.Error("help names --output")
	}
}

// Every tsk command line in the skill parses with this binary's commands, flags and topics.
func TestSkillCommandsExist(t *testing.T) {
	feat(t, v6)
	b, err := os.ReadFile("../plugin/skills/tsk/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.HasPrefix(s, "---\nname: tsk\ndescription: ") {
		t.Fatal("missing front matter")
	}
	names := map[string]bool{}
	for _, tp := range topics {
		names[tp.Name] = true
		if !strings.Contains(s, "`tsk docs agents "+tp.Name+"`") {
			t.Errorf("skill does not route to topic %s", tp.Name)
		}
	}
	checked := 0
	for i, part := range strings.Split(s, "`") {
		if i%2 == 0 || !strings.HasPrefix(part, "tsk ") {
			continue
		}
		checked++
		argv := strings.Fields(part)[1:]
		c, ok := spec.Lookup(argv[0], true)
		if !ok || c.Name != argv[0] {
			t.Errorf("%q: not a canonical command", part)
			continue
		}
		p, err := args.Parse(argv[1:], flagsFor(c), false)
		if err != nil {
			t.Errorf("%q: %v", part, err)
			continue
		}
		if c.Name == "docs" && len(p.Pos) == 2 && p.Pos[1] != "TOPIC" && !names[p.Pos[1]] {
			t.Errorf("%q: unknown topic", part)
		}
	}
	if checked < len(topics)+5 {
		t.Fatalf("only %d commands checked", checked)
	}
}
