package domain

import (
	"slices"
	"strings"
	"testing"

	"github.com/boivie/koll/internal/store"
)

func (w *world) stepIn(ref TaskRef, sl string) SectionRef {
	return SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
}

func (w *world) detail(ref SectionRef) StepDetail {
	w.t.Helper()
	d, err := w.s.StepDetail(w.ctx, w.victor, ref)
	w.must(err)
	return d
}

// slugsIn lists a section's steps in order.
func (w *world) slugsIn(ref TaskRef, section string) []string {
	w.t.Helper()
	var out []string
	for _, sec := range w.view(ref).Sections {
		if sec.Slug != section {
			continue
		}
		for _, st := range sec.Steps {
			out = append(out, st.Step.Slug)
		}
	}
	return out
}

func review() []ReworkStep {
	return []ReworkStep{
		{Title: "Address the review", Owner: "pm", Description: "Push the fixes.", Fields: []DocField{{Key: "commit"}}},
		{Title: "CI green", Kind: StepKindWait, Owner: "pm", Within: "1d"},
	}
}

func TestRework_AddStep(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Fix login")
	sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "PR approved", Kind: StepKindWait, Within: "2d", Rework: review()})
	w.must(err)
	d := w.detail(w.stepIn(ref, sl))
	if len(d.Step.Rework) != 2 || d.Step.Rework[0].Title != "Address the review" || d.Step.Rework[0].Fields[0].Key != "commit" ||
		d.Step.Rework[1].Kind != StepKindWait || d.Step.Rework[1].Within != "1d" {
		t.Fatalf("rework %+v", d.Step.Rework)
	}
	h := lastOf(w.history(ref), "step.added")
	if rw, _ := h.data["rework"].([]any); len(rw) != 2 {
		t.Fatalf("history %+v", h.data)
	}
	// A step without rework says nothing about it.
	plain := w.step(ref, "Merge")
	if d := w.detail(plain); d.Step.Rework != nil {
		t.Fatalf("rework %+v", d.Step.Rework)
	}
	if _, ok := lastOf(w.history(ref), "step.added").data["rework"]; ok {
		t.Fatal("history has rework")
	}

	for _, c := range []struct {
		name string
		ns   NewStep
		want string
	}{
		{"on a timer", NewStep{Title: "T", Kind: StepKindTimer, For: "1d", Rework: review()}, "a timer cannot carry rework"},
		{"no title", NewStep{Title: "G", Rework: []ReworkStep{{Owner: "pm"}}}, "rework[0]: step title"},
		{"a wait without within", NewStep{Title: "G", Rework: []ReworkStep{{Title: "A"}, {Title: "W", Kind: StepKindWait}}}, "rework[1]: a wait step needs a due"},
		{"an owner off the board", NewStep{Title: "G", Rework: []ReworkStep{{Title: "A", Owner: "eva"}}}, "rework[0]:"},
		{"a timer with an owner", NewStep{Title: "G", Rework: []ReworkStep{{Title: "A", Kind: StepKindTimer, For: "1d", Owner: "pm"}}}, "rework[0]: a timer has no owner"},
		{"a bad slug", NewStep{Title: "G", Rework: []ReworkStep{{Title: "A", Slug: "Bad Slug"}}}, "rework[0]: slug"},
	} {
		_, err := w.s.AddStep(w.ctx, w.victor, ref, c.ns)
		e := wantCode(t, err, CodeInvalid)
		if !strings.Contains(e.Message, c.want) {
			t.Errorf("%s: %q, want %q", c.name, e.Message, c.want)
		}
	}
}

