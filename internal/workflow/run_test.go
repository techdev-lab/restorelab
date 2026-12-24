package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/techdev-lab/restorelab/internal/contract"
	"github.com/techdev-lab/restorelab/internal/engines"
	"github.com/techdev-lab/restorelab/internal/report"
	"github.com/techdev-lab/restorelab/internal/sandbox"
)

func TestGenerateRunID_Unique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id := generateRunID()
		if id == "" {
			t.Fatal("generateRunID returned empty string")
		}
		if seen[id] {
			t.Fatalf("duplicate run ID: %s", id)
		}
		seen[id] = true
	}
}

func TestGenerateRunID_Length(t *testing.T) {
	id := generateRunID()
	if len(id) != 16 {
		t.Errorf("expected 16-char hex ID, got %d chars: %q", len(id), id)
	}
}

func TestParseLimits_DefaultShm(t *testing.T) {
	c := &contract.Contract{
		Limits: contract.Limits{
			Memory: "2GiB",
		},
	}
	mem, shm, err := parseLimits(c)
	if err != nil {
		t.Fatalf("parseLimits: %v", err)
	}
	wantMem := int64(2 * 1024 * 1024 * 1024)
	if mem != wantMem {
		t.Errorf("memory = %d, want %d", mem, wantMem)
	}
	wantShm := int64(512 * 1024 * 1024)
	if shm != wantShm {
		t.Errorf("shm = %d, want %d", shm, wantShm)
	}
}

func TestParseLimits_ExplicitShm(t *testing.T) {
	c := &contract.Contract{
		Limits: contract.Limits{
			Memory:  "4GiB",
			ShmSize: "1GiB",
		},
	}
	mem, shm, err := parseLimits(c)
	if err != nil {
		t.Fatalf("parseLimits: %v", err)
	}
	if mem != int64(4*1024*1024*1024) {
		t.Errorf("memory = %d, want 4GiB", mem)
	}
	if shm != int64(1*1024*1024*1024) {
		t.Errorf("shm = %d, want 1GiB", shm)
	}
}

func TestParseLimits_ShmExceedsMemory(t *testing.T) {
	c := &contract.Contract{
		Limits: contract.Limits{
			Memory:  "512MiB",
			ShmSize: "1GiB",
		},
	}
	if _, _, err := parseLimits(c); err == nil {
		t.Fatal("expected error for shm_size > memory")
	}
}

func TestParseLimits_InvalidMemory(t *testing.T) {
	c := &contract.Contract{
		Limits: contract.Limits{Memory: "abc"},
	}
	if _, _, err := parseLimits(c); err == nil {
		t.Fatal("expected error for invalid memory")
	}
}

func TestParseLimits_InvalidShm(t *testing.T) {
	c := &contract.Contract{
		Limits: contract.Limits{
			Memory:  "2GiB",
			ShmSize: "xyz",
		},
	}
	if _, _, err := parseLimits(c); err == nil {
		t.Fatal("expected error for invalid shm_size")
	}
}

func TestErrString_Nil(t *testing.T) {
	if got := errString(nil); got != "" {
		t.Errorf("errString(nil) = %q, want empty", got)
	}
}

func TestErrString_NonNil(t *testing.T) {
	_, err := contract.ParseFile("/does-not-exist")
	if err == nil {
		t.Skip("unexpected: file exists")
	}
	if got := errString(err); got == "" {
		t.Error("errString returned empty for non-nil error")
	}
}

// failingEngine returns an unexecuted check with an error. Only
// RunCheck is implemented.
type failingEngine struct{ engines.DatabaseEngine }

func (failingEngine) RunCheck(_ context.Context, _ *sandbox.Container, chk contract.Check, _ contract.Test) (engines.CheckResult, error) {
	err := errors.New("exec timed out")
	return engines.CheckResult{Name: chk.Name, Status: "NOT_RUN", Err: err}, err
}

func TestRunChecks_ErrorIsRecorded(t *testing.T) {
	rep := report.New("run", "c", "/p")
	runChecks(context.Background(), failingEngine{}, nil,
		contract.Test{Checks: []contract.Check{{Name: "slow"}}}, rep)
	rep.Finalize()
	if rep.Overall != report.StatusFail {
		t.Errorf("overall = %s, want FAIL", rep.Overall)
	}
	if len(rep.Checks) != 1 || rep.Checks[0].Status != report.StatusFail || rep.Checks[0].Error == "" {
		t.Errorf("checks = %+v, want one FAIL with an error", rep.Checks)
	}
	if !strings.Contains(rep.FailureReason, "slow") || !strings.Contains(rep.FailureReason, "exec timed out") {
		t.Errorf("failure reason = %q", rep.FailureReason)
	}
}

func TestRunChecks_UnexecutedFailsDespiteOnFailWarn(t *testing.T) {
	n := 10
	for name, expect := range map[string]contract.CheckExpect{
		"less_than":  {LessThan: &n},
		"min_length": {MinLength: &n},
	} {
		rep := report.New("run", "c", "/p")
		runChecks(context.Background(), failingEngine{}, nil,
			contract.Test{Checks: []contract.Check{{Name: name, Expect: expect, OnFail: "warn"}}}, rep)
		rep.Finalize()
		if rep.Overall != report.StatusFail || len(rep.Checks) != 1 || rep.Checks[0].Status != report.StatusFail {
			t.Errorf("%s: overall = %s checks = %+v, want FAIL", name, rep.Overall, rep.Checks)
		}
	}
}
