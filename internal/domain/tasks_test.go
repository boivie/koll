package domain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCreateTask_DefaultsAndHistory(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTask(w.ctx, w.pm, NewTask{Board: "house", Title: "Måla huset", Due: "2027-06-01"})
	w.must(err)
	if ref != (TaskRef{Board: "house", Task: "mala-huset"}) {
		t.Fatalf("ref %+v", ref)
	}
	v := w.view(ref)
	if v.Driver != "pm" || v.CreatedBy != "pm" || v.Task.State != TaskActive || v.Task.Version != 1 {
		t.Fatalf("task %+v, driver %s", v.Task, v.Driver)
	}
	if v.Task.Due == nil || !v.Task.Due.Equal(time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("due %v", v.Task.Due)
	}
	if len(v.Sections) != 1 || v.Sections[0].Slug != DefaultSectionSlug || v.Sections[0].Title != DefaultSectionTitle {
		t.Fatalf("sections %+v", v.Sections)
	}
	hs := w.history(ref)
	// A task with no steps is its driver's turn from the start.
	if len(hs) != 2 || hs[1].kind != "attention.added" || hs[1].data["member"] != "pm" || hs[1].data["reason_text"] != whyNoSteps {
		t.Fatalf("history %+v", hs)
	}
	if hs[0].kind != "task.created" || hs[0].data["task"] != "house/mala-huset" || hs[0].data["driver"] != "pm" {
		t.Fatalf("history %+v", hs)
	}

	held, err := w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "house", Title: "Later", Driver: "pm", OnHold: true})
	w.must(err)
	if v := w.view(held); v.Task.State != TaskOnHold || v.Driver != "pm" || v.CreatedBy != "victor" {
		t.Fatalf("held task %+v", v)
	}
}

func TestCreateTask_Refusals(t *testing.T) {
	w := newWorld(t)
	for _, c := range []struct {
		name string
		as   Actor
		nt   NewTask
		want Code
	}{
		{"not on the board", w.outsider, NewTask{Board: "house", Title: "x"}, CodeNotFound},
		{"no such board", w.victor, NewTask{Board: "nope", Title: "x"}, CodeNotFound},
		{"no title", w.victor, NewTask{Board: "house", Title: "  "}, CodeInvalid},
		{"pool driver", w.victor, NewTask{Board: "house", Title: "x", Driver: "agent"}, CodeInvalid},
		{"driver not on the board", w.victor, NewTask{Board: "house", Title: "x", Driver: "eva"}, CodeInvalid},
		{"bad slug", w.victor, NewTask{Board: "house", Title: "x", Slug: "Not A Slug"}, CodeInvalid},
		{"bad due", w.victor, NewTask{Board: "house", Title: "x", Due: "someday"}, CodeInvalid},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := w.s.CreateTask(w.ctx, c.as, c.nt)
			wantCode(t, err, c.want)
		})
	}
}

func TestSlugs_CollisionsCountDoneTasks(t *testing.T) {
	w := newWorld(t)
	first := w.task("Internet is down")
	w.must(w.s.SetTaskState(w.ctx, w.victor, first, TaskDone, "", ""))
	second := w.task("Internet is down")
	w.must(w.s.SetTaskState(w.ctx, w.victor, second, TaskAbandoned, "false alarm", ""))
	third := w.task("Internet is down")
	if first.Task != "internet-is-down" || second.Task != "internet-is-down-2" || third.Task != "internet-is-down-3" {
		t.Fatalf("slugs %s, %s, %s", first.Task, second.Task, third.Task)
	}
	// The same title on another board is its own namespace.
	other, err := w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "work", Title: "Internet is down"})
	w.must(err)
	if other.Task != "internet-is-down" {
		t.Fatalf("on work: %s", other.Task)
	}
	_, err = w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "house", Title: "x", Slug: "internet-is-down"})
	wantCode(t, err, CodeConflict)
}

