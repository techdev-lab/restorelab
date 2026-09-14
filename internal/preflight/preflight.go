// Package preflight validates the runtime environment before any
// restore operation begins. Its job is to fail fast: if Docker,
// restic, environment variables, or secret files are missing or
// misconfigured, we must abort before touching the backup.
package preflight

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/techdev-lab/restorelab/internal/contract"
)

// Status represents the outcome of a single preflight check.
type Status string

const (
	StatusPass    Status = "PASS"
	StatusFail    Status = "FAIL"
	StatusWarn    Status = "WARN"
	StatusSkipped Status = "SKIP"
)

// Result is the outcome of a single preflight check.
type Result struct {
	Name    string
	Status  Status
	Message string
	Err     error
}

// String renders a Result in a single human-readable line.
func (r Result) String() string {
	if r.Err != nil {
		return fmt.Sprintf("%-32s %-5s %s: %v", r.Name, r.Status, r.Message, r.Err)
	}
	return fmt.Sprintf("%-32s %-5s %s", r.Name, r.Status, r.Message)
}

// Checker runs all preflight checks against a contract.
type Checker struct {
	Contract *contract.Contract
	Logger   *slog.Logger
}

// New creates a Checker for the given contract.
func New(c *contract.Contract) *Checker {
	return &Checker{
		Contract: c,
		Logger:   slog.Default(),
	}
}

// RunAll executes every preflight check and returns the results in order.
// It always returns all results, even if some fail — the caller decides
// whether to abort based on HasFailures.
func (c *Checker) RunAll(ctx context.Context) []Result {
	results := []Result{}
	results = append(results, c.checkDockerDaemon(ctx))
	results = append(results, c.checkDockerVersion(ctx))
	results = append(results, c.checkResticBinary(ctx))
	results = append(results, c.checkEnvVars()...)
	results = append(results, c.checkSecretFiles()...)
	results = append(results, c.checkImage(ctx))
	return results
}

// HasFailures reports whether any result has StatusFail.
func HasFailures(results []Result) bool {
	for _, r := range results {
		if r.Status == StatusFail {
			return true
		}
	}
	return false
}

// Print writes each result on its own line to w.
func Print(w io.Writer, results []Result) {
	for _, r := range results {
		fmt.Fprintln(w, r.String())
	}
}

// readFile is swappable for tests.
var readFile = os.ReadFile

// statFile is swappable for tests.
var statFile = os.Stat
