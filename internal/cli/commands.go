package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"

	"github.com/boivie/koll/internal/api/types"
)

// emit prints a command's result: the API's response with --json, else the
// text.
func (a *app) emit(raw []byte, text func(w io.Writer)) error {
	if a.json {
		var buf bytes.Buffer
		if err := json.Indent(&buf, bytes.TrimSpace(raw), "", "  "); err != nil {
			return err
		}
		buf.WriteByte('\n')
		_, err := a.env.Stdout.Write(buf.Bytes())
		return err
	}
	text(a.env.Stdout)
	return nil
}

// resolve turns a reference into a full one. A full path of the kind asked
// for needs no request; anything shorter asks the server, which knows the
// caller's boards.
func (a *app) resolve(cmd *cobra.Command, c *client, ref, kind string) (types.Resolved, error) {
	parts := strings.Split(strings.Trim(ref, "/"), "/")
	switch {
	case kind == "task" && len(parts) == 2:
		return types.Resolved{Kind: kind, Path: strings.Join(parts, "/"), Board: parts[0], Task: parts[1]}, nil
	case (kind == "step" || kind == "section" || kind == "group") && len(parts) == 3:
		return types.Resolved{Kind: kind, Path: strings.Join(parts, "/"), Board: parts[0], Task: parts[1], Name: parts[2]}, nil
	}
	var r types.Resolved
	_, err := c.do(cmd.Context(), http.MethodGet, "/resolve", url.Values{"ref": {ref}, "kind": {kind}}, nil, &r)
	return r, err
}

func taskURL(r types.Resolved) string {
	return "/boards/" + esc(r.Board) + "/tasks/" + esc(r.Task)
}

func stepURL(r types.Resolved) string { return taskURL(r) + "/steps/" + esc(r.Name) }

func sectionURL(r types.Resolved) string { return taskURL(r) + "/sections/" + esc(r.Name) }

func groupURL(r types.Resolved) string { return taskURL(r) + "/groups/" + esc(r.Name) }

// Account commands

func (a *app) loginCmd() *cobra.Command {
	var token string
	cmd := &cobra.Command{
		Use:   "login <url>",
		Short: "Save the server URL and your API token for later commands",
		Long: `Save the server URL and an API token from an admin to your config file, after
checking them with the server. The token is read from --token, else from
stdin. KOLL_URL and KOLL_TOKEN, when set, win over the file.`,
		Example: `  koll login https://koll.example.com --token koll_…`,
		Args:    exactArgs("<url>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if token == "" {
				fmt.Fprintln(a.env.Stderr, "Paste your API token and press Enter:")
				var err error
				if token, err = readLine(a.env.Stdin); err != nil {
					return err
				}
			}
			if token == "" {
				return usagef("no token given: pass --token or type it on stdin")
			}
			c := config{URL: strings.TrimRight(args[0], "/"), Token: token}
			var me types.Me
			if _, err := a.clientFor(c).do(cmd.Context(), http.MethodGet, "/me", nil, nil, &me); err != nil {
				return err
			}
			p, err := a.writeConfig(c)
			if err != nil {
				return err
			}
			fmt.Fprintf(a.env.Stdout, "logged in to %s as %s (%s); saved to %s\n", c.URL, me.Member.Handle, me.Member.Kind, p)
			return nil
		},
	}
	cmd.Flags().StringVar(&token, "token", "", "the API token (read from stdin when left out)")
	return cmd
}

func (a *app) whoamiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Who you are signed in as, your boards, and this directory's task session",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := a.config()
			if err != nil {
				return err
			}
			// Sent in no session, so it answers also where the directory's
			// session has ended, saying how.
			c := a.clientFor(cfg)
			var me types.Me
			raw, err := c.do(cmd.Context(), http.MethodGet, "/me", nil, nil, &me)
			if err != nil {
				return err
			}
			e, ts, unknown, err := a.dirSession(cmd, c, cfg)
			if err != nil {
				return err
			}
			if ts != nil {
				me.Session = ts
				if raw, err = json.Marshal(me); err != nil {
					return err
				}
			}
			return a.emit(raw, func(w io.Writer) {
				m := me.Member
				admin := ""
				if m.IsAdmin {
					admin = ", admin"
				}
				fmt.Fprintf(w, "%s (%s%s) · time zone %s\n", m.Handle, m.Kind, admin, me.EffectiveTimeZone)
				slugs := make([]string, len(me.Boards))
				for i, b := range me.Boards {
					slugs[i] = b.Slug
				}
				fmt.Fprintf(w, "boards: %s\n", orNone(strings.Join(slugs, ", ")))
				if me.TokenKind == "session" {
					fmt.Fprintln(w, "token: session-only (writes need a task session: koll session start <task>)")
				}
				if unknown {
					printUnknownSession(w, e)
				}
				if s := me.Session; s != nil {
					printSession(w, *s)
				}
			})
		},
	}
}

// printSession says which task session the directory is in, or how
// it ended and what to do then.
func printSession(w io.Writer, s types.TaskSession) {
	name := sessionWords(s.ID, s.Label)
	if s.EndedAt == nil {
		fmt.Fprintf(w, "session: %s on %s, since %s\n", name, s.Task, fmtTime(s.CreatedAt))
		if s.URL != "" {
			fmt.Fprintf(w, "session url: %s\n", s.URL)
		}
		return
	}
	at := fmtTime(*s.EndedAt)
	var how string
	switch s.EndedReason {
	case "taken_over":
		how = fmt.Sprintf("taken over by session %s at %s", sessionWords(s.ReplacedBy, s.ReplacedByLabel), at)
	case "switched":
		how = fmt.Sprintf("switched to session %s at %s", sessionWords(s.ReplacedBy, s.ReplacedByLabel), at)
	case "deactivated":
		how = "ended with koll session end at " + at
	case "ended":
		how = fmt.Sprintf("ended by %s at %s", s.EndedBy, at)
	case "token_revoked":
		how = "ended at " + at + ", its token revoked"
	default:
		how = "ended at " + at
	}
	fmt.Fprintf(w, "session: %s on %s, ended: %s\n", name, s.Task, how)
	fmt.Fprintf(w, "other commands fail here until koll session start %s (take it back) or koll session end (leave it)\n", s.Task)
}

func (a *app) boardsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "boards",
		Short: "The boards you are on",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var me types.Me
			raw, err := c.do(cmd.Context(), http.MethodGet, "/me", nil, nil, &me)
			if err != nil {
				return err
			}
			if a.json {
				var buf bytes.Buffer
				if err := json.NewEncoder(&buf).Encode(types.Boards{Boards: me.Boards}); err != nil {
					return err
				}
				raw = buf.Bytes()
			}
			return a.emit(raw, func(w io.Writer) {
				if len(me.Boards) == 0 {
					fmt.Fprintln(w, "no boards: ask an admin to put you on one")
				}
				for _, b := range me.Boards {
					archived := ""
					if b.ArchivedAt != nil {
						archived = " (archived)"
					}
					fmt.Fprintf(w, "%s · %s%s\n", b.Slug, b.Name, archived)
				}
			})
		},
	}
}

// show

func (a *app) showCmd() *cobra.Command {
	var rounds bool
	cmd := &cobra.Command{
		Use:   "show <task-or-step>",
		Short: "Show a task (its brief and plan), a step (in full) or a group of steps",
		Long: `Show a task: its brief (summary, Decisions, description) and a compact plan
without step descriptions. Or show a step in full: its description, fields
and the outcomes of the steps it comes after, past asks with their answers,
and for a wait step its looks. Each prints the version an edit takes
(--version). References are board/task and board/task/step; the board can be
left out when the rest is unambiguous. Read a task and its step before you
work on it: the description holds the task's working rules.

A group of steps is one thing that lands as one, such as a commit. In a
task's plan, a group under way shows its steps; one that is done, dropped
or not reached is one line. A step in a group shows the group first, and
before its own description the group's, which is the spec of the whole,
and the fields its other steps have filled. Show a group (board/task/group)
for its description, what it comes after, and every step in it.

A step that came back no (koll pushback) shows each turn that ended in no
as a line where it happened, before the work it led to. Rounds that are
over fold into one line; --rounds shows them. A step in a round shows the
round and what came back; a gate its prepared rework and its pushbacks.`,
		Example: `  koll show house/paint-the-house
  koll show house/paint-the-house/call-painters
  # A group of steps, and a step in it
  koll show acme/login-fix/fix-form
  koll show acme/login-fix/fix-form-open-the-pr`,
		Args: exactArgs("<task-or-step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			// A full path names a step or a group alike, so the server
			// says which.
			r, err := a.resolve(cmd, c, args[0], "any")
			if err != nil {
				return err
			}
			switch r.Kind {
			case "task":
				var t types.Task
				raw, err := c.do(cmd.Context(), http.MethodGet, taskURL(r), nil, nil, &t)
				if err != nil {
					return err
				}
				return a.emit(raw, func(w io.Writer) { printTask(w, t, rounds) })
			case "step":
				var s types.Step
				raw, err := c.do(cmd.Context(), http.MethodGet, stepURL(r), nil, nil, &s)
				if err != nil {
					return err
				}
				return a.emit(raw, func(w io.Writer) { printStep(w, s) })
			case "group":
				var g types.GroupDetail
				raw, err := c.do(cmd.Context(), http.MethodGet, groupURL(r), nil, nil, &g)
				if err != nil {
					return err
				}
				return a.emit(raw, func(w io.Writer) { printGroup(w, g) })
			}
			return usagef("%s is a section; show its task, %s/%s", r.Path, r.Board, r.Task)
		},
	}
	cmd.Flags().BoolVar(&rounds, "rounds", false, "a task: show the rounds that are over, which fold by default")
	return cmd
}

