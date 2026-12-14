package domain

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/boivie/koll/internal/store"
)

// QueueItem is one thing that is a member's turn: a step they hold, a ready
// step for them, an ask for them, or an Attention item.
type QueueItem struct {
	Kind      string // running, ready, ask, attention
	Board     string
	Task      string // the task's slug
	TaskTitle string
	Step      string // the step's slug; "" for an item about the task as a whole
	StepTitle string
	StepKind  string     // ready: work, or wait when it is the owner's turn to look
	Due       *time.Time // the step's due, else the task's
	Overdue   bool
	Since     time.Time // when it became the member's: claimed, created, asked, added
	Reason    string    // why it is theirs, in a few words

	Owner         string // ready: a handle, human, agent, or ""
	AskedBy       string // ask
	Prompt        string // ask
	WaitID        int64  // ask
	AttentionID   int64  // attention
	AttentionKind string // attention
	AttentionText string // attention

	// running: the live task session holding the step, by label, and
	// whether it is the session the queue was read in. Empty when the step
	// was claimed in no session or in one that has ended: then it is to be
	// resumed.
	Session     string
	ThisSession bool

	// running and ready: the round the step is in, if any.
	Round *RoundView

	// running, ready and ask: the group the step is in, by slug and title;
	// "" for none. Its description is the spec the step is a part of.
	Group      string
	GroupTitle string
}

// Queue kinds.
const (
	QueueRunning   = "running"
	QueueReady     = "ready"
	QueueAsk       = "ask"
	QueueAttention = "attention"
	QueueWait      = "wait"
)

// queueReader is who a query is for and the handles it names people by.
type queueReader struct {
	me      Member
	handles map[int64]string
	now     time.Time
}

func (s *Service) queueReader(ctx context.Context, actor Actor) (queueReader, error) {
	id, ok := actor.MemberID()
	if !ok {
		return queueReader{}, Errorf(CodeUnauthenticated, "not signed in")
	}
	me, err := s.store.MemberByID(ctx, id)
	if err != nil {
		return queueReader{}, notFound(err, "no member with id %d", id)
	}
	ms, err := s.store.Members(ctx)
	if err != nil {
		return queueReader{}, err
	}
	q := queueReader{me: me, handles: map[int64]string{}, now: s.clock.Now().UTC()}
	for _, m := range ms {
		q.handles[m.ID] = m.Handle
	}
	return q, nil
}

func (q queueReader) overdue(due *time.Time) bool { return due != nil && due.Before(q.now) }

