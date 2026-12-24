package worktree

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kencyke/git-drill/internal/git"
)

// maxCommitsListed bounds how many commits of one repository an UnsavedError
// names. A submodule without a remote has all of its history to list.
const maxCommitsListed = 10

// RemoveOptions say which worktree Remove removes.
type RemoveOptions struct {
	Name string
	// Force removes the worktree without looking for work that is lost with it.
	Force bool
}

// UnsavedError reports that Remove left a worktree alone, because removing it
// would lose the work listed.
type UnsavedError struct {
	Name string
	Path string
	// Work has one line for each thing that would be lost.
	Work []string
}

func (e *UnsavedError) Error() string {
	return fmt.Sprintf("removing the worktree %s would lose:\n  %s", e.Path, strings.Join(e.Work, "\n  "))
}

// Remove removes a worktree and keeps its branch.
//
// git removes a worktree that has submodules only when forced, which also
// turns off its own check for changes. Remove therefore looks itself, and
// then forces git.
func Remove(ctx context.Context, g git.Git, o RemoveOptions) error {
	if err := CheckName(o.Name); err != nil {
		return err
	}
	l, err := readLayout(ctx, g)
	if err != nil {
		return err
	}
	target, ok := l.find(l.path(o.Name))
	if !ok {
		return fmt.Errorf("there is no worktree '%s': git lists none at %s", o.Name, l.path(o.Name))
	}
	if !o.Force {
		work, err := unsavedWork(ctx, g, target.path)
		if err != nil {
			return err
		}
		if len(work) > 0 {
			return &UnsavedError{Name: o.Name, Path: target.path, Work: work}
		}
	}
	// Not from the worktree that is going away, which may be where the user is.
	main, err := g.InOtherRepo(ctx, l.main.path)
	if err != nil {
		return err
	}
	// A single --force leaves a locked worktree alone.
	return main.Run(ctx, "worktree", "remove", "--force", "--", target.path)
}

// unsavedWork lists what exists only in the worktree at path and in the
// repositories of its submodules, which are removed with it.
//
// Ignored files are not listed: git does not count them as work either.
func unsavedWork(ctx context.Context, g git.Git, path string) ([]string, error) {
	// top is cut loose from the repository git-drill was started in, and so is
	// every Git made from it with In.
	top, err := g.InOtherRepo(ctx, path)
	if err != nil {
		return nil, err
	}
	work, err := changes(ctx, top, "")
	if err != nil {
		return nil, err
	}
	// The branches are kept, so only commits of a detached HEAD can be lost.
	// An unborn branch has no HEAD to list.
	detached, err := commits(ctx, top, "--ignore-missing", "HEAD", "--not", "--branches", "--tags", "--remotes")
	if err != nil {
		return nil, err
	}
	work = append(work, describeCommits(detached, "", "on no branch, tag or remote")...)

	// git documents $displaypath: the path of the submodule from where
	// "submodule foreach" was started.
	submodules, err := top.OutputZ(ctx, "submodule", "foreach", "--quiet", "--recursive", `printf '%s\0' "$displaypath"`)
	if err != nil {
		return nil, err
	}
	for _, submodule := range submodules {
		sub := top.In(filepath.Join(path, filepath.FromSlash(submodule)))
		changed, err := changes(ctx, sub, submodule+"/")
		if err != nil {
			return nil, err
		}
		work = append(work, changed...)

		local, err := commits(ctx, sub, "HEAD", "--branches", "--not", "--remotes")
		if err != nil {
			return nil, err
		}
		work = append(work, describeCommits(local, submodule, "on no remote")...)

		stash, err := sub.Output(ctx, "for-each-ref", "--format=%(refname)", "refs/stash")
		if err != nil {
			return nil, err
		}
		if stash != "" {
			work = append(work, "stashed changes in "+submodule)
		}
	}
	return work, nil
}

// changes lists the uncommitted changes and untracked files of one repository
// as "git status --short" shows them, with prefix before each path.
func changes(ctx context.Context, g git.Git, prefix string) ([]string, error) {
	// The options fix what the user's configuration could change. Without
	// renames, every record is one path. "dirty" leaves out a submodule whose
	// only difference is inside it: that is listed when its turn comes.
	records, err := g.OutputZ(ctx, "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=normal", "--ignore-submodules=dirty")
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, len(records))
	for _, record := range records {
		// "XY <path>": two status letters and a space.
		if len(record) > 3 {
			lines = append(lines, record[:3]+prefix+record[3:])
		}
	}
	return lines, nil
}

// commits returns "<abbreviated id> <subject>" for each commit that the
// rev-list arguments select.
func commits(ctx context.Context, g git.Git, revisions ...string) ([]string, error) {
	args := append([]string{"rev-list", "--no-commit-header", "--format=%h %s"}, revisions...)
	out, err := g.Output(ctx, args...)
	if err != nil || out == "" {
		return nil, err
	}
	return strings.Split(out, "\n"), nil
}

// describeCommits turns the commits of one repository into lines of an
// UnsavedError. submodule is empty for the worktree itself.
func describeCommits(commits []string, submodule, where string) []string {
	in := ""
	if submodule != "" {
		in = " in " + submodule
	}
	lines := make([]string, 0, min(len(commits), maxCommitsListed)+1)
	for _, commit := range commits[:min(len(commits), maxCommitsListed)] {
		id, subject, _ := strings.Cut(commit, " ")
		lines = append(lines, fmt.Sprintf("commit %s%s, which is %s: %s", id, in, where, subject))
	}
	if more := len(commits) - maxCommitsListed; more > 0 {
		lines = append(lines, fmt.Sprintf("%d more commits%s, which are %s", more, in, where))
	}
	return lines
}
