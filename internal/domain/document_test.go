package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// designExample is the plan document from the design.
const designExample = `
board: house
title: Paint the house
slug: paint-the-house # optional; generated from the title if left out
description: |
  Exterior, summer 2027. PM may contact painters by email drafts only;
  a human sends them.
driver: pm
summary: Scoping; need painter quotes.
decisions:
  budget_sek: "45000"
sections:
  - slug: quotes
    title: Get quotes
    steps:
      - slug: list-painters
        title: Find three local painters
        owner: pm
        fields:
          - { key: painters, label: Painters and phone numbers }
      - slug: call-painters
        title: Phone the painters
        owner: human
        after: [list-painters]
        description: |
          Script: …
          Done when: all three have answered or declined.
        fields:
          - { key: call_notes }
          - { key: quotes, optional: true }
      - slug: quotes-in
        title: Collect written quotes
        after: [call-painters]
        wait: { waiting_on: "3 painters for quotes", until: "2027-02-12T09:00" }
`

func parse(t *testing.T, doc string) Document {
	t.Helper()
	d, err := ParseDocument([]byte(doc))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return d
}

func TestDocument_DesignExampleReadsBackAsWritten(t *testing.T) {
	w := newWorld(t)
	// The example waits until February 2027.
	w.clock.Advance(time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC).Sub(w.clock.Now()))
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.pm, "house", parse(t, designExample))
	w.must(err)
	if ref != (TaskRef{Board: "house", Task: "paint-the-house"}) {
		t.Fatalf("ref %v", ref)
	}
	v := w.view(ref)
	// What the task was created with, summary included, is its first version.
	if v.Task.Version != 1 {
		t.Fatalf("version %d, want 1", v.Task.Version)
	}
	if v.Task.Title != "Paint the house" || v.Driver != "pm" || v.Task.Summary != "Scoping; need painter quotes." ||
		v.Task.Description != "Exterior, summer 2027. PM may contact painters by email drafts only;\na human sends them.\n" {
		t.Fatalf("brief: %+v driver %s", v.Task, v.Driver)
	}
	if len(v.Decisions) != 1 || v.Decisions[0].Key != "budget_sek" || v.Decisions[0].Value != "45000" {
		t.Fatalf("decisions: %+v", v.Decisions)
	}
	if len(v.Sections) != 1 || v.Sections[0].Slug != "quotes" || v.Sections[0].Title != "Get quotes" {
		t.Fatalf("sections: %+v", v.Sections)
	}
	var got []string
	for _, st := range v.Sections[0].Steps {
		got = append(got, st.Step.Slug+":"+st.Step.State+":"+st.Owner+":"+strings.Join(st.After, ","))
	}
	want := []string{"list-painters:open:pm:", "call-painters:open:human:list-painters", "quotes-in:waiting::call-painters"}
	if !slices.Equal(got, want) {
		t.Fatalf("steps:\n got %v\nwant %v", got, want)
	}
	call := w.stepView(SectionRef{Board: "house", Task: "paint-the-house", Name: "call-painters"})
	if call.Step.Description != "Script: …\nDone when: all three have answered or declined.\n" ||
		len(call.Fields) != 2 || !call.Fields[0].Required || call.Fields[1].Required || call.Fields[1].Key != "quotes" {
		t.Fatalf("call-painters: %+v", call)
	}
	list := w.stepView(SectionRef{Board: "house", Task: "paint-the-house", Name: "list-painters"})
	if !list.Step.Ready || list.Fields[0].Label != "Painters and phone numbers" {
		t.Fatalf("list-painters: %+v", list)
	}
	in := w.stepView(SectionRef{Board: "house", Task: "paint-the-house", Name: "quotes-in"})
	if in.Wait == nil || in.Wait.WaitingOn != "3 painters for quotes" || in.Wait.Until == nil ||
		!in.Wait.Until.Equal(time.Date(2027, 2, 12, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("quotes-in wait: %+v", in.Wait)
	}
	// One command: created, then the Brief, the plan and readiness, with no
	// Attention for a moment when the task had no steps.
	hs := w.history(ref)
	if k := kinds(hs); !slices.Equal(k, []string{"task.created", "task.summary_set", "decision.set",
		"step.added", "step.added", "step.added", "step.wait_started", "step.ready"}) {
		t.Fatalf("history: %v", k)
	}
	if v.Task.Unattended || len(v.Attention) != 0 {
		t.Fatalf("unattended %v, attention %v", v.Task.Unattended, v.Attention)
	}
}

