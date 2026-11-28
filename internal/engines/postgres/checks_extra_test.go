package postgres

import (
	"strings"
	"testing"

	"github.com/techdev-lab/restorelab/internal/contract"
	"github.com/techdev-lab/restorelab/internal/engines"
)


func TestEvaluateLessThan(t *testing.T) {
	cases := []struct {
		name    string
		thr     int
		actual  string
		want    string
		wantErr bool
	}{
		{"below", 10, "3", "PASS", false},
		{"equal is fail", 10, "10", "FAIL", true},
		{"above", 10, "11", "FAIL", true},
		{"non-integer", 10, "abc", "FAIL", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := evaluateLessThan(engines.CheckResult{}, tc.thr, tc.actual)
			if r.Status != tc.want {
				t.Errorf("status = %s, want %s", r.Status, tc.want)
			}
			if (r.Err != nil) != tc.wantErr {
				t.Errorf("err = %v, wantErr = %v", r.Err, tc.wantErr)
			}
			if !strings.HasPrefix(r.Expected, "< ") {
				t.Errorf("expected label %q, want prefix \"< \"", r.Expected)
			}
		})
	}
}

func TestEvaluateMinLength(t *testing.T) {
	cases := []struct {
		name   string
		minLen int
		actual string
		want   string
	}{
		{"long enough", 5, "hello world", "PASS"},
		{"exact", 5, "hello", "PASS"},
		{"too short", 5, "hey", "FAIL"},
		{"zero min always passes", 0, "", "PASS"},
		{"negative min fails", -1, "anything", "FAIL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := evaluateMinLength(engines.CheckResult{}, tc.minLen, tc.actual)
			if r.Status != tc.want {
				t.Errorf("status = %s, want %s", r.Status, tc.want)
			}
		})
	}
}

func TestApplyOnFail(t *testing.T) {
	failed := engines.CheckResult{Status: "FAIL", Err: errDummy{}}

	if got := applyOnFail(failed, contract.Check{OnFail: "warn"}); got.Status != "WARNING" {
		t.Errorf("on_fail=warn: status = %s, want WARNING", got.Status)
	}
	if got := applyOnFail(failed, contract.Check{OnFail: "fail"}); got.Status != "FAIL" {
		t.Errorf("on_fail=fail: status = %s, want FAIL", got.Status)
	}
	if got := applyOnFail(failed, contract.Check{}); got.Status != "FAIL" {
		t.Errorf("on_fail unset: status = %s, want FAIL", got.Status)
	}

	passed := engines.CheckResult{Status: "PASS"}
	if got := applyOnFail(passed, contract.Check{OnFail: "warn"}); got.Status != "PASS" {
		t.Errorf("passing check must stay PASS, got %s", got.Status)
	}
}

type errDummy struct{}

func (errDummy) Error() string { return "dummy" }
