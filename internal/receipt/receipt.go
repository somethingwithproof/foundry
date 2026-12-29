// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

// Package receipt records which code a run checked, and decides whether that
// record still covers the code in the work tree.
//
// A receipt catches stale, partial and failed runs. It is not signed, so it does
// not stop someone who edits the file.
package receipt

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/somethingwithproof/ranclean/internal/exec"
)

// Version is the receipt format that this package reads and writes.
const Version = 1

// Receipt records one run and the code it checked.
type Receipt struct {
	CreatedAt  string `json:"created_at"`
	Profile    string `json:"profile"`
	ConfigHash string `json:"config_hash"`
	Status     string `json:"status"`
	Snapshot
	Steps   []exec.StepResult `json:"steps"`
	Version int               `json:"version"`
	// Partial reports whether steps of the profile were left out with --step.
	Partial bool `json:"partial"`
	// ChangedDuringRun reports whether the code differed before and after the run.
	ChangedDuringRun bool `json:"changed_during_run"`
}

// Problem is one reason why a receipt does not cover the current code.
type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Load reads a receipt.
func Load(path string) (*Receipt, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read receipt: %w", err)
	}
	r := &Receipt{}
	if err := json.Unmarshal(data, r); err != nil {
		return nil, fmt.Errorf("parse receipt %q: %w", path, err)
	}
	if r.Version != Version {
		return nil, fmt.Errorf("receipt %q has unsupported version %d", path, r.Version)
	}
	return r, nil
}

// Verify lists the reasons why the receipt does not prove that every step in
// order passed on the code in now. It compares trees instead of commits, so
// committing or rebasing the tested files does not require another run.
func (r *Receipt) Verify(profile, configHash string, order []string, now Snapshot) []Problem {
	var problems []Problem
	add := func(code, format string, args ...any) {
		problems = append(problems, Problem{Code: code, Message: fmt.Sprintf(format, args...)})
	}

	if r.Profile != profile {
		add("wrong_profile", "the last run used profile %q, not %q", r.Profile, profile)
	}
	if r.Tree != now.Tree {
		add("stale_code", "the code changed after the last run")
	}
	if r.ConfigHash != configHash {
		add("stale_config", "the configuration changed after the last run")
	}
	if r.ChangedDuringRun {
		add("changed_during_run", "the code changed while the steps were running")
	}

	status := make(map[string]string, len(r.Steps))
	for _, step := range r.Steps {
		status[step.ID] = step.Status
	}
	var missing, failed []string
	for _, id := range order {
		switch got, ran := status[id]; {
		case !ran:
			missing = append(missing, id)
		case got != "success":
			failed = append(failed, id+" ("+got+")")
		}
	}
	if len(missing) > 0 {
		add("partial", "the last run left out: %s", strings.Join(missing, ", "))
	}
	if len(failed) > 0 {
		add("failed", "these steps did not pass: %s", strings.Join(failed, ", "))
	} else if r.Status != "success" {
		add("failed", "the last run did not succeed")
	}
	return problems
}
