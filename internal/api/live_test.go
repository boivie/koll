package api

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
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
	ctx, cancel := context.WithCancel(context.Background())
	r, _ := http.NewRequestWithContext(ctx, "GET", f.srv.URL+LivePath, nil)
	r.AddCookie(&http.Cookie{Name: SessionCookie, Value: cookie})
	if lastID != "" {
		r.Header.Set("Last-Event-ID", lastID)
	}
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
