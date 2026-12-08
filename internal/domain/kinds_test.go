package domain

import (
	"slices"
	"testing"
	"time"
)

// addStep adds a step as victor and answers its reference.
func (w *world) addStep(ref TaskRef, ns NewStep) SectionRef {
	w.t.Helper()
	sl, err := w.s.AddStep(w.ctx, w.victor, ref, ns)
	w.must(err)
	return SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
}

func TestStepKinds_RefuseWhatTheyCannotHave(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	for name, ns := range map[string]NewStep{
		"unknown kind":           {Title: "x", Kind: "sleep"},
		"work with within":       {Title: "x", Within: "3d"},
		"work with every":        {Title: "x", Every: "1d"},
		"work with until":        {Title: "x", Until: "fri"},
		"wait without a due":     {Title: "x", Kind: StepKindWait},
		"wait with two dues":     {Title: "x", Kind: StepKindWait, Due: "fri", Within: "3d"},
		"wait with for":          {Title: "x", Kind: StepKindWait, Within: "3d", For: "1d"},
		"wait with a bad within": {Title: "x", Kind: StepKindWait, Within: "+3d"},
		"timer without an end":   {Title: "x", Kind: StepKindTimer},
		"timer with two ends":    {Title: "x", Kind: StepKindTimer, For: "2d", Until: "2027-05-01"},
		"timer with an owner":    {Title: "x", Kind: StepKindTimer, For: "2d", Owner: "victor"},
		"timer with fields":      {Title: "x", Kind: StepKindTimer, For: "2d", Fields: []FieldDef{{Key: "k"}}},
		"timer with every":       {Title: "x", Kind: StepKindTimer, For: "2d", Every: "1d"},
	} {
		_, err := w.s.AddStep(w.ctx, w.victor, ref, ns)
		if e, ok := AsError(err); !ok || e.Code != CodeInvalid {
			t.Errorf("%s: got %v, want invalid", name, err)
		}
	}
}

// A timer with nothing before it starts waiting as it is added, and the
// clock completes it at its due, making the step after it ready.
func TestTimer_PutsAStepOffUntilADate(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	timer := w.addStep(ref, NewStep{Title: "Not before May 1", Kind: StepKindTimer, Until: "2027-05-01"})
	paint := w.addStep(ref, NewStep{Title: "Paint the house", Owner: "victor", After: []string{timer.Name}})

	sv := w.stepView(timer)
	if sv.Step.State != StepWaiting || sv.Step.Kind != StepKindTimer || sv.Step.StartedAt == nil || sv.Wait == nil ||
		!sv.Wait.Until.Equal(time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("timer %+v, wait %+v", sv.Step, sv.Wait)
	}
	if h := lastOf(w.history(ref), "step.wait_started"); h.data["on_turn"] != true || h.data["kind"] != StepKindTimer {
		t.Fatalf("history %+v", h.data)
	}
	if w.stepView(paint).Step.Ready || w.view(ref).Task.Unattended {
		t.Fatal("the step after a waiting timer is ready, or the task has no turn")
	}
	wantCode(t, w.s.ClaimStep(w.ctx, w.victor, timer), CodeConflict)
	wantCode(t, w.s.ResumeStep(w.ctx, w.victor, timer), CodeConflict)
	wantCode(t, w.s.AskStep(w.ctx, w.victor, timer, Ask{To: []string{"pm"}, Prompt: "?"}), CodeConflict)
	wantCode(t, w.s.WaitStep(w.ctx, w.victor, timer, WaitSpec{On: "x"}), CodeConflict)

	w.clock.Advance(61 * 24 * time.Hour)
	if n, err := w.s.ExpireDueWaits(w.ctx); err != nil || n != 1 {
		t.Fatalf("expired %d, %v", n, err)
	}
	if sv := w.stepView(timer); sv.Step.State != StepDone || sv.Step.FinishedBy != 0 || sv.Wait != nil {
		t.Fatalf("timer after its due: %+v", sv.Step)
	}
	if !w.stepView(paint).Step.Ready {
		t.Fatal("the step after the timer is not ready")
	}
	rows, err := w.st.HistoryForTask(w.ctx, w.view(ref).Task.ID)
	w.must(err)
	var completed bool
	for _, r := range rows {
		if r.Kind == "step.completed" {
			completed = true
			if r.ActorID.Valid {
				t.Errorf("the clock's completion has an actor: %v", r.ActorID)
			}
		}
	}
	if !completed {
		t.Error("no step.completed")
	}
}

