package domain

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"
)

// checkQueues checks the queues against the tasks' state: every ready
// step, held step, current ask and open Attention item of an active task is
// in the queue of everyone it is for, every queue item is backed by such a
// thing, and whose-turn says something about every active task.
func (w *world) checkQueues(tasks []TaskRef, members map[string]Actor, when string) {
	w.t.Helper()
	type key struct{ kind, path string }
	got := map[string]map[key]bool{}
	kinds := map[string]string{}
	for h, a := range members {
		items, err := w.s.Queue(w.ctx, a)
		w.must(err)
		got[h] = map[key]bool{}
		for _, it := range items {
			got[h][key{it.Kind, it.path()}] = true
		}
		me, err := w.s.Me(w.ctx, a)
		w.must(err)
		kinds[h] = me.Kind
	}
	want := map[string]map[key]bool{}
	expect := func(who string, k key) {
		for h := range members {
			if h == who || kinds[h] == who || (who == "" && kinds[h] == KindAgent) {
				if want[h] == nil {
					want[h] = map[key]bool{}
				}
				want[h][k] = true
			}
		}
	}
	for _, ref := range tasks {
		v := w.view(ref)
		path := ref.Board + "/" + ref.Task
		if v.Task.State != TaskActive {
			continue
		}
		for _, sec := range v.Sections {
			for _, st := range sec.Steps {
				p := path + "/" + st.Step.Slug
				switch {
				case st.Step.Ready:
					expect(st.Owner, key{QueueReady, p})
				case st.Step.State == StepRunning:
					expect(st.ClaimedBy, key{QueueRunning, p})
				case st.Wait != nil && st.Wait.Flavor == FlavorAsk:
					for _, to := range st.Wait.To {
						expect(to, key{QueueAsk, p})
					}
				}
			}
		}
		for _, a := range v.Attention {
			p := path
			if a.Step != "" {
				p += "/" + a.Step
			}
			expect(a.Member, key{QueueAttention, p})
		}
		steps, err := w.s.store.Steps(w.ctx, v.Task.ID)
		w.must(err)
		turn, err := w.s.taskTurn(w.ctx, v.Task, steps, map[int64]string{})
		w.must(err)
		if len(turn.Needs) == 0 && len(turn.Running) == 0 && len(turn.Waiting) == 0 && !turn.Unattended {
			w.t.Fatalf("%s: whose turn says nothing about active task %s", when, path)
		}
	}
	for h := range members {
		for k := range want[h] {
			if !got[h][k] {
				w.t.Fatalf("%s: %s's queue lacks %s %s", when, h, k.kind, k.path)
			}
		}
		for k := range got[h] {
			if !want[h][k] {
				w.t.Fatalf("%s: %s's queue has %s %s, which is not theirs", when, h, k.kind, k.path)
			}
		}
	}
}

func TestQueue_OrderAndReasons(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "house", Title: "Paint", Driver: "pm", Due: "2027-03-10"})
	w.must(err)
	add := func(ns NewStep) SectionRef {
		ns.Reason = "r"
		sl, err := w.s.AddStep(w.ctx, w.victor, ref, ns)
		w.must(err)
		return SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
	}
	add(NewStep{Title: "Later", Owner: "pm"})
	w.clock.Advance(time.Minute)
	add(NewStep{Title: "Soon", Owner: "agent", Due: "2027-03-02"})
	add(NewStep{Title: "Anyone"})
	w.clock.Advance(time.Minute)
	held := add(NewStep{Title: "Held", Owner: "pm"})
	w.must(w.s.ClaimStep(w.ctx, w.pm, held))
	add(NewStep{Title: "Human", Owner: "human"})
	w.clock.Advance(48 * time.Hour)

	items, err := w.s.Queue(w.ctx, w.pm)
	w.must(err)
	var got []string
	for _, it := range items {
		got = append(got, fmt.Sprintf("%s %s %s overdue=%v", it.Kind, it.Step, it.Reason, it.Overdue))
	}
	want := []string{
		"running held running, claimed by you: resume it overdue=false",
		"ready soon ready, for any agent overdue=true",
		"ready later ready, yours overdue=false",
		"ready anyone ready, unassigned overdue=false",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("pm's queue:\n%v\nwant\n%v", got, want)
	}
	items, err = w.s.Queue(w.ctx, w.victor)
	w.must(err)
	if len(items) != 1 || items[0].Step != "human" || items[0].Reason != "ready, for any human" {
		t.Fatalf("victor's queue %+v", items)
	}
	// An outsider has nothing; a task on hold is nobody's turn.
	if items, err := w.s.Queue(w.ctx, w.outsider); err != nil || len(items) != 0 {
		t.Fatalf("outsider's queue %+v %v", items, err)
	}
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskOnHold, "", ""))
	if items, err := w.s.Queue(w.ctx, w.pm); err != nil || len(items) != 0 {
		t.Fatalf("queue of an on-hold task %+v %v", items, err)
	}
}

