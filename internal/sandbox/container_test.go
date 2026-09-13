package sandbox

import (
	"strings"
	"testing"
)

func validConfig() ContainerConfig {
	return ContainerConfig{
		Image:        "postgres:16@sha256:0000000000000000000000000000000000000000000000000000000000000000",
		RunID:        "test-run",
		NetworkName:  "restorelab-test-run",
		PGDataVolume: "restorelab-pgdata-test-run",
		ArtifactPath: "/tmp/restorelab-test/backups/postgres.dump",
		Database:     "recovery_test",
		Username:     "restore_test",
		Password:     "testpass",
		ShmSize:      512 * 1024 * 1024,
		Memory:       2 * 1024 * 1024 * 1024,
		PidsLimit:    256,
	}
}

func TestContainerConfig_Valid(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("valid config failed validation: %v", err)
	}
}

func TestContainerConfig_EmptyImage(t *testing.T) {
	c := validConfig()
	c.Image = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for empty image")
	}
}

func TestContainerConfig_EmptyRunID(t *testing.T) {
	c := validConfig()
	c.RunID = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for empty RunID")
	}
}

func TestContainerConfig_EmptyNetwork(t *testing.T) {
	c := validConfig()
	c.NetworkName = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for empty network name")
	}
}

func TestContainerConfig_EmptyVolume(t *testing.T) {
	c := validConfig()
	c.PGDataVolume = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for empty PGDATA volume")
	}
}

func TestContainerConfig_MissingCredentials(t *testing.T) {
	c := validConfig()
	c.Password = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for empty password")
	}
}

func TestContainerConfig_ShmSizeZero(t *testing.T) {
	c := validConfig()
	c.ShmSize = 0
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for zero shm_size")
	}
}

func TestContainerConfig_ShmExceedsMemory(t *testing.T) {
	c := validConfig()
	c.Memory = 256 * 1024 * 1024
	c.ShmSize = 512 * 1024 * 1024
	err := c.Validate()
	if err == nil {
		t.Fatal("expected error for shm_size > memory")
	}
	if !strings.Contains(err.Error(), "shm_size") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestContainerConfig_PidsZero(t *testing.T) {
	c := validConfig()
	c.PidsLimit = 0
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for zero pids_limit")
	}
}

func TestContainerConfig_ArtifactPathOptional(t *testing.T) {
	c := validConfig()
	c.ArtifactPath = ""
	if err := c.Validate(); err != nil {
		t.Fatalf("empty ArtifactPath should be allowed: %v", err)
	}
}

func TestArtifactPathInContainer(t *testing.T) {
	cases := []struct {
		host string
		want string
	}{
		{"/tmp/restorelab-x/backups/postgres.dump", ArtifactMountDir + "/postgres.dump"},
		{"/var/tmp/db.sql", ArtifactMountDir + "/db.sql"},
		{"/a/b/c.dump", ArtifactMountDir + "/c.dump"},
	}
	for _, tc := range cases {
		got := ArtifactPathInContainer(tc.host)
		if got != tc.want {
			t.Errorf("ArtifactPathInContainer(%q) = %q, want %q", tc.host, got, tc.want)
		}
	}
}

func TestPostgresCapabilities_ExactSet(t *testing.T) {
	want := []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETGID", "SETUID"}
	if len(postgresRequiredCapabilities) != len(want) {
		t.Fatalf("capability count = %d, want %d", len(postgresRequiredCapabilities), len(want))
	}
	for i, w := range want {
		if postgresRequiredCapabilities[i] != w {
			t.Errorf("capability[%d] = %q, want %q", i, postgresRequiredCapabilities[i], w)
		}
	}
}
