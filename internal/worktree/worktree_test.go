package worktree_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kencyke/git-drill/internal/git"
	"github.com/kencyke/git-drill/internal/proc"
	"github.com/kencyke/git-drill/internal/testutil/gittest"
	"github.com/kencyke/git-drill/internal/worktree"
)

// gitIn is the Git of a command that the user runs in dir.
func gitIn(dir string) git.Git {
	return git.New(proc.Runner{}).In(dir)
}

// add creates a worktree from the working tree at dir and returns its path
// and what the command told the user.
func add(t *testing.T, dir string, o worktree.AddOptions) (path, messages string) {
	t.Helper()
	var out bytes.Buffer
	path, err := worktree.Add(t.Context(), gitIn(dir), o, &out)
	if err != nil {
		t.Fatalf("Add(%+v): %v", o, err)
	}
	return path, out.String()
}

// filesIn lists the files and symbolic links below dir, without what git keeps for itself.
func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestCheckName(t *testing.T) {
	for _, name := range []string{"fix-login", "v1.2", "a", "0_x"} {
		if err := worktree.CheckName(name); err != nil {
			t.Errorf("CheckName(%q) = %v, want it accepted", name, err)
		}
	}
	// A name is one directory, and never an option of git.
	for _, name := range []string{"", ".", "..", ".hidden", "-b", "a/b", "a b", "../up", "é"} {
		if err := worktree.CheckName(name); err == nil {
			t.Errorf("CheckName(%q) = nil, want it rejected", name)
		}
	}
}

