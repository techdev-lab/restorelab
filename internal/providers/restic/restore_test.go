package restic

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindFiles_SingleMatch(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "backups")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(sub, "postgres.dump")
	if err := os.WriteFile(target, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	matches, err := findFiles(dir, "postgres.dump")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected 1 match, got %d: %v", len(matches), matches)
	}
	if matches[0] != target {
		t.Errorf("got %q, want %q", matches[0], target)
	}
}

func TestFindFiles_NoMatch(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "other.dump"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	matches, err := findFiles(dir, "postgres.dump")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("expected 0 matches, got %d", len(matches))
	}
}

func TestFindFiles_RejectsSymlink(t *testing.T) {
	// The archive is untrusted input (SECURITY.md's "hostile archive"
	// threat model). A symlink inside destination, named like the
	// wanted artifact, pointing to a real file OUTSIDE destination,
	// must never be treated as a match.
	dir := t.TempDir()
	outside := t.TempDir()

	secret := filepath.Join(outside, "postgres.dump")
	if err := os.WriteFile(secret, []byte("outside destination"), 0o600); err != nil {
		t.Fatal(err)
	}

	evilLink := filepath.Join(dir, "postgres.dump")
	if err := os.Symlink(secret, evilLink); err != nil {
		t.Fatal(err)
	}

	matches, err := findFiles(dir, "postgres.dump")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("expected the symlink to be rejected (0 matches), got %v", matches)
	}
}

func TestFindFiles_MultipleMatches(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"a", "b"} {
		p := filepath.Join(dir, sub)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "same.dump"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	matches, err := findFiles(dir, "same.dump")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 2 {
		t.Fatalf("expected 2 matches, got %d", len(matches))
	}
}

func TestIsUnder_True(t *testing.T) {
	cases := []struct{ child, parent string }{
		{"/a/b/c", "/a"},
		{"/a/b", "/a/b"},
		{"/a/b/c.dump", "/a"},
		{"/a/b/../c", "/a"},
	}
	for _, tc := range cases {
		if !isUnder(tc.child, tc.parent) {
			t.Errorf("isUnder(%q, %q) = false, want true", tc.child, tc.parent)
		}
	}
}

func TestIsUnder_False(t *testing.T) {
	cases := []struct{ child, parent string }{
		{"/a/../etc/passwd", "/a"},
		{"/etc/passwd", "/a"},
		{"/ab/c", "/a"},
		{"/a/../../etc/passwd", "/a"},
	}
	for _, tc := range cases {
		if isUnder(tc.child, tc.parent) {
			t.Errorf("isUnder(%q, %q) = true, want false", tc.child, tc.parent)
		}
	}
}
