package domain

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/boivie/koll/internal/store"
)

// pushback pushes a gate back and wants it to go through.
func (w *world) pushback(as Actor, ref SectionRef, spec PushbackSpec) PushbackResult {
	w.t.Helper()
	r, err := w.s.Pushback(w.ctx, as, ref, spec)
	w.must(err)
	return r
}

// row is a step as stored.
func (w *world) row(ref SectionRef) store.Step {
	w.t.Helper()
	return w.stepView(ref).Step
}

// openItems lists a task's open Attention items of one reason.
func (w *world) openItems(ref TaskRef, kind string) []AttentionView {
	w.t.Helper()
	var out []AttentionView
	for _, a := range w.view(ref).Attention {
		if a.ReasonKind == kind {
			out = append(out, a)
		}
	}
	return out
}

func (w *world) rounds(ref TaskRef) *rounds {
	w.t.Helper()
	rs, err := loadRounds(w.ctx, w.st.Reader, w.view(ref).Task.ID)
	w.must(err)
	return rs
}

func (w *world) after(ref SectionRef) []string {
	w.t.Helper()
	return w.stepView(ref).After
}

func (w *world) actor(handle string) Actor {
	w.t.Helper()
	m, err := w.st.MemberByHandle(w.ctx, handle)
	w.must(err)
	return MemberActor(m.ID)
}

// prTask is the pull request plan: the code, the PR sent, approved (a wait
// step with prepared rework, which the github agent owns), merged.
func prTask(w *world) (TaskRef, map[string]SectionRef) {
	w.t.Helper()
	if _, err := w.st.MemberByHandle(w.ctx, "gh"); err != nil {
		w.addMember("gh", KindAgent)
	}
	ref := w.task("Fix login")
	in := func(sl string) SectionRef { return w.stepIn(ref, sl) }
	add := func(ns NewStep) {
		w.t.Helper()
		_, err := w.s.AddStep(w.ctx, w.victor, ref, ns)
		w.must(err)
	}
	add(NewStep{Title: "Write the code", Owner: "pm"})
	add(NewStep{Title: "Send PR for review", Owner: "victor", After: []string{"write-the-code"}})
	add(NewStep{Title: "PR approved", Kind: StepKindWait, Owner: "gh", Within: "2d", After: []string{"send-pr-for-review"},
		Rework: []ReworkStep{{Title: "Address the review", Owner: "pm", Description: "Push the fixes."}}})
	add(NewStep{Title: "Merge PR", Owner: "victor", After: []string{"pr-approved"}})
	steps := map[string]SectionRef{}
	for _, sl := range []string{"write-the-code", "send-pr-for-review", "pr-approved", "merge-pr"} {
		steps[sl] = in(sl)
	}
	return ref, steps
}

