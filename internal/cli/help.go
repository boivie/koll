package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/spf13/cobra"
)

// The guide to working with Koll belongs to the server, which serves the
// version that matches it; this binary knows only how to fetch it. A
// command's own --help stays local, since it describes the binary in hand.

// offlineHeader is the intro of koll --help with no server configured.
const offlineHeader = `koll is the command line of Koll, a task tracker for humans and AI agents
working together: every task has a plan of steps, and Koll always knows whose
turn it is.

The guide to working with Koll (the work loop, the concepts and the command
reference) comes from your Koll server, so that it matches it. No server is
configured. Point koll at one with an API token from its admin:

  export KOLL_URL=https://koll.example.com KOLL_TOKEN=koll_…

or save them in your config file with:

  koll login https://koll.example.com

then run koll --help again.
`

const offlineFooter = `
To run a server yourself:

  koll serve --data-dir ./data --public-url http://localhost:8080

It logs a sign-in link for its first admin. koll <command> --help describes
one command without a server.
`

// unreachableHeader is the intro of koll --help when the configured server
// cannot be reached.
const unreachableHeader = `koll is the command line of Koll, a task tracker for humans and AI agents
working together: every task has a plan of steps, and Koll always knows whose
turn it is.

The guide to working with Koll comes from your Koll server, which did not
answer (see stderr). Run koll <command> --help for one command's flags, or
koll <group> --help for a group's subcommands.
`

// commandTopics names the guide topics most useful before running a command.
// A subcommand inherits its group's topics unless it has its own entry.
var commandTopics = map[string][]string{
	"koll ack":         {"attention"},
	"koll answer":      {"concepts"},
	"koll artifact":    {"concepts"},
	"koll ask":         {"concepts"},
	"koll attention":   {"attention"},
	"koll comment":     {"attention"},
	"koll decision":    {"gardening", "concepts"},
	"koll driver":      {"concepts", "gardening"},
	"koll field":       {"concepts"},
	"koll login":       {"install"},
	"koll plan":        {"plan-document", "gardening"},
	"koll pushback":    {"concepts"},
	"koll reopen":      {"concepts"},
	"koll resume":      {"concepts"},
	"koll section":     {"gardening", "concepts"},
	"koll session":     {"concepts"},
	"koll step":        {"gardening", "concepts"},
	"koll summary":     {"gardening"},
	"koll task":        {"concepts"},
	"koll task create": {"plan-document", "concepts"},
	"koll wait":        {"concepts"},
}

// errNoServer is a guide asked for with no server configured.
var errNoServer = errors.New("no server configured: set KOLL_URL, or run koll login <url>, to read the guide")

// fetchGuide fetches the entrypoint guide, or one topic of it.
func (a *app) fetchGuide(ctx context.Context, topic string) (string, error) {
	c, err := a.loadConfig()
	if err != nil {
		return "", err
	}
	if c.URL == "" {
		return "", errNoServer
	}
	if ctx == nil {
		ctx = context.Background()
	}
	path := "/guide"
	if topic != "" {
		path += "/" + esc(topic)
	}
	// The guide needs no token, and sending none means a revoked or
	// mistyped one cannot keep an agent from reading how to fix it.
	resp, err := a.clientFor(config{URL: c.URL}).request(ctx, http.MethodGet, path, nil, "", nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close() //nolint:errcheck
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read the guide from %s: %w", c.URL, err)
	}
	return string(b), nil
}

// printGuide prints the server's guide, falling back to local command help
// when no server is configured or the server cannot be reached. An explicit
// API refusal (such as client_too_old) still fails so the caller notices.
func (a *app) printGuide(cmd *cobra.Command) error {
	text, err := a.fetchGuide(cmd.Context(), "")
	if errors.Is(err, errNoServer) {
		_, err = io.WriteString(a.env.Stdout, offlineHeader+localCommandSummary(cmd.Root())+offlineFooter)
		return err
	}
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) {
			return err
		}
		fmt.Fprintf(a.env.Stderr, "(guide unavailable: %s)\n", err)
		_, err = io.WriteString(a.env.Stdout, unreachableHeader+localCommandSummary(cmd.Root())+"\nTo run a server: koll serve --help.\n")
		return err
	}
	_, err = io.WriteString(a.env.Stdout, text)
	return err
}

// localCommandSummary formats a compact index of root's top-level commands
// and groups for offline help, matching the server guide's structure.
func localCommandSummary(root *cobra.Command) string {
	var cmds, groups []*cobra.Command
	width := 0
	for _, c := range root.Commands() {
		if c.Hidden || c.Name() == "help" || c.Name() == "completion" || c.Name() == "serve" {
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
	return b.String()
}

// seeAlso returns the "See also: ..." line for a subcommand, or "".
func seeAlso(c *cobra.Command) string {
	for cur := c; cur != nil && cur.HasParent(); cur = cur.Parent() {
		if topics, ok := commandTopics[cur.CommandPath()]; ok {
			parts := make([]string, len(topics))
			for i, t := range topics {
				parts[i] = "koll help " + t
			}
			return "See also: " + strings.Join(parts, ", ")
		}
	}
	return ""
}

// useServerHelp makes koll --help print the server's guide. Cobra cannot
// return an error from a help function, so a failure is kept in env for
// Execute to answer.
func (a *app) useServerHelp(root *cobra.Command) {
	local := root.HelpFunc()
	root.SetHelpFunc(func(c *cobra.Command, args []string) {
		if c != root {
			local(c, args)
			if line := seeAlso(c); line != "" {
				fmt.Fprintf(c.OutOrStdout(), "\n%s\n", line)
			}
			return
		}
		if err := a.printGuide(c); err != nil {
			a.env.helpErr = err
		}
	})
	root.SetHelpCommand(a.helpCmd(root))
}

func (a *app) helpCmd(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "help [topic]",
		Short: "Print the guide to working with Koll, or one topic of it",
		Long: `Print the guide to working with Koll, from the server: the overview and
command index, one topic of it (koll help lists the topics), or all topics
with koll help all. koll help <command> describes a command, as
koll <command> --help does.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return a.printGuide(cmd)
			}
			var err error
			if len(args) == 1 {
				var text string
				text, err = a.fetchGuide(cmd.Context(), args[0])
				if err == nil {
					_, err = io.WriteString(a.env.Stdout, text)
					return err
				}
				var ae *APIError
				if !errors.Is(err, errNoServer) && !(errors.As(err, &ae) && ae.Body.Code == "not_found") {
					return err
				}
			}
			// Not a topic: perhaps a command, as in koll help claim.
			if c, rest, ferr := root.Find(args); ferr == nil && c != root && len(rest) == 0 {
				return c.Help()
			}
			if err != nil {
				return err
			}
			return usagef("no guide topic or command %q; koll help lists the topics", strings.Join(args, " "))
		},
	}
}
