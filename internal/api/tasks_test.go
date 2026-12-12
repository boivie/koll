package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/version"
)

// taskFixture puts victor (a human) and pm (an agent) on the board house,
// and leaves eva on no board.
func taskFixture(t *testing.T) (f *fixture, victor, pm, eva string) {
	t.Helper()
	f = newFixture(t)
	victor, pm, eva = f.member("victor", "human"), f.member("pm", "agent"), f.member("eva", "human")
	f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "House"}, http.StatusCreated)
	f.admin("PUT", "/api/v1/admin/boards/house/members/victor", nil, http.StatusNoContent)
	f.admin("PUT", "/api/v1/admin/boards/house/members/pm", nil, http.StatusNoContent)
	return f, victor, pm, eva
}

func decode[T any](t *testing.T, r resp) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.body, &v); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
	return v
}

func TestTasks_EndToEnd(t *testing.T) {
	f, victor, pm, eva := taskFixture(t)
	r := f.do("POST", "/api/v1/boards/house/tasks", req{token: pm, body: types.CreateTask{Title: "Paint the house"}})
	if r.status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	task := decode[types.Task](t, r)
	if task.Path != "house/paint-the-house" || task.Driver != "pm" || len(task.Sections) != 1 {
		t.Fatalf("task %+v", task)
	}

	r = f.do("POST", "/api/v1/boards/house/tasks/paint-the-house/steps", req{token: pm, body: types.CreateStep{Title: "Call"}})
	if r.status != http.StatusUnprocessableEntity || r.errCode() != "reason_required" {
		t.Fatalf("agent step without reason: %d %s", r.status, r.body)
	}
	r = f.do("POST", "/api/v1/boards/house/tasks/paint-the-house/steps", req{token: victor, body: types.CreateStep{
		Title: "Call", Owner: "human", Fields: []types.FieldDef{{Key: "notes"}},
	}})
	if r.status != http.StatusCreated {
		t.Fatalf("add step: %d %s", r.status, r.body)
	}
	step := decode[types.Step](t, r)
	if step.Path != "house/paint-the-house/call" || !step.Ready || step.Owner != "human" || len(step.Fields) != 1 {
		t.Fatalf("step %+v", step)
	}

	title := "Paint it red"
	f.do("PATCH", "/api/v1/boards/house/tasks/paint-the-house", req{token: victor, body: types.UpdateTask{Version: 1, Title: &title}})
	other := "Paint it blue"
	r = f.do("PATCH", "/api/v1/boards/house/tasks/paint-the-house", req{token: pm, body: types.UpdateTask{Version: 1, Title: &other}})
	e := decode[types.Error](t, r)
	if r.status != http.StatusConflict || e.Code != "conflict" || e.Details == nil || e.Details.CurrentVersion != 2 {
		t.Fatalf("stale edit: %d %s", r.status, r.body)
	}

	r = f.do("PUT", "/api/v1/boards/house/tasks/paint-the-house/decisions/colour", req{token: victor, body: types.SetDecision{Value: "red"}})
	if r.status != http.StatusOK || len(decode[types.Task](t, r).Decisions) != 1 {
		t.Fatalf("decision: %d %s", r.status, r.body)
	}
	r = f.do("DELETE", "/api/v1/boards/house/tasks/paint-the-house/decisions/colour?reason=wrong", req{token: pm})
	if r.status != http.StatusOK || len(decode[types.Task](t, r).Decisions) != 0 {
		t.Fatalf("unset decision: %d %s", r.status, r.body)
	}

	r = f.do("POST", "/api/v1/boards/house/tasks/paint-the-house/sections", req{token: victor, body: types.CreateSection{Title: "Later"}})
	if r.status != http.StatusCreated || decode[types.Section](t, r).Path != "house/paint-the-house/later" {
		t.Fatalf("add section: %d %s", r.status, r.body)
	}
	r = f.do("DELETE", "/api/v1/boards/house/tasks/paint-the-house/sections/steps?move_steps_to=later", req{token: victor})
	if r.status != http.StatusOK || len(decode[types.Task](t, r).Sections) != 1 {
		t.Fatalf("delete section: %d %s", r.status, r.body)
	}

	r = f.do("POST", "/api/v1/boards/house/tasks/paint-the-house/state", req{token: pm, body: types.SetTaskState{State: "on_hold"}})
	if r.status != http.StatusOK || decode[types.Task](t, r).State != "on_hold" {
		t.Fatalf("hold: %d %s", r.status, r.body)
	}
	r = f.do("GET", "/api/v1/boards/house/tasks/paint-the-house/steps/call", req{token: pm})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.Ready || s.Section != "later" {
		t.Fatalf("step on a held task: %d %s", r.status, r.body)
	}

	r = f.do("GET", "/api/v1/resolve?ref=paint-the-house/call&kind=step", req{token: pm})
	if res := decode[types.Resolved](t, r); r.status != http.StatusOK || res.Path != "house/paint-the-house/call" {
		t.Fatalf("resolve: %d %s", r.status, r.body)
	}

	// Someone not on the board learns nothing, even that the task exists.
	for _, p := range []string{"/api/v1/boards/house/tasks/paint-the-house", "/api/v1/boards/house/tasks/paint-the-house/steps/call"} {
		if r := f.do("GET", p, req{token: eva}); r.status != http.StatusNotFound {
			t.Errorf("GET %s as a non-member: %d %s", p, r.status, r.body)
		}
	}
	if r := f.do("POST", "/api/v1/boards/house/tasks", req{token: eva, body: types.CreateTask{Title: "x"}}); r.status != http.StatusNotFound {
		t.Errorf("create as a non-member: %d", r.status)
	}
}

