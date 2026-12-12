package domain

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/boivie/koll/internal/store"
)

// Turn is whose turn an active task is, from its steps, current waits and
// Attention items: who it needs and how often, who is working on it, what
// it waits on outside Koll, and whether it is its driver's turn because
// nothing else is.
type Turn struct {
	Needs   []TurnNeed
	Running []TurnRunning
	Waiting []TurnWaiting
	// Unattended: no step is running, waiting or ready, so it is the
	// driver's turn, for the reason Why.
	Unattended bool
	Why        string
}

// TurnNeed is someone the task needs, and how many things it needs of them:
// ready steps they own, asks for them, and their open Attention items. Who
// is a handle, a pool (human, agent), or "unassigned" for ready steps with
// no owner.
type TurnNeed struct {
	Who   string
	Count int
}

// TurnRunning is a step someone holds.
type TurnRunning struct {
	Step   string // slug
	Member string
	Since  time.Time
}

// TurnWaiting is a wait step or timer waiting: until its next look, or a
// timer until its due.
type TurnWaiting struct {
	Step      string // slug
	StepKind  string // wait or timer
	WaitingOn string
	Owner     string // a handle, human, agent, or "" for nobody
	Until     *time.Time
	Due       *time.Time
}

// Unassigned is who a ready step with no owner needs, in a Turn.
const Unassigned = "unassigned"

// taskTurn reads what whose-turn is computed from and computes it.
func (s *Service) taskTurn(ctx context.Context, t store.Task, steps []store.Step, handles map[int64]string) (*Turn, error) {
	links, err := s.store.AfterLinks(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	waits, err := s.store.CurrentWaits(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	targets := map[int64][]string{}
	for _, w := range waits {
		if w.Flavor != FlavorAsk {
			continue
		}
		ts, err := s.store.WaitTargets(ctx, w.ID)
		if err != nil {
			return nil, err
		}
		targets[w.ID] = targetNames(ts, handles)
	}
	items, err := s.store.OpenAttention(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	rs, err := loadRounds(ctx, s.store.Reader, t.ID)
	if err != nil {
		return nil, err
	}
	turn := whoseTurn(t, steps, links, rs.held(steps), waits, targets, items, handles)
	return &turn, nil
}

// whoseTurn computes a task's Turn. Readiness and unattended come from the
// same definitions reconcile stores, so the summary never disagrees with
// the queues.
func whoseTurn(t store.Task, steps []store.Step, links []store.After, held map[int64]bool, waits []store.Wait,
	targets map[int64][]string, items []store.Attention, handles map[int64]string) Turn {
	var out Turn
	count := map[string]int{}
	isReady := ready(t.State, steps, links, held)
	stepOf := map[int64]store.Step{}
	for _, st := range steps {
		stepOf[st.ID] = st
		switch {
		case isReady[st.ID]:
			who := st.OwnerKind
			switch who {
			case "member":
				who = handles[st.OwnerMemberID]
			case "":
				who = Unassigned
			}
			count[who]++
		case st.State == StepRunning:
			r := TurnRunning{Step: st.Slug, Member: handles[st.ClaimedBy]}
			if st.ClaimedAt != nil {
				r.Since = *st.ClaimedAt
			}
			out.Running = append(out.Running, r)
		}
	}
	for _, w := range waits {
		if w.Flavor == FlavorAsk {
			for _, who := range targets[w.ID] {
				count[who]++
			}
			continue
		}
		st := stepOf[w.StepID]
		owner := st.OwnerKind
		if owner == "member" {
			owner = handles[st.OwnerMemberID]
		}
		out.Waiting = append(out.Waiting, TurnWaiting{Step: st.Slug, StepKind: kindOf(st), WaitingOn: w.WaitingOn,
			Owner: owner, Until: w.Until, Due: st.Due})
	}
	for _, a := range items {
		// Unattended is reported as such, not as one more thing the driver
		// is needed for.
		if a.ReasonKind != AttentionUnattended {
			count[handles[a.MemberID]]++
		}
	}
	for who, n := range count {
		out.Needs = append(out.Needs, TurnNeed{Who: who, Count: n})
	}
	slices.SortFunc(out.Needs, func(a, b TurnNeed) int { return cmp.Compare(a.Who, b.Who) })
	slices.SortStableFunc(out.Waiting, func(a, b TurnWaiting) int { return cmpDue(a.Until, b.Until) })
	out.Unattended, out.Why = unattended(t.State, steps, isReady, held)
	return out
}

// BoardTask is a task in a board's task list.
type BoardTask struct {
	Task     store.Task
	Driver   string
	Overdue  bool  // due has passed and the task is not finished
	Turn     *Turn // active tasks only
	Progress Progress
}

// Progress is how far a plan has come: its done steps against the steps
// that still count. Dropped steps are neither done nor to do.
type Progress struct {
	Done  int
	Total int
}

func progressOf(steps []store.Step) Progress {
	var p Progress
	for _, st := range steps {
		switch st.State {
		case StepDone:
			p.Done++
			p.Total++
		case StepDropped:
		default:
			p.Total++
		}
	}
	return p
}

// BoardView is a board's task list: active tasks, then on-hold ones, then
// finished (done or abandoned) ones.
type BoardView struct {
	Board Board
	Tasks []BoardTask
}

// BoardTasks lists a board's tasks with whose turn each active one is. Active
// and on-hold tasks are ordered by due date (dated first, earliest first),
// then age; finished ones most recently changed first.
func (s *Service) BoardTasks(ctx context.Context, actor Actor, boardSlug string) (BoardView, error) {
	q, err := s.queueReader(ctx, actor)
	if err != nil {
		return BoardView{}, err
	}
	b, err := visibleBoard(ctx, s.store, q.me.ID, boardSlug)
	if err != nil {
		return BoardView{}, err
	}
	ts, err := s.store.BoardTasks(ctx, b.ID)
	if err != nil {
		return BoardView{}, err
	}
	v := BoardView{Board: b}
	for _, t := range ts {
		bt := BoardTask{Task: t, Driver: q.handles[t.DriverID]}
		finished := t.State == TaskDone || t.State == TaskAbandoned
		bt.Overdue = !finished && q.overdue(t.Due)
		steps, err := s.store.Steps(ctx, t.ID)
		if err != nil {
			return BoardView{}, err
		}
		bt.Progress = progressOf(steps)
		if t.State == TaskActive {
			if bt.Turn, err = s.taskTurn(ctx, t, steps, q.handles); err != nil {
				return BoardView{}, err
			}
		}
		v.Tasks = append(v.Tasks, bt)
	}
	group := map[string]int{TaskActive: 0, TaskOnHold: 1, TaskDone: 2, TaskAbandoned: 2}
	slices.SortStableFunc(v.Tasks, func(a, b BoardTask) int {
		x, y := a.Task, b.Task
		if c := cmp.Compare(group[x.State], group[y.State]); c != 0 {
			return c
		}
		if group[x.State] == 2 {
			return cmp.Or(y.UpdatedAt.Compare(x.UpdatedAt), cmp.Compare(y.ID, x.ID))
		}
		return cmp.Or(cmpDue(x.Due, y.Due), x.CreatedAt.Compare(y.CreatedAt), cmp.Compare(x.ID, y.ID))
	})
	return v, nil
}
