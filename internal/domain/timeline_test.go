package domain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/boivie/koll/internal/store"
)

// strip writes a timeline one segment a line: its kind, how long, and the
// slugs of the steps that made it so, each with "@n" when it was in round n.
func strip(tl Timeline, slugs map[int64]string) []string {
	out := make([]string, len(tl.Segments))
	for i, s := range tl.Segments {
		names := make([]string, len(s.Steps))
		for j, x := range s.Steps {
			names[j] = slugs[x.ID]
			if x.Round > 0 {
				names[j] += fmt.Sprintf("@%d", x.Round)
			}
		}
		out[i] = strings.TrimSpace(fmt.Sprintf("%s %s %s", s.Kind, s.To.Sub(s.From), strings.Join(names, ",")))
	}
	return out
}

func (w *world) timeline(ref TaskRef) (Timeline, map[int64]string) {
	w.t.Helper()
	v, err := w.s.TaskTime(w.ctx, w.victor, ref)
	w.must(err)
	slugs := map[int64]string{}
	for id, s := range v.Steps {
		slugs[id] = s.Slug
	}
	return v.Timeline, slugs
}

func wantStrip(t *testing.T, tl Timeline, slugs map[int64]string, want ...string) {
	t.Helper()
	if got := strip(tl, slugs); !slices.Equal(got, want) {
		t.Fatalf("strip:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// Work beats an ask, an ask beats the world, the world beats a queue, and
// a queue is a ready work step nobody holds. The strip ends when the task
// is done.
func TestTimeline_Precedence(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	start := w.clock.Now()
	a := w.addStep(ref, NewStep{Title: "Buy paint", Owner: "victor"})
	b := w.addStep(ref, NewStep{Title: "Paint the fence", Owner: "victor", After: []string{a.Name}})
	hour := time.Hour

	w.clock.Advance(hour)
	w.must(w.s.ClaimStep(w.ctx, w.victor, a))
	w.clock.Advance(hour)
	wait := w.addStep(ref, NewStep{Title: "Weather clears", Kind: StepKindWait, Within: "3d", Owner: "victor"})
	w.clock.Advance(hour)
	w.must(w.s.AskStep(w.ctx, w.victor, b, Ask{To: []string{"pm"}, Prompt: "Which colour?"}))
	w.clock.Advance(hour)
	w.must(w.s.CompleteStep(w.ctx, w.victor, a, nil))
	w.clock.Advance(hour / 2)
	w.must(w.s.AnswerStep(w.ctx, w.pm, b, "Green"))
	w.clock.Advance(hour)
	w.must(w.s.CompleteStep(w.ctx, w.victor, wait, nil))

	tl, slugs := w.timeline(ref)
	if since := tl.ReadySince; len(since) != 1 || !since[idOf(slugs, b.Name)].Equal(start.Add(4*hour+hour/2)) {
		t.Fatalf("ready since %v", since)
	}
	w.clock.Advance(2 * hour)
	w.must(w.s.ClaimStep(w.ctx, w.victor, b))
	w.clock.Advance(hour)
	w.must(w.s.CompleteStep(w.ctx, w.victor, b, nil))
	w.clock.Advance(hour)
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskDone, "", ""))
	w.clock.Advance(5 * hour)

	tl, slugs = w.timeline(ref)
	wantStrip(t, tl, slugs,
		"queue 1h0m0s buy-paint",
		"work 3h0m0s buy-paint",
		"ask 30m0s paint-the-fence",
		"world 1h0m0s weather-clears",
		"queue 2h0m0s paint-the-fence",
		"work 1h0m0s paint-the-fence",
		"nothing 1h0m0s",
	)
	if !tl.Ended || !tl.From.Equal(start) || !tl.To.Equal(start.Add(9*hour+hour/2)) {
		t.Fatalf("from %v to %v, ended %v", tl.From, tl.To, tl.Ended)
	}
	if tl.Totals[TimeWork] != 4*hour || tl.Totals[TimeQueue] != 3*hour || tl.Totals[TimeAsk] != hour/2 ||
		tl.Totals[TimeWorld] != hour || tl.Totals[TimeNothing] != hour {
		t.Fatalf("totals %v", tl.Totals)
	}
	if len(tl.ReadySince) != 0 {
		t.Fatalf("ready since %v on a done task", tl.ReadySince)
	}
}

// A task marked done days late can say when it really finished, even after
// a close at the wrong time and a reopening: the strip ends then, cutting
// those and a step still held, and the change is still dated now.
func TestTimeline_DoneAsOfEarlier(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	a := w.addStep(ref, NewStep{Title: "Paint the fence", Owner: "victor"})
	w.must(w.s.ClaimStep(w.ctx, w.victor, a))
	w.clock.Advance(2 * time.Hour)
	finished := w.clock.Now()
	w.clock.Advance(72 * time.Hour)

	at := finished.UTC().Format(time.RFC3339)
	wantCode(t, w.s.SetTaskState(w.ctx, w.victor, ref, TaskOnHold, "", at), CodeInvalid)
	wantCode(t, w.s.SetTaskState(w.ctx, w.victor, ref, TaskDone, "", w.clock.Now().Add(time.Hour).UTC().Format(time.RFC3339)), CodeInvalid)
	wantCode(t, w.s.SetTaskState(w.ctx, w.victor, ref, TaskDone, "", finished.Add(-3*time.Hour).UTC().Format(time.RFC3339)), CodeInvalid)
	// Closed now by mistake, then reopened to put it right.
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskDone, "", ""))
	w.clock.Advance(time.Hour)
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskActive, "", ""))
	w.clock.Advance(time.Hour)
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskDone, "", at))

	tl, slugs := w.timeline(ref)
	wantStrip(t, tl, slugs, "work 2h0m0s paint-the-fence")
	if !tl.Ended || !tl.To.Equal(finished) {
		t.Fatalf("to %v, ended %v; want %v", tl.To, tl.Ended, finished)
	}
	h, err := w.s.TaskHistory(w.ctx, w.victor, ref, 0, MaxHistoryLimit)
	w.must(err)
	last := h.Entries[len(h.Entries)-1]
	if last.Kind != "task.state_changed" || !last.At.Equal(w.clock.Now()) || !strings.HasSuffix(last.Text, ", as of "+at) {
		t.Fatalf("last entry %+v", last)
	}

}

