package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newCdCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "cd [name]",
		Short: "Print the path of a workspace to change directory to it",
		Long: `Print the path of a workspace. Without a name, the workspace is selected with fzf.

A command cannot change the directory of your shell, so combine it with cd:

  cd "$(gh tws cd)"

or define a shell function such as:

  tws() { local dir; dir=$(gh tws cd "$@") && cd "$dir"; }`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			selected, err := selectWorkspaces(cfg.WorkspaceRoot, args, false)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), selected[0].Dir)
			return nil
		},
	}
}
