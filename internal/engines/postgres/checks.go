package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/techdev-lab/restorelab/internal/contract"
	"github.com/techdev-lab/restorelab/internal/engines"
	"github.com/techdev-lab/restorelab/internal/sandbox"
)

// CheckTimeout bounds a single SQL check.
const CheckTimeout = 30 * time.Second

// execFunc runs a command in a container. It is the seam that lets
// tests exercise runCheck without a Docker daemon.
type execFunc func(ctx context.Context, containerID string, cmd []string, timeout time.Duration) (*ExecResult, error)

// runCheck executes a single SQL check inside the container and
// compares the result with the expectation in the contract.
//
// psql is invoked with -tA (tuples only, unaligned) so the output
// is a single clean value that can be compared directly.
func runCheck(ctx context.Context, execInContainer execFunc, c *sandbox.Container, chk contract.Check, opts contract.Test) (engines.CheckResult, error) {
	result := engines.CheckResult{
		Name:   chk.Name,
		Status: "NOT_RUN",
	}

	if c == nil || c.ID == "" {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("container handle is empty")
		return result, result.Err
	}
	if chk.Type != "sql" {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("unsupported check type: %s", chk.Type)
		return result, nil
	}
	if chk.Query == "" {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("check query is empty")
		return result, nil
	}

	cmd := buildPSQLArgs(opts, chk.Query)
	res, err := execInContainer(ctx, c.ID, cmd, CheckTimeout)
	if err != nil {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("exec psql: %w", err)
		return result, result.Err
	}
	if res.ExitCode != 0 {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("psql failed (exit=%d): %s",
			res.ExitCode, truncate(res.Stderr, 500))
		return result, nil
	}

	actual := strings.TrimSpace(res.Stdout)
	result.Actual = actual

	if chk.Expect.Value != nil {
		return applyOnFail(evaluateValue(result, chk.Expect.Value, actual), chk), nil
	}
	if chk.Expect.GreaterThan != nil {
		return applyOnFail(evaluateGreaterThan(result, *chk.Expect.GreaterThan, actual), chk), nil
	}
	if chk.Expect.LessThan != nil {
		return applyOnFail(evaluateLessThan(result, *chk.Expect.LessThan, actual), chk), nil
	}
	if chk.Expect.MinLength != nil {
		return applyOnFail(evaluateMinLength(result, *chk.Expect.MinLength, actual), chk), nil
	}

	result.Status = "FAIL"
	result.Err = fmt.Errorf("check has no expectation")
	return result, nil
}

// applyOnFail downgrades a FAIL to WARNING when the contract marks
// the check as advisory (on_fail: warn). The error message is kept
// so the report still shows exactly what mismatched.
func applyOnFail(r engines.CheckResult, chk contract.Check) engines.CheckResult {
	if r.Status == "FAIL" && chk.OnFail == "warn" {
		r.Status = "WARNING"
	}
	return r
}

// evaluateValue compares the actual result as a string against the
// expected value.
func evaluateValue(result engines.CheckResult, expected any, actual string) engines.CheckResult {
	want := fmt.Sprintf("%v", expected)
	result.Expected = want
	if actual == want {
		result.Status = "PASS"
	} else {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("expected %q, got %q", want, actual)
	}
	return result
}

// evaluateGreaterThan parses actual as an integer and compares.
func evaluateGreaterThan(result engines.CheckResult, threshold int, actual string) engines.CheckResult {
	result.Expected = fmt.Sprintf("> %d", threshold)
	n, err := strconv.Atoi(actual)
	if err != nil {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("expected integer result, got %q", actual)
		return result
	}
	if n > threshold {
		result.Status = "PASS"
	} else {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("expected value > %d, got %d", threshold, n)
	}
	return result
}

// evaluateLessThan parses actual as an integer and compares.
func evaluateLessThan(result engines.CheckResult, threshold int, actual string) engines.CheckResult {
	result.Expected = fmt.Sprintf("< %d", threshold)
	n, err := strconv.Atoi(actual)
	if err != nil {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("expected integer result, got %q", actual)
		return result
	}
	if n < threshold {
		result.Status = "PASS"
	} else {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("expected value < %d, got %d", threshold, n)
	}
	return result
}

// evaluateMinLength checks that the returned text is at least the
// given number of characters long. Useful for verifying a column
// actually contains non-trivial data (e.g. a JSON payload).
func evaluateMinLength(result engines.CheckResult, minLen int, actual string) engines.CheckResult {
	result.Expected = fmt.Sprintf("len >= %d", minLen)
	if minLen < 0 {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("min_length must not be negative, got %d", minLen)
		return result
	}
	if len(actual) >= minLen {
		result.Status = "PASS"
	} else {
		result.Status = "FAIL"
		result.Err = fmt.Errorf("expected length >= %d, got %d", minLen, len(actual))
	}
	return result
}

// buildPSQLArgs returns the argument vector for psql.
// Extracted for unit testing.
//
// -U: username
// -d: database
// -t: tuples only (no headers, no row-count footer)
// -A: unaligned output (no padding)
// -c: run a single command and exit
func buildPSQLArgs(opts contract.Test, query string) []string {
	return []string{
		"psql",
		"-U", opts.Username,
		"-d", opts.Database,
		"-tA",
		"-c", query,
	}
}
