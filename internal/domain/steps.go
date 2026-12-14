package domain

import (
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/boivie/koll/internal/store"
)

// openStep loads a step and its task's plan for a step command.
func (c *cmd) openStep(ref SectionRef) (*planCtx, store.Step, error) {
	pc, err := c.openPlan(ref.Board, ref.Task)
	if err != nil {
		return nil, store.Step{}, err
	}
	st, err := c.step(pc, ref.Name)
	return pc, st, err
}

// stepData is what every step command's history entry starts with: the step
// by path and title, and its owner.
func (c *cmd) stepData(tc *taskCtx, st store.Step) (map[string]any, error) {
	owner, err := c.ownerName(st)
	if err != nil {
		return nil, err
	}
	return map[string]any{"step": tc.itemPath(st.Slug), "step_title": st.Title, "owner": owner}, nil
}

// claimedError names who holds a step, so the caller knows whom to ask.
func (c *cmd) claimedError(pc *planCtx, st store.Step) error {
	who, err := c.handleOf(st.ClaimedBy)
	if err != nil {
		return err
	}
	e := Errorf(CodeClaimed, "step %s is claimed by %s; pick another step, or ask %s or a human to release it", pc.itemPath(st.Slug), who, who)
	e.Details.Claimant = who
	return e
}

// heldByOther refuses an agent finishing or dropping a step another member
// holds: the claim says someone is working it. Humans may, as they may
// release any claim.
func (c *cmd) heldByOther(pc *planCtx, st store.Step) error {
	if st.State == StepRunning && st.ClaimedBy != pc.me.ID && pc.isAgent() {
		return c.claimedError(pc, st)
	}
	return nil
}

// stateError refuses a command the step's state does not allow, saying what
// would.
func stateError(pc *planCtx, st store.Step, what string) error {
	path := pc.itemPath(st.Slug)
	switch st.State {
	case StepDone:
		if pc.isAgent() {
			return Errorf(CodeForbiddenForAgents, "step %s is done and agents cannot change a done step; comment on the task and @mention a human instead", path)
		}
		return Errorf(CodeConflict, "step %s is done; reopen it first (koll reopen) to %s it", path, what)
	case StepDropped:
		return Errorf(CodeConflict, "step %s was dropped; reopen it first (koll reopen) to %s it", path, what)
	case StepWaiting:
		switch kindOf(st) {
		case StepKindWait:
			return Errorf(CodeConflict, "step %s is a wait step and is waiting: complete it when it has happened, or end the wait now (koll resume) to %s it", path, what)
		case StepKindTimer:
			return Errorf(CodeConflict, "step %s is a timer and is waiting until its due: complete it to end it now, or move its due (koll step edit --until)", path)
		}
		return Errorf(CodeConflict, "step %s is waiting; it opens again when its wait ends: answer its ask (koll answer) or end the wait now (koll resume)", path)
	}
	return Errorf(CodeConflict, "step %s is %s; you cannot %s it", path, st.State, what)
}

// ClaimStep moves a ready step to running, held by the caller, so nobody
// else starts it. Claiming a step the caller already holds resumes it and
// changes nothing. A step that is not ready is refused with not_ready,
// naming what holds it: the plan's order is what keeps a step from starting
// before a timer has run, so claiming past it is never an accident.
func (s *Service) ClaimStep(ctx context.Context, actor Actor, ref SectionRef) error {
	return s.claimStep(ctx, actor, ref, false)
}

// ClaimStepNow claims a step held only by timers whose turn has come,
// ending them first (each is completed, as koll complete would), all in one
// change: starting a step earlier than its timers allow, said once. Any
// other holder refuses it as ClaimStep does.
func (s *Service) ClaimStepNow(ctx context.Context, actor Actor, ref SectionRef) error {
	return s.claimStep(ctx, actor, ref, true)
}

