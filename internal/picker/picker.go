// Package picker lets the user choose repositories from `ghq list` with fzf.
package picker

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	fzf "github.com/junegunn/fzf/src"

	"github.com/pddg/gh-tws/internal/workspace"
)

// ErrCanceled is returned when the user leaves fzf without selecting anything.
var ErrCanceled = errors.New("no repository selected")

// Pick shows the repositories managed by ghq in fzf and returns the selected
// ones. Space toggles the selection and Enter confirms it.
func Pick() ([]workspace.Repo, error) {
	paths, err := output("ghq", "list", "--full-path")
	if err != nil {
		return nil, err
	}
	roots, err := output("ghq", "root", "--all")
	if err != nil {
		return nil, err
	}
	repos := ParseList(lines(paths), lines(roots))
	if len(repos) == 0 {
		return nil, errors.New("ghq list returned no repositories")
	}

	opts, err := fzf.ParseOptions(true, []string{
		"--multi",
		"--bind", "space:toggle",
		"--delimiter", "\t",
		"--with-nth", "1",
		"--prompt", "repos> ",
		"--header", "SPACE: select/unselect, ENTER: create workspace",
		// Popups re-execute os.Args as fzf, which is this program here.
		"--no-popup",
	})
	if err != nil {
		return nil, fmt.Errorf("fzf: %w", err)
	}

	// Each line is "<name>\t<path>"; only the name is shown and searched.
	opts.Input = make(chan string, len(repos))
	for _, r := range repos {
		opts.Input <- r.Name + "\t" + r.Path
	}
	close(opts.Input)

	opts.Output = make(chan string)
	var selected []workspace.Repo
	done := make(chan struct{})
	go func() {
		defer close(done)
		for l := range opts.Output {
			if name, path, ok := strings.Cut(l, "\t"); ok {
				selected = append(selected, workspace.Repo{Name: name, Path: path})
			}
		}
	}()

	code, err := fzf.Run(opts)
	close(opts.Output)
	<-done
	switch code {
	case fzf.ExitOk:
	case fzf.ExitNoMatch, fzf.ExitInterrupt:
		return nil, ErrCanceled
	default:
		return nil, fmt.Errorf("fzf exited with %d: %v", code, err)
	}
	if len(selected) == 0 {
		return nil, ErrCanceled
	}
	return selected, nil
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
