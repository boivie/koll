package domain

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// subscribe adds a webhook subscription as the operator.
func (w *world) subscribe(boards, types []string) Webhook {
	w.t.Helper()
	u := "http://receiver.test/hook"
	spec := WebhookSpec{URL: &u}
	if boards != nil {
		spec.Boards = &boards
	}
	if types != nil {
		spec.EventTypes = &types
	}
	wh, secret, err := w.s.CreateWebhook(w.ctx, OperatorActor(), spec)
	w.must(err)
	if secret == "" {
		w.t.Fatal("no secret")
	}
	return wh
}

// delivered is one outbox row, decoded.
type delivered struct {
	id     int64
	sub    int64
	events []Event
}

// outbox lists the outbox rows written after the first skip rows.
func (w *world) outbox(skip int) []delivered {
	w.t.Helper()
	rows, err := w.st.OutboxRows(w.ctx)
	w.must(err)
	var out []delivered
	for _, r := range rows[min(skip, len(rows)):] {
		d := delivered{id: r.ID, sub: r.SubscriptionID}
		if err := json.Unmarshal(r.Payload, &d.events); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

func (w *world) outboxLen() int {
	w.t.Helper()
	rows, err := w.st.OutboxRows(w.ctx)
	w.must(err)
	return len(rows)
}

func types(evs []Event) []string {
	out := make([]string, len(evs))
	for i, e := range evs {
		out[i] = e.Type
	}
	return out
}

func TestOutbox_OneDeliveryPerCommit(t *testing.T) {
	w := newWorld(t)
	w.must(w.s.RecordPublicURL(w.ctx, "https://koll.example.com"))
	sub := w.subscribe(nil, nil)
	ref := w.task("Paint")
	gate := w.step(ref, "Gate")
	for i := range 15 {
		w.step(ref, fmt.Sprintf("Coat %d", i+1), "gate")
	}
	n := w.outboxLen()

	// Completing the gate makes fifteen steps ready: one delivery.
	w.must(w.s.CompleteStep(w.ctx, w.pm, gate, nil))
	got := w.outbox(n)
	if len(got) != 1 || got[0].sub != sub.ID || len(got[0].events) != 15 {
		t.Fatalf("got %+v", got)
	}
	ev := got[0].events[0]
	if ev.Type != EventStepReady || ev.Board.Slug != "house" || ev.Board.Name != "House" ||
		ev.Task.Path != "house/paint" || ev.Task.Title != "Paint" || ev.Task.URL != "https://koll.example.com/house/paint" ||
		ev.Step.Path != "house/paint/coat-1" || ev.Step.Title != "Coat 1" || ev.Step.URL != "https://koll.example.com/house/paint/coat-1" ||
		ev.Actor != "pm" || ev.ActorKind != KindAgent || ev.ID == 0 || ev.Reason != "ready, unassigned" || len(ev.Members) != 0 {
		t.Fatalf("event %+v %+v %+v %+v", ev, ev.Board, ev.Task, ev.Step)
	}
	if !ev.At.Equal(w.clock.Now()) {
		t.Fatalf("at %v", ev.At)
	}
}

func TestOutbox_AskAndAnswer(t *testing.T) {
	w := newWorld(t)
	w.subscribe(nil, nil)
	ref := w.task("Paint")
	step := w.stepWithFields(ref, "Pick colour", "pm")
	n := w.outboxLen()

	w.must(w.s.AskStep(w.ctx, w.pm, step, Ask{To: []string{"victor", "human"}, Prompt: "Which colour, secretly?"}))
	got := w.outbox(n)
	if len(got) != 1 || !slices.Equal(types(got[0].events), []string{EventStepAsked}) {
		t.Fatalf("ask: %+v", got)
	}
	ask := got[0].events[0]
	if !slices.Equal(ask.Members, []string{"victor", "human"}) || ask.Reason != "pm asked victor, human" || ask.Step.Owner != "pm" {
		t.Fatalf("ask event %+v", ask)
	}

	// Answering is one delivery with both events.
	n = w.outboxLen()
	w.must(w.s.AnswerStep(w.ctx, w.victor, step, "Red, and a secret"))
	got = w.outbox(n)
	if len(got) != 1 || !slices.Equal(types(got[0].events), []string{EventStepAnswered, EventStepReady}) {
		t.Fatalf("answer: %+v", got)
	}
	ans, ready := got[0].events[0], got[0].events[1]
	if !slices.Equal(ans.Members, []string{"pm"}) || ans.Actor != "victor" || !slices.Equal(ready.Members, []string{"pm"}) ||
		ready.Reason != "ready, for pm" {
		t.Fatalf("events %+v %+v", ans, ready)
	}
	// No task content: neither the prompt nor the answer.
	rows, err := w.st.OutboxRows(w.ctx)
	w.must(err)
	for _, r := range rows {
		if strings.Contains(string(r.Payload), "secret") {
			t.Fatalf("content leaked: %s", r.Payload)
		}
	}
}

func TestOutbox_NothingForRollbackOrRefusal(t *testing.T) {
	w := newWorld(t)
	w.subscribe(nil, nil)
	ref := w.task("Paint")
	step := w.stepWithFields(ref, "Call", "", FieldDef{Key: "notes"})
	n := w.outboxLen()

	// Refused and rolled back.
	wantCode(t, w.s.AskStep(w.ctx, w.pm, step, Ask{To: []string{"eva"}, Prompt: "x"}), CodeInvalid)
	// Refused, but its history commits: still no event.
	wantCode(t, w.s.CompleteStep(w.ctx, w.pm, step, nil), CodeMissingFields)
	if lastOf(w.history(ref), "step.completion_failed").kind == "" {
		t.Fatal("no step.completion_failed")
	}
	// A commit with history but no events.
	w.must(w.s.ClaimStep(w.ctx, w.pm, step))
	if got := w.outbox(n); len(got) != 0 {
		t.Fatalf("wrote %+v", got)
	}
}

func TestOutbox_Filters(t *testing.T) {
	w := newWorld(t)
	work := w.subscribe([]string{"work"}, nil)
	asks := w.subscribe(nil, []string{EventStepAsked})
	all := w.subscribe(nil, nil)
	off := w.subscribe(nil, nil)
	disabled := true
	_, err := w.s.UpdateWebhook(w.ctx, OperatorActor(), off.ID, WebhookSpec{Disabled: &disabled})
	w.must(err)

	ref := w.task("Paint") // on house
	n := w.outboxLen()
	step := w.step(ref, "Call")
	w.must(w.s.AskStep(w.ctx, w.victor, step, Ask{To: []string{"pm"}, Prompt: "x"}))
	got := w.outbox(n)
	subs := map[int64][]string{}
	for _, d := range got {
		subs[d.sub] = append(subs[d.sub], types(d.events)...)
	}
	if len(subs[work.ID]) != 0 || len(subs[off.ID]) != 0 ||
		!slices.Equal(subs[asks.ID], []string{EventStepAsked}) ||
		!slices.Equal(subs[all.ID], []string{EventStepReady, EventStepAsked}) {
		t.Fatalf("got %v", subs)
	}

	// Boards are checked, and so are event types.
	bad := []string{"nope"}
	u := "http://x.test/"
	_, _, err = w.s.CreateWebhook(w.ctx, OperatorActor(), WebhookSpec{URL: &u, Boards: &bad})
	wantCode(t, err, CodeNotFound)
	_, _, err = w.s.CreateWebhook(w.ctx, OperatorActor(), WebhookSpec{URL: &u, EventTypes: &bad})
	wantCode(t, err, CodeInvalid)
	ftp := "ftp://x.test/"
	_, _, err = w.s.CreateWebhook(w.ctx, OperatorActor(), WebhookSpec{URL: &ftp})
	wantCode(t, err, CodeInvalid)
	_, _, err = w.s.CreateWebhook(w.ctx, w.pm, WebhookSpec{URL: &u})
	wantCode(t, err, CodeForbiddenForAgents)
	_, _, err = w.s.CreateWebhook(w.ctx, w.victor, WebhookSpec{URL: &u})
	wantCode(t, err, CodeForbidden)
}

func TestOutbox_EventKinds(t *testing.T) {
	w := newWorld(t)
	w.subscribe(nil, nil)
	ref := w.task("Paint")
	step := w.stepWithFields(ref, "Call", "victor")
	n := w.outboxLen()

	// An agent changing a human's step, then handing it to an agent.
	title := "Call the painters"
	w.must(w.s.EditStep(w.ctx, w.pm, step, StepEdit{Title: &title, Reason: "clearer"}))
	pm := "pm"
	w.must(w.s.EditStep(w.ctx, w.pm, step, StepEdit{Owner: &pm, Reason: "I can do it"}))
	got := w.outbox(n)
	if len(got) != 2 || got[0].events[0].Type != EventStepHumanOwnedChanged || got[1].events[0].Type != EventStepHumanOwnedChanged {
		t.Fatalf("got %+v", got)
	}
	if ev := got[1].events[0]; !slices.Equal(ev.Members, []string{"victor"}) || ev.Reason != "pm changed a step owned by victor" ||
		ev.Step.Owner != "pm" {
		t.Fatalf("event %+v", ev)
	}
	// A human doing the same is no event.
	n = w.outboxLen()
	w.must(w.s.EditStep(w.ctx, w.victor, step, StepEdit{Title: &title}))
	victor := "victor"
	w.must(w.s.EditStep(w.ctx, w.victor, step, StepEdit{Owner: &victor}))
	if got := w.outbox(n); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}

	// A state change goes to the driver; a mention to the member.
	n = w.outboxLen()
	w.must(w.s.SetTaskState(w.ctx, w.pm, ref, TaskOnHold, "waiting for spring", ""))
	_, err := w.s.AddComment(w.ctx, w.pm, ref, NewComment{Body: "@victor look", Step: "call"})
	w.must(err)
	got = w.outbox(n)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	state, mention := got[0].events[0], got[1].events[0]
	if state.Type != EventTaskStateChanged || !slices.Equal(state.Members, []string{"victor"}) || state.Reason != "changed from active to on hold" {
		t.Fatalf("state %+v", state)
	}
	if mention.Type != EventAttentionAdded || !slices.Equal(mention.Members, []string{"victor"}) ||
		mention.Reason != "attention (mention): pm mentioned you in a comment" || mention.Step == nil ||
		mention.Step.Title != title || mention.Step.Owner != "victor" {
		t.Fatalf("mention %+v %+v", mention, mention.Step)
	}
}

func TestDeliveryRetriesThenGivesUp(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	w.subscribe(nil, nil)
	w.step(ref, "Call")
	due, err := w.s.DueDeliveries(w.ctx)
	w.must(err)
	if len(due) != 1 {
		t.Fatalf("due %+v", due)
	}
	d := due[0]
	var body struct {
		DeliveryID int64     `json:"delivery_id"`
		At         time.Time `json:"at"`
		Events     []Event   `json:"events"`
	}
	w.must(json.Unmarshal(d.Body, &body))
	if body.DeliveryID != d.ID || !body.At.Equal(w.clock.Now()) || len(body.Events) != 1 {
		t.Fatalf("body %s", d.Body)
	}

	start := w.clock.Now()
	attempts := 0
	for {
		gaveUp, err := w.s.DeliveryDone(w.ctx, d.ID, fmt.Errorf("status 503"))
		w.must(err)
		attempts++
		if gaveUp {
			break
		}
		if due, _ := w.s.DueDeliveries(w.ctx); len(due) != 0 {
			t.Fatal("due again at once")
		}
		next, ok, err := w.s.NextDeliveryAt(w.ctx)
		w.must(err)
		if !ok {
			t.Fatal("no next attempt")
		}
		w.clock.Advance(next.Sub(w.clock.Now()))
		if attempts > 50 {
			t.Fatal("never gave up")
		}
	}
	if took := w.clock.Since(start); took < 20*time.Hour || took > 25*time.Hour || attempts < 10 {
		t.Fatalf("gave up after %d attempts and %v", attempts, took)
	}
	fs, err := w.s.WebhookFailures(w.ctx, OperatorActor(), 10)
	w.must(err)
	if len(fs) != 1 || fs[0].FailedAt == nil || fs[0].Attempts != attempts || fs[0].LastError != "status 503" ||
		!slices.Equal(fs[0].EventTypes, []string{EventStepReady}) {
		t.Fatalf("failures %+v", fs)
	}

	// Delivered rows are pruned after a week, failed ones after a month.
	w.step(ref, "Paint")
	due, err = w.s.DueDeliveries(w.ctx)
	w.must(err)
	_, err = w.s.DeliveryDone(w.ctx, due[0].ID, nil)
	w.must(err)
	w.clock.Advance(8 * 24 * time.Hour)
	if n, err := w.s.PruneDeliveries(w.ctx); err != nil || n != 1 {
		t.Fatalf("pruned %d, %v", n, err)
	}
	w.clock.Advance(30 * 24 * time.Hour)
	if n, err := w.s.PruneDeliveries(w.ctx); err != nil || n != 1 {
		t.Fatalf("pruned %d, %v", n, err)
	}
}

func TestDisablingFailsPendingDeliveries(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	sub := w.subscribe(nil, nil)
	w.step(ref, "Call")
	disabled := true
	_, err := w.s.UpdateWebhook(w.ctx, OperatorActor(), sub.ID, WebhookSpec{Disabled: &disabled})
	w.must(err)
	if due, _ := w.s.DueDeliveries(w.ctx); len(due) != 0 {
		t.Fatalf("due %+v", due)
	}
	fs, err := w.s.WebhookFailures(w.ctx, OperatorActor(), 10)
	w.must(err)
	if len(fs) != 1 || fs[0].LastError != "the webhook was disabled" {
		t.Fatalf("failures %+v", fs)
	}
	ws, err := w.s.Webhooks(w.ctx, OperatorActor())
	w.must(err)
	if len(ws) != 1 || ws[0].DisabledAt == nil {
		t.Fatalf("webhooks %+v", ws)
	}
}
