// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/somethingwithproof/ranclean/internal/plan"
)

// TestExecute_SimpleSuccess verifies that a simple successful shell command executes correctly.
func TestExecute_SimpleSuccess(t *testing.T) {
	t.Parallel()

	outDir := t.TempDir()

	p := &plan.Plan{
		Version:     1,
		ProjectName: "test",
		Profile:     "default",
		ConfigHash:  "abc123",
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		Steps: []plan.Step{
			{ID: "test", Type: "shell", Command: []string{"echo", "hello"}},
		},
		Order: []string{"test"},
	}

	opts := Options{
		Jobs:           1,
		DefaultTimeout: 10 * time.Second,
		FailFast:       true,
		OutDir:         outDir,
	}

	results, err := Execute(context.Background(), p, opts)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if results.Status != "success" {
		t.Errorf("expected status 'success', got %q", results.Status)
	}

	if len(results.Steps) != 1 {
		t.Errorf("expected 1 step result, got %d", len(results.Steps))
	}

	if results.Steps[0].Status != "success" {
		t.Errorf("expected step status 'success', got %q", results.Steps[0].Status)
	}

	if results.Steps[0].ExitCode != 0 {
		t.Errorf("expected exit code 0, got %d", results.Steps[0].ExitCode)
	}
}

// TestExecute_StepFailure verifies that a failing step is recorded as failed.
func TestExecute_StepFailure(t *testing.T) {
	t.Parallel()

	outDir := t.TempDir()

	p := &plan.Plan{
		Version:     1,
		ProjectName: "test",
		Profile:     "default",
		ConfigHash:  "abc123",
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		Steps: []plan.Step{
			{ID: "failing", Type: "shell", Command: []string{"false"}},
		},
		Order: []string{"failing"},
	}

	opts := Options{
		Jobs:           1,
		DefaultTimeout: 10 * time.Second,
		FailFast:       true,
		OutDir:         outDir,
	}

	results, err := Execute(context.Background(), p, opts)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if results.Status != "failed" {
		t.Errorf("expected status 'failed', got %q", results.Status)
	}

	if len(results.Steps) != 1 {
		t.Errorf("expected 1 step result, got %d", len(results.Steps))
	}

	if results.Steps[0].Status != "failed" {
		t.Errorf("expected step status 'failed', got %q", results.Steps[0].Status)
	}

	if results.Steps[0].ExitCode != 1 {
		t.Errorf("expected exit code 1, got %d", results.Steps[0].ExitCode)
	}
}

// TestExecute_DependencySkip verifies that steps depending on a failed step are skipped.
func TestExecute_DependencySkip(t *testing.T) {
	t.Parallel()

	outDir := t.TempDir()

	p := &plan.Plan{
		Version:     1,
		ProjectName: "test",
		Profile:     "default",
		ConfigHash:  "abc123",
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		Steps: []plan.Step{
			{ID: "failing", Type: "shell", Command: []string{"false"}},
			{ID: "dependent", Type: "shell", Command: []string{"echo", "dependent"}, Deps: []string{"failing"}},
		},
		Order: []string{"failing", "dependent"},
	}

	opts := Options{
		Jobs:           4,
		DefaultTimeout: 10 * time.Second,
		FailFast:       false,
		OutDir:         outDir,
	}

	results, err := Execute(context.Background(), p, opts)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if results.Status != "failed" {
		t.Errorf("expected overall status 'failed', got %q", results.Status)
	}

	// Find the dependent step result.
	var depResult *StepResult
	for i := range results.Steps {
		if results.Steps[i].ID == "dependent" {
			depResult = &results.Steps[i]
			break
		}
	}

	if depResult == nil {
		t.Fatal("dependent step result not found")
	}

	if depResult.Status != "skipped" {
		t.Errorf("expected dependent step status 'skipped', got %q", depResult.Status)
	}

	if depResult.Error != "dependency failed" {
		t.Errorf("expected error 'dependency failed', got %q", depResult.Error)
	}
}