// Queue is what is the caller's turn now, across their boards: `next` for
// agents and Needs me for humans. It is the union of the steps they hold,
// the ready steps owned by them, their pool or (for agents) nobody, the
// current asks for them or their pool, and their open Attention items, all
// on active tasks. The steps they hold come first; the rest is ordered by
// due date (dated items first, earliest first), then by age, oldest first.
//
// Read in a task session it is that task's items alone, and a session-only
// token reads it only in one. A step held under a live session is that
// session's to work, not to resume; one held under an ended session, or
// none, is to be resumed.
func (s *Service) Queue(ctx context.Context, actor Actor) ([]QueueItem, error) {
	q, err := s.queueReader(ctx, actor)
	if err != nil {
		return nil, err
	}
	var taskID int64
	session, inSession := actor.Session()
	if inSession {
		if _, err := liveSession(ctx, s.store.Reader, q.me.ID, session); err != nil {
			return nil, err
		}
		x, err := s.store.TaskSessionByID(ctx, session)
		if err != nil {
			return nil, err
		}
		taskID = x.TaskID
	} else if actor.sessionOnly {
		return nil, Errorf(CodeNoSession,
			"your token works only in a task session: run koll session start <task> in the directory you work on it from, then koll next there")
	}
	rows, err := s.store.Queue(ctx, q.me.ID, q.me.Kind, q.me.Kind == KindAgent, taskID)
	if err != nil {
		return nil, err
	}
	out := make([]QueueItem, 0, len(rows))
	for _, r := range rows {
		it := QueueItem{
			Kind: r.Kind, Board: r.BoardSlug, Task: r.TaskSlug, TaskTitle: r.TaskTitle,
			Step: r.StepSlug, StepTitle: r.StepTitle, Due: r.StepDue, Since: r.Since,
		}
		if it.Due == nil {
			it.Due = r.TaskDue
		}
		it.Overdue = q.overdue(it.Due)
		switch r.Kind {
		case QueueRunning:
			switch {
			case r.SessionID == 0 || !r.SessionLive:
				it.Reason = "running, claimed by you: resume it"
			case r.SessionID == session:
				it.Session, it.ThisSession = sessionLabel(r.SessionID, r.SessionLabel), true
				it.Reason = "running in this session"
			default:
				it.Session = sessionLabel(r.SessionID, r.SessionLabel)
				it.Reason = "running in session " + sessionName(r.SessionID, r.SessionLabel)
			}
		case QueueReady:
			it.Owner, it.StepKind = r.OwnerKind, r.StepKind
			switch {
			case r.OwnerKind == "member":
				it.Owner = q.handles[r.OwnerMemberID]
				it.Reason = "ready, yours"
			case r.OwnerKind == "":
				it.Reason = "ready, unassigned"
			default:
				it.Reason = "ready, for any " + r.OwnerKind
			}
			if r.StepKind == StepKindWait {
				// A ready wait step is its owner's turn to look.
				it.Reason = "look, " + strings.TrimPrefix(it.Reason, "ready, ") + ": did it happen?"
			}
		}
		if r.GroupSlug != "" && (r.Kind == QueueRunning || r.Kind == QueueReady) {
			// The step is a part of something: its group says what.
			it.Group, it.GroupTitle = r.GroupSlug, r.GroupTitle
			it.Reason += fmt.Sprintf("; in %s (%s)", r.GroupSlug, r.GroupTitle)
		}
		if x := r.Round; x.Number > 0 && (r.Kind == QueueRunning || r.Kind == QueueReady) {
			it.Round = &RoundView{Gate: x.Gate, Number: x.Number, By: q.handles[x.By], Note: x.Note, CommentID: x.CommentID}
			if x.At != nil {
				it.Round.At = *x.At
			}
			// Rework is read with the no that brought it: what came back.
			it.Reason += fmt.Sprintf("; round %d after %s came back no: %s", x.Number, x.Gate, noteLine(x.Note))
		}
		switch r.Kind {
		case QueueAsk:
			it.AskedBy, it.Prompt, it.WaitID = q.handles[r.Wait.CreatedBy], r.Wait.Prompt, r.Wait.ID
			it.Group, it.GroupTitle = r.GroupSlug, r.GroupTitle
			it.Reason = "asked by " + it.AskedBy
			if r.Wait.Due != nil {
				// An ask is due when it should be answered by.
				it.Due, it.Overdue = r.Wait.Due, q.overdue(r.Wait.Due)
			}
		case QueueAttention:
			a := r.Attention
			it.AttentionID, it.AttentionKind, it.AttentionText = a.ID, a.ReasonKind, a.ReasonText
			it.Reason = "attention (" + a.ReasonKind + ")"
			if a.ReasonText != "" {
				it.Reason += ": " + a.ReasonText
			}
		}
		out = append(out, it)
	}
	slices.SortStableFunc(out, func(a, b QueueItem) int {
		// A step the member holds comes first whatever its date: seeing one
		// on check-in means an earlier run stopped, and it is resumed before
		// anything new is started.
		if c := cmp.Compare(min(kindOrder[a.Kind], 1), min(kindOrder[b.Kind], 1)); c != 0 {
			return c
		}
		if c := cmpDue(a.Due, b.Due); c != 0 {
			return c
		}
		if c := a.Since.Compare(b.Since); c != 0 {
			return c
		}
		return cmp.Or(cmp.Compare(a.path(), b.path()), cmp.Compare(kindOrder[a.Kind], kindOrder[b.Kind]))
	})
	return out, nil
}

var kindOrder = map[string]int{QueueRunning: 0, QueueAsk: 1, QueueReady: 2, QueueAttention: 3}

