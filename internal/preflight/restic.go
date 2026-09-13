package preflight

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
)

// resticVersionPattern matches "restic 0.17.0 compiled with ..."
var resticVersionPattern = regexp.MustCompile(`restic\s+(\d+)\.(\d+)\.(\d+)`)

// checkResticBinary verifies that `restic` is available in PATH and
// prints a warning if the installed version predates 0.17.0, which
// is the first version that exposes snapshot size metadata.
func (c *Checker) checkResticBinary(ctx context.Context) Result {
	const name = "restic-binary"

	path, err := exec.LookPath("restic")
	if err != nil {
		return Result{
			Name:    name,
			Status:  StatusFail,
			Message: "restic not found in PATH",
			Err:     err,
		}
	}

	cmd := exec.CommandContext(ctx, path, "version")
	out, err := cmd.Output()
	if err != nil {
		return Result{
			Name:    name,
			Status:  StatusFail,
			Message: "failed to run `restic version`",
			Err:     err,
		}
	}

	m := resticVersionPattern.FindStringSubmatch(string(out))
	if m == nil {
		return Result{
			Name:    name,
			Status:  StatusWarn,
			Message: "restic version could not be parsed",
		}
	}

	version := strings.Join(m[1:4], ".")

	// Restic 0.17.0+ provides snapshot size metadata. Earlier
	// versions still work but size pre-checks will be skipped.
	if m[1] == "0" && m[2] < "17" {
		return Result{
			Name:    name,
			Status:  StatusWarn,
			Message: "restic " + version + " is older than 0.17.0; size metadata will be unavailable",
		}
	}

	return Result{
		Name:    name,
		Status:  StatusPass,
		Message: "restic " + version,
	}
}
