package domain

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jonboulle/clockwork"

	"github.com/boivie/koll/internal/store"
)

// world is an instance with a board, house, that victor (a human) and pm (an
// agent) are on, and a second board, work, that only victor is on. outsider
// is a human on no board.
type world struct {
	t        *testing.T
	ctx      context.Context
	s        *Service
	st       *store.Store
	clock    *clockwork.FakeClock
	victor   Actor
	pm       Actor
	outsider Actor
}

func newWorld(t *testing.T) *world {
	t.Helper()
	s, st, clock := newTestService(t)
	w := &world{t: t, ctx: context.Background(), s: s, st: st, clock: clock}
	op := OperatorActor()
	member := func(handle, kind string) Actor {
		m, err := s.CreateMember(w.ctx, op, NewMember{Handle: handle, Kind: kind})
		if err != nil {
			t.Fatal(err)
		}
		return MemberActor(m.ID)
	}
	w.victor = member("victor", KindHuman)
	w.pm = member("pm", KindAgent)
	w.outsider = member("eva", KindHuman)
	for _, b := range []string{"House", "Work"} {
		if _, err := s.CreateBoard(w.ctx, op, NewBoard{Name: b}); err != nil {
			t.Fatal(err)
		}
	}
	for _, bm := range [][2]string{{"house", "victor"}, {"house", "pm"}, {"work", "victor"}} {
		if err := s.SetBoardMember(w.ctx, op, bm[0], bm[1], true); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

// task creates a task on house as victor.
func (w *world) task(title string) TaskRef {
	w.t.Helper()
	ref, err := w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "house", Title: title})
	w.must(err)
	return ref
}

// step adds a step as victor.
func (w *world) step(ref TaskRef, title string, after ...string) SectionRef {
	w.t.Helper()
	sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: title, After: after})
	w.must(err)
	return SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
}

func (w *world) view(ref TaskRef) TaskView {
	w.t.Helper()
	v, err := w.s.TaskView(w.ctx, w.victor, ref)
	w.must(err)
	return v
}

// stepView finds a step in its task's view.
func (w *world) stepView(ref SectionRef) StepView {
	w.t.Helper()
	d, err := w.s.StepDetail(w.ctx, w.victor, ref)
	w.must(err)
	return d.Step
}

// setStepState forces a step's state past the commands' rules, for tests
// about readiness, and reconciles the task as a command would.
func (w *world) setStepState(ref SectionRef, state string) {
	w.t.Helper()
	_, err := w.s.run(w.ctx, w.victor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		st, err := pc.step(ref.Name)
		if err != nil {
			return err
		}
		st.State = state
		if err := c.tx.UpdateStep(c.ctx, st); err != nil {
			return err
		}
		return c.reconcile(pc.taskCtx)
	})
	w.must(err)
}

// historyEntry is a decoded history row.
type historyEntry struct {
	kind   string
	reason string
	data   map[string]any
}

func (w *world) history(ref TaskRef) []historyEntry {
	w.t.Helper()
	v := w.view(ref)
	rows, err := w.st.HistoryForTask(w.ctx, v.Task.ID)
	w.must(err)
	out := make([]historyEntry, len(rows))
	for i, r := range rows {
		out[i] = historyEntry{kind: r.Kind, reason: r.Reason}
		w.must(json.Unmarshal(r.Data, &out[i].data))
	}
	return out
}

// withoutAttention leaves out the Attention entries reconcile writes, for
// tests about other entries.
func withoutAttention(hs []historyEntry) []historyEntry {
	var out []historyEntry
	for _, h := range hs {
		if !strings.HasPrefix(h.kind, "attention.") {
			out = append(out, h)
		}
	}
	return out
}

// kinds lists the kinds of the entries.
func kinds(hs []historyEntry) []string {
	out := make([]string, len(hs))
	for i, h := range hs {
		out[i] = h.kind
	}
	return out
}

func wantCode(t *testing.T, err error, want Code) *Error {
	t.Helper()
	e, ok := AsError(err)
	if !ok || e.Code != want {
		t.Fatalf("got %v, want %s", err, want)
	}
	return e
}
