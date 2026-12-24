// Package git runs the git program found on PATH and splits its
// machine-readable output.
//
// git is looked up on PATH on purpose: a wrapper placed there, for instance to
// enforce a repository's hooks, then applies to everything git-drill runs.
//
// Only output that git documents as stable is meant to be parsed: plumbing
// commands, --porcelain formats and -z. Messages written for people change
// between git versions and with the user's language.
package git

import (
	"context"
	"io"
	"slices"
	"strings"

	"github.com/kencyke/git-drill/internal/proc"
)

// Git runs git commands with a fixed working directory, environment and input.
// The zero value is not usable; create one with New. Methods that return a Git
// leave the receiver unchanged.
type Git struct {
	runner proc.Runner
	dir    string
	env    []string
	unset  []string
	stdin  io.Reader
}

// New returns a Git that runs in the current directory with the inherited
// environment, which is the repository the user invoked "git drill" in:
// git passes on what it was told with -C, --git-dir and --work-tree.
func New(runner proc.Runner) Git {
	return Git{runner: runner}
}

// In returns a Git that runs in dir, a directory of the same repository.
//
// For a directory of another repository, including another worktree and a
// submodule, use InOtherRepo.
func (g Git) In(dir string) Git {
	g.dir = dir
	return g
}

// InOtherRepo returns a Git that runs in dir and finds its repository from
// there. Variables such as GIT_DIR and GIT_INDEX_FILE, which git sets when it
// was started with --git-dir or runs a hook, would otherwise keep pointing at
// the repository git-drill was started in.
func (g Git) InOtherRepo(ctx context.Context, dir string) (Git, error) {
	out, err := g.Output(ctx, "rev-parse", "--local-env-vars")
	if err != nil {
		return Git{}, err
	}
	g.dir = dir
	g.unset = slices.Clip(g.unset)
	for name := range strings.FieldsSeq(out) {
		// Configuration given on the command line ("git -c key=value drill")
		// is the user's and still applies. git makes the same exception when
		// it runs a command in a submodule.
		if name == "GIT_CONFIG_PARAMETERS" || name == "GIT_CONFIG_COUNT" {
			continue
		}
		g.unset = append(g.unset, name)
	}
	return g, nil
}

// WithEnv returns a Git that adds the KEY=VALUE entries to git's environment.
func (g Git) WithEnv(env ...string) Git {
	g.env = append(slices.Clip(g.env), env...)
	return g
}

// WithStdin returns a Git whose commands read from stdin.
func (g Git) WithStdin(stdin io.Reader) Git {
	g.stdin = stdin
	return g
}

// StdoutToStderr returns a Git whose Run sends what git prints on its standard
// output to the user's standard error. A command whose own standard output is
// for another program to read uses it for the git commands it shows to the
// user.
func (g Git) StdoutToStderr() Git {
	g.runner.Stdout = g.runner.Stderr
	return g
}

// Output runs git and returns what it printed, without the final newline.
// git's stderr is not shown; it becomes part of the error if git fails.
func (g Git) Output(ctx context.Context, args ...string) (string, error) {
	out, err := g.runner.Output(ctx, g.command(args))
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// OutputZ runs git with arguments that make it print NUL-terminated records,
// such as -z, and returns the records.
func (g Git) OutputZ(ctx context.Context, args ...string) ([]string, error) {
	out, err := g.runner.Output(ctx, g.command(args))
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"), nil
}

// Run runs git connected to the user's terminal. Use it for commands whose
// output is for the user to read, such as push or worktree add.
func (g Git) Run(ctx context.Context, args ...string) error {
	return g.runner.Run(ctx, g.command(args))
}

func (g Git) command(args []string) proc.Command {
	return proc.Command{Name: "git", Args: args, Dir: g.dir, Env: g.env, Unset: g.unset, Stdin: g.stdin}
}
