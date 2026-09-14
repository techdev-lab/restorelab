// Command restorelab is the CLI entry point for RestoreLab.
//
// Usage:
//
//	restorelab validate <contract.yaml>
//	restorelab run <contract.yaml> [--json=path] [--html=path]
//	restorelab version
//
// Environment variables referenced by the contract must be set
// before invoking `run`.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/docker/docker/client"

	"github.com/techdev-lab/restorelab/internal/contract"
	"github.com/techdev-lab/restorelab/internal/preflight"
	"github.com/techdev-lab/restorelab/internal/report"
	"github.com/techdev-lab/restorelab/internal/workflow"
)

// version is set at build time via -ldflags.
var version = "dev"

const (
	exitOK       = 0
	exitFailure  = 1
	exitUsage    = 2
	rootCtxLimit = 2 * time.Hour
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		printUsage(os.Stderr)
		return exitUsage
	}

	switch args[0] {
	case "version", "--version", "-v":
		fmt.Printf("restorelab %s\n", version)
		return exitOK
	case "validate":
		return runValidate(args[1:])
	case "run":
		return runRun(args[1:])
	case "help", "--help", "-h":
		printUsage(os.Stdout)
		return exitOK
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", args[0])
		printUsage(os.Stderr)
		return exitUsage
	}
}

func printUsage(w *os.File) {
	fmt.Fprintf(w, `RestoreLab - PostgreSQL recovery drill verification

Usage:
  restorelab validate <contract.yaml>
  restorelab run      <contract.yaml> [flags]
  restorelab version
  restorelab help

Flags for 'run':
  --json=<path>   Write JSON report to the given file
  --html=<path>   Write HTML report to the given file
  --verbose       Enable debug logging

The contract references environment variables for secrets
(repository, password file, DB password). Export them before
invoking 'run'.

Exit codes:
  0  success
  1  failure (contract invalid, drill failed, or runtime error)
  2  usage error
`)
}

// runValidate loads a contract, validates it, and runs preflight
// checks without touching any backup.
func runValidate(args []string) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	args = reorderFlagsFirst(args, map[string]bool{"json": true, "html": true})
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: restorelab validate <contract.yaml>")
		return exitUsage
	}
	path := fs.Arg(0)

	c, err := contract.ParseFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse contract: %v\n", err)
		return exitFailure
	}
	if err := c.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "validate contract: %v\n", err)
		return exitFailure
	}
	fmt.Println("Contract: OK")

	// Best-effort preflight. We do not require Docker here.
	checker := preflight.New(c)
	ctx, cancel := rootContext(30 * time.Second)
	defer cancel()
	results := checker.RunAll(ctx)
	for _, r := range results {
		fmt.Println(r.String())
	}
	if preflight.HasFailures(results) {
		fmt.Fprintln(os.Stderr, "\nPreflight: FAILED")
		return exitFailure
	}
	fmt.Println("\nPreflight: OK")
	return exitOK
}

// runRun executes a full recovery drill and writes the report.
func runRun(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var (
		jsonPath = fs.String("json", "", "write JSON report to this path")
		htmlPath = fs.String("html", "", "write HTML report to this path")
		verbose  = fs.Bool("verbose", false, "enable debug logging")
	)
	args = reorderFlagsFirst(args, map[string]bool{"json": true, "html": true})
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: restorelab run <contract.yaml> [--json=path] [--html=path]")
		return exitUsage
	}
	contractPath := fs.Arg(0)

	setupLogger(*verbose)

	// Parse + validate contract.
	c, err := contract.ParseFile(contractPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse contract: %v\n", err)
		return exitFailure
	}
	if err := c.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "validate contract: %v\n", err)
		return exitFailure
	}

	// Docker client.
	cli, err := client.NewClientWithOpts(
		client.FromEnv,
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "docker client: %v\n", err)
		return exitFailure
	}
	defer cli.Close()

	// Root context: bounded by the contract's own limits.timeout AND
	// by the hardcoded absolute ceiling (rootCtxLimit). Previously
	// limits.timeout was syntax-validated but never actually used —
	// every run got the full 2h regardless of what the contract
	// declared. c.Validate() already guarantees this parses, but we
	// check the error rather than silently discard it.
	timeout, err := contract.ParseDuration(c.Limits.Timeout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse limits.timeout: %v\n", err)
		return exitFailure
	}
	if timeout > rootCtxLimit {
		timeout = rootCtxLimit
	}
	ctx, cancel := rootContext(timeout)
	defer cancel()

	// Execute drill.
	runner := workflow.New(cli)
	rep := runner.Run(ctx, c, contractPath)

	// Always write reports if requested. Errors here are logged
	// but do not change the exit code, which is driven by the
	// drill outcome.
	if *jsonPath != "" {
		if err := rep.WriteJSONFile(*jsonPath); err != nil {
			fmt.Fprintf(os.Stderr, "write JSON report: %v\n", err)
		}
	}
	if *htmlPath != "" {
		if err := rep.WriteHTMLFile(*htmlPath); err != nil {
			fmt.Fprintf(os.Stderr, "write HTML report: %v\n", err)
		}
	}

	// Print human-readable summary to stdout.
	printSummary(rep)

	if rep.Overall == report.StatusFail {
		return exitFailure
	}
	return exitOK
}

// setupLogger configures slog with the requested verbosity.
func setupLogger(verbose bool) {
	level := slog.LevelInfo
	if verbose {
		level = slog.LevelDebug
	}
	h := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(h))
}

// printSummary writes a short human-readable report to stdout.
func printSummary(rep *report.Report) {
	w := os.Stdout
	fmt.Fprintln(w, "RestoreLab Report")
	fmt.Fprintln(w, "=================")
	fmt.Fprintf(w, "Run ID:      %s\n", rep.RunID)
	fmt.Fprintf(w, "Contract:    %s\n", rep.ContractName)
	fmt.Fprintf(w, "Duration:    %d ms\n", rep.DurationMS)
	fmt.Fprintf(w, "Cleanup:     %s\n", rep.CleanupStatus)
	fmt.Fprintln(w)

	fmt.Fprintln(w, "Stages:")
	for _, s := range rep.Stages {
		line := fmt.Sprintf("  %-24s %-8s", s.Name, s.Status)
		if s.Error != "" {
			line += " " + truncate(s.Error, 80)
		} else if s.Message != "" {
			line += " " + truncate(s.Message, 80)
		}
		fmt.Fprintln(w, line)
	}

	if len(rep.Checks) > 0 {
		fmt.Fprintln(w, "\nChecks:")
		for _, c := range rep.Checks {
			line := fmt.Sprintf("  %-24s %-8s", c.Name, c.Status)
			if c.Expected != "" || c.Actual != "" {
				line += fmt.Sprintf(" expected=%q actual=%q", c.Expected, c.Actual)
			}
			if c.Error != "" {
				line += " " + truncate(c.Error, 60)
			}
			fmt.Fprintln(w, line)
		}
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "Overall: %s\n", rep.Overall)
	if rep.FailureReason != "" {
		fmt.Fprintf(w, "Reason:  %s\n", rep.FailureReason)
	}
}

// truncate shortens s to at most n bytes and appends an ellipsis.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// errIsContextErr reports whether err wraps context cancellation.
func errIsContextErr(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// ensureAbs returns the absolute form of path or the original if
// it cannot be resolved.
func ensureAbs(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}

// Compile-time guards for imports used by helpers above. These
// avoid unused-import warnings when helpers are refactored.
var _ = errIsContextErr
var _ = ensureAbs
