package restic

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/techdev-lab/restorelab/internal/contract"
	"github.com/techdev-lab/restorelab/internal/providers"
)

// resticSnapshot mirrors the JSON shape of `restic snapshots --json`.
// We only decode the fields we need; restic adds more over time.
type resticSnapshot struct {
	ID       string   `json:"id"`
	ShortID  string   `json:"short_id"`
	Time     string   `json:"time"`
	Hostname string   `json:"hostname"`
	Tags     []string `json:"tags"`
	Paths    []string `json:"paths"`
}

// ListSnapshots returns all snapshots in the repository.
func (p *Provider) ListSnapshots(ctx context.Context, source contract.Source) ([]providers.Snapshot, error) {
	cmd := p.baseCommand(source).WithSubcommand("snapshots", "--json")
	out, err := p.run(ctx, source, cmd, DefaultTimeout)
	if err != nil {
		return nil, fmt.Errorf("list snapshots: %w", err)
	}

	var raw []resticSnapshot
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parse snapshots JSON: %w", err)
	}

	snaps := make([]providers.Snapshot, 0, len(raw))
	for _, s := range raw {
		t, err := time.Parse(time.RFC3339, s.Time)
		if err != nil {
			return nil, fmt.Errorf("parse snapshot time %q: %w", s.Time, err)
		}
		snaps = append(snaps, providers.Snapshot{
			ID:       s.ShortID,
			Time:     t,
			Hostname: s.Hostname,
			Tags:     s.Tags,
			Paths:    s.Paths,
		})
	}
	return snaps, nil
}
