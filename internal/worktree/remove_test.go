package worktree_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kencyke/git-drill/internal/testutil/gittest"
	"github.com/kencyke/git-drill/internal/worktree"
)

// withSubmodules returns a repository with the submodule vendor/middle, which
// has the submodule deps/leaf, and the path of a worktree "topic" of it.
func withSubmodules(t *testing.T) (repo gittest.Repo, path string) {
	t.Helper()
	repo = gittest.NewRepo(t)
	leaf := gittest.InitRepo(t)
	leaf.WriteFile("leaf.txt", "leaf")
	leaf.Commit("leaf")
	middle := gittest.InitRepo(t)
	middle.WriteFile("middle.txt", "middle")
	middle.AddSubmodule(leaf, "deps/leaf")
	repo.WriteFile(".gitignore", ".env\n")
	repo.WriteFile("tracked.txt", "tracked")
	repo.AddSubmodule(middle, "vendor/middle")
	path, _ = add(t, repo.Dir, worktree.AddOptions{Name: "topic"})
	return repo, path
}

// run runs git in dir, a directory of a worktree or of one of its submodules.
func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	if _, err := gitIn(dir).Output(t.Context(), args...); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveKeepsAWorktreeWithWorkThatIsNowhereElse(t *testing.T) {
	tests := []struct {
		name string
		// work is done in the worktree at path.
		work func(t *testing.T, path string)
		want []string
	}{
		{
			name: "changed and untracked files",
			work: func(t *testing.T, path string) {
				write(t, filepath.Join(path, "tracked.txt"), "changed")
				write(t, filepath.Join(path, "new.txt"), "new")
			},
			want: []string{" M tracked.txt", "?? new.txt"},
		},
		{
			name: "staged change",
			work: func(t *testing.T, path string) {
				write(t, filepath.Join(path, "new.txt"), "new")
				run(t, path, "add", "new.txt")
			},
			want: []string{"A  new.txt"},
		},
		{
			name: "changes in a nested submodule",
			work: func(t *testing.T, path string) {
				leaf := filepath.Join(path, "vendor", "middle", "deps", "leaf")
				write(t, filepath.Join(leaf, "leaf.txt"), "changed")
				write(t, filepath.Join(leaf, "new.txt"), "new")
			},
			want: []string{" M vendor/middle/deps/leaf/leaf.txt", "?? vendor/middle/deps/leaf/new.txt"},
		},
		{
			// The worktree itself is clean: the new commit of the submodule
			// is committed in it.
			name: "commit of a submodule that is on no remote",
			work: func(t *testing.T, path string) {
				middle := filepath.Join(path, "vendor", "middle")
				run(t, middle, "commit", "--quiet", "--allow-empty", "-m", "local work")
				run(t, path, "commit", "--quiet", "--all", "-m", "use the local work")
			},
			want: []string{"commit <id> in vendor/middle, which is on no remote: local work"},
		},
		{
			name: "commit on a branch of a submodule that is not checked out",
			work: func(t *testing.T, path string) {
				middle := filepath.Join(path, "vendor", "middle")
				run(t, middle, "switch", "--quiet", "-c", "side")
				run(t, middle, "commit", "--quiet", "--allow-empty", "-m", "on a side branch")
				run(t, middle, "switch", "--quiet", "--detach", "HEAD~1")
			},
			want: []string{"commit <id> in vendor/middle, which is on no remote: on a side branch"},
		},
		{
			name: "stash of a submodule",
			work: func(t *testing.T, path string) {
				middle := filepath.Join(path, "vendor", "middle")
				write(t, filepath.Join(middle, "middle.txt"), "changed")
				run(t, middle, "stash", "--quiet")
			},
			want: []string{"stashed changes in vendor/middle"},
		},
		{
			name: "commit on a detached HEAD",
			work: func(t *testing.T, path string) {
				run(t, path, "switch", "--quiet", "--detach")
				run(t, path, "commit", "--quiet", "--allow-empty", "-m", "on no branch")
			},
			want: []string{"commit <id>, which is on no branch, tag or remote: on no branch"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, path := withSubmodules(t)
			tt.work(t, path)

			err := worktree.Remove(t.Context(), gitIn(repo.Dir), worktree.RemoveOptions{Name: "topic"})

			unsaved, ok := errors.AsType[*worktree.UnsavedError](err)
			if !ok {
				t.Fatalf("error = %v, want an UnsavedError", err)
			}
			if got := withoutIDs(unsaved.Work); !slices.Equal(got, tt.want) {
				t.Errorf("work = %q, want %q", got, tt.want)
			}
			if unsaved.Name != "topic" || unsaved.Path != path {
				t.Errorf("error names %q at %q, want %q at %q", unsaved.Name, unsaved.Path, "topic", path)
			}
			if _, err := os.Stat(path); err != nil {
				t.Errorf("the worktree is gone: %v", err)
			}

			if err := worktree.Remove(t.Context(), gitIn(repo.Dir), worktree.RemoveOptions{Name: "topic", Force: true}); err != nil {
				t.Fatalf("Remove with Force: %v", err)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("the worktree is still there after Remove with Force: %v", err)
			}
		})
	}
}