// A timer's for counts from its turn, not from when it was planned, and a
// timer whose due has passed when its turn comes is completed there and
// then, by the clock, in the command that brought the turn.
func TestTimer_CountsFromItsTurn(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	paint := w.addStep(ref, NewStep{Title: "Paint", Owner: "victor"})
	dries := w.addStep(ref, NewStep{Title: "Paint dries", Kind: StepKindTimer, For: "2d", After: []string{paint.Name}})
	soon := w.addStep(ref, NewStep{Title: "Not before noon", Kind: StepKindTimer, Until: "2027-03-01 12:00", After: []string{paint.Name}})
	second := w.addStep(ref, NewStep{Title: "Second coat", Owner: "victor", After: []string{dries.Name}})
	tidy := w.addStep(ref, NewStep{Title: "Tidy up", Owner: "victor", After: []string{soon.Name}})

	if sv := w.stepView(dries); sv.Step.State != StepOpen || sv.Step.StartedAt != nil || sv.Step.Due != nil {
		t.Fatalf("a timer before its turn: %+v", sv.Step)
	}
	w.clock.Advance(5 * time.Hour) // 14:00, past noon
	w.must(w.s.CompleteStep(w.ctx, w.victor, paint, nil))

	sv := w.stepView(dries)
	if want := time.Date(2027, 3, 3, 14, 0, 0, 0, time.UTC); sv.Step.State != StepWaiting || sv.Step.Due == nil || !sv.Step.Due.Equal(want) {
		t.Fatalf("dries: %s due %v, want waiting until %v", sv.Step.State, sv.Step.Due, want)
	}
	if sv := w.stepView(soon); sv.Step.State != StepDone || sv.Step.FinishedBy != 0 {
		t.Fatalf("a timer past its due at its turn: %+v", sv.Step)
	}
	if !w.stepView(tidy).Step.Ready || w.stepView(second).Step.Ready {
		t.Fatal("readiness after the timers' turns")
	}

	// Moving a timer's due moves its wait; completing it early skips the rest.
	until := "2027-03-02 09:00"
	w.must(w.s.EditStep(w.ctx, w.victor, dries, StepEdit{Until: &until}))
	if sv := w.stepView(dries); !sv.Wait.Until.Equal(time.Date(2027, 3, 2, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("wait after moving the due: %+v", sv.Wait)
	}
	forD := "3d"
	wantCode(t, w.s.EditStep(w.ctx, w.victor, dries, StepEdit{For: &forD}), CodeConflict) // started: move the due
	w.must(w.s.CompleteStep(w.ctx, w.victor, dries, nil))
	if !w.stepView(second).Step.Ready {
		t.Fatal("completing a timer early did not make the next step ready")
	}

	// Reopened, it starts again on its next turn, counted from then.
	w.must(w.s.ReopenStep(w.ctx, w.victor, dries, ""))
	if sv := w.stepView(dries); sv.Step.State != StepWaiting || !sv.Step.Due.Equal(w.clock.Now().AddDate(0, 0, 2)) {
		t.Fatalf("reopened timer: %+v", sv.Step)
	}
}

// A wait step starts waiting on its turn, until its owner's first look:
// the due, or sooner with every. It is never claimed, and its owner
// completes it.
func TestWaitStep_WaitsFromItsTurnUntilALook(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	email := w.addStep(ref, NewStep{Title: "Email the painters", Owner: "pm"})
	quotes := w.addStep(ref, NewStep{Title: "Painters send their quotes", Kind: StepKindWait, Owner: "victor",
		After: []string{email.Name}, Within: "5d", Every: "2d", Fields: []FieldDef{{Key: "quotes"}}})
	deploy := w.addStep(ref, NewStep{Title: "Live in production", Kind: StepKindWait, Owner: "pm", Due: "2027-03-02 09:00"})

	if sv := w.stepView(quotes); sv.Step.State != StepOpen || sv.Step.Ready || sv.Step.Due != nil || sv.Step.Within != "5d" {
		t.Fatalf("a wait step before its turn: %+v", sv.Step)
	}
	// With nothing before it, the deploy wait started as it was added.
	if sv := w.stepView(deploy); sv.Step.State != StepWaiting || !sv.Wait.Until.Equal(*sv.Step.Due) || sv.Wait.WaitingOn != "Live in production" {
		t.Fatalf("deploy: %+v %+v", sv.Step, sv.Wait)
	}

	w.clock.Advance(time.Hour)
	w.must(w.s.CompleteStep(w.ctx, w.pm, email, nil))
	sv := w.stepView(quotes)
	now := w.clock.Now()
	if sv.Step.State != StepWaiting || sv.Step.Ready || !sv.Step.StartedAt.Equal(now) ||
		!sv.Step.Due.Equal(now.AddDate(0, 0, 5)) || !sv.Wait.Until.Equal(now.AddDate(0, 0, 2)) {
		t.Fatalf("quotes on its turn: %+v %+v", sv.Step, sv.Wait)
	}
	h := lastOf(w.history(ref), "step.wait_started")
	if h.data["on_turn"] != true || h.data["kind"] != StepKindWait || h.data["step"] != "house/paint/painters-send-their-quotes" {
		t.Fatalf("history %+v", h.data)
	}

	// At its look it is open and ready for its owner, and stays started.
	w.clock.Advance(2 * 24 * time.Hour)
	if n, err := w.s.ExpireDueWaits(w.ctx); err != nil || n != 2 {
		t.Fatalf("expired %d, %v", n, err)
	}
	sv = w.stepView(quotes)
	if sv.Step.State != StepOpen || !sv.Step.Ready || sv.Step.StartedAt == nil {
		t.Fatalf("quotes at its look: %+v", sv.Step)
	}
	wantCode(t, w.s.ClaimStep(w.ctx, w.victor, quotes), CodeConflict)
	wantCode(t, w.s.CompleteStep(w.ctx, w.victor, quotes, nil), CodeMissingFields)
	w.must(w.s.CompleteStep(w.ctx, w.victor, quotes, map[string]string{"quotes": "3 in"}))
	if sv := w.stepView(quotes); sv.Step.State != StepDone {
		t.Fatalf("completed: %+v", sv.Step)
	}
}

// A wait step whose due has passed when its turn comes does not wait: it is
// ready for its owner to look at once.
func TestWaitStep_PastItsDueAtItsTurnIsReady(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	first := w.addStep(ref, NewStep{Title: "First"})
	late := w.addStep(ref, NewStep{Title: "Quotes", Kind: StepKindWait, Due: "2027-03-01 10:00", After: []string{first.Name}})
	w.clock.Advance(2 * time.Hour)
	w.must(w.s.CompleteStep(w.ctx, w.victor, first, nil))
	if sv := w.stepView(late); sv.Step.State != StepOpen || !sv.Step.Ready || sv.Step.StartedAt == nil {
		t.Fatalf("late wait: %+v", sv.Step)
	}
}

func TestEditStep_Kinds(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	first := w.addStep(ref, NewStep{Title: "First"})
	step := w.addStep(ref, NewStep{Title: "Later", Owner: "victor", After: []string{first.Name}})
	str := func(s string) *string { return &s }

	wantCode(t, w.s.EditStep(w.ctx, w.victor, step, StepEdit{Kind: str(StepKindWait)}), CodeInvalid)                  // no due
	wantCode(t, w.s.EditStep(w.ctx, w.victor, step, StepEdit{Kind: str(StepKindTimer), For: str("1d")}), CodeInvalid) // an owner
	wantCode(t, w.s.EditStep(w.ctx, w.pm, step, StepEdit{Kind: str(StepKindWait), Within: str("3d")}), CodeReasonRequired)
	w.must(w.s.EditStep(w.ctx, w.victor, step, StepEdit{Kind: str(StepKindWait), Within: str("3d"), Every: str("1d")}))
	sv := w.stepView(step)
	if sv.Step.Kind != StepKindWait || sv.Step.Within != "3d" || sv.Step.Every != "1d" || sv.Step.TimeZone != "UTC" {
		t.Fatalf("edited: %+v", sv.Step)
	}
	h := lastOf(w.history(ref), "step.edited")
	if changed, _ := h.data["changed"].([]any); len(changed) != 3 || h.data["kind_before"] != StepKindWork || h.data["within"] != "3d" {
		t.Fatalf("history %+v", h.data)
	}
	// A due given replaces within before the turn.
	w.must(w.s.EditStep(w.ctx, w.victor, step, StepEdit{Due: str("2027-03-10")}))
	if sv := w.stepView(step); sv.Step.Within != "" || sv.Step.Due == nil {
		t.Fatalf("due for within: %+v", sv.Step)
	}
	w.must(w.s.EditStep(w.ctx, w.victor, step, StepEdit{Kind: str(StepKindTimer), Owner: str(""), Due: str("2027-03-05")}))
	if sv := w.stepView(step); sv.Step.Kind != StepKindTimer || sv.Step.Every != "" || sv.Step.OwnerKind != "" {
		t.Fatalf("to a timer: %+v", sv.Step)
	}

	// Once started, the kind stays and the due moves rather than clears.
	w.must(w.s.CompleteStep(w.ctx, w.victor, first, nil))
	if sv := w.stepView(step); sv.Step.State != StepWaiting {
		t.Fatalf("timer after its turn: %+v", sv.Step)
	}
	wantCode(t, w.s.EditStep(w.ctx, w.victor, step, StepEdit{Kind: str(StepKindWork)}), CodeConflict)
	wantCode(t, w.s.EditStep(w.ctx, w.victor, step, StepEdit{Until: str("")}), CodeInvalid)
	w.must(w.s.EditStep(w.ctx, w.victor, step, StepEdit{Due: str("2027-03-04")}))
	if sv := w.stepView(step); !sv.Wait.Until.Equal(time.Date(2027, 3, 4, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("wait after the due moved: %+v", sv.Wait)
	}
}

// A wait step's next look moves with its due: never past it, and along
// with it when the due was the look.
func TestWaitStep_LookFollowsTheDue(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.addStep(ref, NewStep{Title: "PR merged", Kind: StepKindWait, Owner: "pm", Within: "3d"})
	sv := w.stepView(step)
	if !sv.Wait.Until.Equal(*sv.Step.Due) {
		t.Fatalf("look %v, due %v", sv.Wait.Until, sv.Step.Due)
	}
	later := "2027-03-10"
	w.must(w.s.EditStep(w.ctx, w.victor, step, StepEdit{Due: &later}))
	if sv := w.stepView(step); !sv.Wait.Until.Equal(time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("look after the due moved later: %v", sv.Wait.Until)
	}
	sooner := "2027-03-02"
	w.must(w.s.EditStep(w.ctx, w.victor, step, StepEdit{Due: &sooner}))
	if sv := w.stepView(step); !sv.Wait.Until.Equal(time.Date(2027, 3, 2, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("look after the due moved sooner: %v", sv.Wait.Until)
	}
}

func TestPlanDocument_Kinds(t *testing.T) {
	w := newWorld(t)
	d, err := ParseDocument([]byte(`
title: Paint the house
sections:
  - slug: quotes
    title: Get quotes
    steps:
      - slug: email-painters
        title: Email the painters
        owner: pm
      - slug: quotes-in
        title: Painters send their quotes
        kind: wait
        owner: victor
        after: [email-painters]
        within: 5d
        every: 2d
        fields:
          - { key: quotes }
  - slug: paint
    title: Paint
    steps:
      - slug: not-before
        title: Not before May 1
        kind: timer
        until: 2027-05-01
      - slug: paint-house
        title: Paint the house
        owner: human
        after: [not-before, quotes-in]
      - slug: paint-dries
        title: Paint dries
        kind: timer
        after: [paint-house]
        for: 2d
`))
	w.must(err)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", d)
	if e, ok := AsError(err); ok {
		t.Fatalf("%v %+v", e, e.Details.Errors)
	}
	get := func(sl string) StepView { return w.stepView(SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}) }
	if sv := get("quotes-in"); sv.Step.Kind != StepKindWait || sv.Step.State != StepOpen || sv.Step.Within != "5d" || sv.Step.Every != "2d" {
		t.Fatalf("quotes-in %+v", sv.Step)
	}
	if sv := get("not-before"); sv.Step.Kind != StepKindTimer || sv.Step.State != StepWaiting {
		t.Fatalf("not-before %+v", sv.Step)
	}
	if sv := get("paint-dries"); sv.Step.Kind != StepKindTimer || sv.Step.State != StepOpen || sv.Step.Within != "2d" {
		t.Fatalf("paint-dries %+v", sv.Step)
	}

	for doc, want := range map[string]string{
		"wait: is gone":     "title: x\nsections: [{title: s, steps: [{title: a, wait: {until: fri}}]}]",
		"a wait has a due":  "title: x\nsections: [{title: s, steps: [{title: a, kind: wait}]}]",
		"a timer, no owner": "title: x\nsections: [{title: s, steps: [{title: a, kind: timer, for: 2d, owner: victor}]}]",
	} {
		d, err := ParseDocument([]byte(want))
		if err == nil {
			_, err = w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", d)
		}
		if e, ok := AsError(err); !ok || e.Code != CodeInvalid {
			t.Errorf("%s: got %v, want invalid", doc, err)
		}
	}
	if got := kinds(withoutAttention(w.history(ref))); !slices.Contains(got, "step.wait_started") {
		t.Errorf("history %v", got)
	}
}
