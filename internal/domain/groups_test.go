package domain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/boivie/koll/internal/store"
)

// threeCommits is a change in three commits: each is written by pm, polished
// and opened as a pull request by victor, and merged after review.
const threeCommits = `
title: Rate limits for acme/app
sections:
  - slug: work
    title: The change
    steps:
      - slug: parser
        title: The config parser reads limits
        description: |
          Model it on the timeout option. Gate: go test ./config green.
        steps:
          - { slug: implement, title: Implement it, owner: pm }
          - { slug: open-the-pr, title: Polish and open the PR, owner: victor, fields: [{ key: pr_url }] }
          - slug: pr-merged
            title: PR merged
            kind: wait
            owner: victor
            within: 2d
            rework: [{ title: Address the review, owner: pm }]
      - slug: limiter
        title: The limiter
        after: [parser]
        steps:
          - { slug: implement, title: Implement it, owner: pm }
          - { slug: open-the-pr, title: Polish and open the PR, owner: victor }
          - { slug: pr-merged, title: PR merged, kind: wait, owner: victor, within: 2d }
      - title: Update the changelog
        owner: pm
        after: [limiter]
      - slug: docs
        title: Document the limits
        after: [parser-pr-merged]
        steps:
          - { title: Write the page, owner: pm }
`

// groupRows reads a task's steps and groups as stored: each step as
// slug<after,…[group].
func (w *world) groupRows(ref TaskRef) ([]string, []store.Group) {
	w.t.Helper()
	v := w.view(ref)
	rows, err := w.st.Steps(w.ctx, v.Task.ID)
	w.must(err)
	groups, err := w.st.Groups(w.ctx, v.Task.ID)
	w.must(err)
	slugOf := map[int64]string{}
	for _, g := range groups {
		slugOf[g.ID] = g.Slug
	}
	w.checkGroups(ref, rows, "reading "+ref.Task)
	var out []string
	for _, sec := range v.Sections {
		for _, st := range sec.Steps {
			var row store.Step
			for _, r := range rows {
				if r.ID == st.Step.ID {
					row = r
				}
			}
			s := st.Step.Slug + "<" + strings.Join(st.After, ",")
			if row.GroupID != 0 {
				s += "[" + slugOf[row.GroupID] + "]"
			}
			out = append(out, s)
		}
	}
	return out, groups
}

func TestGroups_PlanDocument(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, threeCommits))
	w.must(err)
	got, groups := w.groupRows(ref)
	// Steps carry their group's slug and chain; a group's after is on its
	// first step, and after a group is after its last.
	want := []string{
		"parser-implement<[parser]",
		"parser-open-the-pr<parser-implement[parser]",
		"parser-pr-merged<parser-open-the-pr[parser]",
		"limiter-implement<parser-pr-merged[limiter]",
		"limiter-open-the-pr<limiter-implement[limiter]",
		"limiter-pr-merged<limiter-open-the-pr[limiter]",
		"update-the-changelog<limiter-pr-merged",
		"docs-write-the-page<parser-pr-merged[docs]",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("plan:\n got %v\nwant %v", got, want)
	}
	if len(groups) != 3 || groups[0].Title != "The config parser reads limits" ||
		groups[0].Description != "Model it on the timeout option. Gate: go test ./config green.\n" {
		t.Fatalf("groups %+v", groups)
	}
	// Only the first step has had a turn.
	if !w.stepView(w.stepIn(ref, "parser-implement")).Step.Ready || w.stepView(w.stepIn(ref, "parser-open-the-pr")).Step.Ready {
		t.Fatal("readiness")
	}

	// History: each group with its steps' paths, then steps naming their group.
	hs := w.history(ref)
	var added []string
	for _, h := range hs {
		switch h.kind {
		case "group.added":
			steps, _ := h.data["steps"].([]any)
			added = append(added, fmt.Sprintf("%s:%d", h.data["group"], len(steps)))
			if h.data["group"] == "house/rate-limits-for-acme-app/parser" &&
				(steps[0] != "house/rate-limits-for-acme-app/parser-implement" || describe(h.kind, h.data) != "added group house/rate-limits-for-acme-app/parser (3 steps)") {
				t.Fatalf("group.added %v: %s", h.data, describe(h.kind, h.data))
			}
		case "step.added":
			g, _ := h.data["group"].(string)
			in := strings.HasPrefix(strings.TrimPrefix(h.data["step"].(string), "house/rate-limits-for-acme-app/"), strings.TrimPrefix(g, "house/rate-limits-for-acme-app/")+"-")
			if (g == "") != (h.data["step"] == "house/rate-limits-for-acme-app/update-the-changelog") || (g != "" && !in) {
				t.Fatalf("step.added %v", h.data)
			}
		}
	}
	if !slices.Equal(added, []string{"house/rate-limits-for-acme-app/parser:3", "house/rate-limits-for-acme-app/limiter:3", "house/rate-limits-for-acme-app/docs:1"}) {
		t.Fatalf("groups added %v", added)
	}

	// A group's slug is taken: by a section, a group or a step.
	_, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "X", Slug: "parser"})
	wantCode(t, err, CodeConflict)
	_, err = w.s.AddSection(w.ctx, w.victor, ref, NewSection{Title: "X", Slug: "limiter"})
	wantCode(t, err, CodeConflict)
	// A step added after a group comes after its last steps.
	sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Announce it", After: []string{"house/rate-limits-for-acme-app/limiter"}})
	w.must(err)
	if a := w.stepView(w.stepIn(ref, sl)).After; !slices.Equal(a, []string{"limiter-pr-merged"}) {
		t.Fatalf("after a group: %v", a)
	}
}

