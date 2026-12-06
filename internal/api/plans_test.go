package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/boivie/koll/internal/api/types"
)

func TestPlans(t *testing.T) {
	f, victor, pm, _ := taskFixture(t)

	r := f.do("GET", SchemaPath, req{})
	if r.status != http.StatusOK || !strings.Contains(string(r.body), `"Koll plan document"`) {
		t.Fatalf("schema: %d %s", r.status, r.body)
	}

	doc := `
title: Paint the house
summary: Scoping.
sections:
  - slug: quotes
    title: Get quotes
    steps:
      - { slug: call, title: Call painters, owner: human }
      - { title: Pick one, after: [call] }
`
	r = f.do("POST", "/api/v1/boards/house/tasks", req{token: pm, yaml: doc})
	if r.status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	task := decode[types.Task](t, r)
	if task.Path != "house/paint-the-house" || task.Summary != "Scoping." || len(task.Sections) != 1 ||
		len(task.Sections[0].Steps) != 2 || task.Sections[0].Steps[1].After[0] != "house/paint-the-house/call" {
		t.Fatalf("task %+v", task)
	}

	// The old JSON body is a plan document too.
	r = f.do("POST", "/api/v1/boards/house/tasks", req{token: victor, body: types.CreateTask{Sentence: "Internet is down. Router blinks."}})
	if r.status != http.StatusCreated {
		t.Fatalf("starter: %d %s", r.status, r.body)
	}
	if task := decode[types.Task](t, r); task.Title != "Internet is down" || task.Sections[0].Steps[0].Owner != "agent" {
		t.Fatalf("starter %+v", task)
	}

	r = f.do("POST", "/api/v1/boards/house/tasks", req{token: victor, yaml: "title: 5\nsections: [{steps: [{}]}]\n"})
	if r.status != http.StatusBadRequest || r.errCode() != "invalid" {
		t.Fatalf("bad document: %d %s", r.status, r.body)
	}
	if e := decode[types.Error](t, r); e.Details == nil || len(e.Details.Errors) != 2 {
		t.Fatalf("errors %s", r.body)
	}

	apply := "sections: [{ slug: quotes, steps: [{ title: Sign contract, after: [pick-one] }] }]\n"
	r = f.do("POST", "/api/v1/boards/house/tasks/paint-the-house/plan", req{token: pm, yaml: apply})
	if r.status != http.StatusUnprocessableEntity || r.errCode() != "reason_required" {
		t.Fatalf("agent without reason: %d %s", r.status, r.body)
	}
	r = f.do("POST", "/api/v1/boards/house/tasks/paint-the-house/plan?reason=agreed", req{token: pm, yaml: apply})
	if r.status != http.StatusOK {
		t.Fatalf("apply: %d %s", r.status, r.body)
	}
	if task := decode[types.Task](t, r); len(task.Sections[0].Steps) != 3 {
		t.Fatalf("applied %+v", task)
	}
}
