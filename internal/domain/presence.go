package domain

import (
	"context"
	"sync"
	"time"
)

// OnlineWithin is how long after its last request a member still shows as
// online. A member holding a live stream open is online however long ago it
// last asked anything: it is waiting to be told of work.
const OnlineWithin = 5 * time.Minute

// presence is who has been heard from lately, kept in memory only: it says
// who is there now, so a restart forgets nothing worth keeping, and a member
// with a stream open is back within seconds. A request sent in a task
// session counts for that session's task alone; any other counts everywhere,
// except one with a session-only token, which can do no work outside a
// session.
type presence struct {
	mu       sync.Mutex
	members  map[int64]*heard // by member, outside any session
	sessions map[int64]*heard // by task session
	pruned   time.Time
}

type heard struct {
	at      time.Time // the last request, or the last stream closing
	streams int       // live streams open now
}

func (h *heard) online(now time.Time) bool {
	return h != nil && (h.streams > 0 || now.Sub(h.at) < OnlineWithin)
}

// slot is where a request by a counts, or nil when it counts nowhere.
func (p *presence) slot(a Actor) *heard {
	id, ok := a.MemberID()
	if !ok {
		return nil
	}
	m, key := &p.members, id
	if sid, in := a.Session(); in {
		m, key = &p.sessions, sid
	} else if a.sessionOnly {
		return nil
	}
	if *m == nil {
		*m = map[int64]*heard{}
	}
	h := (*m)[key]
	if h == nil {
		h = &heard{}
		(*m)[key] = h
	}
	return h
}

// prune forgets sessions not heard from for a while, at most once per
// OnlineWithin: an ended session is never heard from again, and its last
// time is kept on its row.
func (p *presence) prune(now time.Time) {
	if now.Sub(p.pruned) < OnlineWithin {
		return
	}
	p.pruned = now
	for id, h := range p.sessions {
		if !h.online(now) {
			delete(p.sessions, id)
		}
	}
}

// Seen records that the actor made a request now.
func (s *Service) Seen(a Actor) {
	p := &s.presence
	p.mu.Lock()
	defer p.mu.Unlock()
	now := s.clock.Now()
	p.prune(now)
	if h := p.slot(a); h != nil {
		h.at = now
	}
}

// StreamOpened records that the actor opened a live stream, and answers the
// function to call when it closes. While it is open the actor is online; once
// it closes, for OnlineWithin more, so a stream reconnecting does not flicker.
func (s *Service) StreamOpened(a Actor) (closed func()) {
	p := &s.presence
	p.mu.Lock()
	defer p.mu.Unlock()
	h := p.slot(a)
	if h == nil {
		return func() {}
	}
	h.streams++
	h.at = s.clock.Now()
	var once sync.Once
	return func() {
		once.Do(func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			h.streams--
			h.at = s.clock.Now()
		})
	}
}

// MemberPresence is whether a board's member is online, and where.
type MemberPresence struct {
	Handle string
	// Online and LastSeenAt are outside any task session: online on every
	// task. LastSeenAt is nil when the member has not been heard from since
	// the server started.
	Online     bool
	LastSeenAt *time.Time
	// Sessions are the member's live task sessions on the board's tasks,
	// each online on its own task alone.
	Sessions []SessionPresence
}

// SessionPresence is a live task session's presence.
type SessionPresence struct {
	ID         int64
	Task       string // board/task
	Label      string
	Online     bool
	LastSeenAt time.Time
}

// BoardPresence answers, for every member of a board the actor is on,
// whether it is online and in which task sessions.
func (s *Service) BoardPresence(ctx context.Context, actor Actor, boardSlug string) ([]MemberPresence, error) {
	b, err := s.BoardFor(ctx, actor, boardSlug)
	if err != nil {
		return nil, err
	}
	xs, err := s.store.LiveBoardTaskSessions(ctx, b.ID)
	if err != nil {
		return nil, err
	}
	sessions := map[int64][]SessionPresence{}
	paths := map[int64]string{}
	for _, x := range xs {
		if _, ok := paths[x.TaskID]; !ok {
			t, err := s.store.TaskByID(ctx, x.TaskID)
			if err != nil {
				return nil, err
			}
			paths[x.TaskID] = b.Slug + "/" + t.Slug
		}
		sessions[x.MemberID] = append(sessions[x.MemberID],
			SessionPresence{ID: x.ID, Task: paths[x.TaskID], Label: x.Label, LastSeenAt: x.LastSeenAt})
	}

	p := &s.presence
	p.mu.Lock()
	defer p.mu.Unlock()
	now := s.clock.Now()
	out := make([]MemberPresence, 0, len(b.Members))
	for _, m := range b.Members {
		mp := MemberPresence{Handle: m.Handle, Sessions: []SessionPresence{}}
		if h := p.members[m.ID]; h != nil {
			at := h.at
			mp.Online, mp.LastSeenAt = h.online(now), &at
		}
		for _, sp := range sessions[m.ID] {
			if h := p.sessions[sp.ID]; h != nil {
				sp.Online = h.online(now)
				if h.at.After(sp.LastSeenAt) {
					sp.LastSeenAt = h.at
				}
			}
			mp.Sessions = append(mp.Sessions, sp)
		}
		out = append(out, mp)
	}
	return out, nil
}
