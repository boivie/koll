package domain

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/jonboulle/clockwork"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/blob"
	"github.com/boivie/koll/internal/store"
)

func newTestService(t *testing.T) (*Service, *store.Store, *clockwork.FakeClock) {
	t.Helper()
	dir := t.TempDir()
	clock := clockwork.NewFakeClockAt(time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC))
	st, err := store.Open(context.Background(), filepath.Join(dir, "koll.db"),
		store.Options{BackupsDir: filepath.Join(dir, "backups"), Clock: clock})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() }) //nolint:errcheck
	svc := New(st, clock, zap.NewNop())
	blobs, err := blob.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc.UseBlobs(blobs, 1<<20)
	return svc, st, clock
}

// realTask makes a task with one step for the runner tests, whose history
// rows must point at rows that exist.
func realTask(t *testing.T) (w *world, boardID, taskID, stepID int64) {
	t.Helper()
	w = newWorld(t)
	ref := w.task("Paint")
	w.step(ref, "Call")
	v := w.view(ref)
	return w, v.Board.ID, v.Task.ID, v.Sections[0].Steps[0].Step.ID
}

func TestRun_CommitsHistoryThenCallsHooks(t *testing.T) {
	w, boardID, taskID, stepID := realTask(t)
	s, st, clock, ctx := w.s, w.st, w.clock, w.ctx
	before, err := st.HistoryForTask(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	actorID, _ := w.pm.MemberID()

	var seen []Commit
	s.OnCommit(func(ctx context.Context, c Commit) {
		// A hook runs after the commit, so the entries are already readable.
		rows, err := st.HistoryForTask(ctx, taskID)
		if err != nil || len(rows) != len(before)+2 {
			t.Errorf("hook ran before the commit was visible: %d rows, %v", len(rows), err)
		}
		seen = append(seen, c)
	})

	commit, err := s.run(ctx, w.pm, func(c *cmd) error {
		// Commands open the tasks they write about.
		if _, err := c.openTask("house", "paint"); err != nil {
			return err
		}
		c.record(Entry{BoardID: boardID, TaskID: taskID, Kind: "task.created", Data: map[string]any{"task": "house/paint"}})
		c.record(Entry{BoardID: boardID, TaskID: taskID, StepID: stepID, Kind: "step.ready", Reason: "after done"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || len(seen[0].Entries) != 2 {
		t.Fatalf("hooks saw %+v", seen)
	}
	if commit.Entries[0].ID == 0 || commit.Entries[1].ID <= commit.Entries[0].ID {
		t.Fatalf("entries were not given increasing ids: %+v", commit.Entries)
	}

	rows, err := st.HistoryForTask(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(before)+2 {
		t.Fatalf("%d rows, want %d", len(rows), len(before)+2)
	}
	r0, r1 := rows[len(before)], rows[len(before)+1]
	if !r0.ActorID.Valid || r0.ActorID.V != actorID || !r0.At.Equal(clock.Now()) || r0.StepID.Valid {
		t.Errorf("first row: %+v", r0)
	}
	var data map[string]any
	if err := json.Unmarshal(r0.Data, &data); err != nil || data["task"] != "house/paint" {
		t.Errorf("first row data %s: %v", r0.Data, err)
	}
	if !r1.StepID.Valid || r1.StepID.V != stepID || r1.Reason != "after done" || string(r1.Data) != "{}" {
		t.Errorf("second row: %+v", r1)
	}
}

func TestRun_ErrorRollsBackAndSkipsHooks(t *testing.T) {
	s, st, _ := newTestService(t)
	ctx := context.Background()
	called := false
	s.OnCommit(func(context.Context, Commit) { called = true })

	_, err := s.run(ctx, MemberActor(3), func(c *cmd) error {
		c.record(Entry{BoardID: 1, TaskID: 7, Kind: "task.created"})
		return Errorf(CodeConflict, "changed since you read it")
	})
	if e, ok := AsError(err); !ok || e.Code != CodeConflict {
		t.Fatalf("got %v, want a conflict", err)
	}
	if called {
		t.Fatal("a hook ran for a rolled-back command")
	}
	rows, err := st.HistoryForTask(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("rolled-back history was written: %+v", rows)
	}
}

func TestRun_ClockActorHasNoActorID(t *testing.T) {
	w, boardID, taskID, _ := realTask(t)
	s, st, ctx := w.s, w.st, w.ctx
	if _, err := s.run(ctx, ClockActor(), func(c *cmd) error {
		c.record(Entry{BoardID: boardID, TaskID: taskID, Kind: "wait.expired"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := st.HistoryForTask(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 || rows[len(rows)-1].ActorID.Valid || rows[len(rows)-1].Kind != "wait.expired" {
		t.Fatalf("got %+v", rows)
	}
}

func TestAsError_FindsWrappedErrors(t *testing.T) {
	err := errors.Join(errors.New("context"), Errorf(CodeNotFound, "no such task"))
	if e, ok := AsError(err); !ok || e.Code != CodeNotFound {
		t.Fatalf("got %v", err)
	}
}
