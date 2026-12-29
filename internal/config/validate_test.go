// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const minimal = `version: 1
project: {name: example}
profiles:
  default:
    steps:
      - {id: build, type: shell, command: ["true"]}
`

func TestLoad(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), ".ranclean.yaml")
	if _, err := Load(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected a missing file error, got %v", err)
	}
	if _, err := RawBytes(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected a missing file error, got %v", err)
	}
	if err := os.WriteFile(path, []byte(minimal), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.Project.Name != "example" {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	if raw, err := RawBytes(path); err != nil || string(raw) != minimal {
		t.Fatalf("raw bytes changed: %q, %v", raw, err)
	}
}

func TestLoadRejectsExtraDocuments(t *testing.T) {
	t.Parallel()
	for _, extra := range []string{"---\n" + minimal, "---\n[unclosed"} {
		if _, err := LoadFromBytes([]byte(minimal + extra)); err == nil || !strings.Contains(err.Error(), "single document") {
			t.Errorf("accepted extra content %q: %v", extra, err)
		}
	}
}

func TestLoadAcceptsEmptyTrailingDocument(t *testing.T) {
	t.Parallel()
	if _, err := LoadFromBytes([]byte(minimal + "---\n")); err != nil {
		t.Fatal(err)
	}
}

func TestStepOptions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, want string
		step       Step
	}{
		{"plain", "", Step{ID: "unit tests.v1", Timeout: "1m30s", Retries: 2, Env: map[string]string{"GOFLAGS": "-v"}}},
		{"zero timeout", "", Step{ID: "build", Timeout: "0s"}},
		{"parent path", "path separators", Step{ID: "../../build"}},
		{"backslash", "path separators", Step{ID: `a\b`}},
		{"control character", "control characters", Step{ID: "a\nb"}},
		{"malformed timeout", "invalid timeout", Step{ID: "build", Timeout: "5 minutes"}},
		{"negative timeout", "negative", Step{ID: "build", Timeout: "-1s"}},
		{"negative retries", "negative", Step{ID: "build", Retries: -1}},
		{"empty variable", "environment variable", Step{ID: "build", Env: map[string]string{"": "x"}}},
		{"variable with equals", "environment variable", Step{ID: "build", Env: map[string]string{"A=B": "x"}}},
		{"NUL in an argument", "NUL character", Step{ID: "build", Command: []string{"echo", "a\x00b"}}},
		{"NUL in a value", "NUL character", Step{ID: "build", Env: map[string]string{"A": "x\x00y"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.step.Type = "shell"
			if tc.step.Command == nil {
				tc.step.Command = []string{"true"}
			}
			err := Validate(&Config{
				Version:  1,
				Project:  Project{Name: "example"},
				Profiles: map[string]Profile{"default": {Steps: []Step{tc.step}}},
			})
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "default") {
				t.Fatalf("expected %q naming the profile, got %v", tc.want, err)
			}
		})
	}
}

func TestValidateStructure(t *testing.T) {
	t.Parallel()
	valid := func(profiles map[string]Profile) *Config {
		return &Config{Version: 1, Project: Project{Name: "example"}, Profiles: profiles}
	}
	for _, tc := range []struct {
		cfg  *Config
		want string
	}{
		{nil, "config is nil"},
		{valid(nil), "at least one profile"},
		{valid(map[string]Profile{"default": {Extends: "missing"}}), "non-existent"},
		{valid(map[string]Profile{"default": {Steps: []Step{{Type: "shell"}}}}), "empty id"},
	} {
		if err := Validate(tc.cfg); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("expected %q, got %v", tc.want, err)
		}
	}

	// Map order decides which profile Validate reports, so check the child directly.
	child := Profile{Extends: "parent"}
	cfg := valid(map[string]Profile{"child": child, "parent": {Extends: "missing"}})
	if err := validateProfile("child", child, cfg); err == nil || !strings.Contains(err.Error(), "non-existent") {
		t.Errorf("accepted a missing ancestor: %v", err)
	}
}

// ResolveProfile is exported, so it must not loop or panic on an unvalidated config.
func TestResolveUnvalidatedProfile(t *testing.T) {
	t.Parallel()
	if _, err := ResolveProfile(nil, "default"); err == nil {
		t.Error("resolved a nil config")
	}
	cfg := &Config{Profiles: map[string]Profile{
		"a":      {Extends: "b"},
		"b":      {Extends: "a"},
		"orphan": {Extends: "missing"},
	}}
	for name, want := range map[string]string{"a": "circular", "orphan": "not found"} {
		if _, err := ResolveProfile(cfg, name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: expected %q, got %v", name, want, err)
		}
	}
}

func TestResolveProfileOverridesInPlace(t *testing.T) {
	t.Parallel()
	cfg := &Config{Profiles: map[string]Profile{
		"base":  {Steps: []Step{{ID: "lint"}, {ID: "test"}}},
		"child": {Extends: "base", Steps: []Step{{ID: "lint", Timeout: "1m"}, {ID: "docs"}}},
	}}
	steps, err := ResolveProfile(cfg, "child")
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 3 || steps[0].ID != "lint" || steps[0].Timeout != "1m" || steps[2].ID != "docs" {
		t.Fatalf("unexpected merge: %+v", steps)
	}
	if cfg.Profiles["base"].Steps[0].Timeout != "" {
		t.Fatal("override changed the parent profile")
	}
}

// Editors validate against the published schema, so it must accept the same IDs.
func TestSchemaMatchesStepIDs(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../schemas/ranclean-config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Definitions struct {
			Step struct {
				Properties struct {
					ID struct{ Pattern string }
				}
			}
		}
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(schema.Definitions.Step.Properties.ID.Pattern)
	for _, id := range []string{"build", "unit tests.v1", "tëst", "a/b", `a\b`, "a\nb", "a\x00b", "a\x7fb"} {
		if got, want := pattern.MatchString(id), validateStepOptions(Step{ID: id}) == nil; got != want {
			t.Errorf("%q: schema accepts it = %v, ranclean accepts it = %v", id, got, want)
		}
	}
}
