package restic

import (
	"strings"
	"testing"
)

func TestBuild_OrderIsCorrect(t *testing.T) {
	cmd := ResticCommand{
		GlobalArgs: []string{"--no-lock"},
		Subcommand: "restore",
		Args:       []string{"latest:/backups", "--target", "/tmp/x"},
	}
	got := cmd.Build()
	want := []string{
		"--no-lock",
		"restore",
		"latest:/backups",
		"--target", "/tmp/x",
	}
	if len(got) != len(want) {
		t.Fatalf("length mismatch: got %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("position %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestNewBaseCommand_NoLock(t *testing.T) {
	cmd := NewBaseCommand(true)
	if !contains(cmd.GlobalArgs, "--no-lock") {
		t.Errorf("expected --no-lock in GlobalArgs, got %v", cmd.GlobalArgs)
	}
}

func TestNewBaseCommand_NoLockDisabled(t *testing.T) {
	cmd := NewBaseCommand(false)
	if contains(cmd.GlobalArgs, "--no-lock") {
		t.Errorf("did not expect --no-lock in GlobalArgs, got %v", cmd.GlobalArgs)
	}
}

func TestNewBaseCommand_NoRepoOrPasswordFlags(t *testing.T) {
	// Regression test: we must never pass --repo or --password-file
	// as flags because exec.Command does not expand shell variables.
	cmd := NewBaseCommand(true)
	for _, a := range cmd.GlobalArgs {
		if a == "--repo" || a == "--password-file" {
			t.Errorf("NewBaseCommand must not include %q", a)
		}
	}
}

func TestValidate_RejectsGlobalFlagInArgs(t *testing.T) {
	cmd := ResticCommand{
		GlobalArgs: []string{"--no-lock"},
		Subcommand: "restore",
		Args:       []string{"latest:/backups", "--no-lock"},
	}
	if err := cmd.Validate(); err == nil {
		t.Fatal("expected error for --no-lock in Args")
	}
}

func TestValidate_RejectsEmptySubcommand(t *testing.T) {
	cmd := ResticCommand{GlobalArgs: []string{"--no-lock"}}
	if err := cmd.Validate(); err == nil {
		t.Fatal("expected error for empty subcommand")
	}
}

func TestString_RedactsPasswordValue(t *testing.T) {
	cmd := ResticCommand{
		GlobalArgs: []string{"--password-file", "/etc/restic.pass"},
		Subcommand: "snapshots",
	}
	s := cmd.String()
	if strings.Contains(s, "/etc/restic.pass") {
		t.Errorf("password file path leaked in String(): %s", s)
	}
	if !strings.Contains(s, "[REDACTED]") {
		t.Errorf("expected [REDACTED] in String(): %s", s)
	}
	if !strings.Contains(s, "--password-file") {
		t.Errorf("expected --password-file flag in String(): %s", s)
	}
}

func TestWithSubcommand(t *testing.T) {
	base := NewBaseCommand(true)
	cmd := base.WithSubcommand("restore", "latest:/backups", "--target", "/tmp/x")
	if cmd.Subcommand != "restore" {
		t.Errorf("subcommand = %q, want restore", cmd.Subcommand)
	}
	if len(cmd.GlobalArgs) != 1 {
		t.Errorf("global args count = %d, want 1", len(cmd.GlobalArgs))
	}
}

func contains(haystack []string, needle string) bool {
	for _, h := range haystack {
		if h == needle {
			return true
		}
	}
	return false
}