func TestGroups_Chaining(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, `
title: Order a sofa
sections:
  - title: Steps
    steps:
      - { slug: measure, title: Measure the room }
      - { slug: pick, title: Pick one }
      - title: Order it
        after: [measure, pick]
        steps:
          - { title: Ask for a quote }
          - { title: Check the stock, after: [] }
          - { title: Pay, after: [ask-for-a-quote, check-the-stock] }
          - { title: Delivered, kind: wait, within: 3w }
`))
	w.must(err)
	got, groups := w.groupRows(ref)
	// after: [] opts out of the chain and takes the group's after, as a
	// first step; a sibling is named by its slug as written.
	want := []string{
		"measure<[]",
		"pick<[]",
		"order-it-ask-for-a-quote<measure,pick[order-it]",
		"order-it-check-the-stock<measure,pick[order-it]",
		"order-it-pay<order-it-ask-for-a-quote,order-it-check-the-stock[order-it]",
		"order-it-delivered<order-it-pay[order-it]",
	}
	for i := range want {
		want[i] = strings.Replace(want[i], "[]", "", 1)
	}
	if !slices.Equal(got, want) || len(groups) != 1 || groups[0].Slug != "order-it" {
		t.Fatalf("plan:\n got %v\nwant %v\n%+v", got, want, groups)
	}
}

func TestGroups_Slugs(t *testing.T) {
	w := newWorld(t)
	long := strings.Repeat("x", 40)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, `
title: Slugs
sections:
  - title: Steps
    steps:
      - title: A very long title that makes a slug well over the limit
        steps:
          - { slug: a, title: A }
          - { slug: a-very-long-title-that-makes-b, title: B }
          - { title: Make a slug from this title, owner: pm }
`))
	w.must(err)
	got, _ := w.groupRows(ref)
	// A group's slug from a title leaves its steps room; a step slug that
	// already starts with its group's is kept.
	want := []string{
		"a-very-long-title-that-a<",
		"a-very-long-title-that-makes-b<a-very-long-title-that-a",
		"a-very-long-title-that-make-a-slug-from-this<a-very-long-title-that-makes-b",
	}
	for i := range want {
		want[i] += "[a-very-long-title-that]"
	}
	if !slices.Equal(got, want) {
		t.Fatalf("plan:\n got %v\nwant %v", got, want)
	}
	_, err = w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, `
title: Too long
sections:
  - title: Steps
    steps:
      - slug: `+long+`
        title: G
        steps: [{ slug: implement, title: A }]
      - slug: `+long+`-and-more
        title: H
        steps: [{ title: B }]
`))
	e := wantCode(t, err, CodeInvalid)
	var msgs []string
	for _, p := range e.Details.Errors {
		msgs = append(msgs, p.Location+": "+p.Message)
	}
	if len(msgs) != 2 || !strings.Contains(msgs[0], "sections[0].steps[0].steps[0].slug: slug \"implement\" is") ||
		!strings.Contains(msgs[1], "sections[0].steps[1].slug: slug") || !strings.Contains(msgs[1], "at most 46 characters") {
		t.Fatalf("errors %q", msgs)
	}
}

func TestGroups_DocumentErrors(t *testing.T) {
	w := newWorld(t)
	// The schema holds a group to a group's keys, and one level.
	_, err := ParseDocument([]byte(`
title: T
sections:
  - title: S
    steps:
      - { slug: g, title: G, owner: pm, kind: wait, steps: [{ title: A, steps: [{ title: B }] }] }
      - { slug: h, title: H, steps: [] }
      - { slug: i, steps: [{ title: A }] }
      - { slug: j }
`))
	e := wantCode(t, err, CodeInvalid)
	var got []string
	for _, p := range e.Details.Errors {
		got = append(got, p.Location+": "+p.Message)
	}
	want := []string{
		"sections[0].steps[0]: g is a group: a group takes slug, title, description, after and steps; put kind and owner on its steps",
		"sections[0].steps[0].steps[0]: a group's steps are steps, never groups: groups go one level deep",
		"sections[0].steps[1].steps: a group holds at least one step",
		"sections[0].steps[2]: missing property 'title'",
		"sections[0].steps[3]: missing property 'title'",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("schema:\n got %q\nwant %q", got, want)
	}

	// What after can name is checked with everything else.
	_, err = w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, `
title: T
sections:
  - slug: s
    title: S
    steps:
      - slug: g
        title: G
        after: [g, g-a, s]
        steps:
          - { slug: a, title: A, after: [g] }
          - { slug: b, title: B }
      - slug: h
        title: H
        after: [h-b]
        steps:
          - { slug: a, title: A, after: [h-b] }
          - { slug: b, title: B }
`))
	e = wantCode(t, err, CodeInvalid)
	got = nil
	for _, p := range e.Details.Errors {
		got = append(got, p.Location+": "+p.Message)
	}
	want = []string{
		"sections[0].steps[0].steps[0].after[0]: a step cannot come after its own group",
		"sections[0].steps[0].after[0]: a group cannot come after itself",
		"sections[0].steps[0].after[1]: a group cannot come after one of its own steps",
		`sections[0].steps[0].after[2]: "s" is a section, not a step or a group`,
		"sections[0].steps[1].after[0]: a group cannot come after one of its own steps",
		"sections[0].steps[1].steps[0].after: after makes a cycle: h-a after h-b after h-a",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("plan:\n got %q\nwant %q", got, want)
	}
}

