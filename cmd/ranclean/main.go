// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

// Package main implements the ranclean CLI.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"os/signal"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"

	"github.com/somethingwithproof/ranclean/internal/config"
	"github.com/somethingwithproof/ranclean/internal/exec"
	"github.com/somethingwithproof/ranclean/internal/i18n"
	"github.com/somethingwithproof/ranclean/internal/plan"
)

const outDir = ".ranclean/out"

var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

func extractGlobalLang(args []string) (string, []string) {
	var lang string
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		// Value-taking flags consume the next token even when it looks like a locale flag.
		switch arg {
		case "-config", "--config", "-profile", "--profile", "-jobs", "--jobs", "-step", "--step":
			if len(rest) > 0 && i+1 < len(args) {
				rest = append(rest, arg, args[i+1])
				i++
				continue
			}
		}
		name, value, inline := strings.Cut(arg, "=")
		if name != "--lang" && (name != "-lang" || len(rest) == 0) {
			rest = append(rest, arg)
			continue
		}
		if !inline {
			i++
			if i == len(args) {
				return "", nil
			}
			value = args[i]
		}
		// A missing locale must not consume the next option or the -- terminator.
		if value == "" || strings.HasPrefix(value, "-") {
			return "", nil
		}
		lang = value
	}
	return lang, rest
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one CLI invocation and returns its exit status.
func run(args []string, stdout, stderr io.Writer) int {
	globalLang, args := extractGlobalLang(args)
	i18n.Init(globalLang)

	if len(args) < 1 {
		printUsage(stderr)
		return 1
	}

	switch args[0] {
	case "version", "--version":
		return cmdVersion(args[1:], stdout, stderr)
	case "doctor":
		return cmdDoctor(args[1:], stdout, stderr)
	case "plan":
		return cmdPlan(args[1:], stdout, stderr)
	case "run":
		return cmdRun(args[1:], stdout, stderr)
	case "verify":
		return cmdVerify(args[1:], stdout, stderr)
	case "help", "--help", "-h":
		printUsage(stdout)
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "%s\n\n", i18n.T("err.unknown_command", args[0]))
		printUsage(stderr)
		return 1
	}
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprintf(w, "%s\n\n%s\n\n%s\n  version    %s\n  doctor     %s\n  plan       %s\n  run        %s\n  verify     Check that the last run covers the current code\n\n%s\n",
		i18n.T("usage.header"),
		i18n.T("usage.syntax"),
		i18n.T("usage.commands"),
		i18n.T("usage.cmd.version"),
		i18n.T("usage.cmd.doctor"),
		i18n.T("usage.cmd.plan"),
		i18n.T("usage.cmd.run"),
		i18n.T("usage.help_hint"),
	)
}

func setupLogger(w io.Writer, jsonOutput bool) {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	if jsonOutput {
		slog.SetDefault(slog.New(slog.NewJSONHandler(w, opts)))
		return
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(w, opts)))
}

// parseFlags reports whether the command should continue. When it should not, the
// returned status is the exit code.
func parseFlags(fs *flag.FlagSet, args []string, stderr io.Writer) (int, bool) {
	fs.SetOutput(stderr)
	// extractGlobalLang handles locale selection before localized flag help is built.
	fs.String("lang", "", i18n.T("flag.lang"))
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 1, false
	}
	// Go stops parsing at the first positional argument, leaving later flags unapplied.
	if fs.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, i18n.T("usage.syntax"))
		fs.PrintDefaults()
		return 1, false
	}
	return 0, true
}

// printJSON writes v and returns an exit status, so a full disk or closed pipe
// does not pass for a complete report.
func printJSON(stdout, stderr io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		_, _ = fmt.Fprintf(stderr, "write JSON output: %v\n", err)
		return 1
	}
	return 0
}

// --- version ---