func TestRework_EditStep(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Fix login")
	gate := w.step(ref, "PR approved")
	rw := review()
	w.must(w.s.EditStep(w.ctx, w.pm, gate, StepEdit{Rework: &rw, Reason: "a review may come back"}))
	h := lastOf(w.history(ref), "step.edited")
	if !slices.Equal(dataStrs(h.data, "changed"), []string{"rework"}) || h.reason != "a review may come back" {
		t.Fatalf("history %+v", h)
	}
	if d := w.detail(gate); len(d.Step.Rework) != 2 || d.Step.Step.Version != 2 {
		t.Fatalf("rework %+v, version %d", d.Step.Rework, d.Step.Step.Version)
	}
	// The same rework again changes nothing.
	n := len(w.history(ref))
	w.must(w.s.EditStep(w.ctx, w.pm, gate, StepEdit{Rework: &rw, Reason: "r"}))
	if len(w.history(ref)) != n {
		t.Fatal("the same rework wrote history")
	}
	// A step with rework cannot become a timer.
	timer, forD := StepKindTimer, "1d"
	e := wantCode(t, w.s.EditStep(w.ctx, w.victor, gate, StepEdit{Kind: &timer, For: &forD}), CodeInvalid)
	if !strings.Contains(e.Message, "timer cannot carry rework") {
		t.Fatal(e.Message)
	}
	// An empty list removes it.
	none := []ReworkStep{}
	w.must(w.s.EditStep(w.ctx, w.victor, gate, StepEdit{Rework: &none}))
	if d := w.detail(gate); d.Step.Rework != nil || d.Step.Step.Rework != "" {
		t.Fatalf("rework %+v", d.Step.Rework)
	}
	if h := lastOf(w.history(ref), "step.edited"); !slices.Equal(dataStrs(h.data, "changed"), []string{"rework"}) {
		t.Fatalf("history %+v", h)
	}
	// Entries are checked as when the step is added.
	bad := []ReworkStep{{Title: "A", Owner: "nobody-here"}}
	wantCode(t, w.s.EditStep(w.ctx, w.victor, gate, StepEdit{Rework: &bad}), CodeInvalid)

	// A step in a round cannot carry rework: rounds do not nest.
	inRound := w.step(ref, "Address the review")
	_, err := w.s.run(w.ctx, w.victor, func(c *cmd) error {
		pc, st, err := c.openStep(gate)
		if err != nil {
			return err
		}
		rs, err := pc.step(inRound.Name)
		if err != nil {
			return err
		}
		cid, err := c.tx.InsertComment(c.ctx, store.Comment{TaskID: pc.task.ID, StepID: st.ID, AuthorID: pc.me.ID, Body: "no", CreatedAt: c.now})
		if err != nil {
			return err
		}
		id, err := c.tx.InsertPushback(c.ctx, store.Pushback{TaskID: pc.task.ID, GateID: st.ID, Number: 1, TurnStartedAt: c.now,
			PushedBackAt: c.now, PushedBackBy: pc.me.ID, CommentID: cid})
		if err != nil {
			return err
		}
		return c.tx.AddRoundStep(c.ctx, rs.ID, id)
	})
	w.must(err)
	e = wantCode(t, w.s.EditStep(w.ctx, w.victor, inRound, StepEdit{Rework: &rw}), CodeInvalid)
	if !strings.Contains(e.Message, "in a round") {
		t.Fatal(e.Message)
	}
	// Removing none from it is no change, and is not refused.
	w.must(w.s.EditStep(w.ctx, w.victor, inRound, StepEdit{Rework: &none}))
}

func TestRework_PlanDocument(t *testing.T) {
	w := newWorld(t)
	d, err := ParseDocument([]byte(`
title: Fix login
sections:
  - slug: steps
    title: Steps
    steps:
      - slug: pr-approved
        title: PR approved
        kind: wait
        owner: pm
        within: 2d
        rework:
          - slug: address-the-review
            title: Address the review
            owner: pm
            fields: [{key: commit}]
      - title: Merge
        after: [pr-approved]
`))
	w.must(err)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", d)
	w.must(err)
	if rw := w.detail(w.stepIn(ref, "pr-approved")).Step.Rework; len(rw) != 1 || rw[0].Slug != "address-the-review" || rw[0].Owner != "pm" {
		t.Fatalf("rework %+v", rw)
	}

	// after, due, until and rework are not a rework step's.
	for _, key := range []string{"after: [x]", "due: +1d", "until: +1d", "rework: [{title: B}]"} {
		_, err := ParseDocument([]byte("title: T\nsections:\n  - title: S\n    steps:\n      - title: G\n        rework:\n          - title: A\n            " + key + "\n"))
		e := wantCode(t, err, CodeInvalid)
		if len(e.Details.Errors) != 1 || e.Details.Errors[0].Location != "sections[0].steps[0].rework[0]" {
			t.Errorf("%s: %+v", key, e.Details.Errors)
		}
	}
	// The rest is checked with a step's rules, each problem at its place.
	d, err = ParseDocument([]byte(`
sections:
  - slug: steps
    steps:
      - title: Later
        kind: timer
        for: 1d
        rework: [{title: A}]
      - title: Gate
        rework:
          - title: A
            owner: nobody-here
          - title: W
            kind: wait
`))
	w.must(err)
	e := wantCode(t, w.s.ApplyPlan(w.ctx, w.victor, ref, d, ""), CodeInvalid)
	var locs []string
	for _, fe := range e.Details.Errors {
		locs = append(locs, fe.Location)
	}
	want := []string{"sections[0].steps[0].rework", "sections[0].steps[1].rework[0]", "sections[0].steps[1].rework[1]"}
	if !slices.Equal(locs, want) {
		t.Fatalf("problems %+v, want at %v", e.Details.Errors, want)
	}
}

