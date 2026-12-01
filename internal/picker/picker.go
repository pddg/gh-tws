// Package picker lets the user choose repositories and workspaces with fzf.
package picker

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	fzf "github.com/junegunn/fzf/src"

	"github.com/pddg/gh-tws/internal/workspace"
)

// ErrCanceled is returned when the user leaves fzf without selecting anything.
var ErrCanceled = errors.New("nothing selected")

// PickRepos shows the repositories managed by ghq in fzf and returns the
// selected ones. Space toggles the selection and Enter confirms it.
func PickRepos() ([]workspace.Repo, error) {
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

	labels := make([]string, len(repos))
	for i, r := range repos {
		labels[i] = r.Name
	}
	indices, err := run(labels, true, "repos> ", "SPACE: select/unselect, ENTER: create workspace")
	if err != nil {
		return nil, err
	}
	selected := make([]workspace.Repo, len(indices))
	for i, idx := range indices {
		selected[i] = repos[idx]
	}
	return selected, nil
}

// PickWorkspaces shows the workspaces in fzf and returns the selected ones.
// With multi, several workspaces can be selected with Space.
func PickWorkspaces(list []workspace.Info, multi bool) ([]workspace.Info, error) {
	if len(list) == 0 {
		return nil, errors.New("no workspace found")
	}
	labels := make([]string, len(list))
	for i, w := range list {
		labels[i] = w.Name + "\t(" + string(w.Mode) + ")"
	}
	header := "ENTER: select"
	if multi {
		header = "SPACE: select/unselect, ENTER: confirm"
	}
	indices, err := run(labels, multi, "workspaces> ", header)
	if err != nil {
		return nil, err
	}
	selected := make([]workspace.Info, len(indices))
	for i, idx := range indices {
		selected[i] = list[idx]
	}
	return selected, nil
}

// run shows labels in fzf and returns the indices of the selected ones.
func run(labels []string, multi bool, prompt, header string) ([]int, error) {
	args := []string{
		"--delimiter", "\t",
		"--with-nth", "2..",
		"--prompt", prompt,
		"--header", header,
		// Popups re-execute os.Args as fzf, which is this program here.
		"--no-popup",
	}
	if multi {
		args = append(args, "--multi", "--bind", "space:toggle")
	}
	opts, err := fzf.ParseOptions(true, args)
	if err != nil {
		return nil, fmt.Errorf("fzf: %w", err)
	}

	// Each line is "<index>\t<label>"; only the label is shown and searched.
	opts.Input = make(chan string, len(labels))
	for i, l := range labels {
		opts.Input <- strconv.Itoa(i) + "\t" + l
	}
	close(opts.Input)

	opts.Output = make(chan string)
	var selected []int
	done := make(chan struct{})
	go func() {
		defer close(done)
		for l := range opts.Output {
			idx, _, _ := strings.Cut(l, "\t")
			if i, err := strconv.Atoi(idx); err == nil {
				selected = append(selected, i)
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
