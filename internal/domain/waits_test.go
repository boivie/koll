package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// waitOf is a step's current wait, or nil.
func (w *world) waitOf(ref SectionRef) *WaitView {
	w.t.Helper()
	return w.stepView(ref).Wait
}

func TestAskAndAnswer(t *testing.T) {
	w := newWorld(t)
	impl := w.addMember("impl", KindAgent)
	anna := w.addMember("anna", KindHuman)
	ref := w.task("Paint")
	step := w.step(ref, "Pick colour")
	w.must(w.s.ClaimStep(w.ctx, w.pm, step))

	wantCode(t, w.s.AskStep(w.ctx, w.pm, step, Ask{To: []string{"eva"}, Prompt: "Colour?"}), CodeInvalid) // not on the board
	wantCode(t, w.s.AskStep(w.ctx, w.pm, step, Ask{To: []string{" "}, Prompt: "Colour?"}), CodeInvalid)
	wantCode(t, w.s.AskStep(w.ctx, w.pm, step, Ask{To: []string{"victor"}, Prompt: " "}), CodeInvalid)
	wantCode(t, w.s.AskStep(w.ctx, impl, step, Ask{To: []string{"victor"}, Prompt: "Colour?"}), CodeClaimed)

	w.must(w.s.AskStep(w.ctx, w.pm, step, Ask{To: []string{"victor", "@human", "victor"}, Prompt: "Which colour?"}))
	sv := w.stepView(step)
	if sv.Step.State != StepWaiting || sv.ClaimedBy != "" || sv.Step.Ready || sv.Wait == nil ||
		sv.Wait.Flavor != FlavorAsk || !slices.Equal(sv.Wait.To, []string{"victor", "human"}) || sv.Wait.Prompt != "Which colour?" {
		t.Fatalf("asked %+v %+v", sv, sv.Wait)
	}
	h := lastOf(w.history(ref), "step.asked")
	if h.data["claimed_by"] != "pm" || h.data["state_before"] != StepRunning || h.data["prompt"] != "Which colour?" ||
		!slices.Equal(anyStrings(h.data["to"]), []string{"victor", "human"}) || h.data["step"] != "house/paint/pick-colour" {
		t.Fatalf("history %+v", h.data)
	}
	// A waiting step is not asked about again, waited on or claimed.
	wantCode(t, w.s.AskStep(w.ctx, w.victor, step, Ask{To: []string{"pm"}, Prompt: "x"}), CodeConflict)
	wantCode(t, w.waitStep(w.victor, step, WaitSpec{On: "x"}), CodeConflict)
	if e := wantCode(t, w.s.ClaimStep(w.ctx, w.pm, step), CodeConflict); !strings.Contains(e.Message, "koll resume") {
		t.Fatalf("claim message %q", e.Message)
	}

	// Only a target, a member of a target pool, or a human answers.
	wantCode(t, w.s.AnswerStep(w.ctx, impl, step, "red"), CodeForbidden)
	wantCode(t, w.s.AnswerStep(w.ctx, w.outsider, step, "red"), CodeNotFound)
	wantCode(t, w.s.AnswerStep(w.ctx, anna, step, "  "), CodeInvalid)
	w.must(w.s.AnswerStep(w.ctx, anna, step, "  Red, the \"barn\" kind.\n"))
	sv = w.stepView(step)
	if sv.Step.State != StepOpen || !sv.Step.Ready || sv.Wait != nil {
		t.Fatalf("answered %+v", sv)
	}
	h = lastOf(w.history(ref), "step.answered")
	if h.data["answer"] != "  Red, the \"barn\" kind.\n" || h.data["asked_by"] != "pm" || h.data["actor"] != "anna" {
		t.Fatalf("history %+v", h.data)
	}
	d, err := w.s.StepDetail(w.ctx, w.pm, step)
	w.must(err)
	if len(d.Waits) != 1 || d.Waits[0].Answer == nil || *d.Waits[0].Answer != "  Red, the \"barn\" kind.\n" ||
		d.Waits[0].ResolvedBy != "anna" || d.Waits[0].ResolvedAt == nil {
		t.Fatalf("waits %+v", d.Waits)
	}
	wantCode(t, w.s.AnswerStep(w.ctx, anna, step, "again"), CodeConflict)

	// An ask to the agent pool can be answered by any agent.
	w.must(w.s.AskStep(w.ctx, w.victor, step, Ask{To: []string{"agent"}, Prompt: "Find a painter"}))
	w.must(w.s.AnswerStep(w.ctx, impl, step, "Found one"))
}

func anyStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

// koll wait on a work step adds a wait step just before it, waiting at
// once; the work step comes after it, is released, and is ready again once
// the wait step is done. Resuming the wait step is "look now".
func TestWait_OnAWorkStepAddsAWaitStepInFront(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	scrape := w.step(ref, "Scrape")
	step := w.step(ref, "Quotes")
	wantCode(t, w.waitStep(w.pm, step, WaitSpec{On: "x"}), CodeInvalid)             // no until
	wantCode(t, w.waitStep(w.pm, step, WaitSpec{Until: "2027-02-01"}), CodeInvalid) // in the past
	wantCode(t, w.waitStep(w.pm, step, WaitSpec{Until: "soon"}), CodeInvalid)
	wantCode(t, w.waitStep(w.pm, step, WaitSpec{Until: "+2d", Due: "+1d"}), CodeInvalid)   // due before the look
	wantCode(t, w.waitStep(w.pm, step, WaitSpec{Until: "+2d", Owner: "eva"}), CodeInvalid) // not on the board
	wantCode(t, w.s.ResumeStep(w.ctx, w.pm, step), CodeConflict)

	w.must(w.s.ClaimStep(w.ctx, w.pm, step))
	n := len(w.history(ref))
	sl, err := w.s.WaitStep(w.ctx, w.pm, step, WaitSpec{On: "3 painters reply", Until: "+2d", Due: "+5d", Note: "chase Friday"})
	w.must(err)
	wait := SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
	now := w.clock.Now()
	sv := w.stepView(wait)
	if sl != "3-painters-reply" || sv.Step.Kind != StepKindWait || sv.Step.State != StepWaiting || sv.Owner != "pm" ||
		!sv.Step.Due.Equal(now.AddDate(0, 0, 5)) || !sv.Wait.Until.Equal(now.AddDate(0, 0, 2)) ||
		sv.Wait.Prompt != "chase Friday" || !sv.Step.StartedAt.Equal(now) {
		t.Fatalf("wait step %+v %+v", sv.Step, sv.Wait)
	}
	work := w.stepView(step)
	if work.Step.State != StepOpen || work.Step.Ready || work.ClaimedBy != "" || !slices.Equal(work.After, []string{sl}) {
		t.Fatalf("work step %+v", work)
	}
	var order []string
	for _, st := range w.view(ref).Sections[0].Steps {
		order = append(order, st.Step.Slug)
	}
	if !slices.Equal(order, []string{scrape.Name, sl, step.Name}) {
		t.Fatalf("order %v", order)
	}
	if got := kinds(withoutAttention(w.history(ref)[n:])); !slices.Equal(got, []string{"step.added", "step.wait_started", "step.edited"}) {
		t.Fatalf("history %v", got)
	}
	hs := w.history(ref)
	if h := lastOf(hs, "step.edited"); h.data["claimed_by"] != "pm" || !slices.Equal(anyStrings(h.data["after"]), []string{"house/paint/" + sl}) {
		t.Fatalf("history %+v", h.data)
	}
	if h := lastOf(hs, "step.wait_started"); h.data["on_turn"] != true || h.data["kind"] != StepKindWait {
		t.Fatalf("history %+v", h.data)
	}
	// A waiting step holds the task's turn.
	if w.view(ref).Task.Unattended {
		t.Fatal("unattended while a step waits")
	}
	// Without --on it is named for the step; --owner gives it away.
	sl2, err := w.s.WaitStep(w.ctx, w.victor, scrape, WaitSpec{Until: "+1h", Owner: "pm"})
	w.must(err)
	if sv := w.stepView(SectionRef{Board: ref.Board, Task: ref.Task, Name: sl2}); sv.Step.Title != "Check back on Scrape" || sv.Owner != "pm" {
		t.Fatalf("default wait step %+v", sv)
	}

	// Resuming a waiting wait step is looking now.
	w.must(w.s.ResumeStep(w.ctx, w.victor, wait))
	if sv := w.stepView(wait); sv.Step.State != StepOpen || !sv.Step.Ready || sv.Wait != nil {
		t.Fatalf("looked now %+v", sv)
	}
	if h := lastOf(w.history(ref), "step.resumed"); h.data["kind"] != StepKindWait {
		t.Fatalf("history %+v", h.data)
	}
	// Once the wait step is done, the work step is ready again.
	w.must(w.s.CompleteStep(w.ctx, w.pm, wait, nil))
	if !w.stepView(step).Step.Ready {
		t.Fatal("the work step is not ready after its wait")
	}
	// Resuming an unanswered ask withdraws it.
	w.must(w.s.AskStep(w.ctx, w.pm, step, Ask{To: []string{"victor"}, Prompt: "?"}))
	w.must(w.s.ResumeStep(w.ctx, w.pm, step))
	if h := lastOf(w.history(ref), "step.resumed"); !slices.Equal(anyStrings(h.data["to"]), []string{"victor"}) {
		t.Fatalf("history %+v", h.data)
	}
}

