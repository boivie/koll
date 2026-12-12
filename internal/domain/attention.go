package domain

import (
	"context"
	"fmt"

	"github.com/boivie/koll/internal/store"
)

// Attention reasons: why a member was asked to look at a task.
const (
	AttentionMention    = "mention"
	AttentionSteering   = "steering"
	AttentionUnattended = "unattended"
	AttentionDriver     = "driver"
	AttentionManual     = "manual"
	AttentionOverdue    = "overdue"
	// AttentionPushedBack is the driver's while a gate is held: it came
	// back no and nobody has said what follows. reconcile alone adds and
	// clears it.
	AttentionPushedBack = "pushed_back"
)

// Why reconcile says a task is unattended. The driver reads these in their
// queue, so each says what to do.
const (
	whyNoSteps      = "no steps yet"
	whyAllDone      = "all steps done: mark the task done or plan the next phase"
	whyNothingReady = "no ready steps"
)

// addAttention opens an Attention item for a member on the task, and an
// attention.added history entry it points back at. stepID is 0 for an item
// about the task as a whole.
func (c *cmd) addAttention(tc *taskCtx, memberID, stepID int64, kind, text string) error {
	handle, err := c.handleOf(memberID)
	if err != nil {
		return err
	}
	data := map[string]any{"member": handle, "reason_kind": kind, "reason_text": text}
	if stepID != 0 {
		st, err := c.tx.StepByID(c.ctx, stepID)
		if err != nil {
			return err
		}
		owner, err := c.ownerName(st)
		if err != nil {
			return err
		}
		data["step"], data["step_title"], data["owner"] = tc.itemPath(st.Slug), st.Title, owner
	}
	c.recordTask(tc, stepID, "attention.added", "", data)
	if err := c.flush(); err != nil {
		return err
	}
	src := c.entries[len(c.entries)-1].ID
	id, err := c.tx.InsertAttention(c.ctx, store.Attention{
		TaskID: tc.task.ID, MemberID: memberID, StepID: stepID, ReasonKind: kind, ReasonText: text,
		SourceHistoryID: src, CreatedAt: c.now,
	})
	if err != nil {
		return err
	}
	if c.added == nil {
		c.added = map[int64]bool{}
	}
	c.added[id] = true
	return nil
}

// clearOnWrite clears the acting member's mention, steering, manual and
// driver items on every task the command wrote history for: working on a
// task answers what it asked of you, so nobody has to remember to ack. It
// leaves the items the command itself opened (a member adding themselves
// back) and unattended and pushed_back items, which reconcile owns. The clock and the
// operator have no items.
func (c *cmd) clearOnWrite() error {
	me, ok := c.actor.MemberID()
	if !ok {
		return nil
	}
	seen := map[int64]bool{}
	// Only the entries the command wrote; the clearing adds its own.
	n := len(c.entries)
	for _, e := range c.entries[:n] {
		if seen[e.TaskID] {
			continue
		}
		seen[e.TaskID] = true
		tc := c.tasks[e.TaskID]
		if tc == nil {
			return fmt.Errorf("history for task %d, which the command did not open", e.TaskID)
		}
		items, err := c.tx.OpenAttentionOf(c.ctx, e.TaskID, me)
		if err != nil {
			return err
		}
		for _, a := range items {
			if c.added[a.ID] || a.ReasonKind == AttentionUnattended || a.ReasonKind == AttentionPushedBack {
				continue
			}
			if err := c.clearAttention(tc, a, me, "write"); err != nil {
				return err
			}
		}
	}
	return nil
}

// clearAttention closes an open item. by is the member who cleared it, 0
// when reconcile did; how says what cleared it, for the record.
func (c *cmd) clearAttention(tc *taskCtx, a store.Attention, by int64, how string) error {
	if err := c.tx.ClearAttention(c.ctx, a.ID, c.now, by); err != nil {
		return err
	}
	handle, err := c.handleOf(a.MemberID)
	if err != nil {
		return err
	}
	c.recordTask(tc, a.StepID, "attention.cleared", "", map[string]any{
		"member": handle, "reason_kind": a.ReasonKind, "attention_id": a.ID, "how": how,
	})
	return nil
}

// Ack clears the caller's open Attention items on a task and answers how
// many there were. Any member may, for their own items only. A pushed_back
// item stays: it is the driver's turn while the gate is held, and clearing
// it would leave the task with nobody's turn until the hold ends.
func (s *Service) Ack(ctx context.Context, actor Actor, ref TaskRef) (int, error) {
	n := 0
	_, err := s.run(ctx, actor, func(c *cmd) error {
		tc, err := c.openTask(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		items, err := c.tx.OpenAttention(c.ctx, tc.task.ID)
		if err != nil {
			return err
		}
		for _, a := range items {
			if a.MemberID != tc.me.ID || a.ReasonKind == AttentionPushedBack {
				continue
			}
			if err := c.clearAttention(tc, a, tc.me.ID, "ack"); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}