func TestPushback_PullRequest(t *testing.T) {
	w := newWorld(t)
	ref, s := prTask(w)
	gh := w.actor("gh")
	w.must(w.s.CompleteStep(w.ctx, w.pm, s["write-the-code"], nil))
	w.must(w.s.CompleteStep(w.ctx, w.victor, s["send-pr-for-review"], nil))
	gate := s["pr-approved"]
	turn := w.clock.Now()
	if g := w.row(gate); g.State != StepWaiting || !g.StartedAt.Equal(turn) {
		t.Fatalf("gate %s, started %v", g.State, g.StartedAt)
	}

	w.clock.Advance(3 * time.Hour)
	r := w.pushback(gh, gate, PushbackSpec{Key: "review-881",
		Note: "Changes requested by @victor: https://github.com/acme/app/pull/212#pullrequestreview-881"})
	path := func(sl string) string { return "house/" + ref.Task + "/" + sl }
	if r.Number != 1 || r.Round != 2 || r.Held || r.Repeated || !slices.Equal(r.Steps, []string{path("address-the-review")}) {
		t.Fatalf("result %+v", r)
	}
	// The gate is back to open, not started, its within due counted again
	// from its next turn; the rework is in front of it, ready; the step
	// after it waits on.
	g := w.row(gate)
	if g.State != StepOpen || g.StartedAt != nil || g.Due != nil || g.Ready || g.Within != "2d" {
		t.Fatalf("gate %+v", g)
	}
	rework := w.stepIn(ref, "address-the-review")
	if rw := w.stepView(rework); !rw.Step.Ready || rw.Owner != "pm" || rw.Step.Description != "Push the fixes." || len(rw.After) != 0 {
		t.Fatalf("rework %+v", rw)
	}
	if after := w.after(gate); !slices.Equal(after, []string{"send-pr-for-review", "address-the-review"}) {
		t.Fatalf("gate after %v", after)
	}
	if w.row(s["merge-pr"]).Ready {
		t.Fatal("merge is ready on a no")
	}
	if got := w.slugsIn(ref, "steps"); !slices.Equal(got, []string{"write-the-code", "send-pr-for-review", "address-the-review", "pr-approved", "merge-pr"}) {
		t.Fatalf("plan %v", got)
	}
	rs := w.rounds(ref)
	p := rs.latest[g.ID]
	if p.Number != 1 || !p.TurnStartedAt.Equal(turn) || p.Key != "review-881" || p.CommentID != r.CommentID || !strings.HasPrefix(p.Note, "Changes requested") {
		t.Fatalf("pushback %+v", p)
	}
	if in, ok := rs.inRound(w.row(rework).ID); !ok || in.ID != p.ID {
		t.Fatal("the rework is not in the round")
	}
	// The note is a comment by the pusher, and its mention works; it steers
	// nobody, and holds nothing for the driver.
	v := w.view(ref)
	if c := v.Comments[len(v.Comments)-1]; c.Author != "gh" || c.Step != "pr-approved" || c.ID != r.CommentID {
		t.Fatalf("comment %+v", c)
	}
	if m := w.openItems(ref, AttentionMention); len(m) != 1 || m[0].Member != "victor" {
		t.Fatalf("mentions %+v", m)
	}
	if len(w.openItems(ref, AttentionSteering)) != 0 || len(w.openItems(ref, AttentionPushedBack)) != 0 {
		t.Fatalf("attention %+v", v.Attention)
	}
	hs := withoutAttention(w.history(ref))
	n := slices.Index(kinds(hs), "step.pushed_back")
	if got := kinds(hs[n:]); !slices.Equal(got, []string{"step.pushed_back", "comment.added", "step.added", "step.edited", "step.ready"}) {
		t.Fatalf("history %v", got)
	}
	pb := hs[n].data
	if pb["number"] != float64(1) || pb["round"] != float64(2) || pb["key"] != "review-881" || pb["held"] != false ||
		pb["comment_id"] != float64(r.CommentID) || pb["turn_started_at"] != store.FormatTime(turn) || pb["state_before"] != StepWaiting {
		t.Fatalf("step.pushed_back %+v", pb)
	}
	if rw, _ := pb["rework"].([]any); len(rw) != 1 || rw[0] != path("address-the-review") {
		t.Fatalf("rework %v", pb["rework"])
	}
	if a := hs[n+2].data; a["round"] != float64(2) || a["before"] != path("pr-approved") {
		t.Fatalf("step.added %+v", a)
	}
	if e := hs[n+3].data; e["step"] != path("pr-approved") || !slices.Equal(dataStrs(e, "changed"), []string{"after"}) {
		t.Fatalf("step.edited %+v", e)
	}

	// The watcher sees review 881 again: nothing changes, and it hears what
	// the first pushback did.
	before := len(w.history(ref))
	again := w.pushback(gh, gate, PushbackSpec{Key: "review-881", Note: "Changes requested again?"})
	if !again.Repeated || again.Number != 1 || again.Round != 2 || !slices.Equal(again.Steps, r.Steps) || again.Held {
		t.Fatalf("repeat %+v", again)
	}
	if len(w.history(ref)) != before {
		t.Fatal("a repeated key wrote history")
	}

	// The rework done, the gate waits again, the reviewer's clock started
	// over.
	w.clock.Advance(time.Hour)
	w.must(w.s.CompleteStep(w.ctx, w.pm, rework, nil))
	g = w.row(gate)
	if g.State != StepWaiting || !g.StartedAt.Equal(w.clock.Now()) || !g.Due.Equal(w.clock.Now().Add(48*time.Hour)) {
		t.Fatalf("gate %s, started %v, due %v", g.State, g.StartedAt, g.Due)
	}

	// Changes requested again: round 3 is address-the-review-2, after
	// nothing (what came before is done) and in front of the gate.
	r = w.pushback(gh, gate, PushbackSpec{Key: "review-902", Note: "Changes requested by anna again"})
	if r.Number != 2 || r.Round != 3 || !slices.Equal(r.Steps, []string{path("address-the-review-2")}) {
		t.Fatalf("result %+v", r)
	}
	if after := w.after(gate); !slices.Equal(after, []string{"send-pr-for-review", "address-the-review", "address-the-review-2"}) {
		t.Fatalf("gate after %v", after)
	}
	// The comments question the approach: victor puts a step of his own in
	// front of the rework, and it joins round 3.
	sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Agree the approach with anna", Before: "address-the-review-2"})
	w.must(err)
	if p, ok := w.rounds(ref).inRound(w.row(w.stepIn(ref, sl)).ID); !ok || p.Number != 2 {
		t.Fatalf("agree is in round %+v, %v", p, ok)
	}
	if a := lastOf(w.history(ref), "step.added").data; a["round"] != float64(3) {
		t.Fatalf("step.added %+v", a)
	}
	// Approved: the gate is done and its loop over.
	w.must(w.s.CompleteStep(w.ctx, gh, gate, nil))
	if !w.row(s["merge-pr"]).Ready {
		t.Fatal("merge is not ready after the yes")
	}
}

