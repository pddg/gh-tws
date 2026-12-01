package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// Mode is how a workspace refers to its repositories.
type Mode string

const (
	ModeAddDir   Mode = "add-dir"
	ModeReadOnly Mode = "readonly"
	ModeWorktree Mode = "worktree"
)

// metadataFile marks a directory as a workspace created by gh-tws.
const metadataFile = ".gh-tws.json"

type metadata struct {
	Mode  Mode   `json:"mode"`
	Repos []Repo `json:"repos"`
}

// Info describes an existing workspace.
type Info struct {
	Name  string
	Dir   string
	Mode  Mode
	Repos []Repo
}

func writeMetadata(dir string, m metadata) error {
	return writeJSON(filepath.Join(dir, metadataFile), m)
}

// Load reads the workspace in dir.
func Load(dir string) (*Info, error) {
	b, err := os.ReadFile(filepath.Join(dir, metadataFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s is not a workspace", dir)
	} else if err != nil {
		return nil, err
	}
	var m metadata
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", filepath.Join(dir, metadataFile), err)
	}
	return &Info{Name: filepath.Base(dir), Dir: dir, Mode: m.Mode, Repos: m.Repos}, nil
}

// List returns the workspaces under root sorted by name. Directories that
// were not created by gh-tws are skipped.
func List(root string) ([]Info, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var list []Info
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if _, err := os.Stat(filepath.Join(dir, metadataFile)); err != nil {
			continue
		}
		info, err := Load(dir)
		if err != nil {
			return nil, err
		}
		list = append(list, *info)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

// Remove deletes the workspace in dir. Worktrees inside it are removed with
// `git worktree remove` so that the repositories do not keep stale entries;
// unless force is set, this fails if a worktree has uncommitted changes.
// Branches created for the worktrees are kept.
func Remove(dir string, force bool) error {
	if _, err := Load(dir); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(dir, e.Name())
		// A worktree has a .git file pointing at the repository, whereas a
		// regular clone has a .git directory.
		if fi, err := os.Lstat(filepath.Join(path, ".git")); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		args := []string{"worktree", "remove"}
		if force {
			args = append(args, "--force")
		}
		if _, err := git(path, append(args, path)...); err != nil {
			return err
		}
	}
	return os.RemoveAll(dir)
}
