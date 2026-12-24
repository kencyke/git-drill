package cli

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files with the current output")

// The golden file is the manual page as users get it. A change to a command,
// a flag or a help text shows up here as a diff to review.
func TestManMatchesGolden(t *testing.T) {
	stdout, stderr, code := run(t, "man")
	if code != exitOK || stderr != "" {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	golden := filepath.Join("testdata", "git-drill.1")
	if *update {
		if err := os.WriteFile(golden, []byte(stdout), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != string(want) {
		t.Errorf("manual page differs from %s; if the change is intended, run: go test ./internal/cli -update\n--- got ---\n%s", golden, stdout)
	}
}

func TestManTakesNoArguments(t *testing.T) {
	stdout, stderr, code := run(t, "man", "extra")
	want := "git-drill: unexpected argument 'extra'\nSee 'git-drill man -h'.\n"
	if code != exitUsage || stdout != "" || stderr != want {
		t.Errorf("exit code = %d, stdout = %q, stderr = %q, want usage error %q", code, stdout, stderr, want)
	}
}
