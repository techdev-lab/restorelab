package preflight

import (
	"context"

	"github.com/docker/docker/client"
)

// checkDockerDaemon verifies that the Docker daemon is reachable
// by creating a client from the environment and pinging the daemon.
func (c *Checker) checkDockerDaemon(ctx context.Context) Result {
	const name = "docker-daemon"

	cli, err := client.NewClientWithOpts(
		client.FromEnv,
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		return Result{
			Name:    name,
			Status:  StatusFail,
			Message: "failed to create Docker client",
			Err:     err,
		}
	}
	defer cli.Close()

	if _, err := cli.Ping(ctx); err != nil {
		return Result{
			Name:    name,
			Status:  StatusFail,
			Message: "Docker daemon is not reachable",
			Err:     err,
		}
	}

	return Result{
		Name:    name,
		Status:  StatusPass,
		Message: "Docker daemon is running",
	}
}