// paintTask is a fence to paint: the paint ordered, then delivered (a wait
// step victor owns, no prepared rework, waiting), then the painting.
func paintTask(w *world) (TaskRef, SectionRef) {
	w.t.Helper()
	ref := w.task("Fence")
	order := w.step(ref, "Order paint")
	_, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Paint delivered", Kind: StepKindWait, Owner: "victor", Within: "5d", After: []string{"order-paint"}})
	w.must(err)
	w.step(ref, "Paint the fence", "paint-delivered")
	w.must(w.s.CompleteStep(w.ctx, w.victor, order, nil))
	gate := w.stepIn(ref, "paint-delivered")
	if w.row(gate).State != StepWaiting {
		w.t.Fatal("the delivery is not waiting")
	}
	return ref, gate
}

func TestPushback_PaintAgain(t *testing.T) {
	w := newWorld(t)
	ref, gate := paintTask(w)
	r := w.pushback(w.victor, gate, PushbackSpec{Note: "The paint shop is out of Falu red"})
	if !r.Held || len(r.Steps) != 0 || r.Round != 2 {
		t.Fatalf("result %+v", r)
	}
	// Held: neither ready nor waiting, the driver's turn through its
	// pushed_back item, and the task not unattended.
	if g := w.row(gate); g.State != StepOpen || g.Ready || g.StartedAt != nil {
		t.Fatalf("gate %+v", g)
	}
	if !w.rounds(ref).heldGate(w.row(gate)) {
		t.Fatal("not held")
	}
	items := w.openItems(ref, AttentionPushedBack)
	if len(items) != 1 || items[0].Member != "victor" || items[0].Step != "paint-delivered" ||
		!strings.Contains(items[0].ReasonText, "out of Falu red") || !strings.Contains(items[0].ReasonText, "--before paint-delivered") {
		t.Fatalf("items %+v", items)
	}
	v := w.view(ref)
	if v.Task.Unattended || len(w.openItems(ref, AttentionUnattended)) != 0 {
		t.Fatal("a held gate left the task unattended")
	}
	if h := lastOf(w.history(ref), "step.pushed_back").data; h["held"] != true {
		t.Fatalf("history %+v", h)
	}
	q, err := w.s.Queue(w.ctx, w.victor)
	w.must(err)
	if !slices.ContainsFunc(q, func(i QueueItem) bool { return i.AttentionKind == AttentionPushedBack && i.Step == "paint-delivered" }) {
		t.Fatalf("queue %+v", q)
	}
	// Pushing a held gate back again is refused, and acking leaves the
	// item: it is the driver's turn until the hold ends.
	_, err = w.s.Pushback(w.ctx, w.victor, gate, PushbackSpec{Note: "still out"})
	if e := wantCode(t, err, CodeConflict); !strings.Contains(e.Message, "held") {
		t.Fatal(e.Message)
	}
	_, err = w.s.Ack(w.ctx, w.victor, ref)
	w.must(err)
	if len(w.openItems(ref, AttentionPushedBack)) != 1 {
		t.Fatal("ack cleared the pushed_back item")
	}
	// It moves with the driver.
	w.must(w.s.SetDriver(w.ctx, w.victor, ref, "pm", ""))
	if items := w.openItems(ref, AttentionPushedBack); len(items) != 1 || items[0].Member != "pm" {
		t.Fatalf("items %+v", items)
	}
	w.must(w.s.SetDriver(w.ctx, w.victor, ref, "victor", ""))

	// Another store will deliver: both steps join round 2, which ends the
	// hold; a step after them but not in front of the gate does not.
	find, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Find a store with Falu red", Before: "paint-delivered"})
	w.must(err)
	if len(w.openItems(ref, AttentionPushedBack)) != 0 {
		t.Fatal("the item outlived the hold")
	}
	if w.rounds(ref).heldGate(w.row(gate)) {
		t.Fatal("still held")
	}
	there, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Order the paint there", After: []string{find}, Before: "paint-delivered"})
	w.must(err)
	cancel, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Cancel order 123", After: []string{find}})
	w.must(err)
	rs := w.rounds(ref)
	for sl, want := range map[string]bool{find: true, there: true, cancel: false} {
		if _, in := rs.inRound(w.row(w.stepIn(ref, sl)).ID); in != want {
			t.Errorf("%s in round: %v", sl, in)
		}
	}
	if after := w.after(gate); !slices.Equal(after, []string{"order-paint", find, there}) {
		t.Fatalf("gate after %v", after)
	}
	// Done, the delivery waits again, five days from then.
	w.clock.Advance(time.Hour)
	w.must(w.s.CompleteStep(w.ctx, w.victor, w.stepIn(ref, find), nil))
	w.must(w.s.CompleteStep(w.ctx, w.victor, w.stepIn(ref, there), nil))
	if g := w.row(gate); g.State != StepWaiting || !g.Due.Equal(w.clock.Now().Add(5*24*time.Hour)) {
		t.Fatalf("gate %s due %v", g.State, g.Due)
	}
}

