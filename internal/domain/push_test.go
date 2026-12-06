package domain

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// pushWorld is a world where victor, ada (a second human on house) and eva
// (on no board) have ntfy targets.
func pushWorld(t *testing.T) (*world, Actor) {
	t.Helper()
	w := newWorld(t)
	w.must(w.s.RecordPublicURL(w.ctx, "https://koll.example.com"))
	op := OperatorActor()
	m, err := w.s.CreateMember(w.ctx, op, NewMember{Handle: "ada", Kind: KindHuman})
	w.must(err)
	w.must(w.s.SetBoardMember(w.ctx, op, "house", "ada", true))
	for _, h := range []string{"victor", "ada", "eva"} {
		_, err := w.s.SetNtfyTarget(w.ctx, op, h, "https://ntfy.example.com/koll-"+h, "")
		w.must(err)
	}
	return w, MemberActor(m.ID)
}

// pushed is one ntfy outbox row: whose, and the push it makes.
type pushed struct {
	handle string
	events []Event
	push   Push
}

// pushes lists the ntfy rows written after the first skip outbox rows.
func (w *world) pushes(skip int) []pushed {
	w.t.Helper()
	rows, err := w.st.OutboxRows(w.ctx)
	w.must(err)
	var out []pushed
	for _, r := range rows[min(skip, len(rows)):] {
		if r.Target != TargetNtfy {
			continue
		}
		m, err := w.st.MemberByID(w.ctx, r.MemberID)
		w.must(err)
		p := pushed{handle: m.Handle}
		w.must(json.Unmarshal(r.Payload, &p.events))
		p.push = pushOf(m.Handle, p.events, "https://koll.example.com/needs")
		out = append(out, p)
	}
	return out
}

func handles(ps []pushed) []string {
	out := []string{}
	for _, p := range ps {
		out = append(out, p.handle)
	}
	slices.Sort(out)
	return out
}

func TestPush_OnePerCommitPerHuman(t *testing.T) {
	w, _ := pushWorld(t)
	ref, err := w.s.CreateTask(w.ctx, w.pm, NewTask{Board: "house", Title: "Paint"})
	w.must(err)
	gate, err := w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "Gate", Owner: "pm", Reason: "r"})
	w.must(err)
	for i := range 3 {
		_, err := w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: fmt.Sprintf("Coat %d", i+1), Owner: "victor", After: []string{gate}, Reason: "r"})
		w.must(err)
	}
	n := w.outboxLen()
	w.must(w.s.CompleteStep(w.ctx, w.pm, SectionRef{Board: ref.Board, Task: ref.Task, Name: gate}, nil))
	got := w.pushes(n)
	if len(got) != 1 || got[0].handle != "victor" || len(got[0].events) != 3 {
		t.Fatalf("pushes %+v", got)
	}
	p := got[0].push
	if p.Title != "Paint: 3 things need you" || p.Click != "https://koll.example.com/house/paint" ||
		p.Message != "Coat 1 is ready for you\nCoat 2 is ready for you\nCoat 3 is ready for you" {
		t.Fatalf("push %+v", p)
	}
}

func TestPush_NoneForOnesOwnChange(t *testing.T) {
	w, _ := pushWorld(t)
	ref := w.task("Paint")
	n := w.outboxLen()
	w.stepWithFields(ref, "Mine", "victor") // victor's own step, ready
	if got := w.pushes(n); len(got) != 0 {
		t.Fatalf("pushed %+v", got)
	}
	_, err := w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "Yours", Owner: "victor", Reason: "r"})
	w.must(err)
	got := w.pushes(n)
	if len(got) != 1 || got[0].push.Title != "Paint" || got[0].push.Message != "Yours is ready for you" {
		t.Fatalf("pushes %+v", got)
	}
}

