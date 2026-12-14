package domain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// exportPlan has every key a plan document takes on a step, a group whose
// steps chain, one that opts out of the chain, links across a group's
// edge, and a timer.
const exportPlan = `
board: house
title: Rate limits for acme/app
slug: rate-limits
description: |
  Limit requests per key.
  Nothing is released without victor.
driver: victor
summary: The parser is under way.
decisions:
  limit: "100/min"
sections:
  - slug: work
    title: The change
    steps:
      - { slug: read, title: Read the issue, owner: pm, fields: [{ key: notes, label: What it asks, optional: true }] }
      - slug: parser
        title: The config parser reads limits
        description: |
          Model it on the timeout option. Gate: go test ./config green.
        after: [read]
        steps:
          - { slug: implement, title: Implement it, owner: pm, description: "Done when: one commit." }
          - { slug: open-the-pr, title: Polish and open the PR, owner: victor, fields: [{ key: pr_url }] }
          - slug: pr-merged
            title: PR merged
            kind: wait
            owner: victor
            within: 2d
            every: 1d
            params: { pr_url: "https://github.com/acme/app/pull/212", want: merged }
            rework: [{ title: Address the review, owner: pm, fields: [{ key: commit }] }]
      - slug: docs
        title: Document the limits
        steps:
          - { slug: draft, title: Draft the page, owner: pm, after: [parser-pr-merged] }
          - { slug: shots, title: Take screenshots, owner: victor, after: [] }
          - { slug: publish, title: Publish it, owner: victor, after: [draft, shots] }
  - slug: later
    title: Later
    steps:
      - { slug: cool-off, title: Let it run a week, kind: timer, for: 7d, after: [docs] }
      - { slug: announce, title: Announce it, owner: pm, after: [cool-off], due: "2027-03-01T09:00:00Z" }
  - slug: empty
    title: Nothing yet
    steps: []
`

// shape is a step as a plan document makes it: what export must keep.
func shape(st StepView) string {
	s := st.Step
	var fs []string
	for _, f := range st.Fields {
		fs = append(fs, fmt.Sprintf("%s/%s/%v", f.Key, f.Label, f.Required))
	}
	due := ""
	if s.Due != nil && s.Within == "" {
		due = s.Due.UTC().Format(time.RFC3339)
	}
	return fmt.Sprintf("%s %s %q kind=%s owner=%s after=%v group=%s within=%s every=%s due=%s fields=%v params=%v rework=%v desc=%q",
		st.Section, s.Slug, s.Title, kindOf(s), st.Owner, st.After, st.Group, s.Within, s.Every, due, fs, st.Params, st.Rework, s.Description)
}

func (w *world) shapes(ref TaskRef) []string {
	w.t.Helper()
	var out []string
	v := w.view(ref)
	for _, sec := range v.Sections {
		out = append(out, "section "+sec.Slug+" "+sec.Title)
		for _, g := range sec.Groups {
			out = append(out, fmt.Sprintf("group %s %q %q %v", g.Group.Slug, g.Group.Title, g.Group.Description, g.Steps))
		}
		for _, st := range sec.Steps {
			out = append(out, shape(st))
		}
	}
	return out
}