func TestPushback_PaintInstead(t *testing.T) {
	w := newWorld(t)
	ref, gate := paintTask(w)
	w.pushback(w.victor, gate, PushbackSpec{Note: "The paint shop is out of Falu red"})
	fetch, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Fetch the paint at the hardware store", After: []string{"paint-delivered"}})
	w.must(err)
	// After the gate, not in front of it: no round, still held.
	if _, in := w.rounds(ref).inRound(w.row(w.stepIn(ref, fetch)).ID); in || len(w.openItems(ref, AttentionPushedBack)) != 1 {
		t.Fatal("the other route joined the round")
	}
	// Dropped as not needed, the painting would go on as if the paint had
	// come: refused, naming it and both ways out.
	err = w.s.DropStep(w.ctx, w.victor, gate, "out of stock")
	e := wantCode(t, err, CodeConflict)
	for _, want := range []string{"paint-the-fence", "--instead", "drop them first", "out of Falu red"} {
		if !strings.Contains(e.Message, want) {
			t.Errorf("message %q lacks %q", e.Message, want)
		}
	}
	w.must(w.s.DropStepInstead(w.ctx, w.victor, gate, "The hardware store has it", []string{fetch}))
	if !w.row(w.stepIn(ref, fetch)).Ready {
		t.Fatal("the other route is not ready")
	}
	if after := w.after(w.stepIn(ref, "paint-the-fence")); !slices.Equal(after, []string{fetch}) {
		t.Fatalf("paint after %v", after)
	}
	if len(w.openItems(ref, AttentionPushedBack)) != 0 {
		t.Fatal("the item outlived the drop")
	}
	if d := w.detail(gate); !slices.Equal(d.Step.Instead, []string{fetch}) {
		t.Fatalf("instead %v", d.Step.Instead)
	}
}

func TestPushback_DropAGateThatSaidNo(t *testing.T) {
	w := newWorld(t)
	_, s := prTask(w)
	w.must(w.s.CompleteStep(w.ctx, w.pm, s["write-the-code"], nil))
	w.must(w.s.CompleteStep(w.ctx, w.victor, s["send-pr-for-review"], nil))
	gate := s["pr-approved"]
	w.pushback(w.victor, gate, PushbackSpec{Note: "rejected"})
	// Refused while rework is under way, as while held.
	wantCode(t, w.s.DropStep(w.ctx, w.victor, gate, "r"), CodeConflict)
	// With nothing after it unfinished, it is just a drop.
	w.must(w.s.DropStep(w.ctx, w.victor, s["merge-pr"], "we won't take it"))
	w.must(w.s.DropStep(w.ctx, w.victor, gate, "we won't take it"))
	// Once its turn has come again it is an ordinary drop.
	ref2, gate2 := paintTask(w)
	w.pushback(w.victor, gate2, PushbackSpec{Note: "out"})
	_, err := w.s.AddStep(w.ctx, w.victor, ref2, NewStep{Title: "Order elsewhere", Before: "paint-delivered"})
	w.must(err)
	w.must(w.s.CompleteStep(w.ctx, w.victor, w.stepIn(ref2, "order-elsewhere"), nil))
	w.must(w.s.DropStep(w.ctx, w.victor, gate2, "do not need it"))
}

