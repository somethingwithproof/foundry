// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

// Package exec provides execution logic for Ranclean plans.
package exec

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/somethingwithproof/ranclean/internal/plan"
	"github.com/somethingwithproof/ranclean/internal/util"
)

const (
	retryDelay = 100 * time.Millisecond
	// killGrace is how long a cancelled step may clean up before it is killed.
	killGrace = 5 * time.Second
)

// Options configures execution behavior.
type Options struct {
	OutDir         string        // Directory for output logs
	DefaultTimeout time.Duration // Default timeout for steps without explicit timeout
	Jobs           int           // Number of concurrent jobs
	FailFast       bool          // Stop execution on first failure
}

// StepResult represents the result of executing a single step.
type StepResult struct {
	ID       string `json:"id"`
	Status   string `json:"status"` // success, failed, skipped
	Error    string `json:"error,omitempty"`
	LogFile  string `json:"log_file,omitempty"`
	Duration string `json:"duration"`
	ExitCode int    `json:"exit_code"`
	Attempt  int    `json:"attempt"` // Number of attempts made (1-indexed)
}

// ExecutionResult represents the overall result of executing a plan.
type ExecutionResult struct {
	// FirstFailure is the earliest step that failed by itself. Steps that were
	// stopped or skipped because of it, or by a signal, are never reported here.
	FirstFailure *Failure     `json:"first_failure,omitempty"`
	Status       string       `json:"status"`
	Duration     string       `json:"duration"`
	Steps        []StepResult `json:"steps"`
}

// Execute runs the given plan according to the specified options.
func Execute(ctx context.Context, p *plan.Plan, opts Options) (*ExecutionResult, error) {
	if p == nil {
		return nil, fmt.Errorf("execute: plan is nil")
	}

	if opts.Jobs < 1 {
		return nil, fmt.Errorf("execute: jobs must be positive")
	}
	if len(p.Steps) != len(p.Order) {
		return nil, fmt.Errorf("execute: expected %d ordered steps, got %d", len(p.Steps), len(p.Order))
	}

	startTime := time.Now()

	// Create output directory if needed.
	if opts.OutDir != "" {
		if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
			return nil, fmt.Errorf("execute: create output directory: %w", err)
		}
	}

	// Build step lookup map.
	stepMap := make(map[string]plan.Step, len(p.Steps))
	for _, step := range p.Steps {
		if _, exists := stepMap[step.ID]; exists {
			return nil, fmt.Errorf("execute: duplicate step %q", step.ID)
		}
		stepMap[step.ID] = step
	}

	// Validate the dependency order before starting any commands.
	index := make(map[string]int, len(p.Order))
	done := make([]chan struct{}, len(p.Order))
	for i, id := range p.Order {
		step, exists := stepMap[id]
		if !exists {
			return nil, fmt.Errorf("execute: step %q in order but not in steps", id)
		}
		if _, duplicate := index[id]; duplicate {
			return nil, fmt.Errorf("execute: duplicate step %q in order", id)
		}
		for _, dep := range step.Deps {
			if _, ok := index[dep]; !ok {
				return nil, fmt.Errorf("execute: step %q requires %q earlier in order", id, dep)
			}
		}
		index[id] = i
		done[i] = make(chan struct{})
	}

	execCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	sem := make(chan struct{}, opts.Jobs)
	stepResults := make([]StepResult, len(p.Order))
	var firstFailure *Failure
	var recordFailure sync.Once
	var wg sync.WaitGroup
	for i, id := range p.Order {
		step := stepMap[id]
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Closing done publishes this step's final result to all dependents.
			defer close(done[i])
			stepResults[i] = StepResult{ID: id, Status: "skipped", Error: "execution cancelled", Duration: "0s"}

			// Waiting for prerequisites must never consume a worker slot.
			for _, dep := range step.Deps {
				j := index[dep]
				select {
				case <-execCtx.Done():
				case <-done[j]:
				}
				// A fail-fast run cancels before it closes done, so checking for
				// cancellation first reports the same reason every time.
				if execCtx.Err() != nil {
					return
				}
				if stepResults[j].Status != "success" {
					stepResults[i].Error = "dependency failed"
					return
				}
			}
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-execCtx.Done():
			}
			if execCtx.Err() != nil {
				return
			}
			stepResults[i] = *executeStep(execCtx, step, opts)
			if stepResults[i].Status == "failed" && execCtx.Err() == nil {
				recordFailure.Do(func() { firstFailure = newFailure(stepResults[i]) })
			}
			if opts.FailFast && stepResults[i].Status == "failed" {
				cancel()
			}
		}()
	}
	wg.Wait()

	overallStatus := "success"
	for _, result := range stepResults {
		if result.Status != "success" {
			overallStatus = "failed"
			break
		}
	}

	duration := time.Since(startTime)

	return &ExecutionResult{
		FirstFailure: firstFailure,
		Status:       overallStatus,
		Steps:        stepResults,
		Duration:     duration.String(),
	}, nil
}