func TestGroups_ApplyPlan(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, threeCommits))
	w.must(err)
	// The next commit is appended after the last, naming it.
	w.must(w.s.ApplyPlan(w.ctx, w.pm, ref, parse(t, `
sections:
  - slug: work
    steps:
      - slug: metrics
        title: Count what is limited
        after: [limiter]
        steps:
          - { slug: implement, title: Implement it, owner: pm }
          - { slug: pr-merged, title: PR merged, kind: wait, owner: victor, within: 2d }
`), "the next commit"))
	got, _ := w.groupRows(ref)
	if !slices.Contains(got, "metrics-implement<limiter-pr-merged[metrics]") || !slices.Contains(got, "metrics-pr-merged<metrics-implement[metrics]") {
		t.Fatalf("plan %v", got)
	}
	g := lastOf(w.history(ref), "group.added")
	if g.reason != "the next commit" {
		t.Fatalf("group.added %+v", g)
	}
	// A group the task has is not appended to.
	err = w.s.ApplyPlan(w.ctx, w.pm, ref, parse(t, `
sections:
  - slug: work
    steps:
      - slug: metrics
        title: Count what is limited
        steps: [{ title: Again }]
`), "more")
	e := wantCode(t, err, CodeInvalid)
	if len(e.Details.Errors) != 1 || e.Details.Errors[0].Message != "house/rate-limits-for-acme-app/metrics is a group the task has; add a step to it with koll step add --before" {
		t.Fatalf("errors %+v", e.Details.Errors)
	}
}

func TestGroups_ReworkCarriesTheGroupSlug(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, `
title: Fix login
sections:
  - title: Work
    steps:
      - slug: fix
        title: Fix it
        steps:
          - slug: pr-merged
            title: PR merged
            kind: wait
            owner: victor
            within: 2d
            rework: [{ title: Address the review, owner: pm }]
`))
	w.must(err)
	gate := w.stepIn(ref, "fix-pr-merged")
	for round := 2; round <= 3; round++ {
		r := w.pushback(w.victor, gate, PushbackSpec{Note: "changes requested"})
		want := "house/fix-login/fix-address-the-review"
		if round == 3 {
			want += "-2"
		}
		if !slices.Equal(r.Steps, []string{want}) {
			t.Fatalf("round %d: %v", round, r.Steps)
		}
		rework := w.stepIn(ref, strings.TrimPrefix(want, "house/fix-login/"))
		if row := w.row(rework); row.GroupID == 0 || row.GroupID != w.row(gate).GroupID {
			t.Fatalf("round %d: rework in group %d, gate in %d", round, row.GroupID, w.row(gate).GroupID)
		}
		w.must(w.s.ClaimStep(w.ctx, w.pm, rework))
		w.must(w.s.CompleteStep(w.ctx, w.pm, rework, nil))
		w.clock.Advance(time.Minute)
	}
}

// commitPlan is one commit as a group, between a step before it and one
// after it: setup, then fix (implement, open the PR, PR merged), then
// announce.
const commitPlan = `
title: Fix login
sections:
  - slug: work
    title: Work
    steps:
      - { slug: setup, title: Set up, owner: pm }
      - slug: fix
        title: Fix it
        description: The spec.
        after: [setup]
        steps:
          - { slug: implement, title: Implement it, owner: pm }
          - { slug: open-the-pr, title: Open the PR, owner: victor }
          - slug: pr-merged
            title: PR merged
            kind: wait
            owner: victor
            within: 2d
            rework: [{ title: Address the review, owner: pm }]
      - { slug: announce, title: Announce it, owner: pm, after: [fix] }
  - slug: later
    title: Later
    steps:
      - { slug: tidy, title: Tidy up, owner: pm }
`

func commitTask(w *world) TaskRef {
	w.t.Helper()
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(w.t, commitPlan))
	w.must(err)
	return ref
}

// finish claims and completes a work step as as.
func (w *world) finish(as Actor, ref SectionRef) {
	w.t.Helper()
	w.must(w.s.ClaimStep(w.ctx, as, ref))
	w.must(w.s.CompleteStep(w.ctx, as, ref, nil))
}

