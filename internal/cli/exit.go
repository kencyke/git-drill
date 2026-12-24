package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/urfave/cli/v3"

	"github.com/kencyke/git-drill/internal/worktree"
)

// Exit codes. Add a command-specific code here when a command needs one that a
// caller is meant to branch on.
const (
	exitOK      = 0
	exitFailure = 1
	// exitUsage: the command line itself is wrong (unknown command or flag, missing argument).
	exitUsage = 2
	// exitUnsaved: "worktree remove" found work that would be lost with the
	// worktree, and removed nothing.
	exitUnsaved = 3
	// exitInterrupted: ended by Ctrl-C or SIGTERM; 128 + SIGINT, as shells report it.
	exitInterrupted = 130
)

const libraryUnknownHelpTopic = 3

// usageError marks an error as a mistake in the command line. command is the
// full name of the command whose help explains the correct usage.
type usageError struct {
	err     error
	command string
}

func (e *usageError) Error() string { return e.err.Error() }
func (e *usageError) Unwrap() error { return e.err }

func newUsageError(cmd *cli.Command, err error) error {
	return &usageError{err: err, command: cmd.FullName()}
}

// report prints err the way git prints its own errors and returns the exit code.
func report(err error, stderr io.Writer) int {
	if err == nil {
		return exitOK
	}
	message := fmt.Sprintf("%s: %v\n", rootName, err)
	code := exitFailure
	if usage, ok := errors.AsType[*usageError](err); ok {
		message += fmt.Sprintf("See '%s -h'.\n", usage.command)
		code = exitUsage
	}
	if unsaved, ok := errors.AsType[*worktree.UnsavedError](err); ok {
		message += fmt.Sprintf("To remove it all the same: git drill worktree remove --force %s\n", unsaved.Name)
		code = exitUnsaved
	}
	if incomplete, ok := errors.AsType[*worktree.IncompleteError](err); ok {
		if incomplete.SubmodulesPending {
			message += fmt.Sprintf("To go on: git -C %s submodule update --init --recursive\n", incomplete.Path)
		}
		message += fmt.Sprintf("To start again, first: git drill worktree remove %s\n", incomplete.Name)
	}
	// The only exit code urfave/cli picks itself is 3, for "help <unknown topic>".
	if coder, ok := errors.AsType[cli.ExitCoder](err); ok && coder.ExitCode() == libraryUnknownHelpTopic {
		code = exitUsage
	}
	// A failed write to stderr has nowhere left to be reported.
	_, _ = io.WriteString(stderr, message)
	return code
}
