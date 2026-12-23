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
	"github.com/kencyke/git-drill/internal/git"
	"github.com/kencyke/git-drill/internal/proc"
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
	err := root.Run(ctx, args)
	if ctx.Err() != nil {
		// The user interrupted the command; whatever error that produced on
		// the way out is not worth reading.
		return exitInterrupted
	}
	return report(err, stderr)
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
		Description: `Run a command as "git drill <command>".

"git drill -h" prints a summary of the commands and "git drill <command> -h" the options of one command. "git drill --help" opens the manual page.`,
		Version: o.Version,
		Commands: []*cli.Command{
			manCommand(),
		},
		EnableShellCompletion:           true,
		ConfigureShellCompletionCommand: configureCompletion,
		Reader:                          o.Stdin,
		Writer:                          o.Stdout,
		ErrWriter:                       o.Stderr,
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagVerbose, Usage: "print each git command before it runs"},
		},
		// Errors are printed and turned into an exit code in one place, report.
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		OnUsageError: func(_ context.Context, cmd *cli.Command, err error, _ bool) error {
			return newUsageError(cmd, err)
		},
		Before: func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
			runner := proc.Runner{Stdin: o.Stdin, Stdout: o.Stdout, Stderr: o.Stderr}
			if cmd.Bool(flagVerbose) {
				runner.Trace = o.Stderr
			}
			return context.WithValue(ctx, gitKey{}, git.New(runner)), nil
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			if name := cmd.Args().First(); name != "" {
				return unknownCommand(cmd, name)
			}
			return cli.ShowRootCommandHelp(cmd)
		},
	}
}

const flagVerbose = "verbose"

type gitKey struct{}

// gitFrom returns the Git for the repository the user ran the command in.
// Every command action gets its Git here, so that --verbose applies to all of them.
func gitFrom(ctx context.Context) git.Git {
	g, ok := ctx.Value(gitKey{}).(git.Git)
	if !ok {
		panic("cli: gitFrom called outside a command action")
	}
	return g
}

// unknownCommand does not guess what the user meant: the library's suggestion
// is the closest name however far off, such as "completion" for "nope".
func unknownCommand(cmd *cli.Command, name string) error {
	return newUsageError(cmd, fmt.Errorf("'%s' is not a %s command", name, cmd.FullName()))
}