func TestSlugs_SectionsAndStepsShareANamespace(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.step(ref, "Steps")
	if step.Name != "steps-2" {
		t.Fatalf("a step titled like the default section got %s", step.Name)
	}
	sl, err := w.s.AddSection(w.ctx, w.victor, ref, NewSection{Title: "Steps 2"})
	w.must(err)
	if sl != "steps-2-2" {
		t.Fatalf("section slug %s", sl)
	}
	_, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "x", Slug: "steps"})
	wantCode(t, err, CodeConflict)
}

func TestEditTask_Versions(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	title := "Paint the house"
	w.must(w.s.EditTask(w.ctx, w.pm, ref, TaskEdit{Version: 1, Title: &title}))
	v := w.view(ref)
	if v.Task.Title != title || v.Task.Version != 2 || v.Task.Slug != "paint" {
		t.Fatalf("after edit %+v", v.Task)
	}
	// An edit against the old version is refused with the current one.
	desc := "Exterior"
	e := wantCode(t, w.s.EditTask(w.ctx, w.victor, ref, TaskEdit{Version: 1, Description: &desc}), CodeConflict)
	if e.Details.CurrentVersion != 2 {
		t.Fatalf("current version %d", e.Details.CurrentVersion)
	}
	wantCode(t, w.s.EditTask(w.ctx, w.victor, ref, TaskEdit{Description: &desc}), CodeInvalid)
	// The summary shares the row's version.
	wantCode(t, w.s.SetSummary(w.ctx, w.victor, ref, 1, "Scoping"), CodeConflict)
	w.must(w.s.SetSummary(w.ctx, w.victor, ref, 2, "Scoping"))
	e = wantCode(t, w.s.EditTask(w.ctx, w.victor, ref, TaskEdit{Version: 2, Description: &desc}), CodeConflict)
	if e.Details.CurrentVersion != 3 {
		t.Fatalf("current version %d", e.Details.CurrentVersion)
	}
	// A summary is meant to be overwritten: without a version it is not
	// checked, and it still moves the version on.
	w.must(w.s.SetSummary(w.ctx, w.pm, ref, 0, "Waiting on quotes"))
	if v := w.view(ref); v.Task.Summary != "Waiting on quotes" || v.Task.Version != 4 {
		t.Fatalf("after an unversioned summary %+v", v.Task)
	}
	// An edit that changes nothing needs no version and writes no history.
	n := len(w.history(ref))
	w.must(w.s.EditTask(w.ctx, w.victor, ref, TaskEdit{Title: &title}))
	if len(w.history(ref)) != n {
		t.Fatal("a no-op edit wrote history")
	}
	due := ""
	w.must(w.s.EditTask(w.ctx, w.victor, ref, TaskEdit{Version: 3, Due: &due}))
	if got := kinds(withoutAttention(w.history(ref))); !slices.Equal(got, []string{"task.created", "task.edited", "task.summary_set", "task.summary_set"}) {
		t.Fatalf("history %v", got)
	}
}

func TestStepDescription_Versions(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.step(ref, "Call painters")
	desc := "Script: ..."
	wantCode(t, w.s.EditStep(w.ctx, w.victor, step, StepEdit{Description: &desc}), CodeInvalid)
	w.must(w.s.EditStep(w.ctx, w.victor, step, StepEdit{Version: 1, Description: &desc}))
	// A title change needs no version, but bumps it.
	title := "Phone the painters"
	w.must(w.s.EditStep(w.ctx, w.victor, step, StepEdit{Title: &title}))
	e := wantCode(t, w.s.EditStep(w.ctx, w.victor, step, StepEdit{Version: 2, Description: &title}), CodeConflict)
	if e.Details.CurrentVersion != 3 {
		t.Fatalf("current version %d", e.Details.CurrentVersion)
	}
	if sv := w.stepView(step); sv.Step.Description != desc || sv.Step.Title != title {
		t.Fatalf("step %+v", sv.Step)
	}
}

