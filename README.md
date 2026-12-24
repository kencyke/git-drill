# git-drill

Extra git commands in a single binary. Once `git-drill` is on `PATH`, git runs it as `git drill`.

## Install

```sh
curl --proto '=https' --tlsv1.2 -fsSL https://raw.githubusercontent.com/kencyke/git-drill/main/scripts/install.sh | sh
```

This installs the binary, the manual page and the shell completions under `~/.local`, for Linux and macOS on amd64 and arm64. The download is checked against the release's `checksums.txt`.

| Variable | Meaning | Default |
|---|---|---|
| `GIT_DRILL_PREFIX` | directory to install under | `~/.local` |
| `GIT_DRILL_VERSION` | release to install, such as `v1.2.3` | the latest release |

The same files are in the `git-drill_<os>_<arch>.tar.gz` archives on the [releases page](https://github.com/kencyke/git-drill/releases), to place by hand:

| In the archive | Goes to |
|---|---|
| `git-drill` | `<prefix>/bin/git-drill` |
| `man/man1/git-drill.1` | `<prefix>/share/man/man1/git-drill.1` |
| `completions/git-drill.bash` | `<prefix>/share/bash-completion/completions/git-drill` |
| `completions/git-drill.zsh` | a directory in `$fpath`, as `_git-drill` |
| `completions/git-drill.fish` | `<prefix>/share/fish/vendor_completions.d/git-drill.fish` |

With Go, `go install github.com/kencyke/git-drill@latest` installs the binary alone. It can print the other files itself:

```sh
mkdir -p ~/.local/share/man/man1
git drill man > ~/.local/share/man/man1/git-drill.1
git drill completion bash   # or zsh, fish; `git drill completion -h` says where each goes
```

## Commands

### `git drill worktree`

`git worktree add` leaves the submodules of the new worktree unpopulated and gives it none of the files that git ignores, such as `.env`. And git removes a worktree that has submodules only with `--force`, which also turns off its check for changes.

```sh
cd "$(git drill worktree add fix-login)"   # branch fix-login, created from HEAD if it does not exist
git drill worktree add review origin/main --detach
git drill worktree remove fix-login
```

| Command | Does |
|---|---|
| `git drill worktree add <name> [<commit-ish>]` | creates the worktree as `git worktree add` does, with `-b`, `-B` and `--detach`, copies the ignored files it needs and checks out the submodules, recursively |
| `git drill worktree remove <name>` | removes the worktree and keeps its branch, unless work would be lost with it |

The worktrees are kept in `.worktrees` in the main working tree, wherever the commands are run. The configuration variable `drill.worktreeDir` names another directory. If the directory is inside the main working tree and git does not ignore it, `add` lists it in `.git/info/exclude`.

The ignored files that `add` copies are those that match a pattern in `.worktreeinclude`, a file in the syntax of `.gitignore` at the top of the working tree the command is run in. Other tools that create worktrees read the same file. git does the matching, and a file is copied only if git ignores it, so `.worktreeinclude` can be committed:

```gitignore
.env
config/secrets.json
```

`add` prints the path of the worktree on standard output and everything else on standard error. Setup that is the project's own, such as installing dependencies, is left to the caller.

`remove` lists what would be lost and exits with status 3 if the worktree, or one of its submodules, has uncommitted changes or untracked files, if a submodule has commits that are on none of its remotes or has stashes, or if the worktree has commits on a detached HEAD that are on no branch, tag or remote. A submodule of a worktree has a repository of its own, which goes with the worktree. `--force` removes the worktree all the same. Ignored files do not count.

## Help

| Command | Shows |
|---|---|
| `git drill -h` | the list of commands |
| `git drill <command> -h` | the options of one command |
| `git drill --help` | the manual page |

`git drill --help` is answered by git itself, which runs `man git-drill`. It reports `No manual entry for git-drill` until the manual page is installed. man finds the page without configuration when it is in `<prefix>/share/man` and `<prefix>/bin` is on `PATH`.

Completion of `git drill <TAB>` builds on git's own completion for the shell, so that has to be set up as well.

## Development

The devcontainer has everything needed: Go, git and golangci-lint.

| Command | Does |
|---|---|
| `make build` | builds `build/bin/git-drill` |
| `make check` | lint, tests with the race detector, govulncheck |
| `make fmt` | formats the code |
| `make snapshot` | builds the release archives into `dist/` without publishing |
| `make snapshot-test` | installs from `dist/` with `scripts/install.sh` and checks the result |

### Layout

| Path | Holds |
|---|---|
| `main.go` | the entry point |
| `internal/cli` | the command line: one file per command, which only reads flags and arguments |
| `internal/worktree` | what `git drill worktree` does |
| `internal/git` | running git and splitting its machine-readable output |
| `internal/proc` | starting processes; the only package that imports `os/exec` |
| `internal/manpage` | rendering the manual page from the command definitions |
| `internal/completion` | the parts of the completion scripts that make `git drill <TAB>` work |
| `internal/testutil/gittest` | git repositories for tests, isolated from the machine's configuration |
| `testdata/script` | end-to-end tests that run `git drill ...` through git |

golangci-lint enforces two import rules: only `internal/proc` imports `os/exec`, and only `internal/cli` and `internal/manpage` import the command-line library.

### Adding a command

1. Put what the command does in its own package under `internal/`. It takes a `git.Git` and plain values, not the command-line library's types.
2. Add `internal/cli/cmd_<name>.go` with the command definition, and list it in `New` in `internal/cli/root.go`. Its action gets the `git.Git` from `gitFrom(ctx)`, which is what makes `--verbose` apply.
3. Write `Usage`, `ArgsUsage` and `Description` in the definition. `-h` and the manual page are both generated from them. A command without `ArgsUsage` rejects arguments.
4. Run `go test ./internal/cli -update` and review the diff of `internal/cli/testdata/git-drill.1`, the manual page as users get it.
5. Add a scenario in `testdata/script`.

Command and flag definitions must be the same on every operating system: the manual page in the release archives is generated once, on the build host.

### Releasing

Pushing a tag that starts with `v` runs `.github/workflows/release.yml`. Its `build` job builds the archives with goreleaser into a draft GitHub release. Its `publish` job, which runs no code of the project, attests which commit each archive was built from and then publishes the release. A tag with a pre-release part, such as `v1.2.3-rc.1`, is published as a pre-release.

The release stays a draft until the attestation exists. If `publish` fails, run that job again: it uses the draft as it is. Running `build` again replaces the draft. [SECURITY.md](SECURITY.md#checking-a-download) says how to check a download against the attestation.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). To report a vulnerability, see [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
