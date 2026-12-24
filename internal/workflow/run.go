// Package workflow orchestrates a single recovery drill end-to-end:
// preflight checks, Restic restore, sandbox creation, PostgreSQL
// restore, SQL validation, reporting, and cleanup.
//
// The workflow never returns a raw error to the caller. All
// outcomes — including failures — are captured in the returned
// *report.Report so it can always be serialized.
package workflow

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/docker/docker/client"

	"github.com/techdev-lab/restorelab/internal/contract"
	"github.com/techdev-lab/restorelab/internal/engines"
	"github.com/techdev-lab/restorelab/internal/engines/postgres"
	"github.com/techdev-lab/restorelab/internal/preflight"
	"github.com/techdev-lab/restorelab/internal/providers/restic"
	"github.com/techdev-lab/restorelab/internal/report"
	"github.com/techdev-lab/restorelab/internal/sandbox"
)

// allStages is the canonical ordered list of stages the workflow
// can record. When the workflow returns early (any failure), any
// stage that never ran is marked NOT_RUN in the final report so
// operators can see exactly which stages were attempted.
var allStages = []string{
	"preflight",
	"temp-dir",
	"restic-metadata",
	"restic-restore",
	"enforce-artifact-size",
	"inspect-archive",
	"sandbox-network",
	"sandbox-volume",
	"sandbox-container",
	"sandbox-start",
	"container-isolation",
	"postgres-ready",
	"pg-restore",
}

// Runner executes a single recovery drill.
type Runner struct {
	CLI      *client.Client
	TempRoot string // optional, defaults to os.TempDir()
	Logger   *slog.Logger
}

// New returns a Runner bound to the given Docker client.
func New(cli *client.Client) *Runner {
	return &Runner{
		CLI:    cli,
		Logger: slog.Default(),
	}
}

// generateRunID returns a short hex identifier for one run. It is
// used in resource names (networks, volumes, containers) and in
// the report itself.
func generateRunID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failure is fatal for uniqueness, but we can
		// fall back to a timestamp-based ID.
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// parseLimits extracts memory and shm sizes from the contract.
// It applies a default shm of 512 MiB when the contract omits it.
func parseLimits(c *contract.Contract) (memory, shm int64, err error) {
	mem, err := contract.ParseByteSize(c.Limits.Memory)
	if err != nil {
		return 0, 0, fmt.Errorf("parse memory: %w", err)
	}
	memory = int64(mem)

	if c.Limits.ShmSize == "" {
		shm = 512 * 1024 * 1024
	} else {
		s, err := contract.ParseByteSize(c.Limits.ShmSize)
		if err != nil {
			return 0, 0, fmt.Errorf("parse shm_size: %w", err)
		}
		shm = int64(s)
	}

	if shm > memory {
		return 0, 0, fmt.Errorf("shm_size (%d) exceeds memory (%d)", shm, memory)
	}
	return memory, shm, nil
}

// errString returns e.Error() or "" if e is nil.
func errString(e error) string {
	if e == nil {
		return ""
	}
	return e.Error()
}

