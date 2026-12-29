// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/somethingwithproof/ranclean/internal/receipt"
)

const verifyConfig = `version: 1
project: {name: example}
profiles:
  default:
    steps:
      - {id: lint, type: shell, command: ["true"]}
      - {id: test, type: shell, deps: [lint], command: ["sh", "-c", "echo checking; ! grep bug code.txt"]}
  quick:
    steps:
      - {id: lint, type: shell, command: ["true"]}
  format:
    steps:
      - {id: rewrite, type: shell, command: ["sh", "-c", "echo formatted >> code.txt"]}
`

func gitIn(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func put(t *testing.T, name, data string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// inRepo moves the test to a committed repository without a .gitignore, so
// Ranclean's own output must not count as a change.
func inRepo(t *testing.T) {
	t.Helper()
	inWorkspace(t, verifyConfig)
	put(t, "code.txt", "fine\n")
	gitIn(t, "init", "-q")
	gitIn(t, "add", "-A")
	gitIn(t, "commit", "-qm", "first")
}

func cli(args ...string) (code int, stdout, stderr string) {
	var out, errs bytes.Buffer
	code = run(args, &out, &errs)
	return code, out.String(), errs.String()
}

func expect(t *testing.T, want int, text string, args ...string) {
	t.Helper()
	code, stdout, stderr := cli(args...)
	if code != want || !strings.Contains(stdout, text) {
		t.Fatalf("%v: exit status %d, want %d with %q\n%s%s", args, code, want, text, stdout, stderr)
	}
}

func TestVerifyFollowsTheCode(t *testing.T) {
	inRepo(t)
	expect(t, 1, "ranclean run", "verify")
	expect(t, 0, "", "run")
	expect(t, 0, "VERIFIED", "verify")

	put(t, "code.txt", "still fine\n")
	expect(t, 1, "the code changed after the last run", "verify")
	expect(t, 0, "", "run")
	expect(t, 0, "with uncommitted changes", "verify")

	gitIn(t, "commit", "-qam", "second")
	code, stdout, _ := cli("verify")
	if code != 0 || strings.Contains(stdout, "uncommitted") {
		t.Fatalf("committing the tested code gave %d: %s", code, stdout)
	}
}

func TestVerifyRejectsRunsThatProveLess(t *testing.T) {
	inRepo(t)
	expect(t, 0, "", "run", "--step", "lint")
	expect(t, 1, "the last run left out: test", "verify")

	expect(t, 0, "", "run", "--profile", "quick")
	expect(t, 1, `profile "quick"`, "verify")
	expect(t, 0, "VERIFIED", "verify", "--profile", "quick")

	expect(t, 0, "", "run", "--profile", "format")
	expect(t, 1, "changed while the steps were running", "verify", "--profile", "format")

	expect(t, 0, "", "run")
	put(t, ".ranclean.yaml", strings.Replace(verifyConfig, "! grep bug code.txt", "true", 1))
	expect(t, 1, "the configuration changed", "verify")
}

func TestRunRecordsPartialSelection(t *testing.T) {
	inRepo(t)
	for _, tc := range []struct {
		args    []string
		partial bool
	}{
		{[]string{"run"}, false},
		{[]string{"run", "--step", "lint"}, true},
		{[]string{"run", "--step", "test"}, false},
	} {
		expect(t, 0, "", tc.args...)
		r, err := receipt.Load(receiptPath)
		if err != nil || r.Partial != tc.partial || r.CreatedAt == "" {
			t.Errorf("%v: %+v, %v", tc.args, r, err)
		}
	}
}

func TestFailedRunReplacesAnEarlierSuccess(t *testing.T) {
	inRepo(t)
	expect(t, 0, "", "run")
	put(t, "code.txt", "bug\n")
	expect(t, 1, "First failure: test (exit status 1)", "run")
	expect(t, 1, "    bug\n", "run")
	expect(t, 1, "these steps did not pass: test (failed)", "verify")
}

func TestInterruptedRunLeavesNoReceipt(t *testing.T) {
	inRepo(t)
	expect(t, 0, "", "run")
	// Any run that starts must withdraw the old receipt, even if it never finishes.
	expect(t, 1, "", "run", "--jobs", "0")
	if _, err := os.Stat(receiptPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old receipt survived: %v", err)
	}
}

func TestVerifyJSON(t *testing.T) {
	inRepo(t)
	type report struct {
		Tree     string
		Profile  string
		Problems []receipt.Problem
		Verified bool
	}
	check := func(want int) report {
		t.Helper()
		code, stdout, _ := cli("verify", "--json")
		var got report
		if err := json.Unmarshal([]byte(stdout), &got); err != nil || code != want {
			t.Fatalf("exit status %d, %v\n%s", code, err, stdout)
		}
		return got
	}
	if got := check(1); got.Verified || len(got.Problems) != 1 || got.Problems[0].Code != "no_receipt" {
		t.Errorf("without a run: %+v", got)
	}
	expect(t, 0, "", "run")
	if got := check(0); !got.Verified || got.Problems == nil || len(got.Problems) != 0 || got.Tree == "" || got.Profile != "default" {
		t.Errorf("after a run: %+v", got)
	}
	if code := run([]string{"verify", "--json"}, failingWriter{}, io.Discard); code != 1 {
		t.Errorf("unwritable report: exit status %d", code)
	}
}

func TestOutsideGit(t *testing.T) {
	inWorkspace(t, testConfig)
	code, _, stderr := cli("run")
	if code != 0 || !strings.Contains(stderr, "no receipt") {
		t.Fatalf("exit status %d\n%s", code, stderr)
	}
	expect(t, 1, "not a git repository", "verify")
}

func TestVerifyArguments(t *testing.T) {
	inRepo(t)
	expect(t, 0, "", "verify", "--help")
	expect(t, 1, "", "verify", "--profile", "gone")
	expect(t, 1, "", "verify", "extra")
}

func TestReceiptFileErrors(t *testing.T) {
	inRepo(t)
	// A directory in the way cannot be withdrawn, so no step may start.
	if err := os.MkdirAll(filepath.Join(receiptPath, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := cli("run")
	if code != 1 || !strings.Contains(stderr, "remove old receipt") || strings.Contains(stderr, "executing step") {
		t.Errorf("exit status %d\n%s", code, stderr)
	}
	if err := os.RemoveAll(".ranclean"); err != nil {
		t.Fatal(err)
	}
	// Without its ignore file, Ranclean's output would change the snapshot.
	if err := os.MkdirAll(".ranclean/.gitignore", 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr = cli("run"); code != 1 || !strings.Contains(stderr, "ignore output directory") {
		t.Errorf("exit status %d\n%s", code, stderr)
	}
}

func TestReceiptLostDuringRun(t *testing.T) {
	inRepo(t)
	for script, want := range map[string]string{
		"rm -rf .git": "no receipt",
		"mkdir -p .ranclean/out/receipt.json/child": "write receipt",
	} {
		put(t, ".ranclean.yaml", `{version: 1, project: {name: x}, profiles: {default: {steps: [{id: a, type: shell, command: [sh, -c, "`+script+`"]}]}}}`)
		_ = os.RemoveAll(".ranclean")
		gitIn(t, "init", "-q")
		if _, _, stderr := cli("run"); !strings.Contains(stderr, want) {
			t.Errorf("%s: want %q in\n%s", script, want, stderr)
		}
	}
}