func TestGroups_StepInFrontJoins(t *testing.T) {
	w := newWorld(t)
	ref := commitTask(w)
	// --before a step in a group: the new step joins it, carries its slug,
	// and step.added names the group.
	sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Write the tests", Owner: "pm", Before: "fix-open-the-pr"})
	w.must(err)
	if sl != "fix-write-the-tests" || w.row(w.stepIn(ref, sl)).GroupID != w.row(w.stepIn(ref, "fix-implement")).GroupID {
		t.Fatalf("added %s in group %d", sl, w.row(w.stepIn(ref, sl)).GroupID)
	}
	if h := lastOf(w.history(ref), "step.added"); h.data["group"] != "house/fix-login/fix" {
		t.Fatalf("step.added %v", h.data)
	}
	// In front of the group's first step it joins too; in front of the step
	// after the group, it does not.
	sl, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Read the issue", Slug: "read", Before: "fix-implement"})
	w.must(err)
	if sl != "fix-read" {
		t.Fatalf("slug %s", sl)
	}
	sl, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Draft the post", Before: "announce"})
	w.must(err)
	if sl != "draft-the-post" || w.row(w.stepIn(ref, sl)).GroupID != 0 {
		t.Fatalf("outside the group: %s", sl)
	}
	got, _ := w.groupRows(ref)
	want := []string{
		"setup<",
		"fix-read<[fix]",
		"fix-implement<setup,fix-read[fix]",
		"fix-write-the-tests<[fix]",
		"fix-open-the-pr<fix-implement,fix-write-the-tests[fix]",
		"fix-pr-merged<fix-open-the-pr[fix]",
		"draft-the-post<",
		"announce<fix-pr-merged,draft-the-post",
		"tidy<",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("plan:\n got %v\nwant %v", got, want)
	}
	// --before a group is refused: a group has no turn to come before. The
	// steps added with no after are ready, so the turn is theirs.
	_, err = w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "X", Before: "fix"})
	if e := wantCode(t, err, CodeNotFound); e.Message != "house/fix-login/fix is a group, not a step; its turn is at house/fix-login/fix-read, house/fix-login/fix-write-the-tests" {
		t.Fatalf("message %q", e.Message)
	}
}

func TestGroups_WaitAndReworkJoin(t *testing.T) {
	w := newWorld(t)
	ref := commitTask(w)
	w.finish(w.pm, w.stepIn(ref, "setup"))
	// koll wait on a step in a group: the wait step it inserts joins it.
	impl := w.stepIn(ref, "fix-implement")
	w.must(w.s.ClaimStep(w.ctx, w.pm, impl))
	w.must(w.waitStep(w.pm, impl, WaitSpec{On: "CI green", Until: "+1h"}))
	if r := w.row(w.stepIn(ref, "fix-ci-green")); r.GroupID == 0 || r.GroupID != w.row(impl).GroupID {
		t.Fatalf("wait step in group %d", r.GroupID)
	}
	if h := lastOf(w.history(ref), "step.added"); h.data["group"] != "house/fix-login/fix" {
		t.Fatalf("step.added %v", h.data)
	}
	w.must(w.s.CompleteStep(w.ctx, w.pm, w.stepIn(ref, "fix-ci-green"), nil))
	w.finish(w.pm, impl)
	w.finish(w.victor, w.stepIn(ref, "fix-open-the-pr"))
	// The pusher's own rework joins the gate's group, as prepared rework
	// does; a round's steps are in its gate's group.
	gate := w.stepIn(ref, "fix-pr-merged")
	r := w.pushback(w.victor, gate, PushbackSpec{Note: "no", Rework: &[]ReworkStep{{Title: "Rename it", Owner: "pm"}}})
	if !slices.Equal(r.Steps, []string{"house/fix-login/fix-rename-it"}) {
		t.Fatalf("rework %v", r.Steps)
	}
	if w.row(w.stepIn(ref, "fix-rename-it")).GroupID != w.row(gate).GroupID {
		t.Fatal("the pusher's rework is outside the group")
	}
	w.checkTurn(ref, "after the pushback")
	// A step outside the group put in front of the gate during its round is
	// in front of it, not in its round.
	w.must(w.s.EditStep(w.ctx, w.victor, gate, StepEdit{After: &[]string{"fix-open-the-pr", "fix-rename-it", "tidy"}, Reason: "r"}))
	if _, in := w.rounds(ref).inRound(w.row(w.stepIn(ref, "tidy")).ID); in {
		t.Fatal("a step outside the group joined its gate's round")
	}
	w.checkTurn(ref, "after the edit")
}

