// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/somethingwithproof/ranclean/internal/exec"
	"github.com/somethingwithproof/ranclean/internal/i18n"
	"github.com/somethingwithproof/ranclean/internal/plan"
	"github.com/somethingwithproof/ranclean/internal/receipt"
	"github.com/somethingwithproof/ranclean/internal/util"
)

const receiptPath = outDir + "/receipt.json"

// verification is the result of the verify command.
type verification struct {
	Profile string `json:"profile"`
	receipt.Snapshot
	Problems []receipt.Problem `json:"problems"`
	Verified bool              `json:"verified"`
}

func cmdVerify(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	profileName := fs.String("profile", "default", i18n.T("flag.profile"))
	configPath := fs.String("config", ".ranclean.yaml", i18n.T("flag.config"))
	jsonOut := fs.Bool("json", false, i18n.T("flag.json"))
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}

	setupLogger(stderr, *jsonOut)

	p, ok := buildPlan(*configPath, *profileName)
	if !ok {
		return 1
	}

	v := verify(p)
	if *jsonOut {
		if code := printJSON(stdout, stderr, v); code != 0 {
			return code
		}
	} else {
		printVerification(stdout, v, len(p.Order))
	}
	if !v.Verified {
		return 1
	}
	return 0
}

// verify compares the last receipt with the full plan and the current code.
func verify(p *plan.Plan) verification {
	v := verification{Profile: p.Profile, Problems: []receipt.Problem{}}
	now, err := receipt.Take(context.Background(), ".")
	if err != nil {
		v.Problems = append(v.Problems, receipt.Problem{Code: "no_snapshot", Message: err.Error()})
		return v
	}
	v.Snapshot = now

	r, err := receipt.Load(receiptPath)
	if err != nil {
		message := err.Error()
		if errors.Is(err, os.ErrNotExist) {
			message = `there is no receipt; use "ranclean run" first`
		}
		v.Problems = append(v.Problems, receipt.Problem{Code: "no_receipt", Message: message})
		return v
	}
	v.Problems = append(v.Problems, r.Verify(p.Profile, p.ConfigHash, p.Order, now)...)
	v.Verified = len(v.Problems) == 0
	return v
}

func printVerification(w io.Writer, v verification, steps int) {
	if !v.Verified {
		_, _ = fmt.Fprintf(w, "NOT VERIFIED  profile %s\n", v.Profile)
		for _, problem := range v.Problems {
			_, _ = fmt.Fprintf(w, "  - %s\n", problem.Message)
		}
		return
	}
	code := "commit " + v.Commit
	if v.Dirty {
		code += " with uncommitted changes"
	}
	_, _ = fmt.Fprintf(w, "VERIFIED  profile %s: %d steps passed on %s (tree %s)\n", v.Profile, steps, code, v.Tree)
}

// pendingReceipt holds what was true before the steps started.
type pendingReceipt struct {
	before receipt.Snapshot
	// known is false when the code could not be identified, for example outside Git.
	known bool
}

// startReceipt withdraws the previous receipt, so that a run which never finishes
// cannot leave an older success in place, and identifies the code to be checked.
func startReceipt(ctx context.Context) (pendingReceipt, error) {
	// Ranclean's own output must never count as a change to the code.
	if err := os.WriteFile(filepath.Join(filepath.Dir(outDir), ".gitignore"), []byte("*\n"), 0o644); err != nil {
		return pendingReceipt{}, fmt.Errorf("ignore output directory: %w", err)
	}
	if err := os.Remove(receiptPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return pendingReceipt{}, fmt.Errorf("remove old receipt: %w", err)
	}
	before, err := receipt.Take(ctx, ".")
	if err != nil {
		slog.Warn("no receipt will be written", "error", err)
	}
	return pendingReceipt{before: before, known: err == nil}, nil
}

// finish writes the receipt for a completed run. Without one, verify fails.
func (pending pendingReceipt) finish(p *plan.Plan, results *exec.ExecutionResult, partial bool) {
	if !pending.known {
		return
	}
	// A cancelled run still gets its receipt, so do not reuse the run's context.
	after, err := receipt.Take(context.Background(), ".")
	if err != nil {
		slog.Warn("no receipt was written", "error", err)
		return
	}
	err = util.WriteJSON(receiptPath, receipt.Receipt{
		Version:          receipt.Version,
		CreatedAt:        time.Now().UTC().Format(time.RFC3339),
		Profile:          p.Profile,
		ConfigHash:       p.ConfigHash,
		Status:           results.Status,
		Snapshot:         pending.before,
		Steps:            results.Steps,
		Partial:          partial,
		ChangedDuringRun: after.Tree != pending.before.Tree,
	})
	if err != nil {
		slog.Error("write receipt", "error", err)
	}
}
