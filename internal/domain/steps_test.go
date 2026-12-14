package domain

import (
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/boivie/koll/internal/store"
)

var (
	seed          = flag.Uint64("seed", 1, "seed for TestProperty_EveryActiveTaskHasATurn; vary it for longer local runs")
	propertySteps = flag.Int("property-steps", 400, "commands TestProperty_EveryActiveTaskHasATurn runs")
)

// addMember puts a new member on house.
func (w *world) addMember(handle, kind string) Actor {
	w.t.Helper()
	m, err := w.s.CreateMember(w.ctx, OperatorActor(), NewMember{Handle: handle, Kind: kind})
	w.must(err)
	w.must(w.s.SetBoardMember(w.ctx, OperatorActor(), "house", handle, true))
	return MemberActor(m.ID)
}

// stepWithFields adds a step with fields as victor.
func (w *world) stepWithFields(ref TaskRef, title, owner string, fields ...FieldDef) SectionRef {
	w.t.Helper()
	sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: title, Owner: owner, Fields: fields})
	w.must(err)
	return SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
}

func lastOf(hs []historyEntry, kind string) historyEntry {
	for i := len(hs) - 1; i >= 0; i-- {
		if hs[i].kind == kind {
			return hs[i]
		}
	}
	return historyEntry{}
}

func TestClaim(t *testing.T) {
	w := newWorld(t)
	impl := w.addMember("impl", KindAgent)
	ref := w.task("Paint")
	step := w.step(ref, "Call")
	w.must(w.s.ClaimStep(w.ctx, w.pm, step))
	sv := w.stepView(step)
	if sv.Step.State != StepRunning || sv.ClaimedBy != "pm" || sv.Step.ClaimedAt == nil || sv.Step.Ready {
		t.Fatalf("claimed %+v", sv)
	}
	if h := lastOf(w.history(ref), "step.claimed"); h.data["step"] != "house/paint/call" || h.data["actor"] != "pm" {
		t.Fatalf("history %+v", h)
	}
	// Claiming again resumes: nothing changes and nothing is written.
	n := len(w.history(ref))
	w.must(w.s.ClaimStep(w.ctx, w.pm, step))
	if len(w.history(ref)) != n {
		t.Fatal("a resume wrote history")
	}
	// Anyone else is told who holds it.
	for _, a := range []Actor{impl, w.victor} {
		e := wantCode(t, w.s.ClaimStep(w.ctx, a, step), CodeClaimed)
		if e.Details.Claimant != "pm" {
			t.Fatalf("claimant %q", e.Details.Claimant)
		}
	}
	// A step that is not ready is not claimed: it says what holds it.
	later := w.step(ref, "Later", "call")
	e := wantCode(t, w.s.ClaimStep(w.ctx, impl, later), CodeNotReady)
	if want := "step house/paint/later is not ready: it comes after house/paint/call, running and claimed by pm; claim it when that is done or dropped"; e.Message != want {
		t.Fatalf("message %q", e.Message)
	}
	// Done and dropped steps are not claimed.
	other := w.step(ref, "Other")
	w.must(w.s.CompleteStep(w.ctx, w.victor, other, nil))
	wantCode(t, w.s.ClaimStep(w.ctx, w.pm, other), CodeForbiddenForAgents)
	wantCode(t, w.s.ClaimStep(w.ctx, w.victor, other), CodeConflict)
	wantCode(t, w.s.ClaimStep(w.ctx, w.outsider, step), CodeNotFound)
}

// TestClaim_Atomic is the atomic-claims guardrail: of many members claiming
// one step at once, exactly one gets it and the rest are told who did.
func TestClaim_Atomic(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.step(ref, "Call")
	const n = 12
	agents := make([]Actor, n)
	for i := range agents {
		agents[i] = w.addMember(fmt.Sprintf("agent-%d", i), KindAgent)
	}
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range agents {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = w.s.ClaimStep(w.ctx, agents[i], step)
		}()
	}
	close(start)
	wg.Wait()
	winners := 0
	holder := w.stepView(step).ClaimedBy
	for _, err := range errs {
		if err == nil {
			winners++
			continue
		}
		if e := wantCode(t, err, CodeClaimed); e.Details.Claimant != holder {
			t.Fatalf("claimant %q, holder %q", e.Details.Claimant, holder)
		}
	}
	if winners != 1 {
		t.Fatalf("%d claims succeeded", winners)
	}
	claims := 0
	for _, h := range w.history(ref) {
		if h.kind == "step.claimed" {
			claims++
		}
	}
	if claims != 1 {
		t.Fatalf("%d step.claimed entries", claims)
	}
}

func TestRelease(t *testing.T) {
	w := newWorld(t)
	impl := w.addMember("impl", KindAgent)
	ref := w.task("Paint")
	step := w.step(ref, "Call")
	wantCode(t, w.s.ReleaseStep(w.ctx, w.pm, step), CodeConflict)
	w.must(w.s.ClaimStep(w.ctx, w.pm, step))
	// Agents cannot take each other's claims away; humans can.
	e := wantCode(t, w.s.ReleaseStep(w.ctx, impl, step), CodeForbiddenForAgents)
	if e.Details.Claimant != "pm" {
		t.Fatalf("claimant %q", e.Details.Claimant)
	}
	w.must(w.s.ReleaseStep(w.ctx, w.victor, step))
	sv := w.stepView(step)
	if sv.Step.State != StepOpen || sv.ClaimedBy != "" || sv.Step.ClaimedAt != nil || !sv.Step.Ready {
		t.Fatalf("released %+v", sv)
	}
	if h := lastOf(w.history(ref), "step.released"); h.data["claimed_by"] != "pm" || h.data["actor"] != "victor" {
		t.Fatalf("history %+v", h)
	}
	w.must(w.s.ClaimStep(w.ctx, w.pm, step))
	w.must(w.s.ReleaseStep(w.ctx, w.pm, step))
}