func cmdVersion(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, i18n.T("flag.json"))
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}

	info, _ := debug.ReadBuildInfo()
	shown := displayVersion(version, info)

	if *jsonOut {
		return printJSON(stdout, stderr, map[string]string{
			"version":    shown,
			"commit":     commit,
			"build_date": buildDate,
		})
	}
	_, _ = fmt.Fprintln(stdout, i18n.T("version.line", shown, commit, buildDate))
	return 0
}

// displayVersion returns the module version that "go install" records when the
// build did not set one with linker flags.
func displayVersion(linked string, info *debug.BuildInfo) string {
	if linked != "dev" || info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return linked
	}
	return info.Main.Version
}

// --- doctor ---

func cmdDoctor(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	configPath := fs.String("config", ".ranclean.yaml", i18n.T("flag.config"))
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}

	setupLogger(stderr, false)
	allPass := true

	// Check 1: config file exists.
	if _, err := os.Stat(*configPath); err != nil {
		_, _ = fmt.Fprintln(stdout, i18n.T("doctor.config_missing", *configPath))
		allPass = false
	} else {
		_, _ = fmt.Fprintln(stdout, i18n.T("doctor.config_exists", *configPath))
	}

	// Check 2: config parses, validates and can be ordered.
	if err := checkConfig(*configPath); err != nil {
		_, _ = fmt.Fprintln(stdout, i18n.T("doctor.config_invalid", err))
		allPass = false
	} else {
		_, _ = fmt.Fprintln(stdout, i18n.T("doctor.config_valid"))
	}

	// Check 3: go is available.
	if err := exec.CheckTool("go", "version"); err != nil {
		_, _ = fmt.Fprintln(stdout, i18n.T("doctor.go_missing", err))
		allPass = false
	} else {
		_, _ = fmt.Fprintln(stdout, i18n.T("doctor.go_available"))
	}

	if !allPass {
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "\n%s\n", i18n.T("doctor.all_passed"))
	return 0
}

// checkConfig loads the config and looks for dependency cycles in every profile.
func checkConfig(path string) error {
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.Profiles)) {
		// Load has already validated every extends chain.
		steps, _ := config.ResolveProfile(cfg, name)
		if err := plan.CheckOrder(steps); err != nil {
			return fmt.Errorf("profile %q: %w", name, err)
		}
	}
	return nil
}

// --- plan ---

func cmdPlan(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	profileName := fs.String("profile", "default", i18n.T("flag.profile"))
	configPath := fs.String("config", ".ranclean.yaml", i18n.T("flag.config"))
	jsonOut := fs.Bool("json", false, i18n.T("flag.json"))
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}

	setupLogger(stderr, *jsonOut)

	p, ok := buildPlan(*configPath, *profileName)
	if !ok || !writePlan(p) {
		return 1
	}

	if *jsonOut {
		return printJSON(stdout, stderr, p)
	}
	_, _ = fmt.Fprintln(stdout, i18n.T("plan.generated", len(p.Steps), *profileName))
	_, _ = fmt.Fprintln(stdout, i18n.T("plan.execution_order"))
	for i, id := range p.Order {
		_, _ = fmt.Fprintf(stdout, "  %d. %s\n", i+1, id)
	}
	_, _ = fmt.Fprintln(stdout, i18n.T("plan.written"))
	return 0
}

// --- run ---