func TestDocument_EveryErrorAndNothingChanged(t *testing.T) {
	w := newWorld(t)
	doc := `
board: house
title: Paint the house
driver: human
due: someday
decisions: { Budget: "1" }
sections:
  - slug: quotes
    title: Get quotes
    steps:
      - slug: Bad Slug
        title: One
      - slug: two
        title: Two
        owner: bob
        after: [three, nowhere]
      - slug: three
        title: Three
        after: [two]
      - slug: two
        title: Again
        wait: {}
  - slug: quotes
    title: Again
`
	_, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, doc))
	e := wantCode(t, err, CodeInvalid)
	var got []string
	for _, p := range e.Details.Errors {
		got = append(got, p.Location)
	}
	want := []string{"driver", "due", "decisions.Budget", "sections[0].steps[0].slug", "sections[0].steps[3].slug",
		"sections[1].slug", "sections[0].steps[1].owner", "sections[0].steps[1].after[1]",
		"sections[0].steps[3].wait", "sections[0].steps[1].after"}
	if !slices.Equal(got, want) {
		t.Fatalf("locations:\n got %v\nwant %v\n%v", got, want, e.Details.Errors)
	}
	if !strings.Contains(e.Message, "10 errors") {
		t.Fatalf("message %q", e.Message)
	}
	if _, err := w.s.TaskView(w.ctx, w.victor, TaskRef{Board: "house", Task: "paint-the-house"}); err == nil {
		t.Fatal("the task was created")
	}
}