// task

func (a *app) taskCmd() *cobra.Command {
	return group("task", "Create and change tasks",
		a.taskCreateCmd(), a.taskEditCmd(),
		explain(a.taskStateCmd("hold", "on_hold", "Put a task on hold: its steps leave everyone's queues until it is active again", false),
			`Put a task on hold: it is being planned, or paused. Its steps leave every
queue, keeping their state, until koll task activate. Hold a task whose
drafted plan a human should approve before work starts, and ask its driver
to make it active again.`,
			`  koll task hold house/paint-the-house`),
		explain(a.taskStateCmd("activate", "active", "Make a task active again", false),
			`Make a task active, from on hold, done or abandoned: its steps whose turn
has come are in queues again. Unrelated to task sessions (koll session).`,
			`  koll task activate house/paint-the-house`),
		explain(a.taskStateCmd("done", "done", "Mark a task done", false),
			`Mark a task done. Steps still unfinished keep their state and leave every
queue. Do it when its steps are done and its description lets you;
otherwise ask its driver in a comment that @mentions them.`,
			`  koll task done house/paint-the-house`),
		explain(a.taskStateCmd("abandon", "abandoned", "Give up a task, optionally saying why", true),
			`Give up a task: its steps leave every queue, keeping their state, and
--reason is shown with its state.`,
			`  koll task abandon house/paint-the-house --reason "we are moving instead"`),
	)
}

// explain gives a command built for several uses its own description and
// examples.
func explain(c *cobra.Command, long, example string) *cobra.Command {
	c.Long, c.Example = long, example
	return c
}

func (a *app) taskCreateCmd() *cobra.Command {
	var in types.CreateTask
	var board, file string
	cmd := &cobra.Command{
		Use:   "create [sentence]",
		Short: "Create a task: with a title, from one sentence, or from a plan document",
		Long: `Create a task on a board in one of three ways (see Examples): with a title
and no plan yet; from one sentence, which becomes its description, its start
the title, and its plan one step for an agent to scope the task and propose
a plan; or with its whole plan from a plan document (YAML or JSON; - reads
stdin), whose board: may stand in for --board. A plan document is refused as
a whole, with every error in it, so nothing is created until it is right;
koll help plan-document says how to write one. You drive the task unless
--driver names someone else.`,
		Example: `  # A title, no plan yet
  koll task create --board house --title "Paint the house"
  # From one sentence: one step for an agent to scope it and propose a plan
  koll task create --board house "I want my house painted next year"
  # With its whole plan, from a plan document
  koll task create -f plan.yaml`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return usagef("%s takes at most one argument, the sentence; quote it (got %d)", cmd.CommandPath(), len(args))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			fl := cmd.Flags()
			modes := 0
			for _, on := range []bool{file != "", fl.Changed("title"), len(args) == 1} {
				if on {
					modes++
				}
			}
			if modes != 1 {
				return usagef("give one of: a title (--title), a sentence, or a plan document (-f)")
			}
			var doc []byte
			ctype := "application/json"
			switch {
			case file != "":
				for _, name := range []string{"slug", "description", "driver", "due", "hold"} {
					if fl.Changed(name) {
						return usagef("--%s cannot be used with -f: put it in the document", name)
					}
				}
				var err error
				if doc, ctype, err = a.readDocument(file); err != nil {
					return err
				}
				if board == "" {
					if board, err = documentBoard(doc); err != nil {
						return err
					}
				}
			case len(args) == 1:
				if fl.Changed("description") {
					return usagef("--description cannot be used with a sentence: the sentence is the description")
				}
				in.Sentence = args[0]
			}
			if board == "" {
				return usagef("say which board: --board, or board: in the document")
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			if doc == nil {
				if doc, err = json.Marshal(in); err != nil {
					return err
				}
			}
			var t types.Task
			raw, err := c.send(cmd.Context(), http.MethodPost, "/boards/"+esc(board)+"/tasks", nil, ctype, doc, &t)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				fmt.Fprintf(w, "created %s (%s, driver %s, version %d)\n", t.Path, stateWords(t.State), t.Driver, t.Version)
				if hasSteps(t) {
					printPlan(w, t, false)
				}
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&board, "board", "", "the board's slug (with -f, the document may name it instead)")
	f.StringVar(&in.Title, "title", "", "the task's title")
	f.StringVarP(&file, "file", "f", "", "a plan document, YAML or JSON; - reads stdin")
	f.StringVar(&in.Slug, "slug", "", "the task's slug; made from the title when left out")
	f.StringVar(&in.Description, "description", "", "the goal, and any working rules for the task")
	f.StringVar(&in.Driver, "driver", "", "the member who answers for the task; you when left out")
	f.StringVar(&in.Due, "due", "", "when it is due, such as 2027-06-01, fri 09:00 or +3d")
	f.BoolVar(&in.OnHold, "hold", false, "create it on hold rather than active")
	return cmd
}

// readDocument reads a plan document from a file, or stdin for -, and says
// whether it is JSON or YAML. The server reads both; the type is a courtesy.
func (a *app) readDocument(file string) ([]byte, string, error) {
	var b []byte
	var err error
	if file == "-" {
		b, err = io.ReadAll(a.env.Stdin)
	} else {
		b, err = os.ReadFile(file)
	}
	if err != nil {
		return nil, "", fmt.Errorf("read the plan document: %w", err)
	}
	ctype := "application/yaml"
	if t := bytes.TrimSpace(b); strings.HasSuffix(file, ".json") || (len(t) > 0 && t[0] == '{') {
		ctype = "application/json"
	}
	return b, ctype, nil
}

// documentBoard finds the board a plan document names, for the request's
// path; the server checks the rest of the document.
func documentBoard(doc []byte) (string, error) {
	var d struct {
		Board any `yaml:"board"`
	}
	if err := yaml.Unmarshal(doc, &d); err != nil {
		return "", usagef("the plan document is not valid YAML or JSON (%v); fix it, or give --board for the server to say more", err)
	}
	b, _ := d.Board.(string)
	return b, nil
}

func hasSteps(t types.Task) bool {
	for _, sec := range t.Sections {
		if len(sec.Steps) > 0 {
			return true
		}
	}
	return false
}

func (a *app) taskEditCmd() *cobra.Command {
	var in types.UpdateTask
	var title, desc, due string
	cmd := &cobra.Command{
		Use:   "edit <task>",
		Short: "Change a task's title, description or due date",
		Long: `Change a task's title, description or due; flags left out leave it as it
is. The description holds the goal and the task's working rules. --version
is the task's version you last read (koll show prints it): if the task has
changed since, the edit is refused (conflict) with the current version, so
show it again and retry. The task's slug never changes.`,
		Example: `  koll task edit house/paint-the-house --version 4 --due 2027-06-01
  koll task edit house/paint-the-house --version 4 --description "$(cat brief.md)"`,
		Args: exactArgs("<task>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			if f.Changed("title") {
				in.Title = &title
			}
			if f.Changed("description") {
				in.Description = &desc
			}
			if f.Changed("due") {
				in.Due = &due
			}
			return a.onTask(cmd, args[0], http.MethodPatch, "", in, func(w io.Writer, t types.Task) {
				fmt.Fprintf(w, "edited %s (version %d)\n", t.Path, t.Version)
			})
		},
	}
	f := cmd.Flags()
	f.IntVar(&in.Version, "version", 0, "the task's version you last read (koll show prints it) (required)")
	f.StringVar(&title, "title", "", "the new title")
	f.StringVar(&desc, "description", "", "the new description")
	f.StringVar(&due, "due", "", `the new due date; "" clears it`)
	_ = cmd.MarkFlagRequired("version")
	return cmd
}

func (a *app) taskStateCmd(use, state, short string, withReason bool) *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:   use + " <task>",
		Short: short,
		Args:  exactArgs("<task>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onTask(cmd, args[0], http.MethodPost, "/state", types.SetTaskState{State: state, Reason: reason}, func(w io.Writer, t types.Task) {
				fmt.Fprintf(w, "%s is %s\n", t.Path, stateWords(t.State))
			})
		},
	}
	if withReason {
		cmd.Flags().StringVar(&reason, "reason", "", "why")
	}
	return cmd
}

func stateWords(s string) string {
	switch s {
	case "on_hold":
		return "on hold"
	case "not_reached":
		return "not reached"
	}
	return s
}