// TestComplete_Deterministic is the deterministic-completion guardrail: a
// step is done only once its required fields are filled, and a refused
// attempt is recorded.
func TestComplete_Deterministic(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.stepWithFields(ref, "Call", "human",
		FieldDef{Key: "call_notes"}, FieldDef{Key: "quotes", Optional: true}, FieldDef{Key: "painter"})
	next := w.step(ref, "Pick", "call")

	e := wantCode(t, w.s.CompleteStep(w.ctx, w.pm, step, map[string]string{"call_notes": "All three called"}), CodeMissingFields)
	if !slices.Equal(e.Details.MissingFields, []string{"painter"}) {
		t.Fatalf("missing %v", e.Details.MissingFields)
	}
	sv := w.stepView(step)
	if sv.Step.State != StepOpen || sv.Fields[0].Value != nil || sv.Step.Version != 1 {
		t.Fatalf("a refused completion changed the step: %+v", sv)
	}
	// The failed attempt committed even though the command was refused.
	failed := lastOf(w.history(ref), "step.completion_failed")
	if failed.data["actor"] != "pm" || !slices.Equal(failed.data["missing"].([]any), []any{"painter"}) {
		t.Fatalf("history %+v", failed)
	}

	wantCode(t, w.s.CompleteStep(w.ctx, w.victor, step, map[string]string{"nope": "x"}), CodeInvalid)
	wantCode(t, w.s.CompleteStep(w.ctx, w.victor, step, map[string]string{"painter": "  "}), CodeInvalid)

	w.must(w.s.SetField(w.ctx, w.victor, step, "painter", "Måleri AB", 0))
	wantCode(t, w.s.CompleteStep(w.ctx, w.victor, step, map[string]string{"call_notes": "x", "painter": "Other"}), CodeConflict)
	w.must(w.s.CompleteStep(w.ctx, w.pm, step, map[string]string{"call_notes": "All three called", "painter": "Måleri AB"}))
	sv = w.stepView(step)
	if sv.Step.State != StepDone || *sv.Fields[0].Value != "All three called" || sv.Fields[0].FilledBy != "pm" || sv.Fields[1].Value != nil {
		t.Fatalf("completed %+v", sv)
	}
	if sv.FinishedBy != "pm" || sv.Step.FinishedAt == nil {
		t.Fatalf("completed by %q at %v", sv.FinishedBy, sv.Step.FinishedAt)
	}
	done := lastOf(w.history(ref), "step.completed")
	if done.data["human_owned_by_agent"] != true || done.data["fields"].(map[string]any)["call_notes"] != "All three called" {
		t.Fatalf("history %+v", done)
	}
	if !w.stepView(next).Step.Ready {
		t.Fatal("the next step is not ready")
	}
	wantCode(t, w.s.CompleteStep(w.ctx, w.victor, step, nil), CodeConflict)
}

func TestComplete_HeldByAnother(t *testing.T) {
	w := newWorld(t)
	impl := w.addMember("impl", KindAgent)
	ref := w.task("Paint")
	step := w.step(ref, "Call")
	w.must(w.s.ClaimStep(w.ctx, impl, step))
	wantCode(t, w.s.CompleteStep(w.ctx, w.pm, step, nil), CodeClaimed)
	wantCode(t, w.s.DropStep(w.ctx, w.pm, step, "not needed"), CodeClaimed)
	// A human may finish anyone's step, and the claim goes with it.
	w.must(w.s.CompleteStep(w.ctx, w.victor, step, nil))
	if sv := w.stepView(step); sv.ClaimedBy != "" || sv.Step.ClaimedAt != nil {
		t.Fatalf("claim kept %+v", sv)
	}
}

func TestSetField(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.stepWithFields(ref, "Call", "", FieldDef{Key: "notes"})
	// Filling an empty field adds: no version needed.
	w.must(w.s.SetField(w.ctx, w.pm, step, "notes", "first", 0))
	sv := w.stepView(step)
	if *sv.Fields[0].Value != "first" || sv.Fields[0].FilledBy != "pm" || sv.Step.Version != 2 {
		t.Fatalf("filled %+v", sv)
	}
	// Changing it overwrites: the version is required and checked.
	wantCode(t, w.s.SetField(w.ctx, w.victor, step, "notes", "second", 0), CodeInvalid)
	e := wantCode(t, w.s.SetField(w.ctx, w.victor, step, "notes", "second", 1), CodeConflict)
	if e.Details.CurrentVersion != 2 {
		t.Fatalf("current version %d", e.Details.CurrentVersion)
	}
	w.must(w.s.SetField(w.ctx, w.victor, step, "notes", "second", 2))
	// The same value again changes nothing.
	w.must(w.s.SetField(w.ctx, w.victor, step, "notes", "second", 0))
	if h := lastOf(w.history(ref), "step.field_set"); h.data["previous"] != "first" || h.data["value"] != "second" {
		t.Fatalf("history %+v", h)
	}
	wantCode(t, w.s.SetField(w.ctx, w.victor, step, "other", "x", 0), CodeInvalid)
}