func (it QueueItem) path() string {
	p := it.Board + "/" + it.Task
	if it.Step != "" {
		p += "/" + it.Step
	}
	return p
}

// cmpDue orders dated before undated, then earliest first.
func cmpDue(a, b *time.Time) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	return a.Compare(*b)
}

// WaitingItem is something in flight outside the caller's hands: a wait
// step or timer waiting, an ask for someone else, or a step someone else
// holds.
type WaitingItem struct {
	Kind      string // wait, ask, running
	Board     string
	Task      string
	TaskTitle string
	Step      string
	StepTitle string
	StepKind  string // wait: a wait step or a timer
	Due       *time.Time
	Overdue   bool
	Since     time.Time  // when the wait began, the look came, or the claim
	Owner     string     // wait and ask: whom the step is for, a handle or pool; "" for nobody
	StartedAt *time.Time // wait: when the step's turn came
	LookDue   bool       // wait: a wait step whose look has come; it has no current wait
	Params    Params     // wait and ask: the step's, what a watcher reads to know what to watch

	WaitID    int64      // wait and ask
	WaitingOn string     // wait
	Until     *time.Time // wait: the next look, or a timer's due
	To        []string   // ask: handles and pools
	AskedBy   string     // ask, and who started a wait
	ClaimedBy string     // running
}

// Waiting is the radar across the caller's boards: the wait steps and
// timers, by next look, then the asks for neither the caller nor their
// pool, by due, then the steps others hold, oldest first, all on active
// tasks. A wait step whose look has come stays on it, the look's time
// passed (so first), whoever owns it: it still waits on the outside world,
// and past its due it is what the radar's late items are. That look is in
// its owner's Queue too. With mine it is only the wait steps the caller
// owns, waiting or due a look: what a watcher reads when it starts.
func (s *Service) Waiting(ctx context.Context, actor Actor, mine bool) ([]WaitingItem, error) {
	q, err := s.queueReader(ctx, actor)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.Waiting(ctx, q.me.ID, q.me.Kind, mine)
	if err != nil {
		return nil, err
	}
	out := make([]WaitingItem, 0, len(rows))
	for _, r := range rows {
		it := WaitingItem{
			Kind: r.Kind, Board: r.BoardSlug, Task: r.TaskSlug, TaskTitle: r.TaskTitle,
			Step: r.StepSlug, StepTitle: r.StepTitle, Due: r.StepDue, Since: r.Since,
		}
		if it.Due == nil {
			it.Due = r.TaskDue
		}
		it.Overdue = q.overdue(it.Due)
		switch r.Kind {
		case QueueWait, QueueAsk:
			it.StepKind, it.StartedAt, it.LookDue = r.StepKind, r.StartedAt, r.LookDue
			it.WaitID, it.WaitingOn, it.Until, it.AskedBy = r.Wait.ID, r.Wait.WaitingOn, r.Wait.Until, q.handles[r.Wait.CreatedBy]
			it.Owner = r.OwnerKind
			if r.OwnerKind == "member" {
				it.Owner = q.handles[r.OwnerMemberID]
			}
			if it.Params, err = paramsOf(store.Step{ID: r.Wait.StepID, Params: r.StepParams}); err != nil {
				return nil, err
			}
			if r.Kind == QueueAsk {
				ts, err := s.store.WaitTargets(ctx, r.Wait.ID)
				if err != nil {
					return nil, err
				}
				it.To = targetNames(ts, q.handles)
				if r.Wait.Due != nil {
					it.Due, it.Overdue = r.Wait.Due, q.overdue(r.Wait.Due)
				}
			}
		case QueueRunning:
			it.ClaimedBy = q.handles[r.ClaimedBy]
		}
		out = append(out, it)
	}
	group := map[string]int{QueueWait: 0, QueueAsk: 1, QueueRunning: 2}
	slices.SortStableFunc(out, func(a, b WaitingItem) int {
		if c := cmp.Compare(group[a.Kind], group[b.Kind]); c != 0 {
			return c
		}
		if c := cmpDue(a.when(), b.when()); c != 0 {
			return c
		}
		if c := a.Since.Compare(b.Since); c != 0 {
			return c
		}
		return cmp.Compare(a.Board+"/"+a.Task+"/"+a.Step, b.Board+"/"+b.Task+"/"+b.Step)
	})
	return out, nil
}