// onTask resolves a task reference, sends one request about it and prints
// the task it answers.
func (a *app) onTask(cmd *cobra.Command, ref, method, sub string, in any, text func(io.Writer, types.Task)) error {
	c, err := a.client()
	if err != nil {
		return err
	}
	r, err := a.resolve(cmd, c, ref, "task")
	if err != nil {
		return err
	}
	return a.sendTask(cmd, c, method, taskURL(r)+sub, nil, in, text)
}

func (a *app) sendTask(cmd *cobra.Command, c *client, method, path string, q url.Values, in any, text func(io.Writer, types.Task)) error {
	var t types.Task
	raw, err := c.do(cmd.Context(), method, path, q, in, &t)
	if err != nil {
		return err
	}
	return a.emit(raw, func(w io.Writer) { text(w, t) })
}

// summary and decision

func (a *app) summaryCmd() *cobra.Command {
	var version int
	set := &cobra.Command{
		Use:   "set <task> <summary>",
		Short: "Set a task's status summary: where things stand, in 1-3 sentences",
		Long: `Set a task's summary, at the top of its brief: where things stand and what
comes next, in 1-3 sentences, for a human reading it on a phone. Rewrite it
after a milestone or when the plan shifts. It replaces the summary there was
without a version; give --version to be refused (conflict) if the task has
changed since you read it.`,
		Example: `  koll summary set house/paint-the-house "3 quotes in, 38-52k SEK. Waiting for victor to pick a painter."`,
		Args:    exactArgs("<task>", "<summary>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onTask(cmd, args[0], http.MethodPut, "/summary", types.SetSummary{Version: version, Summary: args[1]}, func(w io.Writer, t types.Task) {
				fmt.Fprintf(w, "summary set on %s (version %d)\n", t.Path, t.Version)
			})
		},
	}
	set.Flags().IntVar(&version, "version", 0, "the task's version you last read (koll show prints it): refused if the task has moved on since")
	return group("summary", "Set a task's status summary", set)
}

func (a *app) decisionCmd() *cobra.Command {
	var reason string
	set := &cobra.Command{
		Use:   "set <task> <key> <value>",
		Short: "Record one of a task's Decisions, such as budget_sek 45000",
		Long: `Record a Decision: a lasting fact or choice about the task, kept in its
brief (koll show <task>) as key: value, where a step's routine outputs never
overwrite it. Record what later steps and humans must rely on here, not only
in a comment or a field. Keys are snake_case; setting a key again replaces
its value. Agents give --reason.`,
		Example: `  koll decision set house/paint-the-house chosen_colour "Falu red" --reason "victor chose it"`,
		Args:    exactArgs("<task>", "<key>", "<value>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onTask(cmd, args[0], http.MethodPut, "/decisions/"+esc(args[1]), types.SetDecision{Value: args[2], Reason: reason}, func(w io.Writer, t types.Task) {
				fmt.Fprintf(w, "decision %s set on %s\n", args[1], t.Path)
			})
		},
	}
	set.Flags().StringVar(&reason, "reason", "", "why (required from agents)")
	var unsetReason string
	unset := &cobra.Command{
		Use:     "unset <task> <key>",
		Short:   "Remove one of a task's Decisions",
		Example: `  koll decision unset house/paint-the-house budget_sek --reason "no fixed budget after all"`,
		Args:    exactArgs("<task>", "<key>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "task")
			if err != nil {
				return err
			}
			q := url.Values{}
			if unsetReason != "" {
				q.Set("reason", unsetReason)
			}
			return a.sendTask(cmd, c, http.MethodDelete, taskURL(r)+"/decisions/"+esc(args[1]), q, nil, func(w io.Writer, t types.Task) {
				fmt.Fprintf(w, "decision %s removed from %s\n", args[1], t.Path)
			})
		},
	}
	unset.Flags().StringVar(&unsetReason, "reason", "", "why (required from agents)")
	return group("decision", "Record a task's lasting facts and choices", set, unset)
}

// section

func (a *app) planCmd() *cobra.Command {
	return group("plan", "Add sections and steps to a task from a plan document, or export its plan as one", a.planApplyCmd(), a.planExportCmd())
}

func (a *app) planExportCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "export <task>",
		Short: "Print a task's whole plan as a plan document",
		Long: `Print a task's whole plan as a plan document (YAML): its brief, sections,
groups and steps, with owners, after links, dues, fields, params and
prepared rework, so a large plan can be read in one piece or refactored.
Where each step stands (its state, who finished it, the round it is in,
the fields it filled) is in YAML comments. Rework a pushback added is in
the plan as ordinary steps.

The document is valid input to koll task create -f and makes the same plan
there, with every step open again: change its slug (and board) to make a
copy, or edit it to plan the rest of a task anew. It does not change the
task it came from; to add to that, write the new sections and steps in a
document of their own and koll plan apply it.`,
		Example: `  # Save it to a file to read or edit; koll task create -f makes a copy from it
  koll plan export acme/login-fix`,
		Args: exactArgs("<task>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "task")
			if err != nil {
				return err
			}
			var x types.PlanExport
			raw, err := c.do(cmd.Context(), http.MethodGet, taskURL(r)+"/plan", nil, nil, &x)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) { fmt.Fprint(w, x.Document) })
		},
	}
}

func (a *app) planApplyCmd() *cobra.Command {
	var file, reason string
	cmd := &cobra.Command{
		Use:   "apply <task>",
		Short: "Add a plan document's sections and steps to a task",
		Long: `Add the sections and steps of a plan document (YAML or JSON; - reads stdin) to
a task. A section whose slug the task already has is appended to, and may
leave out its title; any other section is added after the task's sections.
Steps may come after steps in the document or steps the task has. A
group of steps is added whole: one whose slug the task already has is
refused, so add the next one as a new group after it, and add a step inside
a group with koll step add --before. The document holds only sections:
change the task itself with task edit, summary set and decision set.

The document is applied as a whole or not at all, and refused with every
error in it. koll help plan-document says how to write one; the schema is
at /api/v1/schema/plan.json on the server. Agents give --reason.`,
		Example: `  koll plan apply house/paint-the-house -f plan.yaml --reason "plan the painting phase"
  koll plan apply house/paint-the-house -f - --reason "add the wait for quotes" < plan.yaml`,
		Args: exactArgs("<task>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return usagef("give the plan document with -f (- reads stdin)")
			}
			doc, ctype, err := a.readDocument(file)
			if err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "task")
			if err != nil {
				return err
			}
			var q url.Values
			if reason != "" {
				q = url.Values{"reason": {reason}}
			}
			var t types.Task
			raw, err := c.send(cmd.Context(), http.MethodPost, taskURL(r)+"/plan", q, ctype, doc, &t)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				fmt.Fprintf(w, "applied the plan to %s\n", t.Path)
				printPlan(w, t, false)
			})
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "the plan document, YAML or JSON; - reads stdin")
	cmd.Flags().StringVar(&reason, "reason", "", "why the plan changes (required from agents)")
	return cmd
}

func (a *app) sectionCmd() *cobra.Command {
	return group("section", "Organize a task's plan into sections",
		a.sectionAddCmd(), a.sectionRenameCmd(), a.sectionMoveCmd(), a.sectionDeleteCmd())
}

