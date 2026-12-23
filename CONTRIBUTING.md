# Contributing

Bug reports and pull requests are welcome on [GitHub](https://github.com/kencyke/git-drill). For a new command or a larger change, open an issue first, so the design can be agreed before the code is written.

Report a security problem privately, as [SECURITY.md](SECURITY.md) describes.

## Making a change

1. Open the repository in its devcontainer, or install Go, git and golangci-lint in the versions `.devcontainer/devcontainer.json` names.
2. Make the change. The [Development](README.md#development) section of the README describes the layout and the steps for adding a command.
3. Add or update tests with the change: unit tests next to the code, and a scenario in `testdata/script` for anything a user can see.
4. Run `make fmt`, then `make check`. CI runs the same checks on Linux and macOS, and a pull request is merged only when they pass.

Contributions are licensed under the [MIT License](LICENSE), like the rest of the project.
