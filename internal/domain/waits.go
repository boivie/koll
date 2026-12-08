package domain

import (
	"context"
	"strings"
	"time"

	"github.com/boivie/koll/internal/store"
)

// Wait flavors: an ask waits on members, a wait on the outside world or the
// clock.
const (
	FlavorAsk  = "ask"
	FlavorWait = "wait"
)

// Ask is what AskStep needs.
type Ask struct {
	To     []string // handles, or the human and agent pools
	Prompt string
}

// WaitSpec is what WaitStep needs, and what puts a new or edited step
// straight into waiting.
type WaitSpec struct {
	On    string // what the step waits on, outside Koll
	Until string // when it opens again by itself, in any form when.Parse reads
	Note  string
}

// pauseable refuses to pause a step that is not open or running, or that
// an agent would take from the member holding it.
func (c *cmd) pauseable(pc *planCtx, st store.Step, what string) error {
	switch st.State {
	case StepOpen, StepRunning:
	case StepWaiting:
		return Errorf(CodeConflict, "step %s is already waiting; end that wait first (koll answer, or koll resume) to %s it", pc.itemPath(st.Slug), what)
	default:
		return stateError(pc, st, what)
	}
	return c.heldByOther(pc, st)
}

// pause puts an open or running step into waiting on w, releasing any claim,
// and answers the history data the caller's entry starts with.
func (c *cmd) pause(pc *planCtx, st *store.Step, w store.Wait, targets []store.WaitTarget) (map[string]any, error) {
	data, err := c.stepData(pc.taskCtx, *st)
	if err != nil {
		return nil, err
	}
	if st.ClaimedBy != 0 {
		holder, err := c.handleOf(st.ClaimedBy)
		if err != nil {
			return nil, err
		}
		data["claimed_by"] = holder
	}
	w.StepID, w.CreatedBy, w.CreatedAt = st.ID, pc.me.ID, c.now
	id, err := c.tx.InsertWait(c.ctx, w, targets)
	if err != nil {
		return nil, err
	}
	data["state_before"], data["wait_id"] = st.State, id
	st.State, st.ClaimedBy, st.ClaimedAt, st.UpdatedAt = StepWaiting, 0, nil, c.now
	if err := c.tx.UpdateStep(c.ctx, *st); err != nil {
		return nil, err
	}
	pc.put(*st)
	return data, nil
}

// endWait resolves a waiting step's current wait on the caller's behalf, as
// part of a command that takes the step out of waiting, and notes in data
// which wait ended. A step that is not waiting has none.
func (c *cmd) endWait(st store.Step, data map[string]any) error {
	if st.State != StepWaiting {
		return nil
	}
	w, err := c.tx.CurrentWait(c.ctx, st.ID)
	if err != nil {
		return err
	}
	by, _ := c.actor.MemberID()
	if _, err := c.tx.ResolveWait(c.ctx, w.ID, c.now, by, nil); err != nil {
		return err
	}
	data["wait_id"], data["wait_flavor"] = w.ID, w.Flavor
	return nil
}

// askTargets reads whom an ask is for: board members by handle, or the
// human and agent pools. It answers them as stored and as history writes
// them.
func (c *cmd) askTargets(tc *taskCtx, to []string) ([]store.WaitTarget, []string, error) {
	var targets []store.WaitTarget
	var names []string
	seen := map[string]bool{}
	for _, h := range to {
		h = strings.TrimPrefix(strings.TrimSpace(h), "@")
		if h == "" || seen[h] {
			continue
		}
		seen[h] = true
		if reservedHandles[h] {
			targets = append(targets, store.WaitTarget{Pool: h})
		} else {
			m, err := c.boardMember(tc, h, "ask target")
			if err != nil {
				return nil, nil, err
			}
			targets = append(targets, store.WaitTarget{MemberID: m.ID})
		}
		names = append(names, h)
	}
	if len(targets) == 0 {
		return nil, nil, Errorf(CodeInvalid, "say whom to ask (--to): a member's handle, human or agent")
	}
	return targets, names, nil
}

