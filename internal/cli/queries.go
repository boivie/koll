package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/boivie/koll/internal/api/types"
)

// The queues are read far more often than anything else, by agents on
// every heartbeat: one line per item, the full path first so it can be
// pasted into the next command, then the title and why it is there.

// dueWords says when something is due, and whether that has passed.
func dueWords(due *time.Time, overdue bool) string {
	if due == nil {
		return ""
	}
	out := "due " + fmtTime(*due)
	if overdue {
		out += ", overdue"
	}
	return out
}

func joinParts(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, " · ")
}

func printQueue(w io.Writer, q types.Queue) {
	if s := q.Session; s != nil {
		fmt.Fprintf(w, "in session %s on %s: its work alone\n", sessionWords(s.ID, s.Label), s.Task)
	}
	if len(q.Items) == 0 {
		fmt.Fprintln(w, "nothing needs you now")
		return
	}
	for _, it := range q.Items {
		reason := it.Reason
		switch {
		case it.Kind == "running" && it.ThisSession:
			reason = "running in this session since " + fmtTime(it.Since)
		case it.Kind == "running" && it.Session != "":
			reason = "running in session " + it.Session + " since " + fmtTime(it.Since)
		case it.Kind == "running":
			reason = "running, claimed by you since " + fmtTime(it.Since) + ": resume it"
		case it.Kind == "ask":
			reason += ": " + firstLine(it.Prompt)
		}
		if r := it.Round; r != nil && it.Kind == "running" {
			// A ready step's reason names its round already.
			reason += fmt.Sprintf("; round %d after %s came back no: %s", r.Number, lastPart(r.Gate), noteLine(it.PushedBack.Note))
		}
		fmt.Fprintln(w, joinParts(it.Path, it.Title, reason, dueWords(it.Due, it.Overdue)))
	}
}

func (a *app) queueCmd(use, short, long string) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, Long: long, Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.showQueue(cmd, use, 0)
		},
	}
}

// showQueue prints a queue. With wait, an empty queue is read again on every
// change the server announces until something is there or wait has passed.
func (a *app) showQueue(cmd *cobra.Command, use string, wait time.Duration) error {
	c, err := a.client()
	if err != nil {
		return err
	}
	read := func() (types.Queue, []byte, error) {
		var q types.Queue
		raw, err := c.do(cmd.Context(), http.MethodGet, "/me/"+use, nil, nil, &q)
		return q, raw, err
	}
	if wait <= 0 {
		q, raw, err := read()
		if err != nil {
			return err
		}
		return a.emit(raw, func(w io.Writer) { printQueue(w, q) })
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), wait)
	defer cancel()
	changed := make(chan struct{}, 1)
	go c.watch(ctx, changed)
	for {
		q, raw, err := read()
		if err != nil {
			return err
		}
		if len(q.Items) > 0 || ctx.Err() != nil {
			return a.emit(raw, func(w io.Writer) { printQueue(w, q) })
		}
		select {
		case <-changed:
		case <-ctx.Done():
		}
	}
}

const queueLong = `List what is your turn now, across your boards, one line each: the steps
you hold (resume them), ready steps you own or your pool (human, agent) owns
(agents also get ready steps nobody owns), asks for you or your pool, and
your Attention items. A wait step is listed when it is your turn to look
("look, yours: did it happen?"): complete it if it happened, else say not
yet with koll wait. Dated items come first, earliest due first, then the
oldest. Only active tasks count. "nothing needs you now" means there is
nothing to do.`

func (a *app) nextCmd() *cobra.Command {
	var wait time.Duration
	cmd := &cobra.Command{
		Use:   "next",
		Short: "What is your turn now: steps you hold, ready steps, asks for you, Attention",
		Long: queueLong + `

With --wait, an empty queue is not the answer yet: koll waits until
something is your turn (a step becomes ready, someone asks you, a wait
ends) and then lists it, or, when the time is up, says "nothing needs you
now". Use it to idle between runs instead of polling.`,
		Example: `  koll next
  # Stay available: list the next item the moment it is your turn
  koll next --wait 30m`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.showQueue(cmd, "next", wait)
		},
	}
	cmd.Flags().DurationVar(&wait, "wait", 0, "when nothing is your turn, wait up to this long (such as 30m) for something to be your turn")
	return cmd
}

