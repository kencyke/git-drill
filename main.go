// Command git-drill adds subcommands to git. Put it on PATH and git runs it as "git drill".
package main

import (
	"os"

	"github.com/kencyke/git-drill/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args, os.Stdin, os.Stdout, os.Stderr))
}
