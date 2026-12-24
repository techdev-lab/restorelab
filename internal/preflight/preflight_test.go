package preflight

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/techdev-lab/restorelab/internal/contract"
)

// minimalContract returns a contract suitable for preflight tests.
func minimalContract() *contract.Contract {
	return &contract.Contract{
		Version: 1,
		Name:    "test",
		Source: contract.Source{
			Provider:        "restic",
			RepositoryEnv:   "TEST_RESTIC_REPO",
			PasswordFileEnv: "TEST_RESTIC_PASSWORD_FILE",
			Snapshot:        "latest",
			Path:            "/backups/postgres.dump",
		},
		Restore: contract.Restore{Format: "custom"},
		Test: contract.Test{
			Engine:      "postgres",
			Image:       "postgres:16@sha256:0000000000000000000000000000000000000000000000000000000000000000",
			Database:    "recovery_test",
			Username:    "restore_test",
			PasswordEnv: "TEST_DB_PASSWORD",
			Checks: []contract.Check{
				{
					Name:   "conn",
					Type:   "sql",
					Query:  "SELECT 1",
					Expect: contract.CheckExpect{Value: 1},
				},
			},
		},
		Isolation: contract.Isolation{
			Network:      "internal",
			PublishPorts: false,
		},
		Limits: contract.Limits{
			MaxArtifactSize: "20GiB",
			Timeout:         "30m",
			Memory:          "2GiB",
			Pids:            256,
			ShmSize:         "512MiB",
		},
		Cleanup: contract.Cleanup{
			Always:        true,
			RemoveVolumes: true,
			ForceRemove:   true,
		},
	}
}

func TestCheckEnvVars_AllMissing(t *testing.T) {
	c := New(minimalContract())
	// Unset env vars to guarantee they are missing.
	os.Unsetenv("TEST_RESTIC_REPO")
	os.Unsetenv("TEST_RESTIC_PASSWORD_FILE")
	os.Unsetenv("TEST_DB_PASSWORD")

	results := c.checkEnvVars()
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	for _, r := range results {
		if r.Status != StatusFail {
			t.Errorf("%s: expected FAIL, got %s", r.Name, r.Status)
		}
	}
}

func TestCheckEnvVars_AllSet(t *testing.T) {
	t.Setenv("TEST_RESTIC_REPO", "/tmp/repo")
	t.Setenv("TEST_RESTIC_PASSWORD_FILE", "/tmp/pass")
	t.Setenv("TEST_DB_PASSWORD", "secret")

	c := New(minimalContract())
	results := c.checkEnvVars()
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	for _, r := range results {
		if r.Status != StatusPass {
			t.Errorf("%s: expected PASS, got %s", r.Name, r.Status)
		}
	}
}

func TestCheckSecretFiles_Missing(t *testing.T) {
	t.Setenv("TEST_RESTIC_PASSWORD_FILE", "/nonexistent/path/file")

	c := New(minimalContract())
	results := c.checkSecretFiles()
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Status != StatusFail {
		t.Errorf("expected FAIL, got %s", results[0].Status)
	}
}

func TestCheckSecretFiles_PresentWithCorrectPerms(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "password")
	if err := os.WriteFile(path, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_RESTIC_PASSWORD_FILE", path)

	c := New(minimalContract())
	results := c.checkSecretFiles()
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Status != StatusPass {
		t.Errorf("expected PASS, got %s: %v", results[0].Status, results[0].Err)
	}
}

func TestCheckSecretFiles_LoosePermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "password")
	if err := os.WriteFile(path, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_RESTIC_PASSWORD_FILE", path)

	c := New(minimalContract())
	results := c.checkSecretFiles()
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Status != StatusWarn {
		t.Errorf("expected WARN, got %s", results[0].Status)
	}
}

func TestCheckResticBinary(t *testing.T) {
	c := New(minimalContract())
	ctx := context.Background()
	r := c.checkResticBinary(ctx)

	// We cannot assume restic is installed in the test environment.
	// Either it is found (PASS/WARN) or it is missing (FAIL) — both
	// are valid outcomes.
	switch r.Status {
	case StatusPass, StatusWarn, StatusFail:
		// expected
	default:
		t.Errorf("unexpected status: %s", r.Status)
	}
}

func TestHasFailures(t *testing.T) {
	if HasFailures([]Result{{Status: StatusPass}, {Status: StatusWarn}}) {
		t.Error("expected no failures")
	}
	if !HasFailures([]Result{{Status: StatusPass}, {Status: StatusFail}}) {
		t.Error("expected failures")
	}
}

func TestResultString_WithError(t *testing.T) {
	r := Result{
		Name:    "test",
		Status:  StatusFail,
		Message: "boom",
		Err:     os.ErrNotExist,
	}
	s := r.String()
	if s == "" {
		t.Error("expected non-empty string")
	}
}

func TestDockerVersionPatchesCVE202429018(t *testing.T) {
	cases := []struct {
		major, minor, patch int
		want                bool
	}{
		{23, 0, 10, false},
		{23, 0, 11, true},
		{24, 0, 9, false},
		{25, 0, 4, false},
		{25, 0, 5, true},
		{26, 0, 0, true},
	}
	for _, c := range cases {
		if got := dockerVersionPatchesCVE202429018(c.major, c.minor, c.patch); got != c.want {
			t.Errorf("%d.%d.%d: patched = %v, want %v", c.major, c.minor, c.patch, got, c.want)
		}
	}
}