func TestStepLifecycle_EndToEnd(t *testing.T) {
	f, victor, pm, _ := taskFixture(t)
	base := "/api/v1/boards/house/tasks/paint"
	r := f.do("POST", "/api/v1/boards/house/tasks", req{token: victor, body: types.CreateTask{Title: "Paint", Driver: "pm"}})
	if task := decode[types.Task](t, r); !task.Unattended || len(task.Attention) != 1 || task.Attention[0].Member != "pm" ||
		task.Attention[0].Reason != "unattended" {
		t.Fatalf("new task: %d %s", r.status, r.body)
	}
	f.do("POST", base+"/steps", req{token: victor, body: types.CreateStep{Title: "Call", Fields: []types.FieldDef{{Key: "notes"}}}})

	r = f.do("POST", base+"/steps/call/claim", req{token: pm})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.State != "running" || s.ClaimedBy != "pm" {
		t.Fatalf("claim: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/call/claim", req{token: victor})
	if e := decode[types.Error](t, r); r.status != http.StatusConflict || e.Code != "claimed" || e.Details == nil || e.Details.Claimant != "pm" {
		t.Fatalf("second claim: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/call/complete", req{token: pm, body: types.CompleteStep{}})
	if e := decode[types.Error](t, r); r.status != http.StatusUnprocessableEntity || e.Code != "missing_fields" ||
		e.Details == nil || len(e.Details.MissingFields) != 1 || e.Details.MissingFields[0] != "notes" {
		t.Fatalf("complete without fields: %d %s", r.status, r.body)
	}
	r = f.do("PUT", base+"/steps/call/fields/notes", req{token: pm, body: types.SetField{Value: "called"}})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.Version != 2 || *s.Fields[0].Value != "called" {
		t.Fatalf("set field: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/call/complete", req{token: pm, body: types.CompleteStep{}})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.State != "done" {
		t.Fatalf("complete: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/call/reopen", req{token: pm, body: types.ReopenStep{}})
	if r.status != http.StatusForbidden || r.errCode() != "forbidden_for_agents" {
		t.Fatalf("agent reopen: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/call/reopen", req{token: victor, body: types.ReopenStep{}})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.State != "open" {
		t.Fatalf("reopen: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/call/drop", req{token: victor, body: types.DropStep{}})
	if r.status != http.StatusUnprocessableEntity || r.errCode() != "reason_required" {
		t.Fatalf("drop without reason: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/call/drop", req{token: victor, body: types.DropStep{Reason: "done by email"}})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.State != "dropped" || s.DropReason != "done by email" {
		t.Fatalf("drop: %d %s", r.status, r.body)
	}
	r = f.do("PUT", base+"/driver", req{token: pm, body: types.SetDriver{Driver: "victor", Reason: "a human decides"}})
	if task := decode[types.Task](t, r); r.status != http.StatusOK || task.Driver != "victor" || len(task.Attention) != 2 {
		t.Fatalf("driver: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/ack", req{token: victor})
	if task := decode[types.Task](t, r); r.status != http.StatusOK || len(task.Attention) != 0 || !task.Unattended {
		t.Fatalf("ack: %d %s", r.status, r.body)
	}
}

func TestClientVersion(t *testing.T) {
	f := newFixture(t)
	get := func(path, client string) resp {
		t.Helper()
		r, err := http.NewRequest("GET", f.srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", "Bearer "+f.adminToken)
		if client != "" {
			r.Header.Set(types.ClientVersionHeader, client)
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close() //nolint:errcheck
		var e types.Error
		_ = json.NewDecoder(res.Body).Decode(&e)
		return resp{status: res.StatusCode, body: []byte(e.Code)}
	}
	if r := get("/api/v1/me", "0.0.0"); r.status != http.StatusBadRequest || string(r.body) != "client_too_old" {
		t.Fatalf("old client: %d %s", r.status, r.body)
	}
	for _, ok := range []string{"", "dev", version.MinClientVersion, "v" + version.MinClientVersion, "99.0.0"} {
		if r := get("/api/v1/me", ok); r.status != http.StatusOK {
			t.Errorf("client %q: %d %s", ok, r.status, r.body)
		}
	}
	// An old client can still read what version the server wants.
	if r := get("/api/v1/version", "0.0.0"); r.status != http.StatusOK {
		t.Fatalf("version for an old client: %d", r.status)
	}
}

func TestSemver(t *testing.T) {
	if _, ok := parseSemver(version.MinClientVersion); !ok {
		t.Fatalf("MinClientVersion %q is not a version", version.MinClientVersion)
	}
	for _, c := range []struct {
		a, b string
		less bool
	}{
		{"0.0.1", "0.0.2", true}, {"v1.2.3", "1.2.3", false}, {"1.9.0", "1.10.0", true},
		{"2.0.0", "1.99.99", false}, {"1.2.3-rc1", "1.2.3", false},
	} {
		a, okA := parseSemver(c.a)
		b, okB := parseSemver(c.b)
		if !okA || !okB || a.less(b) != c.less {
			t.Errorf("%s < %s: got %v, want %v", c.a, c.b, a.less(b), c.less)
		}
	}
	for _, bad := range []string{"dev", "", "1.2", "1.x.3"} {
		if _, ok := parseSemver(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestWaitsAndComments(t *testing.T) {
	f, victor, pm, eva := taskFixture(t)
	f.do("POST", "/api/v1/boards/house/tasks", req{token: pm, body: types.CreateTask{Title: "Paint"}})
	base := "/api/v1/boards/house/tasks/paint"
	r := f.do("POST", base+"/steps", req{token: victor, body: types.CreateStep{Title: "Call"}})
	if r.status != http.StatusCreated || decode[types.Step](t, r).Kind != "work" {
		t.Fatalf("step: %d %s", r.status, r.body)
	}
	// koll wait on a work step answers the wait step it added.
	r = f.do("POST", base+"/steps/call/wait", req{token: victor, body: types.WaitStep{WaitingOn: "Line free", Until: "+1d", Due: "+2d"}})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.Path != "house/paint/line-free" || s.Kind != "wait" ||
		s.Wait == nil || s.Due == nil || s.Owner != "victor" {
		t.Fatalf("wait: %d %s", r.status, r.body)
	}
	// On the wait step it is not yet, and resume is look now.
	r = f.do("POST", base+"/steps/line-free/wait", req{token: pm, body: types.WaitStep{Until: "+1h", Note: "busy"}})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.Path != "house/paint/line-free" || s.Wait.Note != "busy" || len(s.PastWaits) != 1 {
		t.Fatalf("not yet: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/line-free/resume", req{token: pm})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.State != "open" || len(s.PastWaits) != 2 {
		t.Fatalf("resume: %d %s", r.status, r.body)
	}
	r = f.do("GET", "/api/v1/me/waiting?mine=true", req{token: victor})
	// Its look has come: still in flight, due a look.
	if w := decode[types.Waiting](t, r); r.status != http.StatusOK || len(w.Items) != 1 || !w.Items[0].LookDue ||
		w.Items[0].StartedAt == nil || w.Items[0].Until != nil {
		t.Fatalf("waiting: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/call/ask", req{token: pm, body: types.AskStep{To: []string{"victor"}, Prompt: "Number?"}})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.Wait == nil || s.Wait.Prompt != "Number?" {
		t.Fatalf("ask: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/call/answer", req{token: eva, body: types.AnswerStep{Answer: "x"}})
	if r.status != http.StatusNotFound {
		t.Fatalf("answer by a non-member: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/call/answer", req{token: victor, body: types.AnswerStep{Answer: "555"}})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.State != "open" || *s.PastWaits[0].Answer != "555" {
		t.Fatalf("answer: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/call/wait", req{token: pm, body: types.WaitStep{WaitingOn: "callback"}})
	if r.status != http.StatusUnprocessableEntity && r.status != http.StatusBadRequest {
		t.Fatalf("wait without until: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/comments", req{token: victor, body: types.CreateComment{Body: "@pm call now", Step: "call"}})
	if c := decode[types.Comment](t, r); r.status != http.StatusCreated || c.Step != "house/paint/call" || len(c.Mentioned) != 1 {
		t.Fatalf("comment: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/attention", req{token: pm, body: types.AddAttention{Member: "victor"}})
	if tk := decode[types.Task](t, r); r.status != http.StatusOK || len(tk.Comments) != 1 || len(tk.Attention) != 1 || tk.Attention[0].Member != "victor" {
		t.Fatalf("attention: %d %s", r.status, r.body)
	}
}

func TestTaskTime(t *testing.T) {
	f, victor, _, eva := taskFixture(t)
	f.do("POST", "/api/v1/boards/house/tasks", req{token: victor, body: types.CreateTask{Title: "Paint"}})
	f.do("POST", "/api/v1/boards/house/tasks/paint/steps", req{token: victor, body: types.CreateStep{Title: "Call", Owner: "victor"}})
	r := f.do("GET", "/api/v1/boards/house/tasks/paint/time", req{token: victor})
	tt := decode[types.TaskTime](t, r)
	if r.status != http.StatusOK || tt.Task != "house/paint" || tt.Ended || len(tt.Segments) == 0 ||
		len(tt.Queued) != 1 || tt.Queued[0].Path != "house/paint/call" {
		t.Fatalf("time: %d %s", r.status, r.body)
	}
	last := tt.Segments[len(tt.Segments)-1]
	if last.Kind != "queue" || len(last.Steps) != 1 || last.Steps[0].Title != "Call" {
		t.Fatalf("last segment %+v", last)
	}
	if r := f.do("GET", "/api/v1/boards/house/tasks/paint/time", req{token: eva}); r.status != http.StatusNotFound {
		t.Fatalf("outsider: %d %s", r.status, r.body)
	}
}

// A step takes prepared rework, a step goes in front of another with
// before, and a drop names what the plan goes on by instead.
func TestSteps_ReworkBeforeAndInstead(t *testing.T) {
	f, victor, _, _ := taskFixture(t)
	base := "/api/v1/boards/house/tasks/fence"
	f.do("POST", "/api/v1/boards/house/tasks", req{token: victor, body: types.CreateTask{Title: "Fence"}})
	r := f.do("POST", base+"/steps", req{token: victor, body: types.CreateStep{Title: "Paint delivered", Kind: "wait", Within: "2d",
		Rework: []types.ReworkStep{{Title: "Find another store", Owner: "victor"}}}})
	if s := decode[types.Step](t, r); r.status != http.StatusCreated || len(s.Rework) != 1 || s.Rework[0].Title != "Find another store" {
		t.Fatalf("add with rework: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps", req{token: victor, body: map[string]any{"title": "X",
		"rework": []any{map[string]any{"title": "A", "after": []string{"paint-delivered"}}}}})
	if r.status != http.StatusUnprocessableEntity {
		t.Fatalf("rework with after: %d %s", r.status, r.body)
	}
	f.do("POST", base+"/steps", req{token: victor, body: types.CreateStep{Title: "Paint the fence", After: []string{"paint-delivered"}}})
	r = f.do("POST", base+"/steps", req{token: victor, body: types.CreateStep{Title: "Order paint", Before: "paint-delivered"}})
	if s := decode[types.Step](t, r); r.status != http.StatusCreated || s.Section != "steps" {
		t.Fatalf("add before: %d %s", r.status, r.body)
	}
	r = f.do("GET", base+"/steps/paint-delivered", req{token: victor})
	if s := decode[types.Step](t, r); len(s.After) != 1 || s.After[0].Path != "house/fence/order-paint" {
		t.Fatalf("gate: %d %s", r.status, r.body)
	}
	none := []types.ReworkStep{}
	r = f.do("PATCH", base+"/steps/paint-delivered", req{token: victor, body: types.UpdateStep{Rework: &none}})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || s.Rework != nil {
		t.Fatalf("remove rework: %d %s", r.status, r.body)
	}
	f.do("POST", base+"/steps", req{token: victor, body: types.CreateStep{Title: "Fetch at the hardware store"}})
	r = f.do("POST", base+"/steps/paint-delivered/drop", req{token: victor, body: types.DropStep{Reason: "out of stock", Instead: []string{"fetch-at-the-hardware-store"}}})
	if s := decode[types.Step](t, r); r.status != http.StatusOK || len(s.Instead) != 1 || s.Instead[0] != "house/fence/fetch-at-the-hardware-store" {
		t.Fatalf("drop instead: %d %s", r.status, r.body)
	}
	r = f.do("GET", base+"/steps/paint-the-fence", req{token: victor})
	if s := decode[types.Step](t, r); len(s.After) != 1 || s.After[0].Path != "house/fence/fetch-at-the-hardware-store" {
		t.Fatalf("moved: %d %s", r.status, r.body)
	}
}

func TestPushback(t *testing.T) {
	f, victor, pm, _ := taskFixture(t)
	base := "/api/v1/boards/house/tasks/review"
	f.do("POST", "/api/v1/boards/house/tasks", req{token: victor, body: types.CreateTask{Title: "Review"}})
	f.do("POST", base+"/steps", req{token: victor, body: types.CreateStep{Title: "Review the draft", Owner: "victor",
		Rework: []types.ReworkStep{{Title: "Revise the draft", Owner: "pm"}}}})
	f.do("POST", base+"/steps/review-the-draft/claim", req{token: victor})

	r := f.do("POST", base+"/steps/review-the-draft/pushback", req{token: pm, body: types.PushbackStep{Note: "too long"}})
	if r.status != http.StatusConflict || r.errCode() != "claimed" || !strings.Contains(string(r.body), `"claimant":"victor"`) {
		t.Fatalf("an agent on a gate victor holds: %d %s", r.status, r.body)
	}
	bad := []types.ReworkStep{{Title: "Revise", Owner: "nobody-here"}}
	r = f.do("POST", base+"/steps/review-the-draft/pushback", req{token: victor, body: types.PushbackStep{Note: "too long", Rework: &bad}})
	if r.status/100 != 4 || !strings.Contains(string(r.body), "rework[0]:") {
		t.Fatalf("a bad override: %d %s", r.status, r.body)
	}
	mine := []types.ReworkStep{{Title: "Cut it to a page", Owner: "pm"}, {Title: "Check the facts", Owner: "victor"}}
	r = f.do("POST", base+"/steps/review-the-draft/pushback", req{token: victor, body: types.PushbackStep{Note: "too long", Key: "k1", Rework: &mine}})
	res := decode[types.PushbackResult](t, r)
	if r.status != http.StatusOK || res.Number != 1 || res.Round != 2 || res.Held || res.Driver != "victor" ||
		len(res.Steps) != 2 || res.Steps[0] != "house/review/cut-it-to-a-page" {
		t.Fatalf("pushback: %d %s", r.status, r.body)
	}
	r = f.do("POST", base+"/steps/review-the-draft/pushback", req{token: victor, body: types.PushbackStep{Note: "again", Key: "k1"}})
	if again := decode[types.PushbackResult](t, r); r.status != http.StatusOK || !again.Repeated || again.Number != 1 || len(again.Steps) != 2 {
		t.Fatalf("same key: %d %s", r.status, r.body)
	}

	task := decode[types.Task](t, f.do("GET", base, req{token: victor}))
	if len(task.Turns) != 1 || task.Turns[0].Before != "house/review/cut-it-to-a-page" || task.Turns[0].Note != "too long" {
		t.Fatalf("turns %+v", task.Turns)
	}
	steps := task.Sections[0].Steps
	if s := steps[0]; s.Round == nil || s.Round.Gate != "house/review/review-the-draft" || s.Round.Number != 2 || s.PushedBack == nil || s.PushedBack.By != "victor" {
		t.Fatalf("round step %+v", s)
	}
	if g := steps[2]; len(g.Pushbacks) != 1 || g.Pushbacks[0].Key != "k1" || len(g.Rework) != 1 || g.Held {
		t.Fatalf("gate %+v", g)
	}

	// An empty list holds the gate.
	f.do("POST", base+"/steps", req{token: victor, body: types.CreateStep{Title: "Approved", Kind: "wait", Within: "1d"}})
	none := []types.ReworkStep{}
	r = f.do("POST", base+"/steps/approved/pushback", req{token: victor, body: types.PushbackStep{Note: "no", Rework: &none}})
	if res := decode[types.PushbackResult](t, r); r.status != http.StatusOK || !res.Held || len(res.Steps) != 0 {
		t.Fatalf("hold: %d %s", r.status, r.body)
	}
	r = f.do("GET", base+"/steps/approved", req{token: victor})
	if s := decode[types.Step](t, r); !s.Held || s.Ready || len(s.Pushbacks) != 1 {
		t.Fatalf("held gate: %d %s", r.status, r.body)
	}
}
