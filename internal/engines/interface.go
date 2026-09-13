// Package engines defines the DatabaseEngine interface implemented
// by every supported database backend.
package engines

import (
	"context"

	"github.com/techdev/restorelab/internal/contract"
	"github.com/techdev/restorelab/internal/sandbox"
)

// CheckResult is the outcome of a single validation check.
type CheckResult struct {
	Name     string
	Status   string // PASS, FAIL, NOT_RUN, SKIPPED
	Expected string
	Actual   string
	Err      error
}

// DatabaseEngine is implemented by every supported database backend.
type DatabaseEngine interface {
	// Name returns the engine identifier (e.g. "postgres").
	Name() string

	// RequiredCapabilities returns the Linux capabilities the
	// engine needs inside its container.
	RequiredCapabilities() []string

	// WaitUntilReady blocks until the database accepts connections
	// or the context is cancelled.
	WaitUntilReady(ctx context.Context, c *sandbox.Container, username, database string) error

	// InspectArchive runs a lightweight structural check on the
	// artifact before attempting a full restore.
	InspectArchive(ctx context.Context, c *sandbox.Container, artifactPath string) error

	// Restore loads the artifact into the target database using the
	// options specified in the contract.
	Restore(ctx context.Context, c *sandbox.Container, artifactPath string, opts contract.Test) error

	// RunCheck executes a single validation check.
	RunCheck(ctx context.Context, c *sandbox.Container, chk contract.Check, opts contract.Test) (CheckResult, error)
}
