// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/somethingwithproof/foundry/internal/i18n"
	"github.com/somethingwithproof/foundry/internal/plan"
)

// Run the real CLI in a child process so the tests observe os.Exit and filesystem effects.
func TestMain(m *testing.M) {
	if os.Getenv("ANVIL_TEST_CLI") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestCommandArguments(t *testing.T) {
	const config = `version: 1
project:
  name: example
profiles:
  default:
    steps:
      - id: quick
        type: shell
        command: ["sh", "-c", "echo quick > ran"]
  subset:
    extends: default
    steps:
      - id: test
        type: shell
        deps: ["quick"]
        env: {RESULT: success}
        command: ["sh", "-c", "echo $RESULT >> ran"]
      - id: unrelated
        type: shell
        command: ["false"]
  restricted:
    extends: default
    steps:
      - id: blocked
        type: script
  strict:
    steps:
      - id: check
        type: shell
        command: ["echo", "strict"]
  failures:
    steps:
      - id: build
        type: shell
        command: ["false"]
      - id: test
        type: shell
        deps: ["build"]
        command: ["true"]
      - id: publish
        type: shell
        deps: ["test"]
        command: ["true"]
      - id: lint
        type: shell
        command: ["false"]
      - id: docs
        type: shell
        command: ["echo", "independent"]
  "-lang":
    extends: strict
  "--lang":
    extends: strict
`
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := func(t *testing.T, args ...string) *exec.Cmd {
		t.Helper()
		cmd := exec.Command(executable, args...)
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), "ANVIL_TEST_CLI=1", "LC_ALL=C")
		if err := os.WriteFile(filepath.Join(cmd.Dir, ".foundry.yaml"), []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	t.Run("valid flags select the requested profile", func(t *testing.T) {
		cmd := command(t, "--lang", "en", "run", "--json=false", "--profile", "strict")
		if output, err := cmd.Output(); err != nil || !bytes.Contains(output, []byte("check [success]")) {
			t.Fatalf("expected the strict profile to run, got %v\n%s", err, output)
		}
	})
	for _, tc := range []struct {
		name    string
		effects string
		args    []string
		order   []string
	}{
		{"with prerequisites", "quick\nsuccess\n", []string{"--step", "test"}, []string{"quick", "test"}},
		{"without prerequisites", "success\n", []string{"--step=test", "--no-deps"}, []string{"test"}},
		{"explicit prerequisites", "quick\nsuccess\n", []string{"--no-deps", "--step=test", "--step", "quick", "--step=test"}, []string{"quick", "test"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := command(t, append([]string{"run", "--profile", "subset", "--json"}, tc.args...)...)
			output, err := cmd.Output()
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			var result struct{ Steps []struct{ ID string } }
			if err = json.Unmarshal(output, &result); err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, step := range result.Steps {
				ids = append(ids, step.ID)
			}
			data, err := os.ReadFile(filepath.Join(cmd.Dir, ".foundry", "out", "plan.json"))
			if err != nil {
				t.Fatal(err)
			}
			var p plan.Plan
			if err = json.Unmarshal(data, &p); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(ids, tc.order) || !slices.Equal(p.Order, tc.order) || len(p.Steps) != len(tc.order) {
				t.Fatalf("want %v, got results %v and plan %+v", tc.order, ids, p)
			}
			if got, err := os.ReadFile(filepath.Join(cmd.Dir, "ran")); err != nil || string(got) != tc.effects {
				t.Fatalf("step effects: got %q, %v, want %q", got, err, tc.effects)
			}
		})
	}
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"--profile", "subset", "--step", "quick", "--step=missing"}, []string{"missing", "quick", "test", "unrelated"}},
		{[]string{"--profile", "restricted", "--step", "quick", "--no-deps"}, []string{"policy", "blocked"}},
		{[]string{"--no-deps"}, []string{"--step", "--no-deps"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			cmd := command(t, append([]string{"run"}, tc.args...)...)
			output, err := cmd.CombinedOutput()
			if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
				t.Fatalf("expected exit 1, got %v: %s", err, output)
			}
			for _, want := range tc.want {
				if !strings.Contains(string(output), want) {
					t.Errorf("missing %q in %s", want, output)
				}
			}
			for _, path := range []string{".foundry", "ran"} {
				if _, err := os.Stat(filepath.Join(cmd.Dir, path)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("%s must be absent after selection error, got %v", path, err)
				}
			}
		})
	}
	t.Run("run stops on the first failure by default", func(t *testing.T) {
		// With one worker, only one of the two independent failures can run.
		cmd := command(t, "run", "--profile", "failures", "--jobs", "1")
		output, err := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || bytes.Count(output, []byte("[failed]")) != 1 {
			t.Fatalf("expected one failed step and exit 1, got %v\n%s", err, output)
		}
	})
	t.Run("keep going skips transitive dependents and still fails", func(t *testing.T) {
		cmd := command(t, "run", "--profile", "failures", "--jobs", "1", "--keep-going")
		output, err := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
			t.Fatalf("expected exit 1, got %v\n%s", err, output)
		}
		for _, step := range []string{"✗ build [failed]", "✗ lint [failed]", "- test [skipped]", "- publish [skipped]", "✓ docs [success]"} {
			if !strings.Contains(string(output), step) {
				t.Errorf("missing %q in summary:\n%s", step, output)
			}
		}
	})
	for _, args := range [][]string{
		{"version", "-lang", "fr", "--lang", "de"},
		{"--lang=fr", "version", "-lang=de"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			cmd := command(t, args...)
			want := i18n.New("de").T("version.line", version, commit, buildDate)
			if output, err := cmd.Output(); err != nil || strings.TrimSpace(string(output)) != want {
				t.Fatalf("expected German version output, got %v\n%s", err, output)
			}
		})
	}
	t.Run("subcommand help uses the last locale", func(t *testing.T) {
		cmd := command(t, "--lang", "de", "run", "-lang", "fr", "--help")
		output, err := cmd.CombinedOutput()
		if !bytes.Contains(output, []byte(i18n.New("fr").T("flag.profile"))) {
			t.Fatalf("expected French flag help, got %v\n%s", err, output)
		}
	})
	for _, args := range [][]string{
		{"run", "-config", "-lang", "-profile", "--lang"},
		{"run", "--config", "--lang", "--profile", "-lang"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			cmd := command(t, args...)
			if err := os.Rename(filepath.Join(cmd.Dir, ".foundry.yaml"), filepath.Join(cmd.Dir, args[2])); err != nil {
				t.Fatal(err)
			}
			if output, err := cmd.CombinedOutput(); err != nil || !bytes.Contains(output, []byte("check [success]")) {
				t.Fatalf("expected literal config and profile names to work, got %v\n%s", err, output)
			}
		})
	}
	for _, args := range [][]string{
		{"run", "strict"},
		{"run", "--json", "false", "--profile", "strict"},
		{"run", "--", "--profile", "strict"},
		{"run", "--lang", "--profile=strict"},
		{"run", "-lang", "--profile=strict"},
		{"run", "-lang", "--profile=strict", "-lang", "en"},
		{"run", "-lang", "--lang", "fr", "strict"},
		{"version", "-lang", "--lang", "fr", "xyz"},
		{"run", "--jobs", "--lang", "en", "1"},
		{"run", "-jobs", "-lang", "en", "1"},
		{"run", "--lang", "--"},
		{"run", "--lang", ""},
		{"run", "--lang"},
		{"run", "-lang="},
		{"--lang=", "run"},
		{"plan", "strict"},
		{"doctor", "missing.yaml"},
		{"version", "extra"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			cmd := command(t, args...)
			output, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || !bytes.Contains(output, []byte("Usage")) {
				t.Errorf("expected a usage error, got %v\n%s", err, output)
			}
			for _, path := range []string{".foundry", "ran"} {
				if _, err := os.Stat(filepath.Join(cmd.Dir, path)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("%s must be absent after a usage error, got %v", path, err)
				}
			}
		})
	}
}

