package cli

import (
	"bytes"
	"encoding/json"
	"errors"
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
	case (kind == "step" || kind == "section") && len(parts) == 3:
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

// Account commands

func (a *app) loginCmd() *cobra.Command {
	var token string
	cmd := &cobra.Command{
		Use:   "login <url>",
		Short: "Save the server URL and your API token for later commands",
		Long: `Save the server URL and an API token from an admin to your config file, after
checking them with the server. The token is read from --token, else from
stdin. KOLL_URL and KOLL_TOKEN, when set, win over the file.`,
		Args: exactArgs("<url>"),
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
			// Sent in no session, and the directory's session read by id,
			// so it answers also where that session has ended, saying how.
			c := a.clientFor(cfg)
			var me types.Me
			raw, err := c.do(cmd.Context(), http.MethodGet, "/me", nil, nil, &me)
			if err != nil {
				return err
			}
			e, inSession, err := a.currentSession(cfg.URL)
			if err != nil {
				return err
			}
			unknown := false
			if inSession {
				var ts types.TaskSession
				_, err := c.do(cmd.Context(), http.MethodGet, fmt.Sprintf("/task-sessions/%d", e.ID), nil, nil, &ts)
				var ae *APIError
				switch {
				case err == nil:
					me.Session = &ts
					if raw, err = json.Marshal(me); err != nil {
						return err
					}
				case errors.As(err, &ae) && ae.Body.Code == "not_found":
					unknown = true
				default:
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
					fmt.Fprintln(w, "token: session-only (writes need a task session: koll activate <task>)")
				}
				if unknown {
					fmt.Fprintf(w, "session: %s on %s, recorded here, is not one of yours on this server: koll deactivate forgets it\n",
						sessionWords(e.ID, e.Label), e.Task)
				}
				if s := me.Session; s != nil {
					printWhoamiSession(w, *s)
				}
			})
		},
	}
}

// printWhoamiSession says which task session the directory is in, or how
// it ended and what to do then.
func printWhoamiSession(w io.Writer, s types.TaskSession) {
	name := sessionWords(s.ID, s.Label)
	if s.EndedAt == nil {
		fmt.Fprintf(w, "session: %s on %s, since %s\n", name, s.Task, fmtTime(s.CreatedAt))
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
		how = "deactivated at " + at
	case "ended":
		how = fmt.Sprintf("ended by %s at %s", s.EndedBy, at)
	case "token_revoked":
		how = "ended at " + at + ", its token revoked"
	default:
		how = "ended at " + at
	}
	fmt.Fprintf(w, "session: %s on %s, ended: %s\n", name, s.Task, how)
	fmt.Fprintf(w, "other commands fail here until koll activate %s (take it back) or koll deactivate (leave it)\n", s.Task)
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
	return &cobra.Command{
		Use:   "show <task-or-step>",
		Short: "Show a task (its brief and plan) or a step (in full)",
		Long: `Show a task: its brief (summary, Decisions, description) and a compact plan
without step descriptions. Or show a step in full: its description, fields
and the outcomes of the steps it comes after. References are board/task and
board/task/step; the board can be left out when the rest is unambiguous.`,
		Args: exactArgs("<task-or-step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			kind := "any"
			if strings.Count(strings.Trim(args[0], "/"), "/") == 2 {
				kind = "step"
			}
			r, err := a.resolve(cmd, c, args[0], kind)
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
				return a.emit(raw, func(w io.Writer) { printTask(w, t) })
			case "step":
				var s types.Step
				raw, err := c.do(cmd.Context(), http.MethodGet, stepURL(r), nil, nil, &s)
				if err != nil {
					return err
				}
				return a.emit(raw, func(w io.Writer) { printStep(w, s) })
			}
			return usagef("%s is a section; show its task, %s/%s", r.Path, r.Board, r.Task)
		},
	}
}

// task

func (a *app) taskCmd() *cobra.Command {
	return group("task", "Create and change tasks",
		a.taskCreateCmd(), a.taskEditCmd(),
		a.taskStateCmd("hold", "on_hold", "Put a task on hold: its steps leave everyone's queues until it is active again", false),
		a.taskStateCmd("activate", "active", "Make a task active again", false),
		a.taskStateCmd("done", "done", "Mark a task done", false),
		a.taskStateCmd("abandon", "abandoned", "Give up a task, optionally saying why", true),
	)
}

func (a *app) taskCreateCmd() *cobra.Command {
	var in types.CreateTask
	var board, file string
	cmd := &cobra.Command{
		Use:   "create [sentence]",
		Short: "Create a task: with a title, from one sentence, or from a plan document",
		Long: `Create a task on a board in one of three ways:

  koll task create --board house --title "Paint the house"
      a task with a title and no plan yet.
  koll task create --board house "I want my house painted next year"
      a task from one sentence: the sentence becomes its description, its
      start the title, and its plan one step for an agent to scope the task
      and propose a plan.
  koll task create -f plan.yaml
      a task with its whole plan from a plan document (YAML or JSON; - reads
      stdin). Its board is --board or the document's board:. The schema is
      at /api/v1/schema/plan.json on the server.

A plan document is refused as a whole, with every error in it, so nothing is
created until it is right.`,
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
					printPlan(w, t)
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
		Args:  exactArgs("<task>"),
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
	if s == "on_hold" {
		return "on hold"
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
		Args:  exactArgs("<task>", "<summary>"),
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
		Args:  exactArgs("<task>", "<key>", "<value>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onTask(cmd, args[0], http.MethodPut, "/decisions/"+esc(args[1]), types.SetDecision{Value: args[2], Reason: reason}, func(w io.Writer, t types.Task) {
				fmt.Fprintf(w, "decision %s set on %s\n", args[1], t.Path)
			})
		},
	}
	set.Flags().StringVar(&reason, "reason", "", "why (required from agents)")
	var unsetReason string
	unset := &cobra.Command{
		Use:   "unset <task> <key>",
		Short: "Remove one of a task's Decisions",
		Args:  exactArgs("<task>", "<key>"),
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
	return group("plan", "Add sections and steps to a task from a plan document", a.planApplyCmd())
}

