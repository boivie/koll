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

// offlineHelp is koll --help with no server to fetch the guide from.
const offlineHelp = `koll is the command line of Koll, a task tracker for humans and AI agents
working together: every task has a plan of steps, and Koll always knows whose
turn it is.

The guide to working with Koll (the work loop, the concepts and every
command) comes from your Koll server, so that it matches it. No server is
configured. Point koll at one with an API token from its admin:

  export KOLL_URL=https://koll.example.com KOLL_TOKEN=koll_…

or save them in your config file with:

  koll login https://koll.example.com

then run koll --help again.

To run a server yourself:

  koll serve --data-dir ./data --public-url http://localhost:8080

It logs a sign-in link for its first admin. koll <command> --help describes
one command without a server.
`

// errNoServer is a guide asked for with no server configured.
var errNoServer = errors.New("no server configured: set KOLL_URL, or run koll login <url>, to read the guide")

// fetchGuide fetches the whole guide, or one topic of it.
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

// printGuide prints the whole guide, or says how to configure a server
// when none is.
func (a *app) printGuide(cmd *cobra.Command) error {
	text, err := a.fetchGuide(cmd.Context(), "")
	if errors.Is(err, errNoServer) {
		_, err = io.WriteString(a.env.Stdout, offlineHelp)
		return err
	}
	if err != nil {
		return err
	}
	_, err = io.WriteString(a.env.Stdout, text)
	return err
}

// useServerHelp makes koll --help print the server's guide. Cobra cannot
// return an error from a help function, so a failure is kept in env for
// Execute to answer.
func (a *app) useServerHelp(root *cobra.Command) {
	local := root.HelpFunc()
	root.SetHelpFunc(func(c *cobra.Command, args []string) {
		if c != root {
			local(c, args)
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
		Long: `Print the guide to working with Koll, from the server: the whole guide, or
one topic of it (koll help lists the topics). koll help <command> describes
a command, as koll <command> --help does.`,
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
