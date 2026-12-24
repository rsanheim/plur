package cli

import (
	"slices"
	"strconv"
	"strings"

	"github.com/xo/ox"
)

// cutAtMissingValue cuts args where the value of a flag should be but the next
// word is a flag, as in `--tag --dry-run`, so that ox reports a missing value.
// ox gap: ox takes any next word as the value.
func cutAtMissingValue(root *ox.Command, args []string) []string {
	for i, word := range args {
		if i == 0 || !looksLikeFlag(word) {
			continue
		}
		g := takesNextWord(root, args[i-1])
		if g == nil {
			continue
		}
		if _, err := strconv.Atoi(word); err == nil && g.Type == ox.IntT {
			continue // a negative number
		}
		return args[:i]
	}
	return args
}

// takesNextWord returns the flag in word that takes the next word as its value:
// `--tag`, `-n` or `-vn`, but not `--tag=x`, `-n4` or `-v`. A name takes a
// value in every command or in none, so the command does not matter.
func takesNextWord(root *ox.Command, word string) *ox.Flag {
	if !looksLikeFlag(word) {
		return nil
	}
	flags := allFlags(root)
	if name, long := strings.CutPrefix(word, "--"); long {
		i := slices.IndexFunc(flags, func(g *ox.Flag) bool { return g.Name == name && !g.NoArg })
		if i < 0 {
			return nil
		}
		return flags[i]
	}
	for rest := word[1:]; rest != ""; rest = rest[1:] {
		i := slices.IndexFunc(flags, func(g *ox.Flag) bool { return g.Short == rest[:1] })
		switch {
		case i < 0:
			return nil
		case !flags[i].NoArg && len(rest) == 1:
			return flags[i]
		case !flags[i].NoArg:
			return nil
		}
	}
	return nil
}

func looksLikeFlag(s string) bool { return len(s) > 1 && s[0] == '-' }