// startAsk pauses a step as an ask to targets and records step.asked.
func (c *cmd) startAsk(pc *planCtx, st store.Step, to []string, prompt string, extra map[string]any) error {
	if kindOf(st) == StepKindTimer {
		return Errorf(CodeConflict, "step %s is a timer: nobody works it, so there is nothing to ask about; ask on the step after it", pc.itemPath(st.Slug))
	}
	if err := c.pauseable(pc, st, "ask about"); err != nil {
		return err
	}
	targets, names, err := c.askTargets(pc.taskCtx, to)
	if err != nil {
		return err
	}
	if strings.TrimSpace(prompt) == "" {
		return Errorf(CodeInvalid, "say what you are asking (--prompt)")
	}
	if err := checkText("prompt", prompt, maxTextLen); err != nil {
		return err
	}
	data, err := c.pause(pc, &st, store.Wait{Flavor: FlavorAsk, Prompt: prompt}, targets)
	if err != nil {
		return err
	}
	data["to"], data["prompt"] = names, prompt
	for k, v := range extra {
		data[k] = v
	}
	c.recordTask(pc.taskCtx, st.ID, "step.asked", "", data)
	return nil
}

// AskStep pauses a step on a question or request to members (or the human
// or agent pool): it is waiting, its claim is released, and it opens again
// when one of them answers. Any member may; agents cannot pause a step
// another member holds.
func (s *Service) AskStep(ctx context.Context, actor Actor, ref SectionRef, a Ask) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, st, err := c.openStep(ref)
		if err != nil {
			return err
		}
		if err := c.startAsk(pc, st, a.To, a.Prompt, nil); err != nil {
			return err
		}
		return c.reconcile(pc.taskCtx)
	})
	return err
}

// targetNames writes an ask's targets as history and the API do.
func (c *cmd) targetNames(ts []store.WaitTarget) ([]string, error) {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		if t.Pool != "" {
			out = append(out, t.Pool)
			continue
		}
		h, err := c.handleOf(t.MemberID)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, nil
}

// AnswerStep answers the ask a step waits on. The answer is kept verbatim on
// the wait and the step opens again, for its owner to turn the answer into
// fields, Decisions or plan changes. Anyone the ask is for may answer (a
// named member, or any member of a named pool), and so may any human.
func (s *Service) AnswerStep(ctx context.Context, actor Actor, ref SectionRef, answer string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, st, err := c.openStep(ref)
		if err != nil {
			return err
		}
		path := pc.itemPath(st.Slug)
		if st.State != StepWaiting {
			return Errorf(CodeConflict, "step %s is %s: it has no ask to answer", path, st.State)
		}
		w, err := c.tx.CurrentWait(c.ctx, st.ID)
		if err != nil {
			return err
		}
		if w.Flavor != FlavorAsk {
			return Errorf(CodeConflict, "step %s waits on %s, not on an answer; end the wait with koll resume", path, waitLabel(w))
		}
		targets, err := c.tx.WaitTargets(c.ctx, w.ID)
		if err != nil {
			return err
		}
		names, err := c.targetNames(targets)
		if err != nil {
			return err
		}
		mine := pc.me.Kind == KindHuman
		for _, t := range targets {
			if t.MemberID == pc.me.ID || t.Pool == pc.me.Kind {
				mine = true
			}
		}
		if !mine {
			return Errorf(CodeForbidden, "the ask on step %s is for %s; only they or a human can answer it", path, strings.Join(names, ", "))
		}
		if strings.TrimSpace(answer) == "" {
			return Errorf(CodeInvalid, "an answer cannot be empty")
		}
		if err := checkText("answer", answer, maxTextLen); err != nil {
			return err
		}
		if _, err := c.tx.ResolveWait(c.ctx, w.ID, c.now, pc.me.ID, &answer); err != nil {
			return err
		}
		st.State, st.UpdatedAt = StepOpen, c.now
		if err := c.tx.UpdateStep(c.ctx, st); err != nil {
			return err
		}
		data, err := c.stepData(pc.taskCtx, st)
		if err != nil {
			return err
		}
		askedBy, err := c.handleOf(w.CreatedBy)
		if err != nil {
			return err
		}
		data["answer"], data["asked_by"], data["to"], data["wait_id"] = answer, askedBy, names, w.ID
		c.recordTask(pc.taskCtx, st.ID, "step.answered", "", data)
		return c.reconcile(pc.taskCtx)
	})
	return err
}

// waitLabel says what a wait waits on, for messages.
func waitLabel(w store.Wait) string {
	switch {
	case w.WaitingOn != "":
		return w.WaitingOn
	case w.Until != nil:
		return "the time " + store.FormatTime(*w.Until)
	}
	return "something outside Koll"
}

