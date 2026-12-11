package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// Past its due a wait step is open for its owner to look, shown late, and
// reported once per due: step.overdue, and, when its owner is not a
// person, an overdue Attention item for the driver, cleared when the due
// moves later or the step finishes.
func TestWaitStep_PastItsDue(t *testing.T) {
	w := newWorld(t)
	w.subscribe(nil, []string{EventStepWaiting, EventStepOverdue})
	ref := w.task("Ship")
	pr := w.addStep(ref, NewStep{Title: "PR merged", Kind: StepKindWait, Owner: "pm", Within: "3d"})
	quotes := w.addStep(ref, NewStep{Title: "Quotes in", Kind: StepKindWait, Owner: "victor", Within: "3d"})
	if evs := w.outbox(0); len(evs) != 2 || evs[0].events[0].Type != EventStepWaiting ||
		!slices.Equal(evs[0].events[0].Members, []string{"pm"}) {
		t.Fatalf("waiting events %+v", evs)
	}
	n := w.outboxLen()

	w.clock.Advance(3*24*time.Hour + time.Minute)
	if got, err := w.s.ExpireDueWaits(w.ctx); err != nil || got != 2 {
		t.Fatalf("expired %d, %v", got, err)
	}
	hs := filterKind(w.history(ref), "step.overdue")
	if len(hs) != 2 || hs[0].data["actor"] != nil || !slices.Equal(anyStrings(hs[0].data["told"]), []string{"pm", "victor"}) ||
		!slices.Equal(anyStrings(hs[1].data["told"]), []string{"victor"}) {
		t.Fatalf("overdue %+v", hs)
	}
	// The agent's wait puts it to the driver; the person's does not.
	if got := w.openAttention(ref); !slices.Equal(got, []string{"victor:overdue"}) {
		t.Fatalf("attention %v", got)
	}
	var evs []Event
	for _, d := range w.outbox(n) {
		evs = append(evs, d.events...)
	}
	if !slices.Equal(types(evs), []string{EventStepOverdue, EventStepOverdue}) {
		t.Fatalf("events %v", types(evs))
	}
	q, err := w.s.Queue(w.ctx, w.victor)
	w.must(err)
	for _, it := range q {
		if it.Kind == QueueReady && (it.Step != "quotes-in" || !it.Overdue) {
			t.Fatalf("victor's look %+v", it)
		}
	}

	// Once per due: nothing more however often it runs.
	w.clock.Advance(time.Hour)
	if got, err := w.s.ReportOverdue(w.ctx); err != nil || got != 0 {
		t.Fatalf("reported %d again, %v", got, err)
	}
	wantCode(t, w.waitStep(w.pm, pr, WaitSpec{Note: "still in review"}), CodeConflict)

	// Moving the due later clears the driver's item and arms it again.
	w.must(w.waitStep(w.pm, pr, WaitSpec{Due: "+1d", Note: "review tomorrow"}))
	if got := w.openAttention(ref); len(got) != 0 {
		t.Fatalf("attention after the due moved %v", got)
	}
	w.clock.Advance(25 * time.Hour)
	_, err = w.s.ExpireDueWaits(w.ctx)
	w.must(err)
	if got := w.openAttention(ref); !slices.Equal(got, []string{"victor:overdue"}) {
		t.Fatalf("attention at the new due %v", got)
	}
	if hs := filterKind(w.history(ref), "step.overdue"); len(hs) != 3 {
		t.Fatalf("%d overdue entries", len(hs))
	}
	// The watcher sees the event late and completes the step: the item goes.
	w.must(w.s.CompleteStep(w.ctx, w.pm, pr, nil))
	if got := w.openAttention(ref); len(got) != 0 {
		t.Fatalf("attention after completing %v", got)
	}
	w.must(w.s.CompleteStep(w.ctx, w.victor, quotes, nil))
}