// Not yet: at a look, or while it waits, a wait step waits again until the
// time given, the next every, or the due. Past its due it needs a new due.
func TestWait_NotYetOnAWaitStep(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	email := w.step(ref, "Email")
	quotes := w.addStep(ref, NewStep{Title: "Painters send quotes", Kind: StepKindWait, Owner: "victor",
		After: []string{email.Name}, Within: "5d", Every: "2d"})
	wantCode(t, w.waitStep(w.victor, quotes, WaitSpec{Until: "+1d"}), CodeConflict) // before its turn
	w.must(w.s.CompleteStep(w.ctx, w.victor, email, nil))
	start := w.clock.Now()
	wantCode(t, w.waitStep(w.victor, quotes, WaitSpec{On: "x", Until: "+1d"}), CodeInvalid)
	wantCode(t, w.waitStep(w.victor, quotes, WaitSpec{Until: "+6d"}), CodeInvalid) // after the due

	// At its first look it is ready; not yet without a time waits for the next every.
	w.clock.Advance(48 * time.Hour)
	if n, err := w.s.ExpireDueWaits(w.ctx); err != nil || n != 1 {
		t.Fatalf("expired %d, %v", n, err)
	}
	if h := lastOf(w.history(ref), "step.wait_expired"); h.data["kind"] != StepKindWait {
		t.Fatalf("history %+v", h.data)
	}
	q, err := w.s.Queue(w.ctx, w.victor)
	w.must(err)
	if len(q) != 1 || q[0].StepKind != StepKindWait || q[0].Reason != "look, yours: did it happen?" {
		t.Fatalf("queue %+v", q)
	}
	w.must(w.waitStep(w.pm, quotes, WaitSpec{Note: "2 of 3 in"}))
	sv := w.stepView(quotes)
	if sv.Step.State != StepWaiting || !sv.Wait.Until.Equal(start.AddDate(0, 0, 4)) || sv.Wait.Prompt != "2 of 3 in" {
		t.Fatalf("not yet %+v %+v", sv.Step, sv.Wait)
	}
	h := lastOf(w.history(ref), "step.looked")
	if h.data["note"] != "2 of 3 in" || h.data["due_before"] != nil || h.data["actor"] != "pm" {
		t.Fatalf("history %+v", h.data)
	}
	// While it waits: a time of its own, and a due moved later.
	w.must(w.waitStep(w.victor, quotes, WaitSpec{Until: "+1d", Due: "+10d"}))
	sv = w.stepView(quotes)
	if !sv.Wait.Until.Equal(w.clock.Now().AddDate(0, 0, 1)) || !sv.Step.Due.Equal(w.clock.Now().AddDate(0, 0, 10)) {
		t.Fatalf("not yet with times %+v %+v", sv.Step, sv.Wait)
	}
	if h := lastOf(w.history(ref), "step.looked"); h.data["due_before"] == nil {
		t.Fatalf("history %+v", h.data)
	}
	d, err := w.s.StepDetail(w.ctx, w.victor, quotes)
	w.must(err)
	if len(d.Waits) != 3 || d.Waits[1].Prompt != "2 of 3 in" {
		t.Fatalf("waits %+v", d.Waits)
	}

	// Past the due, not yet needs a new due.
	w.clock.Advance(11 * 24 * time.Hour)
	_, err = w.s.ExpireDueWaits(w.ctx)
	w.must(err)
	wantCode(t, w.waitStep(w.victor, quotes, WaitSpec{}), CodeConflict)
	w.must(w.waitStep(w.victor, quotes, WaitSpec{Due: "+2d"}))
	if sv := w.stepView(quotes); sv.Step.State != StepWaiting || !sv.Wait.Until.Equal(*sv.Step.Due) {
		t.Fatalf("after a new due %+v %+v", sv.Step, sv.Wait)
	}
	// An ask on it is not said not yet to.
	w.must(w.s.ResumeStep(w.ctx, w.victor, quotes))
	w.must(w.s.AskStep(w.ctx, w.victor, quotes, Ask{To: []string{"pm"}, Prompt: "Any word?"}))
	wantCode(t, w.waitStep(w.victor, quotes, WaitSpec{}), CodeConflict)
}

