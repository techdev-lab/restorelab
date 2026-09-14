package sandbox

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/strslice"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

// InspectionNamePrefix is prepended to inspection container names.
const InspectionNamePrefix = "restorelab-inspect-"

// inspectionTimeout bounds how long we wait for the inspection
// container to finish. pg_restore --list on a normal dump is
// well under a second; 60s is generous.
const inspectionTimeout = 60 * time.Second

// InspectConfig collects inputs for a one-shot inspection.
type InspectConfig struct {
	Image        string
	RunID        string
	ArtifactPath string
}

// InspectArchive runs `pg_restore --list` on the artifact using a
// disposable container built from the same image as the sandbox.
//
// The container is deliberately minimal and hostile to the archive:
//
//   - no network (NetworkMode = "none")
//   - no writable volume
//   - readonly rootfs
//   - one read-only bind mount of the artifact's parent directory
//   - cap_drop = ALL
//   - one tmpfs (/tmp) for any transient files pg_restore may need
//
// The container is removed unconditionally when this function
// returns, whether the check succeeded or failed.
//
// This implements Design Document v2.0.0 step 12: fail-fast on
// structurally broken archives before allocating the full sandbox.
func InspectArchive(ctx context.Context, cli *client.Client, cfg InspectConfig) error {
	if cli == nil {
		return fmt.Errorf("docker client is nil")
	}
	if cfg.Image == "" {
		return fmt.Errorf("image is empty")
	}
	if cfg.RunID == "" {
		return fmt.Errorf("run ID is empty")
	}
	if cfg.ArtifactPath == "" {
		return fmt.Errorf("artifact path is empty")
	}

	name := InspectionNamePrefix + cfg.RunID
	artifactInContainer := ArtifactPathInContainer(cfg.ArtifactPath)

	// Remove stale container with the same name if it exists.
	if existing, err := cli.ContainerInspect(ctx, name); err == nil {
		_ = cli.ContainerRemove(ctx, existing.ID, container.RemoveOptions{
			Force:         true,
			RemoveVolumes: true,
		})
	}

	resp, err := cli.ContainerCreate(ctx,
		&container.Config{
			Image: cfg.Image,
			// Override the postgres entrypoint so it does not
			// initialize a database. We only need the pg_restore
			// binary from the image.
			Entrypoint: strslice.StrSlice{"pg_restore"},
			Cmd:        []string{"--list", artifactInContainer},
			Labels: map[string]string{
				"restorelab.managed": "true",
				"restorelab.purpose": "inspect",
				"restorelab.run_id":  cfg.RunID,
			},
		},
		&container.HostConfig{
			AutoRemove:     false, // we remove explicitly below
			NetworkMode:    "none",
			CapDrop:        strslice.StrSlice{"ALL"},
			SecurityOpt:    []string{"no-new-privileges:true"},
			ReadonlyRootfs: true,
			Tmpfs: map[string]string{
				"/tmp": "size=64m,mode=1777",
			},
			Mounts: []mount.Mount{
				{
					Type:     mount.TypeBind,
					Source:   filepath.Dir(cfg.ArtifactPath),
					Target:   ArtifactMountDir,
					ReadOnly: true,
				},
			},
		},
		nil,
		nil,
		name,
	)
	if err != nil {
		return fmt.Errorf("create inspection container: %w", err)
	}

	// Always remove the container when we are done, success or fail.
	defer func() {
		_ = cli.ContainerRemove(context.Background(), resp.ID, container.RemoveOptions{
			Force:         true,
			RemoveVolumes: true,
		})
	}()

	if err := cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		return fmt.Errorf("start inspection container: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, inspectionTimeout)
	defer cancel()

	statusCh, errCh := cli.ContainerWait(waitCtx, resp.ID, container.WaitConditionNotRunning)
	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("wait for inspection container: %w", err)
		}
	case status := <-statusCh:
		if status.StatusCode != 0 {
			logs := readInspectionLogs(ctx, cli, resp.ID)
			return fmt.Errorf("pg_restore --list failed (exit=%d): %s",
				status.StatusCode, truncate(logs, 500))
		}
	}

	return nil
}

// readInspectionLogs returns the combined stdout+stderr of an
// inspection container. Best-effort.
func readInspectionLogs(ctx context.Context, cli *client.Client, containerID string) string {
	rc, err := cli.ContainerLogs(ctx, containerID, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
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

// truncate shortens s to at most n bytes for error messages.
// (Defined here to avoid a dependency on engines/postgres.)
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