// when is what Waiting orders an item by within its group: a wait's next
// look (when it came, for one due now), an ask's due; a held step by age
// alone.
func (it WaitingItem) when() *time.Time {
	switch {
	case it.LookDue:
		return &it.Since
	case it.Kind == QueueWait:
		return it.Until
	case it.Kind == QueueAsk:
		return it.Due
	}
	return nil
}

func targetNames(ts []store.WaitTarget, handles map[int64]string) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		if t.Pool != "" {
			out = append(out, t.Pool)
		} else {
			out = append(out, handles[t.MemberID])
		}
	}
	return out
}

// HistoryView is a history entry as a reader sees it.
type HistoryView struct {
	ID        int64
	At        time.Time
	Kind      string
	Actor     string // "" when the clock made the change
	ActorKind string
	Board     string
	Task      string // the task's slug
	TaskTitle string
	Step      string // the step's path, when the entry is about one
	Reason    string
	Text      string // what happened, in one line (see describe)
	// HumanOwnedByAgent flags an agent's change to a step a human owns.
	HumanOwnedByAgent bool
	Data              map[string]any
}

func historyView(r store.HistoryRow, boards map[int64]string, handles map[int64]string) (HistoryView, error) {
	v := HistoryView{ID: r.ID, At: r.At, Kind: r.Kind, Reason: r.Reason, Board: boards[r.BoardID]}
	if err := json.Unmarshal(r.Data, &v.Data); err != nil {
		return HistoryView{}, err
	}
	str := func(k string) string {
		s, _ := v.Data[k].(string)
		return s
	}
	if r.ActorID.Valid {
		v.Actor = handles[r.ActorID.V]
		v.ActorKind = str("actor_kind")
	}
	v.TaskTitle, v.Step = str("task_title"), str("step")
	if t := str("task"); len(t) > len(v.Board)+1 {
		v.Task = t[len(v.Board)+1:]
	}
	v.HumanOwnedByAgent, _ = v.Data["human_owned_by_agent"].(bool)
	v.Text = describe(r.Kind, v.Data)
	return v, nil
}

// boardSlugs maps every board's id to its slug.
func (s *Service) boardSlugs(ctx context.Context) (map[int64]string, error) {
	bs, err := s.store.Boards(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(bs))
	for _, b := range bs {
		out[b.ID] = b.Slug
	}
	return out, nil
}

// SinceTask is a task's entries in "since you last looked".
type SinceTask struct {
	Board     string
	Task      string
	TaskTitle string
	Entries   []HistoryView
}

// SinceView is "since you last looked": what changed on the caller's boards
// after their cursor, grouped by task.
type SinceView struct {
	Cursor int64 // how far the caller had marked as seen
	// LastID is the newest entry this page went through, shown or not: what
	// to mark as seen once the page has been shown.
	LastID int64
	More   bool // entries after LastID did not fit in this page
	Tasks  []SinceTask
}

// Since limits.
const (
	DefaultSinceLimit = 200
	MaxSinceLimit     = 1000
)

// sinceSkips are the entries "since you last looked" leaves out: derived
// bookkeeping whose substance another entry or Needs me already shows.
var sinceSkips = map[string]bool{"step.ready": true, "attention.cleared": true, "attention.moved": true}

