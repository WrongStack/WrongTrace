package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestRunStartRequiresInstanceLock(t *testing.T) {
	previousLog := log.Writer()
	t.Cleanup(func() { log.SetOutput(previousLog) })

	// An existing directory is an invalid SQLite target. It lets the control
	// reach the database step without starting an HTTP server.
	cmd := &cobra.Command{}
	cmd.Flags().String("db", t.TempDir(), "")
	cmd.Flags().String("watch", t.TempDir(), "")
	cmd.Flags().Int("port", 0, "")
	if err := cmd.Flags().Set("port", "0"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("WRONGTRACE_HOME", t.TempDir())
	if err := runStart(cmd, nil); err == nil || !strings.Contains(err.Error(), "open db:") {
		t.Fatalf("control did not reach the database step: %v", err)
	}
	t.Log("CONTROL OK: with a writable instance lock, startup can reach SQLite")

	blockedHome := t.TempDir()
	t.Setenv("WRONGTRACE_HOME", blockedHome)
	lockPath := filepath.Join(blockedHome, "daemon.lock")
	if err := os.Mkdir(lockPath, 0o755); err != nil {
		t.Fatal(err)
	}

	err := runStart(cmd, nil)
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || pathErr.Path != lockPath {
		t.Fatalf("EXPECTED: startup stops at %s; ACTUAL: %v; PROBLEM CONFIRMED", lockPath, err)
	}
}