func (a *app) needsCmd() *cobra.Command {
	return a.queueCmd("needs", "Needs me: the same list as next", queueLong)
}

func (a *app) waitingCmd() *cobra.Command {
	var mine bool
	cmd := &cobra.Command{
		Use:   "waiting",
		Short: "What is in flight outside your hands: wait steps and timers, asks for others, steps others hold",
		Long: `List what is in flight across your boards that is not your turn: wait steps
and timers waiting (by next look, with owner and due), asks for other
members, and steps other members hold. Only active tasks count. A wait step
whose look has come stays listed ("look due", and overdue once past its
due) until it is done or its owner says not yet; its owner also has it in
koll next. --mine lists only the wait steps you own, waiting or due a look:
what a watcher reads when it starts.`,
		Example: `  koll waiting
  koll waiting --mine`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var q url.Values
			if mine {
				q = url.Values{"mine": {"true"}}
			}
			var res types.Waiting
			raw, err := c.do(cmd.Context(), http.MethodGet, "/me/waiting", q, nil, &res)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				if len(res.Items) == 0 {
					if mine {
						fmt.Fprintln(w, "no wait steps of yours are waiting or due a look")
					} else {
						fmt.Fprintln(w, "nothing in flight outside your hands")
					}
				}
				for _, it := range res.Items {
					var what, owner string
					switch it.Kind {
					case "wait":
						what = waitWords(it.StepKind, types.Wait{Flavor: "wait", WaitingOn: it.WaitingOn, Until: it.Until})
						if it.LookDue {
							what = "look due since " + fmtTime(it.Since)
						}
						if it.StepKind == "wait" {
							owner = "owner " + orNone(it.Owner)
						}
					case "ask":
						what = fmt.Sprintf("asked %s by %s since %s", strings.Join(it.To, ", "), it.AskedBy, fmtTime(it.Since))
					case "running":
						what = fmt.Sprintf("running, claimed by %s since %s", it.ClaimedBy, fmtTime(it.Since))
					}
					due := dueWords(it.Due, it.Overdue)
					if it.StepKind == "timer" {
						// A timer waits until its due: its time is said once.
						due = ""
					}
					fmt.Fprintln(w, joinParts(it.Path, it.Title, kindWords(it.StepKind), what, owner, due))
				}
			})
		},
	}
	cmd.Flags().BoolVar(&mine, "mine", false, "only the wait steps you own")
	return cmd
}

// turnLines says whose turn an active task is, a line per fact.
func turnLines(t *types.Turn) []string {
	if t == nil {
		return nil
	}
	var out []string
	if len(t.Needs) > 0 {
		var needs []string
		for _, n := range t.Needs {
			needs = append(needs, fmt.Sprintf("%s (%d)", n.Who, n.Count))
		}
		out = append(out, "needs "+strings.Join(needs, ", "))
	}
	for _, r := range t.Running {
		out = append(out, fmt.Sprintf("running %s · %s since %s", r.Step, r.Member, fmtTime(r.Since)))
	}
	for _, wt := range t.Waiting {
		parts := []string{"waiting " + wt.Step, kindWords(wt.StepKind)}
		switch {
		case wt.StepKind == "wait" && wt.Until != nil:
			parts = append(parts, "owner "+orNone(wt.Owner), "next look "+fmtTime(*wt.Until))
			if wt.Due != nil {
				parts = append(parts, "due "+fmtTime(*wt.Due))
			}
		case wt.Until != nil:
			parts = append(parts, "until "+fmtTime(*wt.Until))
		}
		out = append(out, joinParts(parts...))
	}
	if t.Unattended {
		out = append(out, "unattended: the driver's turn ("+t.Why+")")
	}
	return out
}