// Run executes a complete recovery drill and returns a populated
// report. The report is always non-nil; errors are recorded in
// the report's stages and FailureReason field.
func (r *Runner) Run(ctx context.Context, c *contract.Contract, contractPath string) (rep *report.Report) {
	if c == nil {
		panic("workflow.Run: contract is nil")
	}
	logger := r.Logger
	if logger == nil {
		logger = slog.Default()
	}

	runID := generateRunID()
	rep = report.New(runID, c.Name, contractPath)
	rep.ScopeNotes = report.DefaultScopeNotes()

	// Drill-wide timeout: limits.timeout from the contract bounds
	// the entire restore + validation sequence. The root context
	// in main.go only guards against a runaway process; this is
	// the operator-configured budget for one drill. A cancelled
	// context surfaces as a failure on whichever stage was in
	// progress, and the deferred cleanup still runs with a fresh
	// background context.
	drillCtx := ctx
	if d, err := contract.ParseDuration(c.Limits.Timeout); err == nil && d > 0 {
		var cancel context.CancelFunc
		drillCtx, cancel = context.WithTimeout(ctx, d)
		defer cancel()
	}

	// Extract image digest from the contract's image reference
	// for the report (the validator already requires @sha256:).
	if idx := strings.Index(c.Test.Image, "@"); idx >= 0 {
		rep.ImageDigest = c.Test.Image[idx+1:]
	}

	// Cleanup: temp dir + Docker resources. Runs on every exit path.
	reg := sandbox.NewRegistry()
	var workDir string
	defer func() {
		if workDir != "" {
			if err := os.RemoveAll(workDir); err != nil {
				logger.Warn("temp dir cleanup failed",
					slog.String("path", workDir),
					slog.String("error", err.Error()))
			}
		}
		errs := reg.Cleanup(context.Background(), r.CLI, logger)
		if len(errs) == 0 {
			rep.CleanupStatus = report.StatusPass
		} else {
			rep.CleanupStatus = report.StatusWarning
		}
		// Mark every stage that never ran as NOT_RUN so the report
		// is explicit about what was skipped vs what was attempted.
		rep.FillNotRun(allStages)
		rep.Finalize()
	}()

	// === Preflight ===
	start := time.Now()
	checker := preflight.New(c)
	results := checker.RunAll(drillCtx)
	if preflight.HasFailures(results) {
		rep.AddStage(report.Stage{
			Name:       "preflight",
			Status:     report.StatusFail,
			Error:      "one or more preflight checks failed",
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "preflight checks failed"
		return rep
	}
	rep.AddStage(report.Stage{
		Name:       "preflight",
		Status:     report.StatusPass,
		DurationMS: time.Since(start).Milliseconds(),
	})

	// === Temp directory ===
	start = time.Now()
	tempRoot := r.TempRoot
	if tempRoot == "" {
		tempRoot = os.TempDir()
	}
	var err error
	workDir, err = os.MkdirTemp(tempRoot, "restorelab-"+runID+"-")
	if err != nil {
		rep.AddStage(report.Stage{
			Name:       "temp-dir",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "create temp dir: " + err.Error()
		return rep
	}
	rep.AddStage(report.Stage{
		Name:       "temp-dir",
		Status:     report.StatusPass,
		Message:    workDir,
		DurationMS: time.Since(start).Milliseconds(),
	})

	// === Restic provider ===
	provider := restic.NewProvider()

	// === Metadata (best effort) ===
	start = time.Now()
	if meta, err := provider.GetSnapshotMetadata(drillCtx, c.Source); err != nil {
		rep.AddStage(report.Stage{
			Name:       "restic-metadata",
			Status:     report.StatusWarning,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
	} else {
		rep.ResticVersion = meta.ResticVersion
		rep.ArtifactSize = meta.TotalSize
		st := report.StatusPass
		msg := fmt.Sprintf("size=%d bytes, files=%d", meta.TotalSize, meta.FileCount)
		if !meta.HasSummary {
			st = report.StatusWarning
			msg = "no size summary available (restic < 0.17.0)"
		}
		rep.AddStage(report.Stage{
			Name:       "restic-metadata",
			Status:     st,
			Message:    msg,
			DurationMS: time.Since(start).Milliseconds(),
		})
	}

	// === Restic restore ===
	start = time.Now()
	restoreDir := filepath.Join(workDir, "artifact")
	artifactPath, err := provider.RestoreArtifact(drillCtx, c.Source, restoreDir)
	if err != nil {
		rep.AddStage(report.Stage{
			Name:       "restic-restore",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "restic restore: " + err.Error()
		return rep
	}
	rep.AddStage(report.Stage{
		Name:       "restic-restore",
		Status:     report.StatusPass,
		Message:    artifactPath,
		DurationMS: time.Since(start).Milliseconds(),
	})

	// === Enforce artifact size limit ===
	//
	// limits.max_artifact_size was previously syntax-validated by
	// c.Validate() but never actually enforced against anything.
	// We check the ACTUAL restored artifact file (os.Stat), not the
	// restic-metadata snapshot total, because RestoreArtifact only
	// restores the single file named by the contract's source.path
	// (via `restic restore --include`) — the snapshot total can
	// legitimately include other files never restored here.
	start = time.Now()
	maxArtifactSize, err := contract.ParseByteSize(c.Limits.MaxArtifactSize)
	if err != nil {
		rep.AddStage(report.Stage{
			Name:       "enforce-artifact-size",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "parse limits.max_artifact_size: " + err.Error()
		return rep
	}
	// Lstat, not Stat: defense-in-depth alongside restic.RestoreArtifact's
	// own Lstat+IsRegular check (finding #7). artifactPath was already
	// validated as a genuine regular file, not a symlink, before this
	// stage runs — Lstat here means a future regression upstream still
	// can't get a symlink's target size reported instead of rejected.
	info, err := os.Lstat(artifactPath)
	if err != nil {
		rep.AddStage(report.Stage{
			Name:       "enforce-artifact-size",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "stat restored artifact: " + err.Error()
		return rep
	}
	actualSize := contract.ByteSize(info.Size())
	if actualSize > maxArtifactSize {
		errMsg := fmt.Sprintf("restored artifact is %d bytes, exceeds limits.max_artifact_size (%d bytes)", actualSize, maxArtifactSize)
		rep.AddStage(report.Stage{
			Name:       "enforce-artifact-size",
			Status:     report.StatusFail,
			Error:      errMsg,
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = errMsg
		return rep
	}
	rep.AddStage(report.Stage{
		Name:       "enforce-artifact-size",
		Status:     report.StatusPass,
		Message:    fmt.Sprintf("%d bytes (limit %d bytes)", actualSize, maxArtifactSize),
		DurationMS: time.Since(start).Milliseconds(),
	})

	// === Inspect archive (fail fast) ===
	//
	// Per Design Document v2.0.0 step 12, we verify the archive is
	// structurally readable before allocating network, volume, and
	// the full PostgreSQL sandbox. The inspection runs in a one-shot
	// container built from the same pinned image, with no network,
	// no volume, and a read-only bind mount of the artifact.
	start = time.Now()
	if err := sandbox.InspectArchive(drillCtx, r.CLI, sandbox.InspectConfig{
		Image:        c.Test.Image,
		RunID:        runID,
		ArtifactPath: artifactPath,
	}); err != nil {
		rep.AddStage(report.Stage{
			Name:       "inspect-archive",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "inspect archive: " + err.Error()
		return rep
	}
	rep.AddStage(report.Stage{
		Name:       "inspect-archive",
		Status:     report.StatusPass,
		DurationMS: time.Since(start).Milliseconds(),
	})

	// === Limits ===
	memory, shm, err := parseLimits(c)
	if err != nil {
		rep.AddStage(report.Stage{
			Name:   "parse-limits",
			Status: report.StatusFail,
			Error:  err.Error(),
		})
		rep.FailureReason = "parse limits: " + err.Error()
		return rep
	}

	// === Password ===
	password := os.Getenv(c.Test.PasswordEnv)
	if password == "" {
		rep.AddStage(report.Stage{
			Name:   "read-password",
			Status: report.StatusFail,
			Error:  "environment variable not set: " + c.Test.PasswordEnv,
		})
		rep.FailureReason = "read password"
		return rep
	}

	// === Network ===
	start = time.Now()
	netID, err := sandbox.CreateInternalNetwork(drillCtx, r.CLI, runID)
	if err != nil {
		rep.AddStage(report.Stage{
			Name:       "sandbox-network",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "create network: " + err.Error()
		return rep
	}
	reg.Add(sandbox.KindNetwork, netID, "")
	rep.AddStage(report.Stage{
		Name:       "sandbox-network",
		Status:     report.StatusPass,
		Message:    netID,
		DurationMS: time.Since(start).Milliseconds(),
	})

	// === Volume ===
	start = time.Now()
	volName, err := sandbox.CreatePGDataVolume(drillCtx, r.CLI, runID)
	if err != nil {
		rep.AddStage(report.Stage{
			Name:       "sandbox-volume",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "create volume: " + err.Error()
		return rep
	}
	reg.Add(sandbox.KindVolume, volName, volName)
	rep.AddStage(report.Stage{
		Name:       "sandbox-volume",
		Status:     report.StatusPass,
		Message:    volName,
		DurationMS: time.Since(start).Milliseconds(),
	})

	// === Container ===
	start = time.Now()
	cfg := sandbox.ContainerConfig{
		Image:        c.Test.Image,
		RunID:        runID,
		NetworkName:  sandbox.NetworkNamePrefix + runID,
		PGDataVolume: volName,
		ArtifactPath: artifactPath,
		Database:     c.Test.Database,
		Username:     c.Test.Username,
		Password:     password,
		ShmSize:      shm,
		Memory:       memory,
		PidsLimit:    int64(c.Limits.Pids),
	}
	ctr, err := sandbox.CreatePostgresContainer(drillCtx, r.CLI, cfg)
	if err != nil {
		rep.AddStage(report.Stage{
			Name:       "sandbox-container",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "create container: " + err.Error()
		return rep
	}
	reg.Add(sandbox.KindContainer, ctr.ID, ctr.Name)
	rep.AddStage(report.Stage{
		Name:       "sandbox-container",
		Status:     report.StatusPass,
		Message:    ctr.Name,
		DurationMS: time.Since(start).Milliseconds(),
	})

	// === Start container ===
	start = time.Now()
	if err := sandbox.StartContainer(drillCtx, r.CLI, ctr); err != nil {
		rep.AddStage(report.Stage{
			Name:       "sandbox-start",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "start container: " + err.Error()
		return rep
	}
	rep.AddStage(report.Stage{
		Name:       "sandbox-start",
		Status:     report.StatusPass,
		DurationMS: time.Since(start).Milliseconds(),
	})

	// === Isolation audit ===
	// Verify via the Docker Engine API that the container is
	// actually configured as intended: no published ports, one
	// internal network, no Docker socket, readonly rootfs, no
	// privileged mode, no-new-privileges, minimal capabilities,
	// and resource limits set.
	start = time.Now()
	auditResults, err := sandbox.AuditContainer(drillCtx, r.CLI, ctr.ID, cfg.NetworkName)
	if err != nil {
		rep.AddStage(report.Stage{
			Name:       "container-isolation",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "isolation audit: " + err.Error()
		return rep
	}
	auditSummary := sandbox.Summary(auditResults)
	if !sandbox.AllPassed(auditResults) {
		rep.AddStage(report.Stage{
			Name:       "container-isolation",
			Status:     report.StatusFail,
			Error:      auditSummary,
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "isolation audit failed: " + auditSummary
		return rep
	}
	rep.AddStage(report.Stage{
		Name:       "container-isolation",
		Status:     report.StatusPass,
		Message:    auditSummary,
		DurationMS: time.Since(start).Milliseconds(),
	})

	// === Engine ===
	engine := postgres.NewEngine(r.CLI)

	// === Readiness ===
	start = time.Now()
	if err := engine.WaitUntilReady(drillCtx, ctr, c.Test.Username, c.Test.Database); err != nil {
		rep.AddStage(report.Stage{
			Name:       "postgres-ready",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "postgres not ready: " + err.Error()
		return rep
	}
	rep.AddStage(report.Stage{
		Name:       "postgres-ready",
		Status:     report.StatusPass,
		DurationMS: time.Since(start).Milliseconds(),
	})

	// Query server_version for the report (best effort; failure is
	// non-fatal, the report just leaves the field empty).
	if res, err := postgres.ExecInContainer(drillCtx, r.CLI, ctr.ID,
		[]string{"psql", "-U", c.Test.Username, "-d", c.Test.Database,
			"-tA", "-c", "SHOW server_version"},
		10*time.Second); err == nil && res.ExitCode == 0 {
		rep.PostgresVersion = strings.TrimSpace(res.Stdout)
	}

	// === pg_restore ===
	start = time.Now()
	if err := engine.Restore(drillCtx, ctr, ctr.ArtifactPathInContainer, c.Test); err != nil {
		rep.AddStage(report.Stage{
			Name:       "pg-restore",
			Status:     report.StatusFail,
			Error:      err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		})
		rep.FailureReason = "pg_restore: " + err.Error()
		return rep
	}
	rep.AddStage(report.Stage{
		Name:       "pg-restore",
		Status:     report.StatusPass,
		DurationMS: time.Since(start).Milliseconds(),
	})

	// === SQL checks ===
	runChecks(drillCtx, engine, ctr, c.Test, rep)

	return rep
}

// runChecks runs every check in the contract and records it. A
// check that returns an error never executed, so it is a FAIL,
// whatever its on_fail setting.
func runChecks(ctx context.Context, engine engines.DatabaseEngine, ctr *sandbox.Container, test contract.Test, rep *report.Report) {
	for _, chk := range test.Checks {
		start := time.Now()
		res, err := engine.RunCheck(ctx, ctr, chk, test)
		if err != nil {
			res.Status, res.Err = string(report.StatusFail), err
			if rep.FailureReason == "" {
				rep.FailureReason = "check " + chk.Name + ": " + err.Error()
			}
		}
		rep.AddCheck(report.Check{
			Name:       res.Name,
			Status:     report.Status(res.Status),
			Expected:   res.Expected,
			Actual:     res.Actual,
			Error:      errString(res.Err),
			DurationMS: time.Since(start).Milliseconds(),
		})
	}
}
