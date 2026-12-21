//go:build !windows

package core

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestLogReportsWriteFailure(t *testing.T) {
	if root := os.Getenv("CLAI_LOG_FAILURE_ROOT"); root != "" {
		// Limit only this subprocess, leaving the test runner unaffected.
		var limit unix.Rlimit
		if err := unix.Getrlimit(unix.RLIMIT_FSIZE, &limit); err != nil {
			t.Fatal(err)
		}
		limit.Cur = 1
		signal.Ignore(syscall.SIGXFSZ)
		if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &limit); err != nil {
			t.Fatal(err)
		}
		s := &Store{Root: root}
		err := s.logEvents([]Event{{At: time.Now(), ID: "T-0001", Field: "comment", To: "must report write failure"}})
		if err == nil || AsError(err).Kind != KindUnavailable {
			t.Fatalf("activity write failure ignored: %v", err)
		}
		return
	}
	s := ws(t, "")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable, "-test.run=^TestLogReportsWriteFailure$")
	cmd.Env = append(os.Environ(), "CLAI_LOG_FAILURE_ROOT="+s.Root)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("log failure subprocess: %v\n%s", err, out)
	}
}
