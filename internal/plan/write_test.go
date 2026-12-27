// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package plan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/somethingwithproof/foundry/internal/config"
)

func TestWritePlan(t *testing.T) {
	t.Parallel()
	steps := []config.Step{{
		ID: "build", Type: "shell", Command: []string{"make"}, Env: map[string]string{"CI": "1"},
		Timeout: "1m", Retries: 2,
	}}
	p, err := Build("example", "default", steps, []byte("config"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = WritePlan(p, dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got Plan
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(&got, p) {
		t.Fatalf("plan changed on disk: got %+v, want %+v", got, *p)
	}
}

func TestWritePlanErrors(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		p   *Plan
		dir string
	}{{nil, t.TempDir()}, {&Plan{}, ""}, {&Plan{}, file}} {
		if err := WritePlan(tc.p, tc.dir); err == nil {
			t.Errorf("wrote %v to %q", tc.p, tc.dir)
		}
	}
}

func TestBuildErrors(t *testing.T) {
	t.Parallel()
	cycle := []config.Step{
		{ID: "a", Type: "shell", Deps: []string{"b"}},
		{ID: "b", Type: "shell", Deps: []string{"a"}},
	}
	for _, tc := range []struct {
		project, profile, want string
		steps                  []config.Step
	}{
		{"", "default", "project name", nil},
		{"example", "", "profile name", nil},
		{"example", "default", "cycle", cycle},
	} {
		if _, err := Build(tc.project, tc.profile, tc.steps, nil); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("expected %q, got %v", tc.want, err)
		}
	}
	if err := CheckOrder(cycle); err == nil {
		t.Error("CheckOrder accepted a cycle")
	}
	// Reserved types can still be ordered.
	if err := CheckOrder([]config.Step{{ID: "a", Type: "plugin"}}); err != nil {
		t.Error(err)
	}
}

func TestSelectNilPlan(t *testing.T) {
	t.Parallel()
	if _, err := Select(nil, nil, true); err == nil {
		t.Fatal("selected from a nil plan")
	}
}
