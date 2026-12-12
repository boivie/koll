// Package guide is the help text agents learn Koll from: markdown topics
// embedded in the server, plus a command summary and reference generated from
// the binary's own command tree, so they cannot drift from the commands they
// describe. The server serves the entrypoint (overview + compact command and
// topic index) at /api/v1/guide for koll --help, and each deeper topic on
// demand at /api/v1/guide/<topic> for koll help <topic>.
package guide

import (
	"embed"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

//go:embed topics/*.md
var topicFiles embed.FS

// Topic is one deeper part of the guide, read on demand with koll help <name>.
type Topic struct {
	Name    string
	Summary string
}

// topics is the deeper guide topics in reading order. Each but commands has a
// file topics/<name>.md; commands is generated. overview.md is the entrypoint
// printed by koll --help.
var topics = []Topic{
	{"concepts", "tasks, plans, steps, waiting, pushback and rounds, fields and Decisions, references, versions, times and errors"},
	{"gardening", "keeping a task's plan, summary and Decisions in shape, and when to ask a human"},
	{"attention", "what puts a task in your queue, and what clears it"},
	{"plan-document", "creating a task with its whole plan, or adding to a plan, in one call"},
	{"install", "getting the koll CLI that matches this server, and configuring it"},
	{"commands", "every command and all its flags"},
}

// Topics lists the deeper guide topics in reading order.
func Topics() []Topic { return append([]Topic(nil), topics...) }

// Options is what the guide says about the server serving it.
type Options struct {
	// Root is the binary's command tree, for the command summary and reference.
	Root *cobra.Command
	// ServerVersion and MinClientVersion are the server's version and the
	// oldest koll it accepts.
	ServerVersion, MinClientVersion string
	// InstallLine says where to download a koll that matches the server.
	InstallLine string
	// PublicURL is where agents reach the server.
	PublicURL string
}

// Guide is the rendered guide.
type Guide struct {
	overview string
	text     map[string]string
}

// New renders the entrypoint and every topic once.
func New(o Options) (*Guide, error) {
	vars := strings.NewReplacer(
		"{{server_version}}", o.ServerVersion,
		"{{min_client_version}}", o.MinClientVersion,
		"{{install}}", o.InstallLine,
		"{{public_url}}", strings.TrimRight(o.PublicURL, "/"),
		"{{topics}}", topicList(),
		"{{commands}}", Summary(o.Root),
	)
	ob, err := topicFiles.ReadFile("topics/overview.md")
	if err != nil {
		return nil, fmt.Errorf("guide overview: %w", err)
	}
	g := &Guide{
		overview: strings.TrimRight(vars.Replace(string(ob)), "\n") + "\n",
		text:     map[string]string{},
	}
	for _, t := range topics {
		if t.Name == "commands" {
			g.text[t.Name] = Reference(o.Root)
			continue
		}
		b, err := topicFiles.ReadFile("topics/" + t.Name + ".md")
		if err != nil {
			return nil, fmt.Errorf("guide topic %s: %w", t.Name, err)
		}
		g.text[t.Name] = vars.Replace(string(b))
	}
	return g, nil
}

// Overview is the entrypoint guide: the work loop, compact command index and
// topic list that koll --help prints.
func (g *Guide) Overview() string { return g.overview }

// Topic is one topic's text. "overview" returns the entrypoint and "all"
// returns the full concatenated guide.
func (g *Guide) Topic(name string) (string, bool) {
	switch name {
	case "overview":
		return g.overview, true
	case "all":
		return g.Full(), true
	}
	s, ok := g.text[name]
	return s, ok
}

// Full is the entrypoint followed by every topic in reading order.
func (g *Guide) Full() string {
	parts := make([]string, 0, len(topics)+1)
	parts = append(parts, strings.TrimRight(g.overview, "\n"))
	for _, t := range topics {
		parts = append(parts, strings.TrimRight(g.text[t.Name], "\n"))
	}
	return strings.Join(parts, "\n\n") + "\n"
}

// Names lists the topic names, for an error naming the ones that exist.
func Names() []string {
	out := make([]string, len(topics))
	for i, t := range topics {
		out[i] = t.Name
	}
	return out
}

func topicList() string {
	var b strings.Builder
	for _, t := range topics {
		fmt.Fprintf(&b, "  %-14s %s\n", t.Name, t.Summary)
	}
	return strings.TrimRight(b.String(), "\n")
}

// Summary is the compact top-level command and group index for koll --help,
// leaving flags and subcommands to koll <command> --help and koll help commands.
func Summary(root *cobra.Command) string {
	if root == nil {
		return "(This server has no command tree to describe.)"
	}
	var cmds, groups []*cobra.Command
	hasServe := false
	width := 0
	for _, c := range root.Commands() {
		if c.Hidden || c.Name() == "help" || c.Name() == "completion" {
			continue
		}
		if c.Name() == "serve" {
			hasServe = true
			continue
		}
		if c.HasSubCommands() {
			groups = append(groups, c)
			if len(c.Name()) > width {
				width = len(c.Name())
			}
		} else {
			cmds = append(cmds, c)
			if len(c.Use) > width {
				width = len(c.Use)
			}
		}
	}
	var b strings.Builder
	b.WriteString("Every command also takes `--json`. Run `koll <command> --help` for flags and\n")
	b.WriteString("details, `koll <group> --help` for a group's subcommands, or `koll help commands`\n")
	b.WriteString("for every command and flag at once.\n")
	if len(cmds) > 0 {
		b.WriteString("\nCommands:\n")
		for _, c := range cmds {
			fmt.Fprintf(&b, "  %-*s  %s\n", width, c.Use, c.Short)
		}
	}
	if len(groups) > 0 {
		b.WriteString("\nGroups:\n")
		for _, c := range groups {
			fmt.Fprintf(&b, "  %-*s  %s\n", width, c.Name(), c.Short)
		}
	}
	if hasServe {
		b.WriteString("\nTo run a server: `koll serve --help`.")
	}
	return strings.TrimRight(b.String(), "\n")
}

// Reference is the command reference: every command of the tree under
// root, with its arguments, what it does and its flags.
func Reference(root *cobra.Command) string {
	var b strings.Builder
	b.WriteString(`# Commands

Every command of this koll, generated from its own command tree. Arguments
in <angle brackets> are required, [square brackets] optional. Every command
also takes --json, which prints the API's JSON response instead of text.
koll <command> --help describes one command in full.

  koll help [topic]
      This guide, or one topic of it.
`)
	if root == nil {
		b.WriteString("\n(This server has no command tree to describe.)\n")
		return b.String()
	}
	for _, c := range Commands(root)[1:] {
		fmt.Fprintf(&b, "\n  %s\n      %s\n", Usage(c), c.Short)
		if flags := flagLines(c); flags != "" {
			b.WriteString(flags)
		}
	}
	return b.String()
}

// Commands is every visible command under root, root first, in the order
// of the tree (Cobra sorts each level by name).
func Commands(root *cobra.Command) []*cobra.Command {
	var out []*cobra.Command
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Hidden || c.Name() == "help" || c.Name() == "completion" {
			return
		}
		out = append(out, c)
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
	return out
}

// Usage is the command's path with its arguments, as its Use spells them.
func Usage(c *cobra.Command) string {
	line := c.CommandPath()
	if _, args, ok := strings.Cut(c.Use, " "); ok {
		line += " " + args
	}
	return line
}

// Flag is one of a command's own flags, as the reference describes it.
type Flag struct {
	// Name is how it is written, with its shorthand first: "-f, --file".
	Name string
	// Value names what it takes, such as "string" or "list"; empty for a
	// switch.
	Value string
	// Usage is what it does, and Default its default when that is worth
	// saying (not false, 0 or empty).
	Usage, Default string
}

// Flags lists a command's own flags, sorted by name, leaving out --help and
// --json, which every command takes.
func Flags(c *cobra.Command) []Flag {
	var flags []*pflag.Flag
	c.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" || f.Name == "json" {
			return
		}
		flags = append(flags, f)
	})
	sort.Slice(flags, func(i, j int) bool { return flags[i].Name < flags[j].Name })
	out := make([]Flag, len(flags))
	for i, f := range flags {
		name := "--" + f.Name
		if f.Shorthand != "" {
			name = "-" + f.Shorthand + ", " + name
		}
		varName, text := pflag.UnquoteUsage(f)
		switch varName {
		case "stringArray":
			varName = "string" // repeatable, which its usage says
		case "strings":
			varName = "list" // comma-separated or repeated
		}
		out[i] = Flag{Name: name, Value: varName, Usage: text}
		if f.DefValue != "" && f.DefValue != "false" && f.DefValue != "0" && f.DefValue != "[]" {
			out[i].Default = f.DefValue
		}
	}
	return out
}

// flagLines lists a command's own flags, one per line.
func flagLines(c *cobra.Command) string {
	var b strings.Builder
	for _, f := range Flags(c) {
		name, text := f.Name, f.Usage
		if f.Value != "" {
			name += " " + f.Value
		}
		if f.Default != "" {
			text += fmt.Sprintf(" (default %s)", f.Default)
		}
		fmt.Fprintf(&b, "      %s: %s\n", name, text)
	}
	return b.String()
}