// newWait checks a wait's spec and answers it as stored.
func (c *cmd) newWait(tc *taskCtx, spec WaitSpec) (store.Wait, error) {
	on := strings.TrimSpace(spec.On)
	if on == "" && strings.TrimSpace(spec.Until) == "" {
		return store.Wait{}, Errorf(CodeInvalid, "say what the step waits on (--on), until when (--until), or both")
	}
	if err := checkText("waiting on", on, maxTitleLen); err != nil {
		return store.Wait{}, err
	}
	note := strings.TrimSpace(spec.Note)
	if err := checkText("note", note, maxTextLen); err != nil {
		return store.Wait{}, err
	}
	w := store.Wait{Flavor: FlavorWait, WaitingOn: on, Prompt: note}
	if strings.TrimSpace(spec.Until) != "" {
		t, err := c.parseTime(tc, spec.Until)
		if err != nil {
			return store.Wait{}, err
		}
		if !t.After(c.now) {
			return store.Wait{}, Errorf(CodeInvalid, "until %s is not in the future", store.FormatTime(t))
		}
		w.Until = &t
	}
	return w, nil
}

// startWait pauses a step on w, which newWait made, and records
// step.wait_started.
func (c *cmd) startWait(pc *planCtx, st store.Step, w store.Wait, reason string) error {
	data, err := c.pause(pc, &st, w, nil)
	if err != nil {
		return err
	}
	data["waiting_on"], data["until"], data["note"] = w.WaitingOn, dueData(w.Until), w.Prompt
	c.recordTask(pc.taskCtx, st.ID, "step.wait_started", reason, data)
	return nil
}

// WaitStep pauses a step on something outside Koll, or until a time: it is
// waiting, its claim is released, and it leaves everyone's queue until it
// is resumed, completed, or its until passes. Any member may; agents
// cannot pause a step another member holds.
func (s *Service) WaitStep(ctx context.Context, actor Actor, ref SectionRef, spec WaitSpec) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, st, err := c.openStep(ref)
		if err != nil {
			return err
		}
		if kindOf(st) == StepKindTimer {
			return Errorf(CodeConflict, "step %s is a timer: move its due instead (koll step edit --until)", pc.itemPath(st.Slug))
		}
		if err := c.pauseable(pc, st, "pause"); err != nil {
			return err
		}
		w, err := c.newWait(pc.taskCtx, spec)
		if err != nil {
			return err
		}
		if err := c.startWait(pc, st, w, ""); err != nil {
			return err
		}
		return c.reconcile(pc.taskCtx)
	})
	return err
}

// ResumeStep ends a step's current wait early, an ask without an answer
// included: the step is open again. Any member may.
func (s *Service) ResumeStep(ctx context.Context, actor Actor, ref SectionRef) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, st, err := c.openStep(ref)
		if err != nil {
			return err
		}
		if st.State != StepWaiting {
			return Errorf(CodeConflict, "step %s is %s, not waiting: there is no wait to end", pc.itemPath(st.Slug), st.State)
		}
		if kindOf(st) == StepKindTimer {
			return Errorf(CodeConflict, "step %s is a timer: complete it to end it now, or move its due (koll step edit --until)", pc.itemPath(st.Slug))
		}
		w, err := c.tx.CurrentWait(c.ctx, st.ID)
		if err != nil {
			return err
		}
		if _, err := c.tx.ResolveWait(c.ctx, w.ID, c.now, pc.me.ID, nil); err != nil {
			return err
		}
		st.State, st.UpdatedAt = StepOpen, c.now
		if err := c.tx.UpdateStep(c.ctx, st); err != nil {
			return err
		}
		data, err := c.waitData(pc.taskCtx, st, w)
		if err != nil {
			return err
		}
		c.recordTask(pc.taskCtx, st.ID, "step.resumed", "", data)
		return c.reconcile(pc.taskCtx)
	})
	return err
}

// waitData is the history data of an entry that ends a wait: the step,
// and what the wait was.
func (c *cmd) waitData(tc *taskCtx, st store.Step, w store.Wait) (map[string]any, error) {
	data, err := c.stepData(tc, st)
	if err != nil {
		return nil, err
	}
	data["wait_id"], data["wait_flavor"] = w.ID, w.Flavor
	if w.Flavor == FlavorAsk {
		targets, err := c.tx.WaitTargets(c.ctx, w.ID)
		if err != nil {
			return nil, err
		}
		if data["to"], err = c.targetNames(targets); err != nil {
			return nil, err
		}
	} else {
		data["waiting_on"], data["until"] = w.WaitingOn, dueData(w.Until)
	}
	return data, nil
}

