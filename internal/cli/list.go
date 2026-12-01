package cli

import (
	"fmt"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/pddg/gh-tws/internal/workspace"
)

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List workspaces",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			list, err := workspace.List(cfg.WorkspaceRoot)
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tMODE\tREPOSITORIES")
			for _, ws := range list {
				names := make([]string, len(ws.Repos))
				for i, r := range ws.Repos {
					names[i] = filepath.Base(r.Path)
				}
				fmt.Fprintf(w, "%s\t%s\t%s\n", ws.Name, ws.Mode, strings.Join(names, ","))
			}
			return w.Flush()
		},
	}
}
