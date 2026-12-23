// Package manpage renders the git-drill(1) manual page from the command tree,
// so that the page and the output of -h are written once, in the command
// definitions.
//
// "git drill --help" never reaches git-drill: git answers it by running
// "man git-drill". The manual page is therefore the long form of the help.
package manpage

import (
	"slices"
	"strings"

	"github.com/urfave/cli/v3"
)

// helpName is the name of the command and the flag that the command-line library adds to every command.
const helpName = "help"

// Render returns the manual page in roff, using the man macros.
//
// root must be the root of a tree that is running a command: the library adds
// the help and version flags, and commands such as completion, only when the
// tree is run.
//
// The page has no date, so the same version always renders the same bytes.
func Render(root *cli.Command) []byte {
	p := &page{name: root.Name, invocation: gitInvocation(root.Name)}
	p.macro("TH", strings.ToUpper(root.Name), "1", "", root.Name+" "+root.Version, root.Name+" Manual")

	p.macro("SH", "NAME")
	p.text(root.Name + " - " + root.Usage)

	p.macro("SH", "SYNOPSIS")
	p.raw(".nf")
	p.raw(bold(p.invocation) + ` [<options>] <command> [<args>]`)
	for _, sub := range subcommands(root) {
		p.synopsis(sub)
	}
	p.raw(".fi")

	if root.Description != "" {
		p.macro("SH", "DESCRIPTION")
		p.paragraphs(root.Description)
	}

	p.macro("SH", "OPTIONS")
	p.flags(root.VisibleFlags())

	p.macro("SH", "COMMANDS")
	for _, sub := range subcommands(root) {
		p.command(sub)
	}

	p.macro("SH", "SEE ALSO")
	p.raw(bold("git") + "(1)")
	return []byte(p.b.String())
}

type page struct {
	b strings.Builder
	// name is the program name, "git-drill".
	name string
	// invocation is how users type it, "git drill".
	invocation string
}

// gitInvocation turns the name of a git extension, "git-drill", into the
// command line that runs it, "git drill".
func gitInvocation(name string) string {
	if rest, ok := strings.CutPrefix(name, "git-"); ok {
		return "git " + rest
	}
	return name
}

// subcommands returns the commands of cmd that belong in the manual: not the
// hidden ones, and not the help command the library adds to every level.
func subcommands(cmd *cli.Command) []*cli.Command {
	return slices.DeleteFunc(cmd.VisibleCommands(), func(c *cli.Command) bool {
		return c.Name == helpName
	})
}

// path is the command line of cmd without the program name: "completion bash".
func (p *page) path(cmd *cli.Command) string {
	return strings.TrimPrefix(strings.TrimPrefix(cmd.FullName(), p.name), " ")
}

func (p *page) synopsis(cmd *cli.Command) {
	line := bold(p.invocation + " " + p.path(cmd))
	if len(ownFlags(cmd)) > 0 {
		line += ` [<options>]`
	}
	subs := subcommands(cmd)
	switch {
	case cmd.ArgsUsage != "":
		line += " " + escape(cmd.ArgsUsage)
	case len(subs) > 0:
		names := make([]string, len(subs))
		for i, sub := range subs {
			names[i] = sub.Name
		}
		line += " " + escape(strings.Join(names, "|"))
	}
	p.raw(line)
}

func (p *page) command(cmd *cli.Command) {
	heading := p.path(cmd)
	if cmd.ArgsUsage != "" {
		heading += " " + cmd.ArgsUsage
	}
	p.macro("SS", heading)
	if cmd.Usage != "" {
		p.text(sentence(cmd.Usage))
	}
	if len(cmd.Aliases) > 0 {
		p.macro("PP")
		p.text("Aliases: " + strings.Join(cmd.Aliases, ", "))
	}
	if cmd.Description != "" {
		p.macro("PP")
		p.paragraphs(cmd.Description)
	}
	p.flags(ownFlags(cmd))
	for _, sub := range subcommands(cmd) {
		p.command(sub)
	}
}

// ownFlags returns the flags to document under a subcommand. The help flag is
// on every command and is documented once, with the global options.
func ownFlags(cmd *cli.Command) []cli.Flag {
	return slices.DeleteFunc(cmd.VisibleFlags(), func(f cli.Flag) bool {
		return slices.Contains(f.Names(), helpName)
	})
}

func (p *page) flags(flags []cli.Flag) {
	for _, f := range flags {
		doc, ok := f.(cli.DocGenerationFlag)
		if !ok {
			continue
		}
		placeholder, usage := placeholderAndUsage(doc)
		p.macro("TP")
		p.raw(flagNames(f.Names(), placeholder))
		p.text(sentence(usage) + defaultText(f, doc))
	}
}

