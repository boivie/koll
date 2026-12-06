// Package guide is the help text agents learn Koll from: markdown topics
// embedded in the server, plus a command reference generated from the
// binary's own command tree, so it cannot drift from the commands it
// describes. The server serves it; koll --help prints it.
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

// Topic is one part of the guide, read alone with koll help <name>.
type Topic struct {
	Name    string
	Summary string
}

// topics is the guide in reading order. Each but commands has a file
// topics/<name>.md; commands is generated.
var topics = []Topic{
	{"overview", "what Koll is, and the work loop: next, show, claim, then complete, ask, wait or drop"},
	{"concepts", "tasks, plans, steps, waiting, fields and Decisions, references, versions, times and errors"},
	{"gardening", "keeping a task's plan, summary and Decisions in shape, and when to ask a human"},
	{"attention", "what puts a task in your queue, and what clears it"},
	{"plan-document", "creating a task with its whole plan, or adding to a plan, in one call"},
	{"install", "getting the koll CLI that matches this server, and configuring it"},
	{"commands", "every command and its flags"},
}

// Topics lists the guide's topics in reading order.
func Topics() []Topic { return append([]Topic(nil), topics...) }

// Options is what the guide says about the server serving it.
type Options struct {
	// Root is the binary's command tree, for the command reference.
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
	text map[string]string
}

// New renders every topic once.
func New(o Options) (*Guide, error) {
	vars := strings.NewReplacer(
		"{{server_version}}", o.ServerVersion,
		"{{min_client_version}}", o.MinClientVersion,
		"{{install}}", o.InstallLine,
		"{{public_url}}", strings.TrimRight(o.PublicURL, "/"),
		"{{topics}}", topicList(),
	)
	g := &Guide{text: map[string]string{}}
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

// Topic is one topic's text.
func (g *Guide) Topic(name string) (string, bool) {
	s, ok := g.text[name]
	return s, ok
}

// Full is every topic in reading order: what koll --help prints.
func (g *Guide) Full() string {
	parts := make([]string, len(topics))
	for i, t := range topics {
		parts[i] = strings.TrimRight(g.text[t.Name], "\n")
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
		fmt.Fprintf(&b, "\n  %s\n      %s\n", usage(c), c.Short)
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

// usage is the command's path with its arguments, as its Use spells them.
func usage(c *cobra.Command) string {
	line := c.CommandPath()
	if _, args, ok := strings.Cut(c.Use, " "); ok {
		line += " " + args
	}
	return line
}

// flagLines lists a command's own flags, one per line, sorted by name.
func flagLines(c *cobra.Command) string {
	var flags []*pflag.Flag
	c.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" || f.Name == "json" {
			return
		}
		flags = append(flags, f)
	})
	sort.Slice(flags, func(i, j int) bool { return flags[i].Name < flags[j].Name })
	var b strings.Builder
	for _, f := range flags {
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
		if varName != "" {
			name += " " + varName
		}
		if f.DefValue != "" && f.DefValue != "false" && f.DefValue != "0" && f.DefValue != "[]" {
			text += fmt.Sprintf(" (default %s)", f.DefValue)
		}
		fmt.Fprintf(&b, "      %s: %s\n", name, text)
	}
	return b.String()
}
