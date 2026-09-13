package restic

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseSnapshotsJSON(t *testing.T) {
	// This mirrors actual `restic snapshots --json` output.
	raw := `[
		{
			"id": "abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890",
			"short_id": "abcdef12",
			"time": "2026-09-13T18:00:00Z",
			"hostname": "db01",
			"tags": ["daily"],
			"paths": ["/var/lib/postgresql"]
		},
		{
			"id": "1111111111111111111111111111111111111111111111111111111111111111",
			"short_id": "11111111",
			"time": "2026-09-12T18:00:00Z",
			"hostname": "db01",
			"tags": [],
			"paths": ["/var/lib/postgresql"]
		}
	]`
	var snaps []resticSnapshot
	if err := json.Unmarshal([]byte(raw), &snaps); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(snaps) != 2 {
		t.Fatalf("expected 2 snapshots, got %d", len(snaps))
	}
	if snaps[0].ShortID != "abcdef12" {
		t.Errorf("ShortID = %q, want abcdef12", snaps[0].ShortID)
	}
	if snaps[0].Hostname != "db01" {
		t.Errorf("Hostname = %q, want db01", snaps[0].Hostname)
	}
}

func TestParseSnapshotTime(t *testing.T) {
	s := "2026-09-13T18:00:00Z"
	parsed, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Year() != 2026 || parsed.Month() != 9 || parsed.Day() != 13 {
		t.Errorf("wrong time parsed: %v", parsed)
	}
}
