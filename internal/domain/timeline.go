package domain

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/boivie/koll/internal/store"
)

// What a task was doing at a moment, in order of precedence: someone held
// a step (work); a step was paused on an ask; a wait step or timer was
// waiting on the outside world or the clock (world); a work step was ready
// and nobody held it (queue); or none of these (nothing). A task that is
// not active is doing nothing, whatever its steps were doing.
const (
	TimeWork    = "work"
	TimeAsk     = "ask"
	TimeWorld   = "world"
	TimeQueue   = "queue"
	TimeNothing = "nothing"
)

// TimeKinds lists what a task can be doing, by precedence.
var TimeKinds = []string{TimeWork, TimeAsk, TimeWorld, TimeQueue, TimeNothing}

// TimeSegment is a stretch of a task's time spent one way.
type TimeSegment struct {
	Kind     string
	From, To time.Time
	Steps    []TimeStep // the steps that made it so; none for nothing
}

// TimeStep is a step in a stretch of time, and the round it was in then.
// A gate's turns are told apart by round, its turn n ending round n, once
// it has been pushed back; a step in a round has that round. Round is 0
// for any other step.
type TimeStep struct {
	ID    int64
	Round int
}

// Timeline is where a task's time went, from its creation to now, or to
// when it was finished (Ended).
type Timeline struct {
	From, To time.Time
	Ended    bool
	Segments []TimeSegment
	Totals   map[string]time.Duration
	// ReadySince is, for each work step ready and unclaimed now, since when:
	// how long it has been in a queue.
	ReadySince map[int64]time.Time
}

// TaskTimeView is a task's timeline with its steps, to name them.
type TaskTimeView struct {
	Board    store.Board
	Task     store.Task
	Steps    map[int64]store.Step
	Timeline Timeline
}

// TaskTime answers where the time of a task on one of the caller's boards
// went.
func (s *Service) TaskTime(ctx context.Context, actor Actor, ref TaskRef) (TaskTimeView, error) {
	p, err := s.readPlan(ctx, actor, ref)
	if err != nil {
		return TaskTimeView{}, err
	}
	rows, err := s.store.HistoryForTask(ctx, p.task.ID)
	if err != nil {
		return TaskTimeView{}, err
	}
	links, err := s.store.AfterLinks(ctx, p.task.ID)
	if err != nil {
		return TaskTimeView{}, err
	}
	events := make([]timeEvent, 0, len(rows))
	for _, r := range rows {
		if !timeKinds[r.Kind] {
			continue
		}
		var d map[string]any
		if err := json.Unmarshal(r.Data, &d); err != nil {
			return TaskTimeView{}, err
		}
		events = append(events, timeEvent{At: r.At, Step: r.StepID.V, Kind: r.Kind, Clock: !r.ActorID.Valid, Data: d})
	}
	v := TaskTimeView{Board: p.board, Task: p.task, Steps: map[int64]store.Step{}}
	steps := make([]store.Step, 0, len(p.steps))
	inRound := map[int64]int{}
	for _, sv := range p.steps {
		steps = append(steps, sv.Step)
		v.Steps[sv.Step.ID] = sv.Step
		if sv.Round != nil {
			inRound[sv.Step.ID] = sv.Round.Number
		}
	}
	v.Timeline = timeline(p.task.CreatedAt, events, steps, links, inRound, s.clock.Now())
	return v, nil
}

// timeKinds are the history entries that change what a task is doing.
var timeKinds = map[string]bool{
	"task.created": true, "task.state_changed": true,
	"step.added": true, "step.edited": true, "step.ready": true,
	"step.claimed": true, "step.released": true, "step.completed": true, "step.dropped": true, "step.reopened": true,
	"step.asked": true, "step.answered": true, "step.resumed": true,
	"step.wait_started": true, "step.looked": true, "step.wait_expired": true,
	"step.pushed_back": true,
}

// timeEvent is a history entry, as the timeline reads it.
type timeEvent struct {
	At    time.Time
	Step  int64
	Kind  string
	Clock bool // nobody made it: the clock, or a migration
	Data  map[string]any
}

// stepTime is what one step was doing as the timeline replays history.
type stepTime struct {
	running  bool // someone held it
	ask      bool // paused on an ask
	world    bool // waiting on the outside world or the clock, or a look due
	ready    bool // a work step, ready and unclaimed
	finished bool
	readyAt  time.Time
}