func TestReasons_RequiredFromAgents(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.step(ref, "Call")
	title := "Phone"
	pos := 1
	for name, err := range map[string]error{
		"add step":       func() error { _, err := w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "x"}); return err }(),
		"edit step":      w.s.EditStep(w.ctx, w.pm, step, StepEdit{Title: &title}),
		"move step":      w.s.MoveStep(w.ctx, w.pm, step, StepMove{Position: pos}),
		"add section":    func() error { _, err := w.s.AddSection(w.ctx, w.pm, ref, NewSection{Title: "x"}); return err }(),
		"rename section": w.s.RenameSection(w.ctx, w.pm, SectionRef{Board: "house", Task: "paint", Name: "steps"}, "Plan", ""),
		"move section":   w.s.MoveSection(w.ctx, w.pm, SectionRef{Board: "house", Task: "paint", Name: "steps"}, 1, ""),
		"set decision":   w.s.SetDecision(w.ctx, w.pm, ref, "budget_sek", "45000", " "),
		"unset decision": w.s.UnsetDecision(w.ctx, w.pm, ref, "budget_sek", ""),
		"delete section": w.s.DeleteSection(w.ctx, w.pm, SectionRef{Board: "house", Task: "paint", Name: "steps"}, "", ""),
		"step with owner": func() error {
			_, err := w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "x", Owner: "victor"})
			return err
		}(),
	} {
		if e, ok := AsError(err); !ok || e.Code != CodeReasonRequired {
			t.Errorf("%s: got %v, want reason_required", name, err)
		}
	}
	// With a reason the agent may; a human never needs one.
	_, err := w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "Get quotes", Reason: "need prices first"})
	w.must(err)
	w.must(w.s.SetDecision(w.ctx, w.pm, ref, "budget_sek", "45000", "victor said so"))
	w.must(w.s.SetDecision(w.ctx, w.victor, ref, "colour", "Falu red", ""))
	// Agents need no reason for the summary or the task's own fields.
	w.must(w.s.SetSummary(w.ctx, w.pm, ref, 1, "Scoping"))
	hs := w.history(ref)
	last := hs[len(hs)-2]
	if last.kind != "decision.set" || last.reason != "" || last.data["value"] != "Falu red" {
		t.Fatalf("history %+v", last)
	}
	if hs[len(hs)-3].reason != "victor said so" {
		t.Fatalf("reason not kept: %+v", hs[len(hs)-3])
	}
}

func TestDecisions(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	w.must(w.s.SetDecision(w.ctx, w.victor, ref, "colour", "Falu red", ""))
	w.must(w.s.SetDecision(w.ctx, w.victor, ref, "colour", "Ochre", ""))
	w.must(w.s.SetDecision(w.ctx, w.victor, ref, "budget_sek", "45000", ""))
	v := w.view(ref)
	if len(v.Decisions) != 2 || v.Decisions[0].Key != "budget_sek" || v.Decisions[1].Value != "Ochre" || v.Decisions[1].UpdatedBy != "victor" {
		t.Fatalf("decisions %+v", v.Decisions)
	}
	hs := withoutAttention(w.history(ref))
	if hs[2].data["previous"] != "Falu red" {
		t.Fatalf("history %+v", hs[2])
	}
	w.must(w.s.UnsetDecision(w.ctx, w.victor, ref, "colour", ""))
	wantCode(t, w.s.UnsetDecision(w.ctx, w.victor, ref, "colour", ""), CodeNotFound)
	wantCode(t, w.s.SetDecision(w.ctx, w.victor, ref, "Bad Key", "x", ""), CodeInvalid)
	if v := w.view(ref); len(v.Decisions) != 1 {
		t.Fatalf("decisions %+v", v.Decisions)
	}
}

func TestDoneSteps_ImmutableForAgents(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.step(ref, "Call")
	w.setStepState(step, StepDone)
	title := "Changed"
	wantCode(t, w.s.EditStep(w.ctx, w.pm, step, StepEdit{Title: &title, Reason: "typo"}), CodeForbiddenForAgents)
	// Moving a done step reorganizes the plan without changing it.
	w.must(w.s.MoveStep(w.ctx, w.pm, step, StepMove{Position: 1, Reason: "tidy"}))
	// A human may edit it.
	w.must(w.s.EditStep(w.ctx, w.victor, step, StepEdit{Title: &title}))
	if sv := w.stepView(step); sv.Step.Title != title {
		t.Fatalf("title %s", sv.Step.Title)
	}
}

