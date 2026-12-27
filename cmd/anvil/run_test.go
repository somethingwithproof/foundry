// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/somethingwithproof/foundry/internal/plan"
)

const testConfig = `version: 1
project: {name: example}
profiles:
  default:
    steps:
      - {id: lint, type: shell, command: ["true"]}
      - {id: test, type: shell, deps: [lint], command: ["true"]}
`

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("no space left") }

// inWorkspace moves the test to an empty directory holding the given config.
func inWorkspace(t *testing.T, config string) {
	t.Helper()
	t.Setenv("LC_ALL", "C")
	logger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(logger) })
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".foundry.yaml", []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRunStatusAndStreams(t *testing.T) {
	const cycle = `version: 1
project: {name: example}
profiles:
  default:
    steps:
      - {id: a, type: shell, deps: [b], command: ["true"]}
      - {id: b, type: shell, deps: [a], command: ["true"]}
`
	for _, tc := range []struct {
		name, config   string
		stdout, stderr string
		args           []string
		code           int
	}{
		{"no command", testConfig, "", "Usage", nil, 1},
		{"unknown command", testConfig, "", "unknown command: deploy", []string{"deploy"}, 1},
		{"help", testConfig, "Usage", "", []string{"help"}, 0},
		{"version", testConfig, "anvil dev", "", []string{"--version"}, 0},
		{"version json", testConfig, `"commit": "unknown"`, "", []string{"version", "--json"}, 0},
		{"doctor", testConfig, "All checks passed.", "", []string{"doctor"}, 0},
		{"doctor missing config", testConfig, "FAIL  gone.yaml not found", "", []string{"doctor", "--config", "gone.yaml"}, 1},
		{"doctor cycle", cycle, `profile "default": topological sort: cycle`, "", []string{"doctor"}, 1},
		{"plan", testConfig, "  1. lint\n  2. test\n", "", []string{"plan"}, 0},
		{"plan cycle", cycle, "", "failed to build plan", []string{"plan"}, 1},
		{"plan invalid config", "version: 2\n", "", "failed to load config", []string{"plan"}, 1},
		{"plan missing config", testConfig, "", "failed to read config", []string{"plan", "--config", "gone.yaml"}, 1},
		{"plan missing profile", testConfig, "", "failed to resolve profile", []string{"plan", "--profile", "gone"}, 1},
		{"run", testConfig, "✓ test [success]", "executing step", []string{"run"}, 0},
		{"run without workers", testConfig, "", "execution failed", []string{"run", "--jobs", "0"}, 1},
		{"unknown flag", testConfig, "", "flag provided but not defined", []string{"run", "--dry-run"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inWorkspace(t, tc.config)
			var stdout, stderr bytes.Buffer
			if code := run(tc.args, &stdout, &stderr); code != tc.code {
				t.Errorf("exit status %d, want %d", code, tc.code)
			}
			for _, stream := range []struct {
				name, got, want string
			}{{"stdout", stdout.String(), tc.stdout}, {"stderr", stderr.String(), tc.stderr}} {
				if !strings.Contains(stream.got, stream.want) || (stream.want == "" && stream.got != "") {
					t.Errorf("%s: got %q, want %q", stream.name, stream.got, stream.want)
				}
			}
		})
	}
}

func TestSubcommandHelpSucceeds(t *testing.T) {
	inWorkspace(t, testConfig)
	for _, name := range []string{"version", "doctor", "plan", "run"} {
		var stderr bytes.Buffer
		if code := run([]string{name, "--help"}, io.Discard, &stderr); code != 0 || !strings.Contains(stderr.String(), "-lang") {
			t.Errorf("%s --help: exit status %d\n%s", name, code, stderr.String())
		}
	}
	if _, err := os.Stat(".foundry"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("help created output: %v", err)
	}
}

func TestDoctorReportsMissingGo(t *testing.T) {
	inWorkspace(t, testConfig)
	t.Setenv("PATH", t.TempDir())
	var stdout bytes.Buffer
	if code := run([]string{"doctor"}, &stdout, io.Discard); code != 1 || !strings.Contains(stdout.String(), "FAIL  go not available") {
		t.Fatalf("exit status %d\n%s", code, stdout.String())
	}
}

