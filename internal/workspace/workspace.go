// Package workspace creates a directory that bundles several repositories for
// Claude Code.
package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/pddg/gh-tws/internal/settings"
)

// Repo is a repository managed by ghq.
type Repo struct {
	// Path is the absolute path of the repository.
	Path string `json:"path"`
	// Name is the path relative to the ghq root, e.g. github.com/owner/repo.
	Name string `json:"name"`
}

// Options configures workspace creation.
type Options struct {
	// Dir is the workspace directory to create. It must not exist.
	Dir   string
	Repos []Repo
	// DefaultSettings is merged into the generated settings.local.json.
	DefaultSettings map[string]any
	// ReadOnly forbids Claude Code to modify the repositories. Only used by
	// CreateAddDir.
	ReadOnly bool
	// Branch is checked out in each worktree. Only used by CreateWorktree.
	Branch string
	// Base is the start point of a newly created branch. Empty means HEAD.
	Base string
}

// CreateAddDir creates a workspace that refers to the repositories in place
// through permissions.additionalDirectories, plus a VS Code workspace file
// that opens the workspace directory and all of the repositories.
func CreateAddDir(opts Options) (err error) {
	if err := mkdirNew(opts.Dir); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(opts.Dir)
		}
	}()
	// additionalDirectories in .claude/settings.local.json counts as a working
	// directory for permissions.blockReadsOutsideWorkingDirectories only while
	// git reports the file as untracked. Outside a git repository the file is
	// treated like repository settings and ignored, so make the workspace a
	// repository in which nothing is committed.
	if _, err := git(opts.Dir, "init", "--quiet"); err != nil {
		return err
	}

	folders := []vscodeFolder{{Path: "."}}
	for _, r := range opts.Repos {
		folders = append(folders, vscodeFolder{Name: r.Name, Path: r.Path})
	}
	generated := addDirSettings(opts.Repos, opts.ReadOnly)
	if err := writeSettings(opts.Dir, settings.Merge(opts.DefaultSettings, generated)); err != nil {
		return err
	}
	mode := ModeAddDir
	if opts.ReadOnly {
		mode = ModeReadOnly
	}
	if err := writeMetadata(opts.Dir, metadata{Mode: mode, Repos: opts.Repos}); err != nil {
		return err
	}
	mdRepos := make([]claudeMDRepo, len(opts.Repos))
	for i, r := range opts.Repos {
		mdRepos[i] = claudeMDRepo{Dir: r.Path, Name: r.Name}
	}
	if err := writeClaudeMD(opts.Dir, mode, "", mdRepos); err != nil {
		return err
	}

	name := filepath.Base(opts.Dir) + ".code-workspace"
	return writeJSON(filepath.Join(opts.Dir, name), vscodeWorkspace{Folders: folders})
}

// workspaceDir is the workspace itself in sandbox paths, which are relative to
// the project root. The sandbox does not let commands read the working
// directory when it is inside a denyRead path such as "~/", so the workspace
// is explicitly allowed.
const workspaceDir = "."

// addDirSettings spells out the sandbox access to the repositories even
// though additionalDirectories already implies it, so that the generated file
// shows what is allowed. In read-only mode, writes are denied both to the
// file-editing tools and to sandboxed commands.
func addDirSettings(repos []Repo, readOnly bool) map[string]any {
	dirs := make([]any, 0, len(repos))
	editRules := make([]any, 0, len(repos))
	for _, r := range repos {
		dirs = append(dirs, r.Path)
		// A leading "//" makes the path absolute in permission rules.
		editRules = append(editRules, "Edit(/"+r.Path+"/**)")
	}

	permissions := map[string]any{"additionalDirectories": dirs}
	filesystem := map[string]any{"allowRead": append([]any{workspaceDir}, dirs...)}
	if readOnly {
		permissions["deny"] = editRules
		filesystem["denyWrite"] = dirs
	} else {
		filesystem["allowWrite"] = dirs
	}
	return map[string]any{
		"permissions": permissions,
		"sandbox":     map[string]any{"filesystem": filesystem},
	}
}

