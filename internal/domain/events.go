package domain

import (
	"fmt"
	"strings"
	"time"
)

// Event types: what webhooks report. Each is derived from one history entry.
const (
	EventStepReady             = "step.ready"
	EventStepAsked             = "step.asked"
	EventStepAnswered          = "step.answered"
	EventAttentionAdded        = "attention.added"
	EventTaskStateChanged      = "task.state_changed"
	EventStepHumanOwnedChanged = "step.human_owned_changed"
	EventStepWaiting           = "step.waiting"
	EventStepOverdue           = "step.overdue"
	EventStepPushedBack        = "step.pushed_back"
)

// EventTypes lists every event type, in the order the docs give them.
var EventTypes = []string{
	EventStepReady, EventStepAsked, EventStepAnswered, EventAttentionAdded,
	EventTaskStateChanged, EventStepHumanOwnedChanged, EventStepWaiting, EventStepOverdue, EventStepPushedBack,
}

// Event is one thing a receiver hears about. It names who and what is
// concerned, with titles, but no task content: no descriptions, prompts,
// answers or comments, since a receiver may pass it to a third party. The
// one exception is a pushback's note, in pushed_back: it is what the
// rework's owner is woken to act on, and the step means nothing without it.
// Pushes are made from the reason, never from it.
type Event struct {
	// ID is the history entry's id, so a receiver can drop an event it has
	// seen in an earlier delivery.
	ID    int64       `json:"id"`
	Type  string      `json:"type"`
	At    time.Time   `json:"at"`
	Board *EventBoard `json:"board,omitempty"`
	Task  *EventTask  `json:"task,omitempty"`
	Step  *EventStep  `json:"step,omitempty"`
	// Members are the handles, or the pools human and agent, the event is
	// for: the step's owner, an ask's targets, the member added to
	// Attention.
	Members []string `json:"members"`
	// Actor is who made the change; absent when the clock did.
	Actor     string `json:"actor,omitempty"`
	ActorKind string `json:"actor_kind,omitempty"`
	Reason    string `json:"reason"`
	// Round and PushedBack: a step in a round (step.ready, step.waiting),
	// or the gate a pushback sent round again (step.pushed_back).
	Round      *EventRound      `json:"round,omitempty"`
	PushedBack *EventPushedBack `json:"pushed_back,omitempty"`
	// Instead: an agent dropped a human's step for these (paths).
	Instead []string `json:"instead,omitempty"`

	boardID int64
}

// EventBoard names an event's board.
type EventBoard struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// EventTask names an event's task.
type EventTask struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

// EventStep names an event's step. Owner is a handle, human, agent, or ""
// for nobody.
type EventStep struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Owner string `json:"owner"`
	URL   string `json:"url"`
}

// EventRound is the round a step is in: the gate's path and the round's
// number.
type EventRound struct {
	Gate   string `json:"gate"`
	Number int    `json:"number"`
}

// EventPushedBack is the pushback that opened a round: who, when, and the
// note, the comment it is kept as.
type EventPushedBack struct {
	By        string    `json:"by"`
	At        time.Time `json:"at"`
	Note      string    `json:"note"`
	CommentID int64     `json:"comment_id"`
}

// eventRound reads the round an entry recorded, if any.
func eventRound(ev *Event, d map[string]any) {
	n, _ := d["round"].(float64)
	if i, ok := d["round"].(int); ok {
		n = float64(i)
	}
	pb, _ := d["pushed_back"].(map[string]any)
	if n == 0 || pb == nil {
		return
	}
	ev.Round = &EventRound{Gate: dataStr(d, "gate"), Number: int(n)}
	ev.PushedBack = &EventPushedBack{By: dataStr(pb, "by"), Note: dataStr(pb, "note")}
	if at := parseDataTime(dataStr(pb, "at")); at != nil {
		ev.PushedBack.At = *at
	}
	switch id := pb["comment_id"].(type) {
	case float64:
		ev.PushedBack.CommentID = int64(id)
	case int64:
		ev.PushedBack.CommentID = id
	}
}

// events maps a commit's history entries to its events, in order. It is the
// one place events come from: commands write history, and whatever an event
// says is read from an entry's data. An entry maps to at most one event;
// most map to none. The board's name and the URLs are filled in later,
// since they are not the entry's own.
func events(at time.Time, entries []Entry) []Event {
	var out []Event
	for _, e := range entries {
		ev, ok := eventOf(e)
		if !ok {
			continue
		}
		d := e.Data
		ev.ID, ev.At, ev.boardID = e.ID, at, e.BoardID
		ev.Board = &EventBoard{Slug: dataStr(d, "board")}
		ev.Task = &EventTask{Path: dataStr(d, "task"), Title: dataStr(d, "task_title")}
		if p := dataStr(d, "step"); p != "" {
			ev.Step = &EventStep{Path: p, Title: dataStr(d, "step_title"), Owner: dataStr(d, "owner")}
		}
		ev.Actor, ev.ActorKind = dataStr(d, "actor"), dataStr(d, "actor_kind")
		if ev.Members == nil {
			ev.Members = []string{}
		}
		out = append(out, ev)
	}
	return out
}