// timeline replays a task's history (oldest first) to find what it was
// doing at each moment, from created to now. History has an entry for each
// change that matters but one: a step that stops being ready gets none.
// Readiness is taken from step.ready, and it ends with whatever ends it
// that history does record: a claim, an ask, a wait, the step finishing,
// the task leaving active, a step it comes after reopened (by the links as
// they are now), or an edit making it come after a step not finished.
//
// A pushback ends the gate's turn as a reopen does, and the gate's
// stretches are labelled with the round of each turn: its turn n is round
// n, counted from the pushbacks replayed so far. A step in a round (inRound,
// by id) carries that round throughout.
//
// History from before waits were steps is read too: a work step paused in
// place on the world (step.wait_started with no wait kind) is the world
// until its wait ends, and the wait steps and timers the migration made
// from such pauses (added by nobody, already waiting) are the world from
// then on.
func timeline(created time.Time, events []timeEvent, steps []store.Step, links []store.After, inRound map[int64]int, now time.Time) Timeline {
	kind := map[int64]string{}
	bySlug := map[string]int64{}
	for _, s := range steps {
		kind[s.ID] = kindOf(s)
		bySlug[s.Slug] = s.ID
	}
	dependents := map[int64][]int64{}
	for _, l := range links {
		dependents[l.AfterID] = append(dependents[l.AfterID], l.StepID)
	}
	state := map[int64]*stepTime{}
	at := func(id int64) *stepTime {
		if state[id] == nil {
			state[id] = &stepTime{}
		}
		return state[id]
	}
	// A gate is a step that said no: only its turns are labelled, so a
	// step that was never pushed back reads as it always has.
	noes := map[int64]int{}
	for _, e := range events {
		if e.Kind == "step.pushed_back" {
			noes[e.Step]++
		}
	}
	turns := map[int64]int{} // by gate: its pushbacks replayed so far
	roundOf := func(id int64) int {
		if noes[id] > 0 {
			return turns[id] + 1
		}
		return inRound[id]
	}
	taskState := TaskActive
	var ended time.Time
	tl := Timeline{From: created}
	tl.mark(created, TimeNothing, nil)

	for _, e := range events {
		d := e.Data
		s := at(e.Step)
		k, ok := kind[e.Step]
		if !ok {
			if k = dataStr(d, "kind"); k == "" {
				k = StepKindWork
			}
		}
		switch e.Kind {
		case "task.created":
			if st := dataStr(d, "state"); st != "" {
				taskState = st
			}
		case "task.state_changed":
			taskState = dataStr(d, "to")
			ended = time.Time{}
			if taskState == TaskDone || taskState == TaskAbandoned {
				ended = e.At
				// Marked done late, saying when it really finished: the
				// timeline ends then, and what came after is cut.
				if t := parseDataTime(dataStr(d, "at")); t != nil {
					ended = *t
				}
			}
			if taskState != TaskActive {
				// Nothing is ready on a task that is not active; it gets
				// step.ready again when it is.
				for _, st := range state {
					st.ready = false
				}
			}
		case "step.added":
			if e.Clock && k != StepKindWork {
				s.world = true
			}
		case "step.edited":
			if _, held := d["claimed_by"]; held {
				// koll wait on a held step lets it go.
				s.running = false
			}
			if slices.Contains(dataStrs(d, "changed"), "after") {
				for _, p := range dataStrs(d, "after") {
					if a := state[bySlug[p[strings.LastIndex(p, "/")+1:]]]; a == nil || !a.finished {
						s.ready = false
					}
				}
			}
			if e.Clock && dataStr(d, "state_before") == StepWaiting {
				// The migration moved this step's pause to a step of its own.
				s.world = false
			}
		case "step.ready":
			s.ask = false
			switch k {
			case StepKindWork:
				s.ready, s.readyAt, s.world = true, e.At, false
			case StepKindWait:
				// Its look has come, or its due had passed at its turn: still
				// a wait on the world, for its owner to answer.
				s.world = true
			}
		case "step.claimed":
			s.running, s.ready, s.ask, s.world = true, false, false, false
		case "step.released":
			s.running = false
		case "step.completed", "step.dropped":
			*s = stepTime{finished: true}
		case "step.pushed_back":
			// Its turn ended in no: it waits for what is put in front of it,
			// and its next turn is in the round the no opened.
			*s = stepTime{}
			turns[e.Step]++
		case "step.reopened":
			*s = stepTime{}
			for _, id := range dependents[e.Step] {
				at(id).ready = false
			}
		case "step.asked":
			s.ask, s.running, s.ready = true, false, false
			if k == StepKindWork {
				s.world = false
			}
		case "step.answered":
			s.ask = false
		case "step.resumed":
			if s.ask {
				s.ask = false
			} else if k == StepKindWork {
				s.world = false
			}
		case "step.wait_started":
			s.world, s.running, s.ready = true, false, false
		case "step.looked":
			s.world = true
		case "step.wait_expired":
			if k == StepKindWork {
				s.world = false
			}
		}
		if taskState != TaskActive {
			tl.mark(e.At, TimeNothing, nil)
			continue
		}
		tk, ids := classify(state, kind)
		who := make([]TimeStep, len(ids))
		for i, id := range ids {
			who[i] = TimeStep{ID: id, Round: roundOf(id)}
		}
		tl.mark(e.At, tk, who)
	}

	end := now
	if !ended.IsZero() {
		end, tl.Ended = ended, true
	}
	tl.To = end
	tl.close(end)

	tl.ReadySince = map[int64]time.Time{}
	if taskState == TaskActive {
		for _, s := range steps {
			if st := state[s.ID]; st != nil && st.ready && s.Ready && s.State == StepOpen && kindOf(s) == StepKindWork {
				tl.ReadySince[s.ID] = st.readyAt
			}
		}
	}
	return tl
}