// TestWaitExpiresOnce: when until passes the clock opens the step, once,
// however often expiry runs, including when it runs long after the time
// (a server that was stopped).
func TestWaitExpiresOnce(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	work := w.step(ref, "Announce")
	other := w.step(ref, "Other")
	sl, err := w.s.WaitStep(w.ctx, w.pm, work, WaitSpec{On: "deploy", Until: "+1h", Due: "+5h"})
	w.must(err)
	step := SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
	w.must(w.waitStep(w.pm, other, WaitSpec{Until: "+3h"}))

	next, ok, err := w.s.NextWaitUntil(w.ctx)
	w.must(err)
	if !ok || !next.Equal(w.clock.Now().Add(time.Hour)) {
		t.Fatalf("next until %v %v", next, ok)
	}
	w.clock.Advance(59 * time.Minute)
	if n, err := w.s.ExpireDueWaits(w.ctx); err != nil || n != 0 {
		t.Fatalf("expired %d early, %v", n, err)
	}
	w.clock.Advance(2 * time.Minute)
	// The scheduler's metrics hear how late each wait ended.
	if late, err := w.s.ExpireDueWaitsLate(w.ctx); err != nil || len(late) != 1 || late[0] != time.Minute {
		t.Fatalf("expired %v, %v; want one, a minute late", late, err)
	}
	if n, err := w.s.ExpireDueWaits(w.ctx); err != nil || n != 0 {
		t.Fatalf("expired %d again, %v", n, err)
	}
	if sv := w.stepView(step); sv.Step.State != StepOpen || !sv.Step.Ready || sv.Wait != nil {
		t.Fatalf("expired %+v", sv)
	}
	if sv := w.stepView(work); sv.Step.Ready {
		t.Fatal("a step after an open one is ready")
	}
	hs := w.history(ref)
	var expired []historyEntry
	for _, h := range hs {
		if h.kind == "step.wait_expired" {
			expired = append(expired, h)
		}
	}
	if len(expired) != 1 || expired[0].data["actor"] != nil || expired[0].data["waiting_on"] != "deploy" {
		t.Fatalf("expired entries %+v", expired)
	}
	if h := lastOf(hs, "step.ready"); h.data["step"] != "house/paint/deploy" {
		t.Fatalf("ready %+v", h.data)
	}
	// The other wait comes before the open wait step's due.
	if next, ok, _ := w.s.NextWaitUntil(w.ctx); !ok || !next.Equal(w.clock.Now().Add(2*time.Hour-time.Minute)) {
		t.Fatalf("next %v %v", next, ok)
	}
	// Long after, both are past; only the one still waiting expires.
	w.clock.Advance(24 * time.Hour)
	if n, err := w.s.ExpireDueWaits(w.ctx); err != nil || n != 1 {
		t.Fatalf("expired %d, %v", n, err)
	}
	// The expiry's reconcile reported both past their due.
	if n, err := w.s.ReportOverdue(w.ctx); err != nil || n != 0 {
		t.Fatalf("reported %d, %v", n, err)
	}
	if n := len(filterKind(w.history(ref), "step.overdue")); n != 2 {
		t.Fatalf("%d step.overdue", n)
	}
	if _, ok, _ := w.s.NextWaitUntil(w.ctx); ok {
		t.Fatal("a wait is still due")
	}
	// A wait ended by hand does not expire later.
	w.must(w.waitStep(w.pm, step, WaitSpec{Until: "+1h", Due: "+2h"}))
	w.must(w.s.ResumeStep(w.ctx, w.victor, step))
	w.clock.Advance(time.Hour + time.Minute)
	if n, err := w.s.ExpireDueWaits(w.ctx); err != nil || n != 0 {
		t.Fatalf("expired %d after a resume, %v", n, err)
	}
}