func TestDocument_Schema(t *testing.T) {
	_, err := ParseDocument([]byte("title: 5\ncolour: red\nsections: [{steps: [{slug: a}]}]\n"))
	e := wantCode(t, err, CodeInvalid)
	var got []string
	for _, p := range e.Details.Errors {
		got = append(got, p.Location+": "+p.Message)
	}
	want := []string{": additional properties 'colour' not allowed", "sections[0].steps[0]: missing property 'title'", "title: got number, want string"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	_, err = ParseDocument([]byte("title: a\ntitle: b\n"))
	wantCode(t, err, CodeInvalid)
	_, err = ParseDocument([]byte("title: [a\n"))
	wantCode(t, err, CodeInvalid)
	_, err = ParseDocument([]byte("  \n"))
	wantCode(t, err, CodeInvalid)
	// JSON is read the same, and a date stays as written, for Koll to read
	// in the sender's time zone.
	d, err := ParseDocument([]byte(`{"title": "T", "due": "2027-03-01", "on_hold": true}`))
	w := d.Due
	if err != nil || w != "2027-03-01" || !d.OnHold {
		t.Fatalf("%v %+v", err, d)
	}
	if d := parse(t, "title: T\ndue: 2027-03-01\n"); d.Due != "2027-03-01" {
		t.Fatalf("due %q", d.Due)
	}
}

func TestDocument_ApplyToTask(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint the house")
	w.step(ref, "Existing")
	_, err := w.s.AddSection(w.ctx, w.victor, ref, NewSection{Title: "Later", Slug: "later"})
	w.must(err)
	// Steps name each other in either order, append to sections the task
	// has, and come after its steps.
	doc := `
sections:
  - slug: steps
    steps:
      - { slug: b, title: B, after: [a] }
      - { slug: a, title: A, after: [house/paint-the-house/existing] }
  - title: New section
    steps:
      - { title: C, after: [b] }
  - slug: later
    steps:
      - { title: D }
`
	d := parse(t, doc)
	err = w.s.ApplyPlan(w.ctx, w.pm, ref, d, "")
	wantCode(t, err, CodeReasonRequired)
	w.must(w.s.ApplyPlan(w.ctx, w.pm, ref, d, "the plan we agreed"))
	v := w.view(ref)
	var got []string
	for _, sec := range v.Sections {
		for _, st := range sec.Steps {
			got = append(got, sec.Slug+"/"+st.Step.Slug+"<"+strings.Join(st.After, ","))
		}
	}
	want := []string{"steps/existing<", "steps/b<a", "steps/a<existing", "later/d<", "new-section/c<b"}
	if !slices.Equal(got, want) {
		t.Fatalf("plan:\n got %v\nwant %v", got, want)
	}
	for _, h := range w.history(ref) {
		if h.kind == "step.added" && h.data["actor"] == "pm" && h.reason != "the plan we agreed" {
			t.Fatalf("reason %q on %v", h.reason, h.data)
		}
	}

	// Task-level keys, unknown sections and taken slugs are refused, all
	// at once.
	err = w.s.ApplyPlan(w.ctx, w.victor, ref, parse(t, `
title: X
sections:
  - slug: nope
    steps: [{ slug: a, title: Again }]
  - slug: steps
    title: Renamed
`), "")
	e := wantCode(t, err, CodeInvalid)
	var locs []string
	for _, p := range e.Details.Errors {
		locs = append(locs, p.Location)
	}
	if !slices.Equal(locs, []string{"title", "sections[0].title", "sections[0].steps[0].slug", "sections[1].title"}) {
		t.Fatalf("errors: %v", e.Details.Errors)
	}
}

func TestDocument_AgentsCreateWithoutReason(t *testing.T) {
	w := newWorld(t)
	_, err := w.s.CreateTaskFromDocument(w.ctx, w.pm, "house", parse(t, `
title: Fix the gutter
decisions: { side: north }
sections: [{ title: Work, steps: [{ title: Buy parts }] }]
`))
	w.must(err)
	// Changing it afterwards is a plan change like any other.
	err = w.s.ApplyPlan(w.ctx, w.pm, TaskRef{Board: "house", Task: "fix-the-gutter"}, parse(t, "sections: [{ slug: work, steps: [{ title: Fit them }] }]"), "")
	wantCode(t, err, CodeReasonRequired)
}

func TestDocument_Starter(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.pm, "house", Document{Sentence: "I want my house painted next year.", Driver: "pm"})
	w.must(err)
	if ref.Task != "i-want-my-house-painted-next-year" {
		t.Fatalf("ref %v", ref)
	}
	v := w.view(ref)
	if v.Task.Title != "I want my house painted next year" || v.Task.Description != "I want my house painted next year." {
		t.Fatalf("task %+v", v.Task)
	}
	steps := v.Sections[0].Steps
	if len(steps) != 1 || steps[0].Step.Slug != "scope-this-task" || steps[0].Owner != KindAgent || !steps[0].Step.Ready {
		t.Fatalf("steps %+v", steps)
	}
	desc := w.stepView(SectionRef{Board: "house", Task: ref.Task, Name: "scope-this-task"}).Step.Description
	// pm drives and created it, so it scopes with any human, not itself.
	for _, s := range []string{"koll ask house/i-want-my-house-painted-next-year/scope-this-task --to human", "Approve plan", "koll task hold house/i-want-my-house-painted-next-year"} {
		if !strings.Contains(desc, s) {
			t.Fatalf("description lacks %q:\n%s", s, desc)
		}
	}
	// A human creating it for pm to drive is the one asked; a human driver
	// is asked first.
	for _, c := range []struct {
		as     Actor
		driver string
		want   string
	}{{w.victor, "pm", "--to victor"}, {w.pm, "victor", "--to victor"}, {w.victor, "", "--to victor"}} {
		ref, err := w.s.CreateTaskFromDocument(w.ctx, c.as, "house", Document{Sentence: "Renew the car insurance", Driver: c.driver})
		w.must(err)
		desc := w.stepView(SectionRef{Board: "house", Task: ref.Task, Name: "scope-this-task"}).Step.Description
		if !strings.Contains(desc, c.want) || strings.Contains(desc, "--to pm") {
			t.Fatalf("driver %q: description lacks %q:\n%s", c.driver, c.want, desc)
		}
	}
	_, err = w.s.CreateTaskFromDocument(w.ctx, w.pm, "house", parse(t, "sentence: x\ntitle: y\n"))
	wantCode(t, err, CodeInvalid)

	for in, want := range map[string]string{
		"Internet is down":                         "Internet is down",
		"Internet is down. Router blinks red.":     "Internet is down",
		"Why is it slow? Check it\nmore":           "Why is it slow?",
		strings.Repeat("word ", 30):                strings.TrimSpace(strings.Repeat("word ", 15)) + "…",
		"  Renew the car insurance before March. ": "Renew the car insurance before March",
	} {
		if got := starterTitle(in); got != want {
			t.Errorf("starterTitle(%q) = %q, want %q", in, got, want)
		}
	}
}
