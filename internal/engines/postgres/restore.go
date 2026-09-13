package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/docker/docker/client"
	"github.com/techdev/restorelab/internal/contract"
	"github.com/techdev/restorelab/internal/sandbox"
)

// RestoreTimeout bounds the pg_restore step.
const RestoreTimeout = 30 * time.Minute

// Restore runs pg_restore inside the container to load the
// artifact into the target database.
//
// The archive is treated as untrusted input: it is mounted
// read-only, the container is isolated (no network egress, no
// privileged, no docker.sock), and the operation is bounded by
// RestoreTimeout.
//
// On failure, container logs are included in the error so the
// operator can see what happened without running docker commands
// manually.
func Restore(ctx context.Context, cli *client.Client, c *sandbox.Container, artifactPathInContainer string, opts contract.Test) error {
	if c == nil || c.ID == "" {
		return fmt.Errorf("container handle is empty")
	}
	if artifactPathInContainer == "" {
		return fmt.Errorf("artifact path in container is empty")
	}
	if opts.Database == "" {
		return fmt.Errorf("target database is required")
	}
	if opts.Username == "" {
		return fmt.Errorf("target username is required")
	}

	cmd := buildRestoreArgs(opts, artifactPathInContainer)
	res, err := ExecInContainer(ctx, cli, c.ID, cmd, RestoreTimeout)
	if err != nil {
		logs := containerLogs(ctx, cli, c.ID, 40)
		return fmt.Errorf("pg_restore: %w\n--- container logs ---\n%s", err, logs)
	}
	if res.ExitCode != 0 {
		logs := containerLogs(ctx, cli, c.ID, 40)
		return fmt.Errorf("pg_restore failed (exit=%d): %s\n--- container logs ---\n%s",
			res.ExitCode, truncate(res.Stderr, 2000), logs)
	}
	return nil
}

// buildRestoreArgs returns the argument vector for pg_restore.
//
// Order: pg_restore -U <username> --dbname=<db> <restore_options...> <artifact>.
//
// The -U flag is essential: without it, pg_restore connects via
// the Unix socket using the OS user (root inside the container),
// and PostgreSQL rejects the connection with
// `FATAL: role "root" does not exist`.
func buildRestoreArgs(opts contract.Test, artifactPathInContainer string) []string {
	args := make([]string, 0, 4+len(opts.RestoreOptions)+1)
	args = append(args, "pg_restore")
	args = append(args, "-U", opts.Username)
	args = append(args, "--dbname="+opts.Database)
	args = append(args, opts.RestoreOptions...)
	args = append(args, artifactPathInContainer)
	return args
}
