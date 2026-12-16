// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/foundry-ci/foundry/internal/i18n"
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
