package human

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/internal/testws"
)

func TestListFooterCountsYours(t *testing.T) {
	dir := testws.New(t, 25)
	run(t, dir, "assign", "alice", "T-0002", "T-0024")
	_, e, _ := run(t, dir, "list")
	if !strings.Contains(e, "2 of them are yours (--assignee me)") {
		t.Fatalf("footer %q", e)
	}
	if _, e, _ := run(t, dir, "list", "--assignee", "bob"); strings.Contains(e, "yours") {
		t.Fatalf("footer with an assignee filter %q", e)
	}
}
