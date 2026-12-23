package git_test

import (
	"bytes"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kencyke/git-drill/internal/git"
	"github.com/kencyke/git-drill/internal/proc"
	"github.com/kencyke/git-drill/internal/testutil/gittest"
)

func TestOutputDropsTheFinalNewline(t *testing.T) {
	repo := gittest.NewRepo(t)
	g := git.New(proc.Runner{}).In(repo.Dir)

	top, err := g.Output(t.Context(), "rev-parse", "--show-toplevel")
	if err != nil {
		t.Fatal(err)
	}
	if top != repo.Dir {
		t.Errorf("toplevel = %q, want %q", top, repo.Dir)
	}
}

func TestOutputFailureExplainsItself(t *testing.T) {
	gittest.Isolate(t)
	dir := t.TempDir()

	_, err := git.New(proc.Runner{}).In(dir).Output(t.Context(), "rev-parse", "--show-toplevel")

	procErr, ok := errors.AsType[*proc.Error](err)
	if !ok {
		t.Fatalf("error = %v, want *proc.Error", err)
	}
	if procErr.ExitCode != 128 {
		t.Errorf("ExitCode = %d, want 128", procErr.ExitCode)
	}
	for _, want := range []string{"`git rev-parse --show-toplevel` in " + dir, "exited with 128", "not a git repository"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message = %q, want it to contain %q", err.Error(), want)
		}
	}
}

func TestOutputZSplitsRecords(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.WriteFile("plain.txt", "")
	repo.WriteFile("with space.txt", "")
	repo.WriteFile("line\nbreak.txt", "")
	repo.Git("add", "--all")
	g := git.New(proc.Runner{}).In(repo.Dir)

	files, err := g.OutputZ(t.Context(), "ls-files", "-z")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"line\nbreak.txt", "plain.txt", "with space.txt"}
	if !slices.Equal(files, want) {
		t.Errorf("files = %q, want %q", files, want)
	}

	none, err := g.OutputZ(t.Context(), "ls-files", "-z", "--", "no-such-dir")
	if err != nil {
		t.Fatal(err)
	}
	if len(none) != 0 {
		t.Errorf("records of empty output = %q, want none", none)
	}
}

func TestRunShowsGitsOutput(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.Commit("first")
	var stdout bytes.Buffer
	g := git.New(proc.Runner{Stdout: &stdout}).In(repo.Dir)

	if err := g.Run(t.Context(), "log", "--format=%s"); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "first\n" {
		t.Errorf("stdout = %q, want %q", stdout.String(), "first\n")
	}
}

// A scratch index lets a command stage files without touching what the user staged.
func TestWithEnvAppliesToOneGitOnly(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.Commit("first")
	repo.WriteFile("new.txt", "content")
	g := git.New(proc.Runner{}).In(repo.Dir)
	scratch := g.WithEnv("GIT_INDEX_FILE=" + filepath.Join(t.TempDir(), "index"))

	if _, err := scratch.Output(t.Context(), "add", "--all"); err != nil {
		t.Fatal(err)
	}
	inScratch, err := scratch.OutputZ(t.Context(), "ls-files", "-z")
	if err != nil {
		t.Fatal(err)
	}
	inReal, err := g.OutputZ(t.Context(), "ls-files", "-z")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(inScratch, []string{"new.txt"}) || len(inReal) != 0 {
		t.Errorf("scratch index = %q, real index = %q; want the file in the scratch index only", inScratch, inReal)
	}
}

func TestWithStdin(t *testing.T) {
	repo := gittest.NewRepo(t)
	g := git.New(proc.Runner{}).In(repo.Dir).WithStdin(strings.NewReader("content"))

	id, err := g.Output(t.Context(), "hash-object", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	if want := "6b584e8ece562ebffc15d38808cd6b98fc3d97ea"; id != want {
		t.Errorf("object id = %q, want %q", id, want)
	}
}

// When git-drill is started with --git-dir or from a hook, GIT_DIR names the
// repository it was started in. A command that then works in another
// repository must not carry that along.
func TestInOtherRepoIgnoresTheInheritedRepository(t *testing.T) {
	started := gittest.NewRepo(t)
	other := gittest.InitRepo(t)
	t.Setenv("GIT_DIR", filepath.Join(started.Dir, ".git"))
	g := git.New(proc.Runner{})

	// In keeps the inherited repository: this is the hazard InOtherRepo exists for.
	same, err := g.In(other.Dir).Output(t.Context(), "rev-parse", "--absolute-git-dir")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(started.Dir, ".git"); same != want {
		t.Fatalf("In: git dir = %q, want the inherited %q", same, want)
	}

	otherGit, err := g.InOtherRepo(t.Context(), other.Dir)
	if err != nil {
		t.Fatal(err)
	}
	found, err := otherGit.Output(t.Context(), "rev-parse", "--absolute-git-dir")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(other.Dir, ".git"); found != want {
		t.Errorf("InOtherRepo: git dir = %q, want %q", found, want)
	}

	// Configuration from the command line of the original git still applies.
	branch, err := otherGit.Output(t.Context(), "config", "--get", "init.defaultBranch")
	if err != nil {
		t.Fatal(err)
	}
	if branch != "main" {
		t.Errorf("init.defaultBranch = %q, want %q", branch, "main")
	}
}

func TestTraceShowsEveryGitCommand(t *testing.T) {
	repo := gittest.NewRepo(t)
	var trace bytes.Buffer
	g := git.New(proc.Runner{Trace: &trace}).In(repo.Dir).WithEnv("GIT_OPTIONAL_LOCKS=0")

	if _, err := g.Output(t.Context(), "status", "--porcelain"); err != nil {
		t.Fatal(err)
	}
	want := "+ GIT_OPTIONAL_LOCKS=0 git status --porcelain  # in " + repo.Dir + "\n"
	if trace.String() != want {
		t.Errorf("trace = %q, want %q", trace.String(), want)
	}
}