func TestPush_PoolAskReachesEveryHumanOnTheBoard(t *testing.T) {
	w, _ := pushWorld(t)
	ref := w.task("Paint")
	sl, err := w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "Pick colour", Owner: "pm", Description: "secret description", Reason: "r"})
	w.must(err)
	step := SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
	n := w.outboxLen()
	w.must(w.s.AskStep(w.ctx, w.pm, step, Ask{To: []string{"human"}, Prompt: "Which colour, secretly?"}))
	got := w.pushes(n)
	if !slices.Equal(handles(got), []string{"ada", "victor"}) {
		t.Fatalf("pushes %+v", got)
	}
	for _, p := range got {
		if p.push.Message != "pm asked any human about Pick colour" {
			t.Fatalf("push %+v", p.push)
		}
	}
	// Answering puts the step back with pm, an agent: no push.
	n = w.outboxLen()
	w.must(w.s.AnswerStep(w.ctx, w.victor, step, "Red, a secret"))
	if got := w.pushes(n); len(got) != 0 {
		t.Fatalf("pushed %+v", got)
	}

	// An ask to victor and the pool is one event for victor, said as his.
	w.must(w.s.ClaimStep(w.ctx, w.pm, step))
	n = w.outboxLen()
	w.must(w.s.AskStep(w.ctx, w.pm, step, Ask{To: []string{"victor", "human"}, Prompt: "Sure? It is secret"}))
	got = w.pushes(n)
	if !slices.Equal(handles(got), []string{"ada", "victor"}) {
		t.Fatalf("pushes %+v", got)
	}
	for _, p := range got {
		want := map[string]string{"victor": "pm asked you about Pick colour", "ada": "pm asked any human about Pick colour"}[p.handle]
		if len(p.events) != 1 || p.push.Message != want {
			t.Fatalf("push %+v", p)
		}
	}

	// No task content: neither the description, the prompt nor the answer.
	rows, err := w.st.OutboxRows(w.ctx)
	w.must(err)
	for _, r := range rows {
		if strings.Contains(string(r.Payload), "secret") {
			t.Fatalf("content leaked: %s", r.Payload)
		}
	}
	for _, p := range w.pushes(0) {
		if strings.Contains(p.push.Title+p.push.Message, "secret") {
			t.Fatalf("content leaked: %+v", p.push)
		}
	}
}

func TestPush_Attention(t *testing.T) {
	w, ada := pushWorld(t)
	ref := w.task("Paint")
	n := w.outboxLen()
	w.must(w.s.AddAttention(w.ctx, ada, ref, "victor", "", "look at the quote"))
	got := w.pushes(n)
	if len(got) != 1 || got[0].handle != "victor" || got[0].push.Message != "attention (manual): look at the quote" {
		t.Fatalf("pushes %+v", got)
	}
}

func TestPushOf_SpanningTasks(t *testing.T) {
	ev := func(task, title, step string) Event {
		return Event{ID: 1, Type: EventStepReady, Task: &EventTask{Path: "house/" + task, Title: title, URL: "u/" + task},
			Step: &EventStep{Title: step, Owner: "victor"}}
	}
	var evs []Event
	for i := range 7 {
		evs = append(evs, ev(fmt.Sprintf("t%d", i%2), fmt.Sprintf("Task %d", i%2), fmt.Sprintf("S%d", i)))
	}
	p := pushOf("victor", evs, "https://k/needs")
	lines := strings.Split(p.Message, "\n")
	if p.Title != "7 things need you" || p.Click != "https://k/needs" || len(lines) != maxPushLines ||
		lines[0] != "Task 0: S0 is ready for you" || lines[maxPushLines-1] != "and 3 more" {
		t.Fatalf("push %+v", p)
	}
}

