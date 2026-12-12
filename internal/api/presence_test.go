package api

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/boivie/koll/internal/api/types"
)

func TestPresence_EndToEnd(t *testing.T) {
	f, victor, pm, _ := taskFixture(t)
	presence := func() map[string]types.MemberPresence {
		t.Helper()
		r := f.do("GET", "/api/v1/boards/house/presence", req{token: victor})
		if r.status != http.StatusOK {
			t.Fatalf("presence: %d %s", r.status, r.body)
		}
		out := map[string]types.MemberPresence{}
		for _, m := range decode[types.BoardPresence](t, r).Members {
			out[m.Handle] = m
		}
		return out
	}

	f.do("POST", "/api/v1/boards/house/tasks", req{token: pm, body: types.CreateTask{Title: "Paint"}})
	if p := presence()["pm"]; !p.Online || p.LastSeenAt == nil || len(p.Sessions) != 0 {
		t.Fatalf("pm after a request: %+v", p)
	}
	if p := presence()["victor"]; !p.Online {
		t.Fatalf("victor, reading presence, is not online: %+v", p)
	}

	// A session-only token is online in its session's task alone.
	f.member("dev", "agent")
	f.admin("PUT", "/api/v1/admin/boards/house/members/dev", nil, http.StatusNoContent)
	r := f.admin("POST", "/api/v1/admin/members/dev/tokens", types.CreateAPIToken{Label: "wt", Kind: "session"}, http.StatusCreated)
	only := decode[types.CreatedAPIToken](t, r).Token
	if p := presence()["dev"]; p.Online || p.LastSeenAt != nil {
		t.Fatalf("dev before any request: %+v", p)
	}
	r = f.do("POST", "/api/v1/boards/house/tasks/paint/sessions", req{token: only, body: types.Activate{Label: "wt-a"}})
	if r.status != http.StatusCreated {
		t.Fatalf("activate: %d %s", r.status, r.body)
	}
	in := strconv.FormatInt(decode[types.TaskSession](t, r).ID, 10)
	f.do("GET", "/api/v1/me/next", req{token: only, session: in})
	p := presence()["dev"]
	if p.Online || len(p.Sessions) != 1 || !p.Sessions[0].Online || p.Sessions[0].Task != "house/paint" || p.Sessions[0].Label != "wt-a" {
		t.Fatalf("dev in a session: %+v", p)
	}

	// A board the reader is not on is refused.
	if r := f.do("GET", "/api/v1/boards/nowhere/presence", req{token: victor}); r.status != http.StatusNotFound {
		t.Fatalf("another board: %d %s", r.status, r.body)
	}
}

func TestTaskPeople_EndToEnd(t *testing.T) {
	f, victor, pm, _ := taskFixture(t)
	doc := "title: Paint\nsections: [{slug: s, title: S, steps: [{slug: buy, title: Buy paint, owner: pm}, {title: Mix, owner: agent}]}]\n"
	if r := f.do("POST", "/api/v1/boards/house/tasks", req{token: victor, yaml: doc}); r.status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	r := f.do("GET", "/api/v1/boards/house/tasks/paint/people", req{token: pm})
	if r.status != http.StatusOK {
		t.Fatalf("people: %d %s", r.status, r.body)
	}
	ps := decode[types.TaskPeople](t, r).People
	if len(ps) != 2 || ps[0].Handle != "victor" || !ps[0].Driver || ps[0].Changes == 0 ||
		ps[1].Handle != "pm" || ps[1].OpenSteps != 1 || ps[1].Changes != 0 {
		t.Fatalf("people %+v", ps)
	}
}