func (s *Service) claimStep(ctx context.Context, actor Actor, ref SectionRef, endTimers bool) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, st, err := c.openStep(ref)
		if err != nil {
			return err
		}
		if st.State == StepOpen || st.State == StepWaiting {
			// Before the state: a waiting wait step is not claimed when its
			// wait ends either, and saying why helps more than "waiting".
			if err := notForWaits(pc, st, "claimed"); err != nil {
				return err
			}
		}
		switch st.State {
		case StepRunning:
			if st.ClaimedBy != pc.me.ID {
				return c.claimedError(pc, st)
			}
			// Resuming a step held under another session (one that ended)
			// brings it into this one.
			if pc.session == 0 || st.SessionID == pc.session {
				return nil
			}
			st.SessionID = pc.session
			if _, err := c.sessionURLParam(pc.session, &st); err != nil {
				return err
			}
			return c.tx.UpdateStep(c.ctx, st)
		case StepOpen:
		default:
			return stateError(pc, st, "claim")
		}
		if endTimers {
			if err := c.endHoldingTimers(pc, st); err != nil {
				return err
			}
		}
		if err := c.notReady(pc, st, "claim"); err != nil {
			return err
		}
		ok, err := c.tx.ClaimStep(c.ctx, st.ID, pc.me.ID, pc.session, c.now)
		if err != nil {
			return err
		}
		if !ok {
			// Someone got there first; say who.
			if st, err = c.tx.StepByID(c.ctx, st.ID); err != nil {
				return err
			}
			if st.State == StepRunning {
				return c.claimedError(pc, st)
			}
			return stateError(pc, st, "claim")
		}
		// Claimed in a session with a link to the agent's own session, the
		// step keeps the link, so whoever reads it later finds the run.
		if st, err = c.tx.StepByID(c.ctx, st.ID); err != nil {
			return err
		}
		sessionURL, err := c.sessionURLParam(pc.session, &st)
		if err != nil {
			return err
		}
		if sessionURL != "" {
			if err := c.tx.UpdateStep(c.ctx, st); err != nil {
				return err
			}
		}
		data, err := c.stepData(pc.taskCtx, st)
		if err != nil {
			return err
		}
		if sessionURL != "" {
			data[SessionURLParam] = sessionURL
		}
		c.recordTask(pc.taskCtx, st.ID, "step.claimed", "", data)
		return c.reconcile(pc.taskCtx)
	})
	return err
}

// ReleaseStep gives up a claim: the step goes back to open. The member who
// holds it may, and so may any human; agents cannot release each other's
// claims.
func (s *Service) ReleaseStep(ctx context.Context, actor Actor, ref SectionRef) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, st, err := c.openStep(ref)
		if err != nil {
			return err
		}
		path := pc.itemPath(st.Slug)
		if st.State != StepRunning {
			return Errorf(CodeConflict, "step %s is %s, not running: there is no claim to release", path, st.State)
		}
		holder, err := c.handleOf(st.ClaimedBy)
		if err != nil {
			return err
		}
		if st.ClaimedBy != pc.me.ID && pc.isAgent() {
			e := Errorf(CodeForbiddenForAgents, "step %s is claimed by %s; only %s or a human can release it", path, holder, holder)
			e.Details.Claimant = holder
			return e
		}
		st.State, st.ClaimedBy, st.ClaimedAt, st.UpdatedAt = StepOpen, 0, nil, c.now
		if err := c.tx.UpdateStep(c.ctx, st); err != nil {
			return err
		}
		data, err := c.stepData(pc.taskCtx, st)
		if err != nil {
			return err
		}
		data["claimed_by"] = holder
		c.recordTask(pc.taskCtx, st.ID, "step.released", "", data)
		return c.reconcile(pc.taskCtx)
	})
	return err
}

// fieldByKey finds a step's field, or refuses naming the fields it has.
func fieldByKey(path string, fields []store.Field, key string) (store.Field, error) {
	keys := make([]string, len(fields))
	for i, f := range fields {
		if f.Key == key {
			return f, nil
		}
		keys[i] = f.Key
	}
	if len(keys) == 0 {
		return store.Field{}, Errorf(CodeInvalid, "step %s has no fields; add one with koll step edit --field", path)
	}
	return store.Field{}, Errorf(CodeInvalid, "step %s has no field %q; its fields are %s", path, key, strings.Join(keys, ", "))
}

// checkFieldValue checks a value for a field and returns it as it is kept.
func checkFieldValue(key, value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", Errorf(CodeInvalid, "field %s: a value cannot be empty", key)
	}
	value, err := checkLink("field", key, value)
	if err != nil {
		return "", err
	}
	return value, checkText("field "+key, value, maxTextLen)
}

