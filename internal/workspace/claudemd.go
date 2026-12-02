package workspace

import (
	"os"
	"path/filepath"
	"text/template"
)

// claudeMD tells Claude Code how the workspace is laid out and how to run
// commands in it. Commands that cd into a repository cannot be traced by the
// permission checker, which then asks for approval of every such command when
// permissions.blockReadsOutsideWorkingDirectories is on, so the instructions
// steer Claude away from cd.
var claudeMD = template.Must(template.New("CLAUDE.md").Parse(`# Workspace {{.Name}}

This workspace was created by gh-tws and bundles the following repositories.
{{- if eq .Mode "worktree"}}
Each directory is a git worktree on the branch ` + "`{{.Branch}}`" + `.

{{range .Repos}}- ` + "`{{.Dir}}/`" + `: {{.Name}}
{{end}}
## Running commands

Run every command from this workspace root. Do not ` + "`cd`" + ` into a
repository: commands that change the directory cannot be checked by the
permission system and need manual approval.

- Refer to files by paths relative to this root, e.g. ` + "`grep -rn pattern {{.Example}}/`" + `.
- Use ` + "`git -C {{.Example}} status`" + ` instead of ` + "`cd {{.Example}} && git status`" + `.
- Use the directory options of build tools, e.g. ` + "`go -C {{.Example}} test ./...`" + ` or ` + "`make -C {{.Example}}`" + `.
{{- else}}
{{- if eq .Mode "readonly"}}
They are read-only: read them for reference but never modify them.
{{- end}}

{{range .Repos}}- ` + "`{{.Dir}}`" + `: {{.Name}}
{{end}}
## Running commands

Do not ` + "`cd`" + ` into a repository: commands that change the directory
cannot be checked by the permission system and need manual approval.

- Refer to files by absolute paths, e.g. ` + "`grep -rn pattern {{.Example}}`" + `.
- Use ` + "`git -C {{.Example}} log`" + ` instead of ` + "`cd {{.Example}} && git log`" + `.
{{- if eq .Mode "add-dir"}}
- Use the directory options of build tools, e.g. ` + "`go -C {{.Example}} test ./...`" + ` or ` + "`make -C {{.Example}}`" + `.
{{- end}}

This workspace directory is an empty git repository only so that Claude Code
honors its local settings. Never commit anything to it.
{{- end}}
`))

type claudeMDRepo struct {
	// Dir is the directory of the repository, relative to the workspace for
	// worktrees and absolute otherwise.
	Dir  string
	Name string
}

func writeClaudeMD(dir string, mode Mode, branch string, repos []claudeMDRepo) error {
	f, err := os.Create(filepath.Join(dir, "CLAUDE.md"))
	if err != nil {
		return err
	}
	data := struct {
		Name    string
		Mode    Mode
		Branch  string
		Repos   []claudeMDRepo
		Example string
	}{filepath.Base(dir), mode, branch, repos, repos[0].Dir}
	if err := claudeMD.Execute(f, data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
