package postgres

import (
	"testing"
)

func TestExecResult_Fields(t *testing.T) {
	r := ExecResult{
		ExitCode: 0,
		Stdout:   "hello",
		Stderr:   "",
	}
	if r.ExitCode != 0 || r.Stdout != "hello" || r.Stderr != "" {
		t.Errorf("unexpected fields: %+v", r)
	}
}

// The functions in this file require a real Docker daemon and a
// running container, so they are exercised end-to-end in the
// integration tests under tests/integration/. These unit tests
// only verify that the struct is well-formed.
