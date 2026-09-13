package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriteHTML_ValidReport(t *testing.T) {
	r := New("run-abc", "test-contract", "/path/contract.yaml")
	r.ResticVersion = "0.17.0"
	r.PostgresVersion = "16.3"
	r.AddStage(Stage{Name: "preflight", Status: StatusPass, Message: "ok", DurationMS: 150})
	r.AddStage(Stage{Name: "restore", Status: StatusFail, Error: "boom", DurationMS: 2000})
	r.AddCheck(Check{Name: "conn", Status: StatusPass, Expected: "1", Actual: "1"})
	r.AddCheck(Check{Name: "schemas", Status: StatusFail, Expected: "> 0", Actual: "0"})
	r.CleanupStatus = StatusPass
	r.ScopeNotes = DefaultScopeNotes()
	r.Finalize()

	var buf bytes.Buffer
	if err := r.WriteHTML(&buf); err != nil {
		t.Fatalf("WriteHTML: %v", err)
	}
	html := buf.String()

	for _, want := range []string{
		"<!DOCTYPE html>",
		"run-abc",
		"test-contract",
		"0.17.0",
		"16.3",
		"preflight",
		"restore",
		"FAIL",
		"boom",
		"conn",
		"schemas",
		"Scope",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML missing %q", want)
		}
	}
}

func TestWriteHTML_EscapesUserContent(t *testing.T) {
	r := New("run", "c", "/p")
	r.AddStage(Stage{
		Name:   "stage",
		Status: StatusFail,
		Error:  "<script>alert('xss')</script>",
	})
	r.Finalize()

	var buf bytes.Buffer
	if err := r.WriteHTML(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Contains(out, "<script>alert('xss')</script>") {
		t.Error("HTML template did not escape user-supplied content")
	}
	if !strings.Contains(out, "&lt;script&gt;") {
		t.Error("expected escaped script tag in output")
	}
}

func TestWriteHTML_EmptyReport(t *testing.T) {
	r := New("run", "c", "/p")
	r.Finalize()

	var buf bytes.Buffer
	if err := r.WriteHTML(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "No stages recorded") {
		t.Error("expected empty-state message for stages")
	}
	if !strings.Contains(buf.String(), "No checks recorded") {
		t.Error("expected empty-state message for checks")
	}
}

func TestWriteHTMLFile_CreatesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.html")

	r := New("run", "c", "/p")
	r.AddStage(Stage{Name: "s1", Status: StatusPass})
	r.Finalize()

	if err := r.WriteHTMLFile(path); err != nil {
		t.Fatalf("WriteHTMLFile: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !strings.Contains(string(data), "<!DOCTYPE html>") {
		t.Error("file does not contain DOCTYPE")
	}
}

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{512, "512 B"},
		{1024, "1.00 KiB"},
		{1536, "1.50 KiB"},
		{1024 * 1024, "1.00 MiB"},
		{1024 * 1024 * 1024, "1.00 GiB"},
		{20 * 1024 * 1024 * 1024, "20.00 GiB"},
	}
	for _, tc := range cases {
		got := templateFuncs()["formatBytes"].(func(int64) string)(tc.in)
		if got != tc.want {
			t.Errorf("formatBytes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	fn := templateFuncs()["formatDuration"].(func(int64) string)
	cases := []struct {
		in   int64
		want string
	}{
		{0, "-"},
		{-5, "-"},
		{150, "150ms"},
		{2000, "2s"},
		{90000, "1m30s"},
	}
	for _, tc := range cases {
		got := fn(tc.in)
		if got != tc.want {
			t.Errorf("formatDuration(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestStatusClass(t *testing.T) {
	fn := templateFuncs()["statusClass"].(func(Status) string)
	cases := []struct {
		in   Status
		want string
	}{
		{StatusPass, "pass"},
		{StatusFail, "fail"},
		{StatusWarning, "warning"},
		{StatusNotRun, "not_run"},
		{StatusSkipped, "skipped"},
		{Status("UNKNOWN"), "not_run"},
	}
	for _, tc := range cases {
		got := fn(tc.in)
		if got != tc.want {
			t.Errorf("statusClass(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatTime(t *testing.T) {
	fn := templateFuncs()["formatTime"].(func(time.Time) string)
	if got := fn(time.Time{}); got != "-" {
		t.Errorf("formatTime(zero) = %q, want -", got)
	}
	sample := time.Date(2026, 9, 13, 18, 30, 0, 0, time.UTC)
	if got := fn(sample); got != "2026-09-13 18:30:00 UTC" {
		t.Errorf("formatTime = %q, want 2026-09-13 18:30:00 UTC", got)
	}
}
