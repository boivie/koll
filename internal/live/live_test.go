package live

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSource struct {
	mu      sync.Mutex
	boards  map[int64]bool
	history []Entry
}

func (f *fakeSource) Boards(context.Context, int64) (map[int64]bool, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[int64]bool{}
	for k, v := range f.boards {
		out[k] = v
	}
	return out, true, nil
}

func (f *fakeSource) Replay(_ context.Context, _ int64, after int64, limit int) ([]Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Entry
	for _, e := range f.history {
		if e.ID > after && f.boards[e.BoardID] && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *fakeSource) LastID(context.Context) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.history) == 0 {
		return 0, nil
	}
	return f.history[len(f.history)-1].ID, nil
}

func (f *fakeSource) commit(b *Broker, boardID int64, n int) {
	f.mu.Lock()
	var es []Entry
	for range n {
		id := int64(len(f.history) + 1)
		e := Entry{ID: id, BoardID: boardID, Board: "b", Task: "b/t", Kind: "task.created"}
		f.history = append(f.history, e)
		es = append(es, e)
	}
	f.mu.Unlock()
	b.Publish(es)
}

// lines reads the stream's lines as they come.
func lines(t *testing.T, srv *httptest.Server, lastID string) (<-chan string, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r, _ := http.NewRequestWithContext(ctx, "GET", srv.URL, nil)
	if lastID != "" {
		r.Header.Set("Last-Event-ID", lastID)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Header.Get("X-Accel-Buffering"); got != "no" {
		t.Errorf("X-Accel-Buffering %q", got)
	}
	out := make(chan string, 1024)
	go func() {
		defer close(out)
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			out <- sc.Text()
		}
	}()
	return out, func() { cancel(); _ = res.Body.Close() }
}

func waitFor(t *testing.T, ch <-chan string, prefix string) string {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case l, ok := <-ch:
			if !ok {
				t.Fatalf("stream ended before %q", prefix)
			}
			if strings.HasPrefix(l, prefix) {
				return l
			}
		case <-deadline:
			t.Fatalf("no %q within 5s", prefix)
		}
	}
}

func serve(b *Broker) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { b.Serve(w, r, 1, 0, nil) }))
}

func TestKeepAliveComment(t *testing.T) {
	src := &fakeSource{boards: map[int64]bool{1: true}}
	b := New(src)
	b.KeepAlive = 20 * time.Millisecond
	srv := serve(b)
	defer srv.Close()
	ch, stop := lines(t, srv, "")
	defer stop()
	waitFor(t, ch, "event: ready")
	waitFor(t, ch, ": keep-alive")
}

func TestReplayPastTheLimitResets(t *testing.T) {
	src := &fakeSource{boards: map[int64]bool{1: true}}
	b := New(src)
	b.ReplayLimit = 3
	srv := serve(b)
	defer srv.Close()
	src.commit(b, 1, 5)

	ch, stop := lines(t, srv, "1")
	waitFor(t, ch, "event: reset")
	if id := waitFor(t, ch, "id: "); id != "id: 5" {
		t.Fatalf("reset %s, want the newest id", id)
	}
	stop()

	ch, stop = lines(t, srv, "3")
	defer stop()
	waitFor(t, ch, "event: changes")
	if id := waitFor(t, ch, "id: "); id != "id: 5" {
		t.Fatalf("replay %s", id)
	}
}

// A stream that falls too far behind is told to refetch everything rather
// than blocking the commits.
func TestSlowStreamResets(t *testing.T) {
	src := &fakeSource{boards: map[int64]bool{1: true}}
	b := New(src)
	s, _ := b.subscribe(1, 0)
	for range buffer + 1 {
		src.commit(b, 1, 1)
	}
	select {
	case <-s.behind:
	default:
		t.Fatal("not told it fell behind")
	}
}

func TestCloseEndsStreams(t *testing.T) {
	src := &fakeSource{boards: map[int64]bool{1: true}}
	b := New(src)
	srv := serve(b)
	defer srv.Close()
	ch, stop := lines(t, srv, "")
	defer stop()
	waitFor(t, ch, "event: ready")
	b.Close()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("the stream outlived the broker")
		}
	}
}

// A stream with a filter is sent only the entries it keeps, under the id of
// the newest entry they account for, so a client resuming from that id is
// not sent the others later.
func TestKeepFiltersEntriesButNotIDs(t *testing.T) {
	src := &fakeSource{boards: map[int64]bool{1: true}}
	b := New(src)
	keep := func(e Entry) bool { return e.ID == 3 || e.ID == 7 }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { b.Serve(w, r, 1, 0, keep) }))
	defer srv.Close()
	src.commit(b, 1, 4)

	ch, stop := lines(t, srv, "1")
	defer stop()
	waitFor(t, ch, "event: changes")
	if id := waitFor(t, ch, "id: "); id != "id: 4" {
		t.Fatalf("replay %s, want the newest entry it accounts for", id)
	}
	if data := waitFor(t, ch, "data: "); !strings.Contains(data, `"id":3`) || strings.Contains(data, `"id":2`) || strings.Contains(data, `"id":4`) {
		t.Fatalf("replay %s, want entry 3 alone", data)
	}

	src.commit(b, 1, 2) // 5 and 6: nothing kept, nothing sent
	src.commit(b, 1, 1) // 7
	waitFor(t, ch, "event: changes")
	if id := waitFor(t, ch, "id: "); id != "id: 7" {
		t.Fatalf("after %s, want 7 next", id)
	}
}
