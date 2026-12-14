package domain

import (
	"slices"
	"strings"
	"testing"
)

const prURL = "https://github.com/acme/app/pull/212"

func TestParams_AddStep(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Fix login")
	merged := w.addStep(ref, NewStep{Title: "PR merged", Kind: StepKindWait, Owner: "pm", Within: "3d",
		Params: Params{{Key: "pr_url", Value: " " + prURL + " "}, {Key: "want", Value: "merged"}}})
	want := Params{{Key: "pr_url", Value: prURL}, {Key: "want", Value: "merged"}}
	if got := w.stepView(merged).Params; !slices.Equal(got, want) {
		t.Fatalf("params %+v", got)
	}
	h := lastOf(w.history(ref), "step.added")
	if ps, _ := h.data["params"].(map[string]any); ps["pr_url"] != prURL || ps["want"] != "merged" {
		t.Fatalf("history %+v", h.data)
	}
	// Work steps take them too; a step without says nothing about them.
	build := w.addStep(ref, NewStep{Title: "Build", Params: Params{{Key: "branch", Value: "fix-login"}}})
	if got := w.stepView(build).Params; len(got) != 1 {
		t.Fatalf("params %+v", got)
	}
	plain := w.step(ref, "Merge")
	if got := w.stepView(plain).Params; got != nil {
		t.Fatalf("params %+v", got)
	}
	if _, ok := lastOf(w.history(ref), "step.added").data["params"]; ok {
		t.Fatal("history has params")
	}

	many := Params{}
	for i := range maxParams + 1 {
		many = append(many, Param{Key: "k" + strings.Repeat("x", i), Value: "v"})
	}
	for _, c := range []struct {
		name string
		ns   NewStep
		want string
	}{
		{"on a timer", NewStep{Title: "T", Kind: StepKindTimer, For: "1d", Params: Params{{Key: "a", Value: "b"}}}, "a timer has no params"},
		{"a bad key", NewStep{Title: "T", Params: Params{{Key: "PR", Value: "1"}}}, `param key "PR"`},
		{"twice", NewStep{Title: "T", Params: Params{{Key: "a", Value: "1"}, {Key: "a", Value: "2"}}}, `param "a" is given twice`},
		{"no value", NewStep{Title: "T", Params: Params{{Key: "a", Value: "  "}}}, "param a has no value"},
		{"two lines", NewStep{Title: "T", Params: Params{{Key: "a", Value: "one\ntwo"}}}, "param a is one line"},
		{"too long", NewStep{Title: "T", Params: Params{{Key: "a", Value: strings.Repeat("x", maxParamValueLen+1)}}}, "longer than 500"},
		{"not a link", NewStep{Title: "T", Params: Params{{Key: "pr_url", Value: "212"}}}, "param pr_url holds a link"},
		{"too many", NewStep{Title: "T", Params: many}, "at most 20 params"},
	} {
		_, err := w.s.AddStep(w.ctx, w.victor, ref, c.ns)
		if e := wantCode(t, err, CodeInvalid); !strings.Contains(e.Message, c.want) {
			t.Errorf("%s: %s", c.name, e.Message)
		}
	}
}

