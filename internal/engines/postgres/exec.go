// Package postgres implements the engines.DatabaseEngine interface
// for PostgreSQL.
package postgres

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

// ExecResult captures the outcome of a single command executed
// inside a running container.
type ExecResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// ExecInContainer runs cmd inside the given container and returns
// the demultiplexed stdout/stderr and exit code.
//
// The context deadline (if any) bounds the whole operation. A
// separate timeout is applied to the attach/read step to avoid
// hanging on a dead container.
func ExecInContainer(ctx context.Context, cli *client.Client, containerID string, cmd []string, timeout time.Duration) (*ExecResult, error) {
	execCfg := container.ExecOptions{
		Cmd:          cmd,
		AttachStdout: true,
		AttachStderr: true,
	}

	created, err := cli.ContainerExecCreate(ctx, containerID, execCfg)
	if err != nil {
		return nil, fmt.Errorf("create exec in container %s: %w", containerID, err)
	}

	attach, err := cli.ContainerExecAttach(ctx, created.ID, container.ExecAttachOptions{})
	if err != nil {
		return nil, fmt.Errorf("attach exec: %w", err)
	}
	defer attach.Close()

	var stdout, stderr bytes.Buffer
	readDone := make(chan error, 1)
	go func() {
		_, err := stdcopy.StdCopy(&stdout, &stderr, attach.Reader)
		readDone <- err
	}()

	select {
	case err := <-readDone:
		if err != nil {
			return nil, fmt.Errorf("read exec output: %w", err)
		}
	case <-time.After(timeout):
		return nil, fmt.Errorf("exec timed out after %s", timeout)
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	inspect, err := cli.ContainerExecInspect(ctx, created.ID)
	if err != nil {
		return nil, fmt.Errorf("inspect exec: %w", err)
	}

	return &ExecResult{
		ExitCode: inspect.ExitCode,
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	}, nil
}
