package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// describe says what a history entry records, in one short line without
// the actor, the time or the reason, which a reader shows beside it. The
// same words serve the activity log and "since you last looked", so both
// read alike. It never fails: an entry of a kind it does not know is shown
// by its kind.
func describe(kind string, d map[string]any) string {
	str := func(k string) string {
		s, _ := d[k].(string)
		return s
	}
	list := func(k string) string {
		xs, _ := d[k].([]any)
		out := make([]string, 0, len(xs))
		for _, x := range xs {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return strings.Join(out, ", ")
	}
	owner := func(k string) string {
		if o := str(k); o != "" {
			return o
		}
		return "nobody"
	}
	step := str("step")
	switch kind {
	case "task.created":
		return fmt.Sprintf("created the task (%s, driver %s)", stateWord(str("state")), str("driver"))
	case "task.edited":
		return "edited the task: " + list("changed")
	case "task.summary_set":
		return "set the summary: " + oneLine(str("summary"))
	case "task.state_changed":
		return fmt.Sprintf("changed the task from %s to %s", stateWord(str("from")), stateWord(str("to"))) + asOf(str("at"))
	case "task.driver_changed":
		return fmt.Sprintf("handed the task to %s (was %s)", str("driver"), str("driver_before"))
	case "decision.set":
		return fmt.Sprintf("set decision %s: %s", str("key"), oneLine(str("value")))
	case "decision.unset":
		return "removed decision " + str("key")
	case "section.added":
		return "added section " + str("section")
	case "section.renamed":
		return fmt.Sprintf("renamed section %s to %q", str("section"), str("title"))
	case "section.moved":
		return fmt.Sprintf("moved section %s to position %v", str("section"), d["position"])
	case "section.deleted":
		if to := str("moved_steps_to"); to != "" {
			return fmt.Sprintf("deleted section %s, moving its steps to %s", str("section"), to)
		}
		return "deleted section " + str("section")
	case "group.added":
		n := 0
		if xs, ok := d["steps"].([]any); ok {
			n = len(xs)
		}
		if n == 1 {
			return fmt.Sprintf("added group %s (1 step)", str("group"))
		}
		return fmt.Sprintf("added group %s (%d steps)", str("group"), n)
	case "group.edited":
		return fmt.Sprintf("edited group %s: %s", str("group"), list("changed"))
	case "step.added":
		if b := str("before"); b != "" {
			out := fmt.Sprintf("added step %s before %s (owner %s)", step, b, owner("owner"))
			if n, ok := d["round"]; ok {
				out += fmt.Sprintf(", round %v", n)
			}
			return out
		}
		return fmt.Sprintf("added step %s (owner %s)", step, owner("owner"))
	case "step.edited":
		changed := list("changed")
		if ps, ok := d["params"].(map[string]any); ok && len(ps) > 0 {
			// The params say what changed in them, key by key.
			var rest []string
			for _, c := range strings.Split(changed, ", ") {
				if c != "params" && c != "" {
					rest = append(rest, c)
				}
			}
			changed = strings.Join(append(rest, paramChanges(ps)), ", ")
		}
		out := fmt.Sprintf("edited step %s: %s", step, changed)
		if str("owner") != str("owner_before") {
			out += fmt.Sprintf(" (owner %s, was %s)", owner("owner"), owner("owner_before"))
		}
		return out
	case "step.moved":
		return fmt.Sprintf("moved step %s to %s, position %v", step, str("section"), d["position"])
	case "step.ready":
		return fmt.Sprintf("%s became ready (owner %s)", step, owner("owner"))
	case "step.claimed":
		return "claimed " + step
	case "step.released":
		return fmt.Sprintf("released %s (claimed by %s)", step, str("claimed_by"))
	case "step.field_set":
		return fmt.Sprintf("set field %s of %s: %s", str("key"), step, oneLine(str("value")))
	case "step.completed":
		if f := str("ended_for"); f != "" {
			return fmt.Sprintf("ended %s early to start %s", step, f)
		}
		return "completed " + step
	case "step.completion_failed":
		return fmt.Sprintf("could not complete %s: missing %s", step, list("missing"))
	case "step.dropped":
		if in := list("instead"); in != "" {
			return fmt.Sprintf("dropped %s, instead %s", step, in)
		}
		return "dropped " + step
	case "step.reopened":
		return "reopened " + step
	case "step.pushed_back":
		out := fmt.Sprintf("pushed back %s (turn %v): %s", step, d["number"], oneLine(str("note")))
		if held, _ := d["held"].(bool); held {
			return out + "; held for the driver"
		}
		return out + "; round " + fmt.Sprint(d["round"]) + ": " + list("rework")
	case "step.asked":
		return fmt.Sprintf("asked %s on %s: %s", list("to"), step, oneLine(str("prompt")))
	case "step.answered":
		return fmt.Sprintf("answered %s on %s: %s", str("asked_by"), step, oneLine(str("answer")))
	case "step.wait_started":
		switch str("kind") {
		case StepKindWait:
			return fmt.Sprintf("%s started waiting: next look %s, due %s", step, shortTime(str("until")), shortTime(str("due")))
		case StepKindTimer:
			return fmt.Sprintf("%s started waiting until %s", step, shortTime(str("until")))
		}
		out := "paused " + step + ": waiting"
		if on := str("waiting_on"); on != "" {
			out += " on " + on
		}
		if until := str("until"); until != "" {
			out += " until " + shortTime(until)
		}
		return out
	case "step.looked":
		out := fmt.Sprintf("not yet on %s: next look %s", step, shortTime(str("until")))
		if str("due_before") != "" {
			out += ", due moved to " + shortTime(str("due"))
		}
		if n := str("note"); n != "" {
			out += ": " + oneLine(n)
		}
		return out
	case "step.overdue":
		if str("wait_flavor") == FlavorAsk {
			return fmt.Sprintf("the ask to %s on %s is past its due, %s (told %s)", list("to"), step, shortTime(str("due")), list("told"))
		}
		return fmt.Sprintf("%s is past its due, %s (told %s)", step, shortTime(str("due")), list("told"))
	case "step.resumed":
		if str("kind") == StepKindWait {
			return "time to look at " + step + " now"
		}
		return "ended the wait on " + step
	case "step.wait_expired":
		if str("kind") == StepKindWait {
			return "time to look at " + step + ": did it happen?"
		}
		return "the wait on " + step + " ended: its time came"
	case "comment.added":
		about := ""
		if step != "" {
			about = " on " + step
		}
		return fmt.Sprintf("commented%s: %s", about, oneLine(str("body")))
	case "artifact.added", "artifact.edited", "artifact.deleted":
		verb := map[string]string{"artifact.added": "added", "artifact.edited": "edited", "artifact.deleted": "deleted"}[kind]
		out := fmt.Sprintf("%s %s #%v %q", verb, str("artifact_kind"), d["artifact_id"], str("title"))
		if step != "" {
			if kind == "artifact.added" {
				out += " to " + step
			} else {
				out += " on " + step
			}
		}
		if kind == "artifact.edited" {
			out += fmt.Sprintf(" (%s; version %v)", list("changed"), d["version"])
		}
		return out
	case "attention.added":
		if str("reason_kind") == AttentionUnattended {
			return fmt.Sprintf("the task is unattended (%s): the driver %s's turn", str("reason_text"), str("member"))
		}
		about := ""
		if step != "" {
			about = " about " + step
		}
		return fmt.Sprintf("asked %s to look%s (%s: %s)", str("member"), about, str("reason_kind"), str("reason_text"))
	case "attention.cleared":
		return fmt.Sprintf("cleared %s's Attention item (%s)", str("member"), str("reason_kind"))
	case "attention.moved":
		return fmt.Sprintf("moved the %s item from %s to %s", str("reason_kind"), str("member_before"), str("member"))
	}
	return kind
}

// asOf says when a change made late took effect, if it says.
func asOf(at string) string {
	if at == "" {
		return ""
	}
	return ", as of " + shortTime(at)
}

// shortTime writes a stored instant the way the CLI writes times: RFC 3339
// in UTC, to the second.
func shortTime(s string) string {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return s
	}
	return t.UTC().Format(time.RFC3339)
}