func cmdRun(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	profileName := fs.String("profile", "default", i18n.T("flag.profile"))
	configPath := fs.String("config", ".ranclean.yaml", i18n.T("flag.config"))
	jobs := fs.Int("jobs", 4, i18n.T("flag.jobs"))
	keepGoing := fs.Bool("keep-going", false, i18n.T("flag.keep_going"))
	var ids []string
	fs.Func("step", i18n.T("flag.step"), func(id string) error {
		ids = append(ids, id)
		return nil
	})
	noDeps := fs.Bool("no-deps", false, i18n.T("flag.no_deps"))
	jsonOut := fs.Bool("json", false, i18n.T("flag.json"))
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	if *noDeps && len(ids) == 0 {
		_, _ = fmt.Fprintln(stderr, "--no-deps requires --step")
		return 1
	}

	setupLogger(stderr, *jsonOut)

	full, ok := buildPlan(*configPath, *profileName)
	if !ok {
		return 1
	}
	p, err := plan.Select(full, ids, !*noDeps)
	if err != nil {
		slog.Error(i18n.T("err.build_plan"), "error", err)
		return 1
	}
	if !writePlan(p) {
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), stopSignals()...)
	defer stop()
	// Without a handler, writing to a closed stdout or stderr would kill ranclean
	// and leave its steps running. Ignoring SIGPIPE would pass that on to steps.
	pipe := make(chan os.Signal, 1)
	signal.Notify(pipe, syscall.SIGPIPE)
	defer signal.Stop(pipe)

	opts := exec.DefaultOptions()
	opts.Jobs = *jobs
	opts.FailFast = !*keepGoing
	opts.OutDir = outDir

	pending, err := startReceipt(ctx)
	if err != nil {
		slog.Error(i18n.T("err.execution_failed"), "error", err)
		return 1
	}
	results, err := exec.Execute(ctx, p, opts)
	if err != nil {
		slog.Error(i18n.T("err.execution_failed"), "error", err)
		return 1
	}

	if err := exec.WriteResults(results, outDir); err != nil {
		slog.Error(i18n.T("err.write_results"), "error", err)
		return 1
	}
	pending.finish(p, results, len(p.Order) < len(full.Order))

	if *jsonOut {
		if code := printJSON(stdout, stderr, results); code != 0 {
			return code
		}
	} else {
		printSummary(stdout, results)
	}

	if results.Status != "success" {
		return 1
	}
	return 0
}

func printSummary(stdout io.Writer, results *exec.ExecutionResult) {
	_, _ = fmt.Fprintf(stdout, "\n%s\n", i18n.T("run.summary", results.Status, results.Duration))
	for _, sr := range results.Steps {
		marker := "✗"
		switch sr.Status {
		case "success":
			marker = "✓"
		case "skipped":
			marker = "-"
		}
		_, _ = fmt.Fprintf(stdout, "  %s %s [%s] %s\n", marker, sr.ID, sr.Status, sr.Duration)
	}
	if failure := results.FirstFailure; failure != nil {
		_, _ = fmt.Fprintf(stdout, "\nFirst failure: %s (%s), log: %s\n", failure.ID, failure.Error, failure.LogFile)
		for line := range strings.Lines(failure.LogTail) {
			_, _ = fmt.Fprintf(stdout, "    %s\n", strings.TrimSuffix(line, "\n"))
		}
	}
}

// stopSignals lists the signals that cancel a run. Steps have their own session,
// so the terminal and CI runner reach them only through ranclean.
func stopSignals() []os.Signal {
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGQUIT}
	// Leave SIGHUP alone under nohup.
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}
	return signals
}

// --- helpers ---

// buildPlan plans every step of a profile. It logs any failure and reports whether
// it produced a plan.
func buildPlan(configPath, profileName string) (*plan.Plan, bool) {
	// Read once so the recorded hash always matches the configuration that runs.
	configData, err := config.RawBytes(configPath)
	if err != nil {
		slog.Error(i18n.T("err.read_config"), "path", configPath, "error", err)
		return nil, false
	}
	cfg, err := config.LoadFromBytes(configData)
	if err != nil {
		slog.Error(i18n.T("err.load_config"), "path", configPath, "error", err)
		return nil, false
	}
	steps, err := config.ResolveProfile(cfg, profileName)
	if err != nil {
		slog.Error(i18n.T("err.resolve_profile"), "profile", profileName, "error", err)
		return nil, false
	}
	p, err := plan.Build(cfg.Project.Name, profileName, steps, configData)
	if err != nil {
		slog.Error(i18n.T("err.build_plan"), "error", err)
		return nil, false
	}
	return p, true
}

// writePlan logs any failure and reports whether it saved the plan.
func writePlan(p *plan.Plan) bool {
	if err := plan.WritePlan(p, outDir); err != nil {
		slog.Error(i18n.T("err.write_plan"), "error", err)
		return false
	}
	return true
}
