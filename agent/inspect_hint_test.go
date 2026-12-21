package agent

import (
	"github.com/KakkoiDev/clai/internal/testws"
	"strings"
	"testing"
)

func TestUpdateOffersInspection(t *testing.T) {
	feat(t, bench)
	dir := testws.New(t, 1)
	_, e, code := run(t, dir, "update", "T-0001", "--status", "doing")
	if code != 0 || !strings.Contains(e, `"inspect":"tsk show T-0001"`) {
		t.Fatalf("%d %s", code, e)
	}
}
