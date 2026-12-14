package domain

import (
	"strings"
	"testing"
	"time"
)

// sessionWorld is a world where pm has a full token and a session-only one,
// and two tasks on house, each with a step nobody owns.
type sessionWorld struct {
	*world
	full, only   Actor // pm with each token
	fullID       int64
	paint, fence TaskRef
}

func newSessionWorld(t *testing.T) *sessionWorld {
	t.Helper()
	w := &sessionWorld{world: newWorld(t)}
	pmID, _ := w.pm.MemberID()
	tok, _, err := w.s.IssueToken(w.ctx, OperatorActor(), "pm", "laptop", TokenFull)
	w.must(err)
	w.full, w.fullID = MemberActor(pmID).WithToken(tok.ID, false), tok.ID
	tok, _, err = w.s.IssueToken(w.ctx, OperatorActor(), "pm", "worktrees", TokenSession)
	w.must(err)
	w.only = MemberActor(pmID).WithToken(tok.ID, true)
	w.paint, w.fence = w.task("Paint"), w.task("Fence")
	w.step(w.paint, "Buy paint")
	w.step(w.paint, "Prime")
	w.step(w.fence, "Measure")
	return w
}

func (w *sessionWorld) activate(as Actor, ref TaskRef, label string) TaskSession {
	w.t.Helper()
	v, _, err := w.s.Activate(w.ctx, as, ref, label, "", 0)
	w.must(err)
	return v
}

func (w *sessionWorld) stepSession(ref SectionRef) int64 {
	w.t.Helper()
	v := w.view(TaskRef{Board: ref.Board, Task: ref.Task})
	st, err := w.st.StepBySlug(w.ctx, v.Task.ID, ref.Name)
	w.must(err)
	return st.SessionID
}

// queueLines is a queue as "path reason" lines.
func (w *sessionWorld) queueLines(as Actor) []string {
	w.t.Helper()
	items, err := w.s.Queue(w.ctx, as)
	w.must(err)
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.path() + " " + it.Reason
	}
	return out
}