// TestExecute_Concurrency verifies that multiple independent steps run concurrently.
func TestExecute_Concurrency(t *testing.T) {
	t.Parallel()

	outDir := t.TempDir()

	// Three independent steps that each sleep 100ms.
	p := &plan.Plan{
		Version:     1,
		ProjectName: "test",
		Profile:     "default",
		ConfigHash:  "abc123",
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		Steps: []plan.Step{
			{ID: "a", Type: "shell", Command: []string{"sleep", "0.1"}},
			{ID: "b", Type: "shell", Command: []string{"sleep", "0.1"}},
			{ID: "c", Type: "shell", Command: []string{"sleep", "0.1"}},
		},
		Order: []string{"a", "b", "c"},
	}

	opts := Options{
		Jobs:           3,
		DefaultTimeout: 10 * time.Second,
		FailFast:       true,
		OutDir:         outDir,
	}

	start := time.Now()
	results, err := Execute(context.Background(), p, opts)
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if results.Status != "success" {
		t.Errorf("expected status 'success', got %q", results.Status)
	}

	// If running sequentially, it would take ~300ms. With concurrency=3, should be ~100ms.
	// Allow some overhead, but it should be significantly less than 500ms.
	if elapsed >= 500*time.Millisecond {
		t.Errorf("execution took %v, expected < 500ms (suggests insufficient concurrency)", elapsed)
	}
}

// TestExecute_Retries verifies that failed steps are retried and eventually succeed.
func TestExecute_Retries(t *testing.T) {
	t.Parallel()

	outDir := t.TempDir()

	// Create a marker file location in the temp directory.
	markerFile := filepath.Join(outDir, "marker")

	// This command will fail the first time (marker doesn't exist), then succeed.
	// It creates the marker on the first attempt, so the second attempt succeeds.
	cmd := []string{"sh", "-c", "test -f " + markerFile + " || (touch " + markerFile + " && exit 1)"}

	p := &plan.Plan{
		Version:     1,
		ProjectName: "test",
		Profile:     "default",
		ConfigHash:  "abc123",
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		Steps: []plan.Step{
			{ID: "retry-test", Type: "shell", Command: cmd, Retries: 1},
		},
		Order: []string{"retry-test"},
	}

	opts := Options{
		Jobs:           1,
		DefaultTimeout: 10 * time.Second,
		FailFast:       true,
		OutDir:         outDir,
	}

	results, err := Execute(context.Background(), p, opts)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if results.Status != "success" {
		t.Errorf("expected status 'success', got %q", results.Status)
	}

	if len(results.Steps) != 1 {
		t.Errorf("expected 1 step result, got %d", len(results.Steps))
	}

	if results.Steps[0].Status != "success" {
		t.Errorf("expected step status 'success', got %q", results.Steps[0].Status)
	}

	if results.Steps[0].Attempt != 2 {
		t.Errorf("expected attempt 2, got %d", results.Steps[0].Attempt)
	}
}

// TestExecute_LogCapture verifies that step output is captured in log files.
func TestExecute_LogCapture(t *testing.T) {
	t.Parallel()

	outDir := t.TempDir()

	p := &plan.Plan{
		Version:     1,
		ProjectName: "test",
		Profile:     "default",
		ConfigHash:  "abc123",
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		Steps: []plan.Step{
			{ID: "log-test", Type: "shell", Command: []string{"echo", "hello-from-log"}},
		},
		Order: []string{"log-test"},
	}

	opts := Options{
		Jobs:           1,
		DefaultTimeout: 10 * time.Second,
		FailFast:       true,
		OutDir:         outDir,
	}

	results, err := Execute(context.Background(), p, opts)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if results.Status != "success" {
		t.Errorf("expected status 'success', got %q", results.Status)
	}

	if len(results.Steps) != 1 {
		t.Errorf("expected 1 step result, got %d", len(results.Steps))
	}

	logPath := results.Steps[0].LogFile
	if logPath == "" {
		t.Fatal("expected log file path in result")
	}

	// Read the log file and verify it contains the expected output.
	logContent, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("failed to read log file %q: %v", logPath, err)
	}

	if !strings.Contains(string(logContent), "hello-from-log") {
		t.Errorf("expected log to contain 'hello-from-log', got: %q", string(logContent))
	}
}

