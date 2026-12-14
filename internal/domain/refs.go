package domain

import (
	"context"
	"errors"
	"strings"

	"github.com/boivie/koll/internal/slug"
	"github.com/boivie/koll/internal/store"
)

// What a reference names.
const (
	RefTask    = "task"
	RefStep    = "step"
	RefSection = "section"
	// RefGroup is a group of steps. Where a step is wanted, one is refused,
	// naming where its turn is.
	RefGroup = "group"
	// RefAny accepts a task, a step, a section or a group.
	RefAny = "any"
)

// Ref is a resolved reference: a task, or a step or section of it.
type Ref struct {
	Kind  string // RefTask, RefStep, RefSection or RefGroup
	Board string
	Task  string
	Name  string // the step's, section's or group's slug; "" for a task
}

// Path is the reference's full slug path.
func (r Ref) Path() string {
	p := r.Board + "/" + r.Task
	if r.Name != "" {
		p += "/" + r.Name
	}
	return p
}

// Resolve turns a reference into its full path. Full paths are
// board/task and board/task/name. A short one leaves out the board (task, or
// task/name) and resolves when exactly one thing on the caller's boards
// matches; more than one is refused with every candidate listed. want is
// RefTask, RefStep, RefSection, RefGroup or RefAny. A group named where a
// step is wanted is refused, naming where its turn is.
func (s *Service) Resolve(ctx context.Context, actor Actor, ref, want string) (Ref, error) {
	id, ok := actor.MemberID()
	if !ok {
		return Ref{}, Errorf(CodeUnauthenticated, "not signed in")
	}
	switch want {
	case RefTask, RefStep, RefSection, RefGroup, RefAny:
	default:
		return Ref{}, Errorf(CodeInvalid, "kind %q: want task, step, section, group or any", want)
	}
	parts := strings.Split(strings.Trim(strings.TrimSpace(ref), "/"), "/")
	for _, p := range parts {
		if !slug.Valid(p) {
			return Ref{}, Errorf(CodeInvalid, "reference %q: write it as board/task or board/task/step, with slugs (lowercase letters, digits and hyphens)", ref)
		}
	}
	wantTask := want == RefTask || want == RefAny
	wantItem := want != RefTask
	var found []Ref
	var notStep *Error // a group named where a step is wanted
	addTask := func(board, task string) error {
		b, err := visibleBoard(ctx, s.store, id, board)
		if err != nil {
			return ignoreNotFound(err)
		}
		if _, err := s.store.TaskBySlug(ctx, b.ID, task); err != nil {
			return ignoreNotFound(err)
		}
		found = append(found, Ref{Kind: RefTask, Board: board, Task: task})
		return nil
	}
	addItem := func(b store.Board, t store.Task, name string) error {
		kind, err := s.itemKind(ctx, t.ID, name)
		if err != nil || kind == "" {
			return err
		}
		if kind == RefGroup && want == RefStep {
			notStep, err = s.groupNotAStep(ctx, b, t, name)
			return err
		}
		if want == RefAny || want == kind {
			found = append(found, Ref{Kind: kind, Board: b.Slug, Task: t.Slug, Name: name})
		}
		return nil
	}
	// tasksNamed lists the tasks with this slug on the caller's boards.
	tasksNamed := func(task string) ([]store.Task, map[int64]store.Board, error) {
		ts, err := s.store.TasksWithSlugFor(ctx, id, task)
		if err != nil {
			return nil, nil, err
		}
		boards := map[int64]store.Board{}
		bs, err := s.store.BoardsOf(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		for _, b := range bs {
			boards[b.ID] = b
		}
		return ts, boards, nil
	}
	var err error
	switch len(parts) {
	case 1:
		if wantTask {
			ts, boards, e := tasksNamed(parts[0])
			if err = e; err == nil {
				for _, t := range ts {
					found = append(found, Ref{Kind: RefTask, Board: boards[t.BoardID].Slug, Task: t.Slug})
				}
			}
		}
	case 2:
		if wantTask {
			err = addTask(parts[0], parts[1])
		}
		if err == nil && wantItem {
			ts, boards, e := tasksNamed(parts[0])
			if err = e; err == nil {
				for _, t := range ts {
					if err = addItem(boards[t.BoardID], t, parts[1]); err != nil {
						break
					}
				}
			}
		}
	case 3:
		if wantItem {
			b, e := visibleBoard(ctx, s.store, id, parts[0])
			if err = ignoreNotFound(e); e == nil {
				t, e := s.store.TaskBySlug(ctx, b.ID, parts[1])
				if err = ignoreNotFound(e); e == nil {
					err = addItem(b, t, parts[2])
				}
			}
		}
	}
	if err != nil {
		return Ref{}, err
	}
	switch len(found) {
	case 0:
		if notStep != nil {
			return Ref{}, notStep
		}
		what := map[string]string{RefTask: "task", RefStep: "step", RefSection: "section", RefGroup: "group", RefAny: "task or step"}[want]
		if want == RefAny && len(parts) == 3 {
			what = "step or group"
		}
		return Ref{}, Errorf(CodeNotFound, "no %s %q on your boards", what, ref)
	case 1:
		return found[0], nil
	}
	paths := make([]string, len(found))
	for i, f := range found {
		paths[i] = f.Path()
	}
	e := Errorf(CodeInvalid, "%q is ambiguous; use the full path: %s", ref, strings.Join(paths, ", "))
	e.Details.Candidates = paths
	return Ref{}, e
}

// groupNotAStep is the refusal of group name of task t where a step is
// wanted.
func (s *Service) groupNotAStep(ctx context.Context, b store.Board, t store.Task, name string) (*Error, error) {
	gs, err := s.store.Groups(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	steps, err := s.store.Steps(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	rs, err := loadRounds(ctx, s.store.Reader, t.ID)
	if err != nil {
		return nil, err
	}
	path := func(sl string) string { return b.Slug + "/" + t.Slug + "/" + sl }
	for _, g := range gs {
		if g.Slug == name {
			return groupNotAStep(path, g, steps, rs), nil
		}
	}
	return nil, nil
}

// itemKind says whether name is a step, a group or a section of the task,
// or "".
func (s *Service) itemKind(ctx context.Context, taskID int64, name string) (string, error) {
	if _, err := s.store.StepBySlug(ctx, taskID, name); err == nil {
		return RefStep, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return "", err
	}
	secs, err := s.store.Sections(ctx, taskID)
	if err != nil {
		return "", err
	}
	for _, x := range secs {
		if x.Slug == name {
			return RefSection, nil
		}
	}
	gs, err := s.store.Groups(ctx, taskID)
	if err != nil {
		return "", err
	}
	for _, g := range gs {
		if g.Slug == name {
			return RefGroup, nil
		}
	}
	return "", nil
}

func ignoreNotFound(err error) error {
	if e, ok := AsError(err); ok && e.Code == CodeNotFound {
		return nil
	}
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}
