package domain

import (
	"fmt"
	"strings"

	"github.com/boivie/koll/internal/store"
)

// holders lists the steps st comes after that are neither done nor
// dropped, in plan order: what keeps it from being ready.
func (c *cmd) holders(pc *planCtx, st store.Step) ([]store.Step, error) {
	links, err := c.tx.AfterLinks(c.ctx, pc.task.ID)
	if err != nil {
		return nil, err
	}
	after := map[int64]bool{}
	for _, l := range links {
		if l.StepID == st.ID {
			after[l.AfterID] = true
		}
	}
	var out []store.Step
	for _, s := range pc.steps {
		if after[s.ID] && s.State != StepDone && s.State != StepDropped {
			out = append(out, s)
		}
	}
	return out, nil
}

// endsEarly reports whether a holder is a timer whose turn has come: ending
// it now (completing it) is starting earlier than it allows, and changes
// nothing else in the plan.
func endsEarly(h store.Step) bool {
	return kindOf(h) == StepKindTimer && h.State == StepWaiting
}

// notReady refuses to what (claim, complete) an open step that is not
// ready: its task is not active, or a step it comes after is not done or
// dropped. Doing it anyway skips the order the plan was written in, which
// for a timer is the point of the plan, so the message says what holds the
// step and how to move each holder on, including ending a timer early.
func (c *cmd) notReady(pc *planCtx, st store.Step, what string) error {
	path := pc.itemPath(st.Slug)
	switch pc.task.State {
	case TaskActive:
	case TaskOnHold:
		return Errorf(CodeNotReady, "step %s is not ready: task %s is on hold; make it active again (koll task activate %s), then %s the step", path, pc.path(), pc.path(), what)
	default:
		return Errorf(CodeNotReady, "step %s is not ready: task %s is %s, so none of its steps is ready", path, pc.path(), pc.task.State)
	}
	hs, err := c.holders(pc, st)
	if err != nil {
		return err
	}
	if len(hs) == 0 {
		rs, err := loadRounds(c.ctx, c.tx.Reader, pc.task.ID)
		if err != nil || !rs.heldGate(st) {
			return err
		}
		return Errorf(CodeNotReady, "step %s is not ready: it came back no and is held until someone says what follows; "+
			"put steps in front of it (koll step add %s \"<title>\" --before %s), and its turn comes again when they are done",
			path, pc.path(), st.Slug)
	}
	if len(hs) == 1 {
		words, act, err := c.holderWords(pc, hs[0])
		if err != nil {
			return err
		}
		if act != "" {
			return Errorf(CodeNotReady, "step %s is not ready: it comes after %s: %s, then %s %s", path, words, act, what, path)
		}
		return Errorf(CodeNotReady, "step %s is not ready: it comes after %s; %s it when that is done or dropped", path, words, what)
	}
	lines := []string{fmt.Sprintf("step %s is not ready: it comes after %d steps that are not done or dropped:", path, len(hs))}
	for _, h := range hs {
		words, act, err := c.holderWords(pc, h)
		if err != nil {
			return err
		}
		if act != "" {
			words += ": " + act
		}
		lines = append(lines, "  - "+words)
	}
	lines = append(lines, fmt.Sprintf("%s %s when none is left", what, path))
	return Errorf(CodeNotReady, "%s", strings.Join(lines, "\n"))
}

// holderWords says what a step that holds another is, and what moves it
// on when someone can do that now.
func (c *cmd) holderWords(pc *planCtx, h store.Step) (string, string, error) {
	path := pc.itemPath(h.Slug)
	owner, err := c.ownerName(h)
	if err != nil {
		return "", "", err
	}
	switch owner {
	case KindHuman, KindAgent:
		owner = "any " + owner
	}
	switch kindOf(h) {
	case StepKindTimer:
		switch {
		case endsEarly(h) && h.Due != nil:
			return fmt.Sprintf("%s, a timer until %s", path, timeWords(*h.Due)), "end it now with koll complete " + path, nil
		case h.Due != nil:
			return fmt.Sprintf("%s, a timer until %s that has not started", path, timeWords(*h.Due)), "", nil
		case h.Within != "":
			return fmt.Sprintf("%s, a timer for %s that has not started", path, h.Within), "", nil
		}
		return path + ", a timer that has not started", "", nil
	case StepKindWait:
		w := path + ", a wait step"
		if owner != "" {
			w += " owned by " + owner
		}
		if h.Due != nil {
			w += " and due " + timeWords(*h.Due)
		}
		w += " that has not happened yet"
		// Whether or not its turn has come, completing a wait step says its
		// event happened.
		return w, "when it has, completing it says so (koll complete " + path + ")", nil
	}
	w := path + ", " + string(h.State)
	switch {
	case h.State == StepRunning:
		who, err := c.handleOf(h.ClaimedBy)
		if err != nil {
			return "", "", err
		}
		w += " and claimed by " + who
	case owner != "":
		w += " and owned by " + owner
	}
	return w, "", nil
}

// endHoldingTimers completes the timers holding st, when timers whose turn
// has come are all that hold it: each is recorded as completed by the
// caller, as koll complete would. Anything else holding st is left for
// notReady to name.
func (c *cmd) endHoldingTimers(pc *planCtx, st store.Step) error {
	if pc.task.State != TaskActive {
		return nil
	}
	hs, err := c.holders(pc, st)
	if err != nil {
		return err
	}
	for _, h := range hs {
		if !endsEarly(h) {
			return nil
		}
	}
	for _, h := range hs {
		data, err := c.stepData(pc.taskCtx, h)
		if err != nil {
			return err
		}
		if err := c.endWait(h, data); err != nil {
			return err
		}
		h.State, h.UpdatedAt = StepDone, c.now
		h.FinishedBy, h.FinishedAt = pc.me.ID, &c.now
		if err := c.tx.UpdateStep(c.ctx, h); err != nil {
			return err
		}
		pc.put(h)
		data["fields"], data["state_before"], data["human_owned_by_agent"] = map[string]any{}, StepWaiting, false
		data["ended_for"] = pc.itemPath(st.Slug)
		c.recordTask(pc.taskCtx, h.ID, "step.completed", "", data)
	}
	return nil
}