// Since reads up to limit history entries after the caller's cursor on the
// boards they are on, oldest first, leaving out their own changes and
// bookkeeping (sinceSkips), grouped by task in the order each task first
// appears. Reading moves nothing: the cursor moves with MarkSeen.
func (s *Service) Since(ctx context.Context, actor Actor, limit int) (SinceView, error) {
	q, err := s.queueReader(ctx, actor)
	if err != nil {
		return SinceView{}, err
	}
	if limit <= 0 {
		limit = DefaultSinceLimit
	}
	limit = min(limit, MaxSinceLimit)
	cursor, err := s.store.Cursor(ctx, q.me.ID)
	if err != nil {
		return SinceView{}, err
	}
	rows, err := s.store.HistorySince(ctx, q.me.ID, cursor, limit+1)
	if err != nil {
		return SinceView{}, err
	}
	v := SinceView{Cursor: cursor, LastID: cursor}
	if len(rows) > limit {
		rows, v.More = rows[:limit], true
	}
	boards, err := s.boardSlugs(ctx)
	if err != nil {
		return SinceView{}, err
	}
	at := map[int64]int{}
	for _, r := range rows {
		v.LastID = r.ID
		if sinceSkips[r.Kind] || (r.ActorID.Valid && r.ActorID.V == q.me.ID) {
			continue
		}
		hv, err := historyView(r, boards, q.handles)
		if err != nil {
			return SinceView{}, err
		}
		i, ok := at[r.TaskID]
		if !ok {
			i = len(v.Tasks)
			at[r.TaskID] = i
			v.Tasks = append(v.Tasks, SinceTask{Board: hv.Board, Task: hv.Task})
		}
		// The newest title, since a task can be renamed in between.
		v.Tasks[i].TaskTitle = hv.TaskTitle
		v.Tasks[i].Entries = append(v.Tasks[i].Entries, hv)
	}
	return v, nil
}

// MarkSeen moves the caller's "since you last looked" cursor up to a history
// id, the LastID of what they were shown. It never moves back, so marking
// an older page seen again is harmless.
func (s *Service) MarkSeen(ctx context.Context, actor Actor, upTo int64) (int64, error) {
	var cursor int64
	_, err := s.run(ctx, actor, func(c *cmd) error {
		me, err := c.caller()
		if err != nil {
			return err
		}
		last, err := c.tx.LastHistoryID(c.ctx)
		if err != nil {
			return err
		}
		if upTo < 0 || upTo > last {
			return Errorf(CodeInvalid, "no history entry %d: mark as seen the last_id you were shown", upTo)
		}
		if err := c.tx.SetCursor(c.ctx, me.ID, upTo); err != nil {
			return err
		}
		cursor, err = c.tx.Cursor(c.ctx, me.ID)
		return err
	})
	return cursor, err
}

// TaskHistoryView is a page of a task's activity log.
type TaskHistoryView struct {
	Board   Board
	Task    store.Task
	Entries []HistoryView // oldest first
	// Before is what to pass for the next older page; 0 when there is none.
	Before int64
}

// Task history limits.
const (
	DefaultHistoryLimit = 50
	MaxHistoryLimit     = 500
)

// TaskHistory is a page of a task's history: up to limit of its newest
// entries before id `before` (0 for the newest), oldest first, so a reader
// pages back from now.
func (s *Service) TaskHistory(ctx context.Context, actor Actor, ref TaskRef, before int64, limit int) (TaskHistoryView, error) {
	q, err := s.queueReader(ctx, actor)
	if err != nil {
		return TaskHistoryView{}, err
	}
	b, err := visibleBoard(ctx, s.store, q.me.ID, ref.Board)
	if err != nil {
		return TaskHistoryView{}, err
	}
	t, err := s.store.TaskBySlug(ctx, b.ID, ref.Task)
	if err != nil {
		return TaskHistoryView{}, notFound(err, "no task %s/%s", ref.Board, ref.Task)
	}
	if limit <= 0 {
		limit = DefaultHistoryLimit
	}
	limit = min(limit, MaxHistoryLimit)
	rows, err := s.store.TaskHistory(ctx, t.ID, before, limit+1)
	if err != nil {
		return TaskHistoryView{}, err
	}
	v := TaskHistoryView{Board: b, Task: t}
	if len(rows) > limit {
		rows = rows[:limit]
		v.Before = rows[len(rows)-1].ID
	}
	boards := map[int64]string{b.ID: b.Slug}
	for i := len(rows) - 1; i >= 0; i-- {
		hv, err := historyView(rows[i], boards, q.handles)
		if err != nil {
			return TaskHistoryView{}, err
		}
		v.Entries = append(v.Entries, hv)
	}
	return v, nil
}
