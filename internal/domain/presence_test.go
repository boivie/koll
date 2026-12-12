package domain

import (
	"testing"
	"time"
)

// presenceOf is one member's presence on house, as victor reads it.
func (w *sessionWorld) presenceOf(handle string) MemberPresence {
	w.t.Helper()
	ps, err := w.s.BoardPresence(w.ctx, w.victor, "house")
	w.must(err)
	for _, p := range ps {
		if p.Handle == handle {
			return p
		}
	}
	w.t.Fatalf("no %s on house", handle)
	return MemberPresence{}
}

func TestPresence(t *testing.T) {
	w := newSessionWorld(t)

	// Never heard from: offline, with no last time.
	if p := w.presenceOf("pm"); p.Online || p.LastSeenAt != nil || len(p.Sessions) != 0 {
		t.Fatalf("before any request: %+v", p)
	}

	// A request outside a session is online everywhere, for OnlineWithin.
	w.s.Seen(w.full)
	if p := w.presenceOf("pm"); !p.Online || p.LastSeenAt == nil {
		t.Fatalf("after a request: %+v", p)
	}
	w.clock.Advance(OnlineWithin)
	if p := w.presenceOf("pm"); p.Online || p.LastSeenAt == nil {
		t.Fatalf("after %v: %+v", OnlineWithin, p)
	}

	// A stream keeps it online however long it stays open, and for
	// OnlineWithin after it closes.
	closed := w.s.StreamOpened(w.full)
	w.clock.Advance(time.Hour)
	if !w.presenceOf("pm").Online {
		t.Fatal("offline with a stream open")
	}
	closed()
	closed() // closing twice counts once
	w.clock.Advance(OnlineWithin - time.Second)
	if !w.presenceOf("pm").Online {
		t.Fatal("offline right after its stream closed")
	}
	w.clock.Advance(time.Second)
	if w.presenceOf("pm").Online {
		t.Fatal("online long after its stream closed")
	}

	// A session-only token outside a session counts nowhere.
	w.s.Seen(w.only)
	closed = w.s.StreamOpened(w.only)
	defer closed()
	if w.presenceOf("pm").Online {
		t.Fatal("a session-only token made pm online outside a session")
	}

	// In a session, it is online on that session's task alone.
	v := w.activate(w.only, w.paint, "wt-a")
	w.s.Seen(w.only.InSession(v.ID))
	p := w.presenceOf("pm")
	if p.Online || len(p.Sessions) != 1 {
		t.Fatalf("in a session: %+v", p)
	}
	if sp := p.Sessions[0]; !sp.Online || sp.Task != "house/paint" || sp.Label != "wt-a" {
		t.Fatalf("its session: %+v", sp)
	}

	// An ended session is gone at once.
	if _, err := w.s.Deactivate(w.ctx, w.only, v.ID); err != nil {
		t.Fatal(err)
	}
	if p := w.presenceOf("pm"); len(p.Sessions) != 0 {
		t.Fatalf("after its session ended: %+v", p)
	}

	// Only members of a board the reader is on.
	if _, err := w.s.BoardPresence(w.ctx, w.pm, "work"); err == nil {
		t.Fatal("pm read presence on a board it is not on")
	}
}
