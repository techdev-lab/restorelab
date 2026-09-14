// Package providers defines the BackupProvider interface that all
// backup backends must implement.
package providers

import (
	"context"
	"time"

	"github.com/techdev-lab/restorelab/internal/contract"
)

// Snapshot represents a single point-in-time backup snapshot.
type Snapshot struct {
	ID       string
	Time     time.Time
	Hostname string
	Tags     []string
	Paths    []string
}

// SnapshotMetadata describes the contents of a snapshot.
type SnapshotMetadata struct {
	SnapshotID    string
	ResticVersion string
	TotalSize     int64
	FileCount     int
	HasSummary    bool
}

// BackupProvider is implemented by every supported backup backend.
type BackupProvider interface {
	// Name returns the provider identifier (e.g. "restic").
	Name() string

	// Validate checks that the provider can access the backup
	// repository described by the contract. It does not restore
	// anything.
	Validate(ctx context.Context, source contract.Source) error

	// ListSnapshots returns the available snapshots in the repository.
	ListSnapshots(ctx context.Context, source contract.Source) ([]Snapshot, error)

	// GetSnapshotMetadata returns size and file-count information
	// for a specific snapshot. Not all providers support this.
	GetSnapshotMetadata(ctx context.Context, source contract.Source) (*SnapshotMetadata, error)

	// RestoreArtifact restores the artifact referenced by the
	// contract into the given destination directory. It returns
	// the absolute path to the restored file.
	RestoreArtifact(ctx context.Context, source contract.Source, destination string) (string, error)
}
