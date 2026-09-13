package contract

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// ParseFile reads a contract file from disk and parses it.
// It returns an error if the file cannot be read or if the YAML
// is malformed. It does NOT validate semantic correctness — call
// Contract.Validate for that.
func ParseFile(path string) (*Contract, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read contract file %q: %w", path, err)
	}
	return Parse(data)
}

// Parse unmarshals YAML bytes into a Contract.
func Parse(data []byte) (*Contract, error) {
	var c Contract
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse contract yaml: %w", err)
	}
	return &c, nil
}
