package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/pddg/gh-tws/internal/picker"
	"github.com/pddg/gh-tws/internal/workspace"
)

func newCreateCmd() *cobra.Command {
	var (
		worktree bool
		readOnly bool
		branch   string
		base     string
		launch   bool
	)
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a workspace from repositories selected with fzf",
		Long: `Select repositories managed by ghq with fzf (SPACE to toggle, ENTER to confirm)
and bundle them into a workspace directory for Claude Code.

By default the repositories are referred to in place through
permissions.additionalDirectories, and a VS Code workspace file is generated.
With --readonly, Claude Code is denied to modify the repositories.
With --worktree, a git worktree of each repository is created in the workspace.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := validateName(name); err != nil {
				return err
			}
			if !worktree && (branch != "" || base != "") {
				return errors.New("--branch and --base require --worktree")
			}

			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			dir := filepath.Join(cfg.WorkspaceRoot, name)
			// Fail before the user spends time selecting repositories.
			if err := workspace.CheckNew(dir); err != nil {
				return err
			}
			repos, err := picker.PickRepos()
			if err != nil {
				return err
			}

			opts := workspace.Options{
				Dir:             dir,
				Repos:           repos,
				DefaultSettings: cfg.Settings,
				ReadOnly:        readOnly,
			}
			mode := workspace.ModeAddDir
			switch {
			case worktree:
				mode = workspace.ModeWorktree
				opts.Branch = branch
				if opts.Branch == "" {
					opts.Branch = name
				}
				opts.Base = base
				err = workspace.CreateWorktree(opts)
			case readOnly:
				mode = workspace.ModeReadOnly
				err = workspace.CreateAddDir(opts)
			default:
				err = workspace.CreateAddDir(opts)
			}
			if err != nil {
				return err
			}

			claudeArgs := workspace.ClaudeArgs(mode, repos)
			stderr := cmd.ErrOrStderr()
			fmt.Fprintf(stderr, "Created workspace %s\n", opts.Dir)
			if !worktree {
				fmt.Fprintf(stderr, "  VS Code: code %s\n", shellJoin(filepath.Join(opts.Dir, name+".code-workspace")))
			}
			if !launch {
				fmt.Fprintf(stderr, "  Claude:  cd %s && %s\n", shellJoin(opts.Dir), shellJoin(append([]string{"claude"}, claudeArgs...)...))
				return nil
			}
			c := exec.Command("claude", claudeArgs...)
			c.Dir = opts.Dir
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
			return c.Run()
		},
	}
	f := cmd.Flags()
	f.BoolVarP(&worktree, "worktree", "w", false, "create git worktrees instead of referring to the repositories in place")
	f.BoolVarP(&readOnly, "readonly", "r", false, "deny Claude Code to modify the repositories")
	f.StringVarP(&branch, "branch", "b", "", "branch to check out in each worktree (default: <name>)")
	f.StringVar(&base, "base", "", "start point of a newly created branch (default: HEAD of each repository)")
	f.BoolVarP(&launch, "launch", "l", false, "start claude in the workspace after creating it")
	cmd.MarkFlagsMutuallyExclusive("worktree", "readonly")
	return cmd
}