// CreateWorktree creates a git worktree of each repository inside the
// workspace and allows the sandbox to read and write the repositories' git
// directories, which git needs for any operation in a worktree.
func CreateWorktree(opts Options) (err error) {
	if opts.Branch == "" {
		return errors.New("branch is required for worktree mode")
	}
	if err := mkdirNew(opts.Dir); err != nil {
		return err
	}
	// Worktrees added so far, removed again if a later step fails.
	var created []struct{ repo, path string }
	defer func() {
		if err != nil {
			for _, c := range created {
				// Best effort: the original error is more useful to report.
				_, _ = git(c.repo, "worktree", "remove", "--force", c.path)
			}
			os.RemoveAll(opts.Dir)
		}
	}()

	names := DirNames(opts.Repos)
	gitDirs := make([]any, 0, len(opts.Repos))
	for i, r := range opts.Repos {
		commonDir, err := git(r.Path, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err != nil {
			return err
		}
		gitDirs = append(gitDirs, commonDir)

		path := filepath.Join(opts.Dir, names[i])
		if err := addWorktree(r.Path, path, opts.Branch, opts.Base); err != nil {
			return err
		}
		created = append(created, struct{ repo, path string }{r.Path, path})
	}

	generated := map[string]any{
		"sandbox": map[string]any{
			"filesystem": map[string]any{
				"allowRead":  append([]any{workspaceDir}, gitDirs...),
				"allowWrite": gitDirs,
			},
		},
	}
	if err := writeSettings(opts.Dir, settings.Merge(opts.DefaultSettings, generated)); err != nil {
		return err
	}
	if err := writeMetadata(opts.Dir, metadata{Mode: ModeWorktree, Repos: opts.Repos}); err != nil {
		return err
	}
	mdRepos := make([]claudeMDRepo, len(opts.Repos))
	for i, r := range opts.Repos {
		mdRepos[i] = claudeMDRepo{Dir: names[i], Name: r.Name}
	}
	return writeClaudeMD(opts.Dir, ModeWorktree, opts.Branch, mdRepos)
}

// ClaudeArgs returns the arguments to start claude in a workspace with the
// given mode. Repositories referred to in place are passed with --add-dir
// because additionalDirectories in the workspace's settings.local.json does
// not count as a working directory for every permission check, such as
// permissions.blockReadsOutsideWorkingDirectories.
func ClaudeArgs(mode Mode, repos []Repo) []string {
	if mode == ModeWorktree {
		return nil
	}
	args := make([]string, 0, 2*len(repos))
	for _, r := range repos {
		args = append(args, "--add-dir", r.Path)
	}
	return args
}

func addWorktree(repo, path, branch, base string) error {
	if _, err := git(repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		_, err := git(repo, "worktree", "add", path, branch)
		return err
	}
	args := []string{"worktree", "add", "-b", branch, path}
	if base != "" {
		args = append(args, base)
	}
	_, err := git(repo, args...)
	return err
}

// DirNames returns the directory name used for each repository inside the
// workspace. The repository name is used as is unless it collides with
// another one, in which case the owner is prefixed.
func DirNames(repos []Repo) []string {
	count := map[string]int{}
	for _, r := range repos {
		count[filepath.Base(r.Path)]++
	}
	names := make([]string, len(repos))
	for i, r := range repos {
		base := filepath.Base(r.Path)
		if count[base] > 1 {
			base = filepath.Base(filepath.Dir(r.Path)) + "-" + base
		}
		names[i] = base
	}
	return names
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git -C %s %s: %w: %s", dir, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

// CheckNew returns an error if a workspace cannot be created in dir because
// something already exists there.
func CheckNew(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("%s already exists", dir)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func mkdirNew(dir string) error {
	if err := CheckNew(dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}

func writeSettings(dir string, s map[string]any) error {
	claudeDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		return err
	}
	return writeJSON(filepath.Join(claudeDir, "settings.local.json"), s)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

type vscodeWorkspace struct {
	Folders []vscodeFolder `json:"folders"`
}

type vscodeFolder struct {
	Name string `json:"name,omitempty"`
	Path string `json:"path"`
}
