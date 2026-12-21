package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/internal/testws"
)

func TestListNextReturnsOnlyRemainingTasks(t *testing.T) {
	dir := testws.New(t, 7)
	for _, cursor := range []string{"0", "2"} {
		out, errw, code := run(t, dir, "list", "--limit", "2", "--cursor", cursor)
		var page struct {
			Next  string
			Items []lean
		}
		if err := json.Unmarshal([]byte(out), &page); code != 0 || err != nil {
			t.Fatalf("page: %d %s %v", code, errw, err)
		}
		nextArgs := strings.Fields(page.Next)
		if len(nextArgs) < 2 {
			t.Fatalf("missing next command: %+v", page)
		}
		out, errw, code = run(t, dir, nextArgs[1:]...)
		var next struct{ Items []lean }
		if err := json.Unmarshal([]byte(out), &next); code != 0 || err != nil {
			t.Fatalf("next: %d %s %v", code, errw, err)
		}
		if len(next.Items) == 0 || next.Items[0].ID <= page.Items[len(page.Items)-1].ID {
			t.Fatalf("next repeats page: %s", out)
		}
	}
}

func TestRawArchivedRejectsInvalidBoolean(t *testing.T) {
	dir := testws.New(t, 1)
	if _, errw, code := run(t, dir, "archive", "T-0001"); code != 0 {
		t.Fatalf("archive: %d %s", code, errw)
	}
	_, errw, code := run(t, dir, "raw", "set", "T-0001", "archived", "flase")
	if code != 1 || !testws.Get(t, dir, "T-0001").Archived {
		t.Fatalf("invalid boolean unarchived task: %d %s", code, errw)
	}
}

func TestEmptyJQIsRejectedBeforeCreate(t *testing.T) {
	dir := testws.New(t, 0)
	_, errw, code := run(t, dir, "create", "Must not be created", "--jq", "")
	if code != 1 {
		t.Fatalf("empty jq ignored: %d %s", code, errw)
	}
	out, _, _ := run(t, dir, "export")
	var tasks []lean
	if err := json.Unmarshal([]byte(out), &tasks); err != nil || len(tasks) != 0 {
		t.Fatalf("invalid jq created a task: %s", out)
	}
}

func TestUnexpectedArgumentsAreRejected(t *testing.T) {
	dir := testws.New(t, 2)
	for _, argv := range [][]string{{"help", "list", "ignored"}, {"list", "T-0001"}, {"export", "unexpected"}, {"activity", "T-0001"}, {"create", "ignored", "--title", "actual"}, {"bulk", "update", "T-0001", "--set-status", "done"}, {"raw", "get", "T-0001", "status", "ignored"}, {"docs", "nonsense"}} {
		if _, errw, code := run(t, dir, argv...); code != 1 {
			t.Errorf("ignored arguments %v: %d %s", argv, code, errw)
		}
	}
}

type brokenOutput struct{}

func (brokenOutput) Write([]byte) (int, error) { return 0, errors.New("output closed") }

func TestOutputFailureReturnsNonzero(t *testing.T) {
	dir := testws.New(t, 1)
	for _, argv := range [][]string{{"export"}, {"list"}, {"list", "--jq", ".items"}, {"list", "-q"}, {"show", "T-0001", "--format", "table"}, {"help"}} {
		var errw bytes.Buffer
		a := &app{out: brokenOutput{}, errw: &errw, cwd: dir}
		if code := a.run(argv); code != exitUnavailable {
			t.Errorf("%v swallowed output error: %d %s", argv, code, errw.String())
		}
	}
}

func TestBulkValidatesChangesBeforeEmptySelectionAndDryRun(t *testing.T) {
	dir := testws.New(t, 1)
	for _, flags := range [][]string{{"--text", "absent", "--set-status", "invalid"}, {"--set-status", "invalid", "--dry-run"}} {
		argv := append([]string{"bulk", "update"}, flags...)
		if _, errw, code := run(t, dir, argv...); code != 1 {
			t.Errorf("invalid bulk patch accepted: %d %s", code, errw)
		}
	}
	if got := testws.Get(t, dir, "T-0001"); got.Status != "todo" {
		t.Fatal("invalid bulk patch changed task")
	}
}

func TestTriageNamesSelectedAssignee(t *testing.T) {
	dir := testws.New(t, 1)
	for _, user := range []string{"sora", "@sora", "me"} {
		out, errw, code := run(t, dir, "triage", "--assignee", user)
		var data struct {
			User string `json:"user"`
			Mine []lean `json:"mine_open"`
		}
		if err := json.Unmarshal([]byte(out), &data); err != nil || code != 0 {
			t.Fatalf("triage: %d %s %v", code, errw, err)
		}
		want := "sora"
		if user == "me" {
			want = "mika"
		}
		if data.User != want {
			t.Errorf("triage selected %s but labels tasks as %s", user, data.User)
		}
	}
}