func TestAfter_CyclesRefused(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	a := w.step(ref, "A")
	b := w.step(ref, "B", "a")
	c := w.step(ref, "C", "b")
	err := w.s.EditStep(w.ctx, w.victor, a, StepEdit{After: &[]string{"c"}})
	e := wantCode(t, err, CodeInvalid)
	if !strings.Contains(e.Message, "a after c after b after a") {
		t.Fatalf("message %q", e.Message)
	}
	wantCode(t, w.s.EditStep(w.ctx, w.victor, b, StepEdit{After: &[]string{"b"}}), CodeInvalid)
	wantCode(t, w.s.EditStep(w.ctx, w.victor, b, StepEdit{After: &[]string{"nope"}}), CodeInvalid)
	// A section's slug is not a step.
	wantCode(t, w.s.EditStep(w.ctx, w.victor, b, StepEdit{After: &[]string{"steps"}}), CodeInvalid)
	// Diamonds are fine, and a path names a step of the task too.
	w.must(w.s.EditStep(w.ctx, w.victor, c, StepEdit{After: &[]string{"b", "house/paint/a"}}))
	if sv := w.stepView(c); !slices.Equal(sv.After, []string{"a", "b"}) {
		t.Fatalf("after %v", sv.After)
	}
}

func TestReadiness(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	a := w.step(ref, "A")
	b := w.step(ref, "B", "a")
	c := w.step(ref, "C", "a", "b")
	isReady := func() []string {
		var out []string
		for _, st := range w.view(ref).Sections[0].Steps {
			if st.Step.Ready {
				out = append(out, st.Step.Slug)
			}
		}
		return out
	}
	if got := isReady(); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("ready %v", got)
	}
	w.setStepState(a, StepDone)
	if got := isReady(); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("after a done: ready %v", got)
	}
	// Dropped steps do not stall the chain.
	w.setStepState(b, StepDropped)
	if got := isReady(); !slices.Equal(got, []string{"c"}) {
		t.Fatalf("after b dropped: ready %v", got)
	}
	// Nothing is ready on a task that is not active, and everything that can
	// be comes back when it is.
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskOnHold, "", ""))
	if got := isReady(); len(got) != 0 {
		t.Fatalf("on hold: ready %v", got)
	}
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskActive, "", ""))
	if got := isReady(); !slices.Equal(got, []string{"c"}) {
		t.Fatalf("active again: ready %v", got)
	}
	// Adding an after link to an unfinished step takes readiness away.
	d := w.step(ref, "D")
	w.must(w.s.EditStep(w.ctx, w.victor, c, StepEdit{After: &[]string{"d"}}))
	if got := isReady(); !slices.Equal(got, []string{"d"}) {
		t.Fatalf("c after d: ready %v", got)
	}
	_ = d

	var readyEntries []string
	for _, h := range w.history(ref) {
		if h.kind == "step.ready" {
			readyEntries = append(readyEntries, h.data["step"].(string))
		}
	}
	want := []string{"house/paint/a", "house/paint/b", "house/paint/c", "house/paint/c", "house/paint/d"}
	if !slices.Equal(readyEntries, want) {
		t.Fatalf("step.ready entries %v, want %v", readyEntries, want)
	}
}

func TestReadiness_MatchesRecomputation(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	w.step(ref, "A")
	w.step(ref, "B", "a")
	w.step(ref, "C")
	v := w.view(ref)
	var steps []StepView
	for _, sec := range v.Sections {
		steps = append(steps, sec.Steps...)
	}
	links, err := w.st.AfterLinks(w.ctx, v.Task.ID)
	w.must(err)
	rows, err := w.st.Steps(w.ctx, v.Task.ID)
	w.must(err)
	rs, err := loadRounds(w.ctx, w.st.Reader, v.Task.ID)
	w.must(err)
	want := ready(v.Task.State, rows, links, rs.held(rows))
	for _, s := range steps {
		if s.Step.Ready != want[s.Step.ID] {
			t.Errorf("%s: stored ready %v, recomputed %v", s.Step.Slug, s.Step.Ready, want[s.Step.ID])
		}
	}
}