func TestParams_Edit(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Fix login")
	merged := w.addStep(ref, NewStep{Title: "PR merged", Kind: StepKindWait, Owner: "pm", Within: "3d",
		Description: "Merge when approved.", Params: Params{{Key: "pr_url", Value: prURL}, {Key: "want", Value: "merged"}}})
	version := w.stepView(merged).Step.Version

	// One key changes, a new one goes last, and nothing else moves; no
	// version is needed.
	pr219 := "https://github.com/acme/app/pull/219"
	w.must(w.s.EditStep(w.ctx, w.pm, merged, StepEdit{Reason: "#212 closed, reopened as #219",
		Params: []Param{{Key: "pr_url", Value: pr219}, {Key: "repo", Value: "acme/app"}}}))
	sv := w.stepView(merged)
	want := Params{{Key: "pr_url", Value: pr219}, {Key: "want", Value: "merged"}, {Key: "repo", Value: "acme/app"}}
	if !slices.Equal(sv.Params, want) || sv.Step.Description != "Merge when approved." || sv.Step.Version != version+1 {
		t.Fatalf("after the edit: %+v, %q, version %d", sv.Params, sv.Step.Description, sv.Step.Version)
	}
	h := lastOf(w.history(ref), "step.edited")
	ch, _ := h.data["params"].(map[string]any)
	pr, _ := ch["pr_url"].(map[string]any)
	repo, _ := ch["repo"].(map[string]any)
	if len(ch) != 2 || pr["before"] != prURL || pr["after"] != pr219 || repo["after"] != "acme/app" || repo["before"] != nil ||
		!slices.Contains(anyStrings(h.data["changed"]), "params") || h.reason != "#212 closed, reopened as #219" {
		t.Fatalf("history %+v", h.data)
	}
	if got := describe(h.kind, h.data); got != "edited step house/fix-login/pr-merged: params; params pr_url "+prURL+" → "+pr219+", repo acme/app (new)" {
		t.Fatalf("described as %q", got)
	}
	// The owner's live stream hears of it, as of any edit.
	if e := LiveEntries(Commit{Entries: []Entry{{Kind: "step.edited", Data: h.data}}})[0]; !slices.Contains(e.Members, "pm") {
		t.Fatalf("live members %v", e.Members)
	}

	// An empty value removes a key; removing one it does not have, or
	// setting a value it has, changes nothing and records nothing.
	w.must(w.s.EditStep(w.ctx, w.victor, merged, StepEdit{Params: []Param{{Key: "repo", Value: ""}}}))
	if got := w.stepView(merged).Params; !slices.Equal(got, want[:2]) {
		t.Fatalf("after removing: %+v", got)
	}
	if got := describe("step.edited", lastOf(w.history(ref), "step.edited").data); !strings.HasSuffix(got, "; params repo removed") {
		t.Fatalf("described as %q", got)
	}
	n := len(w.history(ref))
	w.must(w.s.EditStep(w.ctx, w.victor, merged, StepEdit{Params: []Param{{Key: "repo", Value: ""}, {Key: "want", Value: "merged"}}}))
	if len(w.history(ref)) != n {
		t.Fatal("an edit that changed nothing was recorded")
	}

	// A bad edit changes nothing.
	for _, c := range []struct {
		edit []Param
		want string
	}{
		{[]Param{{Key: "want", Value: "approved"}, {Key: "pr_url", Value: "219"}}, "param pr_url holds a link"},
		{[]Param{{Key: "Bad", Value: "x"}}, `param key "Bad"`},
	} {
		e := wantCode(t, w.s.EditStep(w.ctx, w.victor, merged, StepEdit{Params: c.edit}), CodeInvalid)
		if !strings.Contains(e.Message, c.want) {
			t.Errorf("%v: %s", c.edit, e.Message)
		}
	}
	if got := w.stepView(merged).Params; !slices.Equal(got, want[:2]) {
		t.Fatalf("after refused edits: %+v", got)
	}

	// A step with params cannot become a timer, nor a timer take them.
	first := w.step(ref, "Write it")
	later := w.addStep(ref, NewStep{Title: "Check", After: []string{first.Name}, Params: Params{{Key: "a", Value: "b"}}})
	e := wantCode(t, w.s.EditStep(w.ctx, w.victor, later, StepEdit{Kind: ptrTo(StepKindTimer), For: ptrTo("1d")}), CodeInvalid)
	if !strings.Contains(e.Message, "a timer has no params") {
		t.Fatal(e.Message)
	}
	dries := w.addStep(ref, NewStep{Title: "Paint dries", Kind: StepKindTimer, For: "2d"})
	e = wantCode(t, w.s.EditStep(w.ctx, w.victor, dries, StepEdit{Params: []Param{{Key: "a", Value: "b"}}}), CodeInvalid)
	if !strings.Contains(e.Message, "a timer has no params") {
		t.Fatal(e.Message)
	}

	// Agents cannot change a done step's, as with any edit.
	w.must(w.s.CompleteStep(w.ctx, w.pm, merged, nil))
	wantCode(t, w.s.EditStep(w.ctx, w.pm, merged, StepEdit{Reason: "x", Params: []Param{{Key: "want", Value: "x"}}}), CodeForbiddenForAgents)
	w.must(w.s.EditStep(w.ctx, w.victor, merged, StepEdit{Params: []Param{{Key: "want", Value: "x"}}}))
}