// placeholderAndUsage follows the library's convention for -h output: a word
// in backquotes in the usage text names the flag's value.
func placeholderAndUsage(doc cli.DocGenerationFlag) (placeholder, usage string) {
	usage = doc.GetUsage()
	if open := strings.IndexByte(usage, '`'); open >= 0 {
		if length := strings.IndexByte(usage[open+1:], '`'); length >= 0 {
			placeholder = usage[open+1 : open+1+length]
			usage = usage[:open] + placeholder + usage[open+length+2:]
		}
	}
	if !doc.TakesValue() {
		return "", usage
	}
	if placeholder == "" {
		placeholder = doc.TypeName()
	}
	if placeholder == "" {
		placeholder = "value"
	}
	return placeholder, usage
}

// flagNames renders "-f, --force" or "--base=<commit>", short names first as
// in git's own manual pages.
func flagNames(names []string, placeholder string) string {
	names = slices.Clone(names)
	slices.SortStableFunc(names, func(a, b string) int { return len(a) - len(b) })
	rendered := make([]string, len(names))
	for i, name := range names {
		switch {
		case len(name) == 1 && placeholder != "":
			rendered[i] = bold("-"+name) + " " + italic("<"+placeholder+">")
		case len(name) == 1:
			rendered[i] = bold("-" + name)
		case placeholder != "":
			rendered[i] = bold("--"+name) + "=" + italic("<"+placeholder+">")
		default:
			rendered[i] = bold("--" + name)
		}
	}
	return strings.Join(rendered, ", ")
}

func defaultText(f cli.Flag, doc cli.DocGenerationFlag) string {
	if required, ok := f.(cli.RequiredFlag); ok && required.IsRequired() {
		return ""
	}
	if !doc.IsDefaultVisible() || !doc.TakesValue() {
		return ""
	}
	value := doc.GetDefaultText()
	if value == "" {
		value = doc.GetValue()
	}
	if value == "" {
		return ""
	}
	return " Defaults to " + value + "."
}

// sentence makes a usage fragment such as "print the version" read as a
// sentence in running text.
func sentence(usage string) string {
	usage = strings.TrimSpace(usage)
	if usage == "" {
		return ""
	}
	if first := usage[0]; first >= 'a' && first <= 'z' {
		usage = string(first-'a'+'A') + usage[1:]
	}
	if !strings.ContainsAny(usage[len(usage)-1:], ".!?:") {
		usage += "."
	}
	return usage
}

// paragraphs renders text in which blank lines separate paragraphs and an
// indented block is shown as typed, for commands and examples.
func (p *page) paragraphs(text string) {
	blocks := strings.Split(strings.Trim(text, "\n"), "\n\n")
	for i, block := range blocks {
		if i > 0 {
			p.macro("PP")
		}
		lines := strings.Split(strings.Trim(block, "\n"), "\n")
		indent := commonIndent(lines)
		if indent == 0 {
			for _, line := range lines {
				p.text(line)
			}
			continue
		}
		p.macro("RS", "4")
		p.raw(".nf")
		for _, line := range lines {
			p.text(line[indent:])
		}
		p.raw(".fi")
		p.macro("RE")
	}
}

// commonIndent returns how many leading whitespace bytes all lines share.
func commonIndent(lines []string) int {
	indent := -1
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		n := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent < 0 || n < indent {
			indent = n
		}
	}
	return max(indent, 0)
}

// macro writes a request line. Arguments are quoted, so they may contain spaces.
func (p *page) macro(name string, args ...string) {
	p.b.WriteString("." + name)
	for _, arg := range args {
		p.b.WriteString(` "` + strings.ReplaceAll(escape(arg), `"`, `\(dq`) + `"`)
	}
	p.b.WriteString("\n")
}

// text writes one line of running text.
func (p *page) text(line string) {
	line = escape(line)
	// A line starting with a control character would be read as a request.
	if strings.HasPrefix(line, ".") || strings.HasPrefix(line, "'") {
		line = `\&` + line
	}
	p.raw(line)
}

// raw writes a line that is already roff.
func (p *page) raw(line string) {
	p.b.WriteString(line + "\n")
}

// escape makes text safe inside a roff line. A hyphen is written as \- so that
// options can be copied from the rendered page: a bare "-" may be typeset as a
// typographic hyphen, which a shell does not accept.
func escape(text string) string {
	return strings.NewReplacer(`\`, `\e`, `-`, `\-`).Replace(text)
}

func bold(text string) string   { return `\fB` + escape(text) + `\fR` }
func italic(text string) string { return `\fI` + escape(text) + `\fR` }
