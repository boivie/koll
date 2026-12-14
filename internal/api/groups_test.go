package api

import (
	"net/http"
	"slices"
	"testing"

	"github.com/boivie/koll/internal/api/types"
)

// The API keeps steps flat, each naming its group, and lists the groups
// beside them on their section; a step in a group carries the group and
// the fields its other steps filled; a group is read and edited on its own.
func TestGroups(t *testing.T) {
	f := newFixture(t)
	victor := f.member("victor", "human")
	f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "Work"}, http.StatusCreated)
	f.admin("PUT", "/api/v1/admin/boards/work/members/victor", nil, http.StatusNoContent)
	doc := `title: Fix the typo
sections:
  - slug: work
    title: Work
    steps:
      - slug: fix
        title: Fix it
        description: The spec.
        steps:
          - { slug: implement, title: Implement it }
          - { slug: open-the-pr, title: Open the PR, fields: [{ key: pr_url }] }
          - { slug: pr-merged, title: PR merged, kind: wait, within: 2d }
      - { slug: deploy, title: Deploy, after: [fix] }
`
	if r := f.do("POST", "/api/v1/boards/work/tasks", req{token: victor, yaml: doc}); r.status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	base := "/api/v1/boards/work/tasks/fix-the-typo"
	path := "work/fix-the-typo/"
	for _, s := range []string{"fix-implement", "fix-open-the-pr"} {
		body := types.CompleteStep{}
		if s == "fix-open-the-pr" {
			body.Fields = map[string]string{"pr_url": "https://github.com/acme/app/pull/212"}
		}
		if r := f.do("POST", base+"/steps/"+s+"/complete", req{token: victor, body: body}); r.status != http.StatusOK {
			t.Fatalf("complete %s: %d %s", s, r.status, r.body)
		}
	}

	r := f.do("GET", base, req{token: victor})
	task := decode[types.Task](t, r)
	sec := task.Sections[0]
	var groups []string
	for _, s := range sec.Steps {
		groups = append(groups, s.Group)
	}
	if !slices.Equal(groups, []string{"fix", "fix", "fix", ""}) || len(sec.Groups) != 1 {
		t.Fatalf("task: %s", r.body)
	}
	g := sec.Groups[0]
	if g.Path != path+"fix" || g.State != "under_way" || g.Progress != (types.Progress{Done: 2, Total: 3}) ||
		!slices.Equal(g.Current, []string{path + "fix-pr-merged"}) || g.Description != "The spec." || g.Version != 1 {
		t.Fatalf("group: %+v", g)
	}

	r = f.do("GET", base+"/steps/fix-pr-merged", req{token: victor})
	st := decode[types.Step](t, r)
	if st.Group == nil || st.Group.Path != path+"fix" || len(st.GroupFields) != 1 ||
		st.GroupFields[0] != (types.GroupField{Step: path + "fix-open-the-pr", Key: "pr_url", Value: "https://github.com/acme/app/pull/212",
			FilledBy: "victor", FilledAt: st.GroupFields[0].FilledAt}) {
		t.Fatalf("step in a group: %s", r.body)
	}
	r = f.do("GET", base+"/steps/deploy", req{token: victor})
	if st := decode[types.Step](t, r); st.Group != nil || st.GroupFields == nil || len(st.GroupFields) != 0 {
		t.Fatalf("step in none: %s", r.body)
	}

	r = f.do("GET", base+"/groups/fix", req{token: victor})
	if d := decode[types.GroupDetail](t, r); d.Group.Slug != "fix" || len(d.Steps) != 3 || len(d.After) != 0 || d.Task != "work/fix-the-typo" {
		t.Fatalf("group detail: %s", r.body)
	}
	if r := f.do("GET", base+"/groups/deploy", req{token: victor}); r.status != http.StatusNotFound {
		t.Fatalf("a step is not a group: %d %s", r.status, r.body)
	}
	r = f.do("GET", "/api/v1/resolve?ref=fix-the-typo/fix", req{token: victor})
	if res := decode[types.Resolved](t, r); res.Kind != "group" || res.Path != path+"fix" {
		t.Fatalf("resolve: %s", r.body)
	}

	desc := "The new spec."
	if r := f.do("PATCH", base+"/groups/fix", req{token: victor, body: types.UpdateGroup{Description: &desc}}); r.status != http.StatusBadRequest {
		t.Fatalf("a description without a version: %d %s", r.status, r.body)
	}
	r = f.do("PATCH", base+"/groups/fix", req{token: victor, body: types.UpdateGroup{Version: 1, Description: &desc}})
	if d := decode[types.GroupDetail](t, r); r.status != http.StatusOK || d.Group.Description != desc || d.Group.Version != 2 {
		t.Fatalf("edit: %d %s", r.status, r.body)
	}
}

// POST /groups wraps a run of steps in a new group and answers it in full;
// a run with a step in the way is refused, naming it.
func TestGroups_Wrap(t *testing.T) {
	f := newFixture(t)
	victor := f.member("victor", "human")
	f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "Work"}, http.StatusCreated)
	f.admin("PUT", "/api/v1/admin/boards/work/members/victor", nil, http.StatusNoContent)
	doc := `title: Fix the typo
sections:
  - slug: work
    title: Work
    steps:
      - { slug: implement, title: Implement it }
      - { slug: open-the-pr, title: Open the PR, after: [implement] }
      - { slug: deploy, title: Deploy, after: [open-the-pr] }
`
	if r := f.do("POST", "/api/v1/boards/work/tasks", req{token: victor, yaml: doc}); r.status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	base := "/api/v1/boards/work/tasks/fix-the-typo"
	r := f.do("POST", base+"/groups", req{token: victor, body: types.CreateGroup{Title: "Fix it", Steps: []string{"implement", "deploy"}}})
	if r.status != http.StatusBadRequest {
		t.Fatalf("a step in the way: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/groups", req{token: victor, body: types.CreateGroup{Title: "Fix it", Slug: "fix", Description: "The spec.", Steps: []string{"implement", "open-the-pr"}}})
	if r.status != http.StatusCreated {
		t.Fatalf("wrap: %d %s", r.status, r.body)
	}
	d := decode[types.GroupDetail](t, r)
	var steps []string
	for _, s := range d.Steps {
		steps = append(steps, s.Slug)
	}
	if d.Group.Path != "work/fix-the-typo/fix" || d.Group.Description != "The spec." || !slices.Equal(steps, []string{"implement", "open-the-pr"}) {
		t.Fatalf("group: %s", r.body)
	}
}
