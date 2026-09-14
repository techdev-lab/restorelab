package postgres

import (
	"testing"

	"github.com/techdev-lab/restorelab/internal/contract"
	"github.com/techdev-lab/restorelab/internal/engines"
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
