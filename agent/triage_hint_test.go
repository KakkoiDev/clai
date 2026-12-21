package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/KakkoiDev/clai/core"
	"github.com/KakkoiDev/clai/internal/testws"
)

func TestTriageSaysWhereSomeoneIsMentioned(t *testing.T) {
	feat(t, bench)
	dir := testws.New(t, 0)
	testws.Put(t, dir, core.CreateSpec{Title: "Body only", Body: "@sora knows this, needs an owner."})
	testws.Put(t, dir, core.CreateSpec{Title: "Comment only"}, "@yui did the last one")
	out, e, _ := run(t, dir, "triage")
	var r struct {
		U []struct {
			ID       string   `json:"id"`
			Body     []string `json:"mentioned_in_body"`
			Comments []string `json:"mentioned_in_comments"`
			Fix      []string `json:"fix"`
		} `json:"unassigned_with_mentions"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil || len(r.U) != 2 {
		t.Fatalf("%v %s %s", err, out, e)
	}
	b, c := r.U[0], r.U[1]
	if strings.Join(b.Body, ",") != "sora" || len(b.Comments) != 0 || !strings.Contains(strings.Join(b.Fix, " "), "description") {
		t.Fatalf("body-only task: %+v", b)
	}
	if strings.Join(c.Comments, ",") != "yui" || len(c.Body) != 0 || strings.Contains(strings.Join(c.Fix, " "), "description") {
		t.Fatalf("comment-only task: %+v", c)
	}
}
