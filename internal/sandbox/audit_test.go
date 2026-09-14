package sandbox

import (
	"strings"
	"testing"
)

func TestAllPassed_Empty(t *testing.T) {
	if !AllPassed(nil) {
		t.Error("empty slice should be considered all-passed")
	}
	if !AllPassed([]AuditResult{}) {
		t.Error("empty slice should be considered all-passed")
	}
}

func TestAllPassed_AllPass(t *testing.T) {
	results := []AuditResult{
		{Name: "a", Passed: true},
		{Name: "b", Passed: true},
	}
	if !AllPassed(results) {
		t.Error("expected all-passed")
	}
}

func TestAllPassed_OneFail(t *testing.T) {
	results := []AuditResult{
		{Name: "a", Passed: true},
		{Name: "b", Passed: false},
	}
	if AllPassed(results) {
		t.Error("expected not all-passed")
	}
}

func TestSummary_AllPass(t *testing.T) {
	results := []AuditResult{
		{Name: "a", Passed: true},
		{Name: "b", Passed: true},
	}
	got := Summary(results)
	if got != "2/2 passed" {
		t.Errorf("Summary = %q, want %q", got, "2/2 passed")
	}
}

func TestSummary_SomeFail(t *testing.T) {
	results := []AuditResult{
		{Name: "alpha", Passed: true},
		{Name: "beta", Passed: false},
		{Name: "gamma", Passed: false},
		{Name: "delta", Passed: true},
	}
	got := Summary(results)
	if !strings.Contains(got, "2/4 passed") {
		t.Errorf("Summary missing count: %q", got)
	}
	if !strings.Contains(got, "beta") || !strings.Contains(got, "gamma") {
		t.Errorf("Summary missing failed names: %q", got)
	}
	if strings.Contains(got, "alpha") || strings.Contains(got, "delta") {
		t.Errorf("Summary should not list passed checks: %q", got)
	}
}

func TestAuditResult_Fields(t *testing.T) {
	r := AuditResult{Name: "x", Passed: true, Details: "ok"}
	if r.Name != "x" || !r.Passed || r.Details != "ok" {
		t.Errorf("unexpected fields: %+v", r)
	}
}

func TestNormalizeCap(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"CAP_CHOWN", "CHOWN"},
		{"CHOWN", "CHOWN"},
		{"cap_chown", "CHOWN"},
		{"Cap_Dac_Override", "DAC_OVERRIDE"},
		{"", ""},
		{"CAP_", ""},
	}
	for _, tc := range cases {
		got := normalizeCap(tc.in)
		if got != tc.want {
			t.Errorf("normalizeCap(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
