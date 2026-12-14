package api

import (
	"net/http"
	"slices"
	"testing"

	"github.com/boivie/koll/internal/api/types"
)

// Params go in with a step and come out with it, in order; an edit sets or
// removes one key; the watcher's own stream hears of the change; and
// waiting --mine gives a watcher what to watch in one call.
func TestParams(t *testing.T) {
	f := newFixture(t)
	victor := f.member("victor", "human")
	watch := f.member("gh-watch", "agent")
	f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "Work"}, http.StatusCreated)
	for _, m := range []string{"victor", "gh-watch"} {
		f.admin("PUT", "/api/v1/admin/boards/work/members/"+m, nil, http.StatusNoContent)
	}
	doc := `title: Fix the typo
sections:
  - slug: work
    title: Work
    steps:
      - slug: pr-merged
        title: PR merged
        kind: wait
        owner: gh-watch
        within: 3d
        params:
          pr_url: https://github.com/acme/app/pull/212
          want: merged
      - { slug: deploy, title: Deploy, owner: victor, after: [pr-merged] }
`
	if r := f.do("POST", "/api/v1/boards/work/tasks", req{token: victor, yaml: doc}); r.status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	base := "/api/v1/boards/work/tasks/fix-the-typo"
	want := []types.Param{{Key: "pr_url", Value: "https://github.com/acme/app/pull/212"}, {Key: "want", Value: "merged"}}
	r := f.do("GET", base+"/steps/pr-merged", req{token: watch})
	if s := decode[types.Step](t, r); !slices.Equal(s.Params, want) {
		t.Fatalf("step: %d %s", r.status, r.body)
	}
	r = f.do("GET", base+"/steps/deploy", req{token: watch})
	if s := decode[types.Step](t, r); s.Params == nil || len(s.Params) != 0 || len(s.After) != 1 || !slices.Equal(s.After[0].Params, want) {
		t.Fatalf("a step without params, after one with: %d %s", r.status, r.body)
	}
	r = f.do("GET", "/api/v1/me/waiting?mine=true", req{token: watch})
	if w := decode[types.Waiting](t, r); len(w.Items) != 1 || !slices.Equal(w.Items[0].Params, want) {
		t.Fatalf("waiting: %d %s", r.status, r.body)
	}

	s := f.openTokenStream(watch, "mine=true")
	if ev := s.next(); ev.name != "ready" {
		t.Fatalf("first event %+v, want ready", ev)
	}
	r = f.do("PATCH", base+"/steps/pr-merged", req{token: victor, body: types.UpdateStep{
		Params: []types.Param{{Key: "pr_url", Value: "https://github.com/acme/app/pull/219"}, {Key: "want", Value: ""}, {Key: "repo", Value: "acme/app"}}}})
	if st := decode[types.Step](t, r); r.status != http.StatusOK ||
		!slices.Equal(st.Params, []types.Param{{Key: "pr_url", Value: "https://github.com/acme/app/pull/219"}, {Key: "repo", Value: "acme/app"}}) {
		t.Fatalf("edit: %d %s", r.status, r.body)
	}
	ev := s.next()
	if es := ev.entries(t); len(es) != 1 || es[0]["kind"] != "step.edited" || es[0]["step"] != "work/fix-the-typo/pr-merged" {
		t.Fatalf("the watcher heard %+v", ev)
	}
	r = f.do("PATCH", base+"/steps/pr-merged", req{token: victor, body: types.UpdateStep{Params: []types.Param{{Key: "pr_url", Value: "219"}}}})
	if r.status != http.StatusBadRequest {
		t.Fatalf("a link that is not one: %d %s", r.status, r.body)
	}

	// A work step's wait step, with what to watch.
	r = f.do("POST", base+"/steps/deploy/wait", req{token: victor, body: types.WaitStep{WaitingOn: "CI green", Owner: "gh-watch", Until: "+1h",
		Params: []types.Param{{Key: "run_url", Value: "https://ci.example.com/runs/7"}}}})
	if r.status != http.StatusOK {
		t.Fatalf("wait: %d %s", r.status, r.body)
	}
	r = f.do("GET", base+"/steps/ci-green", req{token: watch})
	if st := decode[types.Step](t, r); !slices.Equal(st.Params, []types.Param{{Key: "run_url", Value: "https://ci.example.com/runs/7"}}) {
		t.Fatalf("wait step: %d %s", r.status, r.body)
	}
}
