package cli

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/boivie/koll/internal/api/types"
)

// The text output is read by agents as much as by people: one fact per
// line, full paths an agent can paste into the next command, and nothing
// decorative.

func fmtTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// indent writes text under a heading, each line indented.
func indent(w io.Writer, text, prefix string) {
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		fmt.Fprintf(w, "%s%s\n", prefix, line)
	}
}

// firstLine is a value cut to one short line, for a list.
func firstLine(s string) string {
	line, _, more := strings.Cut(s, "\n")
	if r := []rune(line); len(r) > 80 {
		line, more = string(r[:79]), true
	}
	if more {
		line += "…"
	}
	return line
}

func stepState(state string, ready bool) string {
	if ready {
		return state + ", ready"
	}
	return state
}

// lookDue reports whether a wait step's look has come: it has started and
// is open, ready for its owner to say whether it happened.
func lookDue(kind, state string, ready bool, startedAt *time.Time) bool {
	return kind == "wait" && state == "open" && ready && startedAt != nil
}

// kindState is a step's state as a plan line or step says it: a wait step
// whose look has come is "open, look due", not ready for work.
func kindState(kind, state string, ready bool, startedAt *time.Time) string {
	if lookDue(kind, state, ready, startedAt) {
		return state + ", look due"
	}
	return stepState(state, ready)
}

// waitWords says what a step of a kind waits on, in one line: "waiting,
// next look …" (a wait step), "waiting until …" (a timer), or "waiting for
// an answer from victor, human" (an ask).
func waitWords(kind string, wt types.Wait) string {
	switch {
	case wt.Flavor == "ask" && wt.Due != nil:
		return "waiting for an answer from " + strings.Join(wt.To, ", ") + " (due " + fmtTime(*wt.Due) + ")"
	case wt.Flavor == "ask":
		return "waiting for an answer from " + strings.Join(wt.To, ", ")
	case kind == "wait" && wt.Until != nil:
		return "waiting, next look " + fmtTime(*wt.Until)
	}
	out := "waiting"
	if wt.WaitingOn != "" && kind != "timer" {
		out += " on " + wt.WaitingOn
	}
	if wt.Until != nil {
		out += " until " + fmtTime(*wt.Until)
	}
	return out
}

// pastWaitWords says what a past wait was and how it ended.
func pastWaitWords(kind string, wt types.Wait) string {
	var out string
	switch {
	case wt.Flavor == "ask":
		out = "asked " + strings.Join(wt.To, ", ")
	case wt.Until != nil && kind != "work":
		out = "waited until " + fmtTime(*wt.Until)
	default:
		out = "waited" + strings.TrimPrefix(waitWords(kind, wt), "waiting")
	}
	if wt.Turn {
		out += " from its turn at " + fmtTime(wt.CreatedAt)
	} else {
		out += " by " + wt.CreatedBy + " at " + fmtTime(wt.CreatedAt)
	}
	switch {
	case wt.Answer != nil:
		out += "; answered by " + wt.ResolvedBy
	case wt.ResolvedBy == "" && kind == "wait":
		out += "; its look came"
	case wt.ResolvedBy == "":
		out += "; its time came"
	default:
		out += "; ended by " + wt.ResolvedBy
	}
	return out + " at " + fmtTime(*wt.ResolvedAt)
}

func printTask(w io.Writer, t types.Task) {
	fmt.Fprintf(w, "%s · %s\n", t.Path, t.Title)
	state := "state " + stateWords(t.State)
	if t.Unattended {
		state += ", unattended (the driver's turn)"
	}
	parts := []string{state, "driver " + t.Driver}
	if t.Due != nil {
		parts = append(parts, "due "+fmtTime(*t.Due))
	}
	parts = append(parts, fmt.Sprintf("version %d", t.Version))
	fmt.Fprintln(w, strings.Join(parts, " · "))
	if t.StateReason != "" {
		fmt.Fprintf(w, "reason: %s\n", t.StateReason)
	}
	fmt.Fprintf(w, "summary: %s\n", orNone(t.Summary))
	if len(t.Decisions) > 0 {
		fmt.Fprintln(w, "decisions:")
		for _, d := range t.Decisions {
			fmt.Fprintf(w, "  %s: %s\n", d.Key, firstLine(d.Value))
		}
	}
	if len(t.Attention) > 0 {
		fmt.Fprintln(w, "attention:")
		for _, a := range t.Attention {
			line := []string{a.Member, a.Reason}
			if a.Step != "" {
				line = append(line, a.Step)
			}
			if a.ReasonText != "" {
				line = append(line, a.ReasonText)
			}
			fmt.Fprintf(w, "  %s\n", strings.Join(line, " · "))
		}
	}
	if t.Description != "" {
		fmt.Fprintln(w, "description:")
		indent(w, t.Description, "  ")
	}
	if len(t.Comments) > 0 {
		fmt.Fprintln(w, "comments:")
		for _, c := range t.Comments {
			about := ""
			if c.Step != "" {
				about = " on " + c.Step
			}
			fmt.Fprintf(w, "  #%d %s at %s%s:\n", c.ID, c.Author, fmtTime(c.CreatedAt), about)
			indent(w, c.Body, "    ")
		}
	}
	printArtifacts(w, t.Artifacts)
	printPlan(w, t)
}