func (a *app) sectionAddCmd() *cobra.Command {
	var in types.CreateSection
	cmd := &cobra.Command{
		Use:     "add <task> <title>",
		Short:   "Add a section to a task's plan",
		Example: `  koll section add house/paint-the-house "Prepare the walls" --position 1 --reason "the walls need washing first"`,
		Args:    exactArgs("<task>", "<title>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Title = args[1]
			return a.onSection(cmd, args[0], "task", http.MethodPost, "/sections", nil, in, func(w io.Writer, s types.Section) {
				fmt.Fprintf(w, "added section %s\n", s.Path)
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&in.Slug, "slug", "", "the section's slug; made from the title when left out")
	f.IntVar(&in.Position, "position", 0, "1 is first; last when left out")
	f.StringVar(&in.Reason, "reason", "", "why (required from agents)")
	return cmd
}

func (a *app) sectionRenameCmd() *cobra.Command {
	var in types.UpdateSection
	cmd := &cobra.Command{
		Use:     "rename <section> <title>",
		Short:   "Change a section's title (its slug stays)",
		Example: `  koll section rename house/paint-the-house/prepare "Prepare the facade" --reason "only the facade is painted"`,
		Args:    exactArgs("<section>", "<title>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Title = args[1]
			return a.onSection(cmd, args[0], "section", http.MethodPatch, "", nil, in, func(w io.Writer, s types.Section) {
				fmt.Fprintf(w, "renamed section %s to %q\n", s.Path, s.Title)
			})
		},
	}
	cmd.Flags().StringVar(&in.Reason, "reason", "", "why (required from agents)")
	return cmd
}

func (a *app) sectionMoveCmd() *cobra.Command {
	var in types.MoveSection
	cmd := &cobra.Command{
		Use:     "move <section>",
		Short:   "Move a section to another position in its task's plan",
		Example: `  koll section move house/paint-the-house/prepare --position 1 --reason "prepare before painting"`,
		Args:    exactArgs("<section>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onSection(cmd, args[0], "section", http.MethodPost, "/move", nil, in, func(w io.Writer, s types.Section) {
				fmt.Fprintf(w, "moved section %s to position %d\n", s.Path, in.Position)
			})
		},
	}
	cmd.Flags().IntVar(&in.Position, "position", 0, "1 is first (required)")
	cmd.Flags().StringVar(&in.Reason, "reason", "", "why (required from agents)")
	_ = cmd.MarkFlagRequired("position")
	return cmd
}

func (a *app) sectionDeleteCmd() *cobra.Command {
	var moveTo, reason string
	cmd := &cobra.Command{
		Use:     "delete <section>",
		Short:   "Delete a section; its steps move to another section, never away",
		Example: `  koll section delete house/paint-the-house/extras --move-steps-to prepare --reason "one phase is enough"`,
		Args:    exactArgs("<section>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "section")
			if err != nil {
				return err
			}
			q := url.Values{}
			if moveTo != "" {
				q.Set("move_steps_to", lastPart(moveTo))
			}
			if reason != "" {
				q.Set("reason", reason)
			}
			return a.sendTask(cmd, c, http.MethodDelete, sectionURL(r), q, nil, func(w io.Writer, t types.Task) {
				fmt.Fprintf(w, "deleted section %s\n", r.Path)
			})
		},
	}
	cmd.Flags().StringVar(&moveTo, "move-steps-to", "", "the section its steps go to (required when it has steps)")
	cmd.Flags().StringVar(&reason, "reason", "", "why (required from agents)")
	return cmd
}

// onSection sends one request about a section (or, for add, its task) and
// prints the section it answers.
func (a *app) onSection(cmd *cobra.Command, ref, kind, method, sub string, q url.Values, in any, text func(io.Writer, types.Section)) error {
	c, err := a.client()
	if err != nil {
		return err
	}
	r, err := a.resolve(cmd, c, ref, kind)
	if err != nil {
		return err
	}
	path := taskURL(r) + sub
	if kind == "section" {
		path = sectionURL(r) + sub
	}
	var s types.Section
	raw, err := c.do(cmd.Context(), method, path, q, in, &s)
	if err != nil {
		return err
	}
	return a.emit(raw, func(w io.Writer) { text(w, s) })
}

// lastPart is the slug at the end of a path, so a flag naming a section or
// step of the same task takes a slug or a path alike.
func lastPart(s string) string {
	s = strings.Trim(s, "/")
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// group

func (a *app) groupCmd() *cobra.Command {
	return group("group", "Wrap steps in a group, and change a group", a.groupWrapCmd(), a.groupEditCmd())
}

func (a *app) groupWrapCmd() *cobra.Command {
	var in types.CreateGroup
	cmd := &cobra.Command{
		Use:   "wrap <task> <title>",
		Short: "Wrap a run of steps in a new group, for a plan that started flat and grew",
		Long: `Wrap steps that are already in a task's plan in a new group: one thing
that lands as one (a commit, a pull request, an order) but passes between
members on the way. Name the steps with --steps; they must sit together in
one section, with no other step between them, and be in no group, and a
round's steps go with their gate. The steps keep their slugs (a wrapped
step's slug does not take the group's in front) and their after links:
nothing is chained or reordered. Give the group its spec with
--description. Agents give --reason.

To plan new steps as a group, write them in a plan document (koll plan
apply) instead: there they chain and carry the group's slug.`,
		Example: `  koll group wrap acme/login-fix "Validate the form on the server" --steps write-validation,open-validation-pr,validation-pr-merged --description "Reject an empty or malformed email on the server. Done when: the PR is merged." --reason "one change, three handoffs"`,
		Args:    exactArgs("<task>", "<title>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Title = args[1]
			if len(in.Steps) == 0 {
				return usagef("name the steps to wrap: --steps <step>,…")
			}
			for i := range in.Steps {
				in.Steps[i] = lastPart(in.Steps[i])
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "task")
			if err != nil {
				return err
			}
			var g types.GroupDetail
			raw, err := c.do(cmd.Context(), http.MethodPost, taskURL(r)+"/groups", nil, in, &g)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				fmt.Fprintf(w, "added group %s · %s, holding:\n", g.Group.Path, g.Group.Title)
				for _, st := range g.Steps {
					fmt.Fprintf(w, "  %s · %s\n", st.Path, st.Title)
				}
			})
		},
	}
	f := cmd.Flags()
	f.StringSliceVar(&in.Steps, "steps", nil, "the steps to wrap, comma-separated or repeated: a run of one section, in no group")
	f.StringVar(&in.Slug, "slug", "", "the group's slug; made from the title when left out")
	f.StringVar(&in.Description, "description", "", "the group's description: the spec of the whole")
	f.StringVar(&in.Reason, "reason", "", "why (required from agents)")
	return cmd
}

func (a *app) groupEditCmd() *cobra.Command {
	var in types.UpdateGroup
	var title, desc string
	cmd := &cobra.Command{
		Use:   "edit <group>",
		Short: "Change a group's title or description; flags left out leave it as it is",
		Long: `Change a group of steps: its title, or its description, which is the spec
its steps are worked from. --description needs --version, the group's
version you last read (koll show <group> prints it), and is refused
(conflict) if the group has changed since. Agents give --reason. A group is
made in a plan document (koll plan apply), or wrapped around steps already
in the plan (koll group wrap); its steps are changed with koll step edit,
and what it comes after with its first step's --after.`,
		Example: `  koll group edit acme/login-fix/fix-form --version 2 --description "Validate the form on the server. Done when: the tests pass." --reason "the client check is not enough"`,
		Args:    exactArgs("<group>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			if f.Changed("title") {
				in.Title = &title
			}
			if f.Changed("description") {
				in.Description = &desc
			}
			if in.Title == nil && in.Description == nil {
				return usagef("say what to change: --title, --description")
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "group")
			if err != nil {
				return err
			}
			var g types.GroupDetail
			raw, err := c.do(cmd.Context(), http.MethodPatch, groupURL(r), nil, in, &g)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				fmt.Fprintf(w, "edited group %s (version %d)\n", g.Group.Path, g.Group.Version)
			})
		},
	}
	f := cmd.Flags()
	f.IntVar(&in.Version, "version", 0, "the group's version you last read (koll show prints it); required with --description")
	f.StringVar(&title, "title", "", "the new title")
	f.StringVar(&desc, "description", "", "the new description: the spec of the whole")
	f.StringVar(&in.Reason, "reason", "", "why (required from agents)")
	return cmd
}

// step

func (a *app) stepCmd() *cobra.Command {
	return group("step", "Add, change and move the steps of a task's plan",
		a.stepAddCmd(), a.stepEditCmd(), a.stepMoveCmd())
}

// The help of the flags that make a step a wait step or a timer.
const (
	kindFlagHelp   = "work (the default); wait: something outside Koll happens, and its owner completes it (needs --due or --within); timer: time passes, and the clock completes it (needs --for or --until)"
	withinFlagHelp = "a wait step's due, counted from its turn, such as 5d"
	everyFlagHelp  = "a wait step's owner looks this often until its due, such as 2d"
	forFlagHelp    = "a timer waits this long from its turn, such as 2d"
	untilFlagHelp  = "a timer waits until this time, such as 2027-05-01"
)

// parseField reads a field definition: key, key? for an optional field, and
// either with :label.
func parseField(spec string) (types.FieldDef, error) {
	key, label, _ := strings.Cut(spec, ":")
	key = strings.TrimSpace(key)
	d := types.FieldDef{Label: strings.TrimSpace(label)}
	if k, ok := strings.CutSuffix(key, "?"); ok {
		key, d.Optional = k, true
	}
	if key == "" {
		return d, usagef("--field %q: write key, key? (optional) or key:Label", spec)
	}
	d.Key = key
	return d, nil
}

