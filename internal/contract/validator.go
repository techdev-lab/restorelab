package contract

import (
	"errors"
	"fmt"
	"strings"
)

const (
	SupportedVersion  = 1
	SupportedProvider = "restic"
	SupportedEngine   = "postgres"
	SupportedFormat   = "custom"
	SupportedNetwork  = "internal"
)

// Validate performs strict schema validation on a contract.
// It returns the first error encountered. It does not check
// the runtime environment (environment variables, file
// permissions) — that is done by the preflight package.
func (c *Contract) Validate() error {
	checks := []func() error{
		c.validateVersion,
		c.validateName,
		c.validateSource,
		c.validateRestore,
		c.validateTest,
		c.validateIsolation,
		c.validateLimits,
		c.validateCleanup,
	}
	for _, check := range checks {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (c *Contract) validateVersion() error {
	if c.Version != SupportedVersion {
		return fmt.Errorf("unsupported contract version: %d (expected %d)",
			c.Version, SupportedVersion)
	}
	return nil
}

func (c *Contract) validateName() error {
	if strings.TrimSpace(c.Name) == "" {
		return errors.New("contract name is required")
	}
	return nil
}

func (c *Contract) validateSource() error {
	if c.Source.Provider != SupportedProvider {
		return fmt.Errorf("unsupported provider: %q (only %q is supported)",
			c.Source.Provider, SupportedProvider)
	}
	if c.Source.RepositoryEnv == "" {
		return errors.New("source.repository_env is required")
	}
	if c.Source.PasswordFileEnv == "" {
		return errors.New("source.password_file_env is required")
	}
	if c.Source.Snapshot == "" {
		return errors.New("source.snapshot is required")
	}
	if c.Source.Path == "" {
		return errors.New("source.path is required")
	}
	if !strings.HasPrefix(c.Source.Path, "/") {
		return fmt.Errorf("source.path must be absolute, got %q", c.Source.Path)
	}
	return nil
}

func (c *Contract) validateRestore() error {
	if c.Restore.Format != SupportedFormat {
		return fmt.Errorf("unsupported restore format: %q (only %q is supported)",
			c.Restore.Format, SupportedFormat)
	}
	return nil
}

func (c *Contract) validateTest() error {
	if c.Test.Engine != SupportedEngine {
		return fmt.Errorf("unsupported engine: %q (only %q is supported)",
			c.Test.Engine, SupportedEngine)
	}
	if c.Test.Image == "" {
		return errors.New("test.image is required")
	}
	if !strings.Contains(c.Test.Image, "@sha256:") {
		return fmt.Errorf("test.image must be pinned by digest (missing @sha256:), got %q",
			c.Test.Image)
	}
	if c.Test.Database == "" {
		return errors.New("test.database is required")
	}
	if c.Test.Username == "" {
		return errors.New("test.username is required")
	}
	if c.Test.PasswordEnv == "" {
		return errors.New("test.password_env is required")
	}
	if len(c.Test.Checks) == 0 {
		return errors.New("test.checks must contain at least one check")
	}
	for i, chk := range c.Test.Checks {
		if err := validateCheck(chk); err != nil {
			return fmt.Errorf("test.checks[%d] (%q): %w", i, chk.Name, err)
		}
	}
	return nil
}

func validateCheck(c Check) error {
	if strings.TrimSpace(c.Name) == "" {
		return errors.New("check name is required")
	}
	if c.Type != "sql" {
		return fmt.Errorf("unsupported check type: %q (only \"sql\" is supported)", c.Type)
	}
	if strings.TrimSpace(c.Query) == "" {
		return errors.New("check query is required")
	}
	expectFields := 0
	for _, set := range []bool{
		c.Expect.Value != nil,
		c.Expect.GreaterThan != nil,
		c.Expect.LessThan != nil,
		c.Expect.MinLength != nil,
	} {
		if set {
			expectFields++
		}
	}
	if expectFields == 0 {
		return errors.New("check expect must define at least one of: value, greater_than, less_than, min_length")
	}
	if expectFields > 1 {
		return errors.New("check expect fields are mutually exclusive (define only one)")
	}
	switch c.OnFail {
	case "", "fail", "warn":
	default:
		return fmt.Errorf("check on_fail must be \"fail\" or \"warn\", got %q", c.OnFail)
	}
	return nil
}

func (c *Contract) validateIsolation() error {
	if c.Isolation.Network != SupportedNetwork {
		return fmt.Errorf("unsupported isolation.network: %q (only %q is supported)",
			c.Isolation.Network, SupportedNetwork)
	}
	if c.Isolation.PublishPorts {
		return errors.New("isolation.publish_ports must be false")
	}
	return nil
}

func (c *Contract) validateLimits() error {
	if _, err := ParseByteSize(c.Limits.MaxArtifactSize); err != nil {
		return fmt.Errorf("limits.max_artifact_size: %w", err)
	}
	if _, err := ParseDuration(c.Limits.Timeout); err != nil {
		return fmt.Errorf("limits.timeout: %w", err)
	}
	mem, err := ParseByteSize(c.Limits.Memory)
	if err != nil {
		return fmt.Errorf("limits.memory: %w", err)
	}
	if c.Limits.Pids <= 0 {
		return errors.New("limits.pids must be positive")
	}
	if c.Limits.ShmSize != "" {
		shm, err := ParseByteSize(c.Limits.ShmSize)
		if err != nil {
			return fmt.Errorf("limits.shm_size: %w", err)
		}
		if shm > mem {
			return fmt.Errorf("limits.shm_size (%s) must not exceed limits.memory (%s)",
				c.Limits.ShmSize, c.Limits.Memory)
		}
	}
	return nil
}

func (c *Contract) validateCleanup() error {
	if !c.Cleanup.Always {
		return errors.New("cleanup.always must be true")
	}
	return nil
}