func TestCompleteAndDropWaiting(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.addStep(ref, NewStep{Title: "Quotes", Kind: StepKindWait, Owner: "pm", Within: "1h", Fields: []FieldDef{{Key: "quotes"}}})
	// A failed completion leaves it waiting.
	wantCode(t, w.s.CompleteStep(w.ctx, w.pm, step, nil), CodeMissingFields)
	if w.waitOf(step) == nil {
		t.Fatal("a failed completion ended the wait")
	}
	w.must(w.s.CompleteStep(w.ctx, w.pm, step, map[string]string{"quotes": "3"}))
	if sv := w.stepView(step); sv.Step.State != StepDone || sv.Wait != nil {
		t.Fatalf("completed %+v", sv)
	}
	if h := lastOf(w.history(ref), "step.completed"); h.data["state_before"] != StepWaiting || h.data["wait_flavor"] != FlavorWait {
		t.Fatalf("history %+v", h.data)
	}
	w.clock.Advance(2 * time.Hour)
	if n, _ := w.s.ExpireDueWaits(w.ctx); n != 0 {
		t.Fatal("a completed step's wait expired")
	}
	if n, _ := w.s.ReportOverdue(w.ctx); n != 0 {
		t.Fatal("a completed wait step was reported past its due")
	}
	if sv := w.stepView(step); sv.Step.State != StepDone {
		t.Fatalf("state %s", sv.Step.State)
	}

	ask := w.step(ref, "Ask")
	w.must(w.s.AskStep(w.ctx, w.pm, ask, Ask{To: []string{"victor"}, Prompt: "?"}))
	w.must(w.s.DropStep(w.ctx, w.pm, ask, "not needed"))
	if sv := w.stepView(ask); sv.Step.State != StepDropped || sv.Wait != nil {
		t.Fatalf("dropped %+v", sv)
	}
	w.must(w.s.ReopenStep(w.ctx, w.pm, ask, "needed after all"))
	if sv := w.stepView(ask); sv.Step.State != StepOpen || sv.Wait != nil {
		t.Fatalf("reopened %+v", sv)
	}
}

