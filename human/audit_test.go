package human

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/KakkoiDev/clai/internal/testws"
)

func TestJSONInitAndDelete(t *testing.T) {
	for _, cmd := range []string{"init", "delete"} {
		t.Run(cmd, func(t *testing.T) {
			dir := t.TempDir()
			argv := []string{"init", "--json"}
			if cmd == "delete" {
				dir = testws.New(t, 1)
				argv = []string{"delete", "T-0001", "--force", "--json"}
			}
			out, errw, code := run(t, dir, argv...)
			if code != 0 || !json.Valid([]byte(out)) {
				t.Fatalf("--json returned prose: code=%d out=%q err=%s", code, out, errw)
			}
		})
	}
}

func TestUpdateRejectsExtraIDsBeforeWriting(t *testing.T) {
	dir := testws.New(t, 2)
	_, errw, code := run(t, dir, "update", "T-0001", "T-0002", "--status", "done")
	if code != 2 {
		t.Fatalf("extra ID ignored: %d %s", code, errw)
	}
	for _, id := range []string{"T-0001", "T-0002"} {
		if got := testws.Get(t, dir, id); got.Status != "todo" {
			t.Fatalf("invalid update changed %s", id)
		}
	}
}

func TestUnexpectedArgumentsAreRejected(t *testing.T) {
	dir := testws.New(t, 2)
	for _, argv := range [][]string{{"help", "list", "ignored"}, {"list", "T-0001"}, {"export", "unexpected"}, {"activity", "T-0001"}, {"create", "ignored", "--title", "actual"}} {
		if _, errw, code := run(t, dir, argv...); code != 2 {
			t.Errorf("ignored arguments %v: %d %s", argv, code, errw)
		}
	}
}

type brokenOutput struct{}

func (brokenOutput) Write([]byte) (int, error) { return 0, errors.New("output closed") }

func TestOutputFailureReturnsNonzero(t *testing.T) {
	dir := testws.New(t, 1)
	for _, argv := range [][]string{{"export"}, {"list", "--json"}, {"list", "-q"}, {"show", "T-0001"}, {"help"}} {
		var errw bytes.Buffer
		a := &app{out: brokenOutput{}, errw: &errw, cwd: dir}
		if code := a.run(argv); code != exitFail {
			t.Errorf("%v swallowed output error: %d %s", argv, code, errw.String())
		}
	}
}
