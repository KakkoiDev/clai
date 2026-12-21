package human

import (
	"encoding/json"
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
