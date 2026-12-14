package domain

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/boivie/koll/internal/store"
	"github.com/boivie/koll/internal/when"
)

// WaitSpec is what WaitStep needs. On a wait step it is "not yet": Until is
// the next look, Due moves the due, Note records what was seen. On a work
// step it adds a wait step in front of it: On is its title, Owner its owner
// (the caller when empty), Until its first look and Due its due (Until when
// empty), and Params its params: what its owner watches.
type WaitSpec struct {
	On     string
	Until  string // in any form when.Parse reads
	Due    string
	Owner  string
	Note   string
	Params Params
}

// WaitStep is koll wait. On a wait step it says "not yet": the step waits
// again until its next look. On a work step it adds a wait step in front of
// it, for something the work turned out to need: the work step comes after
// it, is released, and is ready again once the wait step is finished. It
// answers the slug of the step that now waits. Timers are refused: their
// due moves instead. Any member may; agents cannot take a work step from
// another member holding it.
func (s *Service) WaitStep(ctx context.Context, actor Actor, ref SectionRef, spec WaitSpec) (string, error) {
	var sl string
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, st, err := c.openStep(ref)
		if err != nil {
			return err
		}
		switch kindOf(st) {
		case StepKindTimer:
			return Errorf(CodeConflict, "step %s is a timer: move its due instead (koll step edit --until), or complete it to end it now", pc.itemPath(st.Slug))
		case StepKindWait:
			sl = st.Slug
			err = c.notYet(pc, st, spec)
		default:
			sl, err = c.waitBefore(pc, st, spec)
		}
		if err != nil {
			return err
		}
		return c.reconcile(pc.taskCtx)
	})
	return sl, err
}

