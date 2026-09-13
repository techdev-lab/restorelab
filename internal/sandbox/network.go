package sandbox

import (
	"context"
	"fmt"
	"time"

	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
)

// NetworkNamePrefix is prepended to every sandbox network name so
// stray networks can be identified easily.
const NetworkNamePrefix = "restorelab-"

// CreateInternalNetwork creates a Docker network with Internal=true
// so containers attached to it cannot reach the outside world.
// It returns the network ID.
//
// Note: internal=true prevents egress through the default gateway
// but does NOT prevent DNS queries via the host resolver on
// unpatched Docker Engine versions. See CVE-2024-29018.
func CreateInternalNetwork(ctx context.Context, cli *client.Client, runID string) (string, error) {
	name := NetworkNamePrefix + runID

	// Remove any stale network with the same name first.
	// This is a no-op if it does not exist.
	if existing, err := cli.NetworkInspect(ctx, name, network.InspectOptions{}); err == nil {
		_ = cli.NetworkRemove(ctx, existing.ID)
	}

	resp, err := cli.NetworkCreate(ctx, name, network.CreateOptions{
		Driver:   "bridge",
		Internal: true,
		Labels: map[string]string{
			"restorelab.managed": "true",
			"restorelab.run_id":  runID,
		},
	})
	if err != nil {
		return "", fmt.Errorf("create network %q: %w", name, err)
	}
	return resp.ID, nil
}

// NetworkCleanupTimeout is the deadline for network removal.
const NetworkCleanupTimeout = 30 * time.Second
