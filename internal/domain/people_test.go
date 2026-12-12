package domain

import "testing"

func TestTaskPeople(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	add := func(title, owner string) SectionRef {
		t.Helper()
		sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: title, Owner: owner})
		w.must(err)
		return SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
	}
	buy := add("Buy paint", "pm")
	mix := add("Mix", KindAgent)

	people := func() map[string]TaskPerson {
		t.Helper()
		ps, err := w.s.TaskPeople(w.ctx, w.victor, ref)
		w.must(err)
		out := map[string]TaskPerson{}
		for i, p := range ps {
			if i == 0 && p.Handle != "victor" {
				t.Fatalf("the driver is not first: %+v", ps)
			}
			out[p.Handle] = p
		}
		if len(out) != len(ps) {
			t.Fatalf("someone twice: %+v", ps)
		}
		return out
	}

	// victor drove and wrote everything; pm owns a step it has not touched;
	// the step for any agent names no one.
	ps := people()
	if v := ps["victor"]; !v.Driver || v.Changes == 0 || v.LastChangeAt == nil || v.OpenSteps != 0 {
		t.Fatalf("victor %+v", v)
	}
	if p := ps["pm"]; p.OpenSteps != 1 || p.Changes != 0 || len(ps) != 2 {
		t.Fatalf("people %+v", ps)
	}

	// Holding the pool's step is a second step to do; asking victor makes
	// him asked; finishing a step takes it off.
	w.must(w.s.ClaimStep(w.ctx, w.pm, mix))
	w.must(w.s.AskStep(w.ctx, w.pm, buy, Ask{To: []string{"victor"}, Prompt: "Which colour?"}))
	ps = people()
	if p := ps["pm"]; p.OpenSteps != 2 || p.Changes != 2 {
		t.Fatalf("pm after claiming and asking %+v", p)
	}
	if !ps["victor"].Asked {
		t.Fatalf("victor not asked %+v", ps["victor"])
	}
	w.must(w.s.CompleteStep(w.ctx, w.pm, mix, nil))
	if p := people()["pm"]; p.OpenSteps != 1 {
		t.Fatalf("pm after completing %+v", p)
	}

	// Someone asked to look is involved, though they have done nothing.
	w.must(w.s.SetBoardMember(w.ctx, OperatorActor(), "house", "eva", true))
	w.must(w.s.AddAttention(w.ctx, w.victor, ref, "eva", "", "have a look"))
	if e := people()["eva"]; !e.AskedToLook || e.Changes != 0 {
		t.Fatalf("eva %+v", e)
	}
}
