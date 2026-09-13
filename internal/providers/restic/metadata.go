package restic

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/techdev/restorelab/internal/contract"
	"github.com/techdev/restorelab/internal/providers"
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

// parseResticVersion extracts the semver from a `restic version`
// line. Useful for tests.
func parseResticVersion(line string) string {
	m := resticVersionRe.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	return m[1]
}

// compareVersions returns -1, 0, or 1 comparing a to b as semver.
// It is deliberately simple: it does not handle pre-release tags.
func compareVersions(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		var va, vb int
		if i < len(pa) {
			fmt.Sscanf(pa[i], "%d", &va)
		}
		if i < len(pb) {
			fmt.Sscanf(pb[i], "%d", &vb)
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}
