//go:build !windows

package main

import (
	"flag"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSeedRefusesExistingWorkspace(t *testing.T) {
	if dir := os.Getenv("CLAI_SEED_TEST_DIR"); dir != "" {
		flag.CommandLine = flag.NewFlagSet("tsk-seed", flag.ExitOnError)
		os.Args = []string{"tsk-seed", "-out", dir}
		main()
		return
	}
	dir := t.TempDir()
	root := filepath.Join(dir, ".tsk")
	if err := os.MkdirAll(filepath.Join(root, "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, "config")
	const original = "user: original\n"
	if err := os.WriteFile(config, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable, "-test.run=^TestSeedRefusesExistingWorkspace$")
	cmd.Env = append(os.Environ(), "CLAI_SEED_TEST_DIR="+dir)
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Errorf("seed overwrote existing workspace: %s", out)
	}
	if b, err := os.ReadFile(config); err != nil || string(b) != original {
		t.Fatalf("existing config overwritten: %q %v", b, err)
	}
	if files, err := os.ReadDir(filepath.Join(root, "tasks")); err != nil || len(files) != 0 {
		t.Fatalf("seed wrote into existing workspace: %d %v", len(files), err)
	}
}

func TestSeedReportsConfigAndActivityWriteFailures(t *testing.T) {
	if dir := os.Getenv("CLAI_SEED_FAILURE_DIR"); dir != "" {
		var limit unix.Rlimit
		if err := unix.Getrlimit(unix.RLIMIT_FSIZE, &limit); err != nil {
			t.Fatal(err)
		}
		limit.Cur, _ = strconv.ParseUint(os.Getenv("CLAI_SEED_FAILURE_LIMIT"), 10, 64)
		signal.Ignore(syscall.SIGXFSZ)
		if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &limit); err != nil {
			t.Fatal(err)
		}
		flag.CommandLine = flag.NewFlagSet("tsk-seed", flag.ExitOnError)
		os.Args = []string{"tsk-seed", "-out", dir}
		main()
		return
	}
	for _, tc := range []struct{ limit, file string }{{"1", "config"}, {"4096", "activity.log"}} {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(executable, "-test.run=^TestSeedReportsConfigAndActivityWriteFailures$")
		cmd.Env = append(os.Environ(), "CLAI_SEED_FAILURE_DIR="+t.TempDir(), "CLAI_SEED_FAILURE_LIMIT="+tc.limit)
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), tc.file) {
			t.Errorf("%s failure not reported: %v\n%s", tc.file, err, out)
		}
	}
}