func TestGroups_PositionsKeepRuns(t *testing.T) {
	w := newWorld(t)
	ref := commitTask(w)
	// work is setup(1), fix-implement(2), fix-open-the-pr(3), fix-pr-merged(4), announce(5).
	for _, pos := range []int{3, 4} {
		_, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "X", Section: "work", Position: pos})
		if e := wantCode(t, err, CodeInvalid); e.Message != "that position is inside group house/fix-login/fix (positions 2 to 4): a step joins a group only when it is put in front of one of its steps, with --before" {
			t.Fatalf("position %d: %q", pos, e.Message)
		}
	}
	// At the run's edges it goes in, outside the group.
	for _, pos := range []int{2, 6} {
		sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: fmt.Sprintf("At %d", pos), Section: "work", Position: pos})
		w.must(err)
		if w.row(w.stepIn(ref, sl)).GroupID != 0 {
			t.Fatalf("at %d: in a group", pos)
		}
	}
	// work is setup, at-2, fix-implement(3), fix-open-the-pr, fix-pr-merged(5), announce, at-6.
	move := func(name string, m StepMove) error {
		m.Reason = "r"
		return w.s.MoveStep(w.ctx, w.victor, w.stepIn(ref, name), m)
	}
	// A step in a group moves within its run only.
	w.must(move("fix-pr-merged", StepMove{Position: 3}))
	w.must(move("fix-pr-merged", StepMove{Position: 5}))
	e := wantCode(t, move("fix-implement", StepMove{Position: 1}), CodeInvalid)
	if e.Message != "house/fix-login/fix-implement is in group house/fix-login/fix, whose steps sit together: move it within the group's run, positions 3 to 4" {
		t.Fatalf("message %q", e.Message)
	}
	e = wantCode(t, move("fix-implement", StepMove{Section: "later", Position: 1}), CodeInvalid)
	if !strings.Contains(e.Message, "whose steps stay in one section") {
		t.Fatalf("message %q", e.Message)
	}
	// A step outside moves around the run, never into it.
	e = wantCode(t, move("announce", StepMove{Position: 4}), CodeInvalid)
	if e.Message != "that position is inside group house/fix-login/fix (positions 3 to 5), and steps do not move into a group: put the step before or after its run" {
		t.Fatalf("message %q", e.Message)
	}
	w.must(move("announce", StepMove{Position: 3}))
	e = wantCode(t, move("tidy", StepMove{Section: "work", Position: 5}), CodeInvalid)
	if !strings.Contains(e.Message, "inside group house/fix-login/fix") {
		t.Fatalf("message %q", e.Message)
	}
	w.must(move("tidy", StepMove{Section: "work", Position: 7}))
	w.groupRows(ref)
}

func TestGroups_StepCommandsRefuseAGroup(t *testing.T) {
	w := newWorld(t)
	ref := commitTask(w)
	g := w.stepIn(ref, "fix")
	notReached := "house/fix-login/fix is a group, not a step; name one of its steps: house/fix-login/fix-implement, house/fix-login/fix-open-the-pr, house/fix-login/fix-pr-merged"
	check := func(err error, want string) {
		t.Helper()
		if e := wantCode(t, err, CodeNotFound); e.Message != want {
			t.Fatalf("message %q", e.Message)
		}
	}
	check(w.s.ClaimStep(w.ctx, w.pm, g), notReached)
	w.finish(w.pm, w.stepIn(ref, "setup"))
	underWay := "house/fix-login/fix is a group, not a step; its turn is at house/fix-login/fix-implement"
	check(w.s.ClaimStep(w.ctx, w.pm, g), underWay)
	check(w.s.CompleteStep(w.ctx, w.pm, g, nil), underWay)
	check(w.s.DropStep(w.ctx, w.victor, g, "r"), underWay)
	check(w.s.ReopenStep(w.ctx, w.victor, g, "r"), underWay)
	check(w.waitStep(w.pm, g, WaitSpec{Until: "+1h"}), underWay)
	check(w.s.ResumeStep(w.ctx, w.pm, g), underWay)
	check(w.s.AskStep(w.ctx, w.pm, g, Ask{To: []string{"victor"}, Prompt: "?"}), underWay)
	_, err := w.s.Pushback(w.ctx, w.victor, g, PushbackSpec{Note: "no"})
	check(err, underWay)
	title := "X"
	check(w.s.EditStep(w.ctx, w.victor, g, StepEdit{Title: &title, Reason: "r"}), underWay)
	check(w.s.MoveStep(w.ctx, w.victor, g, StepMove{Position: 1, Reason: "r"}), underWay)
	_, err = w.s.AddComment(w.ctx, w.victor, ref, NewComment{Body: "hi", Step: "fix"})
	check(err, underWay)
	// The resolver knows groups: a short reference to one, where a step is
	// wanted, is refused the same way.
	_, err = w.s.Resolve(w.ctx, w.pm, "fix-login/fix", RefStep)
	check(err, underWay)
	if r, err := w.s.Resolve(w.ctx, w.pm, "fix-login/fix-implement", RefStep); err != nil || r.Path() != "house/fix-login/fix-implement" {
		t.Fatalf("resolve %v %v", r, err)
	}
	// Where anything is wanted, or a group, a group resolves as one.
	for _, want := range []string{RefAny, RefGroup} {
		if r, err := w.s.Resolve(w.ctx, w.pm, "fix-login/fix", want); err != nil || r.Kind != RefGroup || r.Path() != "house/fix-login/fix" {
			t.Fatalf("resolve %s: %v %v", want, r, err)
		}
	}
	wantCode(t, func() error { _, err := w.s.Resolve(w.ctx, w.pm, "fix-login/fix-implement", RefGroup); return err }(), CodeNotFound)
	// A section is still not a step, as before.
	wantCode(t, w.s.ClaimStep(w.ctx, w.pm, w.stepIn(ref, "work")), CodeNotFound)
}