func parseFields(specs []string) ([]types.FieldDef, error) {
	out := []types.FieldDef{}
	for _, s := range specs {
		d, err := parseField(s)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

const fieldFlagHelp = "a field to fill before the step is done: key, key? for an optional one, either with :Label (repeatable)"

// parseParams reads --param key=value flags, in order. The value may be
// empty, which on koll step edit removes the key.
func parseParams(specs []string) ([]types.Param, error) {
	var out []types.Param
	for _, s := range specs {
		k, v, ok := strings.Cut(s, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, usagef("--param %q: write key=value, such as pr_url=https://github.com/acme/app/pull/212", s)
		}
		out = append(out, types.Param{Key: strings.TrimSpace(k), Value: v})
	}
	return out, nil
}

const paramFlagHelp = "a param, key=value: an input whoever works or watches the step reads, such as pr_url=https://… for a watcher (repeatable)"

// readRework reads a prepared rework file (or stdin for -): a YAML or JSON
// list of steps, as under rework in a plan document. Keys a rework step
// does not take are refused here, before anything is sent.
func (a *app) readRework(file string) ([]types.ReworkStep, error) {
	var b []byte
	var err error
	if file == "-" {
		b, err = io.ReadAll(a.env.Stdin)
	} else {
		b, err = os.ReadFile(file)
	}
	if err != nil {
		return nil, fmt.Errorf("read the rework: %w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, usagef("--rework %s is not valid YAML or JSON: %v", file, err)
	}
	root := &doc
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		root = root.Content[0]
	}
	if root.Kind != yaml.SequenceNode {
		return nil, usagef("--rework %s: write a list of steps, each with a title, as under rework in a plan document", file)
	}
	out := make([]types.ReworkStep, len(root.Content))
	for i, node := range root.Content {
		paramsAsList(node)
		var item any
		if err := node.Decode(&item); err != nil {
			return nil, usagef("--rework %s: rework[%d] cannot be read: %v", file, i, err)
		}
		j, err := json.Marshal(item)
		if err != nil {
			return nil, usagef("--rework %s: rework[%d] cannot be read: %v", file, i, err)
		}
		dec := json.NewDecoder(bytes.NewReader(j))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&out[i]); err != nil {
			return nil, usagef("--rework %s: rework[%d]: %v; a rework step takes slug, title, description, owner, kind, within, every, for, fields and params (no after, due or until)",
				file, i, strings.TrimPrefix(err.Error(), "json: "))
		}
	}
	return out, nil
}

// paramsAsList rewrites a rework step's params, a mapping as in a plan
// document, as the API takes them: a list of {key, value} in the order
// written, each value the text as written (pr: 147 is "147").
func paramsAsList(step *yaml.Node) {
	if step.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(step.Content); i += 2 {
		m := step.Content[i+1]
		if step.Content[i].Value != "params" || m.Kind != yaml.MappingNode {
			continue
		}
		str := func(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }
		list := &yaml.Node{Kind: yaml.SequenceNode}
		for j := 0; j+1 < len(m.Content); j += 2 {
			v := m.Content[j+1]
			if v.Kind == yaml.ScalarNode {
				v = str(v.Value)
			}
			list.Content = append(list.Content, &yaml.Node{Kind: yaml.MappingNode,
				Content: []*yaml.Node{str("key"), str(m.Content[j].Value), str("value"), v}})
		}
		step.Content[i+1] = list
	}
}

const reworkFlagHelp = "a file (- for stdin) with the step's prepared rework: a YAML list of steps that every pushback of it adds in front of it, as under rework in a plan document"

func (a *app) stepAddCmd() *cobra.Command {
	var in types.CreateStep
	var fields, params []string
	var rework string
	cmd := &cobra.Command{
		Use:   "add <task> <title>",
		Short: "Add a step to a task's plan",
		Long: `Add a step to a task's plan, last in the first section unless --section and
--position say otherwise, or in front of a step with --before: that step
then comes after it. In front of a step in a group of steps, the new step
joins the group, and its slug gets the group's in front; a --position
inside a group's run is refused, so use --before there. Write --description
as what to do, ending "Done when: …". Give it an --owner, --after for the
steps it comes after (it is ready only once they are done or dropped), a
--field for each output later steps or humans need, and a --param for each
input whoever works or watches it reads: what a watcher watches (pr_url=…)
goes in a param, not in the description. Agents give --reason. To add
several steps at once, use koll plan apply.

--kind says what the step is:

  work   a member does it (the default)
  wait   something outside Koll happens, such as "PR #212 merged": name it
         by the event; its --owner is who will say it happened; it needs a
         due (--due, or --within counted from its turn), and --every has
         its owner look that often until then
  timer  time passes (--for from its turn, or --until a time) and the
         clock completes it: put one in front of a step that must not
         start before a date

--rework gives the step prepared rework: a file with a YAML list of steps,
as under rework in a plan document, that every pushback of the step adds
in front of it.`,
		Example: `  koll step add house/paint-the-house "Call the painters" --owner agent --field quotes --field "notes?" --description "Ask three painters for quotes. Done when: three quotes are in." --reason "need quotes to choose"
  # A wait step, named by the event
  koll step add house/paint-the-house "Painters send their quotes" --kind wait --owner victor --after call-the-painters --within 5d --every 1d --reason "quotes come by email"
  # A wait step a watcher owns, with what it watches
  koll step add work/fix-login "PR merged" --kind wait --owner gh-watch --within 3d --param pr_url=https://github.com/acme/app/pull/212 --param want=merged --reason "gh-watch follows the PR"
  # A timer: the step after it is not ready before May 1
  koll step add house/paint-the-house "Not before May 1" --kind timer --until 2027-05-01 --reason "painters are booked until May"
  # In front of a step: it comes after the new one
  koll step add house/paint-the-house "Find a store with Falu red" --before paint-delivered --reason "The paint shop is out"`,
		Args: exactArgs("<task>", "<title>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Title = args[1]
			var err error
			if in.Fields, err = parseFields(fields); err != nil {
				return err
			}
			if in.Params, err = parseParams(params); err != nil {
				return err
			}
			if rework != "" {
				if in.Rework, err = a.readRework(rework); err != nil {
					return err
				}
			}
			in.Section = lastPart(in.Section)
			in.Before = lastPart(in.Before)
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "task")
			if err != nil {
				return err
			}
			var s types.Step
			raw, err := c.do(cmd.Context(), http.MethodPost, taskURL(r)+"/steps", nil, in, &s)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				state := stepState(s.State, s.Ready)
				if s.Wait != nil {
					state = waitWords(s.Kind, *s.Wait)
				}
				fmt.Fprintf(w, "added step %s (%s)\n", s.Path, state)
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&in.Slug, "slug", "", "the step's slug; made from the title when left out")
	f.StringVar(&in.Section, "section", "", "the section to add it to; the first when left out")
	f.IntVar(&in.Position, "position", 0, "1 is first in the section; last when left out")
	f.StringSliceVar(&in.After, "after", nil, "steps of this task it comes after (comma-separated or repeated)")
	f.StringVar(&in.Owner, "owner", "", "who works it (a wait step: who will say it happened): a member's handle, human or agent; nobody when left out")
	f.StringVar(&in.Due, "due", "", "when it is due, such as 2027-06-01, fri 09:00 or +3d")
	f.StringVar(&in.Description, "description", "", "what to do, and when it is done")
	f.StringArrayVar(&fields, "field", nil, fieldFlagHelp)
	f.StringArrayVar(&params, "param", nil, paramFlagHelp)
	f.StringVar(&in.Kind, "kind", "", kindFlagHelp)
	f.StringVar(&in.Within, "within", "", withinFlagHelp)
	f.StringVar(&in.Every, "every", "", everyFlagHelp)
	f.StringVar(&in.For, "for", "", forFlagHelp)
	f.StringVar(&in.Until, "until", "", untilFlagHelp)
	f.StringVar(&in.Before, "before", "", "a step of this task to put it in front of: that step comes after it, and it goes just before it in its section (and in its group, if it is in one)")
	f.StringVar(&rework, "rework", "", reworkFlagHelp)
	f.StringVar(&in.Reason, "reason", "", "why (required from agents)")
	return cmd
}

func (a *app) stepEditCmd() *cobra.Command {
	var in types.UpdateStep
	var title, desc, owner, due, kind, within, every, forD, until, rework string
	var after, fields, params []string
	var noFields, noRework bool
	cmd := &cobra.Command{
		Use:   "edit <step>",
		Short: "Change a step; flags left out leave it as it is",
		Long: `Change a step; flags left out leave it as it is. --description needs
--version, the step's version you last read (koll show <step> prints it),
and is refused (conflict) if the step has changed since. --after and --field
replace the whole list, and --rework the step's prepared rework (--no-rework
removes it). --param key=value sets one param and leaves the others and
the rest of the step as they are, with no --version; --param key= removes
it. --kind, --for and --within change only before the step's first turn.
Fix a plan whose order is wrong with --after. Agents cannot edit a done
step, and give --reason.`,
		Example: `  koll step edit house/paint-the-house/book-painter --after compare-quotes --reason "book only once quotes are compared"
  koll step edit house/paint-the-house/book-painter --version 3 --description "Book the chosen painter. Done when: a date is agreed." --reason "victor picked one"
  # What a watcher watches changed: one param, nothing else
  koll step edit work/fix-login/pr-merged --param pr_url=https://github.com/acme/app/pull/219 --reason "#212 was closed, reopened as #219"`,
		Args: exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			if f.Changed("title") {
				in.Title = &title
			}
			if f.Changed("description") {
				in.Description = &desc
			}
			if f.Changed("owner") {
				in.Owner = &owner
			}
			if f.Changed("due") {
				in.Due = &due
			}
			if f.Changed("after") {
				list := []string{}
				for _, s := range after {
					if s = strings.TrimSpace(s); s != "" {
						list = append(list, s)
					}
				}
				in.After = &list
			}
			switch {
			case noFields && f.Changed("field"):
				return usagef("--field and --no-fields cannot be used together")
			case noFields:
				in.Fields = &[]types.FieldDef{}
			case f.Changed("field"):
				defs, err := parseFields(fields)
				if err != nil {
					return err
				}
				in.Fields = &defs
			}
			switch {
			case noRework && f.Changed("rework"):
				return usagef("--rework and --no-rework cannot be used together")
			case noRework:
				in.Rework = &[]types.ReworkStep{}
			case f.Changed("rework"):
				list, err := a.readRework(rework)
				if err != nil {
					return err
				}
				in.Rework = &list
			}
			var err error
			if in.Params, err = parseParams(params); err != nil {
				return err
			}
			for _, p := range []struct {
				flag string
				val  *string
				to   **string
			}{{"kind", &kind, &in.Kind}, {"within", &within, &in.Within}, {"every", &every, &in.Every}, {"for", &forD, &in.For}, {"until", &until, &in.Until}} {
				if f.Changed(p.flag) {
					*p.to = p.val
				}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "step")
			if err != nil {
				return err
			}
			var s types.Step
			raw, err := c.do(cmd.Context(), http.MethodPatch, stepURL(r), nil, in, &s)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				if s.Wait != nil {
					fmt.Fprintf(w, "edited step %s (version %d; %s)\n", s.Path, s.Version, waitWords(s.Kind, *s.Wait))
					return
				}
				fmt.Fprintf(w, "edited step %s (version %d)\n", s.Path, s.Version)
			})
		},
	}
	f := cmd.Flags()
	f.IntVar(&in.Version, "version", 0, "the step's version you last read (koll show prints it); required with --description")
	f.StringVar(&title, "title", "", "the new title")
	f.StringVar(&desc, "description", "", "the new description")
	f.StringVar(&owner, "owner", "", `who works it (a wait step: who will say it happened): a member's handle, human or agent; "" for nobody`)
	f.StringVar(&due, "due", "", `the new due date; "" clears it, except on a wait step or timer that has started`)
	f.StringSliceVar(&after, "after", nil, `the steps it comes after, replacing the list; "" clears it`)
	f.StringArrayVar(&fields, "field", nil, fieldFlagHelp+"; replaces the definitions, keeping the values of keys that stay")
	f.BoolVar(&noFields, "no-fields", false, "remove every field")
	f.StringArrayVar(&params, "param", nil, "set one param, key=value, leaving the others as they are; key= removes it (repeatable)")
	f.StringVar(&kind, "kind", "", "work, wait or timer; only before the step's first turn")
	f.StringVar(&within, "within", "", withinFlagHelp+"; only before its turn")
	f.StringVar(&every, "every", "", everyFlagHelp+`; "" stops the looks`)
	f.StringVar(&forD, "for", "", forFlagHelp+"; only before its turn")
	f.StringVar(&until, "until", "", "a timer's due: when it is completed, such as 2027-05-01")
	f.StringVar(&rework, "rework", "", reworkFlagHelp+"; replaces what it has")
	f.BoolVar(&noRework, "no-rework", false, "remove the step's prepared rework")
	f.StringVar(&in.Reason, "reason", "", "why (required from agents)")
	return cmd
}

