// Package live is the broker behind the server-sent events stream that the
// web app and API clients follow.
// It hears of every commit and tells each open stream, in one small message
// per commit, which history entries changed on the boards its member is on.
// A message names entries and never carries their content: the client takes
// it as a signal to reread through the API.
package live

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Entry is one history entry as a stream reports it.
type Entry struct {
	ID      int64    `json:"id"`
	BoardID int64    `json:"-"`
	Board   string   `json:"board"`
	Task    string   `json:"task"`
	Step    string   `json:"step,omitempty"`
	Kind    string   `json:"kind"`
	Actor   string   `json:"actor,omitempty"`
	Members []string `json:"members"`
}

// Source is what the broker reads: who may hear about which board, and the
// history a reconnecting stream missed.
type Source interface {
	// Boards answers the ids of the boards the member is on now; ok is
	// false when the member may no longer use the stream at all.
	Boards(ctx context.Context, memberID int64) (boards map[int64]bool, ok bool, err error)
	// Replay answers up to limit entries after id `after` on the member's
	// boards, oldest first.
	Replay(ctx context.Context, memberID, after int64, limit int) ([]Entry, error)
	// LastID is the newest history entry's id.
	LastID(ctx context.Context) (int64, error)
}

// Defaults, which a test may change on a Broker before it serves.
const (
	// KeepAlive is how often an idle stream gets a comment line, so a proxy
	// does not close it for silence.
	KeepAlive = 25 * time.Second
	// ReplayLimit is the most entries a reconnecting stream is replayed;
	// past it the client is told to refetch everything instead.
	ReplayLimit = 500
	// buffer is how many commits a slow stream may fall behind before it is
	// told to refetch everything.
	buffer = 64
	// retryMillis is how long a browser waits before reconnecting.
	retryMillis = 3000
)

// Broker fans commits out to open streams.
type Broker struct {
	src         Source
	KeepAlive   time.Duration
	ReplayLimit int
	// OnError hears of a failure to read the source; nil drops it.
	OnError func(error)

	mu     sync.Mutex
	subs   map[*sub]struct{}
	closed bool
	done   chan struct{}
}

type sub struct {
	member int64
	// session is the task session the stream was opened in; 0 for none.
	session int64
	// ended is closed when that session ends, which ends the stream.
	ended chan struct{}
	msgs  chan []Entry
	// behind is signalled when a commit did not fit in msgs: the stream has
	// lost track and the client must refetch everything.
	behind chan struct{}
}

// New makes a broker reading from src.
func New(src Source) *Broker {
	return &Broker{src: src, KeepAlive: KeepAlive, ReplayLimit: ReplayLimit,
		subs: map[*sub]struct{}{}, done: make(chan struct{})}
}

// Publish hands every open stream one commit's entries. It never blocks: a
// stream too far behind to take them is told to refetch everything instead.
func (b *Broker) Publish(entries []Entry) {
	if len(entries) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for s := range b.subs {
		select {
		case s.msgs <- entries:
		default:
			select {
			case s.behind <- struct{}{}:
			default:
			}
		}
	}
}

// Close ends every open stream and refuses new ones, so a server shutting
// down is not held open by them.
func (b *Broker) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.closed {
		b.closed = true
		close(b.done)
	}
}

// EndSessions ends the open streams sent in these task sessions. A client
// that reconnects in one is refused, as everything sent in it is.
func (b *Broker) EndSessions(ids []int64) {
	if len(ids) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for s := range b.subs {
		if s.session != 0 && slices.Contains(ids, s.session) {
			close(s.ended)
			delete(b.subs, s)
		}
	}
}

func (b *Broker) subscribe(member, session int64) (*sub, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, false
	}
	s := &sub{member: member, session: session, ended: make(chan struct{}),
		msgs: make(chan []Entry, buffer), behind: make(chan struct{}, 1)}
	b.subs[s] = struct{}{}
	return s, true
}

func (b *Broker) unsubscribe(s *sub) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.subs, s)
}

func (b *Broker) report(err error) {
	if b.OnError != nil {
		b.OnError(err)
	}
}

// message is the data of a "changes" event.
type message struct {
	Entries []Entry `json:"entries"`
}