// NextWaitUntil is the earliest until of any current wait, for the
// scheduler to sleep until; false when no wait has one.
func (s *Service) NextWaitUntil(ctx context.Context) (time.Time, bool, error) {
	t, err := s.store.NextUntil(ctx)
	if err != nil || t == nil {
		return time.Time{}, false, err
	}
	return *t, true, nil
}

// ExpireDueWaits ends every current wait whose until has passed, each as a
// command by the clock: the step opens again and its task is reconciled,
// exactly as if a member had resumed it, so its owner hears of it through
// the usual step.ready. It answers how many it ended. A wait that ends
// otherwise in the meantime is left alone, so each wait expires once.
func (s *Service) ExpireDueWaits(ctx context.Context) (int, error) {
	late, err := s.ExpireDueWaitsLate(ctx)
	return len(late), err
}

// ExpireDueWaitsLate is ExpireDueWaits answering, for each wait it ended,
// how long after its until it did.
func (s *Service) ExpireDueWaitsLate(ctx context.Context) ([]time.Duration, error) {
	due, err := s.store.DueWaits(ctx, s.clock.Now())
	if err != nil {
		return nil, err
	}
	var late []time.Duration
	for _, w := range due {
		l, expired, err := s.expireWait(ctx, w.ID)
		if err != nil {
			return late, err
		}
		if expired {
			late = append(late, l)
		}
	}
	return late, nil
}

func (s *Service) expireWait(ctx context.Context, waitID int64) (time.Duration, bool, error) {
	expired := false
	var late time.Duration
	_, err := s.run(ctx, ClockActor(), func(c *cmd) error {
		w, err := c.tx.WaitByID(c.ctx, waitID)
		if err != nil {
			return err
		}
		if w.ResolvedAt != nil || w.Until == nil || w.Until.After(c.now) {
			return nil
		}
		st, err := c.tx.StepByID(c.ctx, w.StepID)
		if err != nil {
			return err
		}
		tc, err := c.openTaskByID(st.TaskID)
		if err != nil {
			return err
		}
		if expired, err = c.tx.ResolveWait(c.ctx, w.ID, c.now, 0, nil); err != nil || !expired {
			return err
		}
		late = c.now.Sub(*w.Until)
		if kindOf(st) == StepKindTimer {
			// A timer's wait is its due: the clock completes it.
			st.State, st.UpdatedAt, st.FinishedAt, st.FinishedBy = StepDone, c.now, &c.now, 0
			if err := c.tx.UpdateStep(c.ctx, st); err != nil {
				return err
			}
			data, err := c.waitData(tc, st, w)
			if err != nil {
				return err
			}
			data["fields"], data["state_before"], data["human_owned_by_agent"] = map[string]any{}, StepWaiting, false
			c.recordClock(tc, st.ID, "step.completed", data)
			return c.reconcile(tc)
		}
		st.State, st.UpdatedAt = StepOpen, c.now
		if err := c.tx.UpdateStep(c.ctx, st); err != nil {
			return err
		}
		data, err := c.waitData(tc, st, w)
		if err != nil {
			return err
		}
		c.recordTask(tc, st.ID, "step.wait_expired", "", data)
		return c.reconcile(tc)
	})
	return late, expired, err
}

// openTaskByID loads a task for a command nobody asked for (the clock's),
// so no board membership is checked and there is no caller.
func (c *cmd) openTaskByID(id int64) (*taskCtx, error) {
	t, err := c.tx.TaskByID(c.ctx, id)
	if err != nil {
		return nil, err
	}
	b, err := c.tx.BoardByID(c.ctx, t.BoardID)
	if err != nil {
		return nil, err
	}
	tc := &taskCtx{board: b, task: t, loc: time.UTC}
	c.opened(tc)
	return tc, nil
}

// PruneSignInLinks deletes sign-in links that have expired, used or not:
// they can never sign anyone in again. It answers how many it deleted.
func (s *Service) PruneSignInLinks(ctx context.Context) (int64, error) {
	var n int64
	_, err := s.run(ctx, ClockActor(), func(c *cmd) error {
		var err error
		n, err = c.tx.DeleteExpiredSignInLinks(c.ctx, c.now)
		return err
	})
	return n, err
}
