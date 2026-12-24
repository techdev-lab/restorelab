package report

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	r := New("run-1", "test-contract", "/path/contract.yaml")
	if r.Version != CurrentVersion {
		t.Errorf("version = %q, want %q", r.Version, CurrentVersion)
	}
	if r.RunID != "run-1" {
		t.Errorf("runID = %q, want run-1", r.RunID)
	}
	if r.Overall != StatusNotRun {
		t.Errorf("initial overall = %q, want NOT_RUN", r.Overall)
	}
	if r.CleanupStatus != StatusNotRun {
		t.Errorf("initial cleanup = %q, want NOT_RUN", r.CleanupStatus)
	}
}

func TestComputeOverall_AllPass(t *testing.T) {
	r := New("run", "c", "/p")
	r.AddStage(Stage{Name: "s1", Status: StatusPass})
	r.AddStage(Stage{Name: "s2", Status: StatusPass})
	r.AddCheck(Check{Name: "c1", Status: StatusPass})
	r.Finalize()
	if r.Overall != StatusPass {
		t.Errorf("overall = %q, want PASS", r.Overall)
	}
}

func TestComputeOverall_WithWarning(t *testing.T) {
	r := New("run", "c", "/p")
	r.AddStage(Stage{Name: "s1", Status: StatusPass})
	r.AddStage(Stage{Name: "s2", Status: StatusWarning})
	r.AddCheck(Check{Name: "c1", Status: StatusPass})
	r.Finalize()
	if r.Overall != StatusWarning {
		t.Errorf("overall = %q, want WARNING", r.Overall)
	}
}

func TestComputeOverall_FailureDominatesWarning(t *testing.T) {
	r := New("run", "c", "/p")
	r.AddStage(Stage{Name: "s1", Status: StatusWarning})
	r.AddStage(Stage{Name: "s2", Status: StatusFail})
	r.Finalize()
	if r.Overall != StatusFail {
		t.Errorf("overall = %q, want FAIL", r.Overall)
	}
}

func TestComputeOverall_CheckFailureDominates(t *testing.T) {
	r := New("run", "c", "/p")
	r.AddStage(Stage{Name: "s1", Status: StatusPass})
	r.AddCheck(Check{Name: "c1", Status: StatusFail})
	r.Finalize()
	if r.Overall != StatusFail {
		t.Errorf("overall = %q, want FAIL", r.Overall)
	}
}

func TestComputeOverall_CheckWarning(t *testing.T) {
	r := New("run", "c", "/p")
	r.AddCheck(Check{Name: "c1", Status: StatusWarning})
	r.Finalize()
	if r.Overall != StatusWarning {
		t.Errorf("overall = %q, want WARNING", r.Overall)
	}
}

func TestFinalize_SetsDuration(t *testing.T) {
	r := New("run", "c", "/p")
	time.Sleep(10 * time.Millisecond)
	r.Finalize()
	if r.DurationMS < 10 {
		t.Errorf("duration = %d ms, want >= 10", r.DurationMS)
	}
	if r.CompletedAt.IsZero() {
		t.Error("CompletedAt not set")
	}
}

func TestWriteJSON_RoundTrip(t *testing.T) {
	r := New("run-1", "contract", "/path")
	r.AddStage(Stage{Name: "stage-1", Status: StatusPass, Message: "ok", DurationMS: 42})
	r.AddCheck(Check{Name: "check-1", Status: StatusPass, Expected: "1", Actual: "1"})
	r.Finalize()

	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}

	var parsed Report
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if parsed.RunID != "run-1" {
		t.Errorf("RunID = %q, want run-1", parsed.RunID)
	}
	if len(parsed.Stages) != 1 {
		t.Errorf("stages = %d, want 1", len(parsed.Stages))
	}
	if len(parsed.Checks) != 1 {
		t.Errorf("checks = %d, want 1", len(parsed.Checks))
	}
	if parsed.Stages[0].DurationMS != 42 {
		t.Errorf("DurationMS = %d, want 42", parsed.Stages[0].DurationMS)
	}
}

func TestWriteJSON_ContainsAllFields(t *testing.T) {
	r := New("run-2", "c", "/p")
	r.ResticVersion = "0.17.0"
	r.PostgresVersion = "16.3"
	r.ImageDigest = "sha256:abc"
	r.ArtifactSize = 1024
	r.ScopeNotes = DefaultScopeNotes()
	r.Finalize()

	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	for _, want := range []string{"run-2", "0.17.0", "16.3", "sha256:abc", "scope_notes"} {
		if !strings.Contains(s, want) {
			t.Errorf("JSON output missing %q", want)
		}
	}
}

