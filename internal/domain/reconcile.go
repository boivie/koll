package domain

import "github.com/boivie/koll/internal/store"

// ready reports which of a task's steps are ready: the task is active, the
// step is open, and every step it comes after is done or dropped. It is the
// one definition of readiness; reconcile stores what it answers.
func ready(taskState string, steps []store.Step, links []store.After) map[int64]bool {
	out := map[int64]bool{}
	if taskState != TaskActive {
		return out
	}
	finished := map[int64]bool{}
	for _, s := range steps {
		finished[s.ID] = s.State == StepDone || s.State == StepDropped
	}
	blocked := map[int64]bool{}
	for _, l := range links {
		if !finished[l.AfterID] {
			blocked[l.StepID] = true
		}
	}
	for _, s := range steps {
		if s.State == StepOpen && !blocked[s.ID] {
			out[s.ID] = true
		}
	}
	return out
}

// unattended reports whether an active task has no turn: none of its steps
// is running, waiting or ready, so it is its driver's turn. It also says why,
// for the driver. It is the one definition; reconcile stores what it
// answers.
func unattended(taskState string, steps []store.Step, isReady map[int64]bool) (bool, string) {
	if taskState != TaskActive {
		return false, ""
	}
	finished := 0
	for _, s := range steps {
		switch {
		case s.State == StepRunning || s.State == StepWaiting || isReady[s.ID]:
			return false, ""
		case s.State == StepDone || s.State == StepDropped:
			finished++
		}
	}
	switch {
	case len(steps) == 0:
		return true, whyNoSteps
	case finished == len(steps):
		return true, whyAllDone
	}
	return true, whyNothingReady
}

// takeTurns starts the wait of every wait step and timer whose turn has
// come (takesTurn), in the command that brought it, so such a step is never
// seen ready in between. A timer the clock completes at once can bring the
// next turns, so it goes on until no turn starts, and answers the steps as
// they are then and which of them are ready.
func (c *cmd) takeTurns(tc *taskCtx) ([]store.Step, map[int64]bool, error) {
	links, err := c.tx.AfterLinks(c.ctx, tc.task.ID)
	if err != nil {
		return nil, nil, err
	}
	for {
		steps, err := c.tx.Steps(c.ctx, tc.task.ID)
		if err != nil {
			return nil, nil, err
		}
		want := ready(tc.task.State, steps, links)
		started := false
		for _, s := range steps {
			if !want[s.ID] || !takesTurn(s) {
				continue
			}
			if err := c.startTurn(tc, s); err != nil {
				return nil, nil, err
			}
			started = true
		}
		if !started {
			return steps, want, nil
		}
	}
}

// reconcile brings what is derived from a task's steps up to date: each
// step's ready flag, and whether the task is unattended. A step that
// becomes ready gets a step.ready history entry, which is what tells its
// owner it is their turn. A task that becomes unattended puts its driver in
// Attention; one that has a turn again, or leaves active, clears that item.
// Wait steps past their due are reported (reconcileOverdue).
// It acts only on a change, so a driver who acked the item is not asked
// again until the task has had a turn in between. Every command that changes
// a task calls it last, so the derived state is right whichever command ran.
func (c *cmd) reconcile(tc *taskCtx) error {
	steps, want, err := c.takeTurns(tc)
	if err != nil {
		return err
	}
	for _, s := range steps {
		if want[s.ID] == s.Ready {
			continue
		}
		if err := c.tx.SetStepReady(c.ctx, s.ID, want[s.ID]); err != nil {
			return err
		}
		if !want[s.ID] {
			continue
		}
		owner, err := c.ownerName(s)
		if err != nil {
			return err
		}
		c.recordTask(tc, s.ID, "step.ready", "", map[string]any{
			"step": tc.itemPath(s.Slug), "step_title": s.Title, "owner": owner,
		})
	}

	items, err := c.tx.OpenAttention(c.ctx, tc.task.ID)
	if err != nil {
		return err
	}
	if err := c.reconcileOverdue(tc, steps, items); err != nil {
		return err
	}
	// The unattended item belongs to whoever drives the task now.
	for i, a := range items {
		if a.ReasonKind != AttentionUnattended || a.MemberID == tc.task.DriverID {
			continue
		}
		if err := c.tx.MoveAttention(c.ctx, a.ID, tc.task.DriverID); err != nil {
			return err
		}
		items[i].MemberID = tc.task.DriverID
		from, err := c.handleOf(a.MemberID)
		if err != nil {
			return err
		}
		to, err := c.handleOf(tc.task.DriverID)
		if err != nil {
			return err
		}
		c.recordTask(tc, 0, "attention.moved", "", map[string]any{
			"member": to, "member_before": from, "reason_kind": a.ReasonKind, "reason_text": a.ReasonText, "attention_id": a.ID,
		})
	}
	un, why := unattended(tc.task.State, steps, want)
	if un == tc.task.Unattended {
		return nil
	}
	if err := c.tx.SetTaskUnattended(c.ctx, tc.task.ID, un); err != nil {
		return err
	}
	tc.task.Unattended = un
	if un {
		return c.addAttention(tc, tc.task.DriverID, 0, AttentionUnattended, why)
	}
	for _, a := range items {
		if a.ReasonKind != AttentionUnattended {
			continue
		}
		if err := c.clearAttention(tc, a, 0, "reconcile"); err != nil {
			return err
		}
	}
	return nil
}
