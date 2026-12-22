package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/core"
	"github.com/KakkoiDev/clai/internal/testws"
)

func TestActivityActor(t *testing.T) {
	feat(t, bench)
	dir := testws.New(t, 2)
	testws.As(t, dir, "dave", func() { run(t, dir, "update", "T-0001", "--status", "doing") })
	run(t, dir, "update", "T-0002", "--status", "doing")
	out, e, code := run(t, dir, "activity", "--actor", "dave", "--all")
	if code != 0 {
		t.Fatalf("code %d: %s", code, e)
	}
	var evs []core.Event
	if err := json.Unmarshal([]byte(out), &evs); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if len(evs) != 1 || evs[0].ID != "T-0001" || evs[0].Actor != "dave" {
		t.Fatalf("got %+v", evs)
	}
}

func TestActivityLongOutputSuggestsNarrowing(t *testing.T) {
	feat(t, bench)
	dir := testws.New(t, 60)
	_, e, _ := run(t, dir, "activity", "--all")
	if !strings.Contains(e, "--actor") {
		t.Fatalf("no narrowing notice: %q", e)
	}
	if _, e, _ := run(t, dir, "activity", "--all", "--actor", "alice"); strings.Contains(e, "--actor") {
		t.Fatalf("notice despite --actor: %q", e)
	}
}
