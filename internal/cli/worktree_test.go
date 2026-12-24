package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kencyke/git-drill/internal/testutil/gittest"
)

// Standard output is for a caller such as cd "$(git drill worktree add x)".
func TestWorktreeAddPrintsOnlyThePathOnStdout(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.WriteFile(".gitignore", ".env\n")
	repo.WriteFile(".worktreeinclude", ".env\n")
	repo.Commit("first")
	repo.WriteFile(".env", "SECRET=1")
	t.Chdir(repo.Dir)

	// Options are accepted after the name, as git accepts them.
	stdout, stderr, code := run(t, "worktree", "add", "topic", "-b", "feature/x")

	path := filepath.Join(repo.Dir, ".worktrees", "topic")
	if code != exitOK || stdout != path+"\n" {
		t.Errorf("exit code = %d, stdout = %q, want the path %q alone", code, stdout, path)
	}
	// "HEAD is now at" is what git prints on its standard output.
	for _, want := range []string{"Preparing worktree (new branch 'feature/x')\n", "HEAD is now at ", "Copied 1 ignored file that .worktreeinclude names.\n"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", stderr, want)
		}
	}
}

func TestWorktreeRemoveExitsWith3IfWorkWouldBeLost(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.Commit("first")
	t.Chdir(repo.Dir)
	if _, stderr, code := run(t, "worktree", "add", "topic"); code != exitOK {
		t.Fatalf("add: exit code = %d, stderr = %q", code, stderr)
	}
	path := filepath.Join(repo.Dir, ".worktrees", "topic")
	if err := os.WriteFile(filepath.Join(path, "new.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := run(t, "worktree", "remove", "topic")

	want := "git-drill: removing the worktree " + path + " would lose:\n" +
		"  ?? new.txt\n" +
		"To remove it all the same: git drill worktree remove --force topic\n"
	if code != exitUnsaved || stdout != "" || stderr != want {
		t.Errorf("exit code = %d, stdout = %q, stderr = %q, want exit code %d and stderr %q", code, stdout, stderr, exitUnsaved, want)
	}

	stdout, stderr, code = run(t, "worktree", "remove", "-f", "topic")

	if code != exitOK || stdout != "" || stderr != "" {
		t.Errorf("with -f: exit code = %d, stdout = %q, stderr = %q, want silent success", code, stdout, stderr)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the worktree is still there: %v", err)
	}
}

func TestWorktreeAddSaysHowToGoOnAfterAFailure(t *testing.T) {
	repo := gittest.NewRepo(t)
	sub := gittest.InitRepo(t)
	sub.Commit("sub")
	repo.AddSubmodule(sub, "vendor/sub")
	if err := os.RemoveAll(sub.Dir); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo.Dir)

	stdout, stderr, code := run(t, "worktree", "add", "topic")

	path := filepath.Join(repo.Dir, ".worktrees", "topic")
	if code != exitFailure || stdout != "" {
		t.Errorf("exit code = %d, stdout = %q, want a failure that prints no path", code, stdout)
	}
	for _, want := range []string{
		"git-drill: the worktree " + path + " is incomplete: `git submodule update --init --recursive` in " + path + " exited with ",
		"\nTo go on: git -C " + path + " submodule update --init --recursive\n",
		"\nTo start again, first: git drill worktree remove topic\n",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", stderr, want)
		}
	}
}

func TestWorktreeUsageErrors(t *testing.T) {
	gittest.Isolate(t)
	// Not a repository: a command line that is wrong is refused before git is asked anything.
	t.Chdir(t.TempDir())

	const invalid = "a name starts with a letter or a digit and has only letters, digits, '.', '_' and '-'"
	tests := []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{name: "unknown command", args: []string{"worktree", "list"}, wantStderr: "git-drill: 'list' is not a git-drill worktree command\nSee 'git-drill worktree -h'.\n"},
		{name: "add without a name", args: []string{"worktree", "add"}, wantStderr: "git-drill: missing <name>\nSee 'git-drill worktree add -h'.\n"},
		{name: "add with a path", args: []string{"worktree", "add", "../topic"}, wantStderr: "git-drill: invalid worktree name '../topic': " + invalid + "\nSee 'git-drill worktree add -h'.\n"},
		{name: "add with too many arguments", args: []string{"worktree", "add", "topic", "main", "extra"}, wantStderr: "git-drill: unexpected argument 'extra'\nSee 'git-drill worktree add -h'.\n"},
		{name: "add with two ways to choose the branch", args: []string{"worktree", "add", "-b", "new", "--detach", "topic"}, wantStderr: "git-drill: -b, -B and --detach cannot be used together\nSee 'git-drill worktree add -h'.\n"},
		{name: "remove without a name", args: []string{"worktree", "remove"}, wantStderr: "git-drill: missing <name>\nSee 'git-drill worktree remove -h'.\n"},
		{name: "remove with a path", args: []string{"worktree", "remove", ".worktrees/topic"}, wantStderr: "git-drill: invalid worktree name '.worktrees/topic': " + invalid + "\nSee 'git-drill worktree remove -h'.\n"},
		{name: "remove with two names", args: []string{"worktree", "remove", "one", "two"}, wantStderr: "git-drill: unexpected argument 'two'\nSee 'git-drill worktree remove -h'.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, code := run(t, tt.args...)
			if code != exitUsage || stdout != "" || stderr != tt.wantStderr {
				t.Errorf("exit code = %d, stdout = %q, stderr = %q, want usage error %q", code, stdout, stderr, tt.wantStderr)
			}
		})
	}
}