// TestLinkKeys: a field or Decision whose key ends in _url takes one http or
// https URL, however it is written, and keeps it without surrounding space.
func TestLinkKeys(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.stepWithFields(ref, "Open the PR", "", FieldDef{Key: "pr_url"}, FieldDef{Key: "pr_title"})
	for _, bad := range []string{"42", "#42", "github.com/acme/app/pull/42", "javascript:alert(1)", "https://", "https://x.test/a b"} {
		e := wantCode(t, w.s.SetField(w.ctx, w.pm, step, "pr_url", bad, 0), CodeInvalid)
		if !strings.Contains(e.Message, "holds a link") {
			t.Fatalf("message %q", e.Message)
		}
		wantCode(t, w.s.CompleteStep(w.ctx, w.pm, step, map[string]string{"pr_url": bad, "pr_title": "x"}), CodeInvalid)
		wantCode(t, w.s.SetDecision(w.ctx, w.victor, ref, "sofa_url", bad, ""), CodeInvalid)
	}
	// Other keys take any text, a number too.
	w.must(w.s.CompleteStep(w.ctx, w.pm, step, map[string]string{"pr_url": " https://github.com/acme/app/pull/42\n", "pr_title": "42"}))
	if sv := w.stepView(step); *sv.Fields[0].Value != "https://github.com/acme/app/pull/42" {
		t.Fatalf("pr_url %q", *sv.Fields[0].Value)
	}
	w.must(w.s.SetDecision(w.ctx, w.victor, ref, "sofa_url", "http://shop.test/sofa?id=7", ""))
	if v := w.view(ref); v.Decisions[0].Value != "http://shop.test/sofa?id=7" {
		t.Fatalf("decisions %+v", v.Decisions)
	}
	// A plan document's Decisions are checked with the rest of it.
	_, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, "title: Buy a sofa\ndecisions: { sofa_url: \"the grey one\" }\n"))
	if e := wantCode(t, err, CodeInvalid); len(e.Details.Errors) != 1 || e.Details.Errors[0].Location != "decisions.sofa_url" {
		t.Fatalf("errors %+v", e.Details.Errors)
	}
}

// TestDoneSteps_HumansEditAgentsCannot is the agent-immutability guardrail
// across the step commands.
func TestDoneSteps_HumansEditAgentsCannot(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.stepWithFields(ref, "Call", "", FieldDef{Key: "notes"})
	w.must(w.s.CompleteStep(w.ctx, w.pm, step, map[string]string{"notes": "typo"}))
	wantCode(t, w.s.SetField(w.ctx, w.pm, step, "notes", "fixed", 2), CodeForbiddenForAgents)
	wantCode(t, w.s.ReopenStep(w.ctx, w.pm, step, "wrong"), CodeForbiddenForAgents)
	wantCode(t, w.s.DropStep(w.ctx, w.pm, step, "wrong"), CodeForbiddenForAgents)
	wantCode(t, w.s.ClaimStep(w.ctx, w.pm, step), CodeForbiddenForAgents)
	// A human fixes a field on the done step, and the record says so.
	w.must(w.s.SetField(w.ctx, w.victor, step, "notes", "fixed", 2))
	if h := lastOf(w.history(ref), "step.field_set"); h.data["step_state"] != StepDone || h.data["previous"] != "typo" {
		t.Fatalf("history %+v", h)
	}
	// And reopens it; its fields keep their values.
	w.must(w.s.ReopenStep(w.ctx, w.victor, step, ""))
	sv := w.stepView(step)
	if sv.Step.State != StepOpen || !sv.Step.Ready || *sv.Fields[0].Value != "fixed" {
		t.Fatalf("reopened %+v", sv)
	}
	if h := lastOf(w.history(ref), "step.reopened"); h.data["state_before"] != StepDone || h.data["actor"] != "victor" {
		t.Fatalf("history %+v", h)
	}
	wantCode(t, w.s.ReopenStep(w.ctx, w.victor, step, ""), CodeConflict)
}

func TestDropAndReopenDropped(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.stepWithFields(ref, "Call", "human")
	next := w.step(ref, "Pick", "call")
	// Everyone gives a reason to drop, humans too.
	wantCode(t, w.s.DropStep(w.ctx, w.victor, step, " "), CodeReasonRequired)
	w.must(w.s.ClaimStep(w.ctx, w.pm, step))
	w.must(w.s.DropStep(w.ctx, w.pm, step, "they emailed instead"))
	sv := w.stepView(step)
	if sv.Step.State != StepDropped || sv.Step.DropReason != "they emailed instead" || sv.ClaimedBy != "" {
		t.Fatalf("dropped %+v", sv)
	}
	// Who dropped it is kept, for the plan to show.
	if sv.FinishedBy != "pm" || sv.Step.FinishedAt == nil {
		t.Fatalf("dropped by %q at %v", sv.FinishedBy, sv.Step.FinishedAt)
	}
	h := lastOf(w.history(ref), "step.dropped")
	if h.reason != "they emailed instead" || h.data["human_owned_by_agent"] != true || h.data["state_before"] != StepRunning {
		t.Fatalf("history %+v", h)
	}
	// A dropped step does not stall the chain.
	if !w.stepView(next).Step.Ready {
		t.Fatal("pick is not ready")
	}
	n := len(w.history(ref))
	w.must(w.s.DropStep(w.ctx, w.pm, step, "again"))
	if len(w.history(ref)) != n {
		t.Fatal("dropping a dropped step wrote history")
	}
	// Anyone may bring a dropped step back; agents say why.
	wantCode(t, w.s.ReopenStep(w.ctx, w.pm, step, ""), CodeReasonRequired)
	w.must(w.s.ReopenStep(w.ctx, w.pm, step, "they did not email after all"))
	if sv := w.stepView(step); sv.Step.State != StepOpen || sv.Step.DropReason != "" ||
		sv.FinishedBy != "" || sv.Step.FinishedAt != nil {
		t.Fatalf("reopened %+v", sv)
	}
	if w.stepView(next).Step.Ready {
		t.Fatal("pick is still ready")
	}
}

