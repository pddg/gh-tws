package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestList(t *testing.T) {
	root := t.TempDir()
	repos := []Repo{{Path: "/ghq/github.com/a/foo", Name: "github.com/a/foo"}}
	for _, name := range []string{"b", "a"} {
		if err := CreateAddDir(Options{Dir: filepath.Join(root, name), Repos: repos, ReadOnly: name == "a"}); err != nil {
			t.Fatal(err)
		}
	}
	// Unrelated directories in the root must be ignored.
	if err := os.Mkdir(filepath.Join(root, "other"), 0o755); err != nil {
		t.Fatal(err)
	}

	list, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("List() returned %d workspaces, want 2", len(list))
	}
	if list[0].Name != "a" || list[0].Mode != ModeReadOnly || list[1].Name != "b" || list[1].Mode != ModeAddDir {
		t.Errorf("List() = %+v", list)
	}
	if list[0].Repos[0] != repos[0] {
		t.Errorf("repos = %+v, want %+v", list[0].Repos, repos)
	}

	if _, err := List(filepath.Join(root, "missing")); err != nil {
		t.Errorf("List() of a missing root: %v", err)
	}
}

func TestRemoveWorktree(t *testing.T) {
	root := t.TempDir()
	foo := newRepo(t, filepath.Join(root, "ghq", "a", "foo"))
	dir := filepath.Join(root, "ws")
	if err := CreateWorktree(Options{Dir: dir, Repos: []Repo{foo}, Branch: "feature"}); err != nil {
		t.Fatal(err)
	}
	dirty := filepath.Join(dir, "foo", "dirty.txt")
	if err := os.WriteFile(dirty, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Remove(dir, false); err == nil {
		t.Fatal("expected an error for a worktree with untracked files")
	}
	if _, err := os.Stat(dirty); err != nil {
		t.Fatalf("worktree was modified by a failed removal: %v", err)
	}

	if err := Remove(dir, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("workspace directory still exists: %v", err)
	}
	out, err := exec.Command("git", "-C", foo.Path, "worktree", "list", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(out), "worktree "); n != 1 {
		t.Errorf("worktree is still registered:\n%s", out)
	}
}

func TestRemoveRejectsNonWorkspace(t *testing.T) {
	dir := t.TempDir()
	if err := Remove(dir, true); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("directory was removed: %v", err)
	}
}