// printPlan is a task's compact plan: its sections and steps.
func printPlan(w io.Writer, t types.Task) {
	// A plan with only the default section shows no section header, as in
	// the web UI.
	if len(t.Sections) == 1 && t.Sections[0].Slug == "steps" && t.Sections[0].Title == "Steps" {
		steps := t.Sections[0].Steps
		if len(steps) == 0 {
			fmt.Fprintln(w, "steps: none")
			return
		}
		fmt.Fprintln(w, "steps:")
		for _, s := range steps {
			printStepLine(w, s, "  ")
		}
		return
	}
	for _, sec := range t.Sections {
		fmt.Fprintf(w, "section %s · %s\n", sec.Path, sec.Title)
		if len(sec.Steps) == 0 {
			fmt.Fprintln(w, "  no steps")
		}
		for _, s := range sec.Steps {
			printStepLine(w, s, "  ")
		}
	}
}

// printStepLine is a step in a task's compact plan: one line, then its
// filled fields and the required ones still empty.
func printStepLine(w io.Writer, s types.StepSummary, prefix string) {
	parts := []string{s.Path, s.Title}
	if k := kindWords(s.Kind); k != "" {
		parts = append(parts, k)
	}
	parts = append(parts, kindState(s.Kind, s.State, s.Ready, s.StartedAt))
	if s.Owner != "" {
		parts = append(parts, "owner "+s.Owner)
	}
	if s.ClaimedBy != "" {
		parts = append(parts, "claimed by "+s.ClaimedBy)
	}
	if len(s.After) > 0 {
		parts = append(parts, "after "+strings.Join(s.After, ", "))
	}
	if s.Due != nil {
		parts = append(parts, dueWords(s.Due, s.Overdue))
	}
	if s.StartedAt == nil && s.State == "open" {
		// Before its turn, the times its due and looks will be counted by.
		parts = append(parts, timingWords(s.Timing)...)
	}
	switch {
	case s.Wait != nil && s.Wait.Flavor != "ask" && s.Kind == "timer":
		// A timer waits until its due, which is already said.
	case s.Wait != nil && s.Wait.Flavor != "ask" && s.Kind != "work":
		// The state already says it waits.
		parts = append(parts, strings.TrimPrefix(strings.TrimPrefix(waitWords(s.Kind, *s.Wait), "waiting, "), "waiting "))
	case s.Wait != nil:
		parts = append(parts, waitWords(s.Kind, *s.Wait))
	}
	fmt.Fprintf(w, "%s%s\n", prefix, strings.Join(parts, " · "))
	var empty []string
	for _, f := range s.Fields {
		switch {
		case f.Value != nil:
			fmt.Fprintf(w, "%s  %s: %s\n", prefix, f.Key, firstLine(*f.Value))
		case f.Required:
			empty = append(empty, f.Key)
		}
	}
	if len(empty) > 0 {
		fmt.Fprintf(w, "%s  to fill: %s\n", prefix, strings.Join(empty, ", "))
	}
}

// kindWords names a step's kind where it is not work, the usual one.
func kindWords(kind string) string {
	switch kind {
	case "wait":
		return "wait step"
	case "timer":
		return "timer"
	}
	return ""
}

// timingWords are a wait step's or timer's times besides its due.
func timingWords(t types.Timing) []string {
	var out []string
	for _, p := range [][2]string{{"within", t.Within}, {"for", t.For}, {"every", t.Every}} {
		if p[1] != "" {
			out = append(out, p[0]+" "+p[1])
		}
	}
	if t.StartedAt != nil {
		out = append(out, "started "+fmtTime(*t.StartedAt))
	}
	return out
}

