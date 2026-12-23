package cli

import (
	"context"
	"io"
	"slices"

	"github.com/urfave/cli/v3"

	"github.com/kencyke/git-drill/internal/completion"
)

// configureCompletion adapts the completion command that the command-line
// library generates: its scripts complete "git-drill <TAB>" only, and users
// type "git drill <TAB>".
func configureCompletion(cmd *cli.Command) {
	cmd.Hidden = false
	cmd.Usage = "print a shell completion script"
	cmd.Description = `Prints a script that completes both "git drill <TAB>" and "git-drill <TAB>".

Completing "git drill <TAB>" also needs git's own completion for the shell to be set up.

bash, with the bash-completion package. The file must be named git-drill, because git's completion loads it by that name:

    mkdir -p ~/.local/share/bash-completion/completions
    git drill completion bash > ~/.local/share/bash-completion/completions/git-drill

zsh, for a directory that is in $fpath:

    git drill completion zsh > ~/.zfunc/_git-drill

fish:

    git drill completion fish > ~/.config/fish/completions/git-drill.fish`

	// PowerShell is left out: there is no Windows build.
	cmd.Commands = slices.DeleteFunc(cmd.Commands, func(shell *cli.Command) bool {
		return shell.Name == "pwsh"
	})
	cmd.Action = func(_ context.Context, cmd *cli.Command) error {
		if name := cmd.Args().First(); name != "" {
			return unknownCommand(cmd, name)
		}
		return cli.ShowSubcommandHelp(cmd)
	}
	for _, shell := range cmd.Commands {
		shell.Usage = "print the completion script for " + shell.Name
		print := shell.Action
		switch shell.Name {
		case "bash":
			print = appendScript(print, completion.BashGitBridge)
		case "zsh":
			print = printScript(completion.Zsh)
		}
		shell.Action = func(ctx context.Context, cmd *cli.Command) error {
			if err := noArguments(cmd); err != nil {
				return err
			}
			return print(ctx, cmd)
		}
	}
}

func appendScript(action cli.ActionFunc, script string) cli.ActionFunc {
	return func(ctx context.Context, cmd *cli.Command) error {
		if err := action(ctx, cmd); err != nil {
			return err
		}
		_, err := io.WriteString(cmd.Root().Writer, script)
		return err
	}
}

func printScript(script string) cli.ActionFunc {
	return func(_ context.Context, cmd *cli.Command) error {
		_, err := io.WriteString(cmd.Root().Writer, script)
		return err
	}
}
