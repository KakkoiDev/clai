package human

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/internal/testws"
)

func TestHelpNamesJSONFields(t *testing.T) {
	dir := testws.New(t, 0)
	for cmd, want := range map[string]string{"show": "comments[]: at, author, text", "activity": "at, id, actor, field, from, to"} {
		if out, _, _ := run(t, dir, "help", cmd); !strings.Contains(out, want) {
			t.Fatalf("help %s lacks %q:\n%s", cmd, want, out)
		}
	}
}