// A wait step on a task on hold is not reported; it is once the task is
// active again. A due moved into the past through an edit is reported in
// the same command.
func TestWaitStep_OverdueOnActiveTasksOnly(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Ship")
	pr := w.addStep(ref, NewStep{Title: "PR merged", Kind: StepKindWait, Owner: "pm", Within: "1d"})
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskOnHold, "", ""))
	w.clock.Advance(2 * 24 * time.Hour)
	_, err := w.s.ExpireDueWaits(w.ctx)
	w.must(err)
	if got, err := w.s.ReportOverdue(w.ctx); err != nil || got != 0 {
		t.Fatalf("reported %d on hold, %v", got, err)
	}
	if _, ok, _ := w.s.NextWaitUntil(w.ctx); ok {
		t.Fatal("the scheduler would wake for a task on hold")
	}
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskActive, "", ""))
	if hs := filterKind(w.history(ref), "step.overdue"); len(hs) != 1 {
		t.Fatalf("%d overdue entries", len(hs))
	}
	// The driver's write on the task clears the item.
	_, err = w.s.AddComment(w.ctx, w.victor, ref, NewComment{Body: "looking"})
	w.must(err)
	if got := w.openAttention(ref); slices.Contains(got, "victor:overdue") {
		t.Fatalf("attention %v", got)
	}
	// Reopened, it is reported again at its next due.
	w.must(w.s.CompleteStep(w.ctx, w.pm, pr, nil))
	w.must(w.s.ReopenStep(w.ctx, w.victor, pr, ""))
	if sv := w.stepView(pr); sv.Step.State != StepWaiting || sv.Step.OverdueAt != nil {
		t.Fatalf("reopened %+v", sv.Step)
	}
}

// An ask is due in two days unless given a due. Past it the ask stays in
// the queues of those asked, shown late, is reported once, and the driver
// gets an overdue item unless they were asked, by name or in a pool. The
// answer is taken whenever it comes, and clears the item.
func TestAsk_Due(t *testing.T) {
	w := newWorld(t)
	w.subscribe(nil, []string{EventStepOverdue})
	ref := w.task("Paint") // driven by victor
	colour := w.step(ref, "Colour")
	budget := w.step(ref, "Budget")
	permit := w.step(ref, "Permit")
	wantCode(t, w.s.AskStep(w.ctx, w.victor, colour, Ask{To: []string{"pm"}, Prompt: "?", Due: "2027-02-01"}), CodeInvalid)
	w.must(w.s.AskStep(w.ctx, w.victor, colour, Ask{To: []string{"pm"}, Prompt: "Which colour?"}))
	w.must(w.s.AskStep(w.ctx, w.pm, budget, Ask{To: []string{"victor"}, Prompt: "Budget?", Due: "+1d"}))
	_, err := w.s.AddComment(w.ctx, w.pm, ref, NewComment{Body: "@victor do we need a permit?", Step: permit.Name, PauseAsAsk: true})
	w.must(err)
	start := w.clock.Now()
	if wt := w.waitOf(colour); wt.Due == nil || !wt.Due.Equal(start.AddDate(0, 0, 2)) {
		t.Fatalf("default due %+v", wt)
	}
	if wt := w.waitOf(permit); wt.Due == nil || !wt.Due.Equal(start.AddDate(0, 0, 2)) {
		t.Fatalf("a comment's ask %+v", wt)
	}
	if h := lastOf(w.history(ref), "step.asked"); h.data["due"] == nil {
		t.Fatalf("history %+v", h.data)
	}
	if next, ok, _ := w.s.NextWaitUntil(w.ctx); !ok || !next.Equal(start.AddDate(0, 0, 1)) {
		t.Fatalf("next %v %v", next, ok)
	}
	n := w.outboxLen()

	// The driver was asked about the budget: no item for them.
	w.clock.Advance(25 * time.Hour)
	if got, err := w.s.ReportOverdue(w.ctx); err != nil || got != 1 {
		t.Fatalf("reported %d, %v", got, err)
	}
	if got := w.openAttention(ref); slices.Contains(got, "victor:overdue") {
		t.Fatalf("attention %v", got)
	}
	q, err := w.s.Queue(w.ctx, w.victor)
	w.must(err)
	if len(q) == 0 || q[0].Kind != QueueAsk || q[0].Step != budget.Name || !q[0].Overdue {
		t.Fatalf("victor's queue %+v", q)
	}

	// The ask to pm is not the driver's: victor hears of it.
	w.clock.Advance(24 * time.Hour)
	if got, err := w.s.ReportOverdue(w.ctx); err != nil || got != 1 {
		t.Fatalf("reported %d, %v", got, err)
	}
	if got := w.openAttention(ref); !slices.Contains(got, "victor:overdue") {
		t.Fatalf("attention %v", got)
	}
	hs := filterKind(w.history(ref), "step.overdue")
	if len(hs) != 3 || !slices.Equal(anyStrings(hs[0].data["told"]), []string{"victor"}) ||
		!slices.Equal(anyStrings(hs[1].data["told"]), []string{"pm", "victor"}) || hs[1].data["wait_flavor"] != FlavorAsk {
		t.Fatalf("overdue %+v", hs)
	}
	var evs []Event
	for _, d := range w.outbox(n) {
		evs = append(evs, d.events...)
	}
	if len(evs) != 3 || evs[1].Type != EventStepOverdue || !slices.Equal(evs[1].Members, []string{"pm", "victor"}) {
		t.Fatalf("events %+v", evs)
	}
	if got, err := w.s.ReportOverdue(w.ctx); err != nil || got != 0 {
		t.Fatalf("reported again %d, %v", got, err)
	}
	// The answer is taken late, and the item goes.
	w.must(w.s.AnswerStep(w.ctx, w.pm, colour, "Red"))
	if got := w.openAttention(ref); slices.Contains(got, "victor:overdue") {
		t.Fatalf("attention after the answer %v", got)
	}
}

