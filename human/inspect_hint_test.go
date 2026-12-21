package human

import (
	"github.com/KakkoiDev/clai/internal/testws"
	"strings"
	"testing"
)

func TestUpdateOffersInspection(t *testing.T) {

	dir := testws.New(t, 1)
	_, e, code := run(t, dir, "update", "T-0001", "--status", "doing")
	if code != 0 || !strings.Contains(e, `Inspect with: tsk show T-0001`) {
		t.Fatalf("%d %s", code, e)
	}
}