func TestTaskState_AnyTransition(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	for _, st := range []string{TaskDone, TaskActive, TaskAbandoned, TaskOnHold, TaskActive} {
		w.must(w.s.SetTaskState(w.ctx, w.pm, ref, st, "", ""))
	}
	w.must(w.s.SetTaskState(w.ctx, w.pm, ref, TaskAbandoned, "the house was sold", ""))
	v := w.view(ref)
	if v.Task.State != TaskAbandoned || v.Task.StateReason != "the house was sold" {
		t.Fatalf("task %+v", v.Task)
	}
	wantCode(t, w.s.SetTaskState(w.ctx, w.pm, ref, "paused", "", ""), CodeInvalid)
	hs := withoutAttention(w.history(ref))
	last := hs[len(hs)-1]
	if last.kind != "task.state_changed" || last.data["from"] != TaskActive || last.data["to"] != TaskAbandoned || last.reason != "the house was sold" {
		t.Fatalf("history %+v", last)
	}
}

func TestSections(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	quotes, err := w.s.AddSection(w.ctx, w.victor, ref, NewSection{Title: "Get quotes"})
	w.must(err)
	prep, err := w.s.AddSection(w.ctx, w.victor, ref, NewSection{Title: "Prep", Position: 1})
	w.must(err)
	sections := func() []string {
		var out []string
		for _, s := range w.view(ref).Sections {
			out = append(out, s.Slug)
		}
		return out
	}
	if got := sections(); !slices.Equal(got, []string{"prep", "steps", "get-quotes"}) {
		t.Fatalf("sections %v", got)
	}
	sec := func(name string) SectionRef { return SectionRef{Board: "house", Task: "paint", Name: name} }
	w.must(w.s.MoveSection(w.ctx, w.victor, sec(quotes), 2, ""))
	if got := sections(); !slices.Equal(got, []string{"prep", "get-quotes", "steps"}) {
		t.Fatalf("after move %v", got)
	}
	w.must(w.s.RenameSection(w.ctx, w.victor, sec(quotes), "Quotes", ""))

	_, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Call", Section: quotes})
	w.must(err)
	_, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Compare", Section: quotes})
	w.must(err)
	w.step(ref, "Wash walls") // the first section: prep
	// A section with steps needs somewhere to put them.
	wantCode(t, w.s.DeleteSection(w.ctx, w.victor, sec(quotes), "", ""), CodeInvalid)
	wantCode(t, w.s.DeleteSection(w.ctx, w.victor, sec(quotes), quotes, ""), CodeInvalid)
	wantCode(t, w.s.DeleteSection(w.ctx, w.victor, sec(quotes), "nope", ""), CodeNotFound)
	w.must(w.s.DeleteSection(w.ctx, w.victor, sec(quotes), prep, ""))
	v := w.view(ref)
	var got []string
	for _, s := range v.Sections[0].Steps {
		got = append(got, s.Step.Slug+"@"+s.Section)
		if s.Step.Position != len(got) {
			t.Errorf("%s at position %d", s.Step.Slug, s.Step.Position)
		}
	}
	if !slices.Equal(got, []string{"wash-walls@prep", "call@prep", "compare@prep"}) || len(v.Sections) != 2 {
		t.Fatalf("after delete: %v, %d sections", got, len(v.Sections))
	}
	w.must(w.s.DeleteSection(w.ctx, w.victor, sec("steps"), "", ""))
	wantCode(t, w.s.DeleteSection(w.ctx, w.victor, sec(prep), "", ""), CodeInvalid)
}

