// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package plan

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestSelect(t *testing.T) {
	t.Parallel()
	setup := Step{ID: "setup"}
	build := Step{ID: "build", Deps: []string{"setup"}}
	lint := Step{ID: "lint", Deps: []string{"setup"}}
	check := Step{
		ID: "check", Type: "shell", Command: []string{"go", "test"}, Env: map[string]string{"CI": "1"},
		Timeout: "2m", Retries: 2, Deps: []string{"lint", "build"},
	}
	p := &Plan{
		ProjectName: "example", Profile: "ci", Version: 1, ConfigHash: "hash", CreatedAt: "2026-01-01T00:00:00Z",
		Steps: []Step{check, build, {ID: "docs"}, setup, lint},
		Order: []string{"docs", "setup", "build", "lint", "check"},
	}

	onlyCheck := check
	onlyCheck.Deps = []string{}
	checkBuild := check
	checkBuild.Deps = []string{"build"}
	chain := []string{"setup", "build", "lint", "check"}
	for name, tc := range map[string]struct {
		ids      []string
		order    []string
		steps    []Step
		withDeps bool
	}{
		"all":         {nil, p.Order, p.Steps, false},
		"transitive":  {[]string{"check"}, chain, []Step{check, build, setup, lint}, true},
		"overlap":     {[]string{"check", "build", "check"}, chain, []Step{check, build, setup, lint}, true},
		"alone":       {[]string{"check"}, []string{"check"}, []Step{onlyCheck}, false},
		"direct edge": {[]string{"check", "build", "check"}, []string{"build", "check"}, []Step{checkBuild, {ID: "build", Deps: []string{}}}, false},
		// Re-sorting the reduced graph would incorrectly move check before setup.
		"no implied edge": {[]string{"check", "setup"}, []string{"setup", "check"}, []Step{onlyCheck, setup}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := *p
			want.Order, want.Steps = tc.order, tc.steps
			got, err := Select(p, tc.ids, tc.withDeps)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, &want) {
				t.Fatalf("Select = %+v, want %+v", got, &want)
			}
		})
	}
}

func TestSelectDoesNotShareMutableData(t *testing.T) {
	t.Parallel()
	p := &Plan{
		Order: []string{"build", "test"},
		Steps: []Step{{ID: "build"}, {ID: "test", Deps: []string{"build"}, Command: []string{"go"}, Env: map[string]string{"CI": "1"}}},
	}
	got, err := Select(p, []string{"test"}, true)
	if err != nil {
		t.Fatal(err)
	}
	got.Order[0] = "other"
	got.Steps[1].ID = "other"
	got.Steps[1].Deps[0] = "other"
	got.Steps[1].Command[0] = "other"
	got.Steps[1].Env["CI"] = "0"
	test := p.Steps[1]
	if p.Order[0] != "build" || test.ID != "test" || test.Deps[0] != "build" || test.Command[0] != "go" || test.Env["CI"] != "1" {
		t.Fatalf("editing selected plan changed source: %+v", p)
	}
}

func TestSelectRejectsUnknownID(t *testing.T) {
	t.Parallel()
	p := &Plan{Steps: []Step{{ID: "test"}, {ID: "build", Deps: []string{"test"}}}, Order: []string{"test", "build"}}
	for _, id := range []string{"unknown", ""} {
		got, err := Select(p, []string{"test", id}, true)
		if got != nil || err == nil || !strings.Contains(err.Error(), "unknown step "+strconv.Quote(id)) || !strings.Contains(err.Error(), "build, test") {
			t.Fatalf("wanted unknown ID and valid choices, got %v, %v", got, err)
		}
	}
}