// openAttention lists a task's open Attention items as member:reason.
func (w *world) openAttention(ref TaskRef) []string {
	w.t.Helper()
	var out []string
	for _, a := range w.view(ref).Attention {
		out = append(out, a.Member+":"+a.ReasonKind)
	}
	return out
}

// TestUnattended is the every-active-task-has-a-turn guardrail: when no step
// holds the turn, the driver does and is told, once per change.
func TestUnattended(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "house", Title: "Paint", Driver: "pm"})
	w.must(err)
	v := w.view(ref)
	if !v.Task.Unattended || len(v.Attention) != 1 || v.Attention[0].Member != "pm" || v.Attention[0].ReasonText != whyNoSteps {
		t.Fatalf("new task %+v", v)
	}
	// A ready step is a turn: the item clears.
	step := w.step(ref, "Call")
	if v := w.view(ref); v.Task.Unattended || len(v.Attention) != 0 {
		t.Fatalf("with a step %+v", v)
	}
	if h := lastOf(w.history(ref), "attention.cleared"); h.data["member"] != "pm" || h.data["how"] != "reconcile" {
		t.Fatalf("history %+v", h)
	}
	// So is a running one.
	w.must(w.s.ClaimStep(w.ctx, w.pm, step))
	if v := w.view(ref); v.Task.Unattended {
		t.Fatal("unattended while a step runs")
	}
	w.must(w.s.CompleteStep(w.ctx, w.pm, step, nil))
	v = w.view(ref)
	if !v.Task.Unattended || len(v.Attention) != 1 || v.Attention[0].ReasonText != whyAllDone {
		t.Fatalf("all done %+v", v)
	}
	// The driver acks; the next command does not ask again.
	wantN := func(as Actor, want int) {
		t.Helper()
		n, err := w.s.Ack(w.ctx, as, ref)
		w.must(err)
		if n != want {
			t.Fatalf("acked %d, want %d", n, want)
		}
	}
	wantN(w.victor, 0)
	wantN(w.pm, 1)
	w.must(w.s.SetDecision(w.ctx, w.victor, ref, "colour", "red", ""))
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskActive, "", ""))
	if got := w.openAttention(ref); len(got) != 0 {
		t.Fatalf("asked again after an ack: %v", got)
	}
	// After a turn in between, becoming unattended asks again.
	w.must(w.s.ReopenStep(w.ctx, w.victor, step, ""))
	w.must(w.s.DropStep(w.ctx, w.victor, step, "not needed"))
	if got := w.openAttention(ref); !slices.Equal(got, []string{"pm:unattended"}) {
		t.Fatalf("attention %v", got)
	}
	// Leaving active clears it; coming back asks again.
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskOnHold, "", ""))
	if v := w.view(ref); v.Task.Unattended || len(v.Attention) != 0 {
		t.Fatalf("on hold %+v", v)
	}
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskActive, "", ""))
	if got := w.openAttention(ref); !slices.Equal(got, []string{"pm:unattended"}) {
		t.Fatalf("attention %v", got)
	}
	// A task created on hold is nobody's turn yet.
	held, err := w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "house", Title: "Later", OnHold: true})
	w.must(err)
	if v := w.view(held); v.Task.Unattended || len(v.Attention) != 0 {
		t.Fatalf("held %+v", v)
	}
}

func TestSetDriver(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint") // victor drives; no steps, so victor has the unattended item
	wantCode(t, w.s.SetDriver(w.ctx, w.pm, ref, "pm", ""), CodeReasonRequired)
	wantCode(t, w.s.SetDriver(w.ctx, w.victor, ref, "agent", ""), CodeInvalid)
	wantCode(t, w.s.SetDriver(w.ctx, w.victor, ref, "eva", ""), CodeInvalid)
	w.must(w.s.SetDriver(w.ctx, w.victor, ref, "pm", ""))
	v := w.view(ref)
	if v.Driver != "pm" {
		t.Fatalf("driver %s", v.Driver)
	}
	// The open unattended item moved to pm, who is also told they drive.
	if got := w.openAttention(ref); !slices.Equal(got, []string{"pm:unattended", "pm:driver"}) {
		t.Fatalf("attention %v", got)
	}
	hs := w.history(ref)
	if h := lastOf(hs, "task.driver_changed"); h.data["driver"] != "pm" || h.data["driver_before"] != "victor" {
		t.Fatalf("history %+v", h)
	}
	if h := lastOf(hs, "attention.moved"); h.data["member"] != "pm" || h.data["member_before"] != "victor" {
		t.Fatalf("history %+v", h)
	}
	// Taking the task yourself adds no driver item for you.
	_, err := w.s.Ack(w.ctx, w.pm, ref)
	w.must(err)
	w.must(w.s.SetDriver(w.ctx, w.victor, ref, "victor", ""))
	if got := w.openAttention(ref); len(got) != 0 {
		t.Fatalf("attention %v", got)
	}
	n := len(w.history(ref))
	w.must(w.s.SetDriver(w.ctx, w.victor, ref, "victor", ""))
	if len(w.history(ref)) != n {
		t.Fatal("a no-op driver change wrote history")
	}
}