// SetField fills one of a step's fields, or changes a filled one. Filling an
// empty field adds and needs no version; changing a filled one overwrites,
// so it needs the step's version. Any member may, except that agents cannot
// change a done step; a human may, to fix a done step's outputs.
func (s *Service) SetField(ctx context.Context, actor Actor, ref SectionRef, key, value string, version int) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, st, err := c.openStep(ref)
		if err != nil {
			return err
		}
		path := pc.itemPath(st.Slug)
		if st.State == StepDone && pc.isAgent() {
			return stateError(pc, st, "change")
		}
		fields, err := c.tx.Fields(c.ctx, st.ID)
		if err != nil {
			return err
		}
		f, err := fieldByKey(path, fields, key)
		if err != nil {
			return err
		}
		if value, err = checkFieldValue(key, value); err != nil {
			return err
		}
		if f.Value != nil && *f.Value == value {
			return nil
		}
		if f.Value != nil || version != 0 {
			if err := checkVersion("step "+path, st.Version, version); err != nil {
				return err
			}
		}
		if err := c.tx.FillField(c.ctx, st.ID, key, value, pc.me.ID, c.now); err != nil {
			return err
		}
		st.Version++
		st.UpdatedAt = c.now
		if err := c.tx.UpdateStep(c.ctx, st); err != nil {
			return err
		}
		data, err := c.stepData(pc.taskCtx, st)
		if err != nil {
			return err
		}
		humanOwned, err := c.humanOwned(st.OwnerKind, st.OwnerMemberID)
		if err != nil {
			return err
		}
		data["key"], data["value"], data["step_state"] = key, value, st.State
		if f.Value != nil {
			data["previous"] = *f.Value
		}
		data["human_owned_by_agent"] = humanOwned && pc.isAgent()
		c.recordTask(pc.taskCtx, st.ID, "step.field_set", "", data)
		return c.reconcile(pc.taskCtx)
	})
	return err
}

// CompleteStep marks a ready open step, or a running or waiting one, done,
// first filling the fields given; a waiting step's wait ends with it, so
// completing a timer ends it early. It is refused with missing_fields while a required field is empty;
// the failed attempt is still recorded in history, but nothing else changes
// (the fields given are not kept). A given field that is already filled with
// another value is refused: that overwrites, which koll field set does with a
// version. Any member may; agents cannot finish a step another member holds.
func (s *Service) CompleteStep(ctx context.Context, actor Actor, ref SectionRef, given map[string]string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, st, err := c.openStep(ref)
		if err != nil {
			return err
		}
		path := pc.itemPath(st.Slug)
		if st.State != StepOpen && st.State != StepRunning && st.State != StepWaiting {
			return stateError(pc, st, "complete")
		}
		if err := c.heldByOther(pc, st); err != nil {
			return err
		}
		// Completing an open step is claiming and finishing it at once, so it
		// takes a ready step too. A running or waiting step already had its
		// turn. A wait step is the exception: its event can happen before its
		// turn, and saying so then is a fact, not work done out of order; the
		// steps after it still wait for everything else they come after.
		if st.State == StepOpen && kindOf(st) != StepKindWait {
			if err := c.notReady(pc, st, "complete"); err != nil {
				return err
			}
		}
		fields, err := c.tx.Fields(c.ctx, st.ID)
		if err != nil {
			return err
		}
		keys := make([]string, 0, len(given))
		for k := range given {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fill := map[string]bool{}
		for _, k := range keys {
			f, err := fieldByKey(path, fields, k)
			if err != nil {
				return err
			}
			if given[k], err = checkFieldValue(k, given[k]); err != nil {
				return err
			}
			switch {
			case f.Value == nil:
				fill[k] = true
			case *f.Value != given[k]:
				return Errorf(CodeConflict, "field %s of step %s is already filled with another value; change it with koll field set --version", k, path)
			}
		}
		data, err := c.stepData(pc.taskCtx, st)
		if err != nil {
			return err
		}
		var missing []string
		for _, f := range fields {
			if f.Required && f.Value == nil && !fill[f.Key] {
				missing = append(missing, f.Key)
			}
		}
		if len(missing) > 0 {
			data["missing"] = missing
			c.recordTask(pc.taskCtx, st.ID, "step.completion_failed", "", data)
			e := Errorf(CodeMissingFields, "step %s is not done: fill its required fields first (--field key=value): %s", path, strings.Join(missing, ", "))
			e.Details.MissingFields = missing
			return keepHistory(e)
		}
		filled := map[string]any{}
		for _, f := range fields {
			if !fill[f.Key] {
				continue
			}
			if err := c.tx.FillField(c.ctx, st.ID, f.Key, given[f.Key], pc.me.ID, c.now); err != nil {
				return err
			}
			filled[f.Key] = given[f.Key]
		}
		if len(filled) > 0 {
			st.Version++
		}
		// Finishing a waiting step ends its wait: whatever it waited on no
		// longer matters.
		if err := c.endWait(st, data); err != nil {
			return err
		}
		stateBefore := st.State
		st.State, st.ClaimedBy, st.ClaimedAt, st.UpdatedAt = StepDone, 0, nil, c.now
		st.FinishedBy, st.FinishedAt = pc.me.ID, &c.now
		if err := c.tx.UpdateStep(c.ctx, st); err != nil {
			return err
		}
		humanOwned, err := c.humanOwned(st.OwnerKind, st.OwnerMemberID)
		if err != nil {
			return err
		}
		data["fields"], data["state_before"] = filled, stateBefore
		data["human_owned_by_agent"] = humanOwned && pc.isAgent()
		c.recordTask(pc.taskCtx, st.ID, "step.completed", "", data)
		return c.reconcile(pc.taskCtx)
	})
	return err
}

