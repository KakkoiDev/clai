//go:build !windows

package core

import (
	"os"

	"golang.org/x/sys/unix"
)

// Lock the directory so reads need no writable sidecar file. Writers reload
// under an exclusive lock before applying patches to the current snapshot.
func lock(root string, exclusive bool) (func(), error) {
	f, err := os.Open(root)
	if err != nil {
		return nil, Errf(KindUnavailable, "cannot open workspace lock: %v", err)
	}
	mode := unix.LOCK_SH
	if exclusive {
		mode = unix.LOCK_EX
	}
	if err := unix.Flock(int(f.Fd()), mode); err != nil {
		f.Close()
		return nil, Errf(KindUnavailable, "cannot lock workspace: %v", err)
	}
	return func() { unix.Flock(int(f.Fd()), unix.LOCK_UN); f.Close() }, nil
}
