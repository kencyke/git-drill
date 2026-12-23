package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/kencyke/git-drill/internal/testutil/gittest"
)

// Where a Debian-style system installs bash-completion and git's completion for it.
const (
	bashCompletion    = "/usr/share/bash-completion/bash_completion"
	gitBashCompletion = "/usr/share/bash-completion/completions/git"
)

// TestMain lets the test binary act as git-drill: the scripts under
// testdata/script find it on PATH under that name, so "exec git drill ..."
// goes through git exactly as it does for a user.
func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){"git-drill": main})
}

func TestScript(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir: filepath.Join("testdata", "script"),
		Setup: func(env *testscript.Env) error {
			home := filepath.Join(env.WorkDir, ".home")
			if err := os.Mkdir(home, 0o750); err != nil {
				return err
			}
			env.Vars = append(env.Vars, gittest.Env(home)...)
			env.Setenv("BASH_COMPLETION", bashCompletion)
			env.Setenv("GIT_BASH_COMPLETION", gitBashCompletion)
			// Under -race a program sleeps for a second when it exits, and the
			// scripts run git-drill many times. testscript passes on a GORACE
			// set by the user, which takes precedence.
			if env.Getenv("GORACE") == "" {
				env.Setenv("GORACE", "atexit_sleep_ms=0")
			}
			return nil
		},
		Condition: func(condition string) (bool, error) {
			switch condition {
			case "git-bash-completion":
				return exists(bashCompletion) && exists(gitBashCompletion), nil
			default:
				return false, fmt.Errorf("unknown condition %q", condition)
			}
		},
	})
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
