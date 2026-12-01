// Package picker lets the user choose repositories and workspaces with fzf.
package picker

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	fzf "github.com/junegunn/fzf/src"

	"github.com/pddg/gh-tws/internal/ghq"
	"github.com/pddg/gh-tws/internal/workspace"
)

// ErrCanceled is returned when the user leaves fzf without selecting anything.
var ErrCanceled = errors.New("nothing selected")

// Hidden subcommands that fzf runs while picking repositories. They have to
// be separate processes because fzf only runs actions as shell commands.
const (
	// CmdListRepos prints the repositories in the format read by fzf.
	CmdListRepos = "__list-repos"
	// CmdFetchRepos asks for repositories to fetch and records them in the
	// state file given as its argument.
	CmdFetchRepos = "__fetch-repos"
	// CmdSelectFetched prints the fzf actions that select the repositories
	// recorded in the state file given as its argument.
	CmdSelectFetched = "__select-fetched"
)

const fetchKey = "ctrl-o"

// PickRepos shows the repositories managed by ghq in fzf and returns the
// selected ones. Space toggles the selection and Enter confirms it. CTRL-O
// asks for remote repositories, fetches them with ghq get, and adds them to
// the list as selected while keeping the current selection.
func PickRepos() ([]workspace.Repo, error) {
	repos, err := ghq.List()
	if err != nil {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	stateDir, err := os.MkdirTemp("", "gh-tws")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stateDir)
	state := filepath.Join(stateDir, "fetched")

	selfCmd := func(args ...string) string {
		quoted := []string{shellQuote(self)}
		for _, a := range args {
			quoted = append(quoted, shellQuote(a))
		}
		return strings.Join(quoted, " ")
	}
	lines, err := fzfSelect(RepoLines(repos),
		"--multi",
		"--bind", "space:toggle",
		// Each line is "<path>\t<name>"; only the name is shown and searched.
		"--delimiter", "\t",
		"--with-nth", "2",
		// Identify items by path so that reload-sync keeps the selection.
		"--id-nth", "1",
		// The positions computed by CmdSelectFetched assume the input order.
		"--no-tac",
		"--bind", fmt.Sprintf("%s:execute(%s)+clear-query+reload-sync(%s)",
			fetchKey, selfCmd(CmdFetchRepos, state), selfCmd(CmdListRepos)),
		"--bind", fmt.Sprintf("load:transform(%s)", selfCmd(CmdSelectFetched, state)),
		"--prompt", "repos> ",
		"--header", "SPACE: select/unselect, CTRL-O: add remote repositories, ENTER: create workspace",
	)
	if err != nil {
		return nil, err
	}
	selected := make([]workspace.Repo, 0, len(lines))
	for _, l := range lines {
		if path, name, ok := strings.Cut(l, "\t"); ok {
			selected = append(selected, workspace.Repo{Name: name, Path: path})
		}
	}
	return selected, nil
}

// RepoLines formats repositories as the lines given to fzf.
func RepoLines(repos []workspace.Repo) []string {
	lines := make([]string, len(repos))
	for i, r := range repos {
		lines[i] = r.Path + "\t" + r.Name
	}
	return lines
}

// FetchRepos reads repository references from in, one per line until an empty
// line, fetches them with ghq get, and appends their paths to the state file.
func FetchRepos(state string, in io.Reader, out io.Writer) error {
	fmt.Fprintln(out, "Repositories to fetch with ghq get (URL or owner/repo), one per line.")
	fmt.Fprintln(out, "Enter an empty line to finish.")
	var args []string
	sc := bufio.NewScanner(in)
	for {
		fmt.Fprint(out, "> ")
		if !sc.Scan() {
			break
		}
		arg := strings.TrimSpace(sc.Text())
		if arg == "" {
			break
		}
		args = append(args, arg)
	}
	if err := sc.Err(); err != nil {
		return err
	}

	f, err := os.OpenFile(state, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	var failed bool
	for _, arg := range args {
		repo, err := ghq.Get(arg, out)
		if err == nil {
			_, err = fmt.Fprintln(f, repo.Path)
		}
		if err != nil {
			fmt.Fprintln(out, "error:", err)
			failed = true
		}
	}
	if failed {
		// fzf redraws the screen right after this command exits.
		fmt.Fprint(out, "Press Enter to go back.")
		sc.Scan()
	}
	return f.Close()
}

// SelectFetched returns the fzf actions that select the repositories recorded
// in the state file, which is then emptied. It is run when fzf finished
// loading the list printed by CmdListRepos with an empty query, so items are
// shown in the order of repos.
func SelectFetched(state string, repos []workspace.Repo) (string, error) {
	b, err := os.ReadFile(state)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	fetched := map[string]bool{}
	for p := range strings.SplitSeq(strings.TrimSpace(string(b)), "\n") {
		fetched[p] = true
	}
	var actions []string
	for i, r := range repos {
		if fetched[r.Path] {
			actions = append(actions, fmt.Sprintf("pos(%d)+select", i+1))
		}
	}
	if len(actions) == 0 {
		return "", os.Remove(state)
	}
	return strings.Join(append(actions, "first"), "+"), os.Remove(state)
}

// PickWorkspaces shows the workspaces in fzf and returns the selected ones.
// With multi, several workspaces can be selected with Space.
func PickWorkspaces(list []workspace.Info, multi bool) ([]workspace.Info, error) {
	if len(list) == 0 {
		return nil, errors.New("no workspace found")
	}
	lines := make([]string, len(list))
	for i, w := range list {
		lines[i] = strconv.Itoa(i) + "\t" + w.Name + "\t(" + string(w.Mode) + ")"
	}
	args := []string{
		// Each line is "<index>\t<label>"; only the label is shown and searched.
		"--delimiter", "\t",
		"--with-nth", "2..",
		"--prompt", "workspaces> ",
		"--header", "ENTER: select",
	}
	if multi {
		args = append(args, "--multi", "--bind", "space:toggle", "--header", "SPACE: select/unselect, ENTER: confirm")
	}
	out, err := fzfSelect(lines, args...)
	if err != nil {
		return nil, err
	}
	selected := make([]workspace.Info, 0, len(out))
	for _, l := range out {
		idx, _, _ := strings.Cut(l, "\t")
		if i, err := strconv.Atoi(idx); err == nil {
			selected = append(selected, list[i])
		}
	}
	return selected, nil
}

// fzfSelect shows lines in fzf and returns the selected ones.
func fzfSelect(lines []string, args ...string) ([]string, error) {
	// Popups re-execute os.Args as fzf, which is this program here.
	opts, err := fzf.ParseOptions(true, append(args, "--no-popup"))
	if err != nil {
		return nil, fmt.Errorf("fzf: %w", err)
	}

	opts.Input = make(chan string, len(lines))
	for _, l := range lines {
		opts.Input <- l
	}
	close(opts.Input)

	opts.Output = make(chan string)
	var selected []string
	done := make(chan struct{})
	go func() {
		defer close(done)
		for l := range opts.Output {
			selected = append(selected, l)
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
		if err != nil {
			return nil, fmt.Errorf("fzf exited with %d: %w", code, err)
		}
		return nil, fmt.Errorf("fzf exited with %d", code)
	}
	if len(selected) == 0 {
		return nil, ErrCanceled
	}
	return selected, nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
