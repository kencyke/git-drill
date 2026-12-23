package cli

import (
	"fmt"

	"github.com/urfave/cli/v3"
)

// noArguments rejects positional arguments for a command that takes none.
// Without it a mistyped command line would be accepted and partly ignored.
func noArguments(cmd *cli.Command) error {
	if cmd.Args().Present() {
		return newUsageError(cmd, fmt.Errorf("unexpected argument '%s'", cmd.Args().First()))
	}
	return nil
}
