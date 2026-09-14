package restic

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/techdev-lab/restorelab/internal/contract"
	"github.com/techdev-lab/restorelab/internal/providers"
)

// resticStats mirrors `restic stats --json` output.
//
// Restic >= 0.17.0 emits a "total_size" and "total_file_count"
// for the "restore-size" mode. Older versions omit them.
type resticStats struct {
	TotalSize      int64 `json:"total_size"`
	TotalFileCount int   `json:"total_file_count"`
	SnapshotsCount int   `json:"snapshots_count"`
}

// resticVersionRe matches the first line of `restic version`.
var resticVersionRe = regexp.MustCompile(`restic\s+(\d+\.\d+\.\d+)`)

// GetSnapshotMetadata returns size and file-count information for
// the snapshot referenced by the contract.
//
// If restic is older than 0.17.0, HasSummary is false and
// TotalSize/FileCount are zero.
func (p *Provider) GetSnapshotMetadata(ctx context.Context, source contract.Source) (*providers.SnapshotMetadata, error) {
	versionOut, err := p.run(ctx, source,
		p.baseCommand(source).WithSubcommand("version"),
		DefaultTimeout)
	if err != nil {
		return nil, fmt.Errorf("restic version: %w", err)
	}
	m := resticVersionRe.FindStringSubmatch(string(versionOut))
	version := "unknown"
	if m != nil {
		version = m[1]
	}

	target := source.Snapshot
	if target == "" {
		target = "latest"
	}

	cmd := p.baseCommand(source).WithSubcommand("stats",
		"--json",
		"--mode", "restore-size",
		target,
	)
	out, err := p.run(ctx, source, cmd, DefaultTimeout)
	if err != nil {
		return nil, fmt.Errorf("restic stats: %w", err)
	}

	var stats resticStats
	if err := json.Unmarshal(out, &stats); err != nil {
		return nil, fmt.Errorf("parse stats JSON: %w", err)
	}

	hasSummary := stats.TotalSize > 0

	meta := &providers.SnapshotMetadata{
		SnapshotID:    target,
		ResticVersion: version,
		TotalSize:     stats.TotalSize,
		FileCount:     stats.TotalFileCount,
		HasSummary:    hasSummary,
	}
	return meta, nil
}
