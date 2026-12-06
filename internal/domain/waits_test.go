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
	wantCode(t, w.s.WaitStep(w.ctx, w.victor, step, WaitSpec{On: "x"}), CodeConflict)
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

func TestWaitAndResume(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.step(ref, "Quotes")
	wantCode(t, w.s.WaitStep(w.ctx, w.pm, step, WaitSpec{}), CodeInvalid)
	wantCode(t, w.s.WaitStep(w.ctx, w.pm, step, WaitSpec{Until: "2027-02-01"}), CodeInvalid) // in the past
	wantCode(t, w.s.WaitStep(w.ctx, w.pm, step, WaitSpec{Until: "soon"}), CodeInvalid)
	wantCode(t, w.s.ResumeStep(w.ctx, w.pm, step), CodeConflict)

	w.must(w.s.ClaimStep(w.ctx, w.pm, step))
	w.must(w.s.WaitStep(w.ctx, w.pm, step, WaitSpec{On: "3 painters", Until: "+2d", Note: "chase Friday"}))
	sv := w.stepView(step)
	until := w.clock.Now().Add(48 * time.Hour)
	if sv.Step.State != StepWaiting || sv.ClaimedBy != "" || sv.Wait.WaitingOn != "3 painters" || !sv.Wait.Until.Equal(until) || sv.Wait.Prompt != "chase Friday" {
		t.Fatalf("waiting %+v %+v", sv, sv.Wait)
	}
	h := lastOf(w.history(ref), "step.wait_started")
	if h.data["waiting_on"] != "3 painters" || h.data["claimed_by"] != "pm" || h.data["note"] != "chase Friday" {
		t.Fatalf("history %+v", h.data)
	}
	wantCode(t, w.s.AnswerStep(w.ctx, w.victor, step, "x"), CodeConflict)
	// A waiting step holds the task's turn.
	if w.view(ref).Task.Unattended {
		t.Fatal("unattended while a step waits")
	}
	w.must(w.s.ResumeStep(w.ctx, w.pm, step))
	if sv := w.stepView(step); sv.Step.State != StepOpen || !sv.Step.Ready || sv.Wait != nil {
		t.Fatalf("resumed %+v", sv)
	}
	if h := lastOf(w.history(ref), "step.resumed"); h.data["wait_flavor"] != FlavorWait || h.data["waiting_on"] != "3 painters" {
		t.Fatalf("history %+v", h.data)
	}
	// Resuming an unanswered ask withdraws it.
	w.must(w.s.AskStep(w.ctx, w.pm, step, Ask{To: []string{"victor"}, Prompt: "?"}))
	w.must(w.s.ResumeStep(w.ctx, w.pm, step))
	if h := lastOf(w.history(ref), "step.resumed"); !slices.Equal(anyStrings(h.data["to"]), []string{"victor"}) {
		t.Fatalf("history %+v", h.data)
	}
}

// TestWaitExpiresOnce: when until passes the clock opens the step, once,
// however often expiry runs, including when it runs long after the time
// (a server that was stopped).
func TestWaitExpiresOnce(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.step(ref, "Check deploy")
	later := w.step(ref, "Announce", "check-deploy")
	w.must(w.s.WaitStep(w.ctx, w.pm, step, WaitSpec{On: "deploy", Until: "+1h"}))
	other := w.step(ref, "Other")
	w.must(w.s.WaitStep(w.ctx, w.pm, other, WaitSpec{Until: "+3h"}))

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
	if sv := w.stepView(later); sv.Step.Ready {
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
	if h := lastOf(hs, "step.ready"); h.data["step"] != "house/paint/check-deploy" {
		t.Fatalf("ready %+v", h.data)
	}
	// Long after, both are past; only the one still waiting expires.
	w.clock.Advance(24 * time.Hour)
	if n, err := w.s.ExpireDueWaits(w.ctx); err != nil || n != 1 {
		t.Fatalf("expired %d, %v", n, err)
	}
	if _, ok, _ := w.s.NextWaitUntil(w.ctx); ok {
		t.Fatal("a wait is still due")
	}
	// A wait ended by hand does not expire later.
	w.must(w.s.WaitStep(w.ctx, w.pm, step, WaitSpec{Until: "+1h"}))
	w.must(w.s.ResumeStep(w.ctx, w.victor, step))
	w.clock.Advance(2 * time.Hour)
	if n, err := w.s.ExpireDueWaits(w.ctx); err != nil || n != 0 {
		t.Fatalf("expired %d after a resume, %v", n, err)
	}
}

func TestCompleteAndDropWaiting(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	step := w.stepWithFields(ref, "Quotes", "", FieldDef{Key: "quotes"})
	w.must(w.s.WaitStep(w.ctx, w.pm, step, WaitSpec{On: "painters", Until: "+1h"}))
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

func TestStepAddAndEditWaiting(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint")
	wantCode(t, func() error {
		_, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Spring", Wait: &WaitSpec{}})
		return err
	}(), CodeInvalid)
	sl, err := w.s.AddStep(w.ctx, w.victor, ref, NewStep{Title: "Paint", Wait: &WaitSpec{Until: "2027-05-01", Note: "not before spring"}})
	w.must(err)
	step := SectionRef{Board: "house", Task: ref.Task, Name: sl}
	if sv := w.stepView(step); sv.Step.State != StepWaiting || sv.Wait == nil || sv.Wait.Prompt != "not before spring" {
		t.Fatalf("added %+v", sv)
	}
	if got := kinds(withoutAttention(w.history(ref))); !slices.Equal(got[len(got)-2:], []string{"step.added", "step.wait_started"}) {
		t.Fatalf("history %v", got)
	}
	// The task is attended: a waiting step holds its turn.
	if w.view(ref).Task.Unattended {
		t.Fatal("unattended")
	}

	other := w.step(ref, "Other")
	wantCode(t, w.s.EditStep(w.ctx, w.pm, other, StepEdit{Wait: &WaitSpec{On: "x"}}), CodeReasonRequired)
	wantCode(t, w.s.EditStep(w.ctx, w.victor, step, StepEdit{Wait: &WaitSpec{On: "x"}}), CodeConflict) // already waiting
	title := "Other things"
	w.must(w.s.EditStep(w.ctx, w.pm, other, StepEdit{Title: &title, Wait: &WaitSpec{On: "the shop", Until: "+1d"}, Reason: "shop closed"}))
	if sv := w.stepView(other); sv.Step.State != StepWaiting || sv.Step.Title != title || sv.Wait.WaitingOn != "the shop" {
		t.Fatalf("edited %+v", sv)
	}
	hs := w.history(ref)
	if h := lastOf(hs, "step.wait_started"); h.reason != "shop closed" || h.data["step"] != "house/paint/other" {
		t.Fatalf("history %+v", h)
	}
	// The step's spring wait expires in May.
	w.clock.Advance(80 * 24 * time.Hour)
	if n, err := w.s.ExpireDueWaits(w.ctx); err != nil || n != 2 {
		t.Fatalf("expired %d, %v", n, err)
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
	w.must(w.s.SetTaskState(w.ctx, w.victor, ref, TaskOnHold, ""))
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
