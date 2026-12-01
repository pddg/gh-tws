package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// binary is the gh-tws executable built by TestMain.
var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gh-tws-e2e")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binary = filepath.Join(dir, "gh-tws")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "go build: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// env is an isolated environment with a fake ghq that lists repositories
// created in a temporary directory.
type env struct {
	t     *testing.T
	root  string
	repos map[string]string // name -> path
}

func newEnv(t *testing.T, repos ...string) *env {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, root: root, repos: map[string]string{}}

	for _, name := range repos {
		path := filepath.Join(root, "ghq", "github.com", "owner", name)
		e.git("init", "-q", "-b", "main", path)
		e.git("-C", path, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
			"commit", "-q", "--allow-empty", "-m", "init")
		e.repos[name] = path
	}

	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// `ghq get owner/repo` creates an empty github.com/owner/repo, and
	// `ghq get` of anything else fails.
	ghq := fmt.Sprintf(`#!/bin/sh
root=%q
case "$1" in
  list) find "$root" -mindepth 3 -maxdepth 3 -type d | sort ;;
  root) echo "$root" ;;
  get)
    case "$2" in */*/*|*:*) echo "unsupported: $2" >&2; exit 1 ;; esac
    mkdir -p "$root/github.com/$2" ;;
esac
`, filepath.Join(root, "ghq"))
	if err := os.WriteFile(filepath.Join(bin, "ghq"), []byte(ghq), 0o755); err != nil {
		t.Fatal(err)
	}

	cfgDir := filepath.Join(root, "config", "gh-tws")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(`{"workspace_root": %q}`, e.workspaceRoot())
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) workspaceRoot() string { return filepath.Join(e.root, "ws") }

