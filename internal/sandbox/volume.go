package sandbox

import (
	"context"
	"fmt"

	"github.com/docker/docker/api/types/volume"
	"github.com/docker/docker/client"
)

// VolumeNamePrefix is prepended to every sandbox volume name.
const VolumeNamePrefix = "restorelab-"

// CreatePGDataVolume creates a temporary volume to hold PGDATA.
// Using a volume (rather than tmpfs) is essential: tmpfs would
// keep the entire database in RAM, which is impractical for
// datasets larger than memory.
//
// The volume is registered in the cleanup registry by the caller.
func CreatePGDataVolume(ctx context.Context, cli *client.Client, runID string) (string, error) {
	name := VolumeNamePrefix + "pgdata-" + runID

	vol, err := cli.VolumeCreate(ctx, volume.CreateOptions{
		Name: name,
		Labels: map[string]string{
			"restorelab.managed": "true",
			"restorelab.run_id":  runID,
		},
	})
	if err != nil {
		return "", fmt.Errorf("create volume %q: %w", name, err)
	}
	return vol.Name, nil
}
