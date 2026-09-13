// Package sandbox manages the isolated Docker environment in which
// a restored PostgreSQL database is started and validated.
package sandbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
)

// ResourceKind identifies the type of Docker resource tracked.
type ResourceKind string

const (
	KindContainer ResourceKind = "container"
	KindVolume    ResourceKind = "volume"
	KindNetwork   ResourceKind = "network"
)

// Resource is a single Docker object that must be cleaned up.
type Resource struct {
	Kind ResourceKind
	ID   string
	Name string
}

// Registry tracks every Docker resource the sandbox creates so
// they can all be removed even if the run fails halfway through.
type Registry struct {
	mu        sync.Mutex
	resources []Resource
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{}
}

// Add records a resource for later cleanup. It is safe to call
// from any goroutine.
func (r *Registry) Add(kind ResourceKind, id, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resources = append(r.resources, Resource{Kind: kind, ID: id, Name: name})
}

// Snapshot returns a copy of the tracked resources.
func (r *Registry) Snapshot() []Resource {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Resource, len(r.resources))
	copy(out, r.resources)
	return out
}

// Cleanup removes every tracked resource in reverse order
// (containers first, then volumes, then networks). It is
// best-effort: errors are logged but do not stop cleanup of
// remaining resources.
func (r *Registry) Cleanup(ctx context.Context, cli *client.Client, logger *slog.Logger) []error {
	if logger == nil {
		logger = slog.Default()
	}
	resources := r.Snapshot()
	// Reverse order.
	for i, j := 0, len(resources)-1; i < j; i, j = i+1, j-1 {
		resources[i], resources[j] = resources[j], resources[i]
	}

	var errs []error
	for _, res := range resources {
		if err := cleanupOne(ctx, cli, res); err != nil {
			logger.Warn("cleanup failed",
				slog.String("kind", string(res.Kind)),
				slog.String("id", res.ID),
				slog.String("error", err.Error()),
			)
			errs = append(errs, fmt.Errorf("%s %s: %w", res.Kind, res.ID, err))
		} else {
			logger.Info("cleaned up",
				slog.String("kind", string(res.Kind)),
				slog.String("id", res.ID),
			)
		}
	}
	return errs
}

func cleanupOne(ctx context.Context, cli *client.Client, res Resource) error {
	switch res.Kind {
	case KindContainer:
		return cli.ContainerRemove(ctx, res.ID, container.RemoveOptions{
			Force:         true,
			RemoveVolumes: true,
		})
	case KindVolume:
		return cli.VolumeRemove(ctx, res.ID, true)
	case KindNetwork:
		return cli.NetworkRemove(ctx, res.ID)
	default:
		return errors.New("unknown resource kind: " + string(res.Kind))
	}
}