// TestProperty_EveryActiveTaskHasATurn runs random commands by random members
// over a few tasks. After each, the stored readiness and unattended flags
// match a recomputation from scratch, every active task has a turn or is
// unattended, and an unattended item is open only for the driver of an
// unattended task, a step is waiting exactly while it has a current wait,
// a member who comments keeps no items but unattended on the task, and the
// queues list exactly what is each member's turn. Run
// longer locally with -seed and -property-steps.
func TestProperty_EveryActiveTaskHasATurn(t *testing.T) {
	w := newWorld(t)
	actors := []Actor{w.victor, w.pm, w.addMember("impl", KindAgent), w.addMember("anna", KindHuman)}
	handles := []string{"victor", "pm", "impl", "anna", "eva"}
	members := map[string]Actor{}
	for i, a := range actors {
		members[handles[i]] = a
	}
	rng := rand.New(rand.NewPCG(*seed, 0))
	var tasks []TaskRef
	for i := range 3 {
		ref, err := w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "house", Title: fmt.Sprintf("Task %d", i)})
		w.must(err)
		tasks = append(tasks, ref)
	}
	stepsOf := func(ref TaskRef) []string {
		var out []string
		for _, sec := range w.view(ref).Sections {
			for _, st := range sec.Steps {
				out = append(out, st.Step.Slug)
			}
		}
		return out
	}
	// waitingOf lists a task's waiting steps, so answer and resume mostly
	// hit a step they apply to.
	waitingOf := func(ref TaskRef) []string {
		var out []string
		for _, sec := range w.view(ref).Sections {
			for _, st := range sec.Steps {
				if st.Step.State == StepWaiting {
					out = append(out, st.Step.Slug)
				}
			}
		}
		return out
	}
	// waitStepsOf lists a task's wait steps, so not yet mostly hits one.
	waitStepsOf := func(ref TaskRef) []string {
		var out []string
		for _, sec := range w.view(ref).Sections {
			for _, st := range sec.Steps {
				if st.Step.Kind == StepKindWait {
					out = append(out, st.Step.Slug)
				}
			}
		}
		return out
	}
	// groupsOf lists a task's groups, which step commands now and then
	// name where a step is wanted, and are refused.
	groupsOf := func(ref TaskRef) []string {
		gs, err := w.st.Groups(w.ctx, w.view(ref).Task.ID)
		w.must(err)
		var out []string
		for _, g := range gs {
			out = append(out, g.Slug)
		}
		return out
	}
	pick := func(list []string) string {
		if len(list) == 0 {
			return "none"
		}
		return list[rng.IntN(len(list))]
	}
	states := []string{TaskActive, TaskActive, TaskActive, TaskOnHold, TaskDone, TaskAbandoned}
	// ok counts the commands that went through per kind, so a run that is
	// mostly refusals shows in -v output.
	ok := map[string]int{}

	for i := range *propertySteps {
		ref := tasks[rng.IntN(len(tasks))]
		as := actors[rng.IntN(len(actors))]
		slugs := stepsOf(ref)
		step := SectionRef{Board: ref.Board, Task: ref.Task, Name: pick(slugs)}
		groups := groupsOf(ref)
		if len(groups) > 0 && rng.IntN(12) == 0 {
			step.Name = pick(groups)
		}
		var after []string
		for range rng.IntN(3) {
			if len(groups) > 0 && rng.IntN(6) == 0 {
				after = append(after, pick(groups))
			} else if len(slugs) > 0 {
				after = append(after, pick(slugs))
			}
		}
		var op string
		var err error
		switch rng.IntN(31) {
		case 0, 1:
			op = "add step"
			ns := NewStep{Title: fmt.Sprintf("Step %d", i), After: after, Reason: "r"}
			if rng.IntN(2) == 0 {
				ns.Fields = []FieldDef{{Key: "out"}}
			}
			if rng.IntN(4) == 0 {
				ns.Rework = []ReworkStep{{Title: "Rework", Owner: pick(handles)}}
			}
			_, err = w.s.AddStep(w.ctx, as, ref, ns)
		case 2:
			op = "edit after"
			err = w.s.EditStep(w.ctx, as, step, StepEdit{After: &after, Reason: "r"})
		case 3:
			op = "claim"
			err = w.s.ClaimStep(w.ctx, as, step)
		case 4:
			op = "release"
			err = w.s.ReleaseStep(w.ctx, as, step)
		case 5:
			op = "complete"
			fields := map[string]string{}
			if rng.IntN(2) == 0 {
				fields["out"] = "x"
			}
			err = w.s.CompleteStep(w.ctx, as, step, fields)
		case 6:
			op = "drop"
			err = w.s.DropStep(w.ctx, as, step, "r")
		case 7:
			op = "reopen"
			err = w.s.ReopenStep(w.ctx, as, step, "r")
		case 8:
			op = "task state"
			err = w.s.SetTaskState(w.ctx, as, ref, states[rng.IntN(len(states))], "", "")
		case 9:
			op = "driver"
			err = w.s.SetDriver(w.ctx, as, ref, pick(handles), "r")
		case 10:
			op = "ack"
			_, err = w.s.Ack(w.ctx, as, ref)
		case 11:
			op = "field"
			err = w.s.SetField(w.ctx, as, step, "out", fmt.Sprintf("v%d", i), 0)
		case 12:
			op = "ask"
			to := []string{pick(handles)}
			if rng.IntN(2) == 0 {
				to = []string{[]string{"human", "agent"}[rng.IntN(2)]}
			}
			ask := Ask{To: to, Prompt: "?"}
			if rng.IntN(2) == 0 {
				ask.Due = fmt.Sprintf("+%dm", 1+rng.IntN(120))
			}
			err = w.s.AskStep(w.ctx, as, step, ask)
		case 13:
			op = "answer"
			if ws := waitingOf(ref); len(ws) > 0 {
				step.Name = pick(ws)
			}
			err = w.s.AnswerStep(w.ctx, as, step, "a")
		case 14:
			// On a work step it adds a wait step in front; on a wait step
			// it is not yet.
			op = "wait"
			spec := WaitSpec{}
			if rng.IntN(2) == 0 {
				spec.On = "x"
			}
			if rng.IntN(4) > 0 {
				spec.Until = fmt.Sprintf("+%dm", 1+rng.IntN(120))
			}
			if rng.IntN(3) == 0 {
				spec.Due = fmt.Sprintf("+%dm", 60+rng.IntN(120))
			}
			if rng.IntN(3) == 0 {
				spec.Owner = pick(handles)
			}
			if ws := waitStepsOf(ref); len(ws) > 0 && rng.IntN(2) == 0 {
				step.Name, spec.On, spec.Owner = pick(ws), "", ""
			}
			err = w.waitStep(as, step, spec)
		case 15:
			op = "resume"
			if ws := waitingOf(ref); len(ws) > 0 {
				step.Name = pick(ws)
			}
			err = w.s.ResumeStep(w.ctx, as, step)
		case 16:
			op = "comment"
			nc := NewComment{Body: fmt.Sprintf("@%s look", pick(handles))}
			if rng.IntN(2) == 0 {
				nc.Step, nc.PauseAsAsk = step.Name, rng.IntN(2) == 0
			}
			_, err = w.s.AddComment(w.ctx, as, ref, nc)
			if err == nil {
				w.checkClearedFor(ref, as, fmt.Sprintf("after command %d (comment)", i))
			}
		case 17:
			op = "attention"
			err = w.s.AddAttention(w.ctx, as, ref, pick(handles), "", "")
		case 18:
			op = "time passes"
			w.clock.Advance(time.Duration(rng.IntN(90)) * time.Minute)
			if _, err = w.s.ExpireDueWaits(w.ctx); err == nil {
				_, err = w.s.ReportOverdue(w.ctx)
			}
		case 19:
			op = "add a wait step or timer"
			ns := NewStep{Title: fmt.Sprintf("Later %d", i), After: after, Reason: "r", Kind: StepKindTimer,
				For: fmt.Sprintf("%dm", 1+rng.IntN(120))}
			if rng.IntN(2) == 0 {
				ns.Kind, ns.For, ns.Within, ns.Owner = StepKindWait, "", ns.For, pick(handles)
			}
			_, err = w.s.AddStep(w.ctx, as, ref, ns)
		case 20:
			op = "apply plan"
			a, b := fmt.Sprintf("p%d-a", i), fmt.Sprintf("p%d-b", i)
			steps := []DocStep{{Slug: b, Title: "B", After: []string{a}}, {Slug: a, Title: "A", After: after}}
			if rng.IntN(2) == 0 {
				steps[0].Kind, steps[0].Until = StepKindTimer, fmt.Sprintf("+%dm", 1+rng.IntN(120))
			}
			if rng.IntN(3) == 0 {
				steps[1].Rework = []ReworkStep{{Title: "Rework", Owner: pick(handles)}, {Title: "Check", Kind: StepKindWait, Within: "1h"}}
			}
			err = w.s.ApplyPlan(w.ctx, as, ref, Document{Sections: []DocSection{{Slug: "steps", Steps: steps}}}, "r")
		case 21:
			op = "add step before"
			ns := NewStep{Title: fmt.Sprintf("Before %d", i), After: after, Before: step.Name, Owner: pick(handles), Reason: "r"}
			if rng.IntN(3) == 0 {
				ns.Kind, ns.Within = StepKindWait, fmt.Sprintf("%dm", 1+rng.IntN(120))
			}
			_, err = w.s.AddStep(w.ctx, as, ref, ns)
		case 22:
			op = "drop instead"
			err = w.s.DropStepInstead(w.ctx, as, step, "r", after)
		case 23:
			op = "edit rework"
			rework := []ReworkStep{}
			if rng.IntN(3) > 0 {
				rework = append(rework, ReworkStep{Title: "Rework", Owner: pick(handles), Fields: []DocField{{Key: "out"}}})
			}
			err = w.s.EditStep(w.ctx, as, step, StepEdit{Rework: &rework, Reason: "r"})
		case 24, 25:
			// Mostly on a waiting wait step, so most go through; the rest
			// on any step, ready and running work steps among them. The
			// keys repeat now and then.
			op = "pushback"
			if ws := waitingOf(ref); len(ws) > 0 && rng.IntN(4) > 0 {
				step.Name = pick(ws)
			}
			spec := PushbackSpec{Note: fmt.Sprintf("no @%s", pick(handles))}
			if rng.IntN(2) == 0 {
				spec.Key = fmt.Sprintf("k%d", rng.IntN(4))
			}
			if rng.IntN(3) == 0 {
				spec.Rework = &[]ReworkStep{}
			}
			_, err = w.s.Pushback(w.ctx, as, step, spec)
		case 26:
			// A group of two or three steps that chain, its last a wait
			// gate with prepared rework now and then.
			op = "apply plan with a group"
			g := DocStep{Slug: fmt.Sprintf("g%d", i), Title: "G", After: after,
				Steps: []DocStep{{Slug: "a", Title: "A", Owner: pick(handles)}, {Slug: "b", Title: "B", Owner: pick(handles)}}}
			if rng.IntN(2) == 0 {
				gate := DocStep{Slug: "c", Title: "C", Kind: StepKindWait, Within: "1h", Owner: pick(handles)}
				if rng.IntN(2) == 0 {
					gate.Rework = []ReworkStep{{Title: "Rework", Owner: pick(handles)}}
				}
				g.Steps = append(g.Steps, gate)
			}
			if rng.IntN(3) == 0 {
				g.Steps[1].After = []string{}
			}
			err = w.s.ApplyPlan(w.ctx, as, ref, Document{Sections: []DocSection{{Slug: "steps", Steps: []DocStep{g}}}}, "r")
		case 27:
			op = "move step"
			err = w.s.MoveStep(w.ctx, as, step, StepMove{Position: 1 + rng.IntN(len(slugs)+1), Reason: "r"})
		case 28:
			op = "add step at a position"
			_, err = w.s.AddStep(w.ctx, as, ref, NewStep{Title: fmt.Sprintf("At %d", i), After: after,
				Position: 1 + rng.IntN(len(slugs)+1), Owner: pick(handles), Reason: "r"})
		case 29:
			op = "edit group"
			title := fmt.Sprintf("G %d", i)
			err = w.s.EditGroup(w.ctx, as, SectionRef{Board: ref.Board, Task: ref.Task, Name: pick(groups)}, GroupEdit{Title: &title, Reason: "r"})
		case 30:
			// A run of one to three steps in plan order: often across a
			// section, into a group or around a round, which is refused.
			op = "wrap steps in a group"
			var run []string
			if len(slugs) > 0 {
				from := rng.IntN(len(slugs))
				run = slugs[from:min(len(slugs), from+1+rng.IntN(3))]
			}
			_, err = w.s.WrapGroup(w.ctx, as, ref, NewGroup{Title: "W", Slug: fmt.Sprintf("w%d", i), Steps: run, Reason: "r"})
		}
		if err != nil {
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("command %d (%s on %s): %v", i, op, step.Name, err)
			}
		} else {
			ok[op]++
		}
		for _, r := range tasks {
			w.checkTurn(r, fmt.Sprintf("after command %d (%s)", i, op))
		}
		w.checkQueues(tasks, members, fmt.Sprintf("after command %d (%s)", i, op))
	}
	t.Logf("seed %d: commands that went through: %v", *seed, ok)
}

