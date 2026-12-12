package domain

import (
	"context"
	"encoding/json"
	"time"

	"github.com/boivie/koll/internal/store"
)

// TaskView is task-level inspect: the Task Brief, the sections and a compact
// list of steps, without step descriptions.
type TaskView struct {
	Board     store.Board
	Task      store.Task
	Driver    string
	CreatedBy string
	Decisions []DecisionView
	Sections  []SectionView
	Attention []AttentionView // open items, oldest first
	Comments  []CommentView   // the most recent, oldest first
	Artifacts []ArtifactView  // the case file: on the task and on its steps, oldest first
}

// recentComments is how many comments task-level inspect shows: enough to
// catch up on, few enough to keep a heartbeat check cheap.
const recentComments = 20

// WaitView is a wait, current or past, with members resolved to handles.
type WaitView struct {
	ID         int64
	Flavor     string
	To         []string // an ask's targets: handles, human or agent
	WaitingOn  string
	Until      *time.Time
	Prompt     string // an ask's question, or a wait's note
	Answer     *string
	CreatedBy  string
	CreatedAt  time.Time
	ResolvedAt *time.Time
	ResolvedBy string     // "" when the clock ended it, or while it is current
	Due        *time.Time // an ask's: when it should be answered by

	// Turn: a wait step's or timer's turn started this wait, not a member.
	Turn bool
	// Look: a wait step's "not yet": CreatedBy looked at CreatedAt and it
	// had not happened. When they moved the due, DueBefore is what it was
	// and DueMoved what they moved it to.
	Look      bool
	DueBefore *time.Time
	DueMoved  *time.Time
}

// AttentionView is an open Attention item.
type AttentionView struct {
	ID         int64
	Member     string
	Step       string // the step's slug, or "" for the task as a whole
	ReasonKind string
	ReasonText string
	CreatedAt  time.Time
}

// DecisionView is one Decision.
type DecisionView struct {
	Key       string
	Value     string
	UpdatedBy string
	UpdatedAt time.Time
}

// SectionView is a section and its steps in order.
type SectionView struct {
	Slug  string
	Title string
	Steps []StepView
}

// StepView is a step with its owner, claimant, after links and fields
// resolved to names.
type StepView struct {
	Step       store.Step
	Section    string
	Owner      string // a handle, human, agent, or "" for nobody
	ClaimedBy  string
	FinishedBy string // who completed or dropped it
	CreatedBy  string
	After      []string // slugs of the steps it comes after
	Fields     []FieldView
	Wait       *WaitView // the current wait, while the step is waiting
	Overdue    bool      // a wait step past its due, still to happen
}

// FieldView is one of a step's fields.
type FieldView struct {
	Key      string
	Label    string
	Required bool
	Value    *string
	FilledBy string
	FilledAt *time.Time
}

// StepDetail is step-level inspect: the step in full, and the outcomes
// (state and fields) of the steps it comes after.
type StepDetail struct {
	Board     store.Board
	Task      store.Task
	Step      StepView
	After     []StepView
	Waits     []WaitView     // every wait the step has had, oldest first
	Artifacts []ArtifactView // the artifacts on the step, oldest first
	Rework    []ReworkStep   // its prepared rework
	// Instead are the slugs of the steps it was dropped in favour of
	// (koll drop --instead), while it is dropped.
	Instead []string
}

// plan is a task's plan, read for a view.
type plan struct {
	board    store.Board
	task     store.Task
	handles  map[int64]string
	sections []store.Section
	steps    []StepView
}

