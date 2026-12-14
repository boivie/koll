package api

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/boivie/koll/internal/api/types"
)

// sseEvent is one server-sent event as a test reads it.
type sseEvent struct {
	name string
	id   int64
	data string
}

// entries decodes a "changes" event's entries.
func (e sseEvent) entries(t *testing.T) []map[string]any {
	t.Helper()
	var m struct {
		Entries []map[string]any `json:"entries"`
	}
	if err := json.Unmarshal([]byte(e.data), &m); err != nil {
		t.Fatalf("decode %q: %v", e.data, err)
	}
	return m.Entries
}

type stream struct {
	t      *testing.T
	events chan sseEvent
	cancel context.CancelFunc
	resp   *http.Response
}

// openStream opens the live stream, as a browser would with a session
// cookie, resuming after lastID when it is not empty.
func (f *fixture) openStream(cookie, lastID string) *stream {
	f.t.Helper()
	return f.openLive("", func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: SessionCookie, Value: cookie})
		if lastID != "" {
			r.Header.Set("Last-Event-ID", lastID)
		}
	})
}

// openTokenStream opens the live stream as an agent or a script would, with
// a token and query, such as "mine=true".
func (f *fixture) openTokenStream(token, query string) *stream {
	f.t.Helper()
	return f.openLive(query, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) })
}

func (f *fixture) openLive(query string, auth func(*http.Request)) *stream {
	f.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	u := f.srv.URL + LivePath
	if query != "" {
		u += "?" + query
	}
	r, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	auth(r)
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		cancel()
		f.t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		cancel()
		f.t.Fatalf("live: status %d, %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	s := &stream{t: f.t, events: make(chan sseEvent, 16), cancel: cancel, resp: res}
	go func() {
		defer close(s.events)
		sc := bufio.NewScanner(res.Body)
		var ev sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if ev.name != "" {
					s.events <- ev
				}
				ev = sseEvent{}
			case strings.HasPrefix(line, "event: "):
				ev.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "id: "):
				ev.id, _ = strconv.ParseInt(strings.TrimPrefix(line, "id: "), 10, 64)
			case strings.HasPrefix(line, "data: "):
				ev.data = strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	f.t.Cleanup(s.close)
	return s
}

func (s *stream) close() {
	s.cancel()
	_ = s.resp.Body.Close()
}

func (s *stream) next() sseEvent {
	s.t.Helper()
	select {
	case ev, ok := <-s.events:
		if !ok {
			s.t.Fatal("the stream ended")
		}
		return ev
	case <-time.After(5 * time.Second):
		s.t.Fatal("no event within 5s")
	}
	return sseEvent{}
}

// quiet fails if an event arrives within a short while.
func (s *stream) quiet() {
	s.t.Helper()
	select {
	case ev, ok := <-s.events:
		if ok {
			s.t.Fatalf("unexpected event %+v", ev)
		}
	case <-time.After(200 * time.Millisecond):
	}
}

func TestLive_StreamsChangesOnTheMembersBoards(t *testing.T) {
	f := newFixture(t)
	pm := f.member("pm", "agent")
	f.member("victor", "human")
	for _, b := range []string{"House", "Car"} {
		f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: b}, http.StatusCreated)
		f.admin("PUT", "/api/v1/admin/boards/"+strings.ToLower(b)+"/members/pm", nil, http.StatusNoContent)
	}
	f.admin("PUT", "/api/v1/admin/boards/house/members/victor", nil, http.StatusNoContent)
	victor := signIn(t, f, "victor")

	s := f.openStream(victor, "")
	ready := s.next()
	if ready.name != "ready" {
		t.Fatalf("first event %+v, want ready", ready)
	}

	// One message per commit, naming every entry of it.
	r := f.do("POST", "/api/v1/boards/house/tasks", req{token: pm, body: types.CreateTask{Title: "Paint the house"}})
	if r.status != http.StatusCreated {
		t.Fatalf("create task: %d %s", r.status, r.body)
	}
	ev := s.next()
	es := ev.entries(t)
	if ev.name != "changes" || len(es) == 0 || ev.id != int64(es[len(es)-1]["id"].(float64)) {
		t.Fatalf("got %+v", ev)
	}
	for _, e := range es {
		if e["board"] != "house" || e["task"] != "house/paint-the-house" {
			t.Fatalf("entry %v", e)
		}
	}
	afterCreate := ev.id

	// A board victor is not on is never mentioned.
	f.do("POST", "/api/v1/boards/car/tasks", req{token: pm, body: types.CreateTask{Title: "Renew insurance"}})
	s.quiet()

	// Taking victor off the board takes effect on the open stream.
	f.admin("DELETE", "/api/v1/admin/boards/house/members/victor", nil, http.StatusNoContent)
	f.do("POST", "/api/v1/boards/house/tasks", req{token: pm, body: types.CreateTask{Title: "Clean gutters"}})
	s.quiet()
	f.admin("PUT", "/api/v1/admin/boards/house/members/victor", nil, http.StatusNoContent)
	s.close()

	// While disconnected: two commits on house. Reconnecting with the last
	// id seen replays them as one message, including the one made while
	// victor was off the board, since he can read it now.
	f.do("POST", "/api/v1/boards/house/tasks", req{token: pm, body: types.CreateTask{Title: "Fix the fence"}})
	s2 := f.openStream(victor, strconv.FormatInt(afterCreate, 10))
	ev = s2.next()
	tasks := map[string]bool{}
	for _, e := range ev.entries(t) {
		tasks[e["task"].(string)] = true
	}
	if ev.name != "changes" || len(tasks) != 2 || !tasks["house/clean-gutters"] || !tasks["house/fix-the-fence"] {
		t.Fatalf("replay %+v", ev)
	}

	// The replayed id is where the stream goes on from.
	f.do("POST", "/api/v1/boards/house/tasks", req{token: pm, body: types.CreateTask{Title: "Mow"}})
	next := s2.next()
	if next.entries(t)[0]["task"] != "house/mow" || next.id <= ev.id {
		t.Fatalf("after replay %+v", next)
	}
}

