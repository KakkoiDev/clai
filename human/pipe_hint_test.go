package human

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/internal/testws"
)

func TestUpdateHelpShowsPipingIDs(t *testing.T) {
	dir := testws.New(t, 0)
	out, _, _ := run(t, dir, "help", "update")
	if !strings.Contains(out, "-q | xargs -I{} tsk update {}") {
		t.Fatalf("no piping example:\n%s", out)
	}
}
