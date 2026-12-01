package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestClaudeMD(t *testing.T) {
	root := t.TempDir()
	foo := newRepo(t, filepath.Join(root, "ghq", "a", "foo"))
	bar := Repo{Path: "/ghq/github.com/b/bar", Name: "github.com/b/bar"}

	tests := []struct {
		name    string
		create  func(dir string) error
		want    []string
		notWant []string
	}{
		{
			name: "worktree",
			create: func(dir string) error {
				return CreateWorktree(Options{Dir: dir, Repos: []Repo{foo}, Branch: "feature"})
			},
			want: []string{
				"git worktree on the branch `feature`",
				"- `foo/`: " + foo.Name,
				"`grep -rn pattern foo/`",
				"`git -C foo status`",
			},
		},
		{
			name:   "add-dir",
			create: func(dir string) error { return CreateAddDir(Options{Dir: dir, Repos: []Repo{bar}}) },
			want: []string{
				"- `/ghq/github.com/b/bar`: github.com/b/bar",
				"`git -C /ghq/github.com/b/bar log`",
				"`go -C /ghq/github.com/b/bar test ./...`",
			},
			notWant: []string{"read-only"},
		},
		{
			name: "readonly",
			create: func(dir string) error {
				return CreateAddDir(Options{Dir: dir, Repos: []Repo{bar}, ReadOnly: true})
			},
			want:    []string{"They are read-only", "`git -C /ghq/github.com/b/bar log`"},
			notWant: []string{"go -C", "make -C"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(root, tt.name)
			if err := tt.create(dir); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
			if err != nil {
				t.Fatal(err)
			}
			md := string(b)
			for _, w := range append(tt.want, "# Workspace "+tt.name, "Do not `cd`") {
				if !strings.Contains(md, w) {
					t.Errorf("CLAUDE.md does not contain %q:\n%s", w, md)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(md, w) {
					t.Errorf("CLAUDE.md contains %q:\n%s", w, md)
				}
			}
		})
	}
}

func TestClaudeArgs(t *testing.T) {
	repos := []Repo{{Path: "/ghq/a"}, {Path: "/ghq/b"}}
	want := []string{"--add-dir", "/ghq/a", "--add-dir", "/ghq/b"}
	for _, mode := range []Mode{ModeAddDir, ModeReadOnly} {
		if got := ClaudeArgs(mode, repos); !slices.Equal(got, want) {
			t.Errorf("ClaudeArgs(%s) = %q, want %q", mode, got, want)
		}
	}
	// Worktrees are inside the workspace, which is the working directory.
	if got := ClaudeArgs(ModeWorktree, repos); len(got) != 0 {
		t.Errorf("ClaudeArgs(worktree) = %q, want none", got)
	}
}
