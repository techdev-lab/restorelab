package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/techdev-lab/restorelab/internal/report"
)

// captureStdout redirects os.Stdout during fn and returns what was
// written. It also captures stderr. Used to test printSummary.
func captureOutput(t *testing.T, fn func()) (string, string) {
	t.Helper()
	origOut := os.Stdout
	origErr := os.Stderr
	defer func() {
		os.Stdout = origOut
		os.Stderr = origErr
	}()

	rOut, wOut, _ := os.Pipe()
	rErr, wErr, _ := os.Pipe()
	os.Stdout = wOut
	os.Stderr = wErr

	doneOut := make(chan string)
	doneErr := make(chan string)

	go func() {
		var buf bytes.Buffer
		io.Copy(&buf, rOut)
		doneOut <- buf.String()
	}()
	go func() {
		var buf bytes.Buffer
		io.Copy(&buf, rErr)
		doneErr <- buf.String()
	}()

	fn()

	wOut.Close()
	wErr.Close()
	return <-doneOut, <-doneErr
}

func TestRun_Version(t *testing.T) {
	out, _ := captureOutput(t, func() {
		code := run([]string{"version"})
		if code != exitOK {
			t.Errorf("exit code = %d, want %d", code, exitOK)
		}
	})
	if !strings.Contains(out, "restorelab") {
		t.Errorf("version output missing 'restorelab': %q", out)
	}
}

func TestRun_Help(t *testing.T) {
	out, _ := captureOutput(t, func() {
		code := run([]string{"help"})
		if code != exitOK {
			t.Errorf("exit code = %d, want %d", code, exitOK)
		}
	})
	if !strings.Contains(out, "Usage:") {
		t.Errorf("help output missing 'Usage:': %q", out)
	}
}

func TestRun_NoArgs(t *testing.T) {
	_, errOut := captureOutput(t, func() {
		code := run(nil)
		if code != exitUsage {
			t.Errorf("exit code = %d, want %d", code, exitUsage)
		}
	})
	if !strings.Contains(errOut, "Usage:") {
		t.Errorf("stderr missing 'Usage:': %q", errOut)
	}
}

func TestRun_UnknownCommand(t *testing.T) {
	_, errOut := captureOutput(t, func() {
		code := run([]string{"blah"})
		if code != exitUsage {
			t.Errorf("exit code = %d, want %d", code, exitUsage)
		}
	})
	if !strings.Contains(errOut, "unknown command") {
		t.Errorf("stderr missing 'unknown command': %q", errOut)
	}
}

func TestRunValidate_MissingArg(t *testing.T) {
	_, errOut := captureOutput(t, func() {
		code := run([]string{"validate"})
		if code != exitUsage {
			t.Errorf("exit code = %d, want %d", code, exitUsage)
		}
	})
	if !strings.Contains(errOut, "usage") {
		t.Errorf("stderr missing 'usage': %q", errOut)
	}
}

func TestRunValidate_NonexistentFile(t *testing.T) {
	_, errOut := captureOutput(t, func() {
		code := run([]string{"validate", "/nonexistent/contract.yaml"})
		if code != exitFailure {
			t.Errorf("exit code = %d, want %d", code, exitFailure)
		}
	})
	if !strings.Contains(errOut, "parse contract") {
		t.Errorf("stderr missing 'parse contract': %q", errOut)
	}
}

func TestRunRun_MissingArg(t *testing.T) {
	_, errOut := captureOutput(t, func() {
		code := run([]string{"run"})
		if code != exitUsage {
			t.Errorf("exit code = %d, want %d", code, exitUsage)
		}
	})
	if !strings.Contains(errOut, "usage") {
		t.Errorf("stderr missing 'usage': %q", errOut)
	}
}

func TestPrintSummary_PassReport(t *testing.T) {
	rep := report.New("abc123", "test-contract", "/p")
	rep.AddStage(report.Stage{Name: "preflight", Status: report.StatusPass})
	rep.AddStage(report.Stage{Name: "restore", Status: report.StatusPass})
	rep.AddCheck(report.Check{Name: "conn", Status: report.StatusPass, Expected: "1", Actual: "1"})
	rep.CleanupStatus = report.StatusPass
	rep.Finalize()

	out, _ := captureOutput(t, func() { printSummary(rep) })

	for _, want := range []string{"abc123", "test-contract", "preflight", "restore", "conn", "PASS"} {
		if !strings.Contains(out, want) {
			t.Errorf("summary missing %q\n\n%s", want, out)
		}
	}
}

func TestPrintSummary_FailReport(t *testing.T) {
	rep := report.New("xyz", "c", "/p")
	rep.AddStage(report.Stage{Name: "restore", Status: report.StatusFail, Error: "boom"})
	rep.FailureReason = "restore failed"
	rep.CleanupStatus = report.StatusPass
	rep.Finalize()

	out, _ := captureOutput(t, func() { printSummary(rep) })
	if !strings.Contains(out, "FAIL") {
		t.Errorf("summary should mention FAIL: %s", out)
	}
	if !strings.Contains(out, "boom") {
		t.Errorf("summary should show stage error: %s", out)
	}
	if !strings.Contains(out, "restore failed") {
		t.Errorf("summary should show failure reason: %s", out)
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"short", 10, "short"},
		{"1234567890", 10, "1234567890"},
		{"this is much longer", 5, "this ..."},
	}
	for _, tc := range cases {
		got := truncate(tc.in, tc.n)
		if got != tc.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
		}
	}
}
