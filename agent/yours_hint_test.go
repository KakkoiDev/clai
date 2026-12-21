package agent

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/internal/testws"
)

func TestListHeaderCountsYours(t *testing.T) {
	feat(t, bench)
	dir := testws.New(t, 5)
	run(t, dir, "assign", "mika", "T-0002", "T-0004")
	out, _, _ := run(t, dir, "list")
	first := strings.SplitN(out, "\n", 2)[0]
	if !strings.Contains(first, `"yours":2`) {
		t.Fatalf("first line %q", first)
	}
	if out, _, _ := run(t, dir, "list", "--assignee", "sora"); strings.Contains(out, `"yours"`) {
		t.Fatalf("yours with an assignee filter: %s", out)
	}
}