func TestPushback_Refused(t *testing.T) {
	w := newWorld(t)
	ref, s := prTask(w)
	gate := s["pr-approved"]
	note := PushbackSpec{Note: "no"}
	for _, c := range []struct {
		name string
		ref  SectionRef
		spec PushbackSpec
		code Code
		want string
	}{
		{"before its turn", gate, note, CodeConflict, "has not had its turn"},
		{"a work step before its turn", s["merge-pr"], note, CodeConflict, "not ready"},
		{"no note", gate, PushbackSpec{Note: "  "}, CodeInvalid, "--note"},
	} {
		_, err := w.s.Pushback(w.ctx, w.victor, c.ref, c.spec)
		if e := wantCode(t, err, c.code); !strings.Contains(e.Message, c.want) {
			t.Errorf("%s: %s", c.name, e.Message)
		}
	}
	timer, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Let it dry", Kind: StepKindTimer, For: "1d"})
	w.must(err)
	_, err = w.s.Pushback(w.ctx, w.victor, w.stepIn(ref, timer), note)
	if e := wantCode(t, err, CodeConflict); !strings.Contains(e.Message, "timer") {
		t.Error(e.Message)
	}

	w.must(w.s.CompleteStep(w.ctx, w.pm, s["write-the-code"], nil))
	w.must(w.s.CompleteStep(w.ctx, w.victor, s["send-pr-for-review"], nil))
	w.pushback(w.victor, gate, note)
	// A step in a round is not a gate: rounds do not nest.
	_, err = w.s.Pushback(w.ctx, w.victor, w.stepIn(ref, "address-the-review"), note)
	if e := wantCode(t, err, CodeConflict); !strings.Contains(e.Message, "--before address-the-review") {
		t.Error(e.Message)
	}
	// Nor is a step with rework put in front of a gate in its round.
	_, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Check", Before: "address-the-review", Rework: review()})
	if e := wantCode(t, err, CodeInvalid); !strings.Contains(e.Message, "rounds do not nest") {
		t.Error(e.Message)
	}
	// A gate cannot become a timer.
	w.must(w.s.CompleteStep(w.ctx, w.pm, w.stepIn(ref, "address-the-review"), nil))
	w.must(w.s.CompleteStep(w.ctx, w.victor, gate, nil))
	_, err = w.s.Pushback(w.ctx, w.victor, gate, note)
	wantCode(t, err, CodeConflict)
}

// An absolute due stays when the gate is pushed back: every turn waits for
// the same moment.
func TestPushback_KeepsAnAbsoluteDue(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Loan")
	due := "2027-03-01T09:00:00Z"
	w.must(w.s.CompleteStep(w.ctx, w.victor, w.step(ref, "Apply"), nil))
	sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Loan granted", Kind: StepKindWait, Owner: "victor", Due: due, After: []string{"apply"}})
	w.must(err)
	gate := w.stepIn(ref, sl)
	before := w.row(gate).Due
	w.pushback(w.victor, gate, PushbackSpec{Note: "refused"})
	if g := w.row(gate); g.Due == nil || !g.Due.Equal(*before) {
		t.Fatalf("due %v, was %v", g.Due, before)
	}
}

