package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReplaceExecutableWithOldImageRunning(t *testing.T) {
	const childEnv = "WRONGTRACE_TEST_HOLD_UPDATE_IMAGE"
	if os.Getenv(childEnv) == "1" {
		fmt.Println("ready")
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}

	dir := t.TempDir()
	exe := filepath.Join(dir, "wrongtrace.exe")
	current, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(current)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, image, 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	child := exec.CommandContext(ctx, exe, "-test.run=^TestReplaceExecutableWithOldImageRunning$")
	child.Env = append(os.Environ(), childEnv+"=1")
	in, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		if err := child.Wait(); err != nil {
			t.Error(err)
		}
	})
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatalf("child did not start: %q, %v", line, err)
	}

	install := func(name string) error {
		staged := filepath.Join(dir, "wrongtrace.exe.update-"+name+".exe")
		if err := os.WriteFile(staged, []byte(name), 0o755); err != nil {
			t.Fatal(err)
		}
		return replaceExecutable(exe, staged)
	}
	if err := install("first"); err != nil {
		t.Fatalf("control: first update failed: %v", err)
	}
	t.Log("CONTROL OK: first update replaced the running image")
	if err := install("second"); err != nil {
		t.Fatalf("EXPECTED: second replacement succeeds; ACTUAL: %v; PROBLEM CONFIRMED", err)
	}
	if got, err := os.ReadFile(exe); err != nil || string(got) != "second" {
		t.Fatalf("installed image = %q, %v; want second", got, err)
	}
}
