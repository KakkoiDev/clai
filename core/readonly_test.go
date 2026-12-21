package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenReadOnlyWorkspace(t *testing.T) {
	s := ws(t, "")
	// Reads must also work on workspaces created before locking was added.
	os.Remove(filepath.Join(s.Root, ".lock"))
	if err := os.Chmod(s.Root, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(s.Root, 0o755)
	if _, err := Open(filepath.Dir(s.Root)); err != nil {
		t.Fatalf("read-only workspace cannot be read: %v", err)
	}
}