func TestMentions(t *testing.T) {
	for body, want := range map[string][]string{
		"@victor please look":           {"victor"},
		"cc @pm-2, @Victor and @victor": {"pm-2", "victor"},
		"mail victor@example.com":       nil,
		"(@anna) @human":                {"anna", "human"},
		"@pm. Thanks @pm-":              {"pm"},
		"no @ here, @1abc":              nil,
	} {
		if got := mentions(body); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", body, got, want)
		}
	}
}

// TestComments_MentionsAndSteering: a mention reaches the member mentioned;
// a human's comment on an active task reaches the driver and the agents
// working its steps, waiting ones included, but never the author.
func TestComments_MentionsAndSteering(t *testing.T) {
	w := newWorld(t)
	impl := w.addMember("impl", KindAgent)
	w.addMember("anna", KindHuman)
	helper := w.addMember("helper", KindAgent)
	asker := w.addMember("asker", KindAgent)
	w.addMember("idle", KindAgent)
	ref, err := w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "house", Title: "Paint", Driver: "pm"})
	w.must(err)
	_, err = w.s.Ack(w.ctx, w.pm, ref)
	w.must(err)
	owned, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Owned", Owner: "impl"})
	w.must(err)
	_ = owned
	held := w.step(ref, "Held")
	w.must(w.s.ClaimStep(w.ctx, helper, held))
	asked := w.step(ref, "Asked")
	w.must(w.s.AskStep(w.ctx, asker, asked, Ask{To: []string{"victor"}, Prompt: "?"}))
	done := w.step(ref, "Done")
	w.must(w.s.EditStep(w.ctx, w.victor, done, StepEdit{Owner: ptrTo("idle")}))
	w.must(w.s.CompleteStep(w.ctx, w.victor, done, nil))
	// Start from no open items.
	for _, a := range []Actor{w.pm, impl, helper, asker, w.victor} {
		_, err := w.s.Ack(w.ctx, a, ref)
		w.must(err)
	}

	c, err := w.s.AddComment(w.ctx, w.victor, ref, NewComment{Body: "Use red. @anna @victor @eva @nobody, see mail victor@example.com", Step: "held"})
	w.must(err)
	if !slices.Equal(c.Mentioned, []string{"anna"}) || !slices.Equal(c.Ignored, []string{"eva", "nobody"}) ||
		!slices.Equal(c.Steered, []string{"pm", "impl", "helper", "asker"}) || c.Asked {
		t.Fatalf("comment %+v", c)
	}
	got := w.openAttention(ref)
	want := []string{"anna:mention", "pm:steering", "impl:steering", "helper:steering", "asker:steering"}
	if !slices.Equal(got, want) {
		t.Fatalf("attention %v, want %v", got, want)
	}
	for _, a := range w.view(ref).Attention {
		if a.Step != "held" {
			t.Fatalf("item %+v not about the step", a)
		}
	}
	h := lastOf(w.history(ref), "comment.added")
	if h.data["comment_id"] != float64(c.ID) || h.data["step"] != "house/paint/held" || !slices.Equal(anyStrings(h.data["mentions"]), []string{"anna"}) {
		t.Fatalf("history %+v", h.data)
	}
	v := w.view(ref)
	if len(v.Comments) != 1 || v.Comments[0].Author != "victor" || v.Comments[0].Step != "held" {
		t.Fatalf("comments %+v", v.Comments)
	}

	// A second mention on the same step does not add a second item.
	_, err = w.s.AddComment(w.ctx, w.victor, ref, NewComment{Body: "@anna again", Step: "held"})
	w.must(err)
	if got := w.openAttention(ref); !slices.Equal(got, want) {
		t.Fatalf("attention %v, want %v", got, want)
	}
	// An agent's comment steers nobody; its mentions still count. A mention
	// of a member who already has a steering item adds a mention item.
	for _, a := range []Actor{w.pm, impl, helper, asker} {
		_, err := w.s.Ack(w.ctx, a, ref)
		w.must(err)
	}
	c, err = w.s.AddComment(w.ctx, impl, ref, NewComment{Body: "@pm done with my part"})
	w.must(err)
	if !slices.Equal(c.Mentioned, []string{"pm"}) || len(c.Steered) != 0 {
		t.Fatalf("agent comment %+v", c)
	}
	// A task that is not active is not steered.
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskOnHold, "", ""))
	c, err = w.s.AddComment(w.ctx, w.victor, ref, NewComment{Body: "later"})
	w.must(err)
	if len(c.Steered) != 0 {
		t.Fatalf("steered an on-hold task: %+v", c)
	}
	_, err = w.s.AddComment(w.ctx, w.victor, ref, NewComment{Body: " "})
	wantCode(t, err, CodeInvalid)
	_, err = w.s.AddComment(w.ctx, w.victor, ref, NewComment{Body: "x", Step: "nope"})
	wantCode(t, err, CodeNotFound)
}