func TestAddCopiesTheIgnoredFilesThatTheIncludeFileNames(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.WriteFile(".gitignore", ".env\nlocal/\n*.log\n")
	repo.WriteFile(".worktreeinclude", "# what a new worktree needs\n.env\nlocal/*\n!local/scratch.tmp\n*.json\ntracked.txt\n")
	repo.WriteFile("tracked.txt", "tracked")
	repo.Commit("first")
	repo.WriteFile(".env", "SECRET=1")
	repo.WriteFile("local/settings.json", "{}")
	repo.WriteFile("local/deep/more.json", "[]")
	repo.WriteFile("local/scratch.tmp", "excluded by the negated pattern")
	repo.WriteFile("debug.log", "ignored, but not named")
	repo.WriteFile("draft.json", "named, but not ignored")
	if err := os.Symlink("settings.json", filepath.Join(repo.Dir, "local", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(repo.Dir, ".env"), 0o400); err != nil {
		t.Fatal(err)
	}

	path, messages := add(t, repo.Dir, worktree.AddOptions{Name: "topic"})

	if want := filepath.Join(repo.Dir, ".worktrees", "topic"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	want := []string{".env", ".gitignore", ".worktreeinclude", "local/deep/more.json", "local/link", "local/settings.json", "tracked.txt"}
	if got := filesIn(t, path); !slices.Equal(got, want) {
		t.Errorf("files of the worktree = %q, want %q", got, want)
	}
	if got := readFile(t, filepath.Join(path, ".env")); got != "SECRET=1" {
		t.Errorf(".env = %q, want the content of the original", got)
	}
	info, err := os.Lstat(filepath.Join(path, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o400 {
		t.Errorf("mode of .env = %v, want that of the original, 0400", info.Mode().Perm())
	}
	if target, err := os.Readlink(filepath.Join(path, "local", "link")); err != nil || target != "settings.json" {
		t.Errorf("local/link: target = %q, error = %v; want the symbolic link copied as one", target, err)
	}
	if !strings.Contains(messages, "Copied 4 ignored files that .worktreeinclude names.\n") {
		t.Errorf("messages = %q, want the number of files copied", messages)
	}
	if status, err := gitIn(path).Output(t.Context(), "status", "--porcelain"); err != nil || status != "" {
		t.Errorf("status of the worktree = %q, error = %v; want it clean", status, err)
	}
}

func TestAddCopiesNothingWithoutAnIncludeFile(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.WriteFile(".gitignore", ".env\n")
	repo.Commit("first")
	repo.WriteFile(".env", "SECRET=1")

	path, messages := add(t, repo.Dir, worktree.AddOptions{Name: "topic"})

	if got, want := filesIn(t, path), []string{".gitignore"}; !slices.Equal(got, want) {
		t.Errorf("files of the worktree = %q, want %q", got, want)
	}
	if strings.Contains(messages, "Copied") {
		t.Errorf("messages = %q, want nothing about copying", messages)
	}
}

// The commit that is checked out can track a file that the working tree the
// command runs in ignores.
func TestAddLeavesAFileOfTheCheckoutAlone(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.WriteFile(".gitignore", "config.json\n")
	repo.WriteFile(".worktreeinclude", "config.json\n")
	repo.Commit("first")
	repo.Git("switch", "--quiet", "-c", "tracks-it")
	repo.WriteFile("config.json", "tracked")
	repo.Git("add", "--force", "config.json")
	repo.Commit("track the file")
	repo.Git("switch", "--quiet", "main")
	repo.WriteFile("config.json", "local")

	path, messages := add(t, repo.Dir, worktree.AddOptions{Name: "topic", CommitIsh: "tracks-it"})

	if got := readFile(t, filepath.Join(path, "config.json")); got != "tracked" {
		t.Errorf("config.json = %q, want the tracked content", got)
	}
	for _, want := range []string{"warning: not copying config.json: the worktree has a file of that name\n", "Copied 0 ignored files"} {
		if !strings.Contains(messages, want) {
			t.Errorf("messages = %q, want them to contain %q", messages, want)
		}
	}
}

// A copy must not leave the worktree through a symbolic link that the
// checked-out commit tracks.
func TestAddDoesNotWriteThroughASymlinkOutOfTheWorktree(t *testing.T) {
	repo := gittest.NewRepo(t)
	outside := t.TempDir()
	repo.WriteFile(".gitignore", "/local/\n")
	repo.WriteFile(".worktreeinclude", "local/\n")
	repo.Commit("first")
	repo.Git("switch", "--quiet", "-c", "links-out")
	if err := os.Symlink(outside, filepath.Join(repo.Dir, "local")); err != nil {
		t.Fatal(err)
	}
	repo.Git("add", "--force", "local")
	repo.Commit("track a link out of the repository")
	repo.Git("switch", "--quiet", "main")
	repo.WriteFile("local/secret", "content")

	var messages bytes.Buffer
	_, err := worktree.Add(t.Context(), gitIn(repo.Dir), worktree.AddOptions{Name: "topic", CommitIsh: "links-out"}, &messages)

	if _, ok := errors.AsType[*worktree.IncompleteError](err); !ok {
		t.Errorf("error = %v, want an IncompleteError", err)
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Errorf("the directory outside the worktree has %v, error = %v; want it untouched", entries, err)
	}
}

func TestAddChecksOutSubmodulesRecursively(t *testing.T) {
	repo := gittest.NewRepo(t)
	leaf := gittest.InitRepo(t)
	leaf.WriteFile("leaf.txt", "leaf")
	leaf.Commit("leaf")
	middle := gittest.InitRepo(t)
	middle.AddSubmodule(leaf, "deps/leaf")
	repo.AddSubmodule(middle, "vendor/middle")

	path, _ := add(t, repo.Dir, worktree.AddOptions{Name: "topic"})

	if got := readFile(t, filepath.Join(path, "vendor", "middle", "deps", "leaf", "leaf.txt")); got != "leaf" {
		t.Errorf("file of the nested submodule = %q, want %q", got, "leaf")
	}
}

func TestAddChoosesTheBranchAsGitWorktreeAddDoes(t *testing.T) {
	repo := gittest.NewRepo(t)
	first := repo.Commit("first")
	repo.Git("branch", "existing")
	second := repo.Commit("second")

	tests := []struct {
		options    worktree.AddOptions
		wantBranch string
		wantCommit string
	}{
		{options: worktree.AddOptions{Name: "new-name"}, wantBranch: "new-name", wantCommit: second},
		{options: worktree.AddOptions{Name: "existing"}, wantBranch: "existing", wantCommit: first},
		{options: worktree.AddOptions{Name: "new-branch", NewBranch: "feature/x", CommitIsh: first}, wantBranch: "feature/x", wantCommit: first},
		{options: worktree.AddOptions{Name: "reset-branch", ResetBranch: "feature/x"}, wantBranch: "feature/x", wantCommit: second},
		{options: worktree.AddOptions{Name: "detached", Detach: true, CommitIsh: "existing"}, wantBranch: "", wantCommit: first},
	}
	for _, tt := range tests {
		t.Run(tt.options.Name, func(t *testing.T) {
			if tt.options.ResetBranch != "" {
				// The branch is checked out in the worktree of the case before.
				repo.Git("worktree", "remove", filepath.Join(".worktrees", "new-branch"))
			}
			path, _ := add(t, repo.Dir, tt.options)

			created := gitIn(path)
			branch, err := created.Output(t.Context(), "branch", "--show-current")
			if err != nil {
				t.Fatal(err)
			}
			commit, err := created.Output(t.Context(), "rev-parse", "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			if branch != tt.wantBranch || commit != tt.wantCommit {
				t.Errorf("branch = %q at %s, want %q at %s", branch, commit, tt.wantBranch, tt.wantCommit)
			}
		})
	}
}

// Wherever the command runs, the worktree goes below the main working tree.
// HEAD and the ignored files are those of the working tree it runs in.
func TestAddFromALinkedWorktree(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.WriteFile(".gitignore", ".env\n")
	repo.WriteFile(".worktreeinclude", ".env\n")
	repo.Commit("first")
	repo.WriteFile(".env", "from the main working tree")
	first, _ := add(t, repo.Dir, worktree.AddOptions{Name: "first"})
	if err := os.WriteFile(filepath.Join(first, ".env"), []byte("from the linked worktree"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := gitIn(first).Output(t.Context(), "commit", "--quiet", "--allow-empty", "-m", "only on first"); err != nil {
		t.Fatal(err)
	}

	second, _ := add(t, first, worktree.AddOptions{Name: "second"})

	if want := filepath.Join(repo.Dir, ".worktrees", "second"); second != want {
		t.Errorf("path = %q, want %q", second, want)
	}
	if got := readFile(t, filepath.Join(second, ".env")); got != "from the linked worktree" {
		t.Errorf(".env = %q, want the file of the working tree the command ran in", got)
	}
	subject, err := gitIn(second).Output(t.Context(), "log", "-1", "--format=%s")
	if err != nil {
		t.Fatal(err)
	}
	if subject != "only on first" {
		t.Errorf("HEAD of the worktree = %q, want the HEAD of the working tree the command ran in", subject)
	}
}

func TestAddMakesGitIgnoreTheDirectoryOfTheWorktrees(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.Commit("first")
	exclude := filepath.Join(repo.Dir, ".git", "info", "exclude")
	// A last line without a newline must not be joined with the new one.
	if err := os.WriteFile(exclude, []byte("*.swp"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, messages := add(t, repo.Dir, worktree.AddOptions{Name: "one"})
	_, again := add(t, repo.Dir, worktree.AddOptions{Name: "two"})

	if got, want := readFile(t, exclude), "*.swp\n/.worktrees/\n"; got != want {
		t.Errorf("info/exclude = %q, want %q", got, want)
	}
	if want := "Added /.worktrees/ to " + exclude; !strings.Contains(messages, want) {
		t.Errorf("messages = %q, want them to contain %q", messages, want)
	}
	if strings.Contains(again, "Added") {
		t.Errorf("messages of the second worktree = %q, want nothing added twice", again)
	}
	if status := repo.Git("status", "--porcelain"); status != "" {
		t.Errorf("status of the main working tree = %q, want the worktrees ignored", status)
	}
}

func TestAddLeavesExcludeAloneIfTheDirectoryIsIgnored(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.WriteFile(".gitignore", "/.worktrees/\n")
	repo.Commit("first")
	exclude := filepath.Join(repo.Dir, ".git", "info", "exclude")
	before := readFile(t, exclude)

	_, messages := add(t, repo.Dir, worktree.AddOptions{Name: "topic"})

	if after := readFile(t, exclude); after != before {
		t.Errorf("info/exclude = %q, want it unchanged: %q", after, before)
	}
	if strings.Contains(messages, "Added") {
		t.Errorf("messages = %q, want nothing added", messages)
	}
}

func TestAddKeepsTheWorktreesWhereTheConfigurationSays(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.Commit("first")
	exclude := filepath.Join(repo.Dir, ".git", "info", "exclude")
	before := readFile(t, exclude)

	t.Run("relative to the main working tree", func(t *testing.T) {
		repo.Git("config", "drill.worktreeDir", "trees/[linked]")
		path, _ := add(t, repo.Dir, worktree.AddOptions{Name: "inside"})

		if want := filepath.Join(repo.Dir, "trees", "[linked]", "inside"); path != want {
			t.Errorf("path = %q, want %q", path, want)
		}
		// The pattern matches the directory itself, not a character class.
		if got, want := readFile(t, exclude), before+`/trees/\[linked]/`+"\n"; got != want {
			t.Errorf("info/exclude = %q, want %q", got, want)
		}
		if status := repo.Git("status", "--porcelain"); status != "" {
			t.Errorf("status of the main working tree = %q, want the worktrees ignored", status)
		}
	})

	t.Run("outside the main working tree", func(t *testing.T) {
		outside, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		repo.Git("config", "drill.worktreeDir", outside)
		excluded := readFile(t, exclude)
		path, _ := add(t, repo.Dir, worktree.AddOptions{Name: "outside"})

		if want := filepath.Join(outside, "outside"); path != want {
			t.Errorf("path = %q, want %q", path, want)
		}
		if got := readFile(t, exclude); got != excluded {
			t.Errorf("info/exclude = %q, want it unchanged: %q", got, excluded)
		}
		// Remove finds the worktree by the same rule.
		if err := worktree.Remove(t.Context(), gitIn(repo.Dir), worktree.RemoveOptions{Name: "outside"}); err != nil {
			t.Errorf("Remove: %v", err)
		}
	})

	t.Run("the main working tree itself", func(t *testing.T) {
		repo.Git("config", "drill.worktreeDir", ".")
		var messages bytes.Buffer
		_, err := worktree.Add(t.Context(), gitIn(repo.Dir), worktree.AddOptions{Name: "nowhere"}, &messages)

		if err == nil || !strings.Contains(err.Error(), "drill.worktreeDir") {
			t.Errorf("error = %v, want one about drill.worktreeDir", err)
		}
	})
}

func TestAddRefusesAPathThatExists(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.Commit("first")
	repo.WriteFile(".worktrees/topic/keep.txt", "not a worktree")

	var messages bytes.Buffer
	_, err := worktree.Add(t.Context(), gitIn(repo.Dir), worktree.AddOptions{Name: "topic"}, &messages)

	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("error = %v, want that the path already exists", err)
	}
	if branches := repo.Git("branch", "--list", "topic"); branches != "" {
		t.Errorf("branches = %q, want no branch created", branches)
	}
}

// What is left to do after a failure can take long, so the worktree stays.
func TestAddKeepsAWorktreeWhoseSubmodulesItCouldNotCheckOut(t *testing.T) {
	repo := gittest.NewRepo(t)
	sub := gittest.InitRepo(t)
	sub.Commit("sub")
	repo.AddSubmodule(sub, "vendor/sub")
	if err := os.RemoveAll(sub.Dir); err != nil {
		t.Fatal(err)
	}

	var messages bytes.Buffer
	_, err := worktree.Add(t.Context(), gitIn(repo.Dir), worktree.AddOptions{Name: "topic"}, &messages)

	incomplete, ok := errors.AsType[*worktree.IncompleteError](err)
	if !ok {
		t.Fatalf("error = %v, want an IncompleteError", err)
	}
	path := filepath.Join(repo.Dir, ".worktrees", "topic")
	if incomplete.Path != path || incomplete.Name != "topic" || !incomplete.SubmodulesPending {
		t.Errorf("error = %+v, want it to name the worktree and the pending submodules", incomplete)
	}
	if _, err := os.Stat(filepath.Join(path, ".gitmodules")); err != nil {
		t.Errorf("the worktree is not there: %v", err)
	}
}
