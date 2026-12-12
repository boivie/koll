package domain

import (
	"cmp"
	"context"
	"slices"
	"time"
)

// TaskPerson is a member involved in a task: its driver, a member with work
// on it still to do, a question on it to answer or an open Attention item on
// it, one in a session on it, or one who has changed anything on it.
type TaskPerson struct {
	Handle string
	Driver bool
	// OpenSteps are the steps not done or dropped that it owns by name, or
	// holds.
	OpenSteps int
	// Asked: an open question on one of the task's steps is for it by name.
	Asked bool
	// AskedToLook: it has an open Attention item on the task.
	AskedToLook bool
	// InSession: it has a live task session on the task.
	InSession bool
	// Changes are the task's history entries it made; LastChangeAt is the
	// newest one's time.
	Changes      int
	LastChangeAt *time.Time
}

// TaskPeople lists who is involved in a task: the driver first, then those
// with steps to do, questions to answer or something to look at, then the
// rest, the most recently active first. Pools (any human, any agent) are no one in particular, and
// are left out.
func (s *Service) TaskPeople(ctx context.Context, actor Actor, ref TaskRef) ([]TaskPerson, error) {
	p, err := s.readPlan(ctx, actor, ref)
	if err != nil {
		return nil, err
	}
	people := map[string]*TaskPerson{}
	person := func(handle string) *TaskPerson {
		if handle == "" || handle == KindHuman || handle == KindAgent {
			return nil
		}
		if people[handle] == nil {
			people[handle] = &TaskPerson{Handle: handle}
		}
		return people[handle]
	}
	if d := person(p.handles[p.task.DriverID]); d != nil {
		d.Driver = true
	}
	for _, st := range p.steps {
		if st.Step.State == StepDone || st.Step.State == StepDropped {
			continue
		}
		for _, h := range uniq(st.Owner, st.ClaimedBy) {
			if x := person(h); x != nil {
				x.OpenSteps++
			}
		}
		if st.Wait != nil && st.Wait.Flavor == FlavorAsk {
			for _, h := range st.Wait.To {
				if x := person(h); x != nil {
					x.Asked = true
				}
			}
		}
	}
	items, err := s.store.OpenAttention(ctx, p.task.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range items {
		if x := person(p.handles[a.MemberID]); x != nil {
			x.AskedToLook = true
		}
	}
	sessions, err := s.store.LiveTaskSessions(ctx, p.task.ID)
	if err != nil {
		return nil, err
	}
	for _, x := range sessions {
		if y := person(x.MemberHandle); y != nil {
			y.InSession = true
		}
	}
	actors, err := s.store.TaskActors(ctx, p.task.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range actors {
		if x := person(p.handles[a.MemberID]); x != nil {
			last := a.LastAt
			x.Changes, x.LastChangeAt = a.Changes, &last
		}
	}

	out := make([]TaskPerson, 0, len(people))
	for _, x := range people {
		out = append(out, *x)
	}
	rank := func(x TaskPerson) int {
		switch {
		case x.Driver:
			return 0
		case x.OpenSteps > 0 || x.Asked || x.AskedToLook:
			return 1
		}
		return 2
	}
	slices.SortFunc(out, func(a, b TaskPerson) int {
		if c := cmp.Compare(rank(a), rank(b)); c != 0 {
			return c
		}
		var at, bt time.Time
		if a.LastChangeAt != nil {
			at = *a.LastChangeAt
		}
		if b.LastChangeAt != nil {
			bt = *b.LastChangeAt
		}
		if c := bt.Compare(at); c != 0 {
			return c
		}
		return cmp.Compare(a.Handle, b.Handle)
	})
	return out, nil
}

// uniq is the non-empty handles given, each once.
func uniq(hs ...string) []string {
	var out []string
	for _, h := range hs {
		if h != "" && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}