func idOf(slugs map[int64]string, slug string) int64 {
	for id, s := range slugs {
		if s == slug {
			return id
		}
	}
	return 0
}

// Time on hold is nothing, and a step ready again when the task is active
// again is in a queue from then.
func TestTimeline_OnHoldIsNothing(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	a := w.addStep(ref, NewStep{Title: "Buy paint", Owner: "victor"})
	w.clock.Advance(time.Hour)
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskOnHold, "rain", ""))
	w.clock.Advance(2 * time.Hour)
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskActive, "", ""))
	back := w.clock.Now()
	w.clock.Advance(3 * time.Hour)

	tl, slugs := w.timeline(ref)
	wantStrip(t, tl, slugs, "queue 1h0m0s buy-paint", "nothing 2h0m0s", "queue 3h0m0s buy-paint")
	if tl.Ended || !tl.To.Equal(w.clock.Now()) || !tl.ReadySince[idOf(slugs, a.Name)].Equal(back) {
		t.Fatalf("to %v, ended %v, ready since %v", tl.To, tl.Ended, tl.ReadySince)
	}
}

// A step stops being ready, with no entry of its own, when a step it comes
// after is reopened.
func TestTimeline_Reopened(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	a := w.addStep(ref, NewStep{Title: "Buy paint", Owner: "victor"})
	w.addStep(ref, NewStep{Title: "Paint the fence", Owner: "victor", After: []string{a.Name}})
	w.must(w.s.CompleteStep(w.ctx, w.victor, a, nil))
	w.clock.Advance(time.Hour)
	w.must(w.s.ReopenStep(w.ctx, w.victor, a, "wrong colour"))
	w.clock.Advance(time.Hour)
	w.must(w.s.ClaimStep(w.ctx, w.victor, a))
	w.clock.Advance(time.Hour)
	w.must(w.s.ReleaseStep(w.ctx, w.victor, a))
	w.clock.Advance(time.Hour)

	tl, slugs := w.timeline(ref)
	wantStrip(t, tl, slugs,
		"queue 2h0m0s paint-the-fence,buy-paint",
		"work 1h0m0s buy-paint",
		"queue 1h0m0s buy-paint",
	)
	if len(tl.ReadySince) != 1 {
		t.Fatalf("ready since %v", tl.ReadySince)
	}
}

// koll wait on a held work step lets it go: the wait step it adds is the
// world, then the step is in a queue until claimed again.
func TestTimeline_WaitOnAHeldStep(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	a := w.addStep(ref, NewStep{Title: "Buy paint", Owner: "victor"})
	w.must(w.s.ClaimStep(w.ctx, w.victor, a))
	w.clock.Advance(time.Hour)
	_, err := w.s.WaitStep(w.ctx, w.victor, a, WaitSpec{On: "The shop opens", Until: "+2h"})
	w.must(err)
	w.clock.Advance(3 * time.Hour)
	w.must(w.s.CompleteStep(w.ctx, w.victor, SectionRef{Board: ref.Board, Task: ref.Task, Name: "the-shop-opens"}, nil))
	w.clock.Advance(time.Hour)

	tl, slugs := w.timeline(ref)
	wantStrip(t, tl, slugs, "work 1h0m0s buy-paint", "world 3h0m0s the-shop-opens", "queue 1h0m0s buy-paint")
}

