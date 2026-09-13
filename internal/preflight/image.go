package preflight

import (
	"context"
	"strings"

	"github.com/docker/docker/client"
	"github.com/docker/docker/errdefs"
)

// checkImage verifies that the PostgreSQL image referenced by the
// contract is available locally. If it is not present locally we
// return a WARN, because the sandbox setup step will pull it from
// the registry. Pinning by digest is enforced by the contract
// validator, but we double-check here for defense in depth.
func (c *Checker) checkImage(ctx context.Context) Result {
	const name = "postgres-image"

	imageRef := c.Contract.Test.Image
	if imageRef == "" {
		return Result{
			Name:    name,
			Status:  StatusFail,
			Message: "contract test.image is empty",
		}
	}

	if !strings.Contains(imageRef, "@sha256:") {
		return Result{
			Name:    name,
			Status:  StatusFail,
			Message: "image is not pinned by digest",
		}
	}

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

	if _, err := cli.ImageInspect(ctx, imageRef); err == nil {
		return Result{
			Name:    name,
			Status:  StatusPass,
			Message: "image available locally",
		}
	} else if !errdefs.IsNotFound(err) {
		return Result{
			Name:    name,
			Status:  StatusWarn,
			Message: "could not inspect image",
			Err:     err,
		}
	}

	// Not present locally. This is not fatal: sandbox setup will
	// pull the image. We surface it as a warning so operators
	// know a network pull will happen.
	return Result{
		Name:    name,
		Status:  StatusWarn,
		Message: "image not found locally; will be pulled during sandbox setup",
	}
}