func TestExecuteSingleWorkerChain(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	p := &plan.Plan{
		Steps: []plan.Step{
			{ID: "build", Type: "shell", Command: []string{"true"}},
			{ID: "test", Type: "shell", Deps: []string{"build"}, Command: []string{"true"}},
			{ID: "package", Type: "shell", Deps: []string{"test"}, Command: []string{"true"}},
		},
		Order: []string{"build", "test", "package"},
	}
	result, err := Execute(ctx, p, Options{Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range p.Order {
		if step := result.Steps[i]; step.ID != id || step.Status != "success" {
			t.Fatalf("expected successful %s, got %+v", id, step)
		}
	}
}

func TestExecuteSkipsTransitiveDependents(t *testing.T) {
	t.Parallel()
	p := &plan.Plan{
		Steps: []plan.Step{
			{ID: "build", Type: "shell", Command: []string{"false"}},
			{ID: "test", Type: "shell", Deps: []string{"build"}, Command: []string{"true"}},
			{ID: "publish", Type: "shell", Deps: []string{"test"}, Command: []string{"true"}},
			{ID: "lint", Type: "shell", Command: []string{"true"}},
		},
		Order: []string{"build", "test", "publish", "lint"},
	}
	result, err := Execute(t.Context(), p, Options{Jobs: 4, FailFast: false})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"failed", "skipped", "skipped", "success"} {
		step := result.Steps[i]
		if step.Status != want || (want == "skipped" && (step.Attempt != 0 || step.Error != "dependency failed")) {
			t.Errorf("expected %s, got %+v", want, step)
		}
	}
}

func TestExecuteRejectsInvalidJobs(t *testing.T) {
	t.Parallel()
	for _, jobs := range []int{0, -1} {
		if _, err := Execute(t.Context(), &plan.Plan{}, Options{Jobs: jobs}); err == nil {
			t.Errorf("accepted %d jobs", jobs)
		}
	}
}

func TestExecuteRejectsInvalidOrderBeforeRunning(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	p := &plan.Plan{
		Steps: []plan.Step{
			{ID: "build", Type: "shell", Command: []string{"touch", marker}},
			{ID: "test", Type: "shell", Deps: []string{"build"}, Command: []string{"true"}},
		},
	}
	for _, order := range [][]string{{"build"}, {"build", "unknown"}, {"build", "build"}, {"test", "build"}} {
		p.Order = order
		if _, err := Execute(t.Context(), p, Options{Jobs: 1}); err == nil {
			t.Errorf("accepted invalid order %v", order)
		}
	}
	p.Steps[1] = p.Steps[0]
	p.Order = []string{"build", "test"}
	if _, err := Execute(t.Context(), p, Options{Jobs: 1}); err == nil {
		t.Error("accepted duplicate step definitions")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("expected no command to run, stat error = %v", err)
	}
}

func TestCancellationDuringRetryDelay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		// A malformed timeout fails before starting a child process.
		step := plan.Step{ID: "build", Type: "shell", Command: []string{"true"}, Timeout: "bad", Retries: 2}
		result := executeStep(ctx, step, Options{})
		if ctx.Err() == nil || result.Attempt != 1 || result.Status != "failed" {
			t.Fatalf("expected cancellation during the first retry delay, got %+v", result)
		}
	})
}

func TestExecuteCancelledBeforeStart(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	p := &plan.Plan{
		Steps: []plan.Step{{ID: "build", Type: "shell", Command: []string{"true"}}},
		Order: []string{"build"},
	}
	result, err := Execute(ctx, p, Options{Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "failed" || result.Steps[0].Status != "skipped" || result.Steps[0].Attempt != 0 {
		t.Fatalf("cancelled run reported %+v", result)
	}
}
