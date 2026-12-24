package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/techdev-lab/restorelab/internal/contract"
	"github.com/techdev-lab/restorelab/internal/engines"
	"github.com/techdev-lab/restorelab/internal/report"
	"github.com/techdev-lab/restorelab/internal/sandbox"
)

func TestBuildPSQLArgs(t *testing.T) {
	opts := contract.Test{Username: "restore_test", Database: "recovery_test"}
	got := buildPSQLArgs(opts, "SELECT 1")
	want := []string{"psql", "-U", "restore_test", "-d", "recovery_test", "-tA", "-c", "SELECT 1"}
	if len(got) != len(want) {
		t.Fatalf("length: got %d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("position %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestEvaluateValue_Pass(t *testing.T) {
	r := engines.CheckResult{Name: "x", Status: "NOT_RUN"}
	got := evaluateValue(r, 1, "1")
	if got.Status != "PASS" {
		t.Errorf("expected PASS, got %s (err=%v)", got.Status, got.Err)
	}
	if got.Expected != "1" {
		t.Errorf("expected '1', got %q", got.Expected)
	}
}

func TestEvaluateValue_Fail(t *testing.T) {
	r := engines.CheckResult{Name: "x", Status: "NOT_RUN"}
	got := evaluateValue(r, 1, "2")
	if got.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s", got.Status)
	}
	if got.Err == nil {
		t.Errorf("expected error, got nil")
	}
}

func TestEvaluateValue_String(t *testing.T) {
	r := engines.CheckResult{Name: "x", Status: "NOT_RUN"}
	got := evaluateValue(r, "hello", "hello")
	if got.Status != "PASS" {
		t.Errorf("expected PASS, got %s", got.Status)
	}
}

func TestEvaluateGreaterThan_Pass(t *testing.T) {
	r := engines.CheckResult{Name: "x", Status: "NOT_RUN"}
	got := evaluateGreaterThan(r, 5, "10")
	if got.Status != "PASS" {
		t.Errorf("expected PASS, got %s (err=%v)", got.Status, got.Err)
	}
	if got.Expected != "> 5" {
		t.Errorf("expected '> 5', got %q", got.Expected)
	}
}

func TestEvaluateGreaterThan_Fail(t *testing.T) {
	r := engines.CheckResult{Name: "x", Status: "NOT_RUN"}
	got := evaluateGreaterThan(r, 10, "5")
	if got.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s", got.Status)
	}
}

func TestEvaluateGreaterThan_NotInteger(t *testing.T) {
	r := engines.CheckResult{Name: "x", Status: "NOT_RUN"}
	got := evaluateGreaterThan(r, 5, "abc")
	if got.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s", got.Status)
	}
	if got.Err == nil {
		t.Errorf("expected error, got nil")
	}
}

func TestEvaluateGreaterThan_EqualBoundary(t *testing.T) {
	r := engines.CheckResult{Name: "x", Status: "NOT_RUN"}
	got := evaluateGreaterThan(r, 5, "5")
	if got.Status != "FAIL" {
		t.Errorf("expected FAIL for equal boundary, got %s", got.Status)
	}
}

// assertExecFailureFailsDrill runs one check against an exec that
// returns execErr and expects the check and the drill to FAIL.
func assertExecFailureFailsDrill(t *testing.T, execErr error) {
	t.Helper()
	fake := func(context.Context, string, []string, time.Duration) (*ExecResult, error) {
		return nil, execErr
	}
	chk := contract.Check{Name: "c", Type: "sql", Query: "SELECT 1", Expect: contract.CheckExpect{Value: 1}}
	res, err := runCheck(context.Background(), fake, &sandbox.Container{ID: "x"}, chk, contract.Test{})
	if !errors.Is(err, execErr) {
		t.Fatalf("error = %v, want %v", err, execErr)
	}
	if res.Status != "FAIL" || res.Err == nil || !strings.Contains(res.Err.Error(), execErr.Error()) {
		t.Errorf("status = %s err = %v, want FAIL with the exec error", res.Status, res.Err)
	}
	rep := report.New("run", "c", "/p")
	rep.AddCheck(report.Check{Name: res.Name, Status: report.Status(res.Status)})
	rep.Finalize()
	if rep.Overall != report.StatusFail {
		t.Errorf("overall = %s, want FAIL", rep.Overall)
	}
}

func TestRunCheck_Timeout(t *testing.T) {
	assertExecFailureFailsDrill(t, errors.New("exec timed out after 30s"))
}

func TestRunCheck_ExecError(t *testing.T) {
	assertExecFailureFailsDrill(t, errors.New(`exec: "psql": executable file not found in $PATH`))
}

func TestRunCheck_UnsupportedTypeFails(t *testing.T) {
	res, err := runCheck(context.Background(), nil, &sandbox.Container{ID: "x"},
		contract.Check{Name: "c", Type: "http"}, contract.Test{})
	if err != nil || res.Status != "FAIL" {
		t.Errorf("status = %s err = %v, want FAIL and nil", res.Status, err)
	}
}
