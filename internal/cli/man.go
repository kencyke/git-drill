package cli

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/kencyke/git-drill/internal/manpage"
)

func manCommand() *cli.Command {
	return &cli.Command{
		Name:  "man",
		Usage: "print the manual page",
		Description: `Prints the git-drill(1) manual page in roff format.

"git drill --help" is answered by git, which runs "man git-drill". That works once the page is where man looks for it. To install it for the current user:

    mkdir -p ~/.local/share/man/man1
    git drill man > ~/.local/share/man/man1/git-drill.1`,
		Action: func(_ context.Context, cmd *cli.Command) error {
			if err := noArguments(cmd); err != nil {
				return err
			}
			_, err := cmd.Root().Writer.Write(manpage.Render(cmd.Root()))
			return err
		},
	}
}
