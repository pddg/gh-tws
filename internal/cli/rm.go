package cli

import (
	"bufio"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/pddg/gh-tws/internal/workspace"
)

func newRmCmd() *cobra.Command {
	var (
		yes   bool
		force bool
	)
	cmd := &cobra.Command{
		Use:     "rm [name...]",
		Aliases: []string{"remove"},
		Short:   "Remove workspaces",
		Long: `Remove workspaces. Without a name, the workspaces are selected with fzf
(SPACE to toggle, ENTER to confirm).

Worktrees in a workspace are removed with "git worktree remove", which refuses
to remove a worktree with uncommitted changes unless --force is given.
Branches created for the worktrees are kept. The repositories referred to by
add-dir and readonly workspaces are never touched.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			selected, err := selectWorkspaces(cfg.WorkspaceRoot, args, true)
			if err != nil {
				return err
			}

			stderr := cmd.ErrOrStderr()
			if !yes {
				fmt.Fprintln(stderr, "The following workspaces will be removed:")
				for _, w := range selected {
					fmt.Fprintf(stderr, "  %s (%s)\n", w.Dir, w.Mode)
				}
				fmt.Fprint(stderr, "Continue? [y/N] ")
				answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
					return fmt.Errorf("aborted")
				}
			}

			for _, w := range selected {
				if err := workspace.Remove(w.Dir, force); err != nil {
					return fmt.Errorf("remove %s: %w", w.Name, err)
				}
				fmt.Fprintf(stderr, "Removed %s\n", w.Dir)
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "remove worktrees even if they have uncommitted changes")
	return cmd
}
