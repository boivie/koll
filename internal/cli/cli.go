// Package cli is the koll command line: a thin HTTP client of a Koll server.
// It shares the API's request and response types and nothing else, so what
// an agent can do from the CLI is exactly what the API allows.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/version"
)

// Env is what the CLI reads from and writes to, so tests can run it against
// a test server with their own environment and output.
type Env struct {
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	Getenv    func(string) string
	ConfigDir func() (string, error)
	// Getwd is the directory the command runs in, which decides the task
	// session it is sent in; os.Getwd when nil.
	Getwd func() (string, error)
	HTTP  *http.Client
	// Version is the version the CLI reports to the server.
	Version string

	// helpErr is koll --help's failure, which Cobra gives no way to return.
	helpErr error
}

// DefaultEnv is the process's own environment.
func DefaultEnv() *Env {
	return &Env{
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv,
		ConfigDir: os.UserConfigDir, Getwd: os.Getwd, HTTP: &http.Client{Timeout: 60 * time.Second},
		Version: version.Version,
	}
}

// app is one run of the CLI.
type app struct {
	env  *Env
	json bool // --json: print the API's response instead of text
}

// Root builds the koll command with every CLI command, plus extra (the
// server's own commands, which live with the server).
func Root(env *Env, extra ...*cobra.Command) *cobra.Command {
	a := &app{env: env}
	root := &cobra.Command{
		Use:           "koll",
		Short:         "Koll: whose turn is it?",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          noArgs,
		RunE:          func(cmd *cobra.Command, _ []string) error { return a.printGuide(cmd) },
	}
	a.useServerHelp(root)
	root.SetUsageFunc(usage)
	// Shell completion is for people at a terminal; to an agent reading the
	// command list it is one more thing to skip.
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetIn(env.Stdin)
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)
	root.PersistentFlags().BoolVar(&a.json, "json", false, "print the API's JSON response instead of text")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	root.AddCommand(a.loginCmd(), a.whoamiCmd(), a.boardsCmd(), a.showCmd(), a.taskCmd(), a.planCmd(), a.summaryCmd(),
		a.decisionCmd(), a.sectionCmd(), a.groupCmd(), a.stepCmd(), a.claimCmd(), a.releaseCmd(), a.completeCmd(), a.fieldCmd(),
		a.dropCmd(), a.pushbackCmd(), a.reopenCmd(), a.driverCmd(), a.ackCmd(), a.askCmd(), a.answerCmd(), a.waitCmd(),
		a.resumeCmd(), a.commentCmd(), a.attentionCmd(), a.nextCmd(), a.needsCmd(), a.waitingCmd(), a.boardCmd(),
		a.logCmd(), a.artifactCmd(), a.sessionCmd(), a.skillCmd())
	root.AddCommand(extra...)
	return root
}

// Execute runs root, a command Root built with env, as main does, and
// answers the error to exit with.
func Execute(ctx context.Context, env *Env, root *cobra.Command) error {
	err := root.ExecuteContext(ctx)
	if err == nil {
		err, env.helpErr = env.helpErr, nil
	}
	return err
}

// usageError is a command called wrongly: an unknown flag, a missing
// argument. It exits 2.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

func usagef(format string, args ...any) error { return usageError{fmt.Errorf(format, args...)} }

// exactArgs is cobra.ExactArgs as a usage error, naming what is missing.
func exactArgs(names ...string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != len(names) {
			return usagef("%s takes %d argument(s): %s (got %d)", cmd.CommandPath(), len(names), strings.Join(names, " "), len(args))
		}
		return nil
	}
}

func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return usagef("unknown command %q for %q", args[0], cmd.CommandPath())
	}
	return nil
}

// group is a command that only holds subcommands. Run with an unknown
// subcommand it is a usage error, not help, so a script notices.
func group(use, short string, cmds ...*cobra.Command) *cobra.Command {
	g := &cobra.Command{
		Use: use, Short: short, Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	g.AddCommand(cmds...)
	return g
}

// APIError is a refusal or failure the server answered with.
type APIError struct {
	Status int
	Body   types.Error
}

func (e *APIError) Error() string { return e.Body.Message }

// Exit codes. They tell an agent what kind of failure it hit without
// parsing the message.
const (
	ExitOK      = 0
	ExitError   = 1 // the network, the server, a bug, or the CLI's own setup
	ExitUsage   = 2 // called wrongly: a bad argument or a reference to nothing
	ExitRefused = 3 // a rule refused it or someone else changed it first
)

// exitFor maps every error code the server sends to an exit code. It is the
// only place that does.
var exitFor = map[string]int{
	"invalid":              ExitUsage,
	"not_found":            ExitUsage,
	"conflict":             ExitRefused,
	"claimed":              ExitRefused,
	"not_ready":            ExitRefused,
	"missing_fields":       ExitRefused,
	"reason_required":      ExitRefused,
	"forbidden":            ExitRefused,
	"forbidden_for_agents": ExitRefused,
	"client_too_old":       ExitError,
	"unauthenticated":      ExitError,
	"session_ended":        ExitError,
	"outside_session":      ExitRefused,
	"no_session":           ExitRefused,
	"internal":             ExitError,
}

// ExitCode is the process exit code for an error Execute returned.
func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	var ae *APIError
	if errors.As(err, &ae) {
		if c, ok := exitFor[ae.Body.Code]; ok {
			return c
		}
		return ExitError
	}
	var ue usageError
	// Cobra makes these two itself, as plain errors.
	msg := err.Error()
	if errors.As(err, &ue) || strings.HasPrefix(msg, "unknown command") || strings.HasPrefix(msg, "required flag") {
		return ExitUsage
	}
	return ExitError
}

// PrintError writes err for a person or an agent to act on: the server's
// code and message, then any details.
func PrintError(w io.Writer, err error) {
	var ae *APIError
	if !errors.As(err, &ae) {
		fmt.Fprintf(w, "error: %s\n", err)
		return
	}
	fmt.Fprintf(w, "error (%s): %s\n", ae.Body.Code, ae.Body.Message)
	d := ae.Body.Details
	if d == nil {
		return
	}
	if len(d.MissingFields) > 0 {
		fmt.Fprintf(w, "missing fields: %s\n", strings.Join(d.MissingFields, ", "))
	}
	if d.Claimant != "" {
		fmt.Fprintf(w, "claimed by: %s\n", d.Claimant)
	}
	for _, e := range d.Errors {
		if e.Location != "" {
			fmt.Fprintf(w, "  %s: %s\n", e.Location, e.Message)
		} else {
			fmt.Fprintf(w, "  %s\n", e.Message)
		}
	}
}

// readLine reads one trimmed line from stdin.
func readLine(r io.Reader) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}