func TestGroups_Edit(t *testing.T) {
	w := newWorld(t)
	ref := commitTask(w)
	g := w.stepIn(ref, "fix")
	group := func() store.Group {
		_, gs := w.groupRows(ref)
		return gs[0]
	}
	title, desc := "Fix the login form", "The new spec."
	// Agents give a reason; the description needs the version last read.
	wantCode(t, w.s.EditGroup(w.ctx, w.pm, g, GroupEdit{Title: &title}), CodeReasonRequired)
	wantCode(t, w.s.EditGroup(w.ctx, w.victor, g, GroupEdit{Description: &desc}), CodeInvalid)
	e := wantCode(t, w.s.EditGroup(w.ctx, w.victor, g, GroupEdit{Version: 2, Description: &desc}), CodeConflict)
	if e.Details.CurrentVersion != 1 {
		t.Fatalf("details %+v", e.Details)
	}
	w.must(w.s.EditGroup(w.ctx, w.pm, g, GroupEdit{Version: 1, Title: &title, Description: &desc, Reason: "the issue says form"}))
	if got := group(); got.Title != title || got.Description != desc || got.Version != 2 {
		t.Fatalf("group %+v", got)
	}
	h := lastOf(w.history(ref), "group.edited")
	if h.data["title_before"] != "Fix it" || describe(h.kind, h.data) != "edited group house/fix-login/fix: title, description" {
		t.Fatalf("group.edited %v: %s", h.data, describe(h.kind, h.data))
	}
	// Nothing changed: no new version, no history.
	n := len(w.history(ref))
	w.must(w.s.EditGroup(w.ctx, w.victor, g, GroupEdit{Title: &title}))
	if len(w.history(ref)) != n || group().Version != 2 {
		t.Fatal("a no-op edit wrote")
	}
	// A step or a section is not a group.
	wantCode(t, w.s.EditGroup(w.ctx, w.victor, w.stepIn(ref, "setup"), GroupEdit{Title: &title}), CodeNotFound)
	wantCode(t, w.s.EditGroup(w.ctx, w.victor, w.stepIn(ref, "work"), GroupEdit{Title: &title}), CodeNotFound)
}

// groupView is a group as task-level inspect reads it.
func (w *world) groupView(ref TaskRef, sl string) GroupView {
	w.t.Helper()
	for _, sec := range w.view(ref).Sections {
		for _, g := range sec.Groups {
			if g.Group.Slug == sl {
				return g
			}
		}
	}
	w.t.Fatalf("no group %s", sl)
	return GroupView{}
}

// groupLine is where a group stands, in a few words.
func groupLine(g GroupView) string {
	return fmt.Sprintf("%s %d/%d rounds=%d current=%v after=%v", g.State, g.Progress.Done, g.Progress.Total, g.Rounds, g.Current, g.After)
}

// queueItem is the caller's queue item for a step.
func (w *world) queueItem(as Actor, sl string) QueueItem {
	w.t.Helper()
	q, err := w.s.Queue(w.ctx, as)
	w.must(err)
	for _, it := range q {
		if it.Step == sl {
			return it
		}
	}
	w.t.Fatalf("%s is not in the queue: %+v", sl, q)
	return QueueItem{}
}