// DropStep marks a step no longer relevant. Everyone gives a reason: a
// dropped step is work someone decided not to do. Agents cannot drop a done
// step or one another member holds. Dropping a dropped step changes nothing.
func (s *Service) DropStep(ctx context.Context, actor Actor, ref SectionRef, reason string) error {
	return s.DropStepInstead(ctx, actor, ref, reason, nil)
}

// DropStepInstead drops a step as DropStep does, and when instead names
// steps of the task, the unfinished steps that came after it, other than
// those, come after them instead, in the same change: the plan goes another
// way rather than on without it. The named steps keep their own links, and
// finished steps keep theirs. A dropped step does not hold up the steps
// after it, which is right for work not needed and wrong for a route that
// failed.
func (s *Service) DropStepInstead(ctx context.Context, actor Actor, ref SectionRef, reason string, instead []string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, st, err := c.openStep(ref)
		if err != nil {
			return err
		}
		reason = strings.TrimSpace(reason)
		if reason == "" {
			return Errorf(CodeReasonRequired, "give a reason to drop a step (--reason)")
		}
		if err := checkText("reason", reason, maxStateReasonLen); err != nil {
			return err
		}
		switch st.State {
		case StepDropped:
			if len(instead) > 0 {
				return Errorf(CodeConflict, "step %s was dropped already, and the steps after it were not moved: reopen it (koll reopen) and drop it again with --instead", pc.itemPath(st.Slug))
			}
			return nil
		case StepDone:
			return stateError(pc, st, "drop")
		}
		if err := c.heldByOther(pc, st); err != nil {
			return err
		}
		insteadIDs, err := pc.insteadList(st, instead)
		if err != nil {
			return err
		}
		if len(insteadIDs) == 0 {
			if err := c.droppingANo(pc, st); err != nil {
				return err
			}
		}
		data, err := c.stepData(pc.taskCtx, st)
		if err != nil {
			return err
		}
		if err := c.endWait(st, data); err != nil {
			return err
		}
		stateBefore := st.State
		st.State, st.DropReason, st.ClaimedBy, st.ClaimedAt, st.UpdatedAt = StepDropped, reason, 0, nil, c.now
		st.FinishedBy, st.FinishedAt = pc.me.ID, &c.now
		if err := c.tx.UpdateStep(c.ctx, st); err != nil {
			return err
		}
		pc.put(st)
		humanOwned, err := c.humanOwned(st.OwnerKind, st.OwnerMemberID)
		if err != nil {
			return err
		}
		data["state_before"] = stateBefore
		data["human_owned_by_agent"] = humanOwned && pc.isAgent()
		var moves []afterMove
		if len(insteadIDs) > 0 {
			if moves, err = c.moveAfter(pc, st, insteadIDs); err != nil {
				return err
			}
			names, moved := make([]string, 0, len(insteadIDs)), make([]string, 0, len(moves))
			for _, id := range insteadIDs {
				if err := c.tx.InsertReplacement(c.ctx, st.ID, id); err != nil {
					return err
				}
				names = append(names, pc.itemPath(pc.stepByID(id).Slug))
			}
			for _, m := range moves {
				moved = append(moved, pc.itemPath(pc.stepByID(m.stepID).Slug))
			}
			data["instead"], data["moved"] = names, moved
		}
		c.recordTask(pc.taskCtx, st.ID, "step.dropped", reason, data)
		for _, m := range moves {
			if err := c.afterMoved(pc, pc.stepByID(m.stepID), m.after, reason); err != nil {
				return err
			}
		}
		return c.reconcile(pc.taskCtx)
	})
	return err
}