// stateWord is a task state as words.
func stateWord(s string) string { return strings.ReplaceAll(s, "_", " ") }

// oneLine cuts text to its first line, at most 80 characters, marking a
// cut with "…", so a list stays one line per item.
// noteLine is a pushback's note cut to its first line, long enough to keep
// the link a note usually ends with.
func noteLine(s string) string {
	line, _, more := strings.Cut(strings.TrimSpace(s), "\n")
	if r := []rune(line); len(r) > 200 {
		line, more = string(r[:199]), true
	}
	if more {
		line += "…"
	}
	return line
}

func oneLine(s string) string {
	line, _, more := strings.Cut(strings.TrimSpace(s), "\n")
	if r := []rune(line); len(r) > 80 {
		line, more = string(r[:79]), true
	}
	if more {
		line += "…"
	}
	return line
}

// paramChanges says what a params edit did, key by key: pr_url …/212 →
// …/219, repo acme/app (new), want removed.
func paramChanges(ps map[string]any) string {
	keys := make([]string, 0, len(ps))
	for k := range ps {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		ch, _ := ps[k].(map[string]any)
		before, had := ch["before"].(string)
		after, has := ch["after"].(string)
		switch {
		case had && has:
			out = append(out, fmt.Sprintf("%s %s → %s", k, before, after))
		case has:
			out = append(out, fmt.Sprintf("%s %s (new)", k, after))
		default:
			out = append(out, k+" removed")
		}
	}
	return "params " + strings.Join(out, ", ")
}
