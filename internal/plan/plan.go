// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

// Package plan provides plan building and topological sorting for Foundry CI/CD pipelines.
package plan

import (
	"container/heap"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/somethingwithproof/foundry/internal/config"
)

// Plan represents an execution plan for a Foundry profile.
type Plan struct {
	ProjectName string   `json:"project_name"`
	Profile     string   `json:"profile"`
	ConfigHash  string   `json:"config_hash"`
	CreatedAt   string   `json:"created_at"`
	Steps       []Step   `json:"steps"`
	Order       []string `json:"order"`
	Version     int      `json:"version"`
}

// Step represents a step within an execution plan.
type Step struct {
	Env     map[string]string `json:"env,omitempty"`
	ID      string            `json:"id"`
	Type    string            `json:"type"`
	Timeout string            `json:"timeout,omitempty"`
	Command []string          `json:"command,omitempty"`
	Deps    []string          `json:"deps,omitempty"`
	Retries int               `json:"retries,omitempty"`
}

// Build creates an execution plan from resolved configuration steps.
func Build(projectName, profileName string, steps []config.Step, configData []byte) (*Plan, error) {
	if projectName == "" {
		return nil, fmt.Errorf("build plan: project name is empty")
	}
	if profileName == "" {
		return nil, fmt.Errorf("build plan: profile name is empty")
	}

	// Convert config.Step to Step.
	planSteps := make([]Step, len(steps))
	for i, s := range steps {
		// The config schema reserves plugin and script, but only shell can run.
		if s.Type != "shell" {
			return nil, fmt.Errorf("build plan: step %q: %s steps are not implemented; use shell", s.ID, s.Type)
		}
		planSteps[i] = Step{
			ID:      s.ID,
			Type:    s.Type,
			Command: s.Command,
			Deps:    s.Deps,
			Env:     s.Env,
			Timeout: s.Timeout,
			Retries: s.Retries,
		}
	}

	// Compute topological order.
	order, err := TopologicalSort(planSteps)
	if err != nil {
		return nil, fmt.Errorf("build plan: %w", err)
	}

	// Compute config hash.
	hash := sha256.Sum256(configData)
	configHash := hex.EncodeToString(hash[:])

	return &Plan{
		Version:     1,
		ProjectName: projectName,
		Profile:     profileName,
		ConfigHash:  configHash,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		Steps:       planSteps,
		Order:       order,
	}, nil
}

// Select returns an independent subset of a built plan, preserving its execution
// order. Empty ids select every step. Without dependencies, only edges between
// explicitly selected steps remain.
func Select(p *Plan, ids []string, withDeps bool) (*Plan, error) {
	if p == nil {
		return nil, fmt.Errorf("select plan: plan is nil")
	}
	if len(ids) == 0 {
		ids = p.Order
	}

	deps := make(map[string][]string, len(p.Steps))
	for _, step := range p.Steps {
		deps[step.ID] = step.Deps
	}
	keep := make(map[string]bool, len(ids))
	for _, id := range ids {
		if _, ok := deps[id]; !ok {
			valid := slices.Sorted(maps.Keys(deps))
			return nil, fmt.Errorf("select plan: unknown step %q (valid IDs: %s)", id, strings.Join(valid, ", "))
		}
		keep[id] = true
	}

	if withDeps {
		includePrerequisites(p.Order, deps, keep)
	}

	omit := func(id string) bool { return !keep[id] }
	out := *p
	out.Order = slices.DeleteFunc(slices.Clone(p.Order), omit)
	out.Steps = make([]Step, 0, len(keep))
	for _, step := range p.Steps {
		if keep[step.ID] {
			step.Deps = slices.DeleteFunc(slices.Clone(step.Deps), omit)
			step.Command = slices.Clone(step.Command)
			step.Env = maps.Clone(step.Env)
			out.Steps = append(out.Steps, step)
		}
	}
	return &out, nil
}

// Every prerequisite precedes its dependents, so one reverse pass reaches
// even shared and deeply nested dependencies.
func includePrerequisites(order []string, deps map[string][]string, keep map[string]bool) {
	for _, id := range slices.Backward(order) {
		if !keep[id] {
			continue
		}
		for _, dep := range deps[id] {
			keep[dep] = true
		}
	}
}

// readySteps keeps the smallest runnable step first, even as dependencies unblock.
type readySteps []*Step

func (q readySteps) Len() int           { return len(q) }
func (q readySteps) Less(i, j int) bool { return q[i].ID < q[j].ID }
func (q readySteps) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *readySteps) Push(x any)        { *q = append(*q, x.(*Step)) }
func (q *readySteps) Pop() any {
	last := len(*q) - 1
	step := (*q)[last]
	*q = (*q)[:last]
	return step
}

// TopologicalSort produces a deterministic execution order for plan steps.
// Steps with no dependencies are sorted alphabetically for determinism.
// Returns an error for duplicate IDs or a cycle.
func TopologicalSort(steps []Step) ([]string, error) {
	if len(steps) == 0 {
		return []string{}, nil
	}

	inDegree := make(map[string]int, len(steps))
	adjList := make(map[string][]*Step, len(steps))
	ready := make(readySteps, 0, len(steps))
	for i := range steps {
		step := &steps[i]
		if _, exists := inDegree[step.ID]; exists {
			return nil, fmt.Errorf("topological sort: duplicate step %q", step.ID)
		}
		inDegree[step.ID] = len(step.Deps)
		if len(step.Deps) == 0 {
			ready = append(ready, step)
		}
		for _, dep := range step.Deps {
			adjList[dep] = append(adjList[dep], step)
		}
	}

	order := make([]string, 0, len(steps))
	// With no dependencies the ready set never grows. Sort it just once.
	if len(ready) == len(steps) {
		for _, step := range ready {
			order = append(order, step.ID)
		}
		slices.Sort(order)
		return order, nil
	}

	heap.Init(&ready)
	for len(ready) > 0 {
		current := heap.Pop(&ready).(*Step)
		order = append(order, current.ID)
		for _, next := range adjList[current.ID] {
			inDegree[next.ID]--
			if inDegree[next.ID] == 0 {
				heap.Push(&ready, next)
			}
		}
	}

	// Check for cycles.
	if len(order) != len(steps) {
		return nil, fmt.Errorf("topological sort: cycle detected (only %d of %d steps ordered)", len(order), len(steps))
	}

	return order, nil
}

// WritePlan writes the plan to a JSON file in the output directory.
func WritePlan(p *Plan, outDir string) error {
	if p == nil {
		return fmt.Errorf("write plan: plan is nil")
	}

	if outDir == "" {
		return fmt.Errorf("write plan: output directory is empty")
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("write plan: create output directory: %w", err)
	}

	planPath := filepath.Join(outDir, "plan.json")
	data, err := os.Create(planPath)
	if err != nil {
		return fmt.Errorf("write plan: create file: %w", err)
	}
	defer func() { _ = data.Close() }()

	encoder := json.NewEncoder(data)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(p); err != nil {
		return fmt.Errorf("write plan: encode JSON: %w", err)
	}

	return nil
}