func sameLines(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestActivate_TakesOverTheLiveSessionOnTheTask(t *testing.T) {
	w := newSessionWorld(t)
	a := w.activate(w.only, w.paint, "wt-a")
	other := w.activate(w.only, w.fence, "wt-c")
	w.clock.Advance(5 * time.Minute)
	b, took, err := w.s.Activate(w.ctx, w.only, w.paint, "wt-b", "", 0)
	w.must(err)
	if took == nil || took.ID != a.ID || took.EndedReason != SessionTakenOver || took.ReplacedBy != b.ID ||
		took.ReplacedByLabel != "wt-b" || !took.LastSeenAt.Equal(a.LastSeenAt) {
		t.Fatalf("took over %+v, want session %d ended by %d", took, a.ID, b.ID)
	}
	// The ended session can still be read, by its member and by a human on
	// its board.
	for _, as := range []Actor{w.only, w.victor} {
		v, err := w.s.TaskSessionByID(w.ctx, as, a.ID)
		w.must(err)
		if v.EndedReason != SessionTakenOver || v.ReplacedByLabel != "wt-b" {
			t.Fatalf("read back %+v", v)
		}
	}

	live, err := w.s.TaskSessions(w.ctx, w.victor, w.paint)
	w.must(err)
	if len(live) != 1 || live[0].ID != b.ID || live[0].Label != "wt-b" || live[0].Member != "pm" {
		t.Fatalf("live sessions on paint: %+v", live)
	}
	pmID, _ := w.pm.MemberID()
	_, err = w.s.ResolveSession(w.ctx, pmID, a.ID)
	e := wantCode(t, err, CodeSessionEnded)
	for _, want := range []string{`"wt-a"`, "house/paint", "taken over at 2027-03-01T09:05:00Z", `session "wt-b"`} {
		if !strings.Contains(e.Message, want) {
			t.Errorf("message %q does not say %s", e.Message, want)
		}
	}
	// Everything sent in the old session fails, reads as well as writes.
	_, err = w.s.Queue(w.ctx, w.only.InSession(a.ID))
	wantCode(t, err, CodeSessionEnded)
	wantCode(t, w.s.ClaimStep(w.ctx, w.only.InSession(a.ID), SectionRef{Board: "house", Task: "paint", Name: "buy-paint"}), CodeSessionEnded)
	// A session on another task is not touched.
	if _, err := w.s.ResolveSession(w.ctx, pmID, other.ID); err != nil {
		t.Fatalf("the session on fence: %v", err)
	}
	// Nor is someone else's session refused as ended: it is not theirs.
	victorID, _ := w.victor.MemberID()
	_, err = w.s.ResolveSession(w.ctx, victorID, b.ID)
	wantCode(t, err, CodeSessionEnded)
}

func TestSession_WritesOnlyToItsTask(t *testing.T) {
	w := newSessionWorld(t)
	a := w.activate(w.full, w.paint, "wt-a")
	in := w.full.InSession(a.ID)
	w.must(w.s.ClaimStep(w.ctx, in, SectionRef{Board: "house", Task: "paint", Name: "buy-paint"}))
	err := w.s.ClaimStep(w.ctx, in, SectionRef{Board: "house", Task: "fence", Name: "measure"})
	e := wantCode(t, err, CodeOutsideSession)
	if !strings.Contains(e.Message, "session on house/paint") || !strings.Contains(e.Message, "koll session start house/fence") {
		t.Errorf("message: %s", e.Message)
	}
	_, err = w.s.AddComment(w.ctx, in, w.fence, NewComment{Body: "hello"})
	wantCode(t, err, CodeOutsideSession)
	// Reads work everywhere.
	if _, err := w.s.TaskView(w.ctx, in, w.fence); err != nil {
		t.Fatal(err)
	}
}

func TestSession_AWriteFromElsewhereLandsInTheTasksSession(t *testing.T) {
	w := newSessionWorld(t)
	a := w.activate(w.only, w.paint, "wt-a")
	// A subagent in another directory sends no session: its write is the
	// parent's, found from the task it writes to.
	buy := SectionRef{Board: "house", Task: "paint", Name: "buy-paint"}
	w.must(w.s.ClaimStep(w.ctx, w.only, buy))
	if got := w.stepSession(buy); got != a.ID {
		t.Fatalf("step claimed under session %d, want %d", got, a.ID)
	}
	rows, err := w.st.HistoryForTask(w.ctx, w.view(w.paint).Task.ID)
	w.must(err)
	last := rows[len(rows)-1]
	for _, r := range rows {
		if r.Kind == "step.claimed" {
			last = r
		}
	}
	if last.Kind != "step.claimed" || last.SessionID != a.ID {
		t.Fatalf("history %s in session %d, want step.claimed in %d", last.Kind, last.SessionID, a.ID)
	}

	// A session-only token with no session on the task is refused.
	err = w.s.ClaimStep(w.ctx, w.only, SectionRef{Board: "house", Task: "fence", Name: "measure"})
	e := wantCode(t, err, CodeNoSession)
	if !strings.Contains(e.Message, "koll session start house/fence") {
		t.Errorf("message: %s", e.Message)
	}
	_, err = w.s.Queue(w.ctx, w.only)
	wantCode(t, err, CodeNoSession)
	// It can still read, create a task and activate.
	if _, err := w.s.TaskView(w.ctx, w.only, w.fence); err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.CreateTask(w.ctx, w.only, NewTask{Board: "house", Title: "Gutters"}); err != nil {
		t.Fatal(err)
	}

	// A full token writes where it always could, in no session.
	measure := SectionRef{Board: "house", Task: "fence", Name: "measure"}
	w.must(w.s.ClaimStep(w.ctx, w.full, measure))
	if got := w.stepSession(measure); got != 0 {
		t.Fatalf("a full token's claim outside a session is in session %d", got)
	}
}

func TestSessionQueue_IsTheTasksAndSaysWhoseRunningStepsAre(t *testing.T) {
	w := newSessionWorld(t)
	a := w.activate(w.only, w.paint, "wt-a")
	w.activate(w.only, w.fence, "wt-c")
	buy := SectionRef{Board: "house", Task: "paint", Name: "buy-paint"}
	w.must(w.s.ClaimStep(w.ctx, w.only, buy))

	sameLines(t, w.queueLines(w.only.InSession(a.ID)), []string{
		"house/paint/buy-paint running in this session",
		"house/paint/prime ready, unassigned",
	})
	// A full token outside any session sees the step as the session's.
	sameLines(t, w.queueLines(w.full), []string{
		`house/paint/buy-paint running in session "wt-a"`,
		"house/fence/measure ready, unassigned",
		"house/paint/prime ready, unassigned",
	})

	// Taken over, the step is to be resumed; claiming it brings it into the
	// new session.
	b := w.activate(w.only, w.paint, "wt-b")
	sameLines(t, w.queueLines(w.only.InSession(b.ID)), []string{
		"house/paint/buy-paint running, claimed by you: resume it",
		"house/paint/prime ready, unassigned",
	})
	w.must(w.s.ClaimStep(w.ctx, w.only.InSession(b.ID), buy))
	if got := w.stepSession(buy); got != b.ID {
		t.Fatalf("resumed into session %d, want %d", got, b.ID)
	}
	sameLines(t, w.queueLines(w.only.InSession(b.ID))[:1], []string{"house/paint/buy-paint running in this session"})
}

func TestDeactivate_RefusedWhileRunning(t *testing.T) {
	w := newSessionWorld(t)
	a := w.activate(w.only, w.paint, "wt-a")
	in := w.only.InSession(a.ID)
	buy := SectionRef{Board: "house", Task: "paint", Name: "buy-paint"}
	w.must(w.s.ClaimStep(w.ctx, in, buy))

	_, err := w.s.Deactivate(w.ctx, w.only, a.ID)
	e := wantCode(t, err, CodeConflict)
	if !strings.Contains(e.Message, "house/paint/buy-paint") {
		t.Errorf("message: %s", e.Message)
	}
	// Switching this directory to another task is refused alike.
	_, _, err = w.s.Activate(w.ctx, w.only, w.fence, "wt-a", "", a.ID)
	wantCode(t, err, CodeConflict)

	w.must(w.s.CompleteStep(w.ctx, in, buy, nil))
	b, _, err := w.s.Activate(w.ctx, w.only, w.fence, "wt-a", "", a.ID)
	w.must(err)
	pmID, _ := w.pm.MemberID()
	_, err = w.s.ResolveSession(w.ctx, pmID, a.ID)
	e = wantCode(t, err, CodeSessionEnded)
	if !strings.Contains(e.Message, "switched to another task") {
		t.Errorf("message: %s", e.Message)
	}
	v, err := w.s.Deactivate(w.ctx, w.only, b.ID)
	w.must(err)
	if v.EndedReason != SessionDeactivated || v.EndedAt == nil {
		t.Fatalf("deactivated: %+v", v)
	}
	// Deactivating it again answers it as it ended.
	if v, err = w.s.Deactivate(w.ctx, w.only, b.ID); err != nil || v.EndedReason != SessionDeactivated {
		t.Fatalf("again: %+v, %v", v, err)
	}
	_, err = w.s.Deactivate(w.ctx, w.victor, b.ID)
	wantCode(t, err, CodeNotFound)
}

func TestEndTaskSession_ByAHumanOrByRevokingItsToken(t *testing.T) {
	w := newSessionWorld(t)
	a := w.activate(w.only, w.paint, "wt-a")
	_, err := w.s.EndTaskSession(w.ctx, w.outsider, a.ID)
	wantCode(t, err, CodeNotFound)
	v, err := w.s.EndTaskSession(w.ctx, w.victor, a.ID)
	w.must(err)
	if v.EndedReason != SessionEnded || v.EndedBy != "victor" {
		t.Fatalf("ended: %+v", v)
	}
	pmID, _ := w.pm.MemberID()
	_, err = w.s.ResolveSession(w.ctx, pmID, a.ID)
	if e := wantCode(t, err, CodeSessionEnded); !strings.Contains(e.Message, "ended by victor") {
		t.Errorf("message: %s", e.Message)
	}

	b := w.activate(w.full, w.paint, "wt-b")
	_, err = w.s.RevokeToken(w.ctx, OperatorActor(), w.fullID)
	w.must(err)
	_, err = w.s.ResolveSession(w.ctx, pmID, b.ID)
	if e := wantCode(t, err, CodeSessionEnded); !strings.Contains(e.Message, "token that started it was revoked") {
		t.Errorf("message: %s", e.Message)
	}
}

func TestActivate_URLGoesOnTheStepsItClaims(t *testing.T) {
	w := newSessionWorld(t)
	_, _, err := w.s.Activate(w.ctx, w.full, w.paint, "wt-a", "not a link", 0)
	wantCode(t, err, CodeInvalid)
	const first, second = "https://claude.ai/code/session_01abc", "https://claude.ai/code/session_02def"
	a, _, err := w.s.Activate(w.ctx, w.full, w.paint, "wt-a", first, 0)
	w.must(err)
	if a.URL != first {
		t.Fatalf("session %+v", a)
	}
	buy := SectionRef{Board: "house", Task: "paint", Name: "buy-paint"}
	params := func() Params {
		t.Helper()
		v := w.view(w.paint)
		st, err := w.st.StepBySlug(w.ctx, v.Task.ID, buy.Name)
		w.must(err)
		ps, err := paramsOf(st)
		w.must(err)
		return ps
	}
	w.must(w.s.ClaimStep(w.ctx, w.full.InSession(a.ID), buy))
	if v, _ := params().get(SessionURLParam); v != first {
		t.Fatalf("params %v", params())
	}
	// A run that takes the task over with a session of its own brings the
	// step into it on its claim, and the step points at that run now.
	b, _, err := w.s.Activate(w.ctx, w.full, w.paint, "wt-b", second, 0)
	w.must(err)
	w.must(w.s.ClaimStep(w.ctx, w.full.InSession(b.ID), buy))
	if v, _ := params().get(SessionURLParam); v != second {
		t.Fatalf("params after the takeover %v", params())
	}
	// It stays when the step is done and the session ends.
	w.must(w.s.CompleteStep(w.ctx, w.full.InSession(b.ID), buy, nil))
	_, err = w.s.Deactivate(w.ctx, w.full, b.ID)
	w.must(err)
	if v, _ := params().get(SessionURLParam); v != second {
		t.Fatalf("params after the session ended %v", params())
	}
	// A session without one sets nothing.
	c, _, err := w.s.Activate(w.ctx, w.full, w.paint, "wt-c", "", 0)
	w.must(err)
	prime := SectionRef{Board: "house", Task: "paint", Name: "prime"}
	w.must(w.s.ClaimStep(w.ctx, w.full.InSession(c.ID), prime))
	v := w.view(w.paint)
	st, err := w.st.StepBySlug(w.ctx, v.Task.ID, "prime")
	w.must(err)
	if st.Params != "" {
		t.Fatalf("prime's params %q", st.Params)
	}
}
