package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/docker/docker/client"
	"github.com/techdev/restorelab/internal/sandbox"
)

// InspectTimeout bounds the pg_restore --list step.
const InspectTimeout = 60 * time.Second

// InspectArchive runs `pg_restore --list` inside the container to
// verify the archive is structurally readable. This is a cheap
// pre-flight check that catches corrupted or wrong-format files
// before we attempt a full restore.
//
// It does NOT prove that the archive is compatible with the
// target PostgreSQL version, nor that restore will succeed.
func inspectArchive(ctx context.Context, cli *client.Client, c *sandbox.Container, artifactPathInContainer string) error {
	if c == nil || c.ID == "" {
		return fmt.Errorf("container handle is empty")
	}
	if artifactPathInContainer == "" {
		return fmt.Errorf("artifact path in container is empty")
	}

	cmd := buildInspectArgs(artifactPathInContainer)
	res, err := ExecInContainer(ctx, cli, c.ID, cmd, InspectTimeout)
	if err != nil {
		return fmt.Errorf("pg_restore --list: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("pg_restore --list failed (exit=%d): %s",
			res.ExitCode, truncate(res.Stderr, 500))
	}
	return nil
}

// buildInspectArgs returns the argument vector for pg_restore
// --list. Extracted for unit testing.
func buildInspectArgs(artifactPathInContainer string) []string {
	return []string{"pg_restore", "--list", artifactPathInContainer}
}

// truncate shortens s to at most n bytes for error messages.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