func TestStepAdd_Before(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Fence")
	_, err := w.s.AddSection(w.ctx, w.victor, ref, NewSection{Title: "Paint"})
	w.must(err)
	order := w.step(ref, "Order paint")
	gate, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Paint delivered", Section: "paint", Kind: StepKindWait,
		Within: "2d", After: []string{order.Name}})
	w.must(err)
	_, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Paint the fence", Section: "paint", After: []string{gate}})
	w.must(err)
	w.must(w.s.CompleteStep(w.ctx, w.victor, order, nil))

	sl, err := w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "Find a store", Owner: "victor", Before: "house/fence/" + gate, Reason: "out of stock"})
	w.must(err)
	if got := w.slugsIn(ref, "paint"); !slices.Equal(got, []string{sl, gate, "paint-the-fence"}) {
		t.Fatalf("paint section %v", got)
	}
	g := w.detail(w.stepIn(ref, gate))
	if !slices.Equal(g.Step.After, []string{order.Name, sl}) || g.Step.Step.Version != 2 {
		t.Fatalf("gate after %v, version %d", g.Step.After, g.Step.Step.Version)
	}
	if !w.stepView(w.stepIn(ref, sl)).Step.Ready {
		t.Fatal("the new step is not ready")
	}
	hs := withoutAttention(w.history(ref))
	added, edited := lastOf(hs, "step.added"), lastOf(hs, "step.edited")
	if added.data["before"] != "house/fence/"+gate || added.reason != "out of stock" {
		t.Fatalf("added %+v", added)
	}
	if edited.data["step"] != "house/fence/"+gate || !slices.Equal(dataStrs(edited.data, "changed"), []string{"after"}) ||
		edited.data["human_owned_by_agent"] != false || edited.reason != "out of stock" {
		t.Fatalf("edited %+v", edited)
	}
	// A second step goes after the first, both in front of the gate.
	sl2, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Order there", After: []string{sl}, Before: gate})
	w.must(err)
	if got := w.slugsIn(ref, "paint"); !slices.Equal(got, []string{sl, sl2, gate, "paint-the-fence"}) {
		t.Fatalf("paint section %v", got)
	}

	for _, c := range []struct {
		name string
		ns   NewStep
		code Code
		want string
	}{
		{"another section", NewStep{Title: "X", Before: gate, Section: "steps"}, CodeInvalid, "leave --section out"},
		{"a position", NewStep{Title: "X", Before: gate, Position: 1}, CodeInvalid, "leave --position out"},
		{"no such step", NewStep{Title: "X", Before: "nope"}, CodeInvalid, `no step "nope"`},
		{"a done step", NewStep{Title: "X", Before: order.Name}, CodeConflict, "is done"},
		{"a cycle", NewStep{Title: "X", Before: gate, After: []string{"paint-the-fence"}}, CodeInvalid, "cycle"},
	} {
		_, err := w.s.AddStep(w.ctx, w.victor, ref, c.ns)
		if e := wantCode(t, err, c.code); !strings.Contains(e.Message, c.want) {
			t.Errorf("%s: %q, want %q", c.name, e.Message, c.want)
		}
	}
	// Its own section, given, is fine.
	_, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Y", Before: gate, Section: "paint"})
	w.must(err)
}

