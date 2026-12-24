package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/kencyke/git-drill/internal/worktree"
)

const (
	flagNewBranch   = "b"
	flagResetBranch = "B"
	flagDetach      = "detach"
	flagForce       = "force"
)

func worktreeCommand() *cli.Command {
	return &cli.Command{
		Name:  "worktree",
		Usage: "create and remove worktrees that are ready to work in",
		Description: `"git worktree add" leaves the submodules of the new worktree unpopulated and gives it none of the files that git ignores, such as .env. "git drill worktree add" creates a worktree that has both, and "git drill worktree remove" removes one unless work would be lost with it.

The worktrees are kept in one directory and are called by the name of their directory there. It is .worktrees in the main working tree, wherever the commands are run, unless the configuration variable drill.worktreeDir names another. A relative value is relative to the main working tree.

If that directory is inside the main working tree and git does not ignore it, "add" lists it in the info/exclude file of the repository. Otherwise "git add --all" in the main working tree would record the worktrees as embedded repositories.`,
		Commands: []*cli.Command{
			worktreeAddCommand(),
			worktreeRemoveCommand(),
		},
	}
}

func worktreeAddCommand() *cli.Command {
	return &cli.Command{
		Name:      "add",
		Usage:     "create a worktree with its submodules and the ignored files it needs",
		ArgsUsage: "<name> [<commit-ish>]",
		Description: `Creates the worktree <name> as "git worktree add <path> [<commit-ish>]" does. Without <commit-ish> it checks out the branch <name>, which is created from HEAD if it does not exist. With <commit-ish> it checks out that branch or commit.

It then copies ignored files from the working tree the command is run in, and checks out the submodules, recursively. To take the files and HEAD from another working tree, run the command there with "git -C <directory> drill worktree add".

The files copied are those that match a pattern in the .worktreeinclude file at the top of that working tree and that git ignores. The file has the syntax of .gitignore and git does the matching, so a tracked file is never copied. A file that the new worktree already has is left as it is. Without a .worktreeinclude nothing is copied.

The path of the new worktree is printed on standard output and everything else on standard error:

    cd "$(git drill worktree add fix-login)"

If a step after the creation of the worktree fails, the worktree is kept and the message says how to go on.`,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagNewBranch, Usage: "create the branch `new-branch` at <commit-ish>, or at HEAD, and check it out"},
			&cli.StringFlag{Name: flagResetBranch, Usage: "as -b, but reset `new-branch` if it exists"},
			&cli.BoolFlag{Name: flagDetach, Aliases: []string{"d"}, Usage: "check out <commit-ish>, or HEAD, without a branch"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args := cmd.Args().Slice()
			if len(args) == 0 {
				return newUsageError(cmd, errors.New("missing <name>"))
			}
			if len(args) > 2 {
				return newUsageError(cmd, fmt.Errorf("unexpected argument '%s'", args[2]))
			}
			o := worktree.AddOptions{
				Name:        args[0],
				NewBranch:   cmd.String(flagNewBranch),
				ResetBranch: cmd.String(flagResetBranch),
				Detach:      cmd.Bool(flagDetach),
			}
			if len(args) == 2 {
				o.CommitIsh = args[1]
			}
			if err := worktree.CheckName(o.Name); err != nil {
				return newUsageError(cmd, err)
			}
			chosen := 0
			for _, set := range []bool{o.NewBranch != "", o.ResetBranch != "", o.Detach} {
				if set {
					chosen++
				}
			}
			if chosen > 1 {
				return newUsageError(cmd, errors.New("-b, -B and --detach cannot be used together"))
			}
			path, err := worktree.Add(ctx, gitFrom(ctx), o, cmd.Root().ErrWriter)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.Root().Writer, path)
			return err
		},
	}
}

func worktreeRemoveCommand() *cli.Command {
	return &cli.Command{
		Name:      "remove",
		Usage:     "remove a worktree unless work would be lost with it",
		ArgsUsage: "<name>",
		Description: `Removes the worktree <name> and keeps its branch.

git removes a worktree that has submodules only with --force, which also turns off its check for changes. And each submodule of a worktree has a repository of its own, which is removed with the worktree. So this command looks first, and removes the worktree only if it finds none of these:

    changes and untracked files, in the worktree and in its submodules
    commits of a submodule that are on no remote, and its stashes
    commits on a detached HEAD that are on no branch, tag or remote

Otherwise it lists what it found, removes nothing and exits with status 3.

Ignored files do not count: they are removed with the worktree, as by "git worktree remove".`,
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagForce, Aliases: []string{"f"}, Usage: "remove the worktree without looking for work that is lost with it"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args := cmd.Args().Slice()
			if len(args) == 0 {
				return newUsageError(cmd, errors.New("missing <name>"))
			}
			if len(args) > 1 {
				return newUsageError(cmd, fmt.Errorf("unexpected argument '%s'", args[1]))
			}
			if err := worktree.CheckName(args[0]); err != nil {
				return newUsageError(cmd, err)
			}
			return worktree.Remove(ctx, gitFrom(ctx), worktree.RemoveOptions{Name: args[0], Force: cmd.Bool(flagForce)})
		},
	}
}
