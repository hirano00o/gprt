# gprt

English | [日本語](README.ja.md)

A terminal UI for GitHub pull requests. Browse, review, comment, and merge without leaving the terminal, using vim-style keys and nothing but the keyboard.

## Features

- **One list for all your pull requests** across repositories: review requests (yours and your teams'), your own PRs, PRs you are involved in, and any custom search you add. Filter with `/`, switch between open, closed, and merged.
- **PR view** with the description, labels, reviewers, CI checks, and the full conversation timeline (newest first, with each review's inline threads shown under it). Descriptions and comments are rendered as GitHub Flavored Markdown (headings, lists, tables, highlighted code blocks, links).
- **Inline images**: an image that stands alone on its line in a description or comment is drawn in the terminal with the kitty graphics protocol (kitty, Ghostty). Anywhere else, and in other terminals, it stays a `[image: alt]` placeholder.
- **Files view** with a file tree and a syntax-highlighted diff that marks the changed words within modified lines. Review threads appear inline and can be folded.
- **Reviewing**: comment on a line, a range, or a whole file; reply; resolve threads; post a comment right away or build up a pending review and submit it as Approve, Request changes, or Comment.
- **Reactions** and `@`-mention completion with the repository's users.
- **Editing and lifecycle**: edit a PR's title, description, base, labels, reviewers, and draft state; create pull requests from the TUI; merge, close, reopen, and mark a draft ready for review through `:merge`, `:close`, `:reopen`, `:ready`, each behind a confirmation.
- **Vim-style editor** for every text you write, with `:e` to jump into your `$EDITOR`. Drafts are saved as you type and survive restarts.
- **Fast and quiet**: reuses your `gh` login, caches API responses on disk, refreshes in the background, and lets you remap every navigation key.

## Installation

Requirements:

- The [`gh` CLI](https://cli.github.com/) logged in (`gh auth login`), or a `GH_TOKEN` / `GITHUB_TOKEN` environment variable. GitHub Enterprise Server works through `gh`'s host configuration.
- Go 1.27 or newer to install from source.

Prebuilt binaries for Linux, macOS, and Windows (amd64 and arm64) are attached to each [release](https://github.com/hirano00o/gprt/releases). Download the archive for your platform and put `gprt` on your `PATH`.

With Nix (flakes enabled):

```sh
nix run github:hirano00o/gprt          # try it without installing
nix profile add github:hirano00o/gprt  # install into your profile
```

In a NixOS or Home Manager configuration, add this repository as a flake input and use `inputs.gprt.packages.<system>.default`. Append a tag or commit to pin a version, for example `github:hirano00o/gprt/v0.1.0`.

Or install from source:

```sh
go install github.com/hirano00o/gprt/cmd/gprt@latest
```

Or build from a checkout:

```sh
git clone https://github.com/hirano00o/gprt.git
cd gprt
go build ./cmd/gprt
```

## Usage

```sh
gprt
```

The list on the left shows your pull requests. Move with `j`/`k`, open one with `Enter` (the list hides to give it the full width; `Ctrl-w h` brings it back), and switch between the **PR** tab and the **Files** tab with `gt`/`gT`. Press `?` at any time for the key reference, `:` for commands, and `q` to quit. The filter syntax (`repo:`, `author:`, …), every `:` command, and the keys inside dialogs and forms are described in [docs/USAGE.md](docs/USAGE.md).

| Flag | Effect |
|------|--------|
| `--config <path>` | Use this file instead of the default `config.yaml` |
| `--debug` | Write a debug log to `~/.local/state/gprt/gprt.log` (also `GPRT_DEBUG=1`) |
| `--version` | Print the version and exit |

## Configuration

Configuration is optional. `gprt` reads `~/.config/gprt/config.yaml` (or `$XDG_CONFIG_HOME/gprt/config.yaml`; `GPRT_CONFIG_DIR` overrides the directory). Every key may be omitted.

```yaml
host: github.com          # GitHub host; defaults to gh's default host
refresh_interval: 5m      # background refresh of the list and the open PR
icons: unicode            # unicode | nerd (Nerd Font glyphs)
editor: ""                # command for :e; defaults to $EDITOR, then vim
browser: ""               # command for o; defaults to $BROWSER, then the OS default
highlight_style: github-dark  # any chroma style name
image_protocol: auto      # auto | kitty | none; draw images with the kitty graphics protocol
tab_width: 4
cache:
  memory_mb: 64           # in-memory cache budget, MiB (1-1048576)
  disk_mb: 512            # on-disk cache budget, MiB (1-1048576); enforced at startup
  max_age_days: 30        # entries unused for longer are removed at startup (1-36500)
diff:
  wrap: false             # true wraps long diff lines instead of truncating them (toggle with w)
  layout: unified         # unified | split (side by side); toggle with s
list:
  state: open             # open | closed | merged | all
  sections:               # extra search sections, appended to the built-in ones
    - name: Backend
      query: "org:acme label:backend"
keys:                     # remap any action (vim notation); see docs/KEYBINDINGS.md for the IDs
  global.toggle_list: "<C-w>o"
  diff.comment: "c"
  pr.submit: "S"
```

With `image_protocol: auto`, images are drawn when the environment indicates kitty or Ghostty (`KITTY_WINDOW_ID`, `GHOSTTY_RESOURCES_DIR`, `TERM`, or `TERM_PROGRAM`); `none` always leaves the text placeholder. Inside tmux, add `set -g allow-passthrough on` to your `tmux.conf`, or the images never reach the terminal. The terminal type must also offer 256 colours (`TERM=tmux-256color`, `xterm-256color`, or kitty's and Ghostty's own), and `NO_COLOR` turns images off, since an image's id is carried by a colour. Images are downloaded without your GitHub token.

`editor` and `browser` are split with shell quoting; `$VAR` and `~` are expanded, globs are not. `GPRT_BROWSER` takes precedence over the `browser` setting.

Other directories: cached API responses live in `~/.cache/gprt`, drafts and logs in `~/.local/state/gprt`.

## Keybindings

All keys below except the editor's own can be remapped. The full reference, including action IDs, is in [docs/KEYBINDINGS.md](docs/KEYBINDINGS.md).

### General

| Key | Action |
|-----|--------|
| `j` / `k`, `gg` / `G`, `Ctrl-d` / `Ctrl-u`, `PageDown` / `PageUp` (`Ctrl-f` / `Ctrl-b`) | Move down / up, top / bottom, half page, full page |
| `gt` / `gT` (also `Ctrl-l` / `Ctrl-h`) | Next / previous tab |
| `Ctrl-w h` / `Ctrl-w l` | Focus the previous / next pane |
| `Ctrl-w o` | Show or hide the PR list |
| `o` | Open the current item in the browser |
| `R` | Reload, ignoring the cache |
| `:` | Command line: `:merge`, `:close`, `:reopen`, `:ready`, `:reload`, `:messages`, `:help`, `:q` / `:quit`; `Up` / `Down` recall history ([details](docs/USAGE.md#commands)) |
| `?` | Help (`/` inside it searches the binding list, `n` / `N` cycle matches) |
| `q`, `Ctrl-c` | Close the open dialog, or quit |

### PR list

| Key | Action |
|-----|--------|
| `Enter`, `l` | Open the pull request and hide the list (`Ctrl-w h` or `Ctrl-w o` shows it again) |
| `/` | Filter the list as you type, with `repo:`, `author:`, `reviewer:`, `label:`, `state:` or free text (`Enter` keeps, `Esc` clears; [syntax](docs/USAGE.md#filtering-the-list)) |
| `n` | Create a pull request |

### PR tab

| Key | Action |
|-----|--------|
| `c` | New comment (on a review thread: reply) |
| `r` / `x` | On a review thread: reply / resolve or unresolve |
| `e` / `d` | Edit / delete your own comment (also in a review thread); `e` on the description edits it |
| `a` | Add or remove a reaction (also on a review thread's comment) |
| `gx` | Open a URL written in the block (a menu when there are several) |
| `y` | Open the block's text read-only; select with `v`/`V`, copy with `y` |
| `E` | Edit title, body, base branch, labels, reviewers, draft |
| `S` | Submit a review: Approve, Request changes, or Comment |
| `p` | Pending review comments and saved drafts |
| `t` | Review threads, sorted by path and line (`Enter` jumps to it in the Files tab) |

### Files tab

| Key | Action |
|-----|--------|
| `Enter`, `l` | Open the file under the cursor (in the tree) |
| `h` | Collapse the directory, or go to its parent (in the tree; fixed) |
| `K` / `J` | Go to the parent / the last child (in the tree; fixed) |
| `Enter` | On a collapsed region (`⋯ N lines hidden ⋯`), expand it |
| `Ctrl-w t` | Show or hide the file tree |
| `V` | Select lines for a range comment (`V` again or `Esc` cancels) |
| `c` | Comment on the line or the selection; on a thread, reply |
| `C` | Comment on the whole file |
| `r` | Reply to the thread |
| `x` | Resolve or unresolve the thread |
| `e` / `d` | Edit / delete your own review comment |
| `a` | Add or remove a reaction |
| `za` / `zR` / `zM` | Fold the thread / unfold all / fold all |
| `]c` / `[c` | Next / previous thread, crossing into the next / previous file that has one |
| `]f` / `[f` | Next / previous file |
| `zh` / `zl` | Scroll horizontally |
| `w` | Toggle line wrapping |
| `s` | Toggle the side-by-side (split) layout |
| `h` / `l` | Put the cursor on the old / new column (split layout) |
| `/` | Search the diff across every changed file (regexp, smartcase; `Enter` runs it, `Esc` cancels or clears the highlight) |
| `n` / `N` | Next / previous search match, wrapping with a toast |

`E`, `S`, `p`, and `t` work here too.

### Editor

| Key | Action |
|-----|--------|
| `i` `a` `I` `A` `o` `O` | Enter insert mode |
| `Esc` | Back to normal mode |
| `h` `j` `k` `l` `w` `b` `e` `0` `^` `$` `gg` `G` | Motions, with counts |
| `x` `dd` `dw` `cc` `cw` `yy` `p` `P` `J` … | Delete, change, yank, paste, join |
| `u` / `Ctrl-r` | Undo / redo |
| `v` / `V` | Visual / visual line selection |
| `@` | Mention completion: `Ctrl-n` / `Ctrl-p` to move, `Tab` or `Enter` to accept |
| `:w`, `Ctrl-s` | Send |
| `:q` / `:q!` | Close, keeping / discarding the draft |
| `:e` | Edit the text in your `$EDITOR` |

Sending a line, range, or file comment asks whether to post it as a single comment or add it to a pending review, the same choice GitHub offers. Confirmation dialogs start on **Cancel**; press `Tab` and then `Enter` to confirm.

## Contributing

Bug reports and pull requests are welcome.

```sh
go test -race ./...
go vet ./...
golangci-lint run ./...
```

Tests in `internal/store` and `internal/ui` start with `t.Parallel()`. A test that overwrites a package-level variable stays serial instead, with a comment naming the variable.

Integration tests that run the real terminal screen against libghostty-vt sit behind the `ghostty` build tag and need Zig 0.17.x and pkg-config:

```sh
pkg_config_env="$(./scripts/build-libghostty-vt.sh)" && export "$pkg_config_env"
go test -race -tags ghostty ./internal/ui -run Ghostty
```

After changing `go.mod` or `go.sum`, run `./scripts/update-vendor-hash.sh` (needs Nix) to refresh `vendorHash` in `flake.nix`. Dependabot pull requests get this commit automatically.

The architecture is described in [docs/DESIGN.md](docs/DESIGN.md), the feature list with its status in [docs/REQUIREMENTS.md](docs/REQUIREMENTS.md), and every key with its action ID in [docs/KEYBINDINGS.md](docs/KEYBINDINGS.md).

## License

MIT. See [LICENSE](LICENSE).
