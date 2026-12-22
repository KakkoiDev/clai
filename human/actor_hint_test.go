package human

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/internal/testws"
)

func TestActivityActor(t *testing.T) {
	dir := testws.New(t, 2)
	testws.As(t, dir, "dave", func() { run(t, dir, "update", "T-0001", "--status", "doing") })
	run(t, dir, "update", "T-0002", "--status", "doing")
	out, e, code := run(t, dir, "activity", "--actor", "dave", "--all")
	if code != 0 {
		t.Fatalf("code %d: %s", code, e)
	}
	if !strings.Contains(out, "T-0001") || strings.Contains(out, "T-0002") || strings.Contains(out, "alice") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestActivityHelpShowsActor(t *testing.T) {
	dir := testws.New(t, 0)
	out, _, _ := run(t, dir, "help", "activity")
	if !strings.Contains(out, "tsk activity --actor dave") {
		t.Fatalf("no --actor example:\n%s", out)
	}
}