// An agent's pushback that adds a human's rework is an agent edit to human
// work; a wait gate's overdue report ends with its turn.
func TestPushback_ByAnAgent(t *testing.T) {
	w := newWorld(t)
	gh := w.addMember("gh", KindAgent)
	ref := w.task("Fix login")
	w.must(w.s.CompleteStep(w.ctx, w.victor, w.step(ref, "Send PR"), nil))
	sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "PR approved", Kind: StepKindWait, Owner: "gh", Within: "1h",
		After: []string{"send-pr"}, Rework: []ReworkStep{{Title: "Address the review", Owner: "victor"}, {Title: "CI green", Kind: StepKindWait, Owner: "gh", Within: "1h"}}})
	w.must(err)
	gate := w.stepIn(ref, sl)
	w.clock.Advance(2 * time.Hour)
	_, err = w.s.ReportOverdue(w.ctx)
	w.must(err)
	if len(w.openItems(ref, AttentionOverdue)) != 1 {
		t.Fatal("no overdue item")
	}
	r := w.pushback(gh, gate, PushbackSpec{Note: "changes requested", Key: "r1"})
	if len(r.Steps) != 2 {
		t.Fatalf("result %+v", r)
	}
	if len(w.openItems(ref, AttentionOverdue)) != 0 || w.row(gate).OverdueAt != nil {
		t.Fatal("the overdue report outlived the turn")
	}
	h := lastOf(w.history(ref), "step.pushed_back").data
	if got := dataStrs(h, "human_owners"); !slices.Equal(got, []string{"victor"}) {
		t.Fatalf("human_owners %v", got)
	}
	var added []historyEntry
	for _, e := range w.history(ref) {
		if e.kind == "step.added" && e.data["round"] != nil {
			added = append(added, e)
		}
	}
	if len(added) != 2 || added[0].data["human_owned_by_agent"] != true || added[1].data["human_owned_by_agent"] != false {
		t.Fatalf("added %+v", added)
	}
	// Chained: CI green after the review, the gate after CI green.
	if after := w.after(w.stepIn(ref, "ci-green")); !slices.Equal(after, []string{"address-the-review"}) {
		t.Fatalf("ci after %v", after)
	}
	if after := w.after(gate); !slices.Equal(after, []string{"send-pr", "ci-green"}) {
		t.Fatalf("gate after %v", after)
	}
}

// A step put in front of a rework step by an after edit, or by koll wait,
// joins its round; a gate does not, nor a step already in a round.
func TestPushback_Joining(t *testing.T) {
	w := newWorld(t)
	ref, s := prTask(w)
	w.must(w.s.CompleteStep(w.ctx, w.pm, s["write-the-code"], nil))
	w.must(w.s.CompleteStep(w.ctx, w.victor, s["send-pr-for-review"], nil))
	w.pushback(w.victor, s["pr-approved"], PushbackSpec{Note: "changes"})
	rework := w.stepIn(ref, "address-the-review")
	// koll wait on the running rework adds a wait step in front of it,
	// which joins its round.
	w.must(w.s.ClaimStep(w.ctx, w.pm, rework))
	wsl, err := w.s.WaitStep(w.ctx, w.pm, rework, WaitSpec{On: "CI green", Until: "+1h"})
	w.must(err)
	if p, in := w.rounds(ref).inRound(w.row(w.stepIn(ref, wsl)).ID); !in || p.Number != 1 {
		t.Fatal("the wait step did not join")
	}
	if a := lastOf(w.history(ref), "step.added").data; a["round"] != float64(2) {
		t.Fatalf("step.added %+v", a)
	}
	side := w.step(ref, "Update the docs")
	gated, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Docs reviewed", Rework: []ReworkStep{{Title: "Fix docs"}}})
	w.must(err)
	after := []string{wsl, side.Name, gated}
	w.must(w.s.EditStep(w.ctx, w.victor, rework, StepEdit{After: &after}))
	rs := w.rounds(ref)
	if _, in := rs.inRound(w.row(side).ID); !in {
		t.Fatal("the docs did not join")
	}
	if _, in := rs.inRound(w.row(w.stepIn(ref, gated)).ID); in {
		t.Fatal("a gate joined a round")
	}
	e := lastOf(w.history(ref), "step.edited").data
	if j, _ := e["joined"].([]any); len(j) != 1 || e["round"] != nil {
		t.Fatalf("step.edited %+v", e)
	}
}

// The driver's item stays while the task is on hold and goes when it is
// finished.
func TestPushback_HeldOnAFinishedTask(t *testing.T) {
	w := newWorld(t)
	ref, gate := paintTask(w)
	w.pushback(w.victor, gate, PushbackSpec{Note: "out"})
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskOnHold, "", ""))
	if len(w.openItems(ref, AttentionPushedBack)) != 1 {
		t.Fatal("on hold, the item went")
	}
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskAbandoned, "", ""))
	if len(w.openItems(ref, AttentionPushedBack)) != 0 {
		t.Fatal("abandoned, the item stayed")
	}
}