func TestGroups_Reading(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, threeCommits))
	w.must(err)
	check := func(sl, want string) {
		t.Helper()
		if got := groupLine(w.groupView(ref, sl)); got != want {
			t.Fatalf("%s:\n got %s\nwant %s", sl, got, want)
		}
	}
	// The first group's first step is ready, so it is under way; the others
	// are not reached. A group comes after what its first steps come after.
	check("parser", "under_way 0/3 rounds=0 current=[parser-implement] after=[]")
	check("limiter", "not_reached 0/3 rounds=0 current=[] after=[parser-pr-merged]")
	check("docs", "not_reached 0/1 rounds=0 current=[] after=[parser-pr-merged]")
	if g := w.groupView(ref, "parser"); g.Section != "work" || !slices.Equal(g.Steps, []string{"parser-implement", "parser-open-the-pr", "parser-pr-merged"}) {
		t.Fatalf("parser %+v", g)
	}
	if st := w.stepView(w.stepIn(ref, "update-the-changelog")); st.Group != "" {
		t.Fatalf("changelog in %q", st.Group)
	}
	// koll next names the step's group.
	if it := w.queueItem(w.pm, "parser-implement"); it.Group != "parser" || it.GroupTitle != "The config parser reads limits" ||
		it.Reason != "ready, yours; in parser (The config parser reads limits)" {
		t.Fatalf("queue item %+v", it)
	}

	w.finish(w.pm, w.stepIn(ref, "parser-implement"))
	pr := w.stepIn(ref, "parser-open-the-pr")
	w.must(w.s.ClaimStep(w.ctx, w.victor, pr))
	w.must(w.s.CompleteStep(w.ctx, w.victor, pr, map[string]string{"pr_url": "https://example.com/acme/app/pull/7"}))
	check("parser", "under_way 2/3 rounds=0 current=[parser-pr-merged] after=[]")

	// A step in a group shows the group, its spec, and what the group's
	// other steps have filled in, whatever its after.
	gate := w.stepIn(ref, "parser-pr-merged")
	d, err := w.s.StepDetail(w.ctx, w.pm, gate)
	w.must(err)
	if d.Group == nil || d.Group.Group.Slug != "parser" || d.Group.Group.Description != "Model it on the timeout option. Gate: go test ./config green.\n" {
		t.Fatalf("group %+v", d.Group)
	}
	if len(d.GroupFields) != 1 || d.GroupFields[0].Step != "parser-open-the-pr" || d.GroupFields[0].Key != "pr_url" ||
		*d.GroupFields[0].Value != "https://example.com/acme/app/pull/7" || d.GroupFields[0].FilledBy != "victor" {
		t.Fatalf("group fields %+v", d.GroupFields)
	}
	if d, err := w.s.StepDetail(w.ctx, w.pm, w.stepIn(ref, "update-the-changelog")); err != nil || d.Group != nil || d.GroupFields != nil {
		t.Fatalf("a step in no group: %+v, %v", d.Group, err)
	}

	// A no: the rework joins the group and counts while its round is under
	// way; the queue names the group before the round.
	w.pushback(w.victor, gate, PushbackSpec{Note: "changes requested"})
	check("parser", "under_way 2/4 rounds=2 current=[parser-address-the-review] after=[]")
	if it := w.queueItem(w.pm, "parser-address-the-review"); it.Reason != "ready, yours; in parser (The config parser reads limits); round 2 after parser-pr-merged came back no: changes requested" {
		t.Fatalf("reason %q", it.Reason)
	}
	w.finish(w.pm, w.stepIn(ref, "parser-address-the-review"))
	check("parser", "under_way 3/4 rounds=2 current=[parser-pr-merged] after=[]")

	// Merged: the round is over and its rework folds out of the count.
	w.must(w.s.CompleteStep(w.ctx, w.victor, gate, nil))
	check("parser", "done 3/3 rounds=2 current=[] after=[]")
	check("limiter", "under_way 0/3 rounds=0 current=[limiter-implement] after=[parser-pr-merged]")

	// Every step dropped: the group is dropped.
	w.must(w.s.DropStep(w.ctx, w.victor, w.stepIn(ref, "docs-write-the-page"), "not needed"))
	check("docs", "dropped 0/0 rounds=0 current=[] after=[parser-pr-merged]")

	// Group-level inspect: the spec, what it comes after, and its steps.
	gd, err := w.s.GroupDetail(w.ctx, w.pm, SectionRef{Board: ref.Board, Task: ref.Task, Name: "parser"})
	w.must(err)
	var steps []string
	for _, st := range gd.Steps {
		steps = append(steps, st.Step.Slug)
	}
	if !slices.Equal(steps, []string{"parser-implement", "parser-open-the-pr", "parser-address-the-review", "parser-pr-merged"}) ||
		len(gd.After) != 0 || len(gd.Turns) != 1 || gd.Turns[0].Gate != "parser-pr-merged" {
		t.Fatalf("group detail: steps %v, after %d, turns %+v", steps, len(gd.After), gd.Turns)
	}
	gd, err = w.s.GroupDetail(w.ctx, w.pm, SectionRef{Board: ref.Board, Task: ref.Task, Name: "limiter"})
	w.must(err)
	if len(gd.After) != 1 || gd.After[0].Step.Slug != "parser-pr-merged" || gd.After[0].Step.State != StepDone {
		t.Fatalf("limiter after %+v", gd.After)
	}
	_, err = w.s.GroupDetail(w.ctx, w.pm, SectionRef{Board: ref.Board, Task: ref.Task, Name: "parser-implement"})
	wantCode(t, err, CodeNotFound)
}

func TestGroups_StateBeforeAnyTurn(t *testing.T) {
	w := newWorld(t)
	ref := commitTask(w)
	// fix comes after setup: not reached, though a step dropped before its
	// turn is finished.
	check := func(want string) {
		t.Helper()
		if got := groupLine(w.groupView(ref, "fix")); got != want {
			t.Fatalf("\n got %s\nwant %s", got, want)
		}
	}
	check("not_reached 0/3 rounds=0 current=[] after=[setup]")
	w.must(w.s.DropStep(w.ctx, w.victor, w.stepIn(ref, "fix-pr-merged"), "not needed"))
	check("not_reached 0/2 rounds=0 current=[] after=[setup]")
	w.finish(w.pm, w.stepIn(ref, "setup"))
	check("under_way 0/2 rounds=0 current=[fix-implement] after=[setup]")
}

// flatPlan is a plan that started flat: one commit's handoffs as plain
// steps, before and after other work.
const flatPlan = `
title: Fix login
sections:
  - slug: work
    title: Work
    steps:
      - { slug: setup, title: Set up, owner: pm }
      - { slug: write, title: Write the fix, owner: pm, after: [setup] }
      - { slug: open-pr, title: Open the PR, owner: victor, after: [write] }
      - slug: pr-merged
        title: PR merged
        kind: wait
        owner: victor
        within: 2d
        after: [open-pr]
      - { slug: announce, title: Announce it, owner: pm, after: [pr-merged] }
  - slug: later
    title: Later
    steps:
      - { slug: tidy, title: Tidy up, owner: pm }
`