// droppingANo refuses to drop, as not needed, a gate whose last answer was
// no while unfinished steps come after it: they waited for a yes, and a
// dropped step holds up nothing, so they would go on as if the answer had
// been yes. The refusal names them and the two ways out.
func (c *cmd) droppingANo(pc *planCtx, st store.Step) error {
	rs, err := loadRounds(c.ctx, c.tx.Reader, pc.task.ID)
	if err != nil || !rs.answeredNo(st) {
		return err
	}
	links, err := c.tx.AfterLinks(c.ctx, pc.task.ID)
	if err != nil {
		return err
	}
	var waiting []string
	for _, l := range links {
		if l.AfterID != st.ID {
			continue
		}
		if s := pc.stepByID(l.StepID); s.State != StepDone && s.State != StepDropped {
			waiting = append(waiting, pc.itemPath(s.Slug))
		}
	}
	if len(waiting) == 0 {
		return nil
	}
	path := pc.itemPath(st.Slug)
	return Errorf(CodeConflict, "step %s came back no (%s), and %s come after it: dropped, it would let them go on as if the answer were yes. "+
		"Say what they come after now (koll drop %s --reason … --instead <steps>), or drop them first",
		path, oneLine(rs.latest[st.ID].Note), strings.Join(waiting, ", "), path)
}

// insteadList resolves the steps a dropped step is replaced by. A step
// cannot replace itself, and a dropped one replaces nothing: the steps
// after it would be ready at once.
func (pc *planCtx) insteadList(st store.Step, slugs []string) ([]int64, error) {
	var ids []int64
	for _, sl := range slugs {
		name := strings.TrimSpace(sl)
		if i := strings.LastIndexByte(name, '/'); i >= 0 {
			name = name[i+1:]
		}
		if name == "" {
			continue
		}
		by, err := pc.step(name)
		if err != nil {
			return nil, Errorf(CodeInvalid, "instead %q: task %s has no step %q", sl, pc.path(), name)
		}
		switch {
		case by.ID == st.ID:
			return nil, Errorf(CodeInvalid, "instead %q: a step cannot replace itself", sl)
		case by.State == StepDropped:
			return nil, Errorf(CodeInvalid, "instead %q: step %s was dropped, so the steps after %s would not wait for anything; name the steps of the other route", sl, pc.itemPath(by.Slug), pc.itemPath(st.Slug))
		}
		if !slices.Contains(ids, by.ID) {
			ids = append(ids, by.ID)
		}
	}
	return ids, nil
}

// afterMove is a step whose after a drop with --instead changed.
type afterMove struct {
	stepID int64
	after  []int64
}