// classify says what a task whose steps are doing this is doing, and
// which steps make it so.
func classify(state map[int64]*stepTime, kind map[int64]string) (string, []int64) {
	ids := make([]int64, 0, len(state))
	for id := range state {
		if id != 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, tk := range TimeKinds[:4] {
		var who []int64
		for _, id := range ids {
			s := state[id]
			var is bool
			switch tk {
			case TimeWork:
				is = s.running
			case TimeAsk:
				is = s.ask
			case TimeWorld:
				is = s.world
			case TimeQueue:
				k, ok := kind[id]
				is = s.ready && !s.running && (!ok || k == StepKindWork)
			}
			if is {
				who = append(who, id)
			}
		}
		if len(who) > 0 {
			return tk, who
		}
	}
	return TimeNothing, nil
}

// mark says the task is doing k from t on. What it did for no time at
// all, between entries of one command, is forgotten; a stretch spent the
// same way goes on, gathering the steps that made it so, unless a step in
// it has moved on to another round: each of a gate's turns is a stretch of
// its own.
func (tl *Timeline) mark(t time.Time, k string, who []TimeStep) {
	n := len(tl.Segments)
	if n > 0 && !tl.Segments[n-1].From.Before(t) {
		tl.Segments = tl.Segments[:n-1]
		n--
	}
	if n > 0 && tl.Segments[n-1].Kind == k && !newRound(tl.Segments[n-1].Steps, who) {
		last := &tl.Segments[n-1]
		for _, x := range who {
			if !slices.Contains(last.Steps, x) {
				last.Steps = append(last.Steps, x)
			}
		}
		return
	}
	tl.Segments = append(tl.Segments, TimeSegment{Kind: k, From: t, Steps: who})
}

// newRound reports whether a step in who is in a later round than it was
// in steps.
func newRound(steps, who []TimeStep) bool {
	for _, x := range who {
		for _, y := range steps {
			if x.ID == y.ID && x.Round > y.Round {
				return true
			}
		}
	}
	return false
}

// close ends each stretch where the next begins and the last at end,
// dropping what begins after end, and sums the time of each kind. What the
// task is doing now is kept even if it has only just begun, so a reader can
// draw it on to its own now; a finished task's last stretch ends as it
// finishes.
func (tl *Timeline) close(end time.Time) {
	var out []TimeSegment
	for i, s := range tl.Segments {
		if s.From.After(end) || (s.From.Equal(end) && tl.Ended) {
			break
		}
		s.To = end
		if i+1 < len(tl.Segments) && tl.Segments[i+1].From.Before(end) {
			s.To = tl.Segments[i+1].From
		}
		out = append(out, s)
	}
	tl.Segments = out
	tl.Totals = map[string]time.Duration{}
	for _, k := range TimeKinds {
		tl.Totals[k] = 0
	}
	for _, s := range tl.Segments {
		tl.Totals[s.Kind] += s.To.Sub(s.From)
	}
}
