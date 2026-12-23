// Package cli defines the git-drill command line: its commands, flags and help.
//
// Files here only translate a command line into a call. What a command does
// lives in its own package under internal/.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/urfave/cli/v3"

	"github.com/kencyke/git-drill/internal/buildinfo"
)

const rootName = "git-drill"

// Options are the process-level inputs of the command line.
type Options struct {
	Version string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
}

// Main runs the command line and returns the process exit code.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	root := New(Options{Version: buildinfo.Version(), Stdin: stdin, Stdout: stdout, Stderr: stderr})
	return report(root.Run(ctx, args), stderr)
}

// New builds the command tree.
//
// Command and flag definitions must not vary by operating system: the man page
// shipped in every release archive is generated once, on the build host.
func New(o Options) *cli.Command {
	return &cli.Command{
		Name:      rootName,
		Usage:     "extra git commands",
		UsageText: "git drill [global options] <command> [command options] [arguments]",
		Version:   o.Version,
		Reader:    o.Stdin,
		Writer:    o.Stdout,
		ErrWriter: o.Stderr,
		Suggest:   true,
		// Errors are printed and turned into an exit code in one place, report.
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		OnUsageError: func(_ context.Context, cmd *cli.Command, err error, _ bool) error {
			return newUsageError(cmd, err)
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			if name := cmd.Args().First(); name != "" {
				return unknownCommand(cmd, name)
			}
			return cli.ShowRootCommandHelp(cmd)
		},
	}
}

func unknownCommand(cmd *cli.Command, name string) error {
	err := fmt.Errorf("'%s' is not a %s command", name, cmd.FullName())
	if suggestion := cli.SuggestCommand(cmd.VisibleCommands(), name); suggestion != "" {
		err = fmt.Errorf("%w; did you mean '%s'?", err, suggestion)
	}
	return newUsageError(cmd, err)
}
