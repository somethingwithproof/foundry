// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/somethingwithproof/ranclean/internal/plan"
)

func requireLog(t *testing.T, path, want string) {
	t.Helper()
	if data, err := os.ReadFile(path); err != nil || string(data) != want {
		t.Fatalf("log %q, %v, want %q", data, err, want)
	}
}

func TestStepAttempt(t *testing.T) {
	t.Setenv("RANCLEAN_INHERITED", "parent")
	shell := func(id, script string) plan.Step {
		return plan.Step{ID: id, Type: "shell", Command: []string{"sh", "-c", script}}
	}
	withEnv := shell("env", `echo "$RANCLEAN_INHERITED $RANCLEAN_STEP"`)
	withEnv.Env = map[string]string{"RANCLEAN_STEP": "step"}
	slow := shell("slow", "sleep 30")
	slow.Timeout = "50ms"
	unlimited := shell("unlimited", "sleep 0.1")
	unlimited.Timeout = "0s"

	for _, tc := range []struct {
		name, status, err, log string
		step                   plan.Step
		code                   int
	}{
		{"environment", "success", "", "parent step\n", withEnv, 0},
		{"both streams are logged", "success", "", "out\nerr\n", shell("streams", "echo out; echo err >&2"), 0},
		{"exit code", "failed", "exit status 7", "", shell("code", "exit 7"), 7},
		{"timeout", "failed", "timed out after 50ms", "", slow, -1},
		{"zero timeout disables the default", "success", "", "", unlimited, 0},
		{"missing program", "failed", "not found", "", plan.Step{ID: "gone", Type: "shell", Command: []string{"ranclean-no-such-program"}}, -1},
		{"no command", "failed", "empty command", "", plan.Step{ID: "empty", Type: "shell"}, 0},
		{"unsupported type", "failed", "unsupported step type", "", plan.Step{ID: "plugin", Type: "plugin"}, 0},
		{"log cannot be created", "failed", "create log file", "", shell("missing/dir", "true"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := Options{OutDir: t.TempDir()}
			if tc.step.Timeout == "0s" {
				opts.DefaultTimeout = time.Millisecond
			}
			got := executeStepAttempt(t.Context(), tc.step, opts, 1)
			if got.Status != tc.status || got.ExitCode != tc.code || !strings.Contains(got.Error, tc.err) || (tc.err == "") != (got.Error == "") {
				t.Fatalf("unexpected result %+v", got)
			}
			if tc.log != "" {
				requireLog(t, got.LogFile, tc.log)
			}
		})
	}
}

func TestCancelRunningStep(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	p := &plan.Plan{
		Steps: []plan.Step{
			{ID: "serve", Type: "shell", Command: []string{"sh", "-c", `touch "$0"; sleep 30`, started}, Retries: 3},
			{ID: "deploy", Type: "shell", Deps: []string{"serve"}, Command: []string{"true"}},
			{ID: "queued", Type: "shell", Command: []string{"true"}, Deps: []string{"serve"}},
		},
		Order: []string{"serve", "deploy", "queued"},
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		waitFor(ctx, func() bool { _, err := os.Stat(started); return err == nil })
		cancel()
	}()
	result, err := Execute(ctx, p, Options{Jobs: 2, OutDir: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	if s := result.Steps[0]; s.Status != "failed" || s.Error != "execution cancelled" || s.Attempt != 1 {
		t.Errorf("cancelled step: %+v", s)
	}
	for _, s := range result.Steps[1:] {
		if s.Status != "skipped" || s.Error != "execution cancelled" {
			t.Errorf("dependent step: %+v", s)
		}
	}
}

// A step waiting for a worker must not start once the run is cancelled.
func TestCancelQueuedStep(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// Either step can take the only worker. Whichever does records that it ran.
	block := []string{"sh", "-c", `echo ran >> "$0"; sleep 30`, filepath.Join(dir, "ran")}
	p := &plan.Plan{
		Steps: []plan.Step{{ID: "a", Type: "shell", Command: block}, {ID: "b", Type: "shell", Command: block}},
		Order: []string{"a", "b"},
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		waitFor(ctx, func() bool { data, _ := os.ReadFile(filepath.Join(dir, "ran")); return len(data) > 0 })
		cancel()
	}()
	result, err := Execute(ctx, p, Options{Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	statuses := []string{result.Steps[0].Status, result.Steps[1].Status}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []string{"failed", "skipped"}) {
		t.Errorf("unexpected results %+v", result.Steps)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "ran")); err != nil || string(data) != "ran\n" {
		t.Errorf("expected one step to run, got %q, %v", data, err)
	}
}

// waitFor polls until ok returns true or ctx ends, and reports the last result.
func waitFor(ctx context.Context, ok func() bool) bool {
	for !ok() {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(5 * time.Millisecond):
		}
	}
	return true
}

func TestExecuteErrors(t *testing.T) {
	t.Parallel()
	if _, err := Execute(t.Context(), nil, DefaultOptions()); err == nil {
		t.Error("executed a nil plan")
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(t.Context(), &plan.Plan{}, Options{Jobs: 1, OutDir: file}); err == nil {
		t.Error("used a file as the output directory")
	}
	for _, tc := range []struct {
		results *ExecutionResult
		dir     string
	}{{nil, t.TempDir()}, {&ExecutionResult{}, ""}, {&ExecutionResult{}, file}} {
		if err := WriteResults(tc.results, tc.dir); err == nil {
			t.Errorf("wrote %v to %q", tc.results, tc.dir)
		}
	}
}

func TestWriteResults(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	want := ExecutionResult{Status: "failed", Duration: "1s", Steps: []StepResult{{ID: "build", Status: "failed", ExitCode: 2, Attempt: 1}}}
	if err := WriteResults(&want, dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got ExecutionResult
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Status != want.Status || len(got.Steps) != 1 || got.Steps[0] != want.Steps[0] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCheckTool(t *testing.T) {
	t.Parallel()
	if err := CheckTool("go", "version"); err != nil {
		t.Error(err)
	}
	if err := CheckTool("ranclean-no-such-program", "version"); err == nil {
		t.Error("found a program that does not exist")
	}
}