func TestMoveStep(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	w.step(ref, "A")
	w.step(ref, "B")
	c := w.step(ref, "C")
	later, err := w.s.AddSection(w.ctx, w.victor, ref, NewSection{Title: "Later"})
	w.must(err)
	order := func() []string {
		var out []string
		for _, sec := range w.view(ref).Sections {
			for i, s := range sec.Steps {
				if s.Step.Position != i+1 {
					t.Errorf("%s at position %d, want %d", s.Step.Slug, s.Step.Position, i+1)
				}
				out = append(out, sec.Slug+":"+s.Step.Slug)
			}
		}
		return out
	}
	w.must(w.s.MoveStep(w.ctx, w.victor, c, StepMove{Position: 1}))
	if got := order(); !slices.Equal(got, []string{"steps:c", "steps:a", "steps:b"}) {
		t.Fatalf("order %v", got)
	}
	a := SectionRef{Board: "house", Task: "paint", Name: "a"}
	w.must(w.s.MoveStep(w.ctx, w.victor, a, StepMove{Section: later}))
	if got := order(); !slices.Equal(got, []string{"steps:c", "steps:b", "later:a"}) {
		t.Fatalf("order %v", got)
	}
	w.must(w.s.MoveStep(w.ctx, w.victor, c, StepMove{Section: later, Position: 1}))
	if got := order(); !slices.Equal(got, []string{"steps:b", "later:c", "later:a"}) {
		t.Fatalf("order %v", got)
	}
	hs := w.history(ref)
	last := hs[len(hs)-1]
	if last.kind != "step.moved" || last.data["section"] != "house/paint/later" || last.data["section_before"] != "house/paint/steps" {
		t.Fatalf("history %+v", last)
	}
}

func TestStepOwnersAndHumanWorkChangedByAgents(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	sl, err := w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "Call", Owner: "victor", Reason: "a phone call",
		Fields: []FieldDef{{Key: "call_notes"}, {Key: "quotes", Label: "Quotes", Optional: true}}})
	w.must(err)
	step := SectionRef{Board: "house", Task: "paint", Name: sl}
	sv := w.stepView(step)
	if sv.Owner != "victor" || len(sv.Fields) != 2 || !sv.Fields[0].Required || sv.Fields[1].Required || sv.Fields[1].Label != "Quotes" {
		t.Fatalf("step %+v", sv)
	}
	agent := "agent"
	w.must(w.s.EditStep(w.ctx, w.pm, step, StepEdit{Owner: &agent, Reason: "I can do it by email"}))
	// The agent took a human's step: the entry says so, for the event.
	hs := withoutAttention(w.history(ref))
	added, edited := hs[1], hs[len(hs)-1]
	if added.kind != "step.added" || added.data["human_owned_by_agent"] != true || added.data["owner"] != "victor" {
		t.Fatalf("added %+v", added)
	}
	if edited.kind != "step.edited" || edited.data["human_owned_by_agent"] != true ||
		edited.data["owner_before"] != "victor" || edited.data["owner"] != "agent" {
		t.Fatalf("edited %+v", edited)
	}
	// An agent changing an agent's step is not flagged.
	title := "Email painters"
	w.must(w.s.EditStep(w.ctx, w.pm, step, StepEdit{Title: &title, Reason: "renamed"}))
	hs = w.history(ref)
	if hs[len(hs)-1].data["human_owned_by_agent"] != false {
		t.Fatalf("flagged %+v", hs[len(hs)-1])
	}
	for _, bad := range []string{"eva", "nobody"} {
		_, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "x", Owner: bad})
		wantCode(t, err, CodeInvalid)
	}
	_, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "x", Fields: []FieldDef{{Key: "a"}, {Key: "a"}}})
	wantCode(t, err, CodeInvalid)
}

func TestNonMembersSeeNothing(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.step(ref, "Call")
	_, err := w.s.TaskView(w.ctx, w.outsider, ref)
	wantCode(t, err, CodeNotFound)
	_, err = w.s.StepDetail(w.ctx, w.outsider, step)
	wantCode(t, err, CodeNotFound)
	wantCode(t, w.s.SetSummary(w.ctx, w.outsider, ref, 1, "x"), CodeNotFound)
	_, err = w.s.Resolve(w.ctx, w.outsider, "paint", RefAny)
	wantCode(t, err, CodeNotFound)
}

