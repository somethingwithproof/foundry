// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

//go:build unix

package exec

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// startTree runs a script in a shell that writes the PID of a background child to
// a file, cancels once the PID appears, and returns the child's PID.
func startTree(t *testing.T, script string, grace time.Duration) (int, error) {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "pid")
	limit, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	ctx, cancel := context.WithCancel(limit)
	defer cancel()

	var pid int
	go func() {
		waitFor(ctx, func() bool {
			data, _ := os.ReadFile(pidFile)
			text, complete := strings.CutSuffix(string(data), "\n")
			if complete {
				pid, _ = strconv.Atoi(text)
			}
			return complete
		})
		cancel()
	}()
	err := runCommand(exec.CommandContext(ctx, "sh", "-c", script, pidFile), grace)
	if pid == 0 {
		t.Fatalf("the child never started: %v", err)
	}
	return pid, err
}

func requireGone(t *testing.T, pid int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if !waitFor(ctx, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Fatalf("process %d outlived its step", pid)
	}
}

func TestCancelStopsDescendants(t *testing.T) {
	t.Parallel()
	pid, err := startTree(t, `sleep 60 & echo $! > "$0"; wait`, 5*time.Second)
	if err == nil {
		t.Fatal("expected the cancelled command to fail")
	}
	requireGone(t, pid)
}

func TestCancelKillsDescendantsThatIgnoreSIGTERM(t *testing.T) {
	t.Parallel()
	// The shell exits on SIGTERM and leaves behind a child that does not.
	pid, err := startTree(t, `(trap '' TERM; while :; do sleep 0.1; done) & echo $! > "$0"; wait`, 300*time.Millisecond)
	if err == nil {
		t.Fatal("expected the cancelled command to fail")
	}
	requireGone(t, pid)
}

func TestCancelLetsDescendantsCleanUp(t *testing.T) {
	t.Parallel()
	marker := filepath.Join(t.TempDir(), "cleaned")
	script := `(trap 'sleep 0.2; touch "` + marker + `"; exit' TERM; echo ready > "$0.ready"; while :; do sleep 0.05; done) &
child=$!
while [ ! -e "$0.ready" ]; do sleep 0.01; done
echo $child > "$0"; wait`
	pid, _ := startTree(t, script, 10*time.Second)
	requireGone(t, pid)
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("the child was killed before it cleaned up: %v", err)
	}
}

func TestCancelAfterExit(t *testing.T) {
	t.Parallel()
	cmd := exec.CommandContext(t.Context(), "true")
	if err := runCommand(cmd, time.Second); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Cancel(); !errors.Is(err, os.ErrProcessDone) {
		t.Fatalf("got %v, want %v", err, os.ErrProcessDone)
	}
}
