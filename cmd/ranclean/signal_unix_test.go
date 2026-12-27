// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

//go:build unix

package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

type savedResults struct {
	Status string
	Steps  []struct{ ID, Status, Error string }
}

func readResults(t *testing.T) (results savedResults) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(outDir, "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &results); err != nil {
		t.Fatal(err)
	}
	return results
}

// eventually fails the test if the condition does not hold within ten seconds.
func eventually(t *testing.T, what string, condition func() bool) {
	t.Helper()
	for start := time.Now(); !condition(); time.Sleep(10 * time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatalf("timed out waiting: %s", what)
		}
	}
}

func startRun(t *testing.T, stderr *os.File) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), executable, "run")
	cmd.Env = append(os.Environ(), "RANCLEAN_TEST_CLI=1")
	if stderr != nil {
		cmd.Stderr = stderr
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func TestStopSignalsRespectNohup(t *testing.T) {
	signal.Ignore(syscall.SIGHUP)
	defer signal.Reset(syscall.SIGHUP)
	if got := stopSignals(); slices.Contains(got, os.Signal(syscall.SIGHUP)) {
		t.Errorf("nohup would not protect the run: %v", got)
	}
}

// Terminals and CI runners stop a job with these signals. The run must stop its
// steps and still record what happened.
func TestSignalledRunStopsStepsAndRecordsResults(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			// Handling the signal here stops the run from inheriting an ignored one,
			// for example when the tests run under nohup.
			handled := make(chan os.Signal, 1)
			signal.Notify(handled, sig)
			defer signal.Stop(handled)
			inWorkspace(t, `version: 1
project: {name: example}
profiles:
  default:
    steps:
      - {id: serve, type: shell, command: ["sh", "-c", "sleep 60 & echo $! > pid; wait"]}
      - {id: after, type: shell, deps: [serve], command: ["true"]}
`)
			cmd := startRun(t, nil)
			var pid int
			eventually(t, "the step to start", func() bool {
				data, _ := os.ReadFile("pid")
				text, complete := strings.CutSuffix(string(data), "\n")
				if complete {
					pid, _ = strconv.Atoi(text)
				}
				return pid > 0
			})
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 1 {
				t.Errorf("expected exit status 1, got %v", err)
			}
			eventually(t, "the step's child to stop", func() bool {
				return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
			})
			got := readResults(t)
			if len(got.Steps) != 2 || got.Steps[0].Error != "execution cancelled" || got.Steps[1].Status != "skipped" {
				t.Errorf("unexpected results: %+v", got)
			}
		})
	}
}

// A log reader that exits early, as in "ranclean run 2>&1 | head", must not kill
// ranclean and leave its steps running.
func TestRunSurvivesClosedStderr(t *testing.T) {
	// The second step also checks that steps keep the default SIGPIPE behavior.
	inWorkspace(t, `version: 1
project: {name: example}
profiles:
  default:
    steps:
      - {id: wait, type: shell, command: ["sh", "-c", "touch started; while [ ! -e closed ]; do sleep 0.01; done"]}
      - {id: next, type: shell, deps: [wait], command: ["sh", "-c", "sh -c 'kill -PIPE $$'; test $? = 141"]}
`)
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := startRun(t, writer)
	_ = writer.Close()
	eventually(t, "the first step to start", func() bool { _, err := os.Stat("started"); return err == nil })
	_ = reader.Close()
	if err := os.WriteFile("closed", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("the run stopped early: %v", err)
	}
	if got := readResults(t); got.Status != "success" {
		t.Errorf("unexpected results: %+v", got)
	}
}
