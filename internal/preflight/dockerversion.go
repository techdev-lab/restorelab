package preflight

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/docker/docker/client"
)

// checkDockerVersion verifies the Docker Engine server version meets
// one of the fixed points for CVE-2024-29018 (DNS exfiltration from
// containers attached only to an internal network) that SECURITY.md
// itself documents: "Fixed in: Moby 23.0.11, 25.0.4, 26.0.0."
// RestoreLab's network isolation guarantee depends on this fix, so
// an unpatched daemon is a hard FAIL, not a warning.
func (c *Checker) checkDockerVersion(ctx context.Context) Result {
	const name = "docker-version"

	cli, err := client.NewClientWithOpts(
		client.FromEnv,
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		return Result{
			Name:    name,
			Status:  StatusFail,
			Message: "failed to create Docker client",
			Err:     err,
		}
	}
	defer cli.Close()

	v, err := cli.ServerVersion(ctx)
	if err != nil {
		return Result{
			Name:    name,
			Status:  StatusFail,
			Message: "failed to query Docker Engine version",
			Err:     err,
		}
	}

	major, minor, patch, perr := parseDockerVersion(v.Version)
	if perr != nil {
		return Result{
			Name:    name,
			Status:  StatusWarn,
			Message: fmt.Sprintf("could not parse Docker Engine version %q; skipping CVE-2024-29018 check", v.Version),
			Err:     perr,
		}
	}

	if dockerVersionPatchesCVE202429018(major, minor, patch) {
		return Result{
			Name:    name,
			Status:  StatusPass,
			Message: fmt.Sprintf("Docker Engine %s (patches CVE-2024-29018)", v.Version),
		}
	}

	return Result{
		Name:   name,
		Status: StatusFail,
		Message: fmt.Sprintf(
			"Docker Engine %s predates the fix for CVE-2024-29018 (DNS exfiltration "+
				"from internal-only networks; fixed in 23.0.11, 25.0.4, 26.0.0 per SECURITY.md). "+
				"RestoreLab's network isolation guarantee depends on this fix — upgrade Docker Engine.",
			v.Version,
		),
	}
}

// dockerVersionPatchesCVE202429018 reports whether major.minor.patch
// is at or above one of the three fixed points Moby shipped. A 24.x
// engine is treated as unpatched: SECURITY.md cites no fixed 24.x
// version, and per the project's "no code before evidence" rule we
// do not assume a fix that isn't documented.
func dockerVersionPatchesCVE202429018(major, minor, patch int) bool {
	if major >= 26 {
		return true
	}
	if major == 25 {
		return minor > 0 || patch >= 4
	}
	if major == 23 {
		return minor > 0 || patch >= 11
	}
	return false
}

// parseDockerVersion extracts major.minor.patch from a Docker Engine
// version string such as "26.1.4" or "24.0.7+azure-cs-1". Build
// metadata after a "+" or "-" is ignored.
func parseDockerVersion(s string) (major, minor, patch int, err error) {
	s = strings.SplitN(s, "+", 2)[0]
	s = strings.SplitN(s, "-", 2)[0]
	parts := strings.Split(s, ".")
	if len(parts) < 2 {
		return 0, 0, 0, fmt.Errorf("unrecognized version format %q", s)
	}
	major, err = strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, 0, fmt.Errorf("parse major version: %w", err)
	}
	minor, err = strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, 0, fmt.Errorf("parse minor version: %w", err)
	}
	if len(parts) >= 3 {
		patch, err = strconv.Atoi(parts[2])
		if err != nil {
			return 0, 0, 0, fmt.Errorf("parse patch version: %w", err)
		}
	}
	return major, minor, patch, nil
}
