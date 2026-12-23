package proc

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sh(script string) Command {
	return Command{Name: "sh", Args: []string{"-c", script}}
}

func TestOutputReturnsStdout(t *testing.T) {
	out, err := Runner{}.Output(context.Background(), sh("printf 'a\\n'; printf 'noise' >&2"))
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "a\n" {
		t.Errorf("output = %q, want %q", out, "a\n")
	}
}

func TestOutputFailureCarriesExitCodeAndStderr(t *testing.T) {
	_, err := Runner{}.Output(context.Background(), sh("echo reason >&2; exit 3"))
	var procErr *Error
	if !errors.As(err, &procErr) {
		t.Fatalf("error = %v, want *Error", err)
	}
	if procErr.ExitCode != 3 {
		t.Errorf("ExitCode = %d, want 3", procErr.ExitCode)
	}
	want := "`sh -c 'echo reason >&2; exit 3'` exited with 3: reason"
	if err.Error() != want {
		t.Errorf("message = %q, want %q", err.Error(), want)
	}
}

func TestOutputFailureToStart(t *testing.T) {
	_, err := Runner{}.Output(context.Background(), Command{Name: "git-drill-no-such-program"})
	var procErr *Error
	if !errors.As(err, &procErr) {
		t.Fatalf("error = %v, want *Error", err)
	}
	if procErr.ExitCode != -1 {
		t.Errorf("ExitCode = %d, want -1", procErr.ExitCode)
	}
	if !strings.Contains(err.Error(), "failed:") {
		t.Errorf("message = %q, want it to say the program failed to run", err.Error())
	}
}

func TestRunStreamsToTheRunner(t *testing.T) {
	var stdout, stderr bytes.Buffer
	r := Runner{Stdin: strings.NewReader("from runner"), Stdout: &stdout, Stderr: &stderr}
	if err := r.Run(context.Background(), sh("cat; echo err >&2")); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "from runner" || stderr.String() != "err\n" {
		t.Errorf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
	}
}

func TestCommandStdinOverridesTheRunner(t *testing.T) {
	var stdout bytes.Buffer
	r := Runner{Stdin: strings.NewReader("from runner"), Stdout: &stdout}
	c := sh("cat")
	c.Stdin = strings.NewReader("from command")
	if err := r.Run(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "from command" {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestDirEnvAndUnset(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PROC_TEST_INHERITED", "inherited")
	t.Setenv("PROC_TEST_REMOVED", "removed")
	c := sh(`pwd -P; echo "${PROC_TEST_INHERITED-unset} ${PROC_TEST_REMOVED-unset} ${PROC_TEST_ADDED-unset}"`)
	c.Dir = dir
	c.Env = []string{"PROC_TEST_ADDED=added"}
	c.Unset = []string{"PROC_TEST_REMOVED"}
	out, err := Runner{}.Output(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	// macOS reaches its temporary directory through a symlink; `pwd -P` prints the target.
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := resolved + "\ninherited unset added\n"
	if string(out) != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}

func TestTrace(t *testing.T) {
	var trace bytes.Buffer
	c := Command{Name: "true", Args: []string{"plain", "two words", "", "it's"}, Dir: "/", Env: []string{"KEY=a value"}}
	if err := (Runner{Trace: &trace}).Run(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	want := `+ KEY='a value' true plain 'two words' '' 'it'\''s'  # in /` + "\n"
	if trace.String() != want {
		t.Errorf("trace = %q, want %q", trace.String(), want)
	}
}

func TestCancellationStopsTheProgram(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	err := Runner{}.Run(ctx, Command{Name: "sleep", Args: []string{"30"}})
	if err == nil {
		t.Fatal("Run returned nil for a cancelled program")
	}
	// The program ends by the interrupt signal, so there is no exit code.
	var procErr *Error
	if !errors.As(err, &procErr) || procErr.ExitCode != -1 {
		t.Errorf("error = %v, want *Error with ExitCode -1", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("Run took %v to return after cancellation", elapsed)
	}
}