// An exported plan passes the schema and, given to task create -f, makes
// the same plan: groups, chains, links, rework and every key of a step,
// with the work a pushback added as ordinary steps.
func TestExportPlan_RoundTrip(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, exportPlan))
	w.must(err)
	// Some of it done, a field filled, and a no on the gate.
	w.finish(w.pm, w.stepIn(ref, "read"))
	w.finish(w.pm, w.stepIn(ref, "parser-implement"))
	w.must(w.s.ClaimStep(w.ctx, w.victor, w.stepIn(ref, "parser-open-the-pr")))
	w.must(w.s.CompleteStep(w.ctx, w.victor, w.stepIn(ref, "parser-open-the-pr"), map[string]string{"pr_url": "https://github.com/acme/app/pull/212"}))
	w.clock.Advance(time.Hour)
	w.pushback(w.victor, w.stepIn(ref, "parser-pr-merged"), PushbackSpec{Note: "changes requested"})

	doc, err := w.s.ExportPlan(w.ctx, w.pm, ref)
	w.must(err)
	for _, want := range []string{
		"# house/rate-limits, active, 3 of 10 steps done.",
		"# done by pm\n",
		"# done by victor\n          # pr_url: https://github.com/acme/app/pull/212\n",
		"# open, ready; round 2 of parser-pr-merged\n",
		"# group, under way, 2 of 4\n",
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("export has no %q:\n%s", want, doc)
		}
	}
	d, err := ParseDocument([]byte(strings.Replace(doc, "slug: rate-limits", "slug: rate-limits-copy", 1)))
	if err != nil {
		t.Fatalf("the export does not parse: %v\n%s", err, doc)
	}
	copyRef, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", d)
	if err != nil {
		t.Fatalf("task create -f: %v\n%s", err, doc)
	}
	got, want := w.shapes(copyRef), w.shapes(ref)
	if !slices.Equal(got, want) {
		t.Fatalf("the copy differs:\n got %s\nwant %s\n%s", strings.Join(got, "\n     "), strings.Join(want, "\n     "), doc)
	}
	cv, v := w.view(copyRef), w.view(ref)
	if cv.Task.Description != v.Task.Description || cv.Task.Summary != v.Task.Summary || cv.Driver != v.Driver ||
		len(cv.Decisions) != 1 || cv.Decisions[0].Value != "100/min" {
		t.Fatalf("brief: %+v %+v", cv.Task, cv.Decisions)
	}
	// Exporting the copy gives the same document, but for its slug and
	// where its steps stand.
	again, err := w.s.ExportPlan(w.ctx, w.pm, copyRef)
	w.must(err)
	if uncommented(again) != uncommented(strings.Replace(doc, "slug: rate-limits", "slug: rate-limits-copy", 1)) {
		t.Fatalf("export of the copy:\n%s\nfirst export:\n%s", again, doc)
	}
}

// uncommented leaves out a document's comment lines.
func uncommented(doc string) string {
	var out []string
	for _, l := range strings.Split(doc, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "#") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// A group wrapped around steps that do not carry its slug: made from the
// export, they do, and the links to them follow.
func TestExportPlan_WrappedGroup(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, flatPlan))
	w.must(err)
	_, err = w.s.WrapGroup(w.ctx, w.victor, ref, NewGroup{Title: "Fix", Slug: "fix", Steps: []string{"write", "open-pr", "pr-merged"}})
	w.must(err)
	doc, err := w.s.ExportPlan(w.ctx, w.victor, ref)
	w.must(err)
	if !strings.Contains(doc, "do not carry its slug") || !strings.Contains(doc, "after: [fix-pr-merged]") {
		t.Fatalf("export:\n%s", doc)
	}
	d, err := ParseDocument([]byte(strings.Replace(doc, "slug: fix-login\n", "slug: fix-login-copy\n", 1)))
	w.must(err)
	copyRef, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", d)
	if err != nil {
		t.Fatalf("task create -f: %v\n%s", err, doc)
	}
	got, _ := w.groupRows(copyRef)
	want := []string{"setup<", "fix-write<setup[fix]", "fix-open-pr<fix-write[fix]", "fix-pr-merged<fix-open-pr[fix]", "announce<fix-pr-merged", "tidy<"}
	if !slices.Equal(got, want) {
		t.Fatalf("copy:\n got %v\nwant %v\n%s", got, want, doc)
	}
}

// Export reads the task as any read does: only on the member's boards.
func TestExportPlan_OnlyOnYourBoards(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTaskFromDocument(w.ctx, w.victor, "house", parse(t, flatPlan))
	w.must(err)
	_, err = w.s.ExportPlan(w.ctx, w.outsider, ref)
	wantCode(t, err, CodeNotFound)
}
