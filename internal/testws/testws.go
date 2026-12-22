// Package testws builds a small workspace for front-end tests: user alice,
// clock Thursday 2026-12-17, n tasks titled "Task N" (T-0001 first).
package testws

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/KakkoiDev/clai/core"
)

func New(t *testing.T, n int) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, core.DirName, "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, core.DirName, "config"), []byte("user: alice\nclock: 2026-12-17T10:00:00Z\n"), 0o644)
	st, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= n; i++ {
		if _, _, err := st.Create(core.CreateSpec{Title: fmt.Sprintf("Task %d", i), Assignee: "bob"}, false); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func Get(t *testing.T, dir, id string) core.Task {
	t.Helper()
	st, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	tk, err := st.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}
