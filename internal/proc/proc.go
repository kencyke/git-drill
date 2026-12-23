// Package proc starts external programs. It is the only package that imports
// os/exec, so every child process is traced, cancelled and given its
// environment the same way.
package proc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// waitAfterInterrupt is how long an interrupted child gets to exit before it is killed.
const waitAfterInterrupt = 10 * time.Second

// Command describes one program invocation.
type Command struct {
	Name string
	Args []string
	// Dir is the working directory; empty means the current one.
	Dir string
	// Env holds KEY=VALUE entries added to the inherited environment.
	Env []string
	// Unset names variables removed from the inherited environment.
	Unset []string
	// Stdin is the input of the program. If nil, Run falls back to the
	// Runner's Stdin and Output gives the program no input.
	Stdin io.Reader
}

// Runner starts programs on behalf of one invocation of git-drill.
type Runner struct {
	// Stdin, Stdout and Stderr are what Run connects a program to.
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Trace, if set, receives one line per program started.
	Trace io.Writer
}

// Error reports a program that could not be started or exited unsuccessfully.
type Error struct {
	Name string
	Args []string
	Dir  string
	// ExitCode is -1 if the program did not start or was ended by a signal.
	ExitCode int
	// Stderr is what the program wrote to stderr. It is empty for Run, which
	// lets the program write to the user directly.
	Stderr string
	Err    error
}

func (e *Error) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "`%s`", commandLine(e.Name, e.Args))
	if e.Dir != "" {
		fmt.Fprintf(&b, " in %s", e.Dir)
	}
	if _, exited := errors.AsType[*exec.ExitError](e.Err); exited && e.ExitCode >= 0 {
		fmt.Fprintf(&b, " exited with %d", e.ExitCode)
	} else {
		fmt.Fprintf(&b, " failed: %v", e.Err)
	}
	if stderr := strings.TrimSpace(e.Stderr); stderr != "" {
		fmt.Fprintf(&b, ": %s", stderr)
	}
	return b.String()
}

func (e *Error) Unwrap() error { return e.Err }

// Output runs the program and returns what it wrote to stdout. Its stderr is
// not shown; it becomes part of the error if the program fails.
func (r Runner) Output(ctx context.Context, c Command) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := r.prepare(ctx, c)
	cmd.Stdin = c.Stdin
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, newError(c, cmd, err, stderr.String())
	}
	return stdout.Bytes(), nil
}

// Run runs the program connected to the Runner's streams, so the user sees its
// output as it is produced and can answer its prompts.
func (r Runner) Run(ctx context.Context, c Command) error {
	cmd := r.prepare(ctx, c)
	cmd.Stdin = c.Stdin
	if cmd.Stdin == nil {
		cmd.Stdin = r.Stdin
	}
	cmd.Stdout = r.Stdout
	cmd.Stderr = r.Stderr
	if err := cmd.Run(); err != nil {
		return newError(c, cmd, err, "")
	}
	return nil
}

func (r Runner) prepare(ctx context.Context, c Command) *exec.Cmd {
	if r.Trace != nil {
		// Tracing is diagnostic output; failing to write it must not fail the command.
		_, _ = fmt.Fprintln(r.Trace, traceLine(c))
	}
	// The program name and arguments are built by this module, never by a shell.
	cmd := exec.CommandContext(ctx, c.Name, c.Args...) //nolint:gosec // G204: running caller-chosen programs is this package's purpose
	cmd.Dir = c.Dir
	if len(c.Env) > 0 || len(c.Unset) > 0 {
		cmd.Env = environment(os.Environ(), c.Unset, c.Env)
	}
	// On cancellation ask the program to stop, as Ctrl-C in a terminal would,
	// rather than killing it mid-write.
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = waitAfterInterrupt
	return cmd
}

func newError(c Command, cmd *exec.Cmd, err error, stderr string) *Error {
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return &Error{Name: c.Name, Args: c.Args, Dir: c.Dir, ExitCode: code, Stderr: stderr, Err: err}
}

// environment returns base without the variables named in unset, followed by add.
func environment(base, unset, add []string) []string {
	env := make([]string, 0, len(base)+len(add))
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if !slices.Contains(unset, name) {
			env = append(env, entry)
		}
	}
	return append(env, add...)
}

func traceLine(c Command) string {
	var b strings.Builder
	b.WriteString("+ ")
	for _, entry := range c.Env {
		name, value, _ := strings.Cut(entry, "=")
		b.WriteString(name + "=" + quote(value) + " ")
	}
	b.WriteString(commandLine(c.Name, c.Args))
	if c.Dir != "" {
		b.WriteString("  # in " + c.Dir)
	}
	return b.String()
}

func commandLine(name string, args []string) string {
	words := make([]string, 0, 1+len(args))
	words = append(words, quote(name))
	for _, arg := range args {
		words = append(words, quote(arg))
	}
	return strings.Join(words, " ")
}

// quote renders a word so that pasting it into a POSIX shell gives the same word.
func quote(word string) string {
	const safe = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789%+,-./:=@_^"
	if word != "" && strings.Trim(word, safe) == "" {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}
