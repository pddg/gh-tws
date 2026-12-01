package picker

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
