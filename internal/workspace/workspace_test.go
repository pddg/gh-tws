package workspace

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func newRepo(t *testing.T, path string) Repo {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
			"commit", "-q", "--allow-empty", "-m", "init"},
	} {
		cmd := exec.Command("git", append([]string{"-C", path}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	// Resolve symlinks such as /var -> /private/var on macOS so that paths
	// reported by git compare equal.
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return Repo{Path: path, Name: "github.com/" + filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path)}
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return decode(t, string(b))
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestCreateAddDir(t *testing.T) {
	root := t.TempDir()
	repos := []Repo{
		{Path: "/ghq/github.com/a/foo", Name: "github.com/a/foo"},
		{Path: "/ghq/github.com/b/bar", Name: "github.com/b/bar"},
	}
	dir := filepath.Join(root, "ws")
	err := CreateAddDir(Options{
		Dir:             dir,
		Repos:           repos,
		DefaultSettings: map[string]any{"permissions": map[string]any{"additionalDirectories": []any{"/shared"}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	got := readJSON(t, filepath.Join(dir, ".claude", "settings.local.json"))
	want := decode(t, `{
		"permissions": {"additionalDirectories": ["/shared", "/ghq/github.com/a/foo", "/ghq/github.com/b/bar"]},
		"sandbox": {"filesystem": {
			"allowRead": [".", "/ghq/github.com/a/foo", "/ghq/github.com/b/bar"],
			"allowWrite": ["/ghq/github.com/a/foo", "/ghq/github.com/b/bar"]
		}}
	}`)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("settings = %v, want %v", got, want)
	}
	// Claude Code honors additionalDirectories in settings.local.json only
	// while git reports it as untracked.
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain", "--untracked-files=all").Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "?? .claude/settings.local.json") {
		t.Errorf("settings.local.json is not untracked in the workspace repository:\n%s", out)
	}

	ws := readJSON(t, filepath.Join(dir, "ws.code-workspace"))
	var paths []string
	for _, f := range ws["folders"].([]any) {
		paths = append(paths, f.(map[string]any)["path"].(string))
	}
	if want := []string{".", "/ghq/github.com/a/foo", "/ghq/github.com/b/bar"}; !slices.Equal(paths, want) {
		t.Errorf("folders = %v, want %v", paths, want)
	}

	if err := CreateAddDir(Options{Dir: dir, Repos: repos}); err == nil {
		t.Error("expected an error for an existing workspace")
	}
}

func TestCreateAddDirReadOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ws")
	repos := []Repo{{Path: "/ghq/github.com/a/foo", Name: "github.com/a/foo"}}
	if err := CreateAddDir(Options{Dir: dir, Repos: repos, ReadOnly: true}); err != nil {
		t.Fatal(err)
	}

	got := readJSON(t, filepath.Join(dir, ".claude", "settings.local.json"))
	want := decode(t, `{
		"permissions": {
			"additionalDirectories": ["/ghq/github.com/a/foo"],
			"deny": ["Edit(//ghq/github.com/a/foo/**)"]
		},
		"sandbox": {"filesystem": {
			"allowRead": [".", "/ghq/github.com/a/foo"],
			"denyWrite": ["/ghq/github.com/a/foo"]
		}}
	}`)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("settings = %v, want %v", got, want)
	}
}

func TestCreateWorktree(t *testing.T) {
	root := t.TempDir()
	foo := newRepo(t, filepath.Join(root, "ghq", "a", "foo"))
	bar := newRepo(t, filepath.Join(root, "ghq", "b", "bar"))
	// An existing branch must be checked out instead of being recreated.
	if out, err := exec.Command("git", "-C", bar.Path, "branch", "feature").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	dir := filepath.Join(root, "ws")
	if err := CreateWorktree(Options{Dir: dir, Repos: []Repo{foo, bar}, Branch: "feature"}); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"foo", "bar"} {
		out, err := exec.Command("git", "-C", filepath.Join(dir, name), "branch", "--show-current").Output()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(out)); got != "feature" {
			t.Errorf("%s: branch = %q, want feature", name, got)
		}
	}

	got := readJSON(t, filepath.Join(dir, ".claude", "settings.local.json"))
	gitDirs := []any{filepath.Join(foo.Path, ".git"), filepath.Join(bar.Path, ".git")}
	want := map[string]any{"sandbox": map[string]any{"filesystem": map[string]any{
		"allowRead":  append([]any{"."}, gitDirs...),
		"allowWrite": gitDirs,
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("settings = %v, want %v", got, want)
	}
}

func TestCreateWorktreeRollback(t *testing.T) {
	root := t.TempDir()
	foo := newRepo(t, filepath.Join(root, "ghq", "a", "foo"))
	notRepo := Repo{Path: t.TempDir(), Name: "not/a/repo"}

	dir := filepath.Join(root, "ws")
	if err := CreateWorktree(Options{Dir: dir, Repos: []Repo{foo, notRepo}, Branch: "feature"}); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("workspace directory was left behind: %v", err)
	}
	out, err := exec.Command("git", "-C", foo.Path, "worktree", "list", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(out), "worktree "); n != 1 {
		t.Errorf("worktree was not removed:\n%s", out)
	}
}

func TestDirNames(t *testing.T) {
	repos := []Repo{
		{Path: "/ghq/github.com/a/foo"},
		{Path: "/ghq/github.com/b/foo"},
		{Path: "/ghq/github.com/a/bar"},
	}
	want := []string{"a-foo", "b-foo", "bar"}
	if got := DirNames(repos); !slices.Equal(got, want) {
		t.Errorf("DirNames() = %v, want %v", got, want)
	}
}
