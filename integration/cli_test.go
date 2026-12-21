package integration

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/KakkoiDev/clai/core"
	"github.com/KakkoiDev/clai/internal/testws"
)

// Exercise actual human and agent processes against the same workspace: the
// independent Store tests alone cannot prove that the OS lock serializes them.
func TestConcurrentCLIProcessesPreserveCreatesAndComments(t *testing.T) {
	bins := t.TempDir()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, arm := range []string{"human", "agent"} {
		cmd := exec.Command("go", "build", "-o", filepath.Join(bins, arm), "./cmd/tsk-"+arm)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", arm, err, out)
		}
	}
	dir := testws.New(t, 0)
	const count = 24
	together := func(args func(int) []string) {
		t.Helper()
		start := make(chan struct{})
		results := make(chan error, count)
		for i := 0; i < count; i++ {
			go func(i int) {
				<-start
				arm := []string{"human", "agent"}[i%2]
				cmd := exec.Command(filepath.Join(bins, arm), args(i)...)
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				if err == nil && !json.Valid(out) {
					err = fmt.Errorf("invalid JSON: %s", out)
				}
				if err != nil {
					err = fmt.Errorf("%s %v: %w\n%s", arm, args(i), err, out)
				}
				results <- err
			}(i)
		}
		close(start)
		for i := 0; i < count; i++ {
			if err := <-results; err != nil {
				t.Error(err)
			}
		}
	}
	together(func(i int) []string { return []string{"create", fmt.Sprintf("Concurrent %d", i), "--json"} })
	together(func(i int) []string { return []string{"comment", "T-0001", fmt.Sprintf("Comment %d", i), "--json"} })
	st, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	all, err := st.All()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(all); got != count {
		t.Fatalf("lost creates: got %d want %d", got, count)
	}
	task, err := st.Get("T-0001")
	if err != nil || len(task.Comments) != count {
		t.Fatalf("lost comments: got %d want %d; %v", len(task.Comments), count, err)
	}
	files, err := os.ReadDir(filepath.Join(st.Root, "tasks"))
	if err != nil || len(files) != count {
		t.Fatalf("unexpected task files: %d %v", len(files), err)
	}
	events, err := st.Activity(nil, "", "")
	if err != nil || len(events) != count*2 {
		t.Fatalf("lost events: got %d want %d; %v", len(events), count*2, err)
	}
}