// checkClearedFor checks that a member who just wrote on a task has no open
// mention, steering, manual or driver item left on it.
func (w *world) checkClearedFor(ref TaskRef, as Actor, when string) {
	w.t.Helper()
	id, _ := as.MemberID()
	v := w.view(ref)
	items, err := w.st.OpenAttentionOf(w.ctx, v.Task.ID, id)
	w.must(err)
	for _, a := range items {
		if a.ReasonKind != AttentionUnattended && a.ReasonKind != AttentionPushedBack {
			w.t.Fatalf("%s: %s keeps a %s item after writing", when, ref.Task, a.ReasonKind)
		}
	}
}

// checkTurn checks a task's derived state against a recomputation.
func (w *world) checkTurn(ref TaskRef, when string) {
	w.t.Helper()
	v := w.view(ref)
	task, err := w.st.TaskByID(w.ctx, v.Task.ID)
	w.must(err)
	rows, err := w.st.Steps(w.ctx, task.ID)
	w.must(err)
	links, err := w.st.AfterLinks(w.ctx, task.ID)
	w.must(err)
	rs, err := loadRounds(w.ctx, w.st.Reader, task.ID)
	w.must(err)
	held := rs.held(rows)
	want := ready(task.State, rows, links, held)
	hasTurn := false
	for _, s := range rows {
		if s.Ready != want[s.ID] {
			w.t.Fatalf("%s: %s/%s stored ready %v, recomputed %v", when, ref.Task, s.Slug, s.Ready, want[s.ID])
		}
		if s.Ready || s.State == StepRunning || s.State == StepWaiting || held[s.ID] {
			hasTurn = true
		}
		// A round is in front of its gate's turn, and rounds do not nest.
		if p, ok := rs.inRound(s.ID); ok {
			if rs.isGate(s) {
				w.t.Fatalf("%s: %s/%s is in a round and a gate", when, ref.Task, s.Slug)
			}
			if _, ok := rs.latest[p.GateID]; !ok {
				w.t.Fatalf("%s: %s/%s is in a round with no gate", when, ref.Task, s.Slug)
			}
			// A no stays inside the group: rework is in its gate's group.
			for _, g := range rows {
				if g.ID == p.GateID && g.GroupID != s.GroupID {
					w.t.Fatalf("%s: %s/%s is in group %d, and its gate %s in group %d", when, ref.Task, s.Slug, s.GroupID, g.Slug, g.GroupID)
				}
			}
		}
	}
	w.checkGroups(ref, rows, when)
	waits, err := w.st.CurrentWaits(w.ctx, task.ID)
	w.must(err)
	waiting := map[int64]bool{}
	for _, wt := range waits {
		waiting[wt.StepID] = true
	}
	for _, s := range rows {
		if (s.State == StepWaiting) != waiting[s.ID] {
			w.t.Fatalf("%s: %s/%s is %s with a current wait: %v", when, ref.Task, s.Slug, s.State, waiting[s.ID])
		}
		if s.State == StepWaiting && s.ClaimedBy != 0 {
			w.t.Fatalf("%s: %s/%s is waiting and claimed", when, ref.Task, s.Slug)
		}
	}
	un, _ := unattended(task.State, rows, want, held)
	if task.Unattended != un {
		w.t.Fatalf("%s: %s stored unattended %v, recomputed %v", when, ref.Task, task.Unattended, un)
	}
	if task.State == TaskActive && !hasTurn && !task.Unattended {
		w.t.Fatalf("%s: active task %s has no turn and is not unattended", when, ref.Task)
	}
	items := 0
	for _, a := range v.Attention {
		if a.ReasonKind != AttentionUnattended {
			continue
		}
		items++
		if !task.Unattended || a.Member != v.Driver {
			w.t.Fatalf("%s: %s has an unattended item for %s (driver %s, unattended %v)", when, ref.Task, a.Member, v.Driver, task.Unattended)
		}
	}
	if items > 1 {
		w.t.Fatalf("%s: %s has %d unattended items", when, ref.Task, items)
	}
	// A pushed_back item is open for the driver, once, on each held gate of
	// a task that is not finished, and on nothing else.
	finished := task.State == TaskDone || task.State == TaskAbandoned
	gates := map[string]int{}
	for _, a := range v.Attention {
		if a.ReasonKind != AttentionPushedBack {
			continue
		}
		gates[a.Step]++
		if a.Member != v.Driver {
			w.t.Fatalf("%s: %s has a pushed_back item for %s, not the driver %s", when, ref.Task, a.Member, v.Driver)
		}
	}
	for _, s := range rows {
		want := 0
		if held[s.ID] && !finished {
			want = 1
		}
		if n := gates[s.Slug]; n != want {
			w.t.Fatalf("%s: %s/%s has %d pushed_back items, held %v", when, ref.Task, s.Slug, n, held[s.ID])
		}
		delete(gates, s.Slug)
	}
	if len(gates) > 0 {
		w.t.Fatalf("%s: %s has pushed_back items on %v", when, ref.Task, gates)
	}
	// An overdue item is about a wait step still past its due and
	// reported, or a current ask reported past its due.
	byID := map[int64]store.Step{}
	for _, s := range rows {
		byID[s.ID] = s
	}
	now := w.clock.Now()
	askLate := map[int64]bool{}
	for _, wt := range waits {
		if wt.Flavor == FlavorAsk && wt.OverdueAt != nil {
			askLate[wt.StepID] = true
		}
		// A current ask of an active task past its due has been reported.
		if wt.Flavor == FlavorAsk && task.State == TaskActive && wt.Due != nil && !wt.Due.After(now) && wt.OverdueAt == nil {
			w.t.Fatalf("%s: the ask on %s is past its due %v and not reported", when, ref.Task, wt.Due)
		}
	}
	open, err := w.st.OpenAttention(w.ctx, task.ID)
	w.must(err)
	for _, a := range open {
		if a.ReasonKind != AttentionOverdue {
			continue
		}
		if st := byID[a.StepID]; !askLate[st.ID] && (!overdue(st, now) || st.OverdueAt == nil) {
			w.t.Fatalf("%s: %s has an overdue item on %s, which is %s, due %v, reported %v", when, ref.Task, st.Slug, st.State, st.Due, st.OverdueAt)
		}
	}
	// A wait step of an active task past its due has been reported.
	for _, s := range rows {
		if task.State == TaskActive && overdue(s, now) && s.OverdueAt == nil {
			w.t.Fatalf("%s: %s/%s is past its due %v and not reported", when, ref.Task, s.Slug, s.Due)
		}
	}
}

// checkGroups checks a task's groups against its steps, in plan order: a
// group has at least one step, and its steps are in one section with no
// other step between them.
func (w *world) checkGroups(ref TaskRef, rows []store.Step, when string) {
	w.t.Helper()
	groups, err := w.st.Groups(w.ctx, w.view(ref).Task.ID)
	w.must(err)
	ended := map[int64]bool{} // groups whose run is over
	count := map[int64]int{}
	var prev store.Step
	for i, s := range rows {
		if i > 0 && prev.GroupID != 0 && (s.GroupID != prev.GroupID || s.SectionID != prev.SectionID) {
			ended[prev.GroupID] = true
		}
		if s.GroupID != 0 {
			if ended[s.GroupID] {
				w.t.Fatalf("%s: %s/%s is apart from the rest of its group's steps", when, ref.Task, s.Slug)
			}
			count[s.GroupID]++
		}
		prev = s
	}
	for _, g := range groups {
		if count[g.ID] == 0 {
			w.t.Fatalf("%s: %s/%s is a group with no steps", when, ref.Task, g.Slug)
		}
	}
}
