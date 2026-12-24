package worktree

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/kencyke/git-drill/internal/git"
)

// includeFile lists, in the syntax of .gitignore, the ignored files that a
// new worktree gets. Other tools that create worktrees read the same file.
const includeFile = ".worktreeinclude"

// ignoredFiles are the files of one working tree to copy into a new worktree.
type ignoredFiles struct {
	// source is the top of the working tree; empty if there is none.
	source string
	// listed says that the working tree has a .worktreeinclude.
	listed bool
	// paths are relative to source, with slashes.
	paths []string
}

// selectIgnored returns the files of the working tree at source that match a
// pattern of its .worktreeinclude and that git ignores.
//
// git does all the matching: the patterns mean what they mean in a .gitignore,
// and tracked files are left out because git lists them in neither step.
func selectIgnored(ctx context.Context, g git.Git, source string) (ignoredFiles, error) {
	files := ignoredFiles{source: source}
	if source == "" {
		return files, nil
	}
	include := filepath.Join(source, includeFile)
	if _, err := os.Stat(include); errors.Is(err, fs.ErrNotExist) {
		return files, nil
	} else if err != nil {
		return files, err
	}
	files.listed = true

	top := g.In(source)
	// The untracked files that the patterns match. git does not descend into
	// the worktrees and the submodules inside the working tree: they are
	// repositories of their own.
	matched, err := top.OutputZ(ctx, "ls-files", "--others", "--ignored", "--exclude-from="+include, "-z")
	if err != nil || len(matched) == 0 {
		return files, err
	}
	// Of those, the ones that git ignores.
	input := strings.NewReader(strings.Join(matched, "\x00") + "\x00")
	files.paths, err = top.WithStdin(input).OutputZ(ctx, "check-ignore", "--stdin", "-z")
	if exitedWith(err, 1) {
		return files, nil // git ignores none of them
	}
	return files, err
}

// copyTo copies the files into the new worktree at dest and tells messages
// how many, and which ones it left out.
func (f ignoredFiles) copyTo(dest string, messages io.Writer) error {
	if !f.listed {
		return nil
	}
	copied := 0
	if len(f.paths) > 0 {
		// Roots keep every read inside the working tree and every write
		// inside the worktree: a directory on the way can be a symbolic link
		// that the checked-out commit tracks.
		from, err := os.OpenRoot(f.source)
		if err != nil {
			return err
		}
		defer from.Close() //nolint:errcheck // opened for reading
		to, err := os.OpenRoot(dest)
		if err != nil {
			return err
		}
		defer to.Close() //nolint:errcheck // a directory handle; the files are closed where they are written
		for _, path := range f.paths {
			skipped, err := copyFile(from, to, filepath.FromSlash(path))
			if err != nil {
				return fmt.Errorf("copying %s: %w", path, err)
			}
			if skipped != "" {
				if _, err := fmt.Fprintf(messages, "warning: not copying %s: %s\n", path, skipped); err != nil {
					return err
				}
				continue
			}
			copied++
		}
	}
	noun := "files"
	if copied == 1 {
		noun = "file"
	}
	_, err := fmt.Fprintf(messages, "Copied %d ignored %s that %s names.\n", copied, noun, includeFile)
	return err
}

// copyFile copies one regular file or symbolic link. If it leaves the file
// out, it returns why.
func copyFile(from, to *os.Root, name string) (skipped string, err error) {
	info, err := from.Lstat(name)
	if err != nil {
		return "", err
	}
	// git lists a repository inside the working tree as one directory.
	if !info.Mode().IsRegular() && info.Mode()&fs.ModeSymlink == 0 {
		return "it is not a file or a symbolic link", nil
	}
	switch _, err := to.Lstat(name); {
	case err == nil:
		return "the worktree has a file of that name", nil
	case errors.Is(err, syscall.ENOTDIR):
		return "the worktree has a file where its directory would be", nil
	case !errors.Is(err, fs.ErrNotExist):
		return "", err
	}
	if dir := filepath.Dir(name); dir != "." {
		// As git creates the directories of a checkout: the umask decides.
		if err := to.MkdirAll(dir, 0o777); err != nil {
			return "", err
		}
	}

	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := from.Readlink(name)
		if err != nil {
			return "", err
		}
		return "", to.Symlink(target, name)
	}
	in, err := from.Open(name)
	if err != nil {
		return "", err
	}
	defer in.Close() //nolint:errcheck // opened for reading
	out, err := to.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close() // the copy error is the one to report
		return "", err
	}
	return "", out.Close()
}
