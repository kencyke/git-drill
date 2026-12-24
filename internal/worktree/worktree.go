// Package worktree creates and removes linked worktrees that are ready to work
// in: their submodules are checked out and they have the ignored files that
// .worktreeinclude names.
//
// The worktrees are kept in one directory and are called by the name of their
// directory there.
package worktree

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kencyke/git-drill/internal/git"
	"github.com/kencyke/git-drill/internal/proc"
)

const (
	// dirConfig names the directory the worktrees are kept in. A relative
	// value is relative to the main working tree.
	dirConfig  = "drill.worktreeDir"
	defaultDir = ".worktrees"
)

// A name is one path component that git and a shell take as it is.
var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CheckName reports why name cannot be the name of a worktree.
func CheckName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid worktree name '%s': a name starts with a letter or a digit and has only letters, digits, '.', '_' and '-'", name)
	}
	return nil
}

// AddOptions say which worktree Add creates. At most one of NewBranch,
// ResetBranch and Detach is set; they are -b, -B and --detach of "git worktree add".
type AddOptions struct {
	Name string
	// CommitIsh is what to check out. Empty means the branch called Name,
	// created from HEAD if it does not exist.
	CommitIsh   string
	NewBranch   string
	ResetBranch string
	Detach      bool
}

// IncompleteError reports a worktree that Add created and could not finish.
// The worktree is kept: what is missing can be long to redo.
type IncompleteError struct {
	Name string
	Path string
	// SubmodulesPending is set if what failed is the checkout of the
	// submodules, which git can continue.
	SubmodulesPending bool
	Err               error
}

func (e *IncompleteError) Error() string {
	return fmt.Sprintf("the worktree %s is incomplete: %v", e.Path, e.Err)
}

func (e *IncompleteError) Unwrap() error { return e.Err }

// Add creates a worktree as "git worktree add" does, copies the ignored files
// that .worktreeinclude names from the working tree g runs in, and checks out
// the submodules. It returns the path of the worktree.
//
// What git prints, and what Add has to say, goes to messages and to the
// standard error of g.
func Add(ctx context.Context, g git.Git, o AddOptions, messages io.Writer) (string, error) {
	if err := CheckName(o.Name); err != nil {
		return "", err
	}
	l, err := readLayout(ctx, g)
	if err != nil {
		return "", err
	}
	path := l.path(o.Name)
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("%s already exists", path)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	source, err := currentWorkingTree(ctx, g)
	if err != nil {
		return "", err
	}
	// Chosen before the worktree exists, so that a .worktreeinclude git cannot
	// read stops the command while there is nothing to clean up.
	files, err := selectIgnored(ctx, g, source)
	if err != nil {
		return "", err
	}
	if err := l.ensureIgnored(ctx, g, o.Name, messages); err != nil {
		return "", err
	}

	args := []string{"worktree", "add"}
	switch {
	case o.NewBranch != "":
		args = append(args, "-b", o.NewBranch)
	case o.ResetBranch != "":
		args = append(args, "-B", o.ResetBranch)
	case o.Detach:
		args = append(args, "--detach")
	}
	args = append(args, "--", path)
	if o.CommitIsh != "" {
		args = append(args, o.CommitIsh)
	}
	// Run where the user is: HEAD and <commit-ish> are theirs to mean.
	if err := g.StdoutToStderr().Run(ctx, args...); err != nil {
		return "", err
	}

	incomplete := &IncompleteError{Name: o.Name, Path: path}
	if err := files.copyTo(path, messages); err != nil {
		incomplete.Err = err
		return "", incomplete
	}
	created, err := g.InOtherRepo(ctx, path)
	if err == nil {
		err = created.StdoutToStderr().Run(ctx, "submodule", "update", "--init", "--recursive")
	}
	if err != nil {
		incomplete.Err, incomplete.SubmodulesPending = err, true
		return "", incomplete
	}
	return path, nil
}

// entry is one record of "git worktree list --porcelain".
type entry struct {
	path string
	bare bool
}

// layout is where the worktrees of the repository are.
type layout struct {
	// main is the main worktree, or the repository itself if it is bare.
	main entry
	// dir is the directory the worktrees made here are kept in.
	dir    string
	linked []entry
}

