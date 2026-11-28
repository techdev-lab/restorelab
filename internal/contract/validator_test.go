package contract

import (
	"strings"
	"testing"
)

// validContract returns a minimal contract that should pass validation.
func validContract() *Contract {
	return &Contract{
		Version: 1,
		Name:    "test-contract",
		Source: Source{
			Provider:        "restic",
			RepositoryEnv:   "RESTIC_REPOSITORY",
			PasswordFileEnv: "RESTIC_PASSWORD_FILE",
			Snapshot:        "latest",
			Path:            "/backups/postgres.dump",
		},
		Restore: Restore{Format: "custom"},
		Test: Test{
			Engine:      "postgres",
			Image:       "postgres:16@sha256:abc123",
			Database:    "recovery_test",
			Username:    "restore_test",
			PasswordEnv: "TEST_DB_PASSWORD",
			Checks: []Check{
				{
					Name:  "connection",
					Type:  "sql",
					Query: "SELECT 1",
					Expect: CheckExpect{
						Value: 1,
					},
				},
			},
		},
		Isolation: Isolation{
			Network:      "internal",
			PublishPorts: false,
		},
		Limits: Limits{
			MaxArtifactSize: "20GiB",
			Timeout:         "30m",
			Memory:          "2GiB",
			Pids:            256,
			ShmSize:         "512MiB",
		},
		Cleanup: Cleanup{
			Always:        true,
			RemoveVolumes: true,
			ForceRemove:   true,
		},
	}
}

func TestValidate_ValidContract(t *testing.T) {
	c := validContract()
	if err := c.Validate(); err != nil {
		t.Fatalf("valid contract failed validation: %v", err)
	}
}

func TestValidate_WrongVersion(t *testing.T) {
	c := validContract()
	c.Version = 99
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for wrong version")
	} else if !strings.Contains(err.Error(), "version") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate_EmptyName(t *testing.T) {
	c := validContract()
	c.Name = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for empty name")
	}
}

func TestValidate_WrongProvider(t *testing.T) {
	c := validContract()
	c.Source.Provider = "borg"
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for wrong provider")
	}
}

func TestValidate_RelativePath(t *testing.T) {
	c := validContract()
	c.Source.Path = "backups/postgres.dump"
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for relative path")
	} else if !strings.Contains(err.Error(), "absolute") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate_ImageWithoutDigest(t *testing.T) {
	c := validContract()
	c.Test.Image = "postgres:16"
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for image without digest")
	} else if !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate_NoChecks(t *testing.T) {
	c := validContract()
	c.Test.Checks = nil
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for no checks")
	}
}

func TestValidate_CheckWithBothExpects(t *testing.T) {
	c := validContract()
	gt := 1
	c.Test.Checks[0].Expect.Value = 1
	c.Test.Checks[0].Expect.GreaterThan = &gt
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for check with both value and greater_than")
	}
}

func TestValidate_PublishPortsTrue(t *testing.T) {
	c := validContract()
	c.Isolation.PublishPorts = true
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for publish_ports=true")
	}
}

func TestValidate_ShmSizeExceedsMemory(t *testing.T) {
	c := validContract()
	c.Limits.Memory = "1GiB"
	c.Limits.ShmSize = "2GiB"
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for shm_size > memory")
	}
}

func TestValidate_CleanupAlwaysFalse(t *testing.T) {
	c := validContract()
	c.Cleanup.Always = false
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for cleanup.always=false")
	}
}

func TestValidate_CheckWithLessThan(t *testing.T) {
	c := validContract()
	c.Test.Checks[0].Expect.Value = nil
	lt := 100
	c.Test.Checks[0].Expect.LessThan = &lt
	if err := c.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate_CheckWithMinLength(t *testing.T) {
	c := validContract()
	c.Test.Checks[0].Expect.Value = nil
	ml := 10
	c.Test.Checks[0].Expect.MinLength = &ml
	if err := c.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate_CheckNoExpectation(t *testing.T) {
	c := validContract()
	c.Test.Checks[0].Expect = CheckExpect{}
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for check with no expectation")
	}
}

func TestValidate_CheckThreeExpects(t *testing.T) {
	c := validContract()
	n := 5
	c.Test.Checks[0].Expect.GreaterThan = &n
	c.Test.Checks[0].Expect.LessThan = &n
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for check with multiple expectations")
	}
}

func TestValidate_CheckOnFailWarn(t *testing.T) {
	c := validContract()
	c.Test.Checks[0].OnFail = "warn"
	if err := c.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate_CheckOnFailInvalid(t *testing.T) {
	c := validContract()
	c.Test.Checks[0].OnFail = "ignore"
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for invalid on_fail value")
	}
}
