package core

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/sys/windows"
)

// A named mutex coordinates processes without writing into a read-only
// workspace. Windows mutex ownership belongs to the acquiring OS thread.
func lock(root string, _ bool) (func(), error) {
	path, err := filepath.Abs(root)
	if err != nil {
		return nil, Errf(KindUnavailable, "cannot locate workspace lock: %v", err)
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	name, err := windows.UTF16PtrFromString(fmt.Sprintf("Local\\clai-%x", sha256.Sum256([]byte(strings.ToLower(path)))))
	if err != nil {
		return nil, Errf(KindUnavailable, "cannot name workspace lock: %v", err)
	}
	runtime.LockOSThread()
	handle, err := windows.CreateMutex(nil, false, name)
	if err != nil && err != windows.ERROR_ALREADY_EXISTS {
		runtime.UnlockOSThread()
		return nil, Errf(KindUnavailable, "cannot open workspace lock: %v", err)
	}
	event, err := windows.WaitForSingleObject(handle, windows.INFINITE)
	if err != nil || event != windows.WAIT_OBJECT_0 && event != windows.WAIT_ABANDONED {
		windows.CloseHandle(handle)
		runtime.UnlockOSThread()
		return nil, Errf(KindUnavailable, "cannot lock workspace: result %d, %v", event, err)
	}
	return func() { windows.ReleaseMutex(handle); windows.CloseHandle(handle); runtime.UnlockOSThread() }, nil
}
