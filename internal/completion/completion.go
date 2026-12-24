// Package completion holds the shell completion scripts that make
// "git drill <TAB>" work in addition to "git-drill <TAB>".
//
// The candidates always come from the binary itself: the scripts run it with
// --generate-shell-completion, which the command-line library answers.
package completion

import _ "embed"

// Bash replaces the command-line library's bash script, which passes the
// command line being completed to eval: pressing TAB would run a command
// substitution in it and write to the target of a redirection.
//
//go:embed git-drill.bash
var Bash string

// Zsh replaces the command-line library's zsh script, which runs the first
// word of the command line and so would run "drill" when called by git.
//
//go:embed git-drill.zsh
var Zsh string