// draftTask is a draft an agent writes and a human reviews: the review is
// a work gate whose rework goes back to the agent.
func draftTask(w *world) (TaskRef, map[string]SectionRef) {
	w.t.Helper()
	ref := w.task("Newsletter")
	add := func(ns NewStep) {
		w.t.Helper()
		_, err := w.s.AddStep(w.ctx, w.victor, ref, ns)
		w.must(err)
	}
	add(NewStep{Title: "Write the draft", Owner: "pm"})
	add(NewStep{Title: "Review the draft", Owner: "victor", After: []string{"write-the-draft"},
		Rework: []ReworkStep{{Title: "Revise the draft", Owner: "pm"}}})
	add(NewStep{Title: "Send it", Owner: "victor", After: []string{"review-the-draft"}})
	steps := map[string]SectionRef{}
	for _, sl := range []string{"write-the-draft", "review-the-draft", "revise-the-draft", "send-it"} {
		steps[sl] = w.stepIn(ref, sl)
	}
	return ref, steps
}

// A human reviewing an agent's draft pushes back instead of completing:
// the revision is the agent's, the review comes round to him again when it
// is done, and each turn began when the review was last ready.
func TestPushback_DraftReviewed(t *testing.T) {
	w := newWorld(t)
	ref, s := draftTask(w)
	gate := s["review-the-draft"]
	w.must(w.s.CompleteStep(w.ctx, w.pm, s["write-the-draft"], nil))
	turn1 := w.clock.Now()
	if !w.row(gate).Ready {
		t.Fatal("the review is not ready")
	}
	w.clock.Advance(time.Hour)
	w.must(w.s.ClaimStep(w.ctx, w.victor, gate))
	w.clock.Advance(time.Hour)
	r := w.pushback(w.victor, gate, PushbackSpec{Note: "The tone is wrong: warmer, and shorter."})
	path := func(sl string) string { return "house/" + ref.Task + "/" + sl }
	if r.Number != 1 || r.Round != 2 || r.Held || !slices.Equal(r.Steps, []string{path("revise-the-draft")}) {
		t.Fatalf("result %+v", r)
	}
	// Released and back to open; the revision is the agent's and ready;
	// sending waits for a yes.
	g := w.row(gate)
	if g.State != StepOpen || g.Ready || g.ClaimedBy != 0 || g.ClaimedAt != nil {
		t.Fatalf("gate %+v", g)
	}
	if rv := w.stepView(s["revise-the-draft"]); !rv.Step.Ready || rv.Owner != "pm" {
		t.Fatalf("revision %+v", rv)
	}
	if w.row(s["send-it"]).Ready {
		t.Fatal("send is ready on a no")
	}
	if got := w.slugsIn(ref, "steps"); !slices.Equal(got, []string{"write-the-draft", "revise-the-draft", "review-the-draft", "send-it"}) {
		t.Fatalf("plan %v", got)
	}
	// The turn began when the review was ready, not when it was claimed.
	if p := w.rounds(ref).latest[g.ID]; !p.TurnStartedAt.Equal(turn1) {
		t.Fatalf("turn 1 began %v, want %v", p.TurnStartedAt, turn1)
	}
	h := lastOf(w.history(ref), "step.pushed_back").data
	if h["claimed_by"] != "victor" || h["state_before"] != StepRunning || h["turn_started_at"] != store.FormatTime(turn1) {
		t.Fatalf("history %+v", h)
	}
	// Nobody holds it now, and nothing is claimed for the driver to see.
	if len(w.openItems(ref, AttentionPushedBack)) != 0 {
		t.Fatal("held with rework in front of it")
	}

	// Revised: the review is the human's turn again, and a second no, on a
	// review nobody claimed, opens round 3.
	w.clock.Advance(time.Hour)
	w.must(w.s.CompleteStep(w.ctx, w.pm, s["revise-the-draft"], nil))
	turn2 := w.clock.Now()
	if g := w.row(gate); !g.Ready || g.State != StepOpen {
		t.Fatalf("gate after the revision %+v", g)
	}
	w.clock.Advance(30 * time.Minute)
	r = w.pushback(w.victor, gate, PushbackSpec{Note: "Still too long."})
	if r.Number != 2 || r.Round != 3 || !slices.Equal(r.Steps, []string{path("revise-the-draft-2")}) {
		t.Fatalf("result %+v", r)
	}
	if p := w.rounds(ref).latest[g.ID]; !p.TurnStartedAt.Equal(turn2) {
		t.Fatalf("turn 2 began %v, want %v", p.TurnStartedAt, turn2)
	}
	w.must(w.s.CompleteStep(w.ctx, w.pm, w.stepIn(ref, "revise-the-draft-2"), nil))
	w.must(w.s.CompleteStep(w.ctx, w.victor, gate, nil))
	if !w.row(s["send-it"]).Ready {
		t.Fatal("send is not ready after a yes")
	}
}

