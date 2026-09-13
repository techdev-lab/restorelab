package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/docker/docker/client"
	"github.com/techdev/restorelab/internal/contract"
	"github.com/techdev/restorelab/internal/sandbox"
)

// RestoreTimeout bounds the pg_restore step. The contract's
// limits.timeout is advisory; this constant is the hard ceiling.
const RestoreTimeout = 30 * time.Minute

// Restore runs pg_restore inside the container to load the
// artifact into the target database.
//
// The archive is treated as untrusted input: it is mounted
// read-only, the container is isolated (no network egress, no
// privileged, no docker.sock), and the operation is bounded by
// RestoreTimeout.
func restore(ctx context.Context, cli *client.Client, c *sandbox.Container, artifactPathInContainer string, opts contract.Test) error {
	if c == nil || c.ID == "" {
		return fmt.Errorf("container handle is empty")
	}
	if artifactPathInContainer == "" {
		return fmt.Errorf("artifact path in container is empty")
	}
	if opts.Database == "" {
		return fmt.Errorf("target database is required")
	}

	cmd := buildRestoreArgs(opts, artifactPathInContainer)
	res, err := ExecInContainer(ctx, cli, c.ID, cmd, RestoreTimeout)
	if err != nil {
		return fmt.Errorf("pg_restore: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("pg_restore failed (exit=%d): %s",
			res.ExitCode, truncate(res.Stderr, 2000))
	}
	return nil
}

// buildRestoreArgs returns the argument vector for pg_restore.
// Order: pg_restore --dbname=<db> <restore_options...> <artifact>.
// Extracted for unit testing.
func buildRestoreArgs(opts contract.Test, artifactPathInContainer string) []string {
	args := make([]string, 0, 2+len(opts.RestoreOptions)+1)
	args = append(args, "pg_restore")
	args = append(args, "--dbname="+opts.Database)
	args = append(args, opts.RestoreOptions...)
	args = append(args, artifactPathInContainer)
	return args
}
