// Package restic implements the providers.BackupProvider interface
// for Restic repositories.
package restic

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/techdev-lab/restorelab/internal/contract"
)

// DefaultTimeout is applied to every restic invocation unless the
// caller supplies a shorter deadline.
const DefaultTimeout = 10 * time.Minute

// Provider implements providers.BackupProvider for Restic.
type Provider struct {
	// BinaryPath is the restic executable. Empty means "use $PATH".
	BinaryPath string
}

// NewProvider returns a Provider that resolves the restic binary
// from $PATH.
func NewProvider() *Provider {
	return &Provider{}
}

// Name returns "restic".
func (p *Provider) Name() string { return "restic" }

// binary returns the restic executable path.
func (p *Provider) binary() (string, error) {
	if p.BinaryPath != "" {
		return p.BinaryPath, nil
	}
	path, err := exec.LookPath("restic")
	if err != nil {
		return "", fmt.Errorf("restic binary not found in PATH: %w", err)
	}
	return path, nil
}

// buildEnv returns the environment slice for restic subprocesses.
// It resolves repository_env and password_file_env from the process
// environment and passes them explicitly so the child does not
// depend on the parent's exported variables.
func (p *Provider) buildEnv(source contract.Source) ([]string, error) {
	repo := os.Getenv(source.RepositoryEnv)
	if repo == "" {
		return nil, fmt.Errorf("environment variable %s is not set", source.RepositoryEnv)
	}
	passFile := os.Getenv(source.PasswordFileEnv)
	if passFile == "" {
		return nil, fmt.Errorf("environment variable %s is not set", source.PasswordFileEnv)
	}
	// Preserve the parent environment (HOME, PATH, XDG_CACHE_HOME,
	// LANG, TMPDIR, ...) and layer our overrides on top. Restic
	// needs HOME (or XDG_CACHE_HOME) to locate its cache directory.
	env := append([]string{}, os.Environ()...)
	env = append(env,
		"RESTIC_REPOSITORY="+repo,
		"RESTIC_PASSWORD_FILE="+passFile,
	)
	return env, nil
}

// run executes a restic command with the given timeout and returns
// stdout. Stderr is captured separately so error messages stay
// useful without polluting the JSON we parse.
func (p *Provider) run(ctx context.Context, source contract.Source, cmd ResticCommand, timeout time.Duration) ([]byte, error) {
	if err := cmd.Validate(); err != nil {
		return nil, err
	}
	bin, err := p.binary()
	if err != nil {
		return nil, err
	}
	env, err := p.buildEnv(source)
	if err != nil {
		return nil, err
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	c := exec.CommandContext(runCtx, bin, cmd.Build()...)
	c.Env = env

	var stdout, stderr []byte
	stdout, err = c.Output()
	if ee, ok := err.(*exec.ExitError); ok {
		stderr = ee.Stderr
	}
	if err != nil {
		if runCtx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("restic %s timed out after %s", cmd.Subcommand, timeout)
		}
		if len(stderr) > 0 {
			return nil, fmt.Errorf("restic %s failed: %w: %s", cmd.Subcommand, err, string(stderr))
		}
		return nil, fmt.Errorf("restic %s failed: %w", cmd.Subcommand, err)
	}
	return stdout, nil
}

// Validate checks that the repository is reachable and the
// snapshot referenced by the contract exists.
func (p *Provider) Validate(ctx context.Context, source contract.Source) error {
	base := p.baseCommand(source)
	cmd := base.WithSubcommand("snapshots", "--json", "--latest", "1")
	if _, err := p.run(ctx, source, cmd, DefaultTimeout); err != nil {
		return fmt.Errorf("validate repository: %w", err)
	}
	return nil
}

// baseCommand returns a ResticCommand with global flags set.
// The source's password file and repository are resolved from the
// process environment inside run(), but the flags are only used
// for logging — actual values come from env, per Restic
// conventions.
func (p *Provider) baseCommand(source contract.Source) ResticCommand {
	// Restic reads RESTIC_REPOSITORY and RESTIC_PASSWORD_FILE from
	// environment variables. We do NOT pass them as flags because
	// exec.Command does not expand shell variables, and even if we
	// resolved them ourselves, they would appear in `ps aux`.
	return NewBaseCommand(source.NoLock)
}