func (a *app) planApplyCmd() *cobra.Command {
	var file, reason string
	cmd := &cobra.Command{
		Use:   "apply <task>",
		Short: "Add a plan document's sections and steps to a task",
		Long: `Add the sections and steps of a plan document (YAML or JSON; - reads stdin) to
a task. A section whose slug the task already has is appended to, and may
leave out its title; any other section is added after the task's sections.
Steps may come after steps in the document or steps the task has. The
document holds only sections: change the task itself with task edit,
summary set and decision set.

The document is applied as a whole or not at all, and refused with every
error in it. The schema is at /api/v1/schema/plan.json on the server.`,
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
				printPlan(w, t)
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
		Use:   "add <task> <title>",
		Short: "Add a section to a task's plan",
		Args:  exactArgs("<task>", "<title>"),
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
		Use:   "rename <section> <title>",
		Short: "Change a section's title (its slug stays)",
		Args:  exactArgs("<section>", "<title>"),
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
		Use:   "move <section>",
		Short: "Move a section to another position in its task's plan",
		Args:  exactArgs("<section>"),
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
		Use:   "delete <section>",
		Short: "Delete a section; its steps move to another section, never away",
		Args:  exactArgs("<section>"),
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

func (a *app) stepAddCmd() *cobra.Command {
	var in types.CreateStep
	var fields []string
	cmd := &cobra.Command{
		Use:   "add <task> <title>",
		Short: "Add a step to a task's plan",
		Args:  exactArgs("<task>", "<title>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Title = args[1]
			var err error
			if in.Fields, err = parseFields(fields); err != nil {
				return err
			}
			in.Section = lastPart(in.Section)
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
	f.StringVar(&in.Kind, "kind", "", kindFlagHelp)
	f.StringVar(&in.Within, "within", "", withinFlagHelp)
	f.StringVar(&in.Every, "every", "", everyFlagHelp)
	f.StringVar(&in.For, "for", "", forFlagHelp)
	f.StringVar(&in.Until, "until", "", untilFlagHelp)
	f.StringVar(&in.Reason, "reason", "", "why (required from agents)")
	return cmd
}

func (a *app) stepEditCmd() *cobra.Command {
	var in types.UpdateStep
	var title, desc, owner, due, kind, within, every, forD, until string
	var after, fields []string
	var noFields bool
	cmd := &cobra.Command{
		Use:   "edit <step>",
		Short: "Change a step; flags left out leave it as it is",
		Args:  exactArgs("<step>"),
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
	f.StringVar(&kind, "kind", "", "work, wait or timer; only before the step's first turn")
	f.StringVar(&within, "within", "", withinFlagHelp+"; only before its turn")
	f.StringVar(&every, "every", "", everyFlagHelp+`; "" stops the looks`)
	f.StringVar(&forD, "for", "", forFlagHelp+"; only before its turn")
	f.StringVar(&until, "until", "", "a timer's due: when it is completed, such as 2027-05-01")
	f.StringVar(&in.Reason, "reason", "", "why (required from agents)")
	return cmd
}

func (a *app) stepMoveCmd() *cobra.Command {
	var in types.MoveStep
	cmd := &cobra.Command{
		Use:   "move <step>",
		Short: "Move a step within its section or to another",
		Args:  exactArgs("<step>"),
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
among them is ended early with koll complete.`,
		Args: exactArgs("<step>"),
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
		Long: `Release a claim: the step goes back to open. The member holding it can, and
so can any human.`,
		Args: exactArgs("<step>"),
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
step that is not ready is refused (not_ready), as koll claim is.`,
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
can change the fields of a done step; agents cannot.`,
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
	cmd := &cobra.Command{
		Use:   "drop <step>",
		Short: "Drop a step that is no longer needed, saying why",
		Args:  exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onStep(cmd, args[0], http.MethodPost, "/drop", types.DropStep{Reason: reason}, func(w io.Writer, s types.Step) {
				fmt.Fprintf(w, "dropped %s\n", s.Path)
			})
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "why it is no longer needed (required)")
	_ = cmd.MarkFlagRequired("reason")
	return cmd
}

func (a *app) reopenCmd() *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:   "reopen <step>",
		Short: "Put a done step (humans only) or a dropped step back to open",
		Args:  exactArgs("<step>"),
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
		Args:  exactArgs("<task>", "<handle>"),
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
		Args:  exactArgs("<task>"),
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
told unless they were asked.`,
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
		Long: `Answer an ask. Anyone it asks can answer (a named member, or anyone in a named
pool), and so can any human. The answer is kept verbatim on the step.`,
		Args: exactArgs("<step>", "<answer>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.onStep(cmd, args[0], http.MethodPost, "/answer", types.AnswerStep{Answer: args[1]}, func(w io.Writer, s types.Step) {
				fmt.Fprintf(w, "answered %s (%s)\n", s.Path, stepState(s.State, s.Ready))
			})
		},
	}
}

func (a *app) waitCmd() *cobra.Command {
	var in types.WaitStep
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
wait step is done. On a timer, move its due instead (koll step edit
--until).`,
		Args: exactArgs("<step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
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
	return cmd
}

func (a *app) resumeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "resume <step>",
		Short: "End a step's wait early (an ask too, unanswered); on a wait step, look now",
		Args:  exactArgs("<step>"),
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
members mentioned.`,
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
		Args:  exactArgs("<task>", "<handle>"),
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
