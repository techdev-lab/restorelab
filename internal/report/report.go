// Package report defines the structure and rendering of RestoreLab
// recovery drill reports.
//
// A Report is populated by the workflow orchestrator and can be
// serialized to JSON or HTML. It intentionally avoids scores like
// "85/100" — only categorical outcomes (PASS/FAIL/WARNING/...)
// which are honest about what was and was not tested.
package report

import (
	"time"
)

// CurrentVersion is the report schema version. 1.1 adds
// duration_ms to check results; all pre-existing fields are
// unchanged, so older consumers can still parse new reports.
const CurrentVersion = "1.1"

// Status is the categorical outcome of a stage or check.
type Status string

const (
	StatusPass    Status = "PASS"
	StatusFail    Status = "FAIL"
	StatusWarning Status = "WARNING"
	StatusNotRun  Status = "NOT_RUN"
	StatusSkipped Status = "SKIPPED"
)

// Stage is one step of the recovery drill.
type Stage struct {
	Name       string `json:"name"`
	Status     Status `json:"status"`
	Message    string `json:"message,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

// Check is one SQL validation result.
type Check struct {
	Name       string `json:"name"`
	Status     Status `json:"status"`
	Expected   string `json:"expected,omitempty"`
	Actual     string `json:"actual,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

// Report is the complete outcome of a single recovery drill.
type Report struct {
	// Identity
	Version      string    `json:"version"`
	RunID        string    `json:"run_id"`
	ContractName string    `json:"contract_name"`
	ContractPath string    `json:"contract_path"`
	StartedAt    time.Time `json:"started_at"`
	CompletedAt  time.Time `json:"completed_at"`
	DurationMS   int64     `json:"duration_ms"`

	// Environment facts
	ResticVersion   string `json:"restic_version,omitempty"`
	PostgresVersion string `json:"postgres_version,omitempty"`
	ImageDigest     string `json:"image_digest,omitempty"`
	ArtifactSize    int64  `json:"artifact_size,omitempty"`

	// Results
	Stages        []Stage `json:"stages"`
	Checks        []Check `json:"checks,omitempty"`
	Overall       Status  `json:"overall"`
	FailureReason string  `json:"failure_reason,omitempty"`
	CleanupStatus Status  `json:"cleanup_status"`

	// Scope: explicitly records what was and was not tested.
	ScopeNotes []string `json:"scope_notes,omitempty"`
}

// New creates a Report with identity fields set and status values
// initialized to NOT_RUN.
func New(runID, contractName, contractPath string) *Report {
	return &Report{
		Version:       CurrentVersion,
		RunID:         runID,
		ContractName:  contractName,
		ContractPath:  contractPath,
		StartedAt:     time.Now().UTC(),
		Overall:       StatusNotRun,
		CleanupStatus: StatusNotRun,
	}
}

// AddStage appends a completed stage to the report.
func (r *Report) AddStage(s Stage) {
	r.Stages = append(r.Stages, s)
}

// AddCheck appends a check result to the report.
func (r *Report) AddCheck(c Check) {
	r.Checks = append(r.Checks, c)
}

// Finalize sets CompletedAt, DurationMS, and computes Overall.
// It must be called exactly once before serializing the report.
func (r *Report) Finalize() {
	r.CompletedAt = time.Now().UTC()
	r.DurationMS = r.CompletedAt.Sub(r.StartedAt).Milliseconds()
	r.Overall = r.computeOverall()
}

// computeOverall determines the overall status from all stages
// and checks. A single FAIL dominates; otherwise a single WARNING
// downgrades the result. It fails closed: a check that did not run,
// or a report with no executed check, is a FAIL.
func (r *Report) computeOverall() Status {
	hasFail := false
	hasWarn := false

	for _, s := range r.Stages {
		switch s.Status {
		case StatusFail:
			hasFail = true
		case StatusWarning:
			hasWarn = true
		}
	}
	executed := 0
	for _, c := range r.Checks {
		switch c.Status {
		case StatusPass:
			executed++
		case StatusFail:
			executed++
			hasFail = true
		case StatusWarning:
			executed++
			hasWarn = true
		default:
			// NOT_RUN, SKIPPED or unknown: the check did not execute.
			hasFail = true
		}
	}

	if hasFail || executed == 0 {
		return StatusFail
	}
	if hasWarn {
		return StatusWarning
	}
	return StatusPass
}

// FillNotRun marks every stage in canonical that does not already
// appear in r.Stages as StatusNotRun, preserving the canonical
// order at the end of the stage list. This is called by the
// workflow before Finalize so that early-return paths still
// produce a report that shows every stage.
func (r *Report) FillNotRun(canonical []string) {
	seen := make(map[string]bool, len(r.Stages))
	for _, s := range r.Stages {
		seen[s.Name] = true
	}
	for _, name := range canonical {
		if seen[name] {
			continue
		}
		r.Stages = append(r.Stages, Stage{
			Name:   name,
			Status: StatusNotRun,
		})
	}
}

// DefaultScopeNotes returns the standard scope limitations for
// the v0.1.1 release. These strings are deliberately factual and
// contain no unverified statistics.
func DefaultScopeNotes() []string {
	return []string{
		"PostgreSQL archive restoration was tested.",
		"Full application startup was NOT tested.",
		"Production permissions were NOT tested.",
		"Proxmox/VM recovery was NOT tested.",
		"Cross-version PostgreSQL compatibility was NOT verified.",
		"Untrusted archives are always treated as hostile input.",
	}
}