func TestLive_SignedOutRefusedAndLargeGapResets(t *testing.T) {
	f := newFixture(t)
	if r := f.do("GET", LivePath, req{}); r.status != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", r.status)
	}
	pm := f.member("pm", "agent")
	f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "House"}, http.StatusCreated)
	f.admin("PUT", "/api/v1/admin/boards/house/members/pm", nil, http.StatusNoContent)
	f.admin("PUT", "/api/v1/admin/boards/house/members/admin", nil, http.StatusNoContent)
	admin := signIn(t, f, "admin")
	f.do("POST", "/api/v1/boards/house/tasks", req{token: pm, body: types.CreateTask{Title: "Paint"}})

	// An id from another database (past the newest entry) cannot be
	// replayed from: the client is told to refetch everything.
	s := f.openStream(admin, "999999")
	if ev := s.next(); ev.name != "reset" {
		t.Fatalf("got %+v, want reset", ev)
	}
}

// A watcher's own stream (?mine=true) hears of what concerns it, its wait
// steps given away or dropped included, and of nothing else; every entry
// says who made it and whom it concerns.
func TestLive_MineSendsOnlyWhatConcernsTheMember(t *testing.T) {
	f := newFixture(t)
	victor := f.member("victor", "human")
	watch := f.member("gh-watch", "agent")
	f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "Work"}, http.StatusCreated)
	for _, m := range []string{"victor", "gh-watch"} {
		f.admin("PUT", "/api/v1/admin/boards/work/members/"+m, nil, http.StatusNoContent)
	}
	if r := f.do("GET", LivePath+"?mine=maybe", req{token: watch}); r.status != http.StatusBadRequest {
		t.Fatalf("mine=maybe: %d %s", r.status, r.body)
	}

	s := f.openTokenStream(watch, "mine=true")
	if ev := s.next(); ev.name != "ready" {
		t.Fatalf("first event %+v, want ready", ev)
	}
	doc := `title: Fix the typo
sections:
  - slug: work
    title: Work
    steps:
      - { slug: open-pr, title: Open the PR, owner: victor }
      - { slug: pr-merged, title: PR merged, kind: wait, owner: gh-watch, after: [open-pr], within: 3d }
      - { slug: deploy, title: Deploy, kind: wait, owner: gh-watch, after: [pr-merged], within: 3d }
`
	if r := f.do("POST", "/api/v1/boards/work/tasks", req{token: victor, yaml: doc}); r.status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	// open-pr is victor's turn; nothing of gh-watch's changed but that its
	// steps were added, which name it as their owner.
	ev := s.next()
	for _, e := range ev.entries(t) {
		if e["actor"] != "victor" || !slices.Contains(e["members"].([]any), any("gh-watch")) {
			t.Fatalf("entry %v", e)
		}
	}

	step := "/api/v1/boards/work/tasks/fix-the-typo/steps/"
	if r := f.do("POST", step+"open-pr/complete", req{token: victor, body: types.CompleteStep{}}); r.status != http.StatusOK {
		t.Fatalf("complete: %d %s", r.status, r.body)
	}
	ev = s.next()
	kinds := map[string]bool{}
	for _, e := range ev.entries(t) {
		kinds[e["kind"].(string)] = true
		if e["kind"] == "step.completed" {
			t.Fatalf("victor's own step reached gh-watch: %v", e)
		}
	}
	if !kinds["step.wait_started"] {
		t.Fatalf("pr-merged's wait did not reach gh-watch: %+v", ev)
	}

	// A task of victor's alone is not sent.
	mow := "title: Mow\nsections: [{slug: s, title: S, steps: [{title: Mow, owner: victor}]}]\n"
	if r := f.do("POST", "/api/v1/boards/work/tasks", req{token: victor, yaml: mow}); r.status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	s.quiet()

	// Given away, and dropped: both reach the owner they leave.
	owner := "victor"
	if r := f.do("PATCH", step+"deploy", req{token: victor, body: types.UpdateStep{Owner: &owner, Reason: "I deploy by hand"}}); r.status != http.StatusOK {
		t.Fatalf("edit: %d %s", r.status, r.body)
	}
	if e := s.next().entries(t); e[0]["kind"] != "step.edited" {
		t.Fatalf("given away: %v", e)
	}
	if r := f.do("POST", step+"pr-merged/drop", req{token: victor, body: types.DropStep{Reason: "merged by hand"}}); r.status != http.StatusOK {
		t.Fatalf("drop: %d %s", r.status, r.body)
	}
	if e := s.next().entries(t); e[0]["kind"] != "step.dropped" {
		t.Fatalf("dropped: %v", e)
	}
}