func (a *app) boardCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "board <board>",
		Short: "A board's members and tasks, with whose turn each active task is",
		Long: `List a board's members (the handles to give steps to and send asks to),
then its tasks: active ones (by due date, then age) with whose turn each is
(who it needs, who is working on it, what it waits on, or that it is
unattended and so its driver's turn), then on-hold ones, then finished ones,
most recent first.`,
		Example: `  koll board house`,
		Args:    exactArgs("<board>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var res types.BoardTasks
			raw, err := c.do(cmd.Context(), http.MethodGet, "/boards/"+esc(strings.Trim(args[0], "/"))+"/tasks", nil, nil, &res)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) { printBoard(w, res) })
		},
	}
}

func printBoard(w io.Writer, b types.BoardTasks) {
	fmt.Fprintf(w, "%s · %s\n", b.Board, b.Name)
	if len(b.Members) > 0 {
		ms := make([]string, len(b.Members))
		for i, m := range b.Members {
			ms[i] = m.Handle + " (" + m.Kind + ")"
		}
		fmt.Fprintf(w, "members: %s\n", strings.Join(ms, ", "))
	}
	if len(b.Tasks) == 0 {
		fmt.Fprintln(w, "no tasks")
		return
	}
	heading := ""
	for _, t := range b.Tasks {
		h := "finished:"
		switch t.State {
		case "active":
			h = "active:"
		case "on_hold":
			h = "on hold:"
		}
		if h != heading {
			fmt.Fprintln(w, h)
			heading = h
		}
		parts := []string{t.Path, t.Title}
		if h == "finished:" {
			parts = append(parts, t.State)
		}
		parts = append(parts, "driver "+t.Driver, dueWords(t.Due, t.Overdue))
		fmt.Fprintf(w, "  %s\n", joinParts(parts...))
		for _, line := range turnLines(t.Turn) {
			fmt.Fprintf(w, "    %s\n", line)
		}
	}
}

func (a *app) logCmd() *cobra.Command {
	var before int64
	var limit int
	cmd := &cobra.Command{
		Use:   "log <task>",
		Short: "A task's activity log: every change, who made it and why",
		Long: `Show a task's history, oldest first: the newest entries (50 unless --limit
says otherwise), and how to page back to older ones (--before).`,
		Example: `  koll log house/paint-the-house
  koll log house/paint-the-house --before 120 --limit 100`,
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
			q := url.Values{}
			if before > 0 {
				q.Set("before", strconv.FormatInt(before, 10))
			}
			if limit > 0 {
				q.Set("limit", strconv.Itoa(limit))
			}
			var res types.TaskHistory
			raw, err := c.do(cmd.Context(), http.MethodGet, taskURL(r)+"/history", q, nil, &res)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				fmt.Fprintf(w, "%s · %s\n", res.Task, res.Title)
				if len(res.Entries) == 0 {
					fmt.Fprintln(w, "no entries")
				}
				for _, e := range res.Entries {
					printEntry(w, e)
				}
				if res.Before != 0 {
					fmt.Fprintf(w, "older entries: koll log %s --before %d\n", res.Task, res.Before)
				}
			})
		},
	}
	cmd.Flags().Int64Var(&before, "before", 0, "only entries older than this id (from the previous page's last line)")
	cmd.Flags().IntVar(&limit, "limit", 0, "how many entries (default 50, at most 500)")
	return cmd
}

func printEntry(w io.Writer, e types.HistoryEntry) {
	who := e.Actor
	if who == "" {
		who = "clock"
	}
	fmt.Fprintf(w, "#%d %s %s: %s\n", e.ID, fmtTime(e.At), who, e.Text)
	if e.Reason != "" {
		fmt.Fprintf(w, "  reason: %s\n", firstLine(e.Reason))
	}
	if e.HumanOwnedByAgent {
		fmt.Fprintln(w, "  an agent changed a step a human owns")
	}
}
