// Package contract defines the recovery contract schema for RestoreLab.
// A contract describes what to restore, how to restore it, and how to
// verify it works. Contracts are YAML files parsed into these types.
package contract

// Contract is the root of a recovery contract YAML document.
type Contract struct {
	Version     int       `yaml:"version"`
	Name        string    `yaml:"name"`
	Description string    `yaml:"description,omitempty"`
	Source      Source    `yaml:"source"`
	Restore     Restore   `yaml:"restore"`
	Test        Test      `yaml:"test"`
	Isolation   Isolation `yaml:"isolation"`
	Limits      Limits    `yaml:"limits"`
	Cleanup     Cleanup   `yaml:"cleanup"`
}

// Source describes where the backup lives and how to access it.
type Source struct {
	Provider        string `yaml:"provider"`
	RepositoryEnv   string `yaml:"repository_env"`
	PasswordFileEnv string `yaml:"password_file_env"`
	Snapshot        string `yaml:"snapshot"`
	Path            string `yaml:"path"`
	NoLock          bool   `yaml:"no_lock,omitempty"`
}

// Restore describes the format of the artifact to restore.
type Restore struct {
	Format string `yaml:"format"`
}

// Test describes how to validate the restored database.
type Test struct {
	Engine         string   `yaml:"engine"`
	Image          string   `yaml:"image"`
	Database       string   `yaml:"database"`
	Username       string   `yaml:"username"`
	PasswordEnv    string   `yaml:"password_env"`
	RestoreOptions []string `yaml:"restore_options,omitempty"`
	Checks         []Check  `yaml:"checks"`
}

// Check is a single SQL validation step.
type Check struct {
	Name   string      `yaml:"name"`
	Type   string      `yaml:"type"`
	Query  string      `yaml:"query"`
	Expect CheckExpect `yaml:"expect"`
	// OnFail controls what happens when this check fails: "fail"
	// (default) marks the drill FAIL, "warn" downgrades it to a
	// WARNING only. Useful for advisory checks like row-count
	// sanity bounds that should not block a recovery verification.
	OnFail string `yaml:"on_fail,omitempty"`
}

// CheckExpect describes the expected outcome of a check.
type CheckExpect struct {
	Value       any  `yaml:"value,omitempty"`
	GreaterThan *int `yaml:"greater_than,omitempty"`
	LessThan    *int `yaml:"less_than,omitempty"`
	MinLength   *int `yaml:"min_length,omitempty"`
}

// Isolation describes network and sandbox isolation requirements.
type Isolation struct {
	Network              string `yaml:"network"`
	PublishPorts         bool   `yaml:"publish_ports"`
	BlockExternalNetwork bool   `yaml:"block_external_network"`
	InspectOnly          bool   `yaml:"inspect_only,omitempty"`
}

// Limits describes resource constraints for the sandbox.
type Limits struct {
	MaxArtifactSize string `yaml:"max_artifact_size"`
	Timeout         string `yaml:"timeout"`
	Memory          string `yaml:"memory"`
	Pids            int    `yaml:"pids"`
	ShmSize         string `yaml:"shm_size,omitempty"`
}

// Cleanup describes how to clean up after the test.
type Cleanup struct {
	Always        bool `yaml:"always"`
	RemoveVolumes bool `yaml:"remove_volumes"`
	ForceRemove   bool `yaml:"force_remove"`
}
