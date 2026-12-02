# gh-tws

ghq で管理しているリポジトリを fzf で複数選んで、Claude Code 用の workspace ディレクトリにまとめる gh CLI extension です。

## 必要なもの

- [ghq](https://github.com/x-motemen/ghq)
- git

fzf はライブラリとして組み込んでいるため、別途インストールは不要です。`FZF_DEFAULT_OPTS` は反映されます(`--tmux` などのポップアップ表示は無効化されます)。

## インストール

```sh
gh extension install pddg/gh-tws
```

ローカルでビルドしてインストールする場合:

```sh
go build -o gh-tws .
gh extension install .
```

## 使い方

```sh
gh tws create [flags] <name>   # workspace を作成
gh tws list                    # workspace の一覧
gh tws cd [name]               # workspace のパスを表示
gh tws rm [flags] [name...]    # workspace を削除
```

`cd` と `rm` は名前を省略すると fzf で workspace を選べます(`rm` は SPACE で複数選択可)。

### create

fzf でリポジトリを絞り込み、SPACE で選択・解除、ENTER で workspace を作成します。

まだ取得していないリポジトリは、fzf の画面で CTRL-O を押すと追加できます。URL や `owner/repo` を 1 行に 1 つずつ入力し、空行で確定すると `ghq get` で取得して一覧に戻ります。取得したリポジトリは選択済みになり、それまでの選択も保持されます。
workspace は `<workspace_root>/<name>` に作られます(デフォルトは `~/tws/<name>`)。

| フラグ | 説明 |
| --- | --- |
| `-r`, `--readonly` | readonly モードで作成する |
| `-w`, `--worktree` | worktree モードで作成する |
| `-b`, `--branch` | worktree でチェックアウトするブランチ(デフォルトは `<name>`)。なければ作成する |
| `--base` | ブランチを新規作成するときの起点(デフォルトは各リポジトリの HEAD) |
| `-l`, `--launch` | 作成後に workspace で `claude` を起動する |

どのモードでも、workspace には構成と作業方法を書いた `CLAUDE.md` を生成します。リポジトリに `cd` せず、パス指定や `git -C` / `go -C` / `make -C` を使うよう指示しています。`cd` を含むコマンドは permission の判定で追跡できず、`permissions.blockReadsOutsideWorkingDirectories` が有効な環境では毎回確認を求められるためです。

### add-dir モード(デフォルト)

選んだリポジトリをその場で参照します。

```
~/tws/<name>/
├── .git/                         # 空の git リポジトリ(下記参照)
├── .claude/settings.local.json   # permissions.additionalDirectories に各リポジトリ
├── CLAUDE.md
└── <name>.code-workspace         # workspace ディレクトリと各リポジトリを開く
```

`permissions.blockReadsOutsideWorkingDirectories` の判定で `.claude/settings.local.json` の `additionalDirectories` が作業ディレクトリとして扱われるのは、git がこのファイルを untracked と報告する場合だけです。git リポジトリの外ではリポジトリの設定とみなされて無視され、リポジトリ内に `cd` したコマンドが毎回ブロックされます。そのため workspace ディレクトリを `git init` しています。何もコミットしないでください。

念のため、`--launch` では `claude --add-dir <repo>...` で起動します。作成時に表示されるコマンドも同じです。

`additionalDirectories` に入れたディレクトリは sandbox でも読み書き可能になりますが、生成される設定には `sandbox.filesystem.allowRead` / `allowWrite` も明示的に書き出します。 また、`sandbox.filesystem.denyRead` に `~/` などを指定していても workspace 自身を読めるよう、`allowRead` には `.`(workspace ディレクトリ)も含めます。

### readonly モード

add-dir モードと同じ構成で、リポジトリへの書き込みを禁止します。

- `permissions.deny` に `Edit(//<repo>/**)` を追加し、ファイル編集ツールでの変更を禁止
- `sandbox.filesystem.allowRead` に各リポジトリ、`denyWrite` に各リポジトリを追加

### worktree モード

各リポジトリから `git worktree add` で worktree を作ります。

```
~/tws/<name>/
├── .claude/settings.local.json   # sandbox.filesystem.allowRead / allowWrite に各リポジトリの .git
├── CLAUDE.md
├── foo/                          # worktree
└── bar/                          # worktree
```

worktree での git 操作は元リポジトリの `.git` を読み書きするため、それを sandbox の読み書き許可に追加します。workspace 自身(`.`)も `allowRead` に含めます。
同名のリポジトリを選んだ場合は `owner-repo` というディレクトリ名になります。
VS Code ではこのディレクトリをそのまま開いてください。

### cd

コマンドからシェルのカレントディレクトリは変えられないため、パスを表示します。`cd` と組み合わせて使ってください。

```sh
cd "$(gh tws cd)"

# シェル関数にしておくと便利です
tws() { local dir; dir=$(gh tws cd "$@") && cd "$dir"; }
```

### rm

確認のうえ workspace ディレクトリを削除します。

| フラグ | 説明 |
| --- | --- |
| `-y`, `--yes` | 確認せずに削除する |
| `-f`, `--force` | 未コミットの変更がある worktree も削除する |

worktree は `git worktree remove` で削除するため、元リポジトリに worktree の情報は残りません。worktree 用に作ったブランチは残ります。
add-dir / readonly モードで参照しているリポジトリには触れません。

workspace のディレクトリには作成時の情報を `.gh-tws.json` として保存しており、`list` / `cd` / `rm` はこのファイルがあるディレクトリだけを workspace として扱います。

## 設定

`~/.config/gh-tws/config.json`(`$XDG_CONFIG_HOME` があればそちら)

```json
{
  "workspace_root": "~/tws",
  "settings": {
    "sandbox": { "enabled": true }
  }
}
```

- `workspace_root`: workspace を作るディレクトリ
- `settings`: 生成する `settings.local.json` にマージする内容。オブジェクトは再帰的にマージされ、配列は重複を除いて連結されます

## リリース

`VERSION` ファイルのバージョンを手で上げて main にマージすると、`v<VERSION>` のタグがまだ存在しない場合に限り、release workflow がタグを打ってバイナリ付きのリリースを作成します。`-` を含むバージョン(例: `0.2.0-rc.1`)は pre-release になります。

リリースのバイナリには [artifact attestation](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations) を付けています。ダウンロードしたバイナリは次のように検証できます。

```sh
gh attestation verify <binary> --repo pddg/gh-tws
```
