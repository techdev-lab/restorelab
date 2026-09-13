package postgres

import (
	"context"

	"github.com/docker/docker/client"
	"github.com/techdev/restorelab/internal/contract"
	"github.com/techdev/restorelab/internal/engines"
	"github.com/techdev/restorelab/internal/sandbox"
)

// Engine implements engines.DatabaseEngine for PostgreSQL. It is a
// thin adapter that binds a *client.Client to the package-level
// helper functions.
type Engine struct {
	CLI *client.Client
}

// NewEngine returns a new PostgreSQL engine bound to the given
// Docker client.
func NewEngine(cli *client.Client) *Engine {
	return &Engine{CLI: cli}
}

// Name returns the engine identifier.
func (e *Engine) Name() string { return "postgres" }

// RequiredCapabilities returns the minimal set of Linux
// capabilities the official postgres image needs at startup.
func (e *Engine) RequiredCapabilities() []string {
	return []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETGID", "SETUID"}
}

// WaitUntilReady polls pg_isready until the server accepts
// connections or the timeout is reached.
func (e *Engine) WaitUntilReady(ctx context.Context, c *sandbox.Container, username, database string) error {
	return waitUntilReady(ctx, e.CLI, c, username, database)
}

// InspectArchive runs `pg_restore --list` on the artifact inside
// the container.
func (e *Engine) InspectArchive(ctx context.Context, c *sandbox.Container, artifactPath string) error {
	return inspectArchive(ctx, e.CLI, c, artifactPath)
}

// Restore loads the artifact into the target database using the
// contract's restore options.
func (e *Engine) Restore(ctx context.Context, c *sandbox.Container, artifactPath string, opts contract.Test) error {
	return restore(ctx, e.CLI, c, artifactPath, opts)
}

// RunCheck executes a single SQL validation check.
func (e *Engine) RunCheck(ctx context.Context, c *sandbox.Container, chk contract.Check, opts contract.Test) (engines.CheckResult, error) {
	return runCheck(ctx, e.CLI, c, chk, opts)
}

// Compile-time assertion that Engine satisfies the interface.
var _ engines.DatabaseEngine = (*Engine)(nil)
