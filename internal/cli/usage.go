package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// usage is what koll <command> --help prints after the description: how to
// call the command, examples, subcommands and its own flags. An agent reads
// it as a skill, so it leaves out what every command takes (--help, and
// --json, which koll --help mentions) and writes a switch as --hold, not
// --hold[=true|false].
func usage(c *cobra.Command) error {
	var b strings.Builder
	flags := flagUsages(c)
	subs := c.HasAvailableSubCommands()
	b.WriteString("Usage:\n")
	// A group runs only to print this help; a command with flags of its own
	// (koll serve) is a command too.
	if c.Runnable() && (!subs || flags != "") {
		line := c.CommandPath()
		if _, args, ok := strings.Cut(c.Use, " "); ok {
			line += " " + args
		}
		if flags != "" {
			line += " [flags]"
		}
		fmt.Fprintf(&b, "  %s\n", line)
	}
	if subs {
		fmt.Fprintf(&b, "  %s <command>\n", c.CommandPath())
	}
	if c.HasExample() {
		fmt.Fprintf(&b, "\nExamples:\n%s\n", strings.TrimRight(c.Example, "\n"))
	}
	if subs {
		b.WriteString("\nCommands:\n")
		width := 0
		for _, s := range c.Commands() {
			if s.IsAvailableCommand() && len(s.Name()) > width {
				width = len(s.Name())
			}
		}
		for _, s := range c.Commands() {
			if s.IsAvailableCommand() {
				fmt.Fprintf(&b, "  %-*s  %s\n", width, s.Name(), s.Short)
			}
		}
	}
	if flags != "" {
		b.WriteString("\nFlags:\n" + flags)
	}
	if subs {
		fmt.Fprintf(&b, "\n%s <command> --help describes one.\n", c.CommandPath())
	}
	_, err := io.WriteString(c.OutOrStdout(), b.String())
	return err
}

// flagUsages lists a command's own flags, one per line with their usage in
// a column.
func flagUsages(c *cobra.Command) string {
	var names, texts []string
	width := 0
	c.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" || f.Name == "json" {
			return
		}
		name := "    --" + f.Name
		if f.Shorthand != "" {
			name = "-" + f.Shorthand + ", --" + f.Name
		}
		varName, text := pflag.UnquoteUsage(f)
		switch varName {
		case "stringArray":
			varName = "string" // repeatable, which its usage says
		case "strings":
			varName = "list" // comma-separated or repeated
		}
		if varName != "" {
			name += " " + varName
		}
		switch d := f.DefValue; {
		case d == "" || d == "false" || d == "0" || d == "0s" || d == "[]":
		case f.Value.Type() == "string":
			text += fmt.Sprintf(" (default %q)", d)
		default:
			text += fmt.Sprintf(" (default %s)", d)
		}
		names, texts = append(names, name), append(texts, text)
		width = max(width, len(name))
	})
	var b strings.Builder
	for i := range names {
		fmt.Fprintf(&b, "  %-*s   %s\n", width, names[i], texts[i])
	}
	return b.String()
}
