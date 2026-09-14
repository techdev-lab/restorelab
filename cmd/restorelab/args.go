package main

import "strings"

// reorderFlagsFirst moves flag arguments before positional
// arguments so users can write:
//
//	restorelab run contract.yaml --json=out.json
//
// Go's standard `flag` package stops parsing at the first
// positional argument, which would otherwise cause any flags
// after the positional to be treated as additional positionals.
//
// valueFlags marks which flags consume a following value argument
// (e.g. "--json path"). Boolean flags (e.g. "--verbose") should be
// omitted from this map.
//
// The returned slice preserves the original relative order of
// flags among themselves and of positionals among themselves.
func reorderFlagsFirst(args []string, valueFlags map[string]bool) []string {
	var flags, positionals []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if len(a) > 0 && a[0] == '-' && a != "-" {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if eq := strings.Index(name, "="); eq >= 0 {
				name = name[:eq]
			}
			if !strings.Contains(a, "=") && valueFlags[name] && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
		} else {
			positionals = append(positionals, a)
		}
	}
	return append(flags, positionals...)
}
