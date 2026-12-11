package domain

import (
	"strings"
	"testing"
)

// wantNotReady checks that claiming and completing step are both refused
// with not_ready and message, and that nothing changed.
func (w *world) wantNotReady(as Actor, step SectionRef, claim string) {
	w.t.Helper()
	e := wantCode(w.t, w.s.ClaimStep(w.ctx, as, step), CodeNotReady)
	if e.Message != claim {
		w.t.Fatalf("claim:\n got %q\nwant %q", e.Message, claim)
	}
	e = wantCode(w.t, w.s.CompleteStep(w.ctx, as, step, nil), CodeNotReady)
	want := strings.NewReplacer("claimed", "claimed", "claim", "complete").Replace(claim)
	if e.Message != want {
		w.t.Fatalf("complete:\n got %q\nwant %q", e.Message, want)
	}
	if st := w.stepView(step).Step.State; st != StepOpen {
		w.t.Fatalf("refused step is %s", st)
	}
}

// A step that comes after a timer is not started before the timer has run:
// the refusal says how to end the timer now, and doing so makes it ready.
func TestNotReady_HeldByATimer(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	timer := w.addStep(ref, NewStep{Title: "Not before Wed", Kind: StepKindTimer, Until: "2027-03-03 09:00"})
	call := w.addStep(ref, NewStep{Title: "Call painters", After: []string{timer.Name}})
	w.wantNotReady(w.pm, call, "step house/paint/call-painters is not ready: it comes after house/paint/not-before-wed, "+
		"a timer until 2027-03-03T09:00:00Z: end it now with koll complete house/paint/not-before-wed, then claim house/paint/call-painters")

	w.must(w.s.CompleteStep(w.ctx, w.pm, timer, nil))
	if h := lastOf(w.history(ref), "step.completed"); h.data["step"] != "house/paint/not-before-wed" || h.data["state_before"] != StepWaiting {
		t.Fatalf("history %+v", h.data)
	}
	w.must(w.s.ClaimStep(w.ctx, w.pm, call))
}

// A timer that has not started yet cannot be ended early; the step after
// it names it, without a way around it.
func TestNotReady_HeldByATimerThatHasNotStarted(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	prep := w.step(ref, "Prep")
	timer := w.addStep(ref, NewStep{Title: "Let it soak", Kind: StepKindTimer, For: "2d", After: []string{prep.Name}})
	paint := w.addStep(ref, NewStep{Title: "Paint", After: []string{timer.Name}})
	w.wantNotReady(w.victor, paint, "step house/paint/paint is not ready: it comes after house/paint/let-it-soak, "+
		"a timer for 2d that has not started; claim it when that is done or dropped")
	wantCode(t, w.s.CompleteStep(w.ctx, w.victor, timer, nil), CodeNotReady)
	wantCode(t, w.s.ClaimStepNow(w.ctx, w.victor, paint), CodeNotReady)
}

// A step after a wait step waits for it to have happened; its owner says
// so by completing it.
func TestNotReady_HeldByAWaitStep(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	paint := w.addStep(ref, NewStep{Title: "Paint"})
	w.must(w.s.ClaimStep(w.ctx, w.pm, paint))
	w.must(w.waitStep(w.pm, paint, WaitSpec{On: "Paint delivered", Until: "+1d", Due: "2027-03-05"}))
	w.wantNotReady(w.pm, paint, "step house/paint/paint is not ready: it comes after house/paint/paint-delivered, "+
		"a wait step owned by pm and due 2027-03-05T00:00:00Z that has not happened yet: "+
		"when it has, completing it says so (koll complete house/paint/paint-delivered), then claim house/paint/paint")
	wantCode(t, w.s.ClaimStepNow(w.ctx, w.pm, paint), CodeNotReady)
	w.must(w.s.CompleteStep(w.ctx, w.pm, SectionRef{Board: "house", Task: "paint", Name: "paint-delivered"}, nil))
	w.must(w.s.ClaimStep(w.ctx, w.pm, paint))
}