func printStep(w io.Writer, s types.Step) {
	title := s.Path + " · " + s.Title
	if k := kindWords(s.Kind); k != "" {
		title += " · " + k
	}
	fmt.Fprintln(w, title)
	fmt.Fprintf(w, "task %s · %s (%s)\n", s.Task, s.TaskTitle, stateWords(s.TaskState))
	parts := []string{"state " + kindState(s.Kind, s.State, s.Ready, s.StartedAt), "section " + s.Section, "owner " + orNone(s.Owner)}
	if s.ClaimedBy != "" {
		parts = append(parts, "claimed by "+s.ClaimedBy+" at "+fmtTime(*s.ClaimedAt))
	}
	if s.Due != nil {
		parts = append(parts, dueWords(s.Due, s.Overdue))
	}
	parts = append(parts, timingWords(s.Timing)...)
	parts = append(parts, fmt.Sprintf("version %d", s.Version))
	fmt.Fprintln(w, strings.Join(parts, " · "))
	if s.DropReason != "" {
		fmt.Fprintf(w, "dropped: %s\n", s.DropReason)
	}
	if wt := s.Wait; wt != nil {
		since := fmt.Sprintf("since %s, by %s", fmtTime(wt.CreatedAt), wt.CreatedBy)
		switch {
		case wt.Turn:
			since = "since its turn at " + fmtTime(wt.CreatedAt)
		case wt.Look:
			since = fmt.Sprintf("since %s said not yet at %s", wt.CreatedBy, fmtTime(wt.CreatedAt))
		}
		fmt.Fprintf(w, "%s (%s)\n", waitWords(s.Kind, *wt), since)
		if wt.Prompt != "" {
			fmt.Fprintln(w, "prompt:")
			indent(w, wt.Prompt, "  ")
		}
		if wt.Note != "" && !wt.Look {
			fmt.Fprintln(w, "note:")
			indent(w, wt.Note, "  ")
		}
	}
	if lookDue(s.Kind, s.State, s.Ready, s.StartedAt) {
		hint := fmt.Sprintf("look due: complete it if it happened (koll complete %s); if not, say not yet with what you saw (koll wait %s --note …)", s.Path, s.Path)
		if s.Overdue {
			hint += " and a new due (--due <time>): its due has passed"
		} else {
			hint += ", and when to look again (--until <time>) if not at its next every or due"
		}
		fmt.Fprintln(w, hint)
	}
	printLooks(w, s)
	if len(s.After) > 0 {
		fmt.Fprintln(w, "after:")
		for _, a := range s.After {
			printStepLine(w, a, "  ")
		}
	}
	if len(s.Fields) > 0 {
		fmt.Fprintln(w, "fields:")
		for _, f := range s.Fields {
			name := f.Key
			if f.Label != "" {
				name += fmt.Sprintf(" (%s)", f.Label)
			}
			need := "required"
			if !f.Required {
				need = "optional"
			}
			if f.Value == nil {
				fmt.Fprintf(w, "  %s: empty, %s\n", name, need)
				continue
			}
			by := ""
			if f.FilledBy != "" && f.FilledAt != nil {
				by = fmt.Sprintf(" (filled by %s at %s)", f.FilledBy, fmtTime(*f.FilledAt))
			}
			fmt.Fprintf(w, "  %s%s:\n", name, by)
			indent(w, *f.Value, "    ")
		}
	}
	if s.Description != "" {
		fmt.Fprintln(w, "description:")
		indent(w, s.Description, "  ")
	} else {
		fmt.Fprintln(w, "description: none")
	}
	printArtifacts(w, s.Artifacts)
	var past []types.Wait
	for _, wt := range s.PastWaits {
		if !wt.Look {
			past = append(past, wt)
		}
	}
	if len(past) > 0 {
		fmt.Fprintln(w, "past waits:")
		for _, wt := range past {
			fmt.Fprintf(w, "  %s\n", pastWaitWords(s.Kind, wt))
			if wt.Prompt != "" {
				fmt.Fprintln(w, "    prompt:")
				indent(w, wt.Prompt, "      ")
			}
			if wt.Note != "" {
				fmt.Fprintln(w, "    note:")
				indent(w, wt.Note, "      ")
			}
			if wt.Answer != nil {
				fmt.Fprintln(w, "    answer:")
				indent(w, *wt.Answer, "      ")
			}
		}
	}
}

// printLooks lists a wait step's looks that said not yet, oldest first:
// what a watcher saw last time, and the next look it chose.
func printLooks(w io.Writer, s types.Step) {
	var looks []types.Wait
	for _, wt := range s.PastWaits {
		if wt.Look {
			looks = append(looks, wt)
		}
	}
	if s.Wait != nil && s.Wait.Look {
		looks = append(looks, *s.Wait)
	}
	if len(looks) == 0 {
		return
	}
	fmt.Fprintln(w, "looks:")
	for _, wt := range looks {
		parts := []string{fmt.Sprintf("%s %s: not yet", fmtTime(wt.CreatedAt), wt.CreatedBy)}
		if wt.Until != nil {
			parts = append(parts, "next look "+fmtTime(*wt.Until))
		}
		if wt.DueMoved != nil {
			move := "due moved to " + fmtTime(*wt.DueMoved)
			if wt.DueBefore != nil {
				move += " from " + fmtTime(*wt.DueBefore)
			}
			parts = append(parts, move)
		}
		fmt.Fprintf(w, "  %s\n", strings.Join(parts, " · "))
		if wt.Note != "" {
			indent(w, wt.Note, "    ")
		}
	}
}
