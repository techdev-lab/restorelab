package restic

import (
	"fmt"
	"strings"
)

// ResticCommand describes a single restic invocation. Restic
// global flags MUST come before the subcommand:
//
//	restic [global flags] <subcommand> [subcommand flags] [args]
//
// So `--no-lock` and `--repo` belong in GlobalArgs, NOT in Args.
type ResticCommand struct {
	GlobalArgs []string
	Subcommand string
	Args       []string
}

// Build returns the argument slice to pass to exec.Command.
// The binary name itself is not included.
func (c ResticCommand) Build() []string {
	args := make([]string, 0, len(c.GlobalArgs)+1+len(c.Args))
	args = append(args, c.GlobalArgs...)
	args = append(args, c.Subcommand)
	args = append(args, c.Args...)
	return args
}

// String renders the command for logging. Any value that follows
// --password-file is redacted so secrets never reach the logs.
func (c ResticCommand) String() string {
	parts := append([]string{"restic"}, c.Build()...)
	for i := 0; i < len(parts); i++ {
		if parts[i] == "--password-file" && i+1 < len(parts) {
			parts[i+1] = "[REDACTED]"
			i++ // skip the redacted value
		}
	}
	return strings.Join(parts, " ")
}

// NewBaseCommand builds a restic command with the standard global
// flags required by RestoreLab. If noLock is true, the --no-lock
// flag is added. This flag must come before the subcommand.
func NewBaseCommand(repo, passwordFile string, noLock bool) ResticCommand {
	globals := []string{
		"--repo", repo,
		"--password-file", passwordFile,
	}
	if noLock {
		globals = append(globals, "--no-lock")
	}
	return ResticCommand{
		GlobalArgs: globals,
	}
}

// WithSubcommand returns a copy of c with the given subcommand and args.
func (c ResticCommand) WithSubcommand(sub string, args ...string) ResticCommand {
	return ResticCommand{
		GlobalArgs: c.GlobalArgs,
		Subcommand: sub,
		Args:       args,
	}
}

// Validate ensures the command has a subcommand and no global flags
// leaked into Args. This is a defensive check.
func (c ResticCommand) Validate() error {
	if c.Subcommand == "" {
		return fmt.Errorf("restic command has no subcommand")
	}
	for _, a := range c.Args {
		if a == "--repo" || a == "--password-file" || a == "--no-lock" {
			return fmt.Errorf("global flag %q must be in GlobalArgs, not Args", a)
		}
	}
	return nil
}