func (e *env) git(args ...string) string {
	e.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		e.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

type result struct {
	stdout, stderr string
	code           int
}

// run executes gh-tws. filter is the fzf query that selects items: fzf runs in
// --filter mode, which selects every matching item without a terminal.
func (e *env) run(filter, stdin string, args ...string) result {
	e.t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Env = append(os.Environ(),
		"PATH="+filepath.Join(e.root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
		"XDG_CONFIG_HOME="+filepath.Join(e.root, "config"),
		"FZF_DEFAULT_OPTS=--filter="+filter,
	)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	r := result{stdout: stdout.String(), stderr: stderr.String()}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		r.code = exitErr.ExitCode()
	} else if err != nil {
		e.t.Fatal(err)
	}
	return r
}

func (e *env) mustRun(filter, stdin string, args ...string) result {
	e.t.Helper()
	r := e.run(filter, stdin, args...)
	if r.code != 0 {
		e.t.Fatalf("gh-tws %v exited with %d\nstdout: %s\nstderr: %s", args, r.code, r.stdout, r.stderr)
	}
	return r
}

func TestCreateFromSelection(t *testing.T) {
	e := newEnv(t, "foo", "bar", "baz")
	e.mustRun("ba", "", "create", "demo")

	settings, err := os.ReadFile(filepath.Join(e.workspaceRoot(), "demo", ".claude", "settings.local.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Only the repositories matching the query must be bundled.
	for name, path := range e.repos {
		if got, want := bytes.Contains(settings, []byte(path)), name != "foo"; got != want {
			t.Errorf("%s in settings = %v, want %v\n%s", name, got, want, settings)
		}
	}
	if _, err := os.Stat(filepath.Join(e.workspaceRoot(), "demo", "demo.code-workspace")); err != nil {
		t.Error(err)
	}
}

func TestCreateWorktreeAndRemove(t *testing.T) {
	e := newEnv(t, "foo", "bar")
	e.mustRun("github.com/", "", "create", "--worktree", "wt")
	for _, name := range []string{"foo", "bar"} {
		if got := e.git("-C", filepath.Join(e.workspaceRoot(), "wt", name), "branch", "--show-current"); got != "wt" {
			t.Errorf("%s: branch = %q, want wt", name, got)
		}
	}

	// The workspace is selected with fzf when no name is given.
	e.mustRun("wt", "", "rm", "--yes")
	if _, err := os.Stat(filepath.Join(e.workspaceRoot(), "wt")); !os.IsNotExist(err) {
		t.Errorf("workspace still exists: %v", err)
	}
	if got := e.git("-C", e.repos["foo"], "worktree", "list"); strings.Count(got, "\n") != 0 {
		t.Errorf("worktree is still registered:\n%s", got)
	}
}

func TestListAndCd(t *testing.T) {
	e := newEnv(t, "foo", "bar")
	e.mustRun("foo", "", "create", "one")
	e.mustRun("bar", "", "create", "--readonly", "two")

	out := e.mustRun("", "", "list").stdout
	var rows []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n")[1:] {
		rows = append(rows, strings.Join(strings.Fields(l), " "))
	}
	if want := []string{"one add-dir foo", "two readonly bar"}; !slices.Equal(rows, want) {
		t.Errorf("list rows = %q, want %q", rows, want)
	}

	if got, want := e.mustRun("", "", "cd", "one").stdout, filepath.Join(e.workspaceRoot(), "one")+"\n"; got != want {
		t.Errorf("cd one = %q, want %q", got, want)
	}
	if got, want := e.mustRun("two", "", "cd").stdout, filepath.Join(e.workspaceRoot(), "two")+"\n"; got != want {
		t.Errorf("cd with selection = %q, want %q", got, want)
	}
}

func TestCanceledSelectionExitsSilently(t *testing.T) {
	e := newEnv(t, "foo")
	e.mustRun("foo", "", "create", "one")

	for _, args := range [][]string{{"create", "two"}, {"cd"}, {"rm"}} {
		r := e.run("no-such-item", "", args...)
		if r.code != 130 || r.stdout != "" || r.stderr != "" {
			t.Errorf("gh-tws %v: code=%d stdout=%q stderr=%q, want 130 with no output", args, r.code, r.stdout, r.stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(e.workspaceRoot(), "two")); !os.IsNotExist(err) {
		t.Errorf("workspace was created on cancel: %v", err)
	}
}

func TestRmAsksForConfirmation(t *testing.T) {
	e := newEnv(t, "foo")
	e.mustRun("foo", "", "create", "one")
	dir := filepath.Join(e.workspaceRoot(), "one")

	if r := e.run("", "n\n", "rm", "one"); r.code == 0 {
		t.Errorf("rm succeeded without confirmation")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("workspace was removed without confirmation: %v", err)
	}

	e.mustRun("", "y\n", "rm", "one")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("workspace still exists: %v", err)
	}
	// The repository referred to by the workspace must be untouched.
	if _, err := os.Stat(e.repos["foo"]); err != nil {
		t.Error(err)
	}
}

// TestFetchRemoteRepos runs the commands that fzf invokes on CTRL-O in the
// order fzf does: fetch, reload the list, then select the fetched ones.
func TestFetchRemoteRepos(t *testing.T) {
	e := newEnv(t, "foo")
	state := filepath.Join(t.TempDir(), "fetched")

	r := e.run("", "owner/new\ninvalid/a/b\n\n\n", "__fetch-repos", state)
	if r.code != 0 {
		t.Fatalf("__fetch-repos exited with %d: %s", r.code, r.stderr)
	}
	// A failed fetch is reported without dropping the others.
	if !strings.Contains(r.stdout, "error: ghq get invalid/a/b") {
		t.Errorf("failure is not reported:\n%s", r.stdout)
	}

	newPath := filepath.Join(e.root, "ghq", "github.com", "owner", "new")
	want := e.repos["foo"] + "\tgithub.com/owner/foo\n" + newPath + "\tgithub.com/owner/new\n"
	if got := e.mustRun("", "", "__list-repos").stdout; got != want {
		t.Errorf("__list-repos = %q, want %q", got, want)
	}

	if got := e.mustRun("", "", "__select-fetched", state).stdout; got != "pos(2)+select+first" {
		t.Errorf("__select-fetched = %q, want pos(2)+select+first", got)
	}
	if got := e.mustRun("", "", "__select-fetched", state).stdout; got != "" {
		t.Errorf("__select-fetched selected again: %q", got)
	}
}

func TestCreateExistingWorkspaceFailsBeforeSelection(t *testing.T) {
	e := newEnv(t, "foo")
	e.mustRun("foo", "", "create", "one")

	// Selecting nothing would exit with 130, so an "already exists" error
	// shows that the check runs before fzf starts.
	r := e.run("no-such-item", "", "create", "one")
	if r.code != 1 || !strings.Contains(r.stderr, "already exists") {
		t.Errorf("code=%d stderr=%q, want an \"already exists\" error", r.code, r.stderr)
	}
}