func TestMarkSeen_NeverMovesBack(t *testing.T) {
	w := newWorld(t)
	w.task("Paint")
	w.task("Wash")
	v, err := w.s.Since(w.ctx, w.pm, 1)
	w.must(err)
	if !v.More || v.LastID != 1 || len(v.Tasks) != 1 {
		t.Fatalf("first page %+v", v)
	}
	c, err := w.s.MarkSeen(w.ctx, w.pm, 3)
	w.must(err)
	if c != 3 {
		t.Fatalf("cursor %d", c)
	}
	if c, err = w.s.MarkSeen(w.ctx, w.pm, 1); err != nil || c != 3 {
		t.Fatalf("cursor moved back to %d (%v)", c, err)
	}
	wantCode(t, mustErr(w.s.MarkSeen(w.ctx, w.pm, 999)), CodeInvalid)
	// Your own changes are left out, but the page still goes past them.
	v, err = w.s.Since(w.ctx, w.victor, 0)
	w.must(err)
	if len(v.Tasks) != 0 || v.LastID == 0 || v.More {
		t.Fatalf("victor's own changes %+v", v)
	}
}

func mustErr(_ int64, err error) error { return err }

// Waiting names whom a waiting or asked step is for, so a list can say
// whose work is paused; a board task carries how far its plan has come,
// dropped steps left out.
func TestWaitingOwnerAndBoardProgress(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	add := func(title, owner string) SectionRef {
		sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: title, Owner: owner})
		w.must(err)
		return SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
	}
	quotes := add("Quotes", "pm")
	colour := add("Colour", "victor")
	nobody := add("Scrape", "")
	done := add("Tape", "victor")
	dropped := add("Primer", "victor")
	add("Paint", "human")
	w.must(w.waitStep(w.pm, quotes, WaitSpec{On: "Painters reply", Until: "+1d"}))
	w.must(w.s.AskStep(w.ctx, w.victor, colour, Ask{To: []string{"pm"}, Prompt: "Which?"}))
	w.addStep(ref, NewStep{Title: "Rain stops", Kind: StepKindWait, Within: "2d", After: []string{nobody.Name}})
	w.addStep(ref, NewStep{Title: "Dry", Kind: StepKindTimer, For: "3d"})
	w.must(w.s.CompleteStep(w.ctx, w.victor, nobody, nil))
	w.must(w.s.CompleteStep(w.ctx, w.victor, done, nil))
	w.must(w.s.DropStep(w.ctx, w.victor, dropped, "had some"))

	items, err := w.s.Waiting(w.ctx, w.victor, false)
	w.must(err)
	owners := map[string]string{}
	var order []string
	for _, it := range items {
		owners[it.Kind+" "+it.StepKind+" "+it.Step] = it.Owner
		order = append(order, it.Step)
	}
	want := map[string]string{"wait wait painters-reply": "pm", "ask work colour": "victor", "wait wait rain-stops": "", "wait timer dry": ""}
	if !maps.Equal(owners, want) {
		t.Fatalf("owners %v, want %v", owners, want)
	}
	// Waits by next look, then asks.
	if !slices.Equal(order, []string{"painters-reply", "rain-stops", "dry", "colour"}) {
		t.Fatalf("order %v", order)
	}
	mine, err := w.s.Waiting(w.ctx, w.pm, true)
	w.must(err)
	if len(mine) != 1 || mine[0].Step != "painters-reply" {
		t.Fatalf("pm's own waits %+v", mine)
	}

	v, err := w.s.BoardTasks(w.ctx, w.victor, "house")
	w.must(err)
	if len(v.Tasks) != 1 || v.Tasks[0].Progress != (Progress{Done: 2, Total: 8}) {
		t.Fatalf("progress %+v", v.Tasks)
	}
}
