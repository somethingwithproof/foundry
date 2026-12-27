// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/somethingwithproof/ranclean/internal/plan"
)

func shellStep(id, script string) plan.Step {
	return plan.Step{ID: id, Type: "shell", Command: []string{"sh", "-c", script}}
}

func runSteps(ctx context.Context, t *testing.T, failFast bool, steps ...plan.Step) *ExecutionResult {
	t.Helper()
	p := &plan.Plan{Steps: steps}
	for _, step := range steps {
		p.Order = append(p.Order, step.ID)
	}
	result, err := Execute(ctx, p, Options{Jobs: len(steps), FailFast: failFast, OutDir: t.TempDir(), DefaultTimeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestFirstFailureIsTheCauseNotTheCancelledSteps(t *testing.T) {
	t.Parallel()
	// "a" is listed first but only stops because "b" failed.
	result := runSteps(t.Context(), t, true, shellStep("a", "sleep 30"), shellStep("b", "echo broken; exit 3"))
	got := result.FirstFailure
	if got == nil || got.ID != "b" || got.ExitCode != 3 || got.LogTail != "broken" || !strings.HasSuffix(got.LogFile, "b.1.log") {
		t.Fatalf("first failure = %+v", got)
	}
}

func TestFirstFailureKeepsTheEarliestWhenOthersFollow(t *testing.T) {
	t.Parallel()
	result := runSteps(t.Context(), t, false, shellStep("a", "sleep 0.5; exit 1"), shellStep("b", "exit 2"))
	if got := result.FirstFailure; got == nil || got.ID != "b" {
		t.Fatalf("first failure = %+v", got)
	}
}

func TestNoFirstFailure(t *testing.T) {
	t.Parallel()
	if got := runSteps(t.Context(), t, true, shellStep("a", "true")).FirstFailure; got != nil {
		t.Errorf("successful run reported %+v", got)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if got := runSteps(ctx, t, true, shellStep("a", "sleep 30")).FirstFailure; got != nil {
		t.Errorf("interrupted run blamed a step: %+v", got)
	}
}

func TestFailureTailIsShort(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, script, first, last string }{
		{"many lines", "seq 1 5000; exit 1", "4981", "5000"},
		{"long lines", "for i in 1 2 3 4 5 6; do printf '%01500d\\n' $i; done; exit 1", strings.Repeat("0", 1499) + "5", strings.Repeat("0", 1499) + "6"},
		{"one huge line", "printf '%09000d' 7; exit 1", strings.Repeat("0", tailBytes-1) + "7", strings.Repeat("0", tailBytes-1) + "7"},
		{"invalid UTF-8", "printf 'bad \\377 byte'; exit 1", "bad \uFFFD byte", "bad \uFFFD byte"},
	} {
		tail := runSteps(t.Context(), t, true, shellStep("a", tc.script)).FirstFailure.LogTail
		lines := strings.Split(tail, "\n")
		if len(lines) > tailLines || lines[0] != tc.first || lines[len(lines)-1] != tc.last {
			t.Errorf("%s: %d lines, from %.40q to %.40q", tc.name, len(lines), lines[0], lines[len(lines)-1])
		}
	}
	if got := tailLog(""); got != "" {
		t.Errorf("missing log gave %q", got)
	}
}
