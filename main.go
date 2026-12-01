// Command gh-tws bundles repositories managed by ghq into a workspace for
// Claude Code.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/pddg/gh-tws/internal/cli"
	"github.com/pddg/gh-tws/internal/picker"
)

//go:embed VERSION
var version string

func main() {
	err := cli.NewRootCmd(strings.TrimSpace(version)).Execute()
	switch {
	case err == nil:
	case errors.Is(err, picker.ErrCanceled):
		// Leaving fzf is not an error worth reporting; exit like fzf does.
		os.Exit(130)
	default:
		fmt.Fprintln(os.Stderr, "gh-tws:", err)
		os.Exit(1)
	}
}