func (l layout) path(name string) string { return filepath.Join(l.dir, name) }

// find returns the linked worktree at path.
func (l layout) find(path string) (entry, bool) {
	// git lists the paths with symbolic links resolved.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		resolved = path
	}
	for _, e := range l.linked {
		if e.path == path || e.path == resolved {
			return e, true
		}
	}
	return entry{}, false
}

func readLayout(ctx context.Context, g git.Git) (layout, error) {
	records, err := g.OutputZ(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return layout{}, err
	}
	var entries []entry
	for _, record := range records {
		label, value, _ := strings.Cut(record, " ")
		switch {
		case label == "worktree":
			entries = append(entries, entry{path: value})
		case label == "bare" && len(entries) > 0:
			entries[len(entries)-1].bare = true
		}
	}
	if len(entries) == 0 {
		return layout{}, errors.New("git lists no worktree of this repository")
	}
	main := entries[0]

	dir, err := g.Output(ctx, "config", "--type=path", "--default", defaultDir, "--get", dirConfig)
	if err != nil {
		return layout{}, err
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(main.path, dir)
	}
	dir = filepath.Clean(dir)
	if dir == main.path {
		return layout{}, fmt.Errorf("%s is %s itself; it must name a directory for the worktrees alone", dirConfig, main.path)
	}
	return layout{main: main, dir: dir, linked: entries[1:]}, nil
}

// ensureIgnored makes git ignore the directory of the worktrees if it is
// inside the main working tree. A worktree there that git does not ignore
// shows up as untracked, and "git add --all" would record it as a repository
// embedded in this one.
func (l layout) ensureIgnored(ctx context.Context, g git.Git, name string, messages io.Writer) error {
	if l.main.bare {
		return nil
	}
	rel, err := filepath.Rel(l.main.path, l.dir)
	if err != nil || !filepath.IsLocal(rel) {
		return nil // kept outside the main working tree
	}
	rel = filepath.ToSlash(rel)
	main, err := g.InOtherRepo(ctx, l.main.path)
	if err != nil {
		return err
	}
	// The final slash says that the path, which does not exist yet, is a directory.
	_, err = main.Output(ctx, "check-ignore", "--quiet", "--", rel+"/"+name+"/")
	if err == nil {
		return nil
	}
	if !exitedWith(err, 1) {
		return err
	}

	exclude, err := main.Output(ctx, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude")
	if err != nil {
		return err
	}
	pattern := "/" + escapePattern(rel) + "/"
	if err := appendLine(exclude, pattern); err != nil {
		return err
	}
	_, err = fmt.Fprintf(messages, "Added %s to %s, so that git ignores the worktrees.\n", pattern, exclude)
	return err
}

// escapePattern makes path match only itself as a gitignore pattern.
func escapePattern(path string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(path)
}

// appendLine adds line to the text file at path, which need not exist.
func appendLine(path, line string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil { //nolint:gosec // G301: a directory in the repository, created as git does: the umask decides
		return err
	}
	old, err := os.ReadFile(path) //nolint:gosec // G304: the path is the repository's info/exclude, as git names it
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(old) > 0 && old[len(old)-1] != '\n' {
		line = "\n" + line
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666) //nolint:gosec // G302, G304: created as git creates the file, and the umask decides
	if err != nil {
		return err
	}
	if _, err := f.WriteString(line + "\n"); err != nil {
		_ = f.Close() // the write error is the one to report
		return err
	}
	return f.Close()
}

// currentWorkingTree returns the top of the working tree g runs in, or "" if
// it runs in none, as in a bare repository.
func currentWorkingTree(ctx context.Context, g git.Git) (string, error) {
	inside, err := g.Output(ctx, "rev-parse", "--is-inside-work-tree")
	if err != nil {
		return "", err
	}
	if inside != "true" {
		return "", nil
	}
	return g.Output(ctx, "rev-parse", "--show-toplevel")
}

// exitedWith reports whether err is a program that ran and exited with code.
// git uses 1 for an answer of "no" to commands that ask a question.
func exitedWith(err error, code int) bool {
	failed, ok := errors.AsType[*proc.Error](err)
	return ok && failed.ExitCode == code
}
