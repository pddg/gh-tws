// Package cli implements the gh-tws commands.
package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/pddg/gh-tws/internal/config"
	"github.com/pddg/gh-tws/internal/picker"
	"github.com/pddg/gh-tws/internal/workspace"
)

// NewRootCmd returns the gh tws command.
func NewRootCmd(version string) *cobra.Command {
	root := &cobra.Command{
		Use:         "tws",
		Version:     version,
		Annotations: map[string]string{cobra.CommandDisplayNameAnnotation: "gh tws"},
		Short:       "Bundle repositories managed by ghq into workspaces for Claude Code",
		// Errors are printed by main.
		SilenceErrors: true,
		SilenceUsage:  true,
		// gh does not delegate shell completion to extensions.
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.AddCommand(newCreateCmd(), newListCmd(), newCdCmd(), newRmCmd())
	root.AddCommand(newInternalCmds()...)
	return root
}

func loadConfig() (*config.Config, error) {
	path, err := config.Path()
	if err != nil {
		return nil, err
	}
	return config.Load(path)
}

// shellJoin formats args as a command line that can be pasted into a shell,
// quoting only the arguments that need it.
func shellJoin(args ...string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		if a != "" && strings.Trim(a, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./:=+@%,") == "" {
			quoted[i] = a
		} else {
			quoted[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(quoted, " ")
}

func validateName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsRune(name, filepath.Separator) {
		return fmt.Errorf("invalid workspace name: %q", name)
	}
	return nil
}

// selectWorkspaces resolves the workspaces named in args, or lets the user
// select them with fzf when no name is given.
func selectWorkspaces(root string, args []string, multi bool) ([]workspace.Info, error) {
	if len(args) == 0 {
		list, err := workspace.List(root)
		if err != nil {
			return nil, err
		}
		return picker.PickWorkspaces(list, multi)
	}
	selected := make([]workspace.Info, 0, len(args))
	for _, name := range args {
		if err := validateName(name); err != nil {
			return nil, err
		}
		info, err := workspace.Load(filepath.Join(root, name))
		if err != nil {
			return nil, err
		}
		selected = append(selected, *info)
	}
	return selected, nil
}