// eventOf answers the event an entry maps to, with its type, members and
// reason, or false when it maps to none.
func eventOf(e Entry) (Event, bool) {
	d := e.Data
	actor := dataStr(d, "actor")
	switch e.Kind {
	case "step.ready":
		owner := dataStr(d, "owner")
		reason := "ready, unassigned"
		switch owner {
		case "":
		case KindHuman, KindAgent:
			reason = "ready, for any " + owner
		default:
			reason = "ready, for " + owner
		}
		ev := Event{Type: EventStepReady, Members: nonEmpty(owner), Reason: reason}
		eventRound(&ev, d)
		return ev, true
	case "step.asked":
		to := dataStrs(d, "to")
		return Event{Type: EventStepAsked, Members: to,
			Reason: fmt.Sprintf("%s asked %s", orClock(actor), strings.Join(to, ", "))}, true
	case "step.answered":
		asked := dataStr(d, "asked_by")
		return Event{Type: EventStepAnswered, Members: nonEmpty(asked),
			Reason: fmt.Sprintf("%s answered %s's ask", orClock(actor), asked)}, true
	case "attention.added", "attention.moved":
		// A moved item reaches its new member as an added one would.
		return Event{Type: EventAttentionAdded, Members: nonEmpty(dataStr(d, "member")),
			Reason: fmt.Sprintf("attention (%s): %s", dataStr(d, "reason_kind"), dataStr(d, "reason_text"))}, true
	case "step.wait_started":
		// A wait step or timer starting on its turn, so a watcher learns to
		// watch without asking Koll.
		kind := dataStr(d, "kind")
		if on, _ := d["on_turn"].(bool); !on || (kind != StepKindWait && kind != StepKindTimer) {
			break
		}
		owner := dataStr(d, "owner")
		reason := "waiting until " + shortTime(dataStr(d, "until"))
		if kind == StepKindWait {
			reason = fmt.Sprintf("waiting, next look %s, due %s", shortTime(dataStr(d, "until")), shortTime(dataStr(d, "due")))
		}
		ev := Event{Type: EventStepWaiting, Members: nonEmpty(owner), Reason: reason}
		eventRound(&ev, d)
		return ev, true
	case "step.pushed_back":
		// To the round's ready owners, and the driver, who hears of every
		// no and so can tell when rounds do not end.
		number, round := dataInt(d, "number"), dataInt(d, "round")
		reason := fmt.Sprintf("%s pushed back turn %d: held, for the driver %s to say what follows", orClock(actor), number, dataStr(d, "driver"))
		if added := dataStrs(d, "rework"); len(added) > 0 {
			steps := "1 step"
			if len(added) > 1 {
				steps = fmt.Sprintf("%d steps", len(added))
			}
			reason = fmt.Sprintf("%s pushed back turn %d: round %d, with %s in front of it", orClock(actor), number, round, steps)
		}
		ev := Event{Type: EventStepPushedBack, Members: dataStrs(d, "members"), Reason: reason}
		ev.Round = &EventRound{Gate: dataStr(d, "step"), Number: round}
		ev.PushedBack = &EventPushedBack{By: actor, Note: dataStr(d, "note"), CommentID: int64(dataInt(d, "comment_id"))}
		if at := parseDataTime(dataStr(d, "pushed_back_at")); at != nil {
			ev.PushedBack.At = *at
		}
		return ev, true
	case "step.overdue":
		reason := "past its due, " + shortTime(dataStr(d, "due"))
		if dataStr(d, "wait_flavor") == FlavorAsk {
			reason = fmt.Sprintf("the ask to %s is past its due, %s", strings.Join(dataStrs(d, "to"), ", "), shortTime(dataStr(d, "due")))
		}
		return Event{Type: EventStepOverdue, Members: dataStrs(d, "told"), Reason: reason}, true
	case "task.state_changed":
		return Event{Type: EventTaskStateChanged, Members: nonEmpty(dataStr(d, "driver")),
			Reason: fmt.Sprintf("changed from %s to %s", stateWord(dataStr(d, "from")), stateWord(dataStr(d, "to"))) + asOf(dataStr(d, "at"))}, true
	}
	if b, _ := d["human_owned_by_agent"].(bool); b {
		owners := dataStrs(d, "human_owners")
		if len(owners) == 0 {
			owners = nonEmpty(dataStr(d, "owner"))
		}
		verb := map[string]string{
			"step.added": "added", "step.edited": "changed", "step.field_set": "set a field of",
			"step.completed": "completed", "step.dropped": "dropped",
		}[e.Kind]
		if verb == "" {
			verb = "changed"
		}
		ev := Event{Type: EventStepHumanOwnedChanged, Members: owners,
			Reason: fmt.Sprintf("%s %s a step owned by %s", orClock(actor), verb, strings.Join(owners, ", "))}
		if e.Kind == "step.dropped" {
			if in := dataStrs(d, "instead"); len(in) > 0 {
				ev.Instead = in
			}
		}
		return ev, true
	}
	return Event{}, false
}

func orClock(actor string) string {
	if actor == "" {
		return "the clock"
	}
	return actor
}

func dataStr(d map[string]any, k string) string {
	s, _ := d[k].(string)
	return s
}

// dataStrs reads a list of strings, as a command wrote it or as JSON read
// it back.
func dataStrs(d map[string]any, k string) []string {
	switch v := d[k].(type) {
	case []string:
		return append([]string{}, v...)
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return []string{}
}

// dataInt reads a number, as a command wrote it or as JSON read it back.
func dataInt(d map[string]any, k string) int {
	switch v := d[k].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func nonEmpty(s string) []string {
	if s == "" {
		return []string{}
	}
	return []string{s}
}
