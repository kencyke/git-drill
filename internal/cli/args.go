package cli

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

// validateArguments rejects positional arguments that a command would
// otherwise ignore. It is set on the root and applies to every command: one
// that takes arguments says so by documenting them in ArgsUsage.
//
// It does not guess what a user meant by an unknown command: the library's
// suggestion is the closest name however far off, such as "completion" for
// "nope".
func validateArguments(_ context.Context, cmd *cli.Command) error {
	if cmd.ArgsUsage != "" || !cmd.Args().Present() {
		return nil
	}
	name := cmd.Args().First()
	if len(cmd.VisibleCommands()) > 0 {
		return newUsageError(cmd, fmt.Errorf("'%s' is not a %s command", name, cmd.FullName()))
	}
	return newUsageError(cmd, fmt.Errorf("unexpected argument '%s'", name))
}