// A wait step whose look has come stays on the Waiting radar, for everyone
// and in its owner's --mine, until it is done or waits again: overdue once
// past its due, with when its turn came and when the look did.
func TestWaiting_LookDue(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Ship")
	pr := w.addStep(ref, NewStep{Title: "PR merged", Kind: StepKindWait, Owner: "pm", Within: "3d", Every: "1d"})
	started := w.clock.Now().UTC()

	find := func(items []WaitingItem) *WaitingItem {
		for i := range items {
			if items[i].Step == pr.Name {
				return &items[i]
			}
		}
		return nil
	}
	items, err := w.s.Waiting(w.ctx, w.victor, false)
	w.must(err)
	if it := find(items); it == nil || it.LookDue || it.Until == nil || it.StartedAt == nil || !it.StartedAt.Equal(started) {
		t.Fatalf("waiting %+v", it)
	}

	// Its first look: due a look, not late.
	w.clock.Advance(24*time.Hour + time.Minute)
	_, err = w.s.ExpireDueWaits(w.ctx)
	w.must(err)
	looked := w.clock.Now().UTC()
	for _, who := range []struct {
		actor Actor
		mine  bool
	}{{w.victor, false}, {w.pm, false}, {w.pm, true}} {
		items, err := w.s.Waiting(w.ctx, who.actor, who.mine)
		w.must(err)
		it := find(items)
		if it == nil || !it.LookDue || it.Overdue || it.Until != nil || it.Owner != "pm" || it.StepKind != StepKindWait ||
			!it.Since.Equal(looked) || it.StartedAt == nil || !it.StartedAt.Equal(started) {
			t.Fatalf("look due (mine %v) %+v", who.mine, it)
		}
	}
	if mine, err := w.s.Waiting(w.ctx, w.victor, true); err != nil || find(mine) != nil {
		t.Fatalf("victor's own %+v, %v", mine, err)
	}

	// Past its due: still there, overdue.
	w.clock.Advance(3 * 24 * time.Hour)
	_, err = w.s.ReportOverdue(w.ctx)
	w.must(err)
	items, err = w.s.Waiting(w.ctx, w.victor, false)
	w.must(err)
	if it := find(items); it == nil || !it.LookDue || !it.Overdue {
		t.Fatalf("overdue %+v", it)
	}

	// Not yet with a new due: waiting again, with a next look.
	w.must(w.waitStep(w.pm, pr, WaitSpec{Due: "+2d", Note: "in review"}))
	items, err = w.s.Waiting(w.ctx, w.victor, false)
	w.must(err)
	if it := find(items); it == nil || it.LookDue || it.Overdue || it.Until == nil {
		t.Fatalf("waiting again %+v", it)
	}
	w.must(w.s.CompleteStep(w.ctx, w.pm, pr, nil))
	items, err = w.s.Waiting(w.ctx, w.victor, false)
	w.must(err)
	if it := find(items); it != nil {
		t.Fatalf("done, still listed %+v", it)
	}
}

