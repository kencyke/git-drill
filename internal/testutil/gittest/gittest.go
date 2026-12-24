// Package gittest gives tests git repositories that behave the same on every
// machine: no user or system configuration, fixed identity and dates.
package gittest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kencyke/git-drill/internal/git"
	"github.com/kencyke/git-drill/internal/proc"
)

// Env returns the KEY=VALUE entries that isolate git from the machine it runs
// on. home is a directory the test owns; nothing is read from the real one.
func Env(home string) []string {
	const (
		name  = "Test Author"
		email = "author@example.com"
		date  = "2001-02-03T04:05:06Z"
	)
	return []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=init.defaultBranch",
		"GIT_CONFIG_VALUE_0=main",
		// Lets a test use a repository on disk as a submodule, which git
		// refuses by default.
		"GIT_CONFIG_KEY_1=protocol.file.allow",
		"GIT_CONFIG_VALUE_1=always",
		"GIT_AUTHOR_NAME=" + name,
		"GIT_AUTHOR_EMAIL=" + email,
		"GIT_AUTHOR_DATE=" + date,
		"GIT_COMMITTER_NAME=" + name,
		"GIT_COMMITTER_EMAIL=" + email,
		"GIT_COMMITTER_DATE=" + date,
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
		"TZ=UTC",
	}
}

// Isolate applies Env to the test process until the test ends. Tests that call
// it cannot run in parallel, as with any use of t.Setenv.
func Isolate(t testing.TB) {
	t.Helper()
	// Variables that point git at one repository or carry "git -c" settings are
	// set when the tests themselves are started by git, for example from a
	// pre-commit hook. git is asked for their names in the isolated
	// environment, so that the question itself reads no configuration of the
	// machine.
	env := Env(t.TempDir())
	inherited, err := git.New(proc.Runner{}).WithEnv(env...).Output(t.Context(), "rev-parse", "--local-env-vars")
	if err != nil {
		t.Fatal(err)
	}
	for name := range strings.FieldsSeq(inherited) {
		t.Setenv(name, "") // registers the restore of the original value
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		t.Setenv(name, value)
	}
}

// Repo is a repository in a temporary directory.
type Repo struct {
	// Dir is the root of the working tree, with symlinks resolved so that it
	// compares equal to the paths git prints.
	Dir string
	t   testing.TB
}

// NewRepo isolates the test and creates an empty repository on branch main.
func NewRepo(t testing.TB) Repo {
	t.Helper()
	Isolate(t)
	return InitRepo(t)
}

// InitRepo creates a further repository in a test that is already isolated.
func InitRepo(t testing.TB) Repo {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := Repo{Dir: dir, t: t}
	r.Git("init", "--quiet")
	return r
}

// Git runs git in the repository and returns its output. A failure fails the test.
//
// It uses the test's context, which is cancelled before t.Cleanup functions
// run, so it cannot be called from one.
func (r Repo) Git(args ...string) string {
	r.t.Helper()
	out, err := git.New(proc.Runner{}).In(r.Dir).Output(r.t.Context(), args...)
	if err != nil {
		r.t.Fatal(err)
	}
	return out
}

// WriteFile writes a file below the root of the working tree, creating its directories.
func (r Repo) WriteFile(name, content string) {
	r.t.Helper()
	path := filepath.Join(r.Dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// Commit commits everything in the working tree and returns the commit id.
func (r Repo) Commit(message string) string {
	r.t.Helper()
	r.Git("add", "--all")
	r.Git("commit", "--quiet", "--allow-empty", "-m", message)
	return r.Git("rev-parse", "HEAD")
}

// AddSubmodule commits sub, a repository of the same test, as a submodule at
// path and returns the commit id.
func (r Repo) AddSubmodule(sub Repo, path string) string {
	r.t.Helper()
	r.Git("submodule", "--quiet", "add", "--", sub.Dir, path)
	return r.Commit("add submodule " + path)
}