func (a *app) stepMoveCmd() *cobra.Command {
	var in types.MoveStep
	cmd := &cobra.Command{
		Use:   "move <step>",
		Short: "Move a step within its section or to another",
		Long: `Move a step to another position in its section (--position), or to another
section (--section). A step in a group of steps moves only within the
group's run, never to another section, and no step is moved into a group's
run: a step joins a group only by being added in front of one of its steps
(koll step add --before). Agents give --reason.`,
		Example: `  koll step move house/paint-the-house/wash-walls --section prepare --position 1 --reason "wash before painting"`,
		Args:    exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Section = lastPart(in.Section)
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "step")
			if err != nil {
				return err
			}
			var s types.Step
			raw, err := c.do(cmd.Context(), http.MethodPost, stepURL(r)+"/move", nil, in, &s)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				fmt.Fprintf(w, "moved step %s to section %s/%s\n", s.Path, s.Task, s.Section)
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&in.Section, "section", "", "the section to move it to; its own when left out")
	f.IntVar(&in.Position, "position", 0, "1 is first; last when left out")
	f.StringVar(&in.Reason, "reason", "", "why (required from agents)")
	return cmd
}

// Working steps

// onStep resolves a step reference, sends one request about it and prints
// the step it answers.
func (a *app) onStep(cmd *cobra.Command, ref, method, sub string, in any, text func(io.Writer, types.Step)) error {
	c, err := a.client()
	if err != nil {
		return err
	}
	r, err := a.resolve(cmd, c, ref, "step")
	if err != nil {
		return err
	}
	var s types.Step
	raw, err := c.do(cmd.Context(), method, stepURL(r)+sub, nil, in, &s)
	if err != nil {
		return err
	}
	return a.emit(raw, func(w io.Writer) { text(w, s) })
}

func (a *app) claimCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "claim <step>",
		Short: "Start a step: it is running and yours until you complete, drop or release it",
		Long: `Claim a step: it moves to running, held by you, so nobody else starts it.
Claiming a step you already hold resumes it and changes nothing. A step
someone else holds is refused with the claimant's name (exit 3), and so is
one that is not ready (not_ready), with the steps that hold it: a timer
among them is ended early with koll complete. Read the step first
(koll show <step>), and end your turn on it with complete, ask, wait, drop
or release: never stop with a step still running.`,
		Example: `  koll claim house/paint-the-house/quotes`,
		Args:    exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onStep(cmd, args[0], http.MethodPost, "/claim", struct{}{}, func(w io.Writer, s types.Step) {
				fmt.Fprintf(w, "%s is running, claimed by %s since %s\n", s.Path, s.ClaimedBy, fmtTime(*s.ClaimedAt))
			})
		},
	}
}

func (a *app) releaseCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "release <step>",
		Short: "Give up a claim: the step is open again for anyone",
		Long: `Release a claim: the step goes back to open, for its owner or anyone it
is offered to. Release a step you stop unfinished that someone else may
take up; when you need someone's input to go on, koll ask instead. The
member holding it can release it, and so can any human.`,
		Example: `  koll release house/paint-the-house/quotes`,
		Args:    exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onStep(cmd, args[0], http.MethodPost, "/release", struct{}{}, func(w io.Writer, s types.Step) {
				fmt.Fprintf(w, "released %s (%s)\n", s.Path, stepState(s.State, s.Ready))
			})
		},
	}
}

// parseValues reads --field key=value flags.
func parseValues(specs []string) (map[string]string, error) {
	out := map[string]string{}
	for _, spec := range specs {
		k, v, ok := strings.Cut(spec, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, usagef("--field %q: write key=value", spec)
		}
		if _, dup := out[k]; dup {
			return nil, usagef("--field %s is given twice", k)
		}
		out[k] = v
	}
	return out, nil
}

func (a *app) completeCmd() *cobra.Command {
	var fields []string
	cmd := &cobra.Command{
		Use:   "complete <step>",
		Short: "Mark a step done, filling its fields; refused while a required field is empty",
		Long: `Mark a step done. --field key=value fills an empty field first. While a
required field is still empty the step stays as it is, the attempt is
recorded, and the missing fields are listed (exit 3). A field that is
already filled keeps its value; change it with koll field set. An open
step that is not ready is refused (not_ready), as koll claim is. A wait
step is never claimed: anyone completes it once its event has happened,
even before its turn.`,
		Example: `  koll complete house/paint-the-house/quotes --field "quotes=3 quotes, 38-52k SEK" --field "notes=all can start in June"
  # A wait step whose event happened
  koll complete house/paint-the-house/pr-merged --field merge_sha=4f2a9c1`,
		Args: exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			values, err := parseValues(fields)
			if err != nil {
				return err
			}
			return a.onStep(cmd, args[0], http.MethodPost, "/complete", types.CompleteStep{Fields: values}, func(w io.Writer, s types.Step) {
				fmt.Fprintf(w, "completed %s\n", s.Path)
			})
		},
	}
	cmd.Flags().StringArrayVar(&fields, "field", nil, "a field's value, key=value (repeatable)")
	return cmd
}

func (a *app) fieldCmd() *cobra.Command {
	var version int
	set := &cobra.Command{
		Use:   "set <step> <key> <value>",
		Short: "Fill one of a step's fields, or change a filled one (--version)",
		Long: `Fill one of a step's fields. Filling an empty field needs no version;
changing a filled one needs the step's version (koll show prints it). Humans
can change the fields of a done step; agents cannot. To fill fields and
finish in one go, use koll complete --field.`,
		Example: `  koll field set house/paint-the-house/call call_notes "Painter can start June 3"
  koll field set house/paint-the-house/call call_notes "Painter can start June 10" --version 5`,
		Args: exactArgs("<step>", "<key>", "<value>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onStep(cmd, args[0], http.MethodPut, "/fields/"+esc(args[1]), types.SetField{Value: args[2], Version: version}, func(w io.Writer, s types.Step) {
				fmt.Fprintf(w, "field %s set on %s (version %d)\n", args[1], s.Path, s.Version)
			})
		},
	}
	set.Flags().IntVar(&version, "version", 0, "the step's version you last read; required to change a filled field")
	return group("field", "Fill a step's fields", set)
}