func TestExtractGlobalLang(t *testing.T) {
	lang, rest := extractGlobalLang([]string{"--lang", "de", "version", "--json"})
	if lang != "de" {
		t.Fatalf("lang = %q, want de", lang)
	}
	if len(rest) != 2 || rest[0] != "version" || rest[1] != "--json" {
		t.Fatalf("rest = %v, want [version --json]", rest)
	}

	lang, rest = extractGlobalLang([]string{"plan", "--lang=ja", "--profile", "ci"})
	if lang != "ja" {
		t.Fatalf("lang = %q, want ja", lang)
	}
	if len(rest) != 3 || rest[0] != "plan" {
		t.Fatalf("rest = %v", rest)
	}

	lang, rest = extractGlobalLang([]string{"run", "-lang", "unknown", "--profile=strict"})
	if lang != "unknown" || len(rest) != 2 || rest[1] != "--profile=strict" {
		t.Fatalf("unexpected language or profile: %q, %v", lang, rest)
	}

	lang, rest = extractGlobalLang([]string{"run", "--step", "--lang", "--lang=de"})
	if lang != "de" || !slices.Equal(rest, []string{"run", "--step", "--lang"}) {
		t.Fatalf("step name changed: %q, %v", lang, rest)
	}

	lang, rest = extractGlobalLang([]string{"run", "--", "--lang=ja"})
	if lang != "" || len(rest) != 3 || rest[1] != "--" || rest[2] != "--lang=ja" {
		t.Fatalf("unexpected language or arguments after --: %q, %v", lang, rest)
	}
}

func TestPrintUsageLocalized(t *testing.T) {
	t.Cleanup(func() {
		i18n.Init("en")
	})

	i18n.Init("en")
	var enBuf bytes.Buffer
	printUsage(&enBuf)
	if !strings.Contains(enBuf.String(), "Usage: anvil <command> [flags]") {
		t.Fatalf("unexpected English usage:\n%s", enBuf.String())
	}

	i18n.Init("fr")
	var frBuf bytes.Buffer
	printUsage(&frBuf)
	if frBuf.String() == enBuf.String() {
		t.Fatal("expected French usage output to differ from English")
	}
}

// TestDisplayVersion checks that a linked version wins and that an installed
// module reports its own version instead of "dev".
func TestDisplayVersion(t *testing.T) {
	module := func(version string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: version}}
	}
	tests := []struct {
		linked string
		info   *debug.BuildInfo
		want   string
	}{
		{"dev", module("v0.1.0"), "v0.1.0"},
		{"v0.2.0", module("v0.1.0"), "v0.2.0"},
		{"dev", module("(devel)"), "dev"},
		{"dev", module(""), "dev"},
		{"dev", nil, "dev"},
	}
	for _, tt := range tests {
		if got := displayVersion(tt.linked, tt.info); got != tt.want {
			t.Errorf("displayVersion(%q, %v) = %q, want %q", tt.linked, tt.info, got, tt.want)
		}
	}
}
