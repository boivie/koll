// Package domain holds Koll's commands, rules and queries. It speaks neither
// HTTP nor SQL: handlers call it, and it reaches the database only through
// the store's typed methods.
package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jonboulle/clockwork"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/blob"
	"github.com/boivie/koll/internal/store"
)

// Service runs commands and queries.
type Service struct {
	store *store.Store
	clock clockwork.Clock
	log   *zap.Logger
	hooks []Hook
	// commitMu makes hooks hear of commits in the order they committed, so
	// a listener that remembers the last history id it saw (a live stream,
	// for replay after a reconnect) never sees a newer id before an older
	// one. The single write connection serializes commits anyway; this only
	// keeps each commit's hooks inside that same order.
	commitMu sync.Mutex
	// blobs holds uploaded files; maxUpload is the largest one, in bytes.
	blobs     *blob.Store
	maxUpload int64
	// backupDir is where a backup stages its database snapshot.
	backupDir string
	// presence is who has been heard from lately (Seen, StreamOpened).
	presence presence
}

// New makes a Service. Every time the domain reads goes through clock, so
// tests can move time without sleeping.
func New(st *store.Store, clock clockwork.Clock, log *zap.Logger) *Service {
	return &Service{store: st, clock: clock, log: log}
}

// SchemaVersion is the database's schema version.
func (s *Service) SchemaVersion(ctx context.Context) (int, error) {
	return s.store.SchemaVersion(ctx)
}

// Entry is one history entry a command wrote.
type Entry struct {
	ID      int64 // set once written
	BoardID int64
	TaskID  int64
	StepID  int64 // 0 when the entry is about the task as a whole
	Kind    string
	Reason  string
	// Data carries everything a webhook or push event derived from this entry
	// needs, since events are built from history alone.
	Data map[string]any
	// ByClock is an entry the clock made in a member's command, such as a
	// timer whose due had passed when its turn came: it has no actor.
	ByClock bool
}

// Commit is what a command committed: who did it, when, and the history it
// wrote, in order.
type Commit struct {
	Actor   Actor
	At      time.Time
	Entries []Entry
	// Deliveries is how many outbox rows the commit wrote.
	Deliveries int
	// EndedSessions are the task sessions the commit ended, which write no
	// history: a live stream sent in one is closed.
	EndedSessions []int64
}

// Hook runs after a command commits. It cannot undo the commit, so it reports
// its own failures rather than returning them. Hooks run one commit at a
// time, in commit order, while the next command waits: a hook must not block
// or run a command itself.
type Hook func(ctx context.Context, c Commit)

// OnCommit registers a hook. Hooks run in registration order, after every
// command that commits.
func (s *Service) OnCommit(h Hook) { s.hooks = append(s.hooks, h) }

// cmd is a running command's view of its transaction.
type cmd struct {
	ctx     context.Context
	tx      *store.Tx
	actor   Actor
	now     time.Time
	entries []Entry
	written int // how many of entries are in the database
	// tasks are the tasks the command opened, by id, so the runner can
	// write about any of them after the command's function returns.
	tasks map[int64]*taskCtx
	// added are the Attention items the command opened; clearing the
	// writer's items leaves these, so a member can add one for themselves.
	added map[int64]bool
	// endedSessions are the task sessions the command ended.
	endedSessions []int64
}

// opened registers a task the command works on.
func (c *cmd) opened(tc *taskCtx) {
	if c.tasks == nil {
		c.tasks = map[int64]*taskCtx{}
	}
	c.tasks[tc.task.ID] = tc
}

// record queues a history entry, written by the next flush or when the
// command's function returns without error.
func (c *cmd) record(e Entry) { c.entries = append(c.entries, e) }

// flush writes the queued history entries now, so a row written after it
// can point at them (an Attention item at the entry that opened it).
func (c *cmd) flush() error {
	for ; c.written < len(c.entries); c.written++ {
		e := c.entries[c.written]
		row, err := historyRow(c.actor, c.now, e)
		if err != nil {
			return err
		}
		if tc := c.tasks[e.TaskID]; tc != nil && !e.ByClock {
			row.SessionID = tc.session
		}
		id, err := c.tx.InsertHistory(c.ctx, row)
		if err != nil {
			return err
		}
		c.entries[c.written].ID = id
	}
	return nil
}

// refusedAfterCommit is a refusal whose history still commits: the command
// changed nothing else, but the attempt itself belongs in the record (a
// failed completion).
type refusedAfterCommit struct{ err *Error }

func (r refusedAfterCommit) Error() string { return r.err.Error() }

// keepHistory makes a refusal that still commits the history recorded so
// far. The command must not have changed anything else, since all of it
// commits.
func keepHistory(err *Error) error { return refusedAfterCommit{err} }

// run is the command runner: it opens a write transaction, runs fn, clears
// the writer's Attention items on every task fn wrote to, writes the history
// fn recorded and the outbox rows its events make, commits, then calls the
// hooks. An error from fn rolls
// everything back and no hook runs, so nothing downstream ever hears of a
// change that did not happen; the one exception is keepHistory, which
// commits and then returns its refusal. The clock is read once, so every
// entry of one command carries the same time.
func (s *Service) run(ctx context.Context, actor Actor, fn func(*cmd) error) (Commit, error) {
	s.commitMu.Lock()
	defer s.commitMu.Unlock()
	c := &cmd{ctx: ctx, actor: actor, now: s.clock.Now().UTC()}
	var refusal error
	deliveries := 0
	err := s.store.Tx(ctx, func(tx *store.Tx) error {
		c.tx = tx
		if err := fn(c); err != nil {
			var r refusedAfterCommit
			if !errors.As(err, &r) {
				return err
			}
			refusal = r.err
		}
		if refusal == nil {
			if err := c.clearOnWrite(); err != nil {
				return err
			}
		}
		if err := c.flush(); err != nil {
			return err
		}
		var err error
		deliveries, err = c.enqueue()
		return err
	})
	if err != nil {
		return Commit{}, err
	}
	commit := Commit{Actor: actor, At: c.now, Entries: c.entries, Deliveries: deliveries, EndedSessions: c.endedSessions}
	for _, h := range s.hooks {
		h(ctx, commit)
	}
	return commit, refusal
}

func historyRow(actor Actor, at time.Time, e Entry) (store.History, error) {
	h := store.History{
		BoardID: e.BoardID,
		TaskID:  e.TaskID,
		At:      at,
		Kind:    e.Kind,
		Reason:  e.Reason,
	}
	if e.StepID != 0 {
		h.StepID.V, h.StepID.Valid = e.StepID, true
	}
	if id, ok := actor.MemberID(); ok && !e.ByClock {
		h.ActorID.V, h.ActorID.Valid = id, true
	}
	data := e.Data
	if data == nil {
		data = map[string]any{}
	}
	b, err := json.Marshal(data)
	if err != nil {
		return store.History{}, fmt.Errorf("history %s: encode data: %w", e.Kind, err)
	}
	h.Data = b
	return h, nil
}