// A work gate is pushed back by whoever holds it, or by anyone when nobody
// does; an agent cannot take another member's claim, as for completing. A
// held work gate is nobody's turn but the driver's, so it cannot be claimed.
func TestPushback_WorkGateClaims(t *testing.T) {
	w := newWorld(t)
	ref, s := draftTask(w)
	gate := s["review-the-draft"]
	note := PushbackSpec{Note: "no", Rework: &[]ReworkStep{}}

	// Before its turn.
	_, err := w.s.Pushback(w.ctx, w.victor, gate, note)
	if e := wantCode(t, err, CodeConflict); !strings.Contains(e.Message, "not ready") {
		t.Error(e.Message)
	}
	w.must(w.s.CompleteStep(w.ctx, w.pm, s["write-the-draft"], nil))

	// Victor holds it: the agent may not push it back.
	w.must(w.s.ClaimStep(w.ctx, w.victor, gate))
	_, err = w.s.Pushback(w.ctx, w.pm, gate, note)
	if e := wantCode(t, err, CodeClaimed); e.Details.Claimant != "victor" {
		t.Errorf("claimant %q", e.Details.Claimant)
	}
	if g := w.row(gate); g.State != StepRunning || len(w.rounds(ref).latest) != 0 {
		t.Fatalf("a refused pushback changed the gate: %+v", g)
	}

	// Held, with nothing in front of it: the driver's turn, not the
	// reviewer's. It cannot be claimed, pushed back or completed.
	r := w.pushback(w.victor, gate, note)
	if !r.Held || w.row(gate).ClaimedBy != 0 {
		t.Fatalf("result %+v", r)
	}
	if len(w.openItems(ref, AttentionPushedBack)) != 1 {
		t.Fatal("no pushed_back item for the driver")
	}
	if e := wantCode(t, w.s.ClaimStep(w.ctx, w.victor, gate), CodeNotReady); !strings.Contains(e.Message, "held") {
		t.Error(e.Message)
	}
	_, err = w.s.Pushback(w.ctx, w.victor, gate, note)
	if e := wantCode(t, err, CodeConflict); !strings.Contains(e.Message, "held") {
		t.Error(e.Message)
	}
	wantCode(t, w.s.CompleteStep(w.ctx, w.victor, gate, nil), CodeNotReady)

	// A step put in front of it ends the hold; done, the gate's turn comes.
	_, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Shorten it", Owner: "pm", Before: "review-the-draft"})
	w.must(err)
	if len(w.openItems(ref, AttentionPushedBack)) != 0 {
		t.Fatal("the pushed_back item outlived the hold")
	}
	w.must(w.s.CompleteStep(w.ctx, w.pm, w.stepIn(ref, "shorten-it"), nil))

	// The agent holds it now: it may push back its own claim, which is
	// let go.
	w.must(w.s.ClaimStep(w.ctx, w.pm, gate))
	w.pushback(w.pm, gate, PushbackSpec{Note: "the sources do not check out"})
	if g := w.row(gate); g.ClaimedBy != 0 || g.State != StepOpen {
		t.Fatalf("gate %+v", g)
	}
	w.must(w.s.CompleteStep(w.ctx, w.pm, w.stepIn(ref, "revise-the-draft"), nil))

	// A human may push back a gate an agent holds, as a human may release
	// any claim.
	w.must(w.s.ClaimStep(w.ctx, w.pm, gate))
	w.pushback(w.victor, gate, PushbackSpec{Note: "not yet good"})
	w.must(w.s.CompleteStep(w.ctx, w.pm, w.stepIn(ref, "revise-the-draft-2"), nil))

	// Paused on an ask, it is not its turn to answer no.
	w.must(w.s.AskStep(w.ctx, w.victor, gate, Ask{To: []string{"pm"}, Prompt: "Which list?"}))
	_, err = w.s.Pushback(w.ctx, w.victor, gate, note)
	if e := wantCode(t, err, CodeConflict); !strings.Contains(e.Message, "ask") {
		t.Error(e.Message)
	}
}
