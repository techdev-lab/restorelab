package restic

import (
	"strings"
	"testing"
)

func TestBuild_OrderIsCorrect(t *testing.T) {
	cmd := ResticCommand{
		GlobalArgs: []string{"--repo", "/repo", "--password-file", "/pass"},
		Subcommand: "restore",
		Args:       []string{"latest:/backups", "--target", "/tmp/x"},
	}
	got := cmd.Build()
	want := []string{
		"--repo", "/repo",
		"--password-file", "/pass",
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
	cmd := NewBaseCommand("/repo", "/pass", true)
	if !contains(cmd.GlobalArgs, "--no-lock") {
		t.Errorf("expected --no-lock in GlobalArgs, got %v", cmd.GlobalArgs)
	}
}

func TestNewBaseCommand_NoLockDisabled(t *testing.T) {
	cmd := NewBaseCommand("/repo", "/pass", false)
	if contains(cmd.GlobalArgs, "--no-lock") {
		t.Errorf("did not expect --no-lock in GlobalArgs, got %v", cmd.GlobalArgs)
	}
}

func TestValidate_RejectsGlobalFlagInArgs(t *testing.T) {
	cmd := ResticCommand{
		GlobalArgs: []string{"--repo", "/repo"},
		Subcommand: "restore",
		Args:       []string{"latest:/backups", "--no-lock"},
	}
	if err := cmd.Validate(); err == nil {
		t.Fatal("expected error for --no-lock in Args")
	}
}

func TestValidate_RejectsEmptySubcommand(t *testing.T) {
	cmd := ResticCommand{GlobalArgs: []string{"--repo", "/repo"}}
	if err := cmd.Validate(); err == nil {
		t.Fatal("expected error for empty subcommand")
	}
}

func TestString_RedactsPasswordValue(t *testing.T) {
	cmd := ResticCommand{
		GlobalArgs: []string{"--repo", "/repo", "--password-file", "/etc/restic.pass"},
		Subcommand: "snapshots",
	}
	s := cmd.String()
	if strings.Contains(s, "/etc/restic.pass") {
		t.Errorf("password file path leaked in String(): %s", s)
	}
	if !strings.Contains(s, "[REDACTED]") {
		t.Errorf("expected [REDACTED] in String(): %s", s)
	}
	// Make sure the flag itself is still visible
	if !strings.Contains(s, "--password-file") {
		t.Errorf("expected --password-file flag in String(): %s", s)
	}
}

func TestString_RedactsPasswordInBothPosition(t *testing.T) {
	// The password file path could be the last argument
	cmd := ResticCommand{
		GlobalArgs: []string{"--repo", "/repo", "--password-file", "/secret/path"},
		Subcommand: "version",
	}
	s := cmd.String()
	if strings.Contains(s, "/secret/path") {
		t.Errorf("password path leaked when last: %s", s)
	}
}

func TestWithSubcommand(t *testing.T) {
	base := NewBaseCommand("/repo", "/pass", true)
	cmd := base.WithSubcommand("restore", "latest:/backups", "--target", "/tmp/x")
	if cmd.Subcommand != "restore" {
		t.Errorf("subcommand = %q, want restore", cmd.Subcommand)
	}
	if len(cmd.GlobalArgs) != 5 {
		t.Errorf("global args count = %d, want 5", len(cmd.GlobalArgs))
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
