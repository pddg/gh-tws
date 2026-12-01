// Command gh-tws bundles repositories managed by ghq into a workspace for
// Claude Code.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/pddg/gh-tws/internal/config"
	"github.com/pddg/gh-tws/internal/picker"
	"github.com/pddg/gh-tws/internal/workspace"
)

const usage = `Usage: gh tws [flags] <name>

Select repositories managed by ghq with fzf (SPACE to toggle, ENTER to confirm)
and bundle them into a workspace directory for Claude Code.

By default the repositories are referred to in place through
permissions.additionalDirectories, and a VS Code workspace file is generated.
With --readonly, Claude Code is denied to modify the repositories.
With --worktree, a git worktree of each repository is created in the workspace.

Flags:
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "gh-tws:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	var (
		worktree bool
		readOnly bool
		branch   string
		base     string
		launch   bool
	)
	fs := flag.NewFlagSet("gh tws", flag.ContinueOnError)
	fs.BoolVar(&worktree, "worktree", false, "create git worktrees instead of referring to the repositories in place")
	fs.BoolVar(&worktree, "w", false, "shorthand for --worktree")
	fs.BoolVar(&readOnly, "readonly", false, "deny Claude Code to modify the repositories")
	fs.BoolVar(&readOnly, "r", false, "shorthand for --readonly")
	fs.StringVar(&branch, "branch", "", "branch to check out in each worktree (default: <name>)")
	fs.StringVar(&branch, "b", "", "shorthand for --branch")
	fs.StringVar(&base, "base", "", "start point of a newly created branch (default: HEAD of each repository)")
	fs.BoolVar(&launch, "launch", false, "start claude in the workspace after creating it")
	fs.BoolVar(&launch, "l", false, "shorthand for --launch")
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), usage)
		fs.PrintDefaults()
	}

	positional, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(positional) != 1 {
		fs.Usage()
		return errors.New("exactly one workspace name is required")
	}
	name := positional[0]
	if name == "." || name == ".." || strings.ContainsRune(name, filepath.Separator) {
		return fmt.Errorf("invalid workspace name: %q", name)
	}
	if worktree && readOnly {
		return errors.New("--worktree and --readonly cannot be used together")
	}
	if !worktree && (branch != "" || base != "") {
		return errors.New("--branch and --base require --worktree")
	}

	cfgPath, err := config.Path()
	if err != nil {
		return err
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}

	repos, err := picker.Pick()
	if err != nil {
		return err
	}

	opts := workspace.Options{
		Dir:             filepath.Join(cfg.WorkspaceRoot, name),
		Repos:           repos,
		DefaultSettings: cfg.Settings,
		ReadOnly:        readOnly,
	}
	if worktree {
		opts.Branch = branch
		if opts.Branch == "" {
			opts.Branch = name
		}
		opts.Base = base
		err = workspace.CreateWorktree(opts)
	} else {
		err = workspace.CreateAddDir(opts)
	}
	if err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "Created workspace %s\n", opts.Dir)
	if !worktree {
		fmt.Fprintf(os.Stderr, "  VS Code: code %s\n", filepath.Join(opts.Dir, name+".code-workspace"))
	}
	if !launch {
		fmt.Fprintf(os.Stderr, "  Claude:  cd %s && claude\n", opts.Dir)
		return nil
	}
	cmd := exec.Command("claude")
	cmd.Dir = opts.Dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// parseInterspersed parses flags that may appear before or after positional
// arguments, which the flag package does not support by itself.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return positional, nil
		}
		if args[0] == "--" {
			return append(positional, args[1:]...), nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}
