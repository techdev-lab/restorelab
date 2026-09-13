package postgres

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/techdev/restorelab/internal/sandbox"
)

// ReadinessTimeout bounds how long WaitUntilReady will poll for
// pg_isready before giving up.
const ReadinessTimeout = 60 * time.Second

// ReadinessPollInterval is the delay between pg_isready attempts.
const ReadinessPollInterval = 500 * time.Millisecond

// WaitUntilReady polls `pg_isready` inside the container until the
// server accepts connections. It returns an error if the timeout
// is reached or the context is cancelled.
//
// pg_isready exit codes:
//
//	0 — server accepting connections
//	1 — server rejecting connections (still starting up)
//	2 — no response to connection attempt
//	3 — no attempt made (bad parameters)
//
// Only exit code 0 is treated as success.
func waitUntilReady(ctx context.Context, cli *client.Client, c *sandbox.Container, username, database string) error {
	if c == nil || c.ID == "" {
		return fmt.Errorf("container handle is empty")
	}
	if username == "" || database == "" {
		return fmt.Errorf("username and database are required")
	}

	deadline := time.Now().Add(ReadinessTimeout)
	var lastResult *ExecResult
	var lastErr error

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			if lastResult != nil {
				logs := containerLogs(ctx, cli, c.ID, 40)
				return fmt.Errorf("postgres not ready after %s (exit=%d, stderr=%q)\n--- container logs ---\n%s",
					ReadinessTimeout, lastResult.ExitCode, lastResult.Stderr, logs)
			}
			if lastErr != nil {
				return fmt.Errorf("postgres not ready after %s: %w", ReadinessTimeout, lastErr)
			}
			return fmt.Errorf("postgres not ready after %s", ReadinessTimeout)
		}

		res, err := ExecInContainer(ctx, cli, c.ID,
			[]string{"pg_isready", "-U", username, "-d", database},
			5*time.Second)
		if err != nil {
			lastErr = err
			time.Sleep(ReadinessPollInterval)
			continue
		}
		if res.ExitCode == 0 {
			return nil
		}
		lastResult = res
		lastErr = nil
		time.Sleep(ReadinessPollInterval)
	}
}

// containerLogs returns the last n lines of stdout+stderr of the
// given container. It is best-effort: on error it returns the
// error string so the caller can still surface something useful.
func containerLogs(ctx context.Context, cli *client.Client, containerID string, n int) string {
	rc, err := cli.ContainerLogs(ctx, containerID, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Tail:       fmt.Sprintf("%d", n),
	})
	if err != nil {
		return "(could not fetch logs: " + err.Error() + ")"
	}
	defer rc.Close()

	var buf bytes.Buffer
	if _, err := stdcopy.StdCopy(&buf, &buf, rc); err != nil {
		return "(could not read logs: " + err.Error() + ")"
	}
	return buf.String()
}
