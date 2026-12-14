package api

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/boivie/koll/internal/api/types"
)

func TestTaskSessions_EndToEnd(t *testing.T) {
	f, victor, pm, _ := taskFixture(t)
	f.do("POST", "/api/v1/boards/house/tasks", req{token: pm, body: types.CreateTask{Title: "Paint"}})
	r := f.admin("POST", "/api/v1/admin/members/pm/tokens", types.CreateAPIToken{Label: "wt", Kind: "session"}, http.StatusCreated)
	ct := decode[types.CreatedAPIToken](t, r)
	if ct.APIToken.Kind != "session" {
		t.Fatalf("token %+v", ct.APIToken)
	}
	only := ct.Token

	r = f.do("GET", "/api/v1/me/next", req{token: only})
	if r.status != http.StatusForbidden || r.errCode() != "no_session" {
		t.Fatalf("next without a session: %d %s", r.status, r.body)
	}
	r = f.do("POST", "/api/v1/boards/house/tasks/paint/sessions", req{token: only, body: types.Activate{Label: "wt-a"}})
	if r.status != http.StatusCreated {
		t.Fatalf("activate: %d %s", r.status, r.body)
	}
	a := decode[types.TaskSession](t, r)
	if a.Task != "house/paint" || a.Member != "pm" || a.Label != "wt-a" || a.EndedAt != nil {
		t.Fatalf("session %+v", a)
	}
	in := strconv.FormatInt(a.ID, 10)
	r = f.do("GET", "/api/v1/me", req{token: only, session: in})
	if me := decode[types.Me](t, r); me.TokenKind != "session" || me.Session == nil || me.Session.ID != a.ID {
		t.Fatalf("me: %s", r.body)
	}
	r = f.do("GET", "/api/v1/me/next", req{token: only, session: in})
	if q := decode[types.Queue](t, r); r.status != http.StatusOK || q.Session == nil || q.Session.Task != "house/paint" {
		t.Fatalf("next in the session: %d %s", r.status, r.body)
	}

	r = f.do("GET", "/api/v1/boards/house/tasks/paint/sessions", req{token: victor})
	list := decode[types.TaskSessions](t, r)
	if len(list.Sessions) != 1 || list.Sessions[0].ID != a.ID {
		t.Fatalf("sessions: %s", r.body)
	}
	r = f.do("POST", "/api/v1/task-sessions/"+in+"/end", req{token: victor})
	if v := decode[types.TaskSession](t, r); r.status != http.StatusOK || v.EndedReason != "ended" || v.EndedBy != "victor" {
		t.Fatalf("end: %d %s", r.status, r.body)
	}
	// Everything sent in it now fails, saying how it ended.
	r = f.do("GET", "/api/v1/me", req{token: only, session: in})
	if r.status != http.StatusConflict || r.errCode() != "session_ended" || !strings.Contains(string(r.body), "ended by victor") {
		t.Fatalf("me in an ended session: %d %s", r.status, r.body)
	}
	// Read by id outside it, it says so too.
	r = f.do("GET", "/api/v1/task-sessions/"+in, req{token: only})
	if v := decode[types.TaskSession](t, r); r.status != http.StatusOK || v.EndedReason != "ended" {
		t.Fatalf("get the ended session: %d %s", r.status, r.body)
	}
	// Activating again takes nothing over: the session had ended.
	r = f.do("POST", "/api/v1/boards/house/tasks/paint/sessions", req{token: only, body: types.Activate{Label: "wt-a"}})
	b := decode[types.Activated](t, r)
	if r.status != http.StatusCreated || b.TookOver != nil {
		t.Fatalf("activate again: %d %s", r.status, r.body)
	}
	r = f.do("POST", "/api/v1/boards/house/tasks/paint/sessions", req{token: only, body: types.Activate{Label: "wt-b"}})
	c := decode[types.Activated](t, r)
	if c.TookOver == nil || c.TookOver.ID != b.ID || c.TookOver.ReplacedBy != c.ID || c.TookOver.ReplacedByLabel != "wt-b" {
		t.Fatalf("take over: %s", r.body)
	}
	r = f.do("GET", "/api/v1/me", req{token: only, session: "x"})
	if r.status != http.StatusBadRequest || r.errCode() != "invalid" {
		t.Fatalf("a bad session header: %d %s", r.status, r.body)
	}
}

func TestTaskSessions_Mine(t *testing.T) {
	f, victor, pm, _ := taskFixture(t)
	for _, doc := range []string{
		"title: Paint\nsections: [{slug: s, title: S, steps: [{slug: buy, title: Buy paint, owner: pm}]}]\n",
		"title: Fence\nsections: [{slug: s, title: S, steps: [{slug: measure, title: Measure, owner: pm}]}]\n",
	} {
		if r := f.do("POST", "/api/v1/boards/house/tasks", req{token: victor, yaml: doc}); r.status != http.StatusCreated {
			t.Fatalf("create: %d %s", r.status, r.body)
		}
	}
	ids := map[string]string{}
	for _, task := range []string{"paint", "fence"} {
		r := f.do("POST", "/api/v1/boards/house/tasks/"+task+"/sessions", req{token: pm, body: types.Activate{Label: "wt-" + task}})
		ids[task] = strconv.FormatInt(decode[types.Activated](t, r).ID, 10)
	}
	if r := f.do("POST", "/api/v1/boards/house/tasks/paint/steps/buy/claim", req{token: pm, session: ids["paint"]}); r.status != http.StatusOK {
		t.Fatalf("claim: %d %s", r.status, r.body)
	}

	r := f.do("GET", "/api/v1/me/sessions", req{token: pm})
	list := decode[types.TaskSessions](t, r)
	if r.status != http.StatusOK || len(list.Sessions) != 2 {
		t.Fatalf("mine: %d %s", r.status, r.body)
	}
	paint, fence := list.Sessions[0], list.Sessions[1]
	if paint.Task != "house/paint" || len(paint.Running) != 1 || paint.Running[0] != "house/paint/buy" ||
		fence.Task != "house/fence" || len(fence.Running) != 0 {
		t.Fatalf("mine: %s", r.body)
	}
	// Someone else's are not listed, and an ended one drops out.
	if r := f.do("GET", "/api/v1/me/sessions", req{token: victor}); len(decode[types.TaskSessions](t, r).Sessions) != 0 {
		t.Fatalf("victor's: %s", r.body)
	}
	f.do("POST", "/api/v1/task-sessions/"+ids["fence"]+"/deactivate", req{token: pm})
	if r := f.do("GET", "/api/v1/me/sessions", req{token: pm}); len(decode[types.TaskSessions](t, r).Sessions) != 1 {
		t.Fatalf("after one ended: %s", r.body)
	}
}