func TestResolve(t *testing.T) {
	w := newWorld(t)
	paint := w.task("Paint")
	w.step(paint, "Call")
	_, err := w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "work", Title: "Report"})
	w.must(err)
	_, err = w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "work", Title: "Paint"})
	w.must(err)
	_, err = w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "house", Title: "Call"})
	w.must(err)

	for _, c := range []struct {
		as        Actor
		ref, want string
		path      string
		kind      string
		code      Code
	}{
		{w.victor, "house/paint", RefTask, "house/paint", RefTask, ""},
		{w.victor, "report", RefTask, "work/report", RefTask, ""},
		{w.victor, "paint", RefTask, "", "", CodeInvalid},    // on both boards
		{w.pm, "paint", RefTask, "house/paint", RefTask, ""}, // pm is not on work
		{w.victor, "house/paint/call", RefStep, "house/paint/call", RefStep, ""},
		{w.victor, "house/paint/steps", RefSection, "house/paint/steps", RefSection, ""},
		{w.victor, "house/paint/steps", RefStep, "", "", CodeNotFound},
		{w.victor, "paint/call", RefStep, "house/paint/call", RefStep, ""},
		{w.victor, "house/call", RefAny, "house/call", RefTask, ""},
		{w.victor, "paint/call", RefAny, "house/paint/call", RefStep, ""},
		{w.victor, "house/paint/nope", RefAny, "", "", CodeNotFound},
		{w.victor, "House/Paint", RefAny, "", "", CodeInvalid},
	} {
		r, err := w.s.Resolve(w.ctx, c.as, c.ref, c.want)
		if c.code != "" {
			if e, ok := AsError(err); !ok || e.Code != c.code {
				t.Errorf("%s as %s: got %+v, %v; want %s", c.ref, c.want, r, err, c.code)
			}
			continue
		}
		if err != nil || r.Path() != c.path || r.Kind != c.kind {
			t.Errorf("%s as %s: got %+v (%s), %v; want %s %s", c.ref, c.want, r, r.Path(), err, c.kind, c.path)
		}
	}
	_, err = w.s.Resolve(w.ctx, w.victor, "paint", RefTask)
	e := wantCode(t, err, CodeInvalid)
	if !slices.Equal(e.Details.Candidates, []string{"house/paint", "work/paint"}) {
		t.Fatalf("candidates %v", e.Details.Candidates)
	}
}

