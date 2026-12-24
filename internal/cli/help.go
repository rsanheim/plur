package cli

import (
	"io"
	"os"
	"strconv"

	"golang.org/x/term"
)

// columns returns the width of the terminal, or 95, the width that ox uses, when
// there is no terminal.
func columns(stdout io.Writer) int {
	if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil {
		return n
	}
	if f, ok := stdout.(*os.File); ok {
		if n, _, err := term.GetSize(int(f.Fd())); err == nil && n > 0 {
			return n
		}
	}
	return 95
}