func TestPlanJSONMatchesFile(t *testing.T) {
	inWorkspace(t, testConfig)
	var stdout bytes.Buffer
	if code := run([]string{"plan", "--json"}, &stdout, io.Discard); code != 0 {
		t.Fatalf("exit status %d", code)
	}
	saved, err := os.ReadFile(filepath.Join(outDir, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(saved, stdout.Bytes()) {
		t.Fatalf("stdout and plan.json differ:\n%s\n%s", stdout.Bytes(), saved)
	}
	var p plan.Plan
	if err := json.Unmarshal(saved, &p); err != nil || !slices.Equal(p.Order, []string{"lint", "test"}) {
		t.Fatalf("order %v, %v", p.Order, err)
	}
}

func TestJSONWriteFailure(t *testing.T) {
	inWorkspace(t, testConfig)
	for _, name := range []string{"version", "plan", "run"} {
		var stderr bytes.Buffer
		if code := run([]string{name, "--json"}, failingWriter{}, &stderr); code != 1 || !strings.Contains(stderr.String(), "no space left") {
			t.Errorf("%s: exit status %d\n%s", name, code, stderr.String())
		}
	}
}

func TestUnwritableArtifacts(t *testing.T) {
	for _, tc := range []struct{ file, want string }{
		{"plan.json", "failed to write plan"},
		{"results.json", "failed to write results"},
	} {
		inWorkspace(t, testConfig)
		// A directory in the way fails for every user, including root.
		if err := os.MkdirAll(filepath.Join(outDir, tc.file, "child"), 0o755); err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		if code := run([]string{"run"}, io.Discard, &stderr); code != 1 || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%s: exit status %d\n%s", tc.file, code, stderr.String())
		}
	}
}

func TestMainExitsWithStatus(t *testing.T) {
	inWorkspace(t, testConfig)
	args, stdout := os.Args, os.Stdout
	out, err := os.Create("stdout")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.Args, os.Stdout = args, stdout
		_ = out.Close()
		// The testing package turns os.Exit(0) into a panic.
		if recover() == nil {
			t.Error("main did not exit with status 0")
		}
	}()
	os.Args, os.Stdout = []string{"anvil", "version"}, out
	main()
}

func TestStopSignals(t *testing.T) {
	for _, want := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGQUIT} {
		if got := stopSignals(); !slices.Contains(got, want) {
			t.Errorf("%v would orphan running steps: %v", want, got)
		}
	}
	signal.Ignore(syscall.SIGHUP)
	defer signal.Reset(syscall.SIGHUP)
	if got := stopSignals(); slices.Contains(got, os.Signal(syscall.SIGHUP)) {
		t.Errorf("nohup would not protect the run: %v", got)
	}
}

// A CI runner stops a job with SIGTERM. The run must stop its steps and still
// record what happened.
func TestTerminatedRunRecordsResults(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	inWorkspace(t, `version: 1
project: {name: example}
profiles:
  default:
    steps:
      - {id: serve, type: shell, command: ["sh", "-c", "touch started; sleep 60; touch finished"]}
      - {id: after, type: shell, deps: [serve], command: ["true"]}
`)
	cmd := exec.CommandContext(t.Context(), executable, "run")
	cmd.Env = append(os.Environ(), "ANVIL_TEST_CLI=1")
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for start := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		if _, err = os.Stat("started"); err == nil {
			break
		}
		if time.Since(start) > 10*time.Second {
			_ = cmd.Process.Kill()
			t.Fatal("the step never started")
		}
	}
	if err = cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err = cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("expected exit status 1, got %v", err)
	}
	data, err := os.ReadFile(filepath.Join(outDir, "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	var results struct {
		Steps []struct{ ID, Status, Error string }
	}
	if err := json.Unmarshal(data, &results); err != nil {
		t.Fatal(err)
	}
	if len(results.Steps) != 2 || results.Steps[0].Error != "execution cancelled" || results.Steps[1].Status != "skipped" {
		t.Fatalf("unexpected results: %s", data)
	}
}