// withoutIDs replaces the abbreviated commit ids, which differ from run to run.
func withoutIDs(work []string) []string {
	plain := make([]string, len(work))
	for i, line := range work {
		plain[i] = line
		if rest, ok := strings.CutPrefix(line, "commit "); ok {
			id := rest[:strings.IndexAny(rest, " ,")]
			plain[i] = "commit <id>" + strings.TrimPrefix(rest, id)
		}
	}
	return plain
}

func TestRemoveRemovesACleanWorktreeAndKeepsItsBranch(t *testing.T) {
	repo, path := withSubmodules(t)
	// Work that is somewhere else when the worktree is gone: a commit on the
	// branch, and a commit on a detached HEAD that a tag keeps.
	run(t, path, "commit", "--quiet", "--allow-empty", "-m", "on the branch")
	run(t, path, "switch", "--quiet", "--detach")
	run(t, path, "commit", "--quiet", "--allow-empty", "-m", "tagged")
	run(t, path, "tag", "kept")
	// Ignored files are not work.
	write(t, filepath.Join(path, ".env"), "SECRET=1")

	// From inside the worktree, as a user who is done with it.
	if err := worktree.Remove(t.Context(), gitIn(path), worktree.RemoveOptions{Name: "topic"}); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the worktree is still there: %v", err)
	}
	if subject := repo.Git("log", "-1", "--format=%s", "topic"); subject != "on the branch" {
		t.Errorf("branch topic is at %q, want it kept with its commit", subject)
	}
	if listed := repo.Git("worktree", "list", "--porcelain"); strings.Contains(listed, path) {
		t.Errorf("git still lists the worktree:\n%s", listed)
	}
}

func TestRemoveListsOnlySomeOfManyCommits(t *testing.T) {
	repo, path := withSubmodules(t)
	middle := filepath.Join(path, "vendor", "middle")
	for i := range 12 {
		run(t, middle, "commit", "--quiet", "--allow-empty", "-m", fmt.Sprint("local ", i))
	}

	err := worktree.Remove(t.Context(), gitIn(repo.Dir), worktree.RemoveOptions{Name: "topic"})

	unsaved, ok := errors.AsType[*worktree.UnsavedError](err)
	if !ok {
		t.Fatalf("error = %v, want an UnsavedError", err)
	}
	// The worktree sees the submodule at another commit, then ten commits and the rest.
	if len(unsaved.Work) != 12 || unsaved.Work[11] != "2 more commits in vendor/middle, which are on no remote" {
		t.Errorf("work = %q, want ten commits and a line for the other two", unsaved.Work)
	}
}

func TestRemoveLeavesALockedWorktreeToGit(t *testing.T) {
	repo, path := withSubmodules(t)
	repo.Git("worktree", "lock", path)

	err := worktree.Remove(t.Context(), gitIn(repo.Dir), worktree.RemoveOptions{Name: "topic", Force: true})

	if err == nil {
		t.Error("Remove of a locked worktree succeeded, want git's refusal")
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("the locked worktree is gone: %v", err)
	}
}

func TestRemoveOfAnUnknownName(t *testing.T) {
	repo := gittest.NewRepo(t)
	repo.Commit("first")
	// A directory in the right place that is not a worktree is not removed.
	repo.WriteFile(".worktrees/topic/keep.txt", "keep")

	err := worktree.Remove(t.Context(), gitIn(repo.Dir), worktree.RemoveOptions{Name: "topic", Force: true})

	if err == nil || !strings.Contains(err.Error(), "there is no worktree 'topic'") {
		t.Errorf("error = %v, want that there is no such worktree", err)
	}
	if _, err := os.Stat(filepath.Join(repo.Dir, ".worktrees", "topic", "keep.txt")); err != nil {
		t.Errorf("the directory was touched: %v", err)
	}
}
