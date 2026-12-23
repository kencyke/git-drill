package gittest_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kencyke/git-drill/internal/testutil/gittest"
)

func TestIsolateDoesNotReadTheConfigurationItShutsOut(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(broken, []byte("not a configuration line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", broken)
	// As when git starts the tests from a hook.
	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), "elsewhere.git"))

	gittest.Isolate(t)

	if value, set := os.LookupEnv("GIT_DIR"); set {
		t.Errorf("GIT_DIR = %q, want it unset", value)
	}
	if got := os.Getenv("GIT_CONFIG_GLOBAL"); got != os.DevNull {
		t.Errorf("GIT_CONFIG_GLOBAL = %q, want %q", got, os.DevNull)
	}
}
