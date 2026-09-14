package sandbox

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/strslice"
	"github.com/docker/docker/client"
)

// ContainerNamePrefix is prepended to every sandbox container name.
const ContainerNamePrefix = "restorelab-postgres-"

// ArtifactMountDir is the directory inside the container where the
// parent directory of the restored artifact is bind-mounted
// read-only. The artifact itself is accessible at
// ArtifactMountDir/<basename>.
const ArtifactMountDir = "/restorelab/artifact"

// ArtifactPathInContainer returns the absolute path of hostPath
// as seen from inside the sandbox container.
func ArtifactPathInContainer(hostPath string) string {
	return filepath.Join(ArtifactMountDir, filepath.Base(hostPath))
}

// ContainerConfig collects every input needed to create a
// hardened PostgreSQL container.
type ContainerConfig struct {
	// Image is the pinned-by-digest image reference.
	Image string

	// RunID uniquely identifies this recovery drill.
	RunID string

	// NetworkName is the internal network the container joins.
	NetworkName string

	// PGDataVolume is the volume name mounted at PGDATA.
	PGDataVolume string

	// ArtifactPath is the absolute path on the host to the
	// restored artifact file. When non-empty, its parent
	// directory is bind-mounted read-only at ArtifactMountDir
	// so pg_restore can read it without any write access.
	ArtifactPath string

	// Database, Username, Password seed the initial database.
	Database string
	Username string
	Password string

	// ShmSize in bytes. Must be > 0 and <= Memory.
	ShmSize int64

	// Memory limit in bytes. Must be > 0.
	Memory int64

	// PidsLimit must be > 0.
	PidsLimit int64
}

// Container is a handle to a running sandbox container.
type Container struct {
	ID          string
	Name        string
	NetworkName string

	// ArtifactPathInContainer is the path where the artifact is
	// accessible inside the container. Empty if no artifact was
	// mounted.
	ArtifactPathInContainer string
}

// postgresRequiredCapabilities is the minimal set of Linux
// capabilities the official postgres image needs at startup.
// Validated against postgres:16. See Design Doc §10.
var postgresRequiredCapabilities = strslice.StrSlice{
	"CHOWN",
	"DAC_OVERRIDE",
	"FOWNER",
	"SETGID",
	"SETUID",
}

// Validate checks that the configuration is internally consistent
// before we call Docker. This is a defense-in-depth check on top
// of the contract validator.
func (c ContainerConfig) Validate() error {
	if c.Image == "" {
		return errors.New("image is empty")
	}
	if c.RunID == "" {
		return errors.New("run ID is empty")
	}
	if c.NetworkName == "" {
		return errors.New("network name is empty")
	}
	if c.PGDataVolume == "" {
		return errors.New("PGDATA volume is empty")
	}
	if c.Database == "" || c.Username == "" || c.Password == "" {
		return errors.New("database, username, and password are required")
	}
	if c.ShmSize <= 0 {
		return errors.New("shm_size must be positive")
	}
	if c.Memory <= 0 {
		return errors.New("memory must be positive")
	}
	if c.ShmSize > c.Memory {
		return fmt.Errorf("shm_size (%d) must not exceed memory (%d)", c.ShmSize, c.Memory)
	}
	if c.PidsLimit <= 0 {
		return errors.New("pids_limit must be positive")
	}
	return nil
}

// CreatePostgresContainer creates (but does not start) a hardened
// PostgreSQL container attached to the internal network.
//
// Security properties enforced here:
//   - cap_drop=ALL + cap_add=<minimal set>
//   - no-new-privileges:true
//   - ReadonlyRootfs=true (writable paths via tmpfs and the volume)
//   - no published ports (PortBindings=nil, PublishAllPorts=false)
//   - no privileged mode
//   - no docker.sock mount
//   - resource limits: ShmSize, Memory, PidsLimit
//   - attached only to the internal sandbox network
//   - artifact bind-mounted read-only (if ArtifactPath is set)
func CreatePostgresContainer(ctx context.Context, cli *client.Client, cfg ContainerConfig) (*Container, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid container config: %w", err)
	}

	name := ContainerNamePrefix + cfg.RunID

	// Remove stale container with the same name if it exists.
	if existing, err := cli.ContainerInspect(ctx, name); err == nil {
		_ = cli.ContainerRemove(ctx, existing.ID, container.RemoveOptions{
			Force:         true,
			RemoveVolumes: false,
		})
	}

	pidsLimit := cfg.PidsLimit

	// Build mounts. PGDATA volume is always mounted; the artifact
	// directory is mounted only if the caller supplied a path.
	mounts := []mount.Mount{
		{
			Type:   mount.TypeVolume,
			Source: cfg.PGDataVolume,
			Target: "/var/lib/postgresql/data",
		},
	}
	artifactInContainer := ""
	if cfg.ArtifactPath != "" {
		artifactInContainer = ArtifactPathInContainer(cfg.ArtifactPath)
		mounts = append(mounts, mount.Mount{
			Type:     mount.TypeBind,
			Source:   filepath.Dir(cfg.ArtifactPath),
			Target:   ArtifactMountDir,
			ReadOnly: true,
		})
	}

	resp, err := cli.ContainerCreate(ctx,
		&container.Config{
			Image: cfg.Image,
			// NOTE: do NOT set User here. The official postgres
			// entrypoint must start as root so it can chown the
			// fresh PGDATA volume and then drop privileges via
			// gosu. Forcing User=postgres prevents that and makes
			// initdb fail silently.
			Env: []string{
				"POSTGRES_DB=" + cfg.Database,
				"POSTGRES_USER=" + cfg.Username,
				"POSTGRES_PASSWORD=" + cfg.Password,
				"PGDATA=/var/lib/postgresql/data",
			},
			Labels: map[string]string{
				"restorelab.managed": "true",
				"restorelab.run_id":  cfg.RunID,
			},
		},
		&container.HostConfig{
			NetworkMode:     container.NetworkMode(cfg.NetworkName),
			PortBindings:    nil,
			PublishAllPorts: false,

			CapDrop:     strslice.StrSlice{"ALL"},
			CapAdd:      postgresRequiredCapabilities,
			SecurityOpt: []string{"no-new-privileges:true"},

			ReadonlyRootfs: true,
			Tmpfs: map[string]string{
				"/tmp":            "size=256m,mode=1777",
				"/run/postgresql": "size=64m,mode=755",
				"/etc/postgresql": "size=8m,mode=1777",
			},
			Mounts: mounts,

			ShmSize: cfg.ShmSize,
			Resources: container.Resources{
				Memory:    cfg.Memory,
				PidsLimit: &pidsLimit,
			},

			Privileged: false,
		},
		nil,
		nil,
		name,
	)
	if err != nil {
		return nil, fmt.Errorf("create container %q: %w", name, err)
	}

	return &Container{
		ID:                      resp.ID,
		Name:                    name,
		NetworkName:             cfg.NetworkName,
		ArtifactPathInContainer: artifactInContainer,
	}, nil
}

// StartContainer starts a previously-created sandbox container.
func StartContainer(ctx context.Context, cli *client.Client, c *Container) error {
	if c == nil || c.ID == "" {
		return errors.New("container handle is empty")
	}
	if err := cli.ContainerStart(ctx, c.ID, container.StartOptions{}); err != nil {
		return fmt.Errorf("start container %q: %w", c.Name, err)
	}
	return nil
}