// Serve streams one member's events until the client goes away, the member
// can no longer use the stream, the task session it was opened in (session,
// 0 for none) ends, or the broker closes. keep, when not nil,
// picks the entries the stream is sent; the others are still accounted for
// by the ids it sends, so a client resuming from one is not sent them later.
// The events are:
//
//   - "ready", once, when the stream starts fresh: nothing to do.
//   - "changes", per commit: {"entries": [...]} on the member's boards.
//   - "reset": the client missed too much to replay; refetch everything.
//
// Every event's id is the newest history id it accounts for. A reconnecting
// browser sends it back as Last-Event-ID (or a client as ?after=), and the
// entries after it are replayed as one "changes" event.
func (b *Broker) Serve(w http.ResponseWriter, r *http.Request, member, session int64, keep func(Entry) bool) {
	ctx := r.Context()
	after, resume, err := lastEventID(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s, ok := b.subscribe(member, session)
	if !ok {
		http.Error(w, "the server is shutting down", http.StatusServiceUnavailable)
		return
	}
	defer b.unsubscribe(s)

	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Content-Type-Options", "nosniff")
	// nginx and friends buffer a response unless told not to, which would
	// hold every event back until the buffer fills.
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	send := func(event string, id int64, data any) bool {
		body, err := json.Marshal(data)
		if err != nil {
			b.report(err)
			return false
		}
		if _, err := fmt.Fprintf(w, "event: %s\nid: %d\ndata: %s\n\n", event, id, body); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	// changes sends the kept entries, under the id of the newest entry they
	// account for, kept or not; nothing when none is kept.
	changes := func(entries []Entry) bool {
		var kept []Entry
		for _, e := range entries {
			if keep == nil || keep(e) {
				kept = append(kept, e)
			}
		}
		if len(kept) == 0 {
			return rc.Flush() == nil
		}
		return send("changes", entries[len(entries)-1].ID, message{Entries: kept})
	}
	reset := func() bool {
		last, err := b.src.LastID(ctx)
		if err != nil {
			b.report(err)
			return false
		}
		return send("reset", last, struct{}{})
	}

	if _, err := fmt.Fprintf(w, "retry: %d\n\n", retryMillis); err != nil {
		return
	}
	// seen is the newest id the client has accounted for. Commits published
	// after subscribing but already replayed are not sent twice.
	var seen int64
	if resume {
		last, err := b.src.LastID(ctx)
		if err != nil {
			b.report(err)
			return
		}
		entries, err := b.src.Replay(ctx, member, after, b.ReplayLimit+1)
		switch {
		case err != nil:
			b.report(err)
			return
		// An id past the newest entry is from another database (a restored
		// backup): nothing it says can be trusted, so start over.
		case len(entries) > b.ReplayLimit || after > last:
			if !reset() {
				return
			}
		case len(entries) > 0:
			seen = entries[len(entries)-1].ID
			if !changes(entries) {
				return
			}
		default:
			seen = after
			if err := rc.Flush(); err != nil {
				return
			}
		}
	} else {
		last, err := b.src.LastID(ctx)
		if err != nil {
			b.report(err)
			return
		}
		if !send("ready", last, struct{}{}) {
			return
		}
	}

	tick := time.NewTicker(b.KeepAlive)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-b.done:
			return
		case <-s.ended:
			return
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case <-s.behind:
			if !reset() {
				return
			}
		case entries := <-s.msgs:
			// Membership is read for every message, so taking a member
			// off a board takes effect on a stream already open.
			boards, ok, err := b.src.Boards(ctx, member)
			if err != nil {
				b.report(err)
				return
			}
			if !ok {
				return
			}
			var mine []Entry
			for _, e := range entries {
				if boards[e.BoardID] && e.ID > seen {
					mine = append(mine, e)
				}
			}
			if len(mine) == 0 {
				continue
			}
			if !changes(mine) {
				return
			}
		}
	}
}

// lastEventID reads where a reconnecting client left off: the browser's
// Last-Event-ID header, or ?after= from a client that opened a new stream
// itself. resume is false for a fresh stream.
func lastEventID(r *http.Request) (after int64, resume bool, err error) {
	v := r.Header.Get("Last-Event-ID")
	if v == "" {
		v = r.URL.Query().Get("after")
	}
	if v == "" {
		return 0, false, nil
	}
	after, err = strconv.ParseInt(v, 10, 64)
	if err != nil || after < 0 {
		return 0, false, fmt.Errorf("Last-Event-ID or after must be a history id, not %q", v)
	}
	return after, true, nil
}