// A wait step's waits say how each began: its turn's by nobody (history
// has the clock start it, not whoever finished the step before), and each
// "not yet" as a look, with the due it moved. Past its due the step reads
// as overdue, and the driver's item names the commands that settle it.
func TestWaitStep_LooksAndTurn(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Ship")
	open := w.addStep(ref, NewStep{Title: "Open the PR", Owner: "pm"})
	pr := w.addStep(ref, NewStep{Title: "PR merged", Kind: StepKindWait, Owner: "agent", Within: "1d", After: []string{open.Name}})
	w.must(w.s.CompleteStep(w.ctx, w.pm, open, nil))
	hs := filterKind(w.history(ref), "step.wait_started")
	if len(hs) != 1 || hs[0].data["actor"] != nil {
		t.Fatalf("turn's wait started by %+v", hs)
	}

	w.clock.Advance(25 * time.Hour)
	_, err := w.s.ExpireDueWaits(w.ctx)
	w.must(err)
	if v := w.stepView(pr); !v.Overdue {
		t.Fatalf("not overdue %+v", v)
	}
	path := "house/ship/" + pr.Name
	if v := w.view(ref); len(v.Attention) != 1 ||
		!strings.Contains(v.Attention[0].ReasonText, "koll complete "+path) ||
		!strings.Contains(v.Attention[0].ReasonText, "koll wait "+path+" --due") ||
		!strings.Contains(v.Attention[0].ReasonText, "koll step edit "+path+" --owner") {
		t.Fatalf("attention %+v", v.Attention)
	}
	due := *w.stepView(pr).Step.Due
	w.must(w.waitStep(w.pm, pr, WaitSpec{Due: "+2d", Note: "CI red, fix pushed"}))
	w.must(w.waitStep(w.pm, pr, WaitSpec{Until: "+1h", Note: "CI green, in review"}))

	d, err := w.s.StepDetail(w.ctx, w.victor, pr)
	w.must(err)
	if d.Step.Overdue || len(d.Waits) != 3 {
		t.Fatalf("detail %+v", d)
	}
	turn, moved, look := d.Waits[0], d.Waits[1], d.Waits[2]
	if !turn.Turn || turn.Look {
		t.Fatalf("turn's wait %+v", turn)
	}
	if moved.Turn || !moved.Look || moved.CreatedBy != "pm" || moved.Prompt != "CI red, fix pushed" ||
		moved.DueBefore == nil || !moved.DueBefore.Equal(due) || moved.DueMoved == nil || !moved.DueMoved.After(due) {
		t.Fatalf("look that moved the due %+v", moved)
	}
	if !look.Look || look.DueBefore != nil || look.DueMoved != nil || look.ResolvedAt != nil {
		t.Fatalf("current look %+v", look)
	}
	// The plan says so too, for a list that shows when it was last looked at.
	if v := w.stepView(pr); v.Wait == nil || !v.Wait.Look {
		t.Fatalf("plan's wait %+v", v.Wait)
	}
}
