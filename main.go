// Command gh-tws bundles repositories managed by ghq into a workspace for
// Claude Code.
package main

import (
	"fmt"
	"os"

	"github.com/pddg/gh-tws/internal/cli"
)

func main() {
	if err := cli.NewRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "gh-tws:", err)
		os.Exit(1)
	}
}
