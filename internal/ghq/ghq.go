// Package ghq lists and fetches repositories with the ghq command.
package ghq

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pddg/gh-tws/internal/workspace"
)

// List returns the repositories managed by ghq.
func List() ([]workspace.Repo, error) {
	paths, err := output("ghq", "list", "--full-path")
	if err != nil {
		return nil, err
	}
	roots, err := output("ghq", "root", "--all")
	if err != nil {
		return nil, err
	}
	return ParseList(lines(paths), lines(roots)), nil
}

// ParseList builds repositories from the output of `ghq list --full-path`,
// naming each one by its path relative to the ghq root that contains it.
func ParseList(paths, roots []string) []workspace.Repo {
	repos := make([]workspace.Repo, 0, len(paths))
	for _, p := range paths {
		name := p
		for _, root := range roots {
			if rel, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(rel, "..") {
				name = filepath.ToSlash(rel)
				break
			}
		}
		repos = append(repos, workspace.Repo{Name: name, Path: p})
	}
	return repos
}

// Get clones the repository identified by arg with `ghq get`, which accepts
// URLs as well as "owner/repo", and returns it. A repository that is already
// cloned is returned as is. The output of ghq is written to w.
func Get(arg string, w io.Writer) (workspace.Repo, error) {
	before, err := List()
	if err != nil {
		return workspace.Repo{}, err
	}
	cmd := exec.Command("ghq", "get", arg)
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Run(); err != nil {
		return workspace.Repo{}, fmt.Errorf("ghq get %s: %w", arg, err)
	}
	after, err := List()
	if err != nil {
		return workspace.Repo{}, err
	}
	return Resolve(arg, before, after)
}

// Resolve finds the repository that `ghq get arg` produced in after, the
// list of repositories after the command, given before, the list before it.
func Resolve(arg string, before, after []workspace.Repo) (workspace.Repo, error) {
	if name := normalize(arg); name != "" {
		for _, r := range after {
			if strings.EqualFold(r.Name, name) {
				return r, nil
			}
		}
	}
	// Fall back to the newly cloned repository for arguments that cannot be
	// mapped to a path, such as URLs with a custom port.
	known := make(map[string]bool, len(before))
	for _, r := range before {
		known[r.Path] = true
	}
	var added []workspace.Repo
	for _, r := range after {
		if !known[r.Path] {
			added = append(added, r)
		}
	}
	if len(added) == 1 {
		return added[0], nil
	}
	return workspace.Repo{}, fmt.Errorf("cannot find the repository fetched from %s", arg)
}

// normalize converts a repository reference to the path that ghq clones it
// into relative to its root, e.g. "git@github.com:owner/repo.git" to
// "github.com/owner/repo". It returns "" when the reference is not understood.
func normalize(arg string) string {
	s := strings.TrimSpace(arg)
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	} else if host, path, ok := strings.Cut(s, ":"); ok {
		// scp-like syntax: [user@]host:owner/repo
		s = host + "/" + path
	}
	if at := strings.Index(s, "@"); at >= 0 && at < strings.Index(s+"/", "/") {
		s = s[at+1:]
	}
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")

	parts := strings.Split(s, "/")
	if slices.Contains(parts, "") {
		return ""
	}
	switch {
	case len(parts) == 2:
		// ghq resolves "owner/repo" on GitHub.
		return "github.com/" + s
	case len(parts) >= 3:
		return s
	}
	return ""
}

func output(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return string(out), nil
}

func lines(s string) []string {
	var out []string
	for l := range strings.SplitSeq(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
