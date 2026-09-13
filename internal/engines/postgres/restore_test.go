package postgres

import (
	"strings"
	"testing"

	"github.com/techdev/restorelab/internal/contract"
)

func TestBuildInspectArgs(t *testing.T) {
	got := buildInspectArgs("/restorelab/artifact/postgres.dump")
	want := []string{"pg_restore", "--list", "/restorelab/artifact/postgres.dump"}
	if len(got) != len(want) {
		t.Fatalf("length: got %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("position %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestBuildRestoreArgs_Order(t *testing.T) {
	opts := contract.Test{
		Database: "recovery_test",
		RestoreOptions: []string{
			"--clean",
			"--if-exists",
			"--no-owner",
			"--no-acl",
			"--exit-on-error",
		},
	}
	got := buildRestoreArgs(opts, "/restorelab/artifact/postgres.dump")
	want := []string{
		"pg_restore",
		"--dbname=recovery_test",
		"--clean",
		"--if-exists",
		"--no-owner",
		"--no-acl",
		"--exit-on-error",
		"/restorelab/artifact/postgres.dump",
	}
	if len(got) != len(want) {
		t.Fatalf("length: got %d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("position %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestBuildRestoreArgs_NoOptions(t *testing.T) {
	opts := contract.Test{Database: "recovery_test"}
	got := buildRestoreArgs(opts, "/a/b.dump")
	want := []string{"pg_restore", "--dbname=recovery_test", "/a/b.dump"}
	if len(got) != len(want) {
		t.Fatalf("length: got %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("position %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"short", 10, "short"},
		{"exactly10!", 10, "exactly10!"},
		{"this is much longer", 5, "this ..."},
	}
	for _, tc := range cases {
		got := truncate(tc.in, tc.n)
		if got != tc.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
		}
	}
}

func TestBuildRestoreArgs_ArtifactPathPreserved(t *testing.T) {
	opts := contract.Test{Database: "db", RestoreOptions: []string{"--no-owner"}}
	got := buildRestoreArgs(opts, "/restorelab/artifact/postgres.dump")
	last := got[len(got)-1]
	if !strings.HasSuffix(last, "postgres.dump") {
		t.Errorf("artifact path lost: last arg is %q", last)
	}
}
