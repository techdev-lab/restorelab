package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/docker/docker/client"
	"github.com/techdev-lab/restorelab/internal/contract"
	"github.com/techdev-lab/restorelab/internal/sandbox"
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
	if opts.Username == "" {
		return fmt.Errorf("target username is required")
	}

	cmd := buildRestoreArgs(opts, artifactPathInContainer)
	res, err := ExecInContainer(ctx, cli, c.ID, cmd, RestoreTimeout)
	if err != nil {
		// Note: no "pg_restore:" prefix here — the caller (workflow.Run,
		// stage "pg-restore") already prefixes FailureReason with
		// "pg_restore: ". Prefixing here too produced a confusing
		// doubled "pg_restore: pg_restore: ..." message.
		logs := containerLogs(cli, c.ID, 40)
		return fmt.Errorf("%w\n--- container logs ---\n%s", err, logs)
	}
	if res.ExitCode != 0 {
		logs := containerLogs(cli, c.ID, 40)
		return fmt.Errorf("failed (exit=%d): %s\n--- container logs ---\n%s",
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

// truncate shortens s to at most n bytes for error messages.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