// timeWords writes a time as messages and the CLI do: RFC 3339 in UTC, to
// the second.
func timeWords(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// futureTime reads a time a caller gave for flag, which must be ahead.
func (c *cmd) futureTime(tc *taskCtx, flag, s string) (time.Time, error) {
	t, err := c.parseTime(tc, s)
	if err != nil {
		return time.Time{}, err
	}
	if !t.After(c.now) {
		return time.Time{}, Errorf(CodeInvalid, "%s %s is not in the future", flag, timeWords(t))
	}
	return t, nil
}

// nextLook is when a wait step's owner looks next, when nobody said: after
// every, if it has one, but never later than its due.
func nextLook(st store.Step, now time.Time) (time.Time, error) {
	look := *st.Due
	if st.Every != "" {
		t, err := when.After(st.Every, now, zoneOf(st))
		if err != nil {
			return time.Time{}, err
		}
		if t.Before(look) {
			look = t
		}
	}
	return look, nil
}

// notYet is "not yet" on a wait step whose turn has come: at a look (the
// step is open) or while it waits, its owner, or anyone, says it has not
// happened. It waits again until the time given, or the next every, or the
// due, whichever is soonest; a due given moves the due. Past the due it
// needs a new one, so a wait never goes on past its due without someone
// saying so.
func (c *cmd) notYet(pc *planCtx, st store.Step, spec WaitSpec) error {
	path := pc.itemPath(st.Slug)
	if strings.TrimSpace(spec.On) != "" || strings.TrimSpace(spec.Owner) != "" {
		return Errorf(CodeInvalid, "step %s is a wait step: koll wait on it says not yet (--until, --due, --note); --on and --owner add a wait in front of a work step", path)
	}
	if len(spec.Params) > 0 {
		return Errorf(CodeInvalid, "step %s is a wait step: koll wait on it says not yet; change what it watches with koll step edit %s --param key=value", path, path)
	}
	var current *store.Wait
	switch st.State {
	case StepOpen:
		if st.StartedAt == nil {
			return Errorf(CodeConflict, "step %s has not started waiting: its turn comes when the steps it comes after are finished", path)
		}
	case StepWaiting:
		w, err := c.tx.CurrentWait(c.ctx, st.ID)
		if err != nil {
			return err
		}
		if w.Flavor == FlavorAsk {
			return Errorf(CodeConflict, "step %s is waiting on an ask; it opens again when the ask is answered (koll answer) or ended (koll resume)", path)
		}
		current = &w
	default:
		return stateError(pc, st, "say not yet on")
	}
	note := strings.TrimSpace(spec.Note)
	if err := checkText("note", note, maxTextLen); err != nil {
		return err
	}
	dueBefore := st.Due
	if strings.TrimSpace(spec.Due) != "" {
		due, err := c.futureTime(pc.taskCtx, "--due", spec.Due)
		if err != nil {
			return err
		}
		st.Due = &due
	}
	if st.Due == nil {
		return fmt.Errorf("wait step %s has started with no due", path)
	}
	due := *st.Due
	if !due.After(c.now) {
		return Errorf(CodeConflict, "step %s was due at %s, which has passed: a wait goes on past its due only when someone moves it; give a new due (--due), or complete or drop the step",
			path, timeWords(due))
	}
	var look time.Time
	if strings.TrimSpace(spec.Until) != "" {
		t, err := c.futureTime(pc.taskCtx, "--until", spec.Until)
		if err != nil {
			return err
		}
		if t.After(due) {
			return Errorf(CodeInvalid, "--until %s is after the step's due, %s: the next look is never later than the due; move the due too (--due)",
				timeWords(t), timeWords(due))
		}
		look = t
	} else {
		var err error
		if look, err = nextLook(st, c.now); err != nil {
			return err
		}
	}
	if current != nil {
		if _, err := c.tx.ResolveWait(c.ctx, current.ID, c.now, pc.me.ID, nil); err != nil {
			return err
		}
	}
	id, err := c.tx.InsertWait(c.ctx, store.Wait{StepID: st.ID, Flavor: FlavorWait, WaitingOn: st.Title, Until: &look,
		Prompt: note, CreatedBy: pc.me.ID, CreatedAt: c.now}, nil)
	if err != nil {
		return err
	}
	moved := !sameTime(dueBefore, st.Due)
	st.State, st.UpdatedAt = StepWaiting, c.now
	if err := c.tx.UpdateStep(c.ctx, st); err != nil {
		return err
	}
	if moved {
		if err := c.tx.SetStepOverdue(c.ctx, st.ID, nil); err != nil {
			return err
		}
	}
	pc.put(st)
	data, err := c.stepData(pc.taskCtx, st)
	if err != nil {
		return err
	}
	data["kind"], data["note"], data["until"], data["due"], data["wait_id"] = StepKindWait, note, store.FormatTime(look), store.FormatTime(due), id
	if moved {
		data["due_before"] = dueData(dueBefore)
	}
	c.recordTask(pc.taskCtx, st.ID, "step.looked", "", data)
	return nil
}

// defaultWaitTitle names a wait step koll wait adds without --on.
func defaultWaitTitle(work string) string { return "Check back on " + work }

// waitBefore adds a wait step just before a work step, in its section, for
// something the work turned out to need. The wait step starts waiting at
// once, its first look at spec.Until; the work step comes after it and is
// released. It needs no reason: the caller is working the step, and history
// records the step added.
func (c *cmd) waitBefore(pc *planCtx, work store.Step, spec WaitSpec) (string, error) {
	path := pc.itemPath(work.Slug)
	if err := c.pauseable(pc, work, "wait on"); err != nil {
		return "", err
	}
	if strings.TrimSpace(spec.Until) == "" {
		return "", Errorf(CodeInvalid, "say when to look again (--until): koll wait adds a wait step in front of %s, and its owner looks then", path)
	}
	look, err := c.futureTime(pc.taskCtx, "--until", spec.Until)
	if err != nil {
		return "", err
	}
	due := look
	if strings.TrimSpace(spec.Due) != "" {
		if due, err = c.futureTime(pc.taskCtx, "--due", spec.Due); err != nil {
			return "", err
		}
		if due.Before(look) {
			return "", Errorf(CodeInvalid, "--due %s is before --until %s: the next look is never later than the due", timeWords(due), timeWords(look))
		}
	}
	title := strings.TrimSpace(spec.On)
	if title == "" {
		title = defaultWaitTitle(work.Title)
	}
	if title, err = cleanTitle("--on", title); err != nil {
		return "", err
	}
	note := strings.TrimSpace(spec.Note)
	if err := checkText("note", note, maxTextLen); err != nil {
		return "", err
	}
	params, err := checkParams(spec.Params)
	if err != nil {
		return "", err
	}
	storedParams, err := encodeParams(params)
	if err != nil {
		return "", err
	}
	ownerHandle := strings.TrimSpace(spec.Owner)
	if ownerHandle == "" {
		ownerHandle = pc.me.Handle
	}
	ownerKind, ownerID, owner, err := c.owner(pc.taskCtx, strings.TrimPrefix(ownerHandle, "@"))
	if err != nil {
		return "", err
	}
	// The wait step goes in front of the work step, so it joins its group.
	sl, err := c.stepSlug(pc, work.GroupID, "", title, "wait", false)
	if err != nil {
		return "", err
	}
	rs, front, err := c.frontOfGates(pc)
	if err != nil {
		return "", err
	}

	st := store.Step{TaskID: pc.task.ID, Slug: sl, SectionID: work.SectionID, Title: title, State: StepWaiting,
		OwnerKind: ownerKind, OwnerMemberID: ownerID, Due: &due, Kind: StepKindWait, StartedAt: &c.now,
		Version: 1, CreatedBy: pc.me.ID, CreatedAt: c.now, UpdatedAt: c.now, Params: storedParams, GroupID: work.GroupID}
	if st.ID, err = c.tx.InsertStep(c.ctx, st); err != nil {
		return "", err
	}
	pc.steps = append(pc.steps, st)
	if err := c.orderSteps(pc, work.SectionID, st.ID, work.Position); err != nil {
		return "", err
	}
	humanOwned, err := c.humanOwned(ownerKind, ownerID)
	if err != nil {
		return "", err
	}
	sec := sectionByID(pc.sections, work.SectionID)
	data := map[string]any{
		"step": pc.itemPath(sl), "step_title": title, "section": pc.itemPath(sec.Slug),
		"owner": owner, "after": []string{}, "due": dueData(&due), "before": path,
		"human_owned_by_agent": humanOwned && pc.isAgent(),
	}
	timingData(st, data)
	if len(params) > 0 {
		data["params"] = params
	}
	if work.GroupID != 0 {
		data["group"] = pc.itemPath(pc.groupByID(work.GroupID).Slug)
	}
	c.recordTask(pc.taskCtx, st.ID, "step.added", "", data)
	added := data
	id, err := c.tx.InsertWait(c.ctx, store.Wait{StepID: st.ID, Flavor: FlavorWait, WaitingOn: title, Until: &look,
		Prompt: note, CreatedBy: pc.me.ID, CreatedAt: c.now}, nil)
	if err != nil {
		return "", err
	}
	data = map[string]any{"step": pc.itemPath(sl), "step_title": title, "owner": owner, "kind": StepKindWait,
		"until": store.FormatTime(look), "due": store.FormatTime(due), "wait_id": id, "on_turn": true, "note": note}
	c.recordTask(pc.taskCtx, st.ID, "step.wait_started", "", data)
	waiting := data

	// The work step comes after the wait step, and is let go.
	links, err := c.tx.AfterLinks(c.ctx, pc.task.ID)
	if err != nil {
		return "", err
	}
	ids := []int64{st.ID}
	for _, l := range links {
		if l.StepID == work.ID {
			ids = append(ids, l.AfterID)
		}
	}
	if err := c.tx.SetAfter(c.ctx, work.ID, ids); err != nil {
		return "", err
	}
	work = pc.stepByID(work.ID)
	data, err = c.stepData(pc.taskCtx, work)
	if err != nil {
		return "", err
	}
	if work.State == StepRunning {
		holder, err := c.handleOf(work.ClaimedBy)
		if err != nil {
			return "", err
		}
		data["claimed_by"] = holder
		work.State, work.ClaimedBy, work.ClaimedAt = StepOpen, 0, nil
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, pc.itemPath(pc.stepByID(id).Slug))
	}
	workHuman, err := c.humanOwned(work.OwnerKind, work.OwnerMemberID)
	if err != nil {
		return "", err
	}
	work.Version++
	work.UpdatedAt = c.now
	if err := c.tx.UpdateStep(c.ctx, work); err != nil {
		return "", err
	}
	pc.put(work)
	data["changed"], data["after"], data["owner_before"] = []string{"after"}, names, data["owner"]
	data["human_owned_by_agent"] = workHuman && pc.isAgent()
	if workHuman {
		data["human_owners"] = []string{data["owner"].(string)}
	}
	c.recordTask(pc.taskCtx, work.ID, "step.edited", "", data)
	// In front of a step of a round, or of a gate, the wait step joins the
	// round; its step.added entry is still queued, so the round goes in it.
	joined, err := c.joinRounds(pc, rs, front)
	if err != nil {
		return "", err
	}
	joinedData(pc, added, st.ID, joined)
	if err := c.roundData(pc.taskCtx, rs, pc.steps, st.ID, waiting); err != nil {
		return "", err
	}
	return sl, c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
}

