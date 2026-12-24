package postgres

import (
	"context"
	"time"

	"github.com/docker/docker/client"
	"github.com/techdev-lab/restorelab/internal/contract"
	"github.com/techdev-lab/restorelab/internal/engines"
	"github.com/techdev-lab/restorelab/internal/sandbox"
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

// Restore loads the artifact into the target database using the
// contract's restore options.
func (e *Engine) Restore(ctx context.Context, c *sandbox.Container, artifactPath string, opts contract.Test) error {
	return restore(ctx, e.CLI, c, artifactPath, opts)
}

// RunCheck executes a single SQL validation check.
func (e *Engine) RunCheck(ctx context.Context, c *sandbox.Container, chk contract.Check, opts contract.Test) (engines.CheckResult, error) {
	execCheck := func(ctx context.Context, id string, cmd []string, timeout time.Duration) (*ExecResult, error) {
		return ExecInContainer(ctx, e.CLI, id, cmd, timeout)
	}
	return runCheck(ctx, execCheck, c, chk, opts)
}

// Compile-time assertion that Engine satisfies the interface.
var _ engines.DatabaseEngine = (*Engine)(nil)