// A wait step's event can happen before its turn: it is completed then,
// and the steps after it still wait for the rest of what they come after.
func TestWaitStep_CompletedBeforeItsTurn(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	email := w.step(ref, "Email the painters")
	reply := w.addStep(ref, NewStep{Title: "Painters reply", Kind: StepKindWait, Owner: "victor", Within: "5d", After: []string{email.Name}})
	hire := w.addStep(ref, NewStep{Title: "Hire", After: []string{email.Name, reply.Name}})
	w.must(w.s.CompleteStep(w.ctx, w.victor, reply, nil))
	if sv := w.stepView(reply).Step; sv.State != StepDone || sv.StartedAt != nil {
		t.Fatalf("wait step completed before its turn: %+v", sv)
	}
	w.wantNotReady(w.pm, hire, "step house/paint/hire is not ready: it comes after house/paint/email-the-painters, "+
		"open; claim it when that is done or dropped")
	w.must(w.s.CompleteStep(w.ctx, w.pm, email, nil))
	// Its turn comes with the step done already: no wait starts.
	if sv := w.stepView(reply).Step; sv.State != StepDone {
		t.Fatalf("wait step after its turn came: %+v", sv)
	}
	w.must(w.s.ClaimStep(w.ctx, w.pm, hire))
}

// A step after work names that work, its state and who has it; with
// several holders, every one is listed.
func TestNotReady_HeldByWork(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	quotes := w.addStep(ref, NewStep{Title: "Get quotes", Owner: "agent"})
	colour := w.addStep(ref, NewStep{Title: "Pick a colour", Owner: "victor"})
	timer := w.addStep(ref, NewStep{Title: "Not before Wed", Kind: StepKindTimer, Until: "2027-03-03 09:00"})
	hire := w.addStep(ref, NewStep{Title: "Hire", After: []string{quotes.Name, colour.Name, timer.Name}})
	w.must(w.s.ClaimStep(w.ctx, w.pm, quotes))
	w.wantNotReady(w.victor, hire, strings.Join([]string{
		"step house/paint/hire is not ready: it comes after 3 steps that are not done or dropped:",
		"  - house/paint/get-quotes, running and claimed by pm",
		"  - house/paint/pick-a-colour, open and owned by victor",
		"  - house/paint/not-before-wed, a timer until 2027-03-03T09:00:00Z: end it now with koll complete house/paint/not-before-wed",
		"claim house/paint/hire when none is left",
	}, "\n"))
	// Not only timers hold it, so starting now ends nothing.
	wantCode(t, w.s.ClaimStepNow(w.ctx, w.victor, hire), CodeNotReady)
	if w.stepView(timer).Step.State != StepWaiting {
		t.Fatal("a refused start-now ended a timer")
	}
	w.must(w.s.CompleteStep(w.ctx, w.pm, quotes, nil))
	w.must(w.s.DropStep(w.ctx, w.victor, colour, "white it is"))
	w.must(w.s.ClaimStepNow(w.ctx, w.victor, hire))
}

// Starting now ends every timer holding the step and claims it, in one
// change, with each timer's completion recorded as the caller's.
func TestClaimStepNow_EndsTheTimersAndClaims(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	wed := w.addStep(ref, NewStep{Title: "Not before Wed", Kind: StepKindTimer, Until: "2027-03-03 09:00"})
	dry := w.addStep(ref, NewStep{Title: "Primer dries", Kind: StepKindTimer, For: "1d"})
	paint := w.addStep(ref, NewStep{Title: "Paint", After: []string{wed.Name, dry.Name}})
	w.must(w.s.ClaimStepNow(w.ctx, w.victor, paint))
	for _, tm := range []SectionRef{wed, dry} {
		if sv := w.stepView(tm); sv.Step.State != StepDone || sv.Wait != nil {
			t.Fatalf("%s: %+v, wait %+v", tm.Name, sv.Step, sv.Wait)
		}
	}
	if sv := w.stepView(paint); sv.Step.State != StepRunning {
		t.Fatalf("paint is %s", sv.Step.State)
	}
	var completed []string
	for _, h := range w.history(ref) {
		if h.kind == "step.completed" {
			if h.data["ended_for"] != "house/paint/paint" {
				t.Fatalf("history %+v", h.data)
			}
			completed = append(completed, h.data["step"].(string))
		}
	}
	if d := describe("step.completed", lastOf(w.history(ref), "step.completed").data); d != "ended house/paint/primer-dries early to start house/paint/paint" {
		t.Fatalf("described as %q", d)
	}
	if len(completed) != 2 || lastOf(w.history(ref), "step.claimed").data["step"] != "house/paint/paint" {
		t.Fatalf("completed %v", completed)
	}
	// On a ready step it is a plain claim.
	other := w.step(ref, "Other")
	w.must(w.s.ClaimStepNow(w.ctx, w.pm, other))
}

// No step of a task on hold is ready.
func TestNotReady_TaskOnHold(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.step(ref, "Paint")
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskOnHold, "", ""))
	w.wantNotReady(w.pm, step, "step house/paint/paint is not ready: task house/paint is on hold; "+
		"make it active again (koll task activate house/paint), then claim the step")
}