// moveAfter makes the unfinished steps that came after dropped, other than
// the steps in instead, come after those steps instead, and answers what it
// moved. A link already implied by another of the step's links is left
// out, so the plan says each order once.
func (c *cmd) moveAfter(pc *planCtx, dropped store.Step, instead []int64) ([]afterMove, error) {
	links, err := c.tx.AfterLinks(c.ctx, pc.task.ID)
	if err != nil {
		return nil, err
	}
	after := map[int64][]int64{}
	for _, l := range links {
		after[l.StepID] = append(after[l.StepID], l.AfterID)
	}
	var moves []afterMove
	for _, s := range pc.steps {
		if s.State == StepDone || s.State == StepDropped || slices.Contains(instead, s.ID) || !slices.Contains(after[s.ID], dropped.ID) {
			continue
		}
		ids := slices.DeleteFunc(slices.Clone(after[s.ID]), func(id int64) bool { return id == dropped.ID })
		for _, id := range instead {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		after[s.ID] = ids
		moves = append(moves, afterMove{stepID: s.ID, after: ids})
	}
	// Implied links are dropped once every move is known, since a step's
	// order can run through another moved step.
	for i, m := range moves {
		ids := m.after
		for _, id := range instead {
			if slices.ContainsFunc(ids, func(o int64) bool { return o != id && pc.comesAfter(after, o, id) }) {
				ids = slices.DeleteFunc(ids, func(x int64) bool { return x == id })
			}
		}
		moves[i].after, after[m.stepID] = ids, ids
	}
	for _, m := range moves {
		if err := c.checkCycle(pc, m.stepID, m.after); err != nil {
			e, _ := AsError(err)
			return nil, Errorf(CodeInvalid, "--instead cannot put %s after the steps named: %s", pc.itemPath(pc.stepByID(m.stepID).Slug), e.Message)
		}
		if err := c.tx.SetAfter(c.ctx, m.stepID, m.after); err != nil {
			return nil, err
		}
	}
	return moves, nil
}

// comesAfter reports whether step a comes after step b, through any chain
// of after links. A chain through a dropped step orders nothing: it holds
// up no step after it.
func (pc *planCtx) comesAfter(after map[int64][]int64, a, b int64) bool {
	seen := map[int64]bool{}
	var walk func(id int64) bool
	walk = func(id int64) bool {
		for _, next := range after[id] {
			if next == b {
				return true
			}
			if !seen[next] && pc.stepByID(next).State != StepDropped {
				seen[next] = true
				if walk(next) {
					return true
				}
			}
		}
		return false
	}
	return walk(a)
}

// ReopenStep puts a done or dropped step back to open, keeping its field
// values. Only humans reopen a done step. Any member may reopen a dropped
// one, so a step dropped by mistake is never lost; agents give a reason.
func (s *Service) ReopenStep(ctx context.Context, actor Actor, ref SectionRef, reason string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, st, err := c.openStep(ref)
		if err != nil {
			return err
		}
		path := pc.itemPath(st.Slug)
		switch st.State {
		case StepDone:
			if pc.isAgent() {
				return Errorf(CodeForbiddenForAgents, "step %s is done and only a human can reopen it; comment on the task and @mention a human instead", path)
			}
		case StepDropped:
			if err := needReason(pc.taskCtx, reason, "reopen a dropped step"); err != nil {
				return err
			}
		default:
			return Errorf(CodeConflict, "step %s is %s; only a done or dropped step can be reopened", path, st.State)
		}
		if err := checkText("reason", reason, maxStateReasonLen); err != nil {
			return err
		}
		stateBefore := st.State
		st.State, st.DropReason, st.UpdatedAt = StepOpen, "", c.now
		st.FinishedBy, st.FinishedAt = 0, nil
		// It starts again on its next turn: a wait step or timer waits anew.
		st.StartedAt = nil
		if err := c.tx.UpdateStep(c.ctx, st); err != nil {
			return err
		}
		if err := c.tx.SetStepOverdue(c.ctx, st.ID, nil); err != nil {
			return err
		}
		data, err := c.stepData(pc.taskCtx, st)
		if err != nil {
			return err
		}
		data["state_before"] = stateBefore
		c.recordTask(pc.taskCtx, st.ID, "step.reopened", reason, data)
		return c.reconcile(pc.taskCtx)
	})
	return err
}

// SetDriver hands a task to another driver, who must be a member of its
// board, never a pool. The new driver is added to Attention, unless they
// made the change themselves, and an open unattended item moves to them.
// Any member may; agents give a reason.
func (s *Service) SetDriver(ctx context.Context, actor Actor, ref TaskRef, handle, reason string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		tc, err := c.openTask(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		if err := needReason(tc, reason, "change the driver"); err != nil {
			return err
		}
		if reservedHandles[handle] {
			return Errorf(CodeInvalid, "driver %q: a driver is one specific member, not the %s pool", handle, handle)
		}
		m, err := c.boardMember(tc, handle, "driver")
		if err != nil {
			return err
		}
		if m.ID == tc.task.DriverID {
			return nil
		}
		before, err := c.handleOf(tc.task.DriverID)
		if err != nil {
			return err
		}
		tc.task.DriverID = m.ID
		if err := c.saveTask(tc); err != nil {
			return err
		}
		c.recordTask(tc, 0, "task.driver_changed", reason, map[string]any{"driver": m.Handle, "driver_before": before})
		if m.ID != tc.me.ID {
			if err := c.addAttention(tc, m.ID, 0, AttentionDriver, "you are now the task's driver"); err != nil {
				return err
			}
		}
		return c.reconcile(tc)
	})
	return err
}
