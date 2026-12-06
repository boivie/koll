// Command koll is the Koll server (koll serve) and the CLI that talks to it.
package main

import (
	"context"
	"fmt"
	"os"
	// Time zones must resolve on a host or container without a zoneinfo
	// database.
	_ "time/tzdata"

	"github.com/spf13/cobra"

	"github.com/boivie/koll/internal/cli"
	"github.com/boivie/koll/internal/version"
)

func main() {
	env := cli.DefaultEnv()
	if err := cli.Execute(context.Background(), env, newRootCmd(env)); err != nil {
		cli.PrintError(os.Stderr, err)
		os.Exit(cli.ExitCode(err))
	}
}

// newRootCmd is the whole koll command: the CLI, plus the server's own
// commands, which only this binary's main package may build since they open
// the database.
func newRootCmd(env *cli.Env) *cobra.Command {
	return cli.Root(env, newServeCmd(), newVersionCmd())
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print this binary's version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			built := ""
			if version.BuiltAt != "" {
				built = " (built " + version.BuiltAt + ")"
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "koll %s%s\n", version.Version, built)
			return err
		},
	}
}
