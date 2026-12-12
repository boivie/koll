package domain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/boivie/koll/internal/store"
)

// LiveEntry is what a live stream says about one history entry: which
// entry, where and what kind, never its content. A client treats it as an
// invalidation and rereads through the API.
type LiveEntry struct {
	ID      int64
	BoardID int64
	Board   string // the board's slug
	Task    string // the task's path
	Step    string // the step's path; "" for an entry about the task
	Kind    string
	Actor   string // who made it; "" when the clock did
	// Members are whom it concerns: the handles or pools its webhook event
	// names, and the owner of the step it is about, before and after a
	// change of owner. The owner is there so that a watcher hears when a
	// wait step of its own is dropped, completed or given away, which no
	// webhook event says.
	Members []string
}

// LiveEntries is what live streams hear of a commit: its entries, in order.
func LiveEntries(c Commit) []LiveEntry {
	out := make([]LiveEntry, 0, len(c.Entries))
	for _, e := range c.Entries {
		out = append(out, liveEntry(e.ID, e.BoardID, e.Kind, e.Data))
	}
	return out
}

func liveEntry(id, boardID int64, kind string, data map[string]any) LiveEntry {
	str := func(k string) string {
		s, _ := data[k].(string)
		return s
	}
	return LiveEntry{ID: id, BoardID: boardID, Board: str("board"), Task: str("task"), Step: str("step"), Kind: kind,
		Actor: str("actor"), Members: liveMembers(kind, data)}
}

func liveMembers(kind string, data map[string]any) []string {
	out := []string{}
	add := func(m string) {
		if m != "" && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	if ev, ok := eventOf(Entry{Kind: kind, Data: data}); ok {
		for _, m := range ev.Members {
			add(m)
		}
	}
	if dataStr(data, "step") != "" {
		add(dataStr(data, "owner"))
		add(dataStr(data, "owner_before"))
	}
	return out
}

// LiveConcerns reports whether an entry is for a member's own stream: it
// names the member or the member's pool, it is a ready step nobody owns and
// the member is an agent (every agent on the board is offered one), or it is
// a task put on hold, activated, done or abandoned: that takes every step in
// it off its owner's queue and waiting list, or puts it back, at once.
func LiveConcerns(kind string, members []string, handle, memberKind string) bool {
	if kind == "task.state_changed" {
		return true
	}
	if kind == "step.ready" && len(members) == 0 && memberKind == KindAgent {
		return true
	}
	return slices.Contains(members, handle) || slices.Contains(members, memberKind)
}

// LiveBoards is the set of boards a member's live stream may hear about
// now, read for every message so that taking a member off a board takes
// effect on a stream already open. ok is false when the member can no
// longer sign in (disabled or gone), and the stream should end.
func (s *Service) LiveBoards(ctx context.Context, memberID int64) (boards map[int64]bool, ok bool, err error) {
	m, err := s.store.MemberByID(ctx, memberID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}
	if m.DisabledAt != nil {
		return nil, false, nil
	}
	bs, err := s.store.BoardsOf(ctx, memberID)
	if err != nil {
		return nil, false, err
	}
	boards = make(map[int64]bool, len(bs))
	for _, b := range bs {
		boards[b.ID] = true
	}
	return boards, true, nil
}

// LiveReplay reads up to limit history entries after id `after` on the
// boards the member is on now, oldest first: what a live stream missed
// while it was disconnected.
func (s *Service) LiveReplay(ctx context.Context, memberID, after int64, limit int) ([]LiveEntry, error) {
	rows, err := s.store.HistorySince(ctx, memberID, after, limit)
	if err != nil {
		return nil, err
	}
	out := make([]LiveEntry, 0, len(rows))
	for _, r := range rows {
		var data map[string]any
		if err := json.Unmarshal(r.Data, &data); err != nil {
			return nil, err
		}
		out = append(out, liveEntry(r.ID, r.BoardID, r.Kind, data))
	}
	return out, nil
}

// LastHistoryID is the newest history entry's id, 0 when there is none.
func (s *Service) LastHistoryID(ctx context.Context) (int64, error) {
	return s.store.LastHistoryID(ctx)
}
