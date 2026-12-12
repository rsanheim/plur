package testruntime

import "strings"

// IsFullRun reports whether an invocation runs whole files with no tags or
// passthrough args. Only full runs save runtime data, so focused, tagged, and
// custom-arg runs never overwrite file runtimes.
//
// Inputs:
//   - patterns:        positional Patterns from the CLI
//   - tags:            --tag values
//   - passthroughArgs: anything after `--`
func IsFullRun(patterns, tags, passthroughArgs []string) bool {
	return len(tags) == 0 && !hasFileLinePattern(patterns) && len(passthroughArgs) == 0
}

// hasFileLinePattern reports whether any positional pattern looks like a
// focused target (file:line, file[1:2], file[1:2,1:3]).
func hasFileLinePattern(patterns []string) bool {
	for _, p := range patterns {
		if strings.Contains(p, ":") || strings.Contains(p, "[") {
			return true
		}
	}
	return false
}
