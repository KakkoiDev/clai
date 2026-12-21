package agent

import (
	"encoding/json"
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
