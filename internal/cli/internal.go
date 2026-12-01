package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/pddg/gh-tws/internal/ghq"
	"github.com/pddg/gh-tws/internal/picker"
)

// newInternalCmds returns the hidden commands that fzf runs while picking
// repositories.
func newInternalCmds() []*cobra.Command {
	return []*cobra.Command{
		{
			Use:    picker.CmdListRepos,
			Hidden: true,
			Args:   cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				repos, err := ghq.List()
				if err != nil {
					return err
				}
				for _, l := range picker.RepoLines(repos) {
					fmt.Fprintln(cmd.OutOrStdout(), l)
				}
				return nil
			},
		},
		{
			Use:    picker.CmdFetchRepos + " <state>",
			Hidden: true,
			Args:   cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return picker.FetchRepos(args[0], cmd.InOrStdin(), cmd.OutOrStdout())
			},
		},
		{
			Use:    picker.CmdSelectFetched + " <state>",
			Hidden: true,
			Args:   cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				repos, err := ghq.List()
				if err != nil {
					return err
				}
				actions, err := picker.SelectFetched(args[0], repos)
				if err != nil {
					return err
				}
				fmt.Fprint(cmd.OutOrStdout(), actions)
				return nil
			},
		},
	}
}