func ptrTo[T any](v T) *T { return &v }

func TestComment_PauseAsAsk(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.step(ref, "Call")
	w.must(w.s.ClaimStep(w.ctx, w.pm, step))
	_, err := w.s.AddComment(w.ctx, w.pm, ref, NewComment{Body: "@victor which number?", PauseAsAsk: true})
	wantCode(t, err, CodeInvalid) // no step
	_, err = w.s.AddComment(w.ctx, w.pm, ref, NewComment{Body: "which number?", Step: "call", PauseAsAsk: true})
	wantCode(t, err, CodeInvalid) // nobody mentioned
	c, err := w.s.AddComment(w.ctx, w.pm, ref, NewComment{Body: "@victor which number?", Step: "call", PauseAsAsk: true})
	w.must(err)
	if !c.Asked {
		t.Fatalf("comment %+v", c)
	}
	sv := w.stepView(step)
	if sv.Step.State != StepWaiting || !slices.Equal(sv.Wait.To, []string{"victor"}) || sv.Wait.Prompt != "@victor which number?" {
		t.Fatalf("step %+v %+v", sv, sv.Wait)
	}
	if h := lastOf(w.history(ref), "step.asked"); h.data["comment_id"] != float64(c.ID) {
		t.Fatalf("history %+v", h.data)
	}
	if got := w.openAttention(ref); !slices.Equal(got, []string{"victor:mention"}) {
		t.Fatalf("attention %v", got)
	}
	// Answering is a write by victor: it clears the mention.
	w.must(w.s.AnswerStep(w.ctx, w.victor, step, "555-1234"))
	if got := w.openAttention(ref); len(got) != 0 {
		t.Fatalf("attention %v", got)
	}
}