// History from before waits were steps: a work step paused in place is
// the world until the migration moves its pause to a wait step of its own,
// which is the world until it is done.
func TestTimeline_PausesFromBeforeWaitSteps(t *testing.T) {
	t0 := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	h := func(n float64) time.Time { return t0.Add(time.Duration(n * float64(time.Hour))) }
	ev := func(at time.Time, step int64, kind string, clock bool, data map[string]any) timeEvent {
		if data == nil {
			data = map[string]any{}
		}
		return timeEvent{At: at, Step: step, Kind: kind, Clock: clock, Data: data}
	}
	const x, y = 1, 2
	events := []timeEvent{
		ev(h(0), 0, "task.created", false, map[string]any{"state": "active"}),
		ev(h(0), x, "step.added", false, nil),
		ev(h(0), x, "step.ready", false, nil),
		ev(h(1), x, "step.claimed", false, nil),
		ev(h(2), x, "step.wait_started", false, map[string]any{"waiting_on": "the shop", "claimed_by": "victor"}),
		ev(h(5), y, "step.added", true, map[string]any{"kind": "wait"}),
		ev(h(5), x, "step.edited", true, map[string]any{"changed": []any{"after"}, "after": []any{"house/paint/x-wait"}, "state_before": "waiting"}),
		ev(h(7), y, "step.completed", false, nil),
		ev(h(7), x, "step.ready", false, nil),
		ev(h(8), x, "step.claimed", false, nil),
		ev(h(9), x, "step.completed", false, nil),
	}
	steps := []store.Step{
		{ID: x, Slug: "x", Kind: StepKindWork, State: StepDone},
		{ID: y, Slug: "x-wait", Kind: StepKindWait, State: StepDone},
	}
	tl := timeline(t0, events, steps, []store.After{{StepID: x, AfterID: y}}, nil, h(10))
	wantStrip(t, tl, map[int64]string{x: "x", y: "x-wait"},
		"queue 1h0m0s x",
		"work 1h0m0s x",
		"world 5h0m0s x,x-wait",
		"queue 1h0m0s x",
		"work 1h0m0s x",
		"nothing 1h0m0s",
	)
}

// A pushback ends the gate's turn, and the gate's turns are told apart by
// the round each was in; the rework is in the round the no opened. A step
// never pushed back carries no round.
func TestTimeline_RoundsOfAGate(t *testing.T) {
	w := newWorld(t)
	ref, s := prTask(w)
	hour := time.Hour
	w.must(w.s.ClaimStep(w.ctx, w.pm, s["write-the-code"]))
	w.clock.Advance(hour)
	w.must(w.s.CompleteStep(w.ctx, w.pm, s["write-the-code"], nil))
	w.must(w.s.CompleteStep(w.ctx, w.victor, s["send-pr-for-review"], nil))
	w.clock.Advance(2 * hour)
	w.pushback(w.victor, s["pr-approved"], PushbackSpec{Note: "Changes requested"})
	rework := w.stepIn(ref, "address-the-review")
	w.clock.Advance(hour)
	w.must(w.s.ClaimStep(w.ctx, w.pm, rework))
	w.clock.Advance(hour)
	w.must(w.s.CompleteStep(w.ctx, w.pm, rework, nil))
	w.clock.Advance(3 * hour)
	w.pushback(w.victor, s["pr-approved"], PushbackSpec{Note: "Still not right",
		Rework: &[]ReworkStep{{Title: "Address the review", Owner: "pm"}}})
	w.must(w.s.CompleteStep(w.ctx, w.pm, w.stepIn(ref, "address-the-review-2"), nil))
	w.clock.Advance(hour)
	w.must(w.s.CompleteStep(w.ctx, w.victor, s["pr-approved"], nil))
	w.clock.Advance(hour)

	tl, slugs := w.timeline(ref)
	wantStrip(t, tl, slugs,
		"work 1h0m0s write-the-code",
		"world 2h0m0s pr-approved@1",
		"queue 1h0m0s address-the-review@2",
		"work 1h0m0s address-the-review@2",
		"world 3h0m0s pr-approved@2",
		"world 1h0m0s pr-approved@3",
		"queue 1h0m0s merge-pr",
	)
}