func TestWriteJSONFile_CreatesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.json")

	r := New("run", "c", "/p")
	r.AddStage(Stage{Name: "s1", Status: StatusPass})
	r.Finalize()

	if err := r.WriteJSONFile(path); err != nil {
		t.Fatalf("WriteJSONFile: %v", err)
	}
	// Verify it can be re-read.
	var back Report
	data, err := readAll(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.RunID != "run" {
		t.Errorf("RunID = %q, want run", back.RunID)
	}
}

func TestDefaultScopeNotes_NoUnverifiedStats(t *testing.T) {
	notes := DefaultScopeNotes()
	joined := strings.Join(notes, " ")
	if strings.Contains(joined, "90%") || strings.Contains(joined, "0%") {
		t.Error("scope notes contain unverified statistics")
	}
	if len(notes) < 3 {
		t.Errorf("expected at least 3 scope notes, got %d", len(notes))
	}
}

// readAll is a tiny helper to avoid importing os/io in tests twice.
func readAll(path string) ([]byte, error) {
	return osReadFile(path)
}

func TestFillNotRun_MarksMissingStages(t *testing.T) {
	r := New("run", "c", "/p")
	r.AddStage(Stage{Name: "preflight", Status: StatusPass})
	r.AddStage(Stage{Name: "inspect-archive", Status: StatusFail, Error: "boom"})
	r.FillNotRun([]string{"preflight", "temp-dir", "inspect-archive", "sandbox-network"})

	byName := map[string]Status{}
	for _, s := range r.Stages {
		byName[s.Name] = s.Status
	}
	if byName["preflight"] != StatusPass {
		t.Errorf("preflight should remain PASS, got %s", byName["preflight"])
	}
	if byName["inspect-archive"] != StatusFail {
		t.Errorf("inspect-archive should remain FAIL, got %s", byName["inspect-archive"])
	}
	if byName["temp-dir"] != StatusNotRun {
		t.Errorf("temp-dir should be NOT_RUN, got %s", byName["temp-dir"])
	}
	if byName["sandbox-network"] != StatusNotRun {
		t.Errorf("sandbox-network should be NOT_RUN, got %s", byName["sandbox-network"])
	}
}

func TestFillNotRun_PreservesOrder(t *testing.T) {
	r := New("run", "c", "/p")
	r.AddStage(Stage{Name: "a", Status: StatusPass})
	r.FillNotRun([]string{"a", "b", "c", "d"})

	want := []string{"a", "b", "c", "d"}
	if len(r.Stages) != len(want) {
		t.Fatalf("stages count = %d, want %d", len(r.Stages), len(want))
	}
	for i, name := range want {
		if r.Stages[i].Name != name {
			t.Errorf("position %d: got %q, want %q", i, r.Stages[i].Name, name)
		}
	}
}

func TestFillNotRun_DoesNotDuplicate(t *testing.T) {
	r := New("run", "c", "/p")
	r.AddStage(Stage{Name: "a", Status: StatusPass})
	r.AddStage(Stage{Name: "b", Status: StatusPass})
	r.FillNotRun([]string{"a", "b"})

	if len(r.Stages) != 2 {
		t.Errorf("stages count = %d, want 2", len(r.Stages))
	}
}

func TestFillNotRun_EmptyCanonical(t *testing.T) {
	r := New("run", "c", "/p")
	r.AddStage(Stage{Name: "a", Status: StatusPass})
	r.FillNotRun(nil)

	if len(r.Stages) != 1 {
		t.Errorf("stages count = %d, want 1", len(r.Stages))
	}
}

func TestComputeOverall_UnexecutedChecksFail(t *testing.T) {
	cases := map[string][]Status{
		"not run":            {StatusNotRun},
		"not run among pass": {StatusPass, StatusNotRun},
		"only skipped":       {StatusSkipped, StatusSkipped},
		"skipped among pass": {StatusPass, StatusSkipped},
		"not run among warn": {StatusWarning, StatusNotRun},
		"zero checks":        nil,
	}
	for name, statuses := range cases {
		r := New("run", "c", "/p")
		r.AddStage(Stage{Name: "s1", Status: StatusPass})
		for _, s := range statuses {
			r.AddCheck(Check{Name: "c", Status: s})
		}
		r.Finalize()
		if r.Overall != StatusFail {
			t.Errorf("%s: overall = %q, want FAIL", name, r.Overall)
		}
	}
}