func TestDrop_Instead(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Fence")
	order := w.step(ref, "Order paint")
	gate := w.step(ref, "Paint delivered", order.Name)
	brushes := w.step(ref, "Buy brushes")
	paint := w.step(ref, "Paint the fence", gate.Name, brushes.Name)
	tidy := w.step(ref, "Tidy up", gate.Name)
	note := w.step(ref, "Note the colour", gate.Name)
	w.must(w.s.CompleteStep(w.ctx, w.victor, order, nil))
	w.must(w.s.DropStep(w.ctx, w.victor, note, "not needed"))
	fetch := w.step(ref, "Fetch it at the hardware store", gate.Name)

	w.must(w.s.DropStepInstead(w.ctx, w.pm, gate, "The paint shop is out of Falu red", []string{"house/fence/" + fetch.Name}))
	if got := w.stepView(paint).After; !slices.Equal(got, []string{brushes.Name, fetch.Name}) {
		t.Fatalf("paint after %v", got)
	}
	if got := w.stepView(tidy).After; !slices.Equal(got, []string{fetch.Name}) {
		t.Fatalf("tidy after %v", got)
	}
	// The named step and the finished one keep their links.
	if got := w.stepView(fetch).After; !slices.Equal(got, []string{gate.Name}) {
		t.Fatalf("fetch after %v", got)
	}
	if got := w.stepView(note).After; !slices.Equal(got, []string{gate.Name}) {
		t.Fatalf("note after %v", got)
	}
	if !w.stepView(fetch).Step.Ready || w.stepView(tidy).Step.Ready {
		t.Fatal("fetch should be ready and tidy not")
	}
	if d := w.detail(gate); !slices.Equal(d.Step.Instead, []string{fetch.Name}) || d.Step.Step.State != StepDropped {
		t.Fatalf("gate %+v", d)
	}
	hs := withoutAttention(w.history(ref))
	dropped := lastOf(hs, "step.dropped")
	if !slices.Equal(dataStrs(dropped.data, "instead"), []string{"house/fence/" + fetch.Name}) ||
		!slices.Equal(dataStrs(dropped.data, "moved"), []string{"house/fence/" + paint.Name, "house/fence/" + tidy.Name}) {
		t.Fatalf("dropped %+v", dropped.data)
	}
	var edited []string
	for _, h := range hs[slices.IndexFunc(hs, func(h historyEntry) bool { return h.kind == "step.dropped" }):] {
		if h.kind == "step.edited" {
			edited = append(edited, h.data["step"].(string))
		}
	}
	if !slices.Equal(edited, []string{"house/fence/" + paint.Name, "house/fence/" + tidy.Name}) {
		t.Fatalf("edited %v", edited)
	}
	// A plain drop says nothing of instead.
	w.must(w.s.DropStep(w.ctx, w.victor, brushes, "we have some"))
	if _, ok := lastOf(w.history(ref), "step.dropped").data["instead"]; ok {
		t.Fatal("a plain drop has instead")
	}
	if d := w.detail(brushes); d.Step.Instead != nil {
		t.Fatalf("instead %v", d.Step.Instead)
	}
}

func TestDrop_InsteadLeavesImpliedLinksOut(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Loan")
	bank := w.step(ref, "Bank says yes")
	ask := w.step(ref, "Ask family")
	lend := w.step(ref, "Family lends it", ask.Name)
	sign := w.step(ref, "Sign the contract", bank.Name)
	// The second named step comes after the first, so the first is implied.
	w.must(w.s.DropStepInstead(w.ctx, w.victor, bank, "the bank said no", []string{ask.Name, lend.Name}))
	if got := w.stepView(sign).After; !slices.Equal(got, []string{lend.Name}) {
		t.Fatalf("sign after %v", got)
	}

	// An order through a dropped step implies nothing.
	ref = w.task("Paint")
	a := w.step(ref, "A")
	x := w.step(ref, "X")
	b := w.step(ref, "B", x.Name)
	w.must(w.s.DropStep(w.ctx, w.victor, x, "not needed"))
	w.must(w.s.EditStep(w.ctx, w.victor, x, StepEdit{After: &[]string{a.Name}}))
	gate := w.step(ref, "Gate")
	after := w.step(ref, "After", gate.Name)
	w.must(w.s.DropStepInstead(w.ctx, w.victor, gate, "no", []string{a.Name, b.Name}))
	if got := w.stepView(after).After; !slices.Equal(got, []string{a.Name, b.Name}) {
		t.Fatalf("after after %v", got)
	}
}

func TestDrop_InsteadRefusals(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Fence")
	gate := w.step(ref, "Paint delivered")
	paint := w.step(ref, "Paint the fence", gate.Name)
	later := w.step(ref, "Later", paint.Name)
	gone := w.step(ref, "Gone")
	w.must(w.s.DropStep(w.ctx, w.victor, gone, "not needed"))
	for _, c := range []struct {
		name    string
		instead []string
		code    Code
		want    string
	}{
		{"no such step", []string{"nope"}, CodeInvalid, `no step "nope"`},
		{"itself", []string{gate.Name}, CodeInvalid, "cannot replace itself"},
		{"a dropped step", []string{gone.Name}, CodeInvalid, "was dropped"},
		{"a cycle", []string{later.Name}, CodeInvalid, "cycle"},
	} {
		if e := wantCode(t, w.s.DropStepInstead(w.ctx, w.victor, gate, "r", c.instead), c.code); !strings.Contains(e.Message, c.want) {
			t.Errorf("%s: %q, want %q", c.name, e.Message, c.want)
		}
	}
	if st := w.stepView(gate).Step.State; st != StepOpen {
		t.Fatalf("a refused drop left the gate %s", st)
	}
	// A step dropped already is not dropped again with instead.
	route := w.step(ref, "Route")
	w.must(w.s.DropStep(w.ctx, w.victor, gate, "no"))
	wantCode(t, w.s.DropStepInstead(w.ctx, w.victor, gate, "r", []string{route.Name}), CodeConflict)
}