func TestParams_PlanDocument(t *testing.T) {
	w := newWorld(t)
	d, err := ParseDocument([]byte(`
title: Fix login
sections:
  - slug: steps
    title: Steps
    steps:
      - slug: pr-merged
        title: PR merged
        kind: wait
        owner: pm
        within: 3d
        params:
          want: merged
          pr: 147
          draft: false
          pr_url: "https://github.com/acme/app/pull/147"
`))
	w.must(err)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", d)
	w.must(err)
	// In the order written; a number or a boolean is kept as its text.
	want := Params{{Key: "want", Value: "merged"}, {Key: "pr", Value: "147"}, {Key: "draft", Value: "false"},
		{Key: "pr_url", Value: "https://github.com/acme/app/pull/147"}}
	if got := w.stepView(w.stepIn(ref, "pr-merged")).Params; !slices.Equal(got, want) {
		t.Fatalf("params %+v", got)
	}

	// The schema takes no lists or mappings as values.
	_, err = ParseDocument([]byte("title: T\nsections:\n  - title: S\n    steps:\n      - title: G\n        params: {a: [1, 2]}\n"))
	if e := wantCode(t, err, CodeInvalid); len(e.Details.Errors) != 1 || e.Details.Errors[0].Location != "sections[0].steps[0].params.a" ||
		e.Details.Errors[0].Message != "got array, want boolean, number or string" {
		t.Fatalf("%+v", e.Details.Errors)
	}
	// The rest is checked with a step's rules, each problem at its place.
	d, err = ParseDocument([]byte(`
sections:
  - slug: steps
    steps:
      - title: Later
        kind: timer
        for: 1d
        params: {a: b}
      - title: Watch
        params: {pr_url: "212"}
`))
	w.must(err)
	e := wantCode(t, w.s.ApplyPlan(w.ctx, w.victor, ref, d, ""), CodeInvalid)
	var locs []string
	for _, fe := range e.Details.Errors {
		locs = append(locs, fe.Location)
	}
	if want := []string{"sections[0].steps[0].kind", "sections[0].steps[1].params"}; !slices.Equal(locs, want) {
		t.Fatalf("locations %v: %+v", locs, e.Details.Errors)
	}
}

// A pushback adds rework with the params its definition gives.
func TestParams_Rework(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Fix login")
	gate := w.addStep(ref, NewStep{Title: "PR approved", Kind: StepKindWait, Owner: "victor", Within: "2d",
		Rework: []ReworkStep{{Title: "Address the review", Owner: "pm", Params: Params{{Key: "branch", Value: "fix-login"}}}}})
	rw := w.stepView(gate).Rework
	if len(rw) != 1 || !slices.Equal(rw[0].Params, Params{{Key: "branch", Value: "fix-login"}}) {
		t.Fatalf("rework %+v", rw)
	}
	r := w.pushback(w.victor, gate, PushbackSpec{Note: "Changes requested"})
	if len(r.Steps) != 1 {
		t.Fatalf("result %+v", r)
	}
	if got := w.stepView(w.stepIn(ref, "address-the-review")).Params; !slices.Equal(got, Params{{Key: "branch", Value: "fix-login"}}) {
		t.Fatalf("params %+v", got)
	}
	_, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "G",
		Rework: []ReworkStep{{Title: "A", Params: Params{{Key: "pr_url", Value: "212"}}}}})
	if e := wantCode(t, err, CodeInvalid); !strings.Contains(e.Message, "rework[0]: param pr_url holds a link") {
		t.Fatal(e.Message)
	}
}

// koll wait on a work step adds the wait step with its params; on a wait
// step, params are changed with an edit.
func TestParams_Wait(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Fix login")
	deploy := w.addStep(ref, NewStep{Title: "Deploy", Owner: "pm"})
	w.must(w.s.ClaimStep(w.ctx, w.pm, deploy))
	sl, err := w.s.WaitStep(w.ctx, w.pm, deploy, WaitSpec{On: "PR #212 merged", Owner: "victor", Until: "+1d",
		Params: Params{{Key: "pr_url", Value: prURL}, {Key: "want", Value: "merged"}}})
	w.must(err)
	wait := w.stepIn(ref, sl)
	if got := w.stepView(wait).Params; !slices.Equal(got, Params{{Key: "pr_url", Value: prURL}, {Key: "want", Value: "merged"}}) {
		t.Fatalf("params %+v", got)
	}
	if ps, _ := lastOf(w.history(ref), "step.added").data["params"].(map[string]any); ps["want"] != "merged" {
		t.Fatal("history has no params")
	}
	e := wantCode(t, w.waitStep(w.victor, wait, WaitSpec{Params: Params{{Key: "want", Value: "approved"}}}), CodeInvalid)
	if !strings.Contains(e.Message, "koll step edit house/fix-login/pr-212-merged --param") {
		t.Fatal(e.Message)
	}
	other := w.addStep(ref, NewStep{Title: "Announce", Owner: "pm"})
	w.must(w.s.ClaimStep(w.ctx, w.pm, other))
	e = wantCode(t, w.waitStep(w.pm, other, WaitSpec{On: "Released", Until: "+1d", Params: Params{{Key: "x", Value: ""}}}), CodeInvalid)
	if !strings.Contains(e.Message, "param x has no value") {
		t.Fatal(e.Message)
	}
}
