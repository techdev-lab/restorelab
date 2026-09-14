package postgres

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/techdev-lab/restorelab/internal/sandbox"
)

const (
	// ReadinessTimeout bounds how long waitUntilReady will poll
	// for a stable server before giving up.
	ReadinessTimeout = 120 * time.Second

	// ReadinessPollInterval is the delay between attempts.
	ReadinessPollInterval = 250 * time.Millisecond

	// readinessStabilityChecks is how many consecutive successful
	// SELECT 1 checks are required before we consider the server
	// stable. The official postgres image starts a temporary
	// server, creates databases, then restarts it — that window
	// is short (~200ms), so a single positive signal is not
	// enough. Requiring two checks 500ms apart guarantees we are
	// talking to the final server, not the temporary one.
	readinessStabilityChecks = 2

	// readinessStabilityInterval is the delay between the
	// stability checks.
	readinessStabilityInterval = 500 * time.Millisecond
)

// waitUntilReady blocks until the PostgreSQL server inside the
// container is truly ready to accept queries. It combines
// pg_isready (fast socket check) with repeated SELECT 1 checks
// (the authoritative readiness signal).
func waitUntilReady(ctx context.Context, cli *client.Client, c *sandbox.Container, username, database string) error {
	if c == nil || c.ID == "" {
		return fmt.Errorf("container handle is empty")
	}
	if username == "" || database == "" {
		return fmt.Errorf("username and database are required")
	}

	deadline := time.Now().Add(ReadinessTimeout)
	var lastErr error
	var lastResult *ExecResult

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			logs := containerLogs(cli, c.ID, 40)
			if lastResult != nil {
				return fmt.Errorf("postgres not ready after %s (exit=%d, stderr=%q)\n--- container logs ---\n%s",
					ReadinessTimeout, lastResult.ExitCode, lastResult.Stderr, logs)
			}
			if lastErr != nil {
				return fmt.Errorf("postgres not ready after %s: %w\n--- container logs ---\n%s",
					ReadinessTimeout, lastErr, logs)
			}
			return fmt.Errorf("postgres not ready after %s\n--- container logs ---\n%s",
				ReadinessTimeout, logs)
		}

		// Step 1: pg_isready (fast).
		res, err := ExecInContainer(ctx, cli, c.ID,
			[]string{"pg_isready", "-U", username, "-d", database},
			5*time.Second)
		if err != nil {
			lastErr = err
			lastResult = nil
			time.Sleep(ReadinessPollInterval)
			continue
		}
		if res.ExitCode != 0 {
			lastResult = res
			lastErr = nil
			time.Sleep(ReadinessPollInterval)
			continue
		}

		// Step 2: pg_isready said "OK". Now verify with SELECT 1
		// at least readinessStabilityChecks times, separated by
		// readinessStabilityInterval. This filters out the
		// temporary server that the entrypoint uses during init.
		if stable(ctx, cli, c, username, database) {
			return nil
		}
		time.Sleep(ReadinessPollInterval)
	}
}

// stable runs SELECT 1 readinessStabilityChecks times, waiting
// readinessStabilityInterval between attempts. It returns true
// only if every attempt succeeds.
func stable(ctx context.Context, cli *client.Client, c *sandbox.Container, username, database string) bool {
	for i := 0; i < readinessStabilityChecks; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(readinessStabilityInterval):
			}
		}
		res, err := ExecInContainer(ctx, cli, c.ID,
			[]string{"psql", "-U", username, "-d", database,
				"-tA", "-c", "SELECT 1"},
			5*time.Second)
		if err != nil {
			return false
		}
		if res.ExitCode != 0 {
			return false
		}
	}
	return true
}

// diagnosticLogsTimeout bounds how long containerLogs waits to fetch
// logs for a diagnostic message. It is deliberately short and
// independent of the caller's context.
const diagnosticLogsTimeout = 5 * time.Second

// containerLogs returns the last n lines of stdout+stderr of the
// given container. It is best-effort: on error it returns the
// error string so the caller can still surface something useful.
//
// It always uses a fresh context.Background()-derived timeout,
// never the caller's ctx: containerLogs is called after a failure —
// often after the caller's context was itself cancelled (SIGTERM,
// deadline exceeded) — and reusing that context here would make the
// diagnostic fetch fail immediately too, producing a confusing
// nested error instead of the actual container output.
func containerLogs(cli *client.Client, containerID string, n int) string {
	logCtx, cancel := context.WithTimeout(context.Background(), diagnosticLogsTimeout)
	defer cancel()
	rc, err := cli.ContainerLogs(logCtx, containerID, container.LogsOptions{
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
