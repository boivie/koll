package domain

import (
	"context"
	"encoding/json"
	"errors"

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
	return LiveEntry{ID: id, BoardID: boardID, Board: str("board"), Task: str("task"), Step: str("step"), Kind: kind}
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