func (a *app) dropCmd() *cobra.Command {
	var reason string
	var instead []string
	cmd := &cobra.Command{
		Use:   "drop <step>",
		Short: "Drop a step that is no longer needed, saying why",
		Long: `Drop a step that is no longer needed: any wait or ask on it ends, and the
steps after it no longer wait for it. Everyone gives --reason. A done step
cannot be dropped, and an agent cannot drop a step someone else holds.
koll reopen brings a dropped step back.

When the plan goes another way rather than on without the step, --instead
names the steps of the other route (add them first): the unfinished steps
after the dropped one, other than those, come after them instead, so they
still wait for what they needed.`,
		Example: `  koll drop house/paint-the-house/scaffold --reason "the painter brings their own"
  # Another route: the steps after paint-delivered come after the new step
  koll drop house/fence/paint-delivered --instead fetch-the-paint-at-the-hardware-store --reason "The paint shop is out of Falu red"`,
		Args: exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			in := types.DropStep{Reason: reason}
			for _, s := range instead {
				if s = strings.TrimSpace(s); s != "" {
					in.Instead = append(in.Instead, lastPart(s))
				}
			}
			return a.onStep(cmd, args[0], http.MethodPost, "/drop", in, func(w io.Writer, s types.Step) {
				if len(s.Instead) > 0 {
					fmt.Fprintf(w, "dropped %s, instead %s\n", s.Path, strings.Join(s.Instead, ", "))
					return
				}
				fmt.Fprintf(w, "dropped %s\n", s.Path)
			})
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "why it is no longer needed (required)")
	cmd.Flags().StringSliceVar(&instead, "instead", nil, "steps of this task the steps after it come after instead (comma-separated or repeated)")
	_ = cmd.MarkFlagRequired("reason")
	return cmd
}

func (a *app) pushbackCmd() *cobra.Command {
	var in types.PushbackStep
	var hold bool
	cmd := &cobra.Command{
		Use:   "pushback <gate>",
		Short: "What a step waited for, or checked, came back no: record it and say what follows",
		Long: `Push back a step whose turn ended in no: the review requested changes, the
store is out of stock, the draft is not good enough. Use it instead of
completing, dropping or only commenting. --note says what came back; it is
kept as a comment on the step, and @mentions work. The step goes back to
open, and the steps after it keep waiting: they needed a yes.

The step's prepared rework (koll show <step> lists it) goes in front of it
as a new round, and its turn comes again when that work is done. With none,
or with --hold, nothing goes in front: the step is held, and the task's
driver has a pushed_back item to say what follows. After --hold, put your
own steps in front of it with koll step add --before <step>.

A wait step can be pushed back by anyone once it is waiting or its look has
come; a work step while it is ready or running, by whoever holds it. --key
names what came back (a review's id, a message-id): pushing back the same
step with a key it used already changes nothing, so a watcher that sees the
same review twice pushes back once. It needs no --reason: the note says
why.`,
		Example: `  # A watcher: the review requested changes
  koll pushback acme/fix-login/pr-approved --key pullrequestreview-881 --note "Changes requested by anna: https://github.com/acme/app/pull/212#pullrequestreview-881"
  # Say what follows yourself, then add it with koll step add … --before paint-delivered
  koll pushback house/fence/paint-delivered --note "The paint shop is out of Falu red" --hold`,
		Args: exactArgs("<gate>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if hold {
				in.Rework = &[]types.ReworkStep{}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "step")
			if err != nil {
				return err
			}
			var res types.PushbackResult
			raw, err := c.do(cmd.Context(), http.MethodPost, stepURL(r)+"/pushback", nil, in, &res)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) { printPushback(w, r, res) })
		},
	}
	f := cmd.Flags()
	f.StringVar(&in.Note, "note", "", `what came back, such as "Changes requested by anna: <review url>" (required)`)
	f.StringVar(&in.Key, "key", "", "an id for what came back, such as the review's id: the same key again changes nothing")
	f.BoolVar(&hold, "hold", false, "put none of the prepared rework in front: you add the steps yourself (koll step add --before)")
	_ = cmd.MarkFlagRequired("note")
	return cmd
}

func printPushback(w io.Writer, r types.Resolved, res types.PushbackResult) {
	if res.Repeated {
		fmt.Fprintf(w, "%s was pushed back with this key already (turn %d): nothing changed\n", res.Gate, res.Number)
	} else {
		fmt.Fprintf(w, "pushed back %s: turn %d ended in no\n", res.Gate, res.Number)
	}
	if len(res.Steps) == 0 {
		if res.Held {
			fmt.Fprintf(w, "held: nothing is in front of it, and the driver %s has a pushed_back item to say what follows\n", res.Driver)
			fmt.Fprintf(w, "to say it yourself: koll step add %s/%s \"<title>\" --before %s\n", r.Board, r.Task, lastPart(res.Gate))
		}
		return
	}
	fmt.Fprintf(w, "round %d, in front of it:\n", res.Round)
	for _, p := range res.Steps {
		fmt.Fprintf(w, "  %s\n", p)
	}
	fmt.Fprintln(w, "its turn comes again when they are done")
}

func (a *app) reopenCmd() *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:   "reopen <step>",
		Short: "Put a done step (humans only) or a dropped step back to open",
		Long: `Put a step back to open. Anyone can reopen a dropped step, agents with
--reason. Only a human can reopen a done step: an agent that finds one
wrong comments on the task about it (koll comment --step) and @mentions a
human.`,
		Example: `  koll reopen house/paint-the-house/scaffold --reason "the painter's scaffold is too short"`,
		Args:    exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onStep(cmd, args[0], http.MethodPost, "/reopen", types.ReopenStep{Reason: reason}, func(w io.Writer, s types.Step) {
				fmt.Fprintf(w, "reopened %s (%s)\n", s.Path, stepState(s.State, s.Ready))
			})
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "why (required from agents reopening a dropped step)")
	return cmd
}

func (a *app) driverCmd() *cobra.Command {
	var reason string
	set := &cobra.Command{
		Use:   "set <task> <handle>",
		Short: "Hand a task to another driver, who is told in their Attention",
		Long: `Hand a task to another driver: the member (never a pool) who answers for
the task as a whole and holds its turn when no step does. They get a driver
item in their Attention. Agents give --reason.`,
		Example: `  koll driver set house/paint-the-house victor --reason "the contract needs a human to sign it"`,
		Args:    exactArgs("<task>", "<handle>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onTask(cmd, args[0], http.MethodPut, "/driver", types.SetDriver{Driver: args[1], Reason: reason}, func(w io.Writer, t types.Task) {
				fmt.Fprintf(w, "%s is driven by %s\n", t.Path, t.Driver)
			})
		},
	}
	set.Flags().StringVar(&reason, "reason", "", "why (required from agents)")
	return group("driver", "Change who answers for a task as a whole", set)
}

func (a *app) ackCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ack <task>",
		Short: "Clear your Attention items on a task",
		Long: `Clear all your Attention items on a task, when they need nothing from you.
You rarely need it: any write of yours on the task (a comment, a step
command, a plan, summary or Decision change) clears them too. Reading
clears nothing. An acked unattended item stays cleared until the task has
had a turn and runs out of one again. A pushed_back item is not acked: it
stays until someone says what follows the no.`,
		Example: `  koll ack house/paint-the-house`,
		Args:    exactArgs("<task>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onTask(cmd, args[0], http.MethodPost, "/ack", struct{}{}, func(w io.Writer, t types.Task) {
				fmt.Fprintf(w, "acknowledged: your Attention items on %s are cleared\n", t.Path)
			})
		},
	}
}

// Waiting