// overdue reports whether a wait step is past its due and still to happen.
func overdue(st store.Step, now time.Time) bool {
	return kindOf(st) == StepKindWait && st.StartedAt != nil && st.Due != nil && !st.Due.After(now) &&
		(st.State == StepOpen || st.State == StepWaiting)
}

// reconcileOverdue reports each wait step and ask of an active task that
// has passed its due, once per due: step.overdue, by the clock, and an
// overdue Attention item for the driver when a person's judgement is
// missing: a wait step whose owner is not a person (a missed event), or an
// ask the driver is not among those asked. The step keeps its owner and the
// ask its targets. It first clears the overdue items that no longer stand:
// the step finished, its due moved later, or its ask ended.
func (c *cmd) reconcileOverdue(tc *taskCtx, steps []store.Step, items []store.Attention) error {
	waits, err := c.tx.CurrentWaits(c.ctx, tc.task.ID)
	if err != nil {
		return err
	}
	byID := map[int64]store.Step{}
	for _, s := range steps {
		byID[s.ID] = s
	}
	askOverdue := map[int64]bool{}
	for _, w := range waits {
		if w.Flavor == FlavorAsk && w.OverdueAt != nil {
			askOverdue[w.StepID] = true
		}
	}
	for _, a := range items {
		if a.ReasonKind != AttentionOverdue {
			continue
		}
		if st, ok := byID[a.StepID]; ok && (askOverdue[st.ID] || overdue(st, c.now) && st.OverdueAt != nil) {
			continue
		}
		if err := c.clearAttention(tc, a, 0, "reconcile"); err != nil {
			return err
		}
	}
	if tc.task.State != TaskActive {
		return nil
	}
	driver, err := c.tx.MemberByID(c.ctx, tc.task.DriverID)
	if err != nil {
		return err
	}
	for _, st := range steps {
		if st.OverdueAt != nil || !overdue(st, c.now) {
			continue
		}
		if err := c.tx.SetStepOverdue(c.ctx, st.ID, &c.now); err != nil {
			return err
		}
		person, err := c.humanOwned(st.OwnerKind, st.OwnerMemberID)
		if err != nil {
			return err
		}
		data, err := c.stepData(tc, st)
		if err != nil {
			return err
		}
		told := nonEmpty(dataStr(data, "owner"))
		if !person && !slices.Contains(told, driver.Handle) {
			told = append(told, driver.Handle)
		}
		data["kind"], data["due"], data["told"] = StepKindWait, store.FormatTime(*st.Due), told
		c.recordClock(tc, st.ID, "step.overdue", data)
		if person {
			continue
		}
		path := tc.itemPath(st.Slug)
		text := fmt.Sprintf("due %s and not done: complete it (koll complete %s), move its due (koll wait %s --due <time>), "+
			"or take it over (koll step edit %s --owner <you>)", timeWords(*st.Due), path, path, path)
		if err := c.addAttention(tc, tc.task.DriverID, st.ID, AttentionOverdue, text); err != nil {
			return err
		}
	}
	for _, w := range waits {
		if w.Flavor != FlavorAsk || w.Due == nil || w.OverdueAt != nil || w.Due.After(c.now) {
			continue
		}
		if err := c.tx.SetWaitOverdue(c.ctx, w.ID, c.now); err != nil {
			return err
		}
		targets, err := c.tx.WaitTargets(c.ctx, w.ID)
		if err != nil {
			return err
		}
		names, err := c.targetNames(targets)
		if err != nil {
			return err
		}
		asked := false
		for _, t := range targets {
			if t.MemberID == driver.ID || t.Pool == driver.Kind {
				asked = true
			}
		}
		st := byID[w.StepID]
		data, err := c.waitData(tc, st, w)
		if err != nil {
			return err
		}
		told := slices.Clone(names)
		if !asked {
			told = append(told, driver.Handle)
		}
		data["due"], data["told"] = store.FormatTime(*w.Due), told
		c.recordClock(tc, st.ID, "step.overdue", data)
		if asked {
			continue
		}
		text := fmt.Sprintf("asked %s, due %s and not answered: chase them, answer it yourself, or end it (koll resume)",
			strings.Join(names, ", "), timeWords(*w.Due))
		if err := c.addAttention(tc, tc.task.DriverID, st.ID, AttentionOverdue, text); err != nil {
			return err
		}
	}
	return nil
}

// ReportOverdue reports the wait steps and asks whose due has passed, each
// task in a command by the clock, and answers how many tasks it looked at.
// Reconcile does the reporting, so one reported in a member's command
// meanwhile is not reported again.
func (s *Service) ReportOverdue(ctx context.Context) (int, error) {
	now := s.clock.Now()
	ids, err := s.store.OverdueWaitTasks(ctx, now)
	if err != nil {
		return 0, err
	}
	asks, err := s.store.OverdueAskTasks(ctx, now)
	if err != nil {
		return 0, err
	}
	for _, id := range asks {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		if _, err := s.run(ctx, ClockActor(), func(c *cmd) error {
			tc, err := c.openTaskByID(id)
			if err != nil {
				return err
			}
			return c.reconcile(tc)
		}); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}