// TestAttention_ClearedByWritesNotReads: a member's mention, steering,
// manual and driver items on a task clear when they write anything on it,
// not when they read it; unattended items and other tasks are left alone.
func TestAttention_ClearedByWritesNotReads(t *testing.T) {
	w := newWorld(t)
	ref, err := w.s.CreateTask(w.ctx, w.victor, NewTask{Board: "house", Title: "Paint", Driver: "pm"})
	w.must(err) // pm: unattended (no steps)
	other := w.task("Other")
	w.step(other, "Something")
	w.must(w.s.AddAttention(w.ctx, w.victor, other, "pm", "", ""))
	_, err = w.s.AddComment(w.ctx, w.victor, ref, NewComment{Body: "@pm have a look"})
	w.must(err) // pm: mention (and no steering: the mention covers it)
	w.must(w.s.AddAttention(w.ctx, w.victor, ref, "pm", "", "budget"))
	if got := w.openAttention(ref); !slices.Equal(got, []string{"pm:unattended", "pm:mention", "pm:manual"}) {
		t.Fatalf("attention %v", got)
	}
	// Reading clears nothing.
	_, err = w.s.TaskView(w.ctx, w.pm, ref)
	w.must(err)
	_, err = w.s.Resolve(w.ctx, w.pm, "paint", RefTask)
	w.must(err)
	if got := w.openAttention(ref); len(got) != 3 {
		t.Fatalf("a read cleared attention: %v", got)
	}
	// A refused write clears nothing either.
	wantCode(t, w.s.SetDecision(w.ctx, w.pm, ref, "colour", "red", ""), CodeReasonRequired)
	if got := w.openAttention(ref); len(got) != 3 {
		t.Fatalf("a refused write cleared attention: %v", got)
	}
	// Any write does, except for unattended, which reconcile owns.
	w.must(w.s.SetDecision(w.ctx, w.pm, ref, "colour", "red", "victor said so"))
	if got := w.openAttention(ref); !slices.Equal(got, []string{"pm:unattended"}) {
		t.Fatalf("attention %v", got)
	}
	cleared := 0
	for _, h := range w.history(ref) {
		if h.kind == "attention.cleared" && h.data["how"] == "write" {
			cleared++
			if h.data["member"] != "pm" || h.data["actor"] != "pm" {
				t.Fatalf("history %+v", h.data)
			}
		}
	}
	if cleared != 2 {
		t.Fatalf("%d attention.cleared entries", cleared)
	}
	if got := w.openAttention(other); !slices.Equal(got, []string{"pm:manual"}) {
		t.Fatalf("other task's attention %v", got)
	}
	// Another member's write clears only their own items.
	_, err = w.s.AddComment(w.ctx, w.victor, other, NewComment{Body: "@pm and me"})
	w.must(err)
	if got := w.openAttention(other); !slices.Equal(got, []string{"pm:manual", "pm:mention"}) {
		t.Fatalf("other task's attention %v", got)
	}
	// Adding yourself back survives the write that adds it.
	_, err = w.s.Ack(w.ctx, w.pm, other)
	w.must(err)
	w.must(w.s.AddAttention(w.ctx, w.pm, other, "pm", "", "later"))
	if got := w.openAttention(other); !slices.Equal(got, []string{"pm:manual"}) {
		t.Fatalf("other task's attention %v", got)
	}
	// The driver's item clears when the new driver works on the task.
	w.must(w.s.SetDriver(w.ctx, w.pm, ref, "victor", "handing over"))
	if got := w.openAttention(ref); !slices.Equal(got, []string{"victor:unattended", "victor:driver"}) {
		t.Fatalf("attention %v", got)
	}
	w.step(ref, "Start")
	if got := w.openAttention(ref); len(got) != 0 {
		t.Fatalf("attention %v", got)
	}
}

func TestAddAttention(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	w.step(ref, "Call")
	wantCode(t, w.s.AddAttention(w.ctx, w.victor, ref, "human", "", ""), CodeInvalid)
	wantCode(t, w.s.AddAttention(w.ctx, w.victor, ref, "eva", "", ""), CodeInvalid)
	wantCode(t, w.s.AddAttention(w.ctx, w.victor, ref, "pm", "nope", ""), CodeNotFound)
	w.must(w.s.AddAttention(w.ctx, w.victor, ref, "@pm", "call", ""))
	w.must(w.s.AddAttention(w.ctx, w.victor, ref, "pm", "call", "again"))
	v := w.view(ref)
	if len(v.Attention) != 1 || v.Attention[0].Step != "call" || v.Attention[0].ReasonText != "added by victor" {
		t.Fatalf("attention %+v", v.Attention)
	}
	if h := lastOf(w.history(ref), "attention.added"); h.data["step"] != "house/paint/call" || h.data["reason_kind"] != AttentionManual {
		t.Fatalf("history %+v", h.data)
	}
}

// waitStep is koll wait, answering only whether it went through.
func (w *world) waitStep(as Actor, ref SectionRef, spec WaitSpec) error {
	w.t.Helper()
	_, err := w.s.WaitStep(w.ctx, as, ref, spec)
	return err
}

func filterKind(hs []historyEntry, kind string) []historyEntry {
	var out []historyEntry
	for _, h := range hs {
		if h.kind == kind {
			out = append(out, h)
		}
	}
	return out
}
