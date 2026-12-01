package ghq

import (
	"reflect"
	"testing"

	"github.com/pddg/gh-tws/internal/workspace"
)

func TestParseList(t *testing.T) {
	paths := []string{
		"/home/u/ghq/github.com/a/foo",
		"/work/src/example.com/b/bar",
		"/elsewhere/baz",
	}
	roots := []string{"/home/u/ghq", "/work/src"}
	want := []workspace.Repo{
		{Name: "github.com/a/foo", Path: "/home/u/ghq/github.com/a/foo"},
		{Name: "example.com/b/bar", Path: "/work/src/example.com/b/bar"},
		{Name: "/elsewhere/baz", Path: "/elsewhere/baz"},
	}
	if got := ParseList(paths, roots); !reflect.DeepEqual(got, want) {
		t.Errorf("ParseList() = %v, want %v", got, want)
	}
}

func TestResolve(t *testing.T) {
	foo := workspace.Repo{Name: "github.com/owner/foo", Path: "/ghq/github.com/owner/foo"}
	bar := workspace.Repo{Name: "gitlab.com/group/sub/bar", Path: "/ghq/gitlab.com/group/sub/bar"}
	custom := workspace.Repo{Name: "git.example.com/x/y", Path: "/ghq/git.example.com/x/y"}
	after := []workspace.Repo{foo, bar, custom}

	tests := []struct {
		arg    string
		before []workspace.Repo
		want   workspace.Repo
	}{
		// Already cloned repositories are found by their reference.
		{"owner/foo", after, foo},
		{"github.com/owner/foo", after, foo},
		{"https://github.com/owner/foo.git", after, foo},
		{"https://github.com/Owner/Foo/", after, foo},
		{"git@github.com:owner/foo.git", after, foo},
		{"ssh://git@github.com/owner/foo", after, foo},
		{"https://gitlab.com/group/sub/bar", after, bar},
		// Unrecognized references fall back to the newly cloned repository.
		{"ssh://git@git.example.com:2222/x/y", []workspace.Repo{foo, bar}, custom},
	}
	for _, tt := range tests {
		got, err := Resolve(tt.arg, tt.before, after)
		if err != nil {
			t.Errorf("Resolve(%q): %v", tt.arg, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Resolve(%q) = %v, want %v", tt.arg, got, tt.want)
		}
	}

	if _, err := Resolve("ssh://git@git.example.com:2222/x/y", after, after); err == nil {
		t.Error("expected an error when the repository cannot be identified")
	}
}