func TestGroups_Wrap(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, flatPlan))
	w.must(err)
	wrap := func(as Actor, ng NewGroup) (string, error) { return w.s.WrapGroup(w.ctx, as, ref, ng) }
	refused := func(code Code, msg string, ng NewGroup) {
		t.Helper()
		_, err := wrap(w.victor, ng)
		if e := wantCode(t, err, code); msg != "" && e.Message != msg {
			t.Fatalf("message %q\n want %q", e.Message, msg)
		}
	}
	// Agents give a reason; a group holds at least one step.
	_, err = wrap(w.pm, NewGroup{Title: "Fix", Steps: []string{"write"}})
	wantCode(t, err, CodeReasonRequired)
	refused(CodeInvalid, "", NewGroup{Title: "Fix"})
	// The steps sit together in one section: the step in the way is named.
	refused(CodeInvalid, "house/fix-login/write sits between the steps to wrap: a group's steps sit together, so wrap it too, or move it out of the run with koll step move",
		NewGroup{Title: "Fix", Steps: []string{"setup", "open-pr"}})
	refused(CodeInvalid, "house/fix-login/announce is in section work and house/fix-login/tidy in section later: a group's steps are in one section",
		NewGroup{Title: "Fix", Steps: []string{"announce", "tidy"}})
	refused(CodeInvalid, "house/fix-login/write is named twice", NewGroup{Title: "Fix", Steps: []string{"write", "write"}})
	refused(CodeNotFound, "", NewGroup{Title: "Fix", Steps: []string{"nope"}})
	refused(CodeConflict, "", NewGroup{Title: "Fix", Slug: "setup", Steps: []string{"write"}})

	// Named in any order, by slug or path: the steps keep their slugs and
	// their after links, and nothing is chained.
	sl, err := wrap(w.pm, NewGroup{Title: "Fix the form", Slug: "fix", Description: "The spec.",
		Steps: []string{"pr-merged", "house/fix-login/write", "open-pr"}, Reason: "one change, three handoffs"})
	w.must(err)
	if sl != "fix" {
		t.Fatalf("slug %s", sl)
	}
	got, groups := w.groupRows(ref)
	want := []string{"setup<", "write<setup[fix]", "open-pr<write[fix]", "pr-merged<open-pr[fix]", "announce<pr-merged", "tidy<"}
	if !slices.Equal(got, want) {
		t.Fatalf("plan:\n got %v\nwant %v", got, want)
	}
	if len(groups) != 1 || groups[0].Title != "Fix the form" || groups[0].Description != "The spec." {
		t.Fatalf("groups %+v", groups)
	}
	h := lastOf(w.history(ref), "group.added")
	if fmt.Sprint(h.data["steps"]) != "[house/fix-login/write house/fix-login/open-pr house/fix-login/pr-merged]" || h.reason != "one change, three handoffs" {
		t.Fatalf("group.added %v (%q)", h.data, h.reason)
	}
	if g := w.groupView(ref, "fix"); g.State != GroupNotReached || g.Progress.Total != 3 {
		t.Fatalf("group %+v", g)
	}
	// A step in the group is not wrapped again: groups do not nest. A group
	// named where a step is wanted is refused as everywhere.
	refused(CodeInvalid, "house/fix-login/write is in group house/fix-login/fix already, and groups do not nest",
		NewGroup{Title: "Again", Steps: []string{"setup", "write"}})
	refused(CodeNotFound, "", NewGroup{Title: "Again", Steps: []string{"fix"}})
	// A step put in front of a wrapped step joins the group and carries its
	// slug, as in a group a plan document made.
	added, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Write the tests", Owner: "pm", Before: "open-pr"})
	w.must(err)
	if added != "fix-write-the-tests" || w.row(w.stepIn(ref, added)).GroupID != groups[0].ID {
		t.Fatalf("added %s", added)
	}
	// A slug made from the title.
	sl, err = wrap(w.victor, NewGroup{Title: "Tidy up after", Steps: []string{"tidy"}})
	w.must(err)
	if sl != "tidy-up-after" {
		t.Fatalf("slug %s", sl)
	}
}

func TestGroups_WrapKeepsRoundsWithTheirGate(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, `
title: Fix login
sections:
  - title: Work
    steps:
      - slug: pr-merged
        title: PR merged
        kind: wait
        owner: victor
        within: 2d
        rework: [{ title: Address the review, owner: pm }]
      - { slug: announce, title: Announce it, owner: pm, after: [pr-merged] }
`))
	w.must(err)
	w.pushback(w.victor, w.stepIn(ref, "pr-merged"), PushbackSpec{Note: "changes requested"})
	wrap := func(steps ...string) error {
		_, err := w.s.WrapGroup(w.ctx, w.victor, ref, NewGroup{Title: "Fix", Slug: "fix", Steps: steps})
		return err
	}
	if e := wantCode(t, wrap("pr-merged"), CodeInvalid); e.Message != "house/fix-login/address-the-review is in a round of house/fix-login/pr-merged, which is wrapped: a round's steps are in their gate's group, so wrap both" {
		t.Fatalf("message %q", e.Message)
	}
	if e := wantCode(t, wrap("address-the-review"), CodeInvalid); e.Message != "house/fix-login/address-the-review is in a round of house/fix-login/pr-merged, which is not wrapped: a round's steps are in their gate's group, so wrap both" {
		t.Fatalf("message %q", e.Message)
	}
	w.must(wrap("address-the-review", "pr-merged"))
	got, _ := w.groupRows(ref)
	if want := []string{"address-the-review<[fix]", "pr-merged<address-the-review[fix]", "announce<pr-merged"}; !slices.Equal(got, want) {
		t.Fatalf("plan:\n got %v\nwant %v", got, want)
	}
}
