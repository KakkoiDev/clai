package testws

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/KakkoiDev/clai/core"
)

// As runs fn with the workspace's current user set to user, then restores alice.
func As(t *testing.T, dir, user string, fn func()) {
	t.Helper()
	cfg := filepath.Join(dir, core.DirName, "config")
	set := func(u string) {
		if err := os.WriteFile(cfg, []byte("user: "+u+"\nclock: 2026-12-17T10:00:00Z\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	set(user)
	defer set("alice")
	fn()
}

// Put creates a task with the given fields through the core store.
func Put(t *testing.T, dir string, spec core.CreateSpec, comments ...string) core.Task {
	t.Helper()
	st, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	tk, _, err := st.Create(spec, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range comments {
		if tk, _, err = st.Comment(tk.ID, c, true); err != nil {
			t.Fatal(err)
		}
	}
	return tk
}