func (a *app) askCmd() *cobra.Command {
	var in types.AskStep
	cmd := &cobra.Command{
		Use:   "ask <step>",
		Short: "Pause a step on a question or request to a member, human or agent",
		Long: `Ask members for input, a decision or an action, in place on the step: it
moves to waiting and your claim is released. Ask a member by handle, or
human or agent for anyone of that kind on the board. When one of them answers
(koll answer), the step opens again for its owner, who turns the answer into
fields, Decisions or plan changes. An ask is due in two days unless --due
says otherwise; past it, the ask is shown late, and the task's driver is
told unless they were asked. Ask when you cannot go on without someone: a
decision, information you cannot find, an action in the real world. One
question or request per ask, not a conversation.`,
		Example: `  koll ask house/paint-the-house/colour --to victor --prompt "Falu red or ochre?"
  koll ask house/paint-the-house/scaffold --to human --prompt "Can someone sign the rental contract?" --due fri`,
		Args: exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onStep(cmd, args[0], http.MethodPost, "/ask", in, func(w io.Writer, s types.Step) {
				fmt.Fprintf(w, "%s is %s\n", s.Path, waitWords(s.Kind, *s.Wait))
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&in.Due, "due", "", "when it should be answered by, such as +4h, fri 09:00 or 2027-03-01; two days from now when left out")
	f.StringSliceVar(&in.To, "to", nil, "whom to ask: handles, human or agent (comma-separated or repeated) (required)")
	f.StringVar(&in.Prompt, "prompt", "", "the question or request (required)")
	_ = cmd.MarkFlagRequired("to")
	_ = cmd.MarkFlagRequired("prompt")
	return cmd
}

func (a *app) answerCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "answer <step> <answer>",
		Short: "Answer the ask a step waits on; the step opens again for its owner",
		Long: `Answer an ask: the step it paused opens again for its owner, with the
answer kept verbatim on it (koll show <step> lists it under past waits).
Anyone it asks can answer (a named member, or anyone in a named pool), and
so can any human; anyone else is refused (forbidden).`,
		Example: `  koll answer house/paint-the-house/colour "Falu red"`,
		Args:    exactArgs("<step>", "<answer>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onStep(cmd, args[0], http.MethodPost, "/answer", types.AnswerStep{Answer: args[1]}, func(w io.Writer, s types.Step) {
				fmt.Fprintf(w, "answered %s (%s)\n", s.Path, stepState(s.State, s.Ready))
			})
		},
	}
}

func (a *app) waitCmd() *cobra.Command {
	var in types.WaitStep
	var params []string
	cmd := &cobra.Command{
		Use:   "wait <step>",
		Short: "Not yet, on a wait step; on a work step, add a wait step in front of it",
		Long: `On a wait step whose look has come: it has not happened yet. The step
waits again until --until, or else until its next every or its due,
whichever is sooner; --note records what you saw, and --due moves the due.
Once the due has passed, not yet needs a new due.

On a work step: the work turned out to need something outside Koll first.
A wait step titled --on (name the event, such as "CI on #212 green") is
added just before the step, owned by --owner or you, waiting at once until
--until (required), its due at --due or --until. The work step comes after
it, your claim is released, and it is ready again for its owner once the
wait step is done. In a group of steps, the wait step joins the step's
group. --param gives the wait step what its owner watches, such as pr_url=…
for a watcher. On a timer, move its due instead (koll step edit --until).`,
		Example: `  # A wait step: not yet
  koll wait house/paint-the-house/quotes-in --note "2 of 3 quotes in" --until tomorrow
  # A wait step past its due: not yet needs a new due
  koll wait house/paint-the-house/quotes-in --due fri --note "painter 3 is away until Thursday"
  # A work step that needs something outside Koll first
  koll wait house/paint-the-house/deploy --on "CI on #212 green" --until +1h --due +4h
  # ...watched by a watcher, with what it watches
  koll wait work/fix-login/deploy --on "PR #212 merged" --owner gh-watch --until +1h --due +3d --param pr_url=https://github.com/acme/app/pull/212 --param want=merged`,
		Args: exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			var err error
			if in.Params, err = parseParams(params); err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "step")
			if err != nil {
				return err
			}
			var s types.Step
			raw, err := c.do(cmd.Context(), http.MethodPost, stepURL(r)+"/wait", nil, in, &s)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				look := ""
				if s.Wait != nil && s.Wait.Until != nil {
					look = fmtTime(*s.Wait.Until)
				}
				due := ""
				if s.Due != nil {
					due = fmtTime(*s.Due)
				}
				if s.Path == r.Path {
					fmt.Fprintf(w, "not yet: %s waits until its next look, %s · due %s\n", s.Path, look, due)
					return
				}
				fmt.Fprintf(w, "added wait step %s before %s · owner %s · next look %s · due %s\n", s.Path, r.Path, orNone(s.Owner), look, due)
				fmt.Fprintf(w, "%s comes after it, and is ready again for its owner once it is done\n", r.Path)
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&in.Until, "until", "", "the next look, such as +1h, fri 09:00 or 2027-03-01; required on a work step")
	f.StringVar(&in.Due, "due", "", "a wait step: its new due; a work step: the added wait step's due (--until when left out)")
	f.StringVar(&in.WaitingOn, "on", "", `a work step: what it waits for, the added wait step's title, such as "CI on #212 green"`)
	f.StringVar(&in.Owner, "owner", "", "a work step: who will say it happened, a handle, human or agent; you when left out")
	f.StringVar(&in.Note, "note", "", "what you saw, such as \"2 of 3 quotes in\"")
	f.StringArrayVar(&params, "param", nil, "a work step: a param of the added wait step, key=value, such as pr_url=https://… (repeatable)")
	return cmd
}

func (a *app) resumeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "resume <step>",
		Short: "End a step's wait early (an ask too, unanswered); on a wait step, look now",
		Long: `End a step's wait now. On a step paused on an ask, the ask ends without an
answer and the step opens again for its owner. On a waiting wait step it is
"look now": the step is ready for its owner at once. A timer is refused:
complete it to end it now, or move its due (koll step edit --until). Any
member may.`,
		Example: `  koll resume house/paint-the-house/quotes-in`,
		Args:    exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onStep(cmd, args[0], http.MethodPost, "/resume", struct{}{}, func(w io.Writer, s types.Step) {
				if s.Kind == "wait" {
					fmt.Fprintf(w, "%s: look now (%s): complete it if it happened, else koll wait\n", s.Path, stepState(s.State, s.Ready))
					return
				}
				fmt.Fprintf(w, "resumed %s (%s)\n", s.Path, stepState(s.State, s.Ready))
			})
		},
	}
}

// Comments and Attention

func (a *app) commentCmd() *cobra.Command {
	var in types.CreateComment
	cmd := &cobra.Command{
		Use:   "comment <task> <body>",
		Short: "Comment on a task, optionally about a step; @handle adds a member to Attention",
		Long: `Comment on a task. @handle mentions a board member and adds them to the task's
Attention. A human's comment on an active task also steers it: the driver and
the agents working its steps are added to Attention. With --step the comment
is about that step; --pause-as-ask also pauses the step as an ask to the
members mentioned. Your comment clears your own Attention items on the task.`,
		Example: `  koll comment house/paint-the-house "@victor every step is done. Close the task?"
  koll comment house/paint-the-house "@victor the quote is for the wrong house" --step call-painters`,
		Args: exactArgs("<task>", "<body>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Body = args[1]
			in.Step = lastPart(in.Step)
			c, err := a.client()
			if err != nil {
				return err
			}
			r, err := a.resolve(cmd, c, args[0], "task")
			if err != nil {
				return err
			}
			var cm types.Comment
			raw, err := c.do(cmd.Context(), http.MethodPost, taskURL(r)+"/comments", nil, in, &cm)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				fmt.Fprintf(w, "commented on %s (comment %d)\n", orStep(cm), cm.ID)
				if len(cm.Mentioned) > 0 {
					fmt.Fprintf(w, "mentioned: %s\n", strings.Join(cm.Mentioned, ", "))
				}
				if len(cm.Ignored) > 0 {
					fmt.Fprintf(w, "not on the board, so not told: %s\n", strings.Join(cm.Ignored, ", "))
				}
				if len(cm.Steered) > 0 {
					fmt.Fprintf(w, "steering: %s\n", strings.Join(cm.Steered, ", "))
				}
				if cm.Asked {
					fmt.Fprintf(w, "%s is waiting for an answer from %s\n", cm.Step, strings.Join(cm.Mentioned, ", "))
				}
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&in.Step, "step", "", "the step of the task it is about")
	f.BoolVar(&in.PauseAsAsk, "pause-as-ask", false, "also pause the step (--step) as an ask to the members mentioned")
	return cmd
}

func orStep(c types.Comment) string {
	if c.Step != "" {
		return c.Step
	}
	return c.Task
}

func (a *app) attentionCmd() *cobra.Command {
	var in types.AddAttention
	add := &cobra.Command{
		Use:   "add <task> <handle>",
		Short: "Add a member (yourself too) to a task's Attention, optionally about a step",
		Long: `Add a member to a task's Attention: the task is in their koll next until
they write on it or ack it. A comment that @mentions them does the same and
says why. Any write of yours on a task clears all your items on it, so add
yourself back to keep one open for later.`,
		Example: `  koll attention add house/paint-the-house pm --reason "check the quotes again on Monday"`,
		Args:    exactArgs("<task>", "<handle>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Member = args[1]
			in.Step = lastPart(in.Step)
			return a.onTask(cmd, args[0], http.MethodPost, "/attention", in, func(w io.Writer, t types.Task) {
				fmt.Fprintf(w, "%s is in the Attention of %s\n", strings.TrimPrefix(in.Member, "@"), t.Path)
			})
		},
	}
	add.Flags().StringVar(&in.Step, "step", "", "the step of the task it is about")
	add.Flags().StringVar(&in.Reason, "reason", "", "what to look at")
	return group("attention", "Ask a member to look at a task", add)
}