// executeStep executes a single step with retries.
func executeStep(ctx context.Context, step plan.Step, opts Options) *StepResult {
	stepStart := time.Now()
	for attempt := 1; ; attempt++ {
		result := executeStepAttempt(ctx, step, opts, attempt)
		if result.Status == "success" || attempt > step.Retries || !waitForRetry(ctx) {
			result.Duration = time.Since(stepStart).String()
			return result
		}
	}
}

// waitForRetry pauses between attempts and reports whether to try again.
func waitForRetry(ctx context.Context) bool {
	select {
	case <-time.After(retryDelay):
		return true
	case <-ctx.Done():
		return false
	}
}

// CheckTool checks if a tool is available by running it with the given argument.
func CheckTool(toolName, arg string) error {
	cmd := exec.Command(toolName, arg)
	return cmd.Run()
}

// DefaultOptions returns default execution options.
func DefaultOptions() Options {
	return Options{
		Jobs:           4,
		DefaultTimeout: 5 * time.Minute,
		FailFast:       true,
		OutDir:         ".ranclean/out",
	}
}

// WriteResults writes execution results to a JSON file in the output directory.
func WriteResults(results *ExecutionResult, outDir string) error {
	if results == nil {
		return fmt.Errorf("write results: results is nil")
	}

	if outDir == "" {
		return fmt.Errorf("write results: output directory is empty")
	}

	if err := util.WriteJSON(filepath.Join(outDir, "results.json"), results); err != nil {
		return fmt.Errorf("write results: %w", err)
	}
	return nil
}

// executeStepAttempt executes a single attempt of a step.
func executeStepAttempt(ctx context.Context, step plan.Step, opts Options, attempt int) *StepResult {
	result := &StepResult{
		ID:      step.ID,
		Status:  "failed",
		Attempt: attempt,
	}

	// Only shell type is supported currently.
	if step.Type != "shell" {
		result.Error = fmt.Sprintf("unsupported step type: %s", step.Type)
		return result
	}

	if len(step.Command) == 0 {
		result.Error = "empty command"
		return result
	}

	timeout := opts.DefaultTimeout
	if step.Timeout != "" {
		parsedTimeout, err := time.ParseDuration(step.Timeout)
		if err != nil {
			result.Error = fmt.Sprintf("invalid timeout: %v", err)
			return result
		}
		timeout = parsedTimeout
	}
	stepCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		stepCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	cmd := exec.CommandContext(stepCtx, step.Command[0], step.Command[1:]...)
	if len(step.Env) > 0 {
		cmd.Env = os.Environ()
		for k, v := range step.Env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	if opts.OutDir != "" {
		logPath := filepath.Join(opts.OutDir, fmt.Sprintf("%s.%d.log", step.ID, attempt))
		logFile, err := os.Create(logPath)
		if err != nil {
			result.Error = fmt.Sprintf("create log file: %v", err)
			return result
		}
		defer func() { _ = logFile.Close() }()
		cmd.Stdout = logFile
		cmd.Stderr = logFile
		result.LogFile = logPath
	}

	slog.Info("executing step", "id", step.ID, "attempt", attempt, "command", step.Command)
	err := runCommand(cmd, killGrace)
	if err == nil {
		result.Status = "success"
		return result
	}

	result.ExitCode = -1
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		result.ExitCode = exitErr.ExitCode()
	}
	switch {
	case ctx.Err() != nil:
		result.Error = "execution cancelled"
	case stepCtx.Err() != nil:
		result.Error = fmt.Sprintf("timed out after %s", timeout)
	default:
		result.Error = err.Error()
	}
	return result
}
