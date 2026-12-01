package picker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pddg/gh-tws/internal/workspace"
)

func TestSelectFetched(t *testing.T) {
	repos := []workspace.Repo{
		{Name: "github.com/a/foo", Path: "/ghq/github.com/a/foo"},
		{Name: "github.com/a/bar", Path: "/ghq/github.com/a/bar"},
		{Name: "github.com/a/baz", Path: "/ghq/github.com/a/baz"},
	}
	state := filepath.Join(t.TempDir(), "fetched")

	// Nothing has been fetched yet when fzf loads the list first.
	if got, err := SelectFetched(state, repos); err != nil || got != "" {
		t.Fatalf("SelectFetched() = %q, %v; want no actions", got, err)
	}

	if err := os.WriteFile(state, []byte("/ghq/github.com/a/baz\n/ghq/github.com/a/foo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := SelectFetched(state, repos)
	if err != nil {
		t.Fatal(err)
	}
	if want := "pos(1)+select+pos(3)+select+first"; got != want {
		t.Errorf("SelectFetched() = %q, want %q", got, want)
	}

	// The state is consumed so that later reloads do not select them again.
	if got, err := SelectFetched(state, repos); err != nil || got != "" {
		t.Errorf("second SelectFetched() = %q, %v; want no actions", got, err)
	}
}