func TestNtfyTargets(t *testing.T) {
	w, ada := pushWorld(t)
	// Members set their own; admins anyone's; agents have none.
	tg, err := w.s.SetNtfyTarget(w.ctx, ada, "", " https://ntfy.example.com/ada-2 ", "tk_secret")
	w.must(err)
	if tg.Member != "ada" || tg.URL != "https://ntfy.example.com/ada-2" || !tg.HasToken {
		t.Fatalf("target %+v", tg)
	}
	_, err = w.s.SetNtfyTarget(w.ctx, ada, "victor", "https://ntfy.example.com/x", "")
	wantCode(t, err, CodeForbidden)
	_, err = w.s.SetNtfyTarget(w.ctx, OperatorActor(), "pm", "https://ntfy.example.com/x", "")
	wantCode(t, err, CodeInvalid)
	for _, bad := range []string{"ntfy.sh/x", "https://ntfy.sh/", "https://ntfy.sh/a?b=c", "https://ntfy.sh/no spaces"} {
		_, err = w.s.SetNtfyTarget(w.ctx, ada, "", bad, "")
		wantCode(t, err, CodeInvalid)
	}

	// Removing a target gives up on its pending pushes, and stops new ones.
	ref := w.task("Paint")
	_, err = w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "Paint", Owner: "victor", Reason: "r"})
	w.must(err)
	w.must(w.s.RemoveNtfyTarget(w.ctx, w.victor, ""))
	if due, _ := w.s.DueDeliveries(w.ctx); len(due) != 0 {
		t.Fatalf("due %+v", due)
	}
	n := w.outboxLen()
	_, err = w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "Sand", Owner: "victor", Reason: "r"})
	w.must(err)
	if w.outboxLen() != n {
		t.Fatal("pushed to a removed target")
	}
	tg, err = w.s.NtfyTargetOf(w.ctx, w.victor, "")
	w.must(err)
	if tg.URL != "" {
		t.Fatalf("target %+v", tg)
	}
	_, err = w.s.NtfyTest(w.ctx, w.victor)
	wantCode(t, err, CodeNotFound)
	tp, err := w.s.NtfyTest(w.ctx, ada)
	w.must(err)
	if tp.URL != "https://ntfy.example.com/ada-2" || tp.Token != "tk_secret" || tp.Push.Click != "https://koll.example.com/needs" {
		t.Fatalf("test push %+v", tp)
	}
}

// TestPushRetriesForAboutAnHour: a push is given up on after about an
// hour, not a day.
func TestPushRetriesForAboutAnHour(t *testing.T) {
	w, _ := pushWorld(t)
	ref := w.task("Paint")
	_, err := w.s.AddStep(w.ctx, w.pm, ref, NewStep{Title: "Paint", Owner: "victor", Reason: "r"})
	w.must(err)
	due, err := w.s.DueDeliveries(w.ctx)
	w.must(err)
	if len(due) != 1 || due[0].Target != TargetNtfy || due[0].URL != "https://ntfy.example.com/koll-victor" ||
		due[0].Push.Title != "Paint" || !strings.HasPrefix(due[0].Key, "ntfy:") {
		t.Fatalf("due %+v", due)
	}
	start := w.clock.Now()
	for attempts := 1; ; attempts++ {
		gaveUp, err := w.s.DeliveryDone(w.ctx, due[0].ID, fmt.Errorf("status 503"))
		w.must(err)
		if gaveUp {
			break
		}
		next, ok, err := w.s.NextDeliveryAt(w.ctx)
		w.must(err)
		if !ok || attempts > 20 {
			t.Fatal("no next attempt")
		}
		w.clock.Advance(next.Sub(w.clock.Now()))
	}
	if took := w.clock.Since(start); took < 30*time.Minute || took > 70*time.Minute {
		t.Fatalf("gave up after %v", took)
	}

	// Admins see it among the failed pushes, by whose it is, and not among
	// the webhook failures.
	fs, err := w.s.PushFailures(w.ctx, OperatorActor(), 10)
	w.must(err)
	if len(fs) != 1 || fs[0].Member != "victor" || fs[0].FailedAt == nil || fs[0].NextAttemptAt != nil ||
		fs[0].LastError != "status 503" || !slices.Equal(fs[0].EventTypes, []string{EventStepReady}) {
		t.Fatalf("push failures %+v", fs)
	}
	if ws, err := w.s.WebhookFailures(w.ctx, OperatorActor(), 10); err != nil || len(ws) != 0 {
		t.Fatalf("webhook failures %+v, %v", ws, err)
	}
	_, err = w.s.PushFailures(w.ctx, w.victor, 10)
	wantCode(t, err, CodeForbidden)
}