// ended waits for the stream to end, failing if an event comes first.
func (s *stream) ended() {
	s.t.Helper()
	select {
	case ev, ok := <-s.events:
		if ok {
			s.t.Fatalf("unexpected event %+v", ev)
		}
	case <-time.After(5 * time.Second):
		s.t.Fatal("the stream did not end within 5s")
	}
}

func TestLive_InASessionSendsItsTaskAndEndsWithIt(t *testing.T) {
	f := newFixture(t)
	victor := f.member("victor", "human")
	pm := f.member("pm", "agent")
	f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "Work"}, http.StatusCreated)
	for _, m := range []string{"victor", "pm"} {
		f.admin("PUT", "/api/v1/admin/boards/work/members/"+m, nil, http.StatusNoContent)
	}
	for _, title := range []string{"Paint", "Mow"} {
		if r := f.do("POST", "/api/v1/boards/work/tasks", req{token: victor, body: types.CreateTask{Title: title}}); r.status != http.StatusCreated {
			t.Fatalf("create %s: %d %s", title, r.status, r.body)
		}
	}
	r := f.do("POST", "/api/v1/boards/work/tasks/paint/sessions", req{token: pm, body: types.Activate{Label: "wt"}})
	if r.status != http.StatusCreated {
		t.Fatalf("activate: %d %s", r.status, r.body)
	}
	in := strconv.FormatInt(decode[types.TaskSession](t, r).ID, 10)
	inSession := func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+pm)
		r.Header.Set(types.SessionHeader, in)
	}

	s := f.openLive("", inSession)
	if ev := s.next(); ev.name != "ready" {
		t.Fatalf("first event %+v, want ready", ev)
	}
	comment := func(task string) {
		t.Helper()
		if r := f.do("POST", "/api/v1/boards/work/tasks/"+task+"/comments", req{token: victor, body: types.CreateComment{Body: "hello"}}); r.status != http.StatusCreated {
			t.Fatalf("comment on %s: %d %s", task, r.status, r.body)
		}
	}
	// Another task on the same board is not the session's.
	comment("mow")
	s.quiet()
	comment("paint")
	for _, e := range s.next().entries(t) {
		if e["task"] != "work/paint" {
			t.Fatalf("entry %v", e)
		}
	}

	// Ended from outside, the stream ends, and opening it again is refused
	// as every request sent in the session is.
	if r := f.do("POST", "/api/v1/task-sessions/"+in+"/end", req{token: victor}); r.status != http.StatusOK {
		t.Fatalf("end: %d %s", r.status, r.body)
	}
	s.ended()
	r = f.do("GET", LivePath, req{token: pm, session: in})
	if r.status != http.StatusConflict || r.errCode() != "session_ended" {
		t.Fatalf("live in an ended session: %d %s", r.status, r.body)
	}

	// Taken over, a stream in the old session ends too.
	r = f.do("POST", "/api/v1/boards/work/tasks/paint/sessions", req{token: pm, body: types.Activate{Label: "wt"}})
	again := strconv.FormatInt(decode[types.Activated](t, r).ID, 10)
	s = f.openLive("", func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+pm)
		r.Header.Set(types.SessionHeader, again)
	})
	if ev := s.next(); ev.name != "ready" {
		t.Fatalf("first event %+v, want ready", ev)
	}
	f.do("POST", "/api/v1/boards/work/tasks/paint/sessions", req{token: pm, body: types.Activate{Label: "wt-2"}})
	s.ended()
}