func (s *Service) readPlan(ctx context.Context, actor Actor, ref TaskRef) (plan, error) {
	id, ok := actor.MemberID()
	if !ok {
		return plan{}, Errorf(CodeNotFound, "no board %q among your boards", ref.Board)
	}
	r := s.store.Reader
	now := s.clock.Now()
	b, err := visibleBoard(ctx, r, id, ref.Board)
	if err != nil {
		return plan{}, err
	}
	t, err := r.TaskBySlug(ctx, b.ID, ref.Task)
	if err != nil {
		return plan{}, notFound(err, "no task %s/%s", ref.Board, ref.Task)
	}
	ms, err := r.Members(ctx)
	if err != nil {
		return plan{}, err
	}
	p := plan{board: b, task: t, handles: map[int64]string{}}
	for _, m := range ms {
		p.handles[m.ID] = m.Handle
	}
	if p.sections, err = r.Sections(ctx, t.ID); err != nil {
		return plan{}, err
	}
	steps, err := r.Steps(ctx, t.ID)
	if err != nil {
		return plan{}, err
	}
	links, err := r.AfterLinks(ctx, t.ID)
	if err != nil {
		return plan{}, err
	}
	fields, err := r.TaskFields(ctx, t.ID)
	if err != nil {
		return plan{}, err
	}
	slugOf := map[int64]string{}
	secSlug := map[int64]string{}
	for _, x := range p.sections {
		secSlug[x.ID] = x.Slug
	}
	for _, st := range steps {
		slugOf[st.ID] = st.Slug
	}
	after := map[int64][]string{}
	for _, l := range links {
		after[l.StepID] = append(after[l.StepID], slugOf[l.AfterID])
	}
	waits, err := r.CurrentWaits(ctx, t.ID)
	if err != nil {
		return plan{}, err
	}
	var starts map[int64]waitStart
	if len(waits) > 0 {
		if starts, err = waitStarts(ctx, r, t.ID, 0); err != nil {
			return plan{}, err
		}
	}
	waitOf := map[int64]*WaitView{}
	for _, w := range waits {
		wv, err := p.waitView(ctx, r, w)
		if err != nil {
			return plan{}, err
		}
		if h, ok := starts[w.ID]; ok {
			h.apply(&wv)
		}
		waitOf[w.StepID] = &wv
	}
	fieldsOf := map[int64][]FieldView{}
	for _, f := range fields {
		fieldsOf[f.StepID] = append(fieldsOf[f.StepID], FieldView{
			Key: f.Key, Label: f.Label, Required: f.Required, Value: f.Value,
			FilledBy: p.handles[f.FilledBy], FilledAt: f.FilledAt,
		})
	}
	for _, st := range steps {
		owner := st.OwnerKind
		if owner == "member" {
			owner = p.handles[st.OwnerMemberID]
		}
		p.steps = append(p.steps, StepView{
			Step: st, Section: secSlug[st.SectionID], Owner: owner, ClaimedBy: p.handles[st.ClaimedBy],
			FinishedBy: p.handles[st.FinishedBy],
			CreatedBy:  p.handles[st.CreatedBy], After: after[st.ID], Fields: fieldsOf[st.ID], Wait: waitOf[st.ID],
			Overdue: overdue(st, now),
		})
	}
	return p, nil
}

func (p plan) waitView(ctx context.Context, r store.Reader, w store.Wait) (WaitView, error) {
	v := WaitView{
		ID: w.ID, Flavor: w.Flavor, WaitingOn: w.WaitingOn, Until: w.Until, Prompt: w.Prompt, Answer: w.Answer,
		CreatedBy: p.handles[w.CreatedBy], CreatedAt: w.CreatedAt, ResolvedAt: w.ResolvedAt, ResolvedBy: p.handles[w.ResolvedBy],
		Due: w.Due,
	}
	if w.Flavor != FlavorAsk {
		return v, nil
	}
	ts, err := r.WaitTargets(ctx, w.ID)
	if err != nil {
		return WaitView{}, err
	}
	for _, t := range ts {
		if t.Pool != "" {
			v.To = append(v.To, t.Pool)
		} else {
			v.To = append(v.To, p.handles[t.MemberID])
		}
	}
	return v, nil
}

// TaskView answers task-level inspect for a task on one of the caller's
// boards.
func (s *Service) TaskView(ctx context.Context, actor Actor, ref TaskRef) (TaskView, error) {
	p, err := s.readPlan(ctx, actor, ref)
	if err != nil {
		return TaskView{}, err
	}
	v := TaskView{Board: p.board, Task: p.task, Driver: p.handles[p.task.DriverID], CreatedBy: p.handles[p.task.CreatedBy]}
	ds, err := s.store.Decisions(ctx, p.task.ID)
	if err != nil {
		return TaskView{}, err
	}
	for _, d := range ds {
		v.Decisions = append(v.Decisions, DecisionView{Key: d.Key, Value: d.Value, UpdatedBy: p.handles[d.UpdatedBy], UpdatedAt: d.UpdatedAt})
	}
	items, err := s.store.OpenAttention(ctx, p.task.ID)
	if err != nil {
		return TaskView{}, err
	}
	for _, a := range items {
		av := AttentionView{ID: a.ID, Member: p.handles[a.MemberID], ReasonKind: a.ReasonKind, ReasonText: a.ReasonText, CreatedAt: a.CreatedAt}
		for _, st := range p.steps {
			if st.Step.ID == a.StepID {
				av.Step = st.Step.Slug
			}
		}
		v.Attention = append(v.Attention, av)
	}
	cs, err := s.store.RecentComments(ctx, p.task.ID, recentComments)
	if err != nil {
		return TaskView{}, err
	}
	for _, cm := range cs {
		cv := CommentView{ID: cm.ID, Author: p.handles[cm.AuthorID], Body: cm.Body, CreatedAt: cm.CreatedAt}
		for _, st := range p.steps {
			if st.Step.ID == cm.StepID {
				cv.Step = st.Step.Slug
			}
		}
		v.Comments = append(v.Comments, cv)
	}
	if v.Artifacts, err = p.artifacts(ctx, s.store.Reader); err != nil {
		return TaskView{}, err
	}
	for _, x := range p.sections {
		sv := SectionView{Slug: x.Slug, Title: x.Title}
		for _, st := range p.steps {
			if st.Step.SectionID == x.ID {
				sv.Steps = append(sv.Steps, st)
			}
		}
		v.Sections = append(v.Sections, sv)
	}
	return v, nil
}

