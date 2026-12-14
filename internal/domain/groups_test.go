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
		"sections[0].steps[0]: g is a group: a group takes slug, title, description, after and steps; put owner and kind on its steps",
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
