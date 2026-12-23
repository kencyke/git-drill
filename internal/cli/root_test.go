package cli

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/kencyke/git-drill/internal/testutil/gittest"
)

// run executes the command line in-process and returns what a caller of the binary would see.
func run(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := New(Options{Version: "v0.0.0-test", Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut})
	err := root.Run(context.Background(), append([]string{rootName}, args...))
	code = report(err, &errOut)
	return out.String(), errOut.String(), code
}

func TestExitCodes(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "no arguments shows help", args: nil, wantCode: exitOK, wantStdout: "USAGE:"},
		{name: "help flag", args: []string{"-h"}, wantCode: exitOK, wantStdout: "git drill [global options]"},
		{name: "version", args: []string{"--version"}, wantCode: exitOK, wantStdout: "git-drill version v0.0.0-test\n"},
		{name: "unknown command", args: []string{"nope"}, wantCode: exitUsage, wantStderr: "git-drill: 'nope' is not a git-drill command\nSee 'git-drill -h'.\n"},
		{name: "unknown flag", args: []string{"--nope"}, wantCode: exitUsage, wantStderr: "See 'git-drill -h'.\n"},
		{name: "unknown help topic", args: []string{"help", "nope"}, wantCode: exitUsage, wantStderr: "No help topic for 'nope'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, code := run(t, tt.args...)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %q)", code, tt.wantCode, stderr)
			}
			if !strings.Contains(stdout, tt.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", stdout, tt.wantStdout)
			}
			if !strings.Contains(stderr, tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tt.wantStderr)
			}
			if tt.wantCode == exitOK && stderr != "" {
				t.Errorf("stderr = %q, want it empty on success", stderr)
			}
			if tt.wantCode != exitOK && stdout != "" {
				t.Errorf("stdout = %q, want it empty on failure", stdout)
			}
		})
	}
}

// The probe stands in for a real command: it asks git one question through the
// Git every command action receives.
func runWithProbe(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := New(Options{Version: "v0.0.0-test", Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut})
	root.Commands = append(root.Commands, &cli.Command{
		Name: "probe",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			top, err := gitFrom(ctx).Output(ctx, "rev-parse", "--show-toplevel")
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.Root().Writer, top)
			return err
		},
	})
	err := root.Run(context.Background(), append([]string{rootName}, args...))
	code = report(err, &errOut)
	return out.String(), errOut.String(), code
}

func TestCommandsRunGitInTheCurrentRepository(t *testing.T) {
	repo := gittest.NewRepo(t)
	t.Chdir(repo.Dir)

	stdout, stderr, code := runWithProbe(t, "probe")

	if code != exitOK || stdout != repo.Dir+"\n" || stderr != "" {
		t.Errorf("stdout = %q, stderr = %q, exit code = %d", stdout, stderr, code)
	}
}

func TestVerboseTracesGitCommands(t *testing.T) {
	repo := gittest.NewRepo(t)
	t.Chdir(repo.Dir)

	for _, args := range [][]string{{"--verbose", "probe"}, {"probe", "--verbose"}} {
		stdout, stderr, code := runWithProbe(t, args...)

		if code != exitOK || stdout != repo.Dir+"\n" {
			t.Errorf("%v: stdout = %q, exit code = %d", args, stdout, code)
		}
		if want := "+ git rev-parse --show-toplevel\n"; stderr != want {
			t.Errorf("%v: stderr = %q, want %q", args, stderr, want)
		}
	}
}

func TestGitFailureIsReportedOnce(t *testing.T) {
	gittest.Isolate(t)
	t.Chdir(t.TempDir())

	stdout, stderr, code := runWithProbe(t, "probe")

	if code != exitFailure || stdout != "" {
		t.Errorf("stdout = %q, exit code = %d, want failure without output", stdout, code)
	}
	if !strings.HasPrefix(stderr, "git-drill: `git rev-parse --show-toplevel` exited with 128: ") || strings.Count(stderr, "\n") != 1 {
		t.Errorf("stderr = %q, want one line naming the failed git command", stderr)
	}
}