// StepDetail answers step-level inspect for a step of a task on one of the
// caller's boards.
func (s *Service) StepDetail(ctx context.Context, actor Actor, ref SectionRef) (StepDetail, error) {
	p, err := s.readPlan(ctx, actor, ref.task())
	if err != nil {
		return StepDetail{}, err
	}
	d := StepDetail{Board: p.board, Task: p.task}
	found := false
	for _, st := range p.steps {
		if st.Step.Slug == ref.Name {
			d.Step, found = st, true
		}
	}
	if !found {
		return StepDetail{}, Errorf(CodeNotFound, "task %s/%s has no step %q", ref.Board, ref.Task, ref.Name)
	}
	for _, a := range d.Step.After {
		for _, st := range p.steps {
			if st.Step.Slug == a {
				d.After = append(d.After, st)
			}
		}
	}
	ws, err := s.store.StepWaits(ctx, d.Step.Step.ID)
	if err != nil {
		return StepDetail{}, err
	}
	starts, err := waitStarts(ctx, s.store.Reader, p.task.ID, d.Step.Step.ID)
	if err != nil {
		return StepDetail{}, err
	}
	for _, w := range ws {
		wv, err := p.waitView(ctx, s.store.Reader, w)
		if err != nil {
			return StepDetail{}, err
		}
		if h, ok := starts[w.ID]; ok {
			h.apply(&wv)
		}
		d.Waits = append(d.Waits, wv)
	}
	all, err := p.artifacts(ctx, s.store.Reader)
	if err != nil {
		return StepDetail{}, err
	}
	for _, a := range all {
		if a.Step == ref.Name {
			d.Artifacts = append(d.Artifacts, a)
		}
	}
	if d.Rework, err = reworkOf(d.Step.Step); err != nil {
		return StepDetail{}, err
	}
	if d.Step.Step.State == StepDropped {
		xs, err := s.store.Replacements(ctx, p.task.ID)
		if err != nil {
			return StepDetail{}, err
		}
		for _, x := range xs {
			if x.StepID != d.Step.Step.ID {
				continue
			}
			for _, st := range p.steps {
				if st.Step.ID == x.ByID {
					d.Instead = append(d.Instead, st.Step.Slug)
				}
			}
		}
	}
	return d, nil
}

// waitStart is what history says about how one of a step's waits began.
type waitStart struct {
	turn      bool // the step's turn started it: by the clock
	look      bool // "not yet" on a wait step
	dueBefore *time.Time
	dueMoved  *time.Time
}

func (h waitStart) apply(v *WaitView) {
	v.Turn, v.Look = h.turn, h.look
	if h.look {
		v.DueBefore, v.DueMoved = h.dueBefore, h.dueMoved
	}
}

// waitStarts reads, by wait id, how a step's waits began (a task's, for
// stepID 0): which its turn
// started and which were a look's "not yet", with any due it moved. The
// waits themselves keep only who made them and when.
func waitStarts(ctx context.Context, r store.Reader, taskID, stepID int64) (map[int64]waitStart, error) {
	rows, err := r.WaitHistory(ctx, taskID, stepID)
	if err != nil {
		return nil, err
	}
	out := map[int64]waitStart{}
	for _, row := range rows {
		var d map[string]any
		if err := json.Unmarshal(row.Data, &d); err != nil {
			return nil, err
		}
		id, ok := d["wait_id"].(float64)
		if !ok {
			continue
		}
		var h waitStart
		switch row.Kind {
		case "step.wait_started":
			h.turn = !row.ActorID.Valid
		case "step.looked":
			h.look = true
			if before := dataStr(d, "due_before"); before != "" || d["due_before"] != nil {
				h.dueBefore, h.dueMoved = parseDataTime(before), parseDataTime(dataStr(d, "due"))
			}
		}
		out[int64(id)] = h
	}
	return out, nil
}

func parseDataTime(s string) *time.Time {
	t, err := store.ParseTime(s)
	if err != nil {
		return nil
	}
	return &t
}
