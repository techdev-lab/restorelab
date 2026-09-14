package restic

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/techdev-lab/restorelab/internal/contract"
)

// RestoreArtifact restores the artifact referenced by the contract
// into the given destination directory. It returns the absolute
// path to the restored file.
//
// Behavior:
//  1. Runs `restic restore <snapshot>:<path> --target <destination>`
//  2. Walks the destination to locate the actual artifact
//  3. Rejects the result if zero or more than one file matches
//  4. Rejects path traversal (artifact must be under destination)
//  5. Verifies the artifact is a regular file
//  6. Returns the absolute path
func (p *Provider) RestoreArtifact(ctx context.Context, source contract.Source, destination string) (string, error) {
	if destination == "" {
		return "", errors.New("restore destination is empty")
	}
	if err := os.MkdirAll(destination, 0o700); err != nil {
		return "", fmt.Errorf("create destination %q: %w", destination, err)
	}

	absDest, err := filepath.Abs(destination)
	if err != nil {
		return "", fmt.Errorf("resolve destination path: %w", err)
	}

	// Build: restic restore <snapshot> --target <dest> --include <path>
	//
	// We use --include (not snapshot:subfolder) because the latter
	// only accepts directories. The artifact is a single file.
	target := source.Snapshot
	if target == "" {
		target = "latest"
	}
	sub := source.Path
	if !strings.HasPrefix(sub, "/") {
		sub = "/" + sub
	}

	cmd := p.baseCommand(source).WithSubcommand("restore",
		target,
		"--target", absDest,
		"--include", sub,
	)

	if _, err := p.run(ctx, source, cmd, DefaultTimeout); err != nil {
		return "", fmt.Errorf("restic restore: %w", err)
	}

	// Locate the actual artifact. Restic preserves the source
	// directory structure under --target, so the file may live
	// in a subdirectory, not directly under destination.
	wantedName := filepath.Base(source.Path)
	matches, err := findFiles(absDest, wantedName)
	if err != nil {
		return "", fmt.Errorf("scan destination: %w", err)
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("artifact %q not found under %q after restore", wantedName, absDest)
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("multiple files named %q found under %q: %v", wantedName, absDest, matches)
	}

	found := matches[0]

	// Defensive: reject if the found path escapes destination.
	// WalkDir already returns paths under root, but this is a
	// belt-and-suspenders check.
	if !isUnder(found, absDest) {
		return "", fmt.Errorf("artifact %q escapes destination %q", found, absDest)
	}

	// Lstat, not Stat: the archive is untrusted input (SECURITY.md's
	// "hostile archive" threat model). Stat follows symlinks, so a
	// symlink planted in the backup whose name matches the wanted
	// artifact could resolve to an arbitrary path outside destination
	// and still pass an IsRegular() check on its target. Lstat reports
	// on the symlink itself, so IsRegular() correctly rejects it.
	info, err := os.Lstat(found)
	if err != nil {
		return "", fmt.Errorf("stat artifact: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("artifact %q is not a regular file", found)
	}

	return found, nil
}

// findFiles walks root and returns paths of regular files whose
// base name matches name. It rejects symlinks, directories, and any
// other non-regular entry (sockets, devices, named pipes) in one
// check via d.Type().IsRegular() — the archive is untrusted input,
// so a symlink whose name matches the wanted artifact must never be
// treated as a candidate, since it could point outside destination.
func findFiles(root, name string) ([]string, error) {
	var matches []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if d.Name() == name {
			matches = append(matches, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return matches, nil
}

// isUnder reports whether child is inside parent (or equal to it).
// Both paths are cleaned first. It does not resolve symlinks.
func isUnder(child, parent string) bool {
	child = filepath.Clean(child)
	parent = filepath.Clean(parent)
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}
