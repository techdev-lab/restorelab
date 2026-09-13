package contract

import (
	"os"
	"path/filepath"
	"testing"
)

const validYAML = `version: 1
name: test-contract
source:
  provider: restic
  repository_env: RESTIC_REPOSITORY
  password_file_env: RESTIC_PASSWORD_FILE
  snapshot: latest
  path: /backups/postgres.dump
restore:
  format: custom
test:
  engine: postgres
  image: postgres:16@sha256:abc123
  database: recovery_test
  username: restore_test
  password_env: TEST_DB_PASSWORD
  checks:
    - name: connection
      type: sql
      query: "SELECT 1"
      expect:
        value: 1
isolation:
  network: internal
  publish_ports: false
limits:
  max_artifact_size: 20GiB
  timeout: 30m
  memory: 2GiB
  pids: 256
  shm_size: 512MiB
cleanup:
  always: true
  remove_volumes: true
  force_remove: true
`

func TestParse_ValidYAML(t *testing.T) {
	c, err := Parse([]byte(validYAML))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if c.Version != 1 {
		t.Errorf("Version = %d, want 1", c.Version)
	}
	if c.Name != "test-contract" {
		t.Errorf("Name = %q, want test-contract", c.Name)
	}
	if c.Source.Provider != "restic" {
		t.Errorf("Provider = %q, want restic", c.Source.Provider)
	}
	if len(c.Test.Checks) != 1 {
		t.Errorf("Checks count = %d, want 1", len(c.Test.Checks))
	}
}

func TestParse_MalformedYAML(t *testing.T) {
	_, err := Parse([]byte("invalid: [yaml: {"))
	if err == nil {
		t.Fatal("expected error for malformed YAML")
	}
}

func TestParseFile_NotFound(t *testing.T) {
	_, err := ParseFile("/nonexistent/path/file.yaml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestParseFile_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "contract.yaml")
	if err := os.WriteFile(path, []byte(validYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	c, err := ParseFile(path)
	if err != nil {
		t.Fatalf("ParseFile failed: %v", err)
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("parsed contract failed validation: %v", err)
	}
}
