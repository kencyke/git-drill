package manpage_test

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/kencyke/git-drill/internal/manpage"
	"github.com/kencyke/git-drill/internal/proc"
)

var update = flag.Bool("update", false, "rewrite the golden files with the current output")

// sample exercises every construct the renderer handles. The texts hold the
// characters that roff would misread if they were copied through unescaped.
func sample() *cli.Command {
	noop := func(context.Context, *cli.Command) error { return nil }
	return &cli.Command{
		Name:    "git-sample",
		Usage:   "sample commands",
		Version: "v1.2.3",
		Description: `First paragraph, which mentions the --verbose option and a back\slash.

.A line that starts with a dot, and
'one that starts with an apostrophe.

    git sample new --base=main topic
    git sample "quoted"

Last paragraph.`,
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "verbose", Usage: "print each git command before it runs"},
		},
		Commands: []*cli.Command{
			{
				Name:        "new",
				Aliases:     []string{"n"},
				Usage:       "create a thing",
				ArgsUsage:   "<name> [<branch>]",
				Description: "Creates .worktrees/<name>.",
				Action:      noop,
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "discard uncommitted changes"},
					&cli.StringFlag{Name: "base", Aliases: []string{"b"}, Value: "HEAD", Usage: "start from `commit`"},
					&cli.IntFlag{Name: "depth", Usage: "how deep to go"},
					&cli.StringFlag{Name: "token", Required: true, Usage: "token to use"},
					&cli.BoolFlag{Name: "internal", Hidden: true, Usage: "not for users"},
				},
			},
			{
				Name:  "remote",
				Usage: "work with remotes",
				Commands: []*cli.Command{
					{Name: "add", Usage: "add a remote", ArgsUsage: "<url>", Action: noop},
					{Name: "prune", Usage: "Remove stale remotes.", Action: noop},
				},
			},
			{Name: "secret", Hidden: true, Usage: "not for users", Action: noop},
			{
				Name: "man",
				Action: func(_ context.Context, cmd *cli.Command) error {
					_, err := cmd.Root().Writer.Write(manpage.Render(cmd.Root()))
					return err
				},
			},
		},
	}
}

func render(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	root := sample()
	root.Writer = &out
	if err := root.Run(context.Background(), []string{"git-sample", "man"}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestRenderMatchesGolden(t *testing.T) {
	got := render(t)
	golden := filepath.Join("testdata", "git-sample.1")
	if *update {
		if err := os.WriteFile(golden, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("manual page differs from %s; if the change is intended, run: go test ./internal/manpage -update\n--- got ---\n%s", golden, got)
	}
}

// Every line that starts with a dot is a request to roff. Text must never
// produce one by accident, or roff silently drops or misreads the line.
func TestOnlyKnownRequests(t *testing.T) {
	known := map[string]bool{".TH": true, ".SH": true, ".SS": true, ".PP": true, ".TP": true, ".RS": true, ".RE": true, ".nf": true, ".fi": true}
	for line := range strings.Lines(string(render(t))) {
		line = strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(line, "'") {
			t.Errorf("line starts with the no-break control character: %q", line)
		}
		if !strings.HasPrefix(line, ".") {
			continue
		}
		request, _, _ := strings.Cut(line, " ")
		if !known[request] {
			t.Errorf("text became a roff request: %q", line)
		}
	}
}

func TestLeavesOutWhatUsersCannotRun(t *testing.T) {
	page := string(render(t))
	for _, absent := range []string{"secret", "internal", `.SS "help`, `.SS "remote help`} {
		if strings.Contains(page, absent) {
			t.Errorf("manual page mentions %q", absent)
		}
	}
}

// groff reports constructs it cannot format. It is not installed everywhere
// (macOS ships mandoc instead), so this is an extra check where it exists.
func TestGroffAcceptsThePage(t *testing.T) {
	file := filepath.Join(t.TempDir(), "git-sample.1")
	if err := os.WriteFile(file, render(t), 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	runner := proc.Runner{Stdout: &bytes.Buffer{}, Stderr: &stderr}
	if err := runner.Run(context.Background(), proc.Command{Name: "groff", Args: []string{"-man", "-ww", "-Tutf8", file}}); err != nil {
		t.Skipf("groff is not usable here: %v", err)
	}
	if stderr.Len() > 0 {
		t.Errorf("groff warnings:\n%s", stderr.String())
	}
}