// TestHistory_EveryChangeIsAttributedAndTimed runs every kind of change to
// a task, each at its own time, and checks that each wrote history, all of
// it naming the member who made the change (or none, for the clock) and the
// time it was made.
func TestHistory_EveryChangeIsAttributedAndTimed(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	call := w.step(ref, "Call")
	sec := SectionRef{Board: "house", Task: "paint", Name: "later"}
	str := func(s string) *string { return &s }

	changes := []struct {
		name string
		as   Actor
		// clock is a change the clock makes, which names no member.
		clock bool
		do    func() error
	}{
		{"edit task", w.victor, false, func() error { return w.s.EditTask(w.ctx, w.victor, ref, TaskEdit{Version: 1, Title: str("Paint it")}) }},
		{"summary", w.pm, false, func() error { return w.s.SetSummary(w.ctx, w.pm, ref, 2, "Scoping") }},
		{"set decision", w.pm, false, func() error { return w.s.SetDecision(w.ctx, w.pm, ref, "budget_sek", "45000", "victor said") }},
		{"unset decision", w.victor, false, func() error { return w.s.UnsetDecision(w.ctx, w.victor, ref, "budget_sek", "") }},
		{"add section", w.victor, false, func() error {
			_, err := w.s.AddSection(w.ctx, w.victor, ref, NewSection{Title: "Later", Slug: "later"})
			return err
		}},
		{"rename section", w.pm, false, func() error { return w.s.RenameSection(w.ctx, w.pm, sec, "Afterwards", "clearer") }},
		{"add step", w.pm, false, func() error {
			_, err := w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "Quotes", Slug: "quotes", Reason: "need prices",
				Fields: []FieldDef{{Key: "quotes"}}})
			return err
		}},
		{"edit step", w.victor, false, func() error { return w.s.EditStep(w.ctx, w.victor, call, StepEdit{Version: 1, Title: str("Phone")}) }},
		{"move step", w.victor, false, func() error { return w.s.MoveStep(w.ctx, w.victor, call, StepMove{Section: "later"}) }},
		{"claim", w.pm, false, func() error { return w.s.ClaimStep(w.ctx, w.pm, call) }},
		{"release", w.victor, false, func() error { return w.s.ReleaseStep(w.ctx, w.victor, call) }},
		{"ask", w.pm, false, func() error { return w.s.AskStep(w.ctx, w.pm, call, Ask{To: []string{"victor"}, Prompt: "Number?"}) }},
		{"answer", w.victor, false, func() error { return w.s.AnswerStep(w.ctx, w.victor, call, "555-1234") }},
		{"wait", w.pm, false, func() error { return w.waitStep(w.pm, call, WaitSpec{On: "callback", Until: "+1h"}) }},
		{"the wait ends", Actor{}, true, func() error {
			w.clock.Advance(time.Hour)
			n, err := w.s.ExpireDueWaits(w.ctx)
			if err == nil && n != 1 {
				err = fmt.Errorf("ended %d waits", n)
			}
			return err
		}},
		{"the wait step happened", w.pm, false, func() error {
			return w.s.CompleteStep(w.ctx, w.pm, SectionRef{Board: ref.Board, Task: ref.Task, Name: "callback"}, nil)
		}},
		{"complete", w.pm, false, func() error { return w.s.CompleteStep(w.ctx, w.pm, call, nil) }},
		{"reopen", w.victor, false, func() error { return w.s.ReopenStep(w.ctx, w.victor, call, "wrong number") }},
		{"drop", w.pm, false, func() error { return w.s.DropStep(w.ctx, w.pm, call, "not needed") }},
		{"comment", w.victor, false, func() error {
			_, err := w.s.AddComment(w.ctx, w.victor, ref, NewComment{Body: "@pm get quotes first"})
			return err
		}},
		{"attention", w.pm, false, func() error { return w.s.AddAttention(w.ctx, w.pm, ref, "victor", "", "look at this") }},
		{"ack", w.victor, false, func() error { _, err := w.s.Ack(w.ctx, w.victor, ref); return err }},
		{"link", w.pm, false, func() error {
			_, err := w.s.AddLink(w.ctx, w.pm, ref, NewLink{URL: "https://example.com/painters"})
			return err
		}},
		{"driver", w.victor, false, func() error { return w.s.SetDriver(w.ctx, w.victor, ref, "pm", "") }},
		{"hold", w.pm, false, func() error { return w.s.SetTaskState(w.ctx, w.pm, ref, TaskOnHold, "", "") }},
		{"delete section", w.victor, false, func() error { return w.s.DeleteSection(w.ctx, w.victor, sec, "steps", "") }},
	}
	before, err := w.st.HistoryForTask(w.ctx, w.view(ref).Task.ID)
	w.must(err)
	seen := len(before)
	for _, c := range changes {
		w.clock.Advance(time.Minute)
		if err := c.do(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		rows, err := w.st.HistoryForTask(w.ctx, w.view(ref).Task.ID)
		w.must(err)
		if len(rows) <= seen {
			t.Fatalf("%s wrote no history", c.name)
		}
		for _, r := range rows[seen:] {
			if !r.At.Equal(w.clock.Now()) {
				t.Errorf("%s: %s at %v, want %v", c.name, r.Kind, r.At, w.clock.Now())
			}
			switch {
			case c.clock:
				if r.ActorID.Valid {
					t.Errorf("%s: %s names member %d, want the clock", c.name, r.Kind, r.ActorID.V)
				}
			default:
				id, _ := c.as.MemberID()
				if !r.ActorID.Valid || r.ActorID.V != id {
					t.Errorf("%s: %s names %v, want member %d", c.name, r.Kind, r.ActorID, id)
				}
			}
		}
		seen = len(rows)
	}
}
