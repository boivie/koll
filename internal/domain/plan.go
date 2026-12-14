package domain

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/boivie/koll/internal/store"
)

// planCtx is a task with its plan loaded, for commands that change the plan.
type planCtx struct {
	*taskCtx
	sections []store.Section
	groups   []store.Group
	steps    []store.Step
}

func (c *cmd) openPlan(boardSlug, taskSlug string) (*planCtx, error) {
	tc, err := c.openTask(boardSlug, taskSlug)
	if err != nil {
		return nil, err
	}
	pc := &planCtx{taskCtx: tc}
	return pc, c.reloadPlan(pc)
}

func (c *cmd) reloadPlan(pc *planCtx) error {
	var err error
	if pc.sections, err = c.tx.Sections(c.ctx, pc.task.ID); err != nil {
		return err
	}
	if pc.groups, err = c.tx.Groups(c.ctx, pc.task.ID); err != nil {
		return err
	}
	pc.steps, err = c.tx.Steps(c.ctx, pc.task.ID)
	return err
}

func (pc *planCtx) section(sl string) (store.Section, error) {
	for _, s := range pc.sections {
		if s.Slug == sl {
			return s, nil
		}
	}
	return store.Section{}, Errorf(CodeNotFound, "task %s has no section %q", pc.path(), sl)
}

func (pc *planCtx) step(sl string) (store.Step, error) {
	for _, s := range pc.steps {
		if s.Slug == sl {
			return s, nil
		}
	}
	return store.Step{}, Errorf(CodeNotFound, "task %s has no step %q", pc.path(), sl)
}

func (pc *planCtx) stepByID(id int64) store.Step {
	for _, s := range pc.steps {
		if s.ID == id {
			return s
		}
	}
	return store.Step{}
}

// put replaces the loaded copy of a step after a write, so a later write
// in the same command (renumbering a section) does not undo it.
func (pc *planCtx) put(st store.Step) {
	for i := range pc.steps {
		if pc.steps[i].ID == st.ID {
			pc.steps[i] = st
		}
	}
}

// inSection lists a section's steps in order.
func (pc *planCtx) inSection(id int64) []store.Step {
	var out []store.Step
	for _, s := range pc.steps {
		if s.SectionID == id {
			out = append(out, s)
		}
	}
	// By position: a step added earlier in the same command sits at the
	// end of pc.steps, wherever it was placed.
	slices.SortStableFunc(out, func(a, b store.Step) int { return cmp.Compare(a.Position, b.Position) })
	return out
}

// place inserts id into order at a 1-based position; 0, or past the end,
// puts it last.
func place(order []int64, id int64, pos int) []int64 {
	order = slices.DeleteFunc(slices.Clone(order), func(x int64) bool { return x == id })
	if pos <= 0 || pos > len(order) {
		return append(order, id)
	}
	return slices.Insert(order, pos-1, id)
}

func (c *cmd) nameTaken(taskID int64) func(string) (bool, error) {
	return func(sl string) (bool, error) { return c.tx.NameTaken(c.ctx, taskID, sl) }
}

// Sections

// SectionRef names a section, or a step, by its slugs.
type SectionRef struct {
	Board, Task, Name string
}

func (r SectionRef) task() TaskRef { return TaskRef{Board: r.Board, Task: r.Task} }

// NewSection is what AddSection needs.
type NewSection struct {
	Title    string
	Slug     string // generated from the title when empty
	Position int    // 1-based; 0 puts it last
	Reason   string
}

// AddSection adds a section to a task's plan. Any member may; agents give a
// reason.
func (s *Service) AddSection(ctx context.Context, actor Actor, ref TaskRef, ns NewSection) (string, error) {
	var sl string
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		sl, err = c.addSection(pc, ns)
		return err
	})
	return sl, err
}

func (c *cmd) addSection(pc *planCtx, ns NewSection) (string, error) {
	if err := needReason(pc.taskCtx, ns.Reason, "change the plan"); err != nil {
		return "", err
	}
	title, err := cleanTitle("section title", ns.Title)
	if err != nil {
		return "", err
	}
	sl, err := pickSlug(ns.Slug, title, "section", "a section, group or step of "+pc.path(), c.nameTaken(pc.task.ID))
	if err != nil {
		return "", err
	}
	sec := store.Section{TaskID: pc.task.ID, Slug: sl, Title: title, Position: len(pc.sections) + 1}
	if sec.ID, err = c.tx.InsertSection(c.ctx, sec); err != nil {
		return "", err
	}
	pc.sections = append(pc.sections, sec)
	if err := c.orderSections(pc, sec.ID, ns.Position); err != nil {
		return "", err
	}
	c.recordTask(pc.taskCtx, 0, "section.added", ns.Reason, map[string]any{"section": pc.itemPath(sl), "title": title})
	return sl, c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
}

// orderSections moves a section to a 1-based position and renumbers the rest.
func (c *cmd) orderSections(pc *planCtx, id int64, pos int) error {
	ids := make([]int64, len(pc.sections))
	for i, s := range pc.sections {
		ids[i] = s.ID
	}
	ids = place(ids, id, pos)
	for i, sid := range ids {
		for j := range pc.sections {
			if pc.sections[j].ID == sid && pc.sections[j].Position != i+1 {
				pc.sections[j].Position = i + 1
				if err := c.tx.UpdateSection(c.ctx, pc.sections[j]); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// RenameSection changes a section's title; its slug stays. Any member may;
// agents give a reason.
func (s *Service) RenameSection(ctx context.Context, actor Actor, ref SectionRef, title, reason string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		sec, err := pc.section(ref.Name)
		if err != nil {
			return err
		}
		if err := needReason(pc.taskCtx, reason, "change the plan"); err != nil {
			return err
		}
		if title, err = cleanTitle("section title", title); err != nil {
			return err
		}
		if title == sec.Title {
			return nil
		}
		before := sec.Title
		sec.Title = title
		if err := c.tx.UpdateSection(c.ctx, sec); err != nil {
			return err
		}
		c.recordTask(pc.taskCtx, 0, "section.renamed", reason, map[string]any{"section": pc.itemPath(sec.Slug), "title": title, "title_before": before})
		return c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
	})
	return err
}

// MoveSection moves a section to a 1-based position among the task's
// sections. Any member may; agents give a reason.
func (s *Service) MoveSection(ctx context.Context, actor Actor, ref SectionRef, pos int, reason string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		sec, err := pc.section(ref.Name)
		if err != nil {
			return err
		}
		if err := needReason(pc.taskCtx, reason, "change the plan"); err != nil {
			return err
		}
		if pos < 1 {
			return Errorf(CodeInvalid, "position %d: positions start at 1", pos)
		}
		before := sec.Position
		if err := c.orderSections(pc, sec.ID, pos); err != nil {
			return err
		}
		after := 0
		for _, x := range pc.sections {
			if x.ID == sec.ID {
				after = x.Position
			}
		}
		if after == before {
			return nil
		}
		c.recordTask(pc.taskCtx, 0, "section.moved", reason, map[string]any{"section": pc.itemPath(sec.Slug), "position": after, "position_before": before})
		return c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
	})
	return err
}

// DeleteSection removes a section. A section with steps needs moveTo, the
// section its steps go to (appended in their order), so no step is ever
// deleted with it. A task keeps at least one section. Any member may; agents
// give a reason.
func (s *Service) DeleteSection(ctx context.Context, actor Actor, ref SectionRef, moveTo, reason string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		sec, err := pc.section(ref.Name)
		if err != nil {
			return err
		}
		if err := needReason(pc.taskCtx, reason, "change the plan"); err != nil {
			return err
		}
		if len(pc.sections) == 1 {
			return Errorf(CodeInvalid, "section %s is the task's only section; a task keeps at least one", pc.itemPath(sec.Slug))
		}
		data := map[string]any{"section": pc.itemPath(sec.Slug), "title": sec.Title}
		steps := pc.inSection(sec.ID)
		if len(steps) > 0 {
			if moveTo == "" {
				return Errorf(CodeInvalid, "section %s has %d steps: name a section to move them to (--move-steps-to)", pc.itemPath(sec.Slug), len(steps))
			}
			if moveTo == sec.Slug {
				return Errorf(CodeInvalid, "cannot move the steps of section %s into itself", pc.itemPath(sec.Slug))
			}
			target, err := pc.section(moveTo)
			if err != nil {
				return err
			}
			n := len(pc.inSection(target.ID))
			moved := make([]string, 0, len(steps))
			for i, st := range steps {
				st.SectionID, st.Position = target.ID, n+i+1
				if err := c.tx.UpdateStep(c.ctx, st); err != nil {
					return err
				}
				moved = append(moved, pc.itemPath(st.Slug))
			}
			data["moved_steps_to"] = pc.itemPath(target.Slug)
			data["moved_steps"] = moved
		}
		if err := c.tx.DeleteSection(c.ctx, sec.ID); err != nil {
			return err
		}
		pc.sections = slices.DeleteFunc(pc.sections, func(x store.Section) bool { return x.ID == sec.ID })
		if err := c.orderSections(pc, pc.sections[0].ID, 1); err != nil {
			return err
		}
		c.recordTask(pc.taskCtx, 0, "section.deleted", reason, data)
		return c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
	})
	return err
}

// Steps

// FieldDef defines one of a step's fields.
type FieldDef struct {
	Key      string
	Label    string
	Optional bool
}

// NewStep is what AddStep needs.
type NewStep struct {
	Title       string
	Slug        string // generated from the title when empty
	Section     string // the task's first section when empty
	Position    int    // 1-based within the section; 0 puts it last
	After       []string
	Owner       string // a handle, human, agent, or "" for nobody
	Due         string
	Description string
	Fields      []FieldDef
	Params      Params
	// Kind is work when empty. Within and Every are a wait step's, For and
	// Until a timer's: see Timing.
	Kind   string
	Within string
	Every  string
	For    string
	Until  string
	// Before is a step of the task the new step goes in front of: in its
	// after, and just before it in its section.
	Before string
	// Rework is the step's prepared rework: what every pushback of it adds
	// in front of it.
	Rework []ReworkStep
	Reason string

	// working is set when the step is added by a command working another
	// step (a pushback adding rework), which needs no reason: the command
	// says why. extra goes into its step.added entry.
	working bool
	extra   map[string]any
	// group is the group the step is made in, 0 for none.
	group int64
}

func (ns NewStep) timing() Timing {
	return Timing{Kind: ns.Kind, Due: ns.Due, Within: ns.Within, Every: ns.Every, For: ns.For, Until: ns.Until}
}

// AddStep adds an open step to a task's plan. A wait step or timer whose
// turn has come starts waiting at once. Any member may; agents give a
// reason.
func (s *Service) AddStep(ctx context.Context, actor Actor, ref TaskRef, ns NewStep) (string, error) {
	var sl string
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		if sl, err = c.addStep(pc, ns); err != nil {
			return err
		}
		return c.reconcile(pc.taskCtx)
	})
	return sl, err
}

// addStep adds a step and leaves reconciling to the caller.
func (c *cmd) addStep(pc *planCtx, ns NewStep) (string, error) {
	if !ns.working {
		if err := needReason(pc.taskCtx, ns.Reason, "change the plan"); err != nil {
			return "", err
		}
	}
	title, err := cleanTitle("step title", ns.Title)
	if err != nil {
		return "", err
	}
	if err := checkText("description", ns.Description, maxTextLen); err != nil {
		return "", err
	}
	sec := pc.sections[0]
	if ns.Section != "" {
		if sec, err = pc.section(ns.Section); err != nil {
			return "", err
		}
	}
	position := ns.Position
	var before store.Step
	var rs *rounds
	var front map[int64]map[int64]int
	if strings.TrimSpace(ns.Before) != "" {
		if before, err = c.beforeStep(pc, ns); err != nil {
			return "", err
		}
		sec, position = sectionByID(pc.sections, before.SectionID), before.Position
		// A step put in front of a step in a group joins it: rework for a
		// gate, or a step a review asked for, stays inside the change.
		if ns.group == 0 {
			ns.group = before.GroupID
		}
		// Only a step put in front of another can be in front of a gate.
		if rs, front, err = c.frontOfGates(pc); err != nil {
			return "", err
		}
	}
	if ns.Position < 0 {
		return "", Errorf(CodeInvalid, "position %d: positions start at 1", ns.Position)
	}
	var order []int64
	for _, x := range pc.inSection(sec.ID) {
		order = append(order, x.ID)
	}
	if err := pc.checkRuns(place(order, -1, position), -1, ns.group, "the step", "add"); err != nil {
		return "", err
	}
	sl, err := c.stepSlug(pc, ns.group, ns.Slug, title, "step", false)
	if err != nil {
		return "", err
	}
	kind, ownerID, owner, err := c.owner(pc.taskCtx, ns.Owner)
	if err != nil {
		return "", err
	}
	tm, err := c.newTiming(pc.taskCtx, ns.timing())
	if err != nil {
		return "", err
	}
	if err := checkTimerShape(tm.kind, kind, len(ns.Fields), len(ns.Params)); err != nil {
		return "", err
	}
	params, err := checkParams(ns.Params)
	if err != nil {
		return "", err
	}
	storedParams, err := encodeParams(params)
	if err != nil {
		return "", err
	}
	afterIDs, after, err := c.afterList(pc, 0, ns.group, ns.After)
	if err != nil {
		return "", err
	}
	fields, err := checkFields(ns.Fields)
	if err != nil {
		return "", err
	}
	rework, err := c.checkRework(pc.taskCtx, tm.kind, ns.Rework)
	if err != nil {
		return "", err
	}
	st := store.Step{TaskID: pc.task.ID, Slug: sl, SectionID: sec.ID, Position: len(pc.inSection(sec.ID)) + 1,
		Title: title, Description: ns.Description, State: StepOpen, OwnerKind: kind, OwnerMemberID: ownerID,
		Version: 1, CreatedBy: pc.me.ID, CreatedAt: c.now, UpdatedAt: c.now, Rework: rework, Params: storedParams,
		GroupID: ns.group}
	tm.apply(pc.taskCtx, &st)
	if st.ID, err = c.tx.InsertStep(c.ctx, st); err != nil {
		return "", err
	}
	pc.steps = append(pc.steps, st)
	if err := c.orderSteps(pc, sec.ID, st.ID, position); err != nil {
		return "", err
	}
	if err := c.tx.SetAfter(c.ctx, st.ID, afterIDs); err != nil {
		return "", err
	}
	if err := c.tx.ReplaceFields(c.ctx, st.ID, fields); err != nil {
		return "", err
	}
	humanOwned, err := c.humanOwned(kind, ownerID)
	if err != nil {
		return "", err
	}
	data := map[string]any{
		"step": pc.itemPath(sl), "step_title": title, "section": pc.itemPath(sec.Slug),
		"owner": owner, "after": after, "due": dueData(st.Due),
		"human_owned_by_agent": humanOwned && pc.isAgent(),
	}
	timingData(st, data)
	if rework != "" {
		if data["rework"], err = reworkData(rework); err != nil {
			return "", err
		}
	}
	if len(params) > 0 {
		data["params"] = params
	}
	if before.ID != 0 {
		data["before"] = pc.itemPath(before.Slug)
	}
	if ns.group != 0 {
		data["group"] = pc.itemPath(pc.groupByID(ns.group).Slug)
	}
	for k, v := range ns.extra {
		data[k] = v
	}
	c.recordTask(pc.taskCtx, st.ID, "step.added", ns.Reason, data)
	if before.ID != 0 {
		if err := c.putInFront(pc, st, before, ns.Reason); err != nil {
			return "", err
		}
		if rework != "" {
			// Not a gate's round: rounds do not nest, so a step with rework
			// is never put in front of a gate during its round.
			if behind := gatesBehind(rs, front, pc, before); behind != "" {
				return "", Errorf(CodeInvalid, "--before %s puts the step in front of %s during its round, and rounds do not nest: leave the rework out, or put it on %s", data["before"], behind, behind)
			}
		}
		joined, err := c.joinRounds(pc, rs, front)
		if err != nil {
			return "", err
		}
		// The entry is still queued, so the round goes in with it.
		joinedData(pc, data, st.ID, joined)
	}
	return sl, c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
}

// gatesBehind names the gate whose round is under way that step before is,
// or is in front of: a step put in front of it would be in that round.
func gatesBehind(rs *rounds, front map[int64]map[int64]int, pc *planCtx, before store.Step) string {
	for _, g := range pc.steps {
		if _, ok := rs.current(g); !ok {
			continue
		}
		if _, ok := front[g.ID][before.ID]; ok || g.ID == before.ID {
			return pc.itemPath(g.Slug)
		}
	}
	return ""
}

// beforeStep is the step a new step goes in front of (--before). It fixes
// the new step's section and position, so neither may say otherwise; and a
// finished step's turn is over, so nothing goes in front of it.
func (c *cmd) beforeStep(pc *planCtx, ns NewStep) (store.Step, error) {
	name := strings.TrimSpace(ns.Before)
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	if _, ok := pc.group(name); ok {
		// Steps go in front of a step; a group has no turn to come before.
		return c.step(pc, name)
	}
	st, err := pc.step(name)
	if err != nil {
		return st, Errorf(CodeInvalid, "before %q: task %s has no step %q", ns.Before, pc.path(), name)
	}
	path := pc.itemPath(st.Slug)
	if ns.Section != "" && ns.Section != sectionByID(pc.sections, st.SectionID).Slug {
		return st, Errorf(CodeInvalid, "--before %s puts the step in that step's section, %s: leave --section out", path, sectionByID(pc.sections, st.SectionID).Slug)
	}
	if ns.Position != 0 {
		return st, Errorf(CodeInvalid, "--before %s puts the step just before it: leave --position out", path)
	}
	switch st.State {
	case StepDone, StepDropped:
		return st, Errorf(CodeConflict, "step %s is %s, so nothing can go in front of it; add the step --after it, or reopen it first", path, st.State)
	}
	return st, nil
}

// putInFront adds st to the after of the step it was added before, which
// is changed as an after edit is: a new version, and step.edited.
func (c *cmd) putInFront(pc *planCtx, st, before store.Step, reason string) error {
	links, err := c.tx.AfterLinks(c.ctx, pc.task.ID)
	if err != nil {
		return err
	}
	ids := []int64{}
	for _, l := range links {
		if l.StepID == before.ID {
			ids = append(ids, l.AfterID)
		}
	}
	ids = append(ids, st.ID)
	if err := c.checkCycle(pc, before.ID, ids); err != nil {
		return err
	}
	if err := c.tx.SetAfter(c.ctx, before.ID, ids); err != nil {
		return err
	}
	return c.afterMoved(pc, pc.stepByID(before.ID), ids, reason)
}

// afterMoved records that a command other than step edit changed a step's
// after to ids, as an edit of it: a new version, and step.edited naming
// whoever owns it when that is a human.
func (c *cmd) afterMoved(pc *planCtx, st store.Step, ids []int64, reason string) error {
	data, err := c.stepData(pc.taskCtx, st)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, pc.itemPath(pc.stepByID(id).Slug))
	}
	human, err := c.humanOwned(st.OwnerKind, st.OwnerMemberID)
	if err != nil {
		return err
	}
	st.Version++
	st.UpdatedAt = c.now
	if err := c.tx.UpdateStep(c.ctx, st); err != nil {
		return err
	}
	pc.put(st)
	data["changed"], data["after"], data["owner_before"] = []string{"after"}, names, data["owner"]
	data["human_owned_by_agent"] = human && pc.isAgent()
	if human {
		data["human_owners"] = []string{data["owner"].(string)}
	}
	c.recordTask(pc.taskCtx, st.ID, "step.edited", reason, data)
	return nil
}

// orderSteps moves a step to a 1-based position in a section and renumbers
// that section's steps. The step must already be in pc.steps with its
// SectionID set to the section.
func (c *cmd) orderSteps(pc *planCtx, sectionID, id int64, pos int) error {
	var ids []int64
	for _, s := range pc.inSection(sectionID) {
		ids = append(ids, s.ID)
	}
	ids = place(ids, id, pos)
	for i, sid := range ids {
		for j := range pc.steps {
			if pc.steps[j].ID == sid && pc.steps[j].Position != i+1 {
				pc.steps[j].Position = i + 1
				if err := c.tx.UpdateStep(c.ctx, pc.steps[j]); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// owner reads an owner as a handle, a pool or "" for nobody, and answers it
// as the columns store it and as history writes it.
func (c *cmd) owner(tc *taskCtx, s string) (kind string, memberID int64, name string, err error) {
	switch s {
	case "":
		return "", 0, "", nil
	case KindHuman, KindAgent:
		return s, 0, s, nil
	}
	m, err := c.boardMember(tc, s, "owner")
	if err != nil {
		return "", 0, "", err
	}
	return "member", m.ID, m.Handle, nil
}

// ownerName is a step's owner as history and the API write it.
func (c *cmd) ownerName(st store.Step) (string, error) {
	if st.OwnerKind == "member" {
		return c.handleOf(st.OwnerMemberID)
	}
	return st.OwnerKind, nil
}

// humanOwned reports whether a step with this owner is human work: owned by
// the human pool or a human member.
func (c *cmd) humanOwned(kind string, memberID int64) (bool, error) {
	switch kind {
	case KindHuman:
		return true, nil
	case "member":
		m, err := c.tx.MemberByID(c.ctx, memberID)
		if err != nil {
			return false, err
		}
		return m.Kind == KindHuman, nil
	}
	return false, nil
}

// afterList resolves the slugs a step comes after to step ids, refusing
// anything but other steps of the task and any link that would close a
// cycle. A group named is written as its last steps: links stay between
// steps. stepID is the step being changed, 0 for a new one, and groupID the
// group it is in, 0 for none.
func (c *cmd) afterList(pc *planCtx, stepID, groupID int64, slugs []string) ([]int64, []string, error) {
	ids := make([]int64, 0, len(slugs))
	names := make([]string, 0, len(slugs))
	seen := map[int64]bool{}
	var links []store.After
	add := func(st store.Step) {
		if !seen[st.ID] {
			seen[st.ID] = true
			ids = append(ids, st.ID)
			names = append(names, pc.itemPath(st.Slug))
		}
	}
	for _, sl := range slugs {
		sl = strings.TrimSpace(sl)
		// A full or short path names a step of this task too; only its last
		// part matters.
		if i := strings.LastIndexByte(sl, '/'); i >= 0 {
			sl = sl[i+1:]
		}
		if g, ok := pc.group(sl); ok {
			if g.ID == groupID {
				return nil, nil, Errorf(CodeInvalid, "after %q: a step cannot come after its own group", sl)
			}
			if links == nil {
				var err error
				if links, err = c.tx.AfterLinks(c.ctx, pc.task.ID); err != nil {
					return nil, nil, err
				}
			}
			for _, st := range lastSteps(pc, links, g.ID) {
				if st.ID == stepID {
					return nil, nil, Errorf(CodeInvalid, "after %q: a step cannot come after itself", sl)
				}
				add(st)
			}
			continue
		}
		st, err := pc.step(sl)
		if err != nil {
			return nil, nil, Errorf(CodeInvalid, "after %q: task %s has no step %q", sl, pc.path(), sl)
		}
		if st.ID == stepID {
			return nil, nil, Errorf(CodeInvalid, "after %q: a step cannot come after itself", sl)
		}
		add(st)
	}
	return ids, names, nil
}

// checkCycle refuses after links for stepID that would make it come, through
// some chain, after itself.
func (c *cmd) checkCycle(pc *planCtx, stepID int64, afterIDs []int64) error {
	links, err := c.tx.AfterLinks(c.ctx, pc.task.ID)
	if err != nil {
		return err
	}
	edges := map[int64][]int64{}
	for _, l := range links {
		if l.StepID != stepID {
			edges[l.StepID] = append(edges[l.StepID], l.AfterID)
		}
	}
	edges[stepID] = afterIDs
	// Walk back from each new after step; reaching stepID closes a cycle.
	visited := map[int64]bool{}
	var path []int64
	var walk func(id int64) bool
	walk = func(id int64) bool {
		path = append(path, id)
		if id == stepID {
			return true
		}
		if !visited[id] {
			visited[id] = true
			for _, next := range edges[id] {
				if walk(next) {
					return true
				}
			}
		}
		path = path[:len(path)-1]
		return false
	}
	for _, a := range afterIDs {
		path = path[:0]
		if walk(a) {
			names := []string{pc.stepByID(stepID).Slug}
			for _, id := range path {
				names = append(names, pc.stepByID(id).Slug)
			}
			return Errorf(CodeInvalid, "after would make a cycle: %s", strings.Join(names, " after "))
		}
	}
	return nil
}

func checkFields(defs []FieldDef) ([]store.Field, error) {
	out := make([]store.Field, 0, len(defs))
	seen := map[string]bool{}
	for _, d := range defs {
		if err := checkKey("field", d.Key); err != nil {
			return nil, err
		}
		if seen[d.Key] {
			return nil, Errorf(CodeInvalid, "field %q is defined twice", d.Key)
		}
		seen[d.Key] = true
		label := strings.TrimSpace(d.Label)
		if err := checkText("field label", label, maxFieldLabelLen); err != nil {
			return nil, err
		}
		out = append(out, store.Field{Key: d.Key, Label: label, Required: !d.Optional})
	}
	return out, nil
}

// StepEdit changes a step; nil leaves a field as it is. An empty Owner
// unassigns the step and an empty Due clears it; After and Fields replace
// the whole list (a field whose key stays keeps its value). Params set one
// key each, in order, and an empty value removes its key; keys not named
// keep their values, so a params edit needs no version. Version is the
// step's version the caller last read: it is required to change the
// description, which overwrites text, and checked whenever it is given.
type StepEdit struct {
	Version     int
	Title       *string
	Description *string
	Owner       *string
	Due         *string
	After       *[]string
	Fields      *[]FieldDef
	// Kind changes what the step is, while it is open and has never started.
	Kind *string
	// Within and Every are a wait step's; For and Until a timer's (Until is
	// its due, so Due moves it too). An empty Every stops the looks.
	Within *string
	Every  *string
	For    *string
	Until  *string
	// Rework replaces the step's prepared rework; an empty list removes it.
	Rework *[]ReworkStep
	Params []Param
	Reason string
}

// EditStep changes a step. Any member may, except that agents cannot edit a
// done step; agents give a reason.
func (s *Service) EditStep(ctx context.Context, actor Actor, ref SectionRef, e StepEdit) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		st, err := c.step(pc, ref.Name)
		if err != nil {
			return err
		}
		path := pc.itemPath(st.Slug)
		if st.State == StepDone && pc.isAgent() {
			return Errorf(CodeForbiddenForAgents, "step %s is done and agents cannot change a done step; comment on the task and @mention a human instead", path)
		}
		if err := needReason(pc.taskCtx, e.Reason, "change the plan"); err != nil {
			return err
		}
		ownerBefore, err := c.ownerName(st)
		if err != nil {
			return err
		}
		humanBefore, err := c.humanOwned(st.OwnerKind, st.OwnerMemberID)
		if err != nil {
			return err
		}
		data := map[string]any{"step": path, "owner_before": ownerBefore}
		var changed []string
		if e.Title != nil {
			title, err := cleanTitle("step title", *e.Title)
			if err != nil {
				return err
			}
			if title != st.Title {
				data["title_before"] = st.Title
				st.Title = title
				changed = append(changed, "title")
			}
		}
		if e.Description != nil && *e.Description != st.Description {
			if err := checkText("description", *e.Description, maxTextLen); err != nil {
				return err
			}
			if e.Version == 0 {
				return checkVersion("step "+path, st.Version, 0)
			}
			st.Description = *e.Description
			changed = append(changed, "description")
		}
		ownerAfter := ownerBefore
		if e.Owner != nil {
			kind, id, name, err := c.owner(pc.taskCtx, *e.Owner)
			if err != nil {
				return err
			}
			if kind != st.OwnerKind || id != st.OwnerMemberID {
				st.OwnerKind, st.OwnerMemberID, ownerAfter = kind, id, name
				changed = append(changed, "owner")
			}
		}
		dueBefore := st.Due
		timed, err := c.editTiming(pc, &st, e, data)
		if err != nil {
			return err
		}
		changed = append(changed, timed...)
		if slices.Contains(timed, "kind") && kindOf(st) == StepKindTimer {
			rs, err := loadRounds(c.ctx, c.tx.Reader, pc.task.ID)
			if err != nil {
				return err
			}
			if _, pushed := rs.latest[st.ID]; pushed {
				return Errorf(CodeInvalid, "step %s was pushed back, and a timer cannot be a gate: the clock completes it, so it never comes back no", path)
			}
		}
		rework := st.Rework
		if e.Rework != nil {
			if rework, err = c.checkRework(pc.taskCtx, kindOf(st), *e.Rework); err != nil {
				return err
			}
		}
		if rework != "" && kindOf(st) == StepKindTimer {
			return errReworkOnTimer()
		}
		if rework != st.Rework {
			if rework != "" {
				in, err := c.tx.InRound(c.ctx, st.ID)
				if err != nil {
					return err
				}
				if in {
					return errReworkInRound(path)
				}
			}
			st.Rework = rework
			if data["rework"], err = reworkData(rework); err != nil {
				return err
			}
			changed = append(changed, "rework")
		}
		params, err := paramsOf(st)
		if err != nil {
			return err
		}
		if len(e.Params) > 0 {
			after, changes, err := editParams(params, e.Params)
			if err != nil {
				return err
			}
			if len(changes) > 0 {
				params = after
				if st.Params, err = encodeParams(params); err != nil {
					return err
				}
				data["params"] = changes
				changed = append(changed, "params")
			}
		}
		fieldCount := -1 // the step's, unless the edit replaces them
		if e.After != nil {
			ids, names, err := c.afterList(pc, st.ID, st.GroupID, *e.After)
			if err != nil {
				return err
			}
			links, err := c.tx.AfterLinks(c.ctx, pc.task.ID)
			if err != nil {
				return err
			}
			var current []int64
			for _, l := range links {
				if l.StepID == st.ID {
					current = append(current, l.AfterID)
				}
			}
			if !sameSet(current, ids) {
				if err := c.checkCycle(pc, st.ID, ids); err != nil {
					return err
				}
				rs, front, err := c.frontOfGates(pc)
				if err != nil {
					return err
				}
				if err := c.tx.SetAfter(c.ctx, st.ID, ids); err != nil {
					return err
				}
				// The step's own row is written below; joining reads the
				// edit as it will be.
				pc.put(st)
				joined, err := c.joinRounds(pc, rs, front)
				if err != nil {
					return err
				}
				joinedData(pc, data, st.ID, joined)
				data["after"] = names
				changed = append(changed, "after")
			}
		}
		if e.Fields != nil {
			fields, err := checkFields(*e.Fields)
			if err != nil {
				return err
			}
			fieldCount = len(fields)
			current, err := c.tx.Fields(c.ctx, st.ID)
			if err != nil {
				return err
			}
			if !sameFields(current, fields) {
				if err := c.tx.ReplaceFields(c.ctx, st.ID, fields); err != nil {
					return err
				}
				keys := make([]string, len(fields))
				for i, f := range fields {
					keys[i] = f.Key
				}
				data["fields"] = keys
				changed = append(changed, "fields")
			}
		}
		if fieldCount < 0 {
			current, err := c.tx.Fields(c.ctx, st.ID)
			if err != nil {
				return err
			}
			fieldCount = len(current)
		}
		if err := checkTimerShape(kindOf(st), st.OwnerKind, fieldCount, len(params)); err != nil {
			return err
		}
		if len(changed) == 0 {
			return nil
		}
		if e.Version != 0 {
			if err := checkVersion("step "+path, st.Version, e.Version); err != nil {
				return err
			}
		}
		{
			humanAfter, err := c.humanOwned(st.OwnerKind, st.OwnerMemberID)
			if err != nil {
				return err
			}
			st.Version++
			st.UpdatedAt = c.now
			if err := c.tx.UpdateStep(c.ctx, st); err != nil {
				return err
			}
			data["changed"] = changed
			data["step_title"] = st.Title
			data["owner"] = ownerAfter
			data["human_owned_by_agent"] = (humanBefore || humanAfter) && pc.isAgent()
			// Whom the change concerns: the owner who lost the step may be a
			// human while the one who got it is not, or the other way round.
			var humans []string
			if humanBefore {
				humans = append(humans, ownerBefore)
			}
			if humanAfter && (!humanBefore || ownerAfter != ownerBefore) {
				humans = append(humans, ownerAfter)
			}
			data["human_owners"] = humans
			c.recordTask(pc.taskCtx, st.ID, "step.edited", e.Reason, data)
		}
		if err := c.retime(st, dueBefore); err != nil {
			return err
		}
		if !sameTime(dueBefore, st.Due) {
			// A new due is reported past on its own.
			if err := c.tx.SetStepOverdue(c.ctx, st.ID, nil); err != nil {
				return err
			}
		}
		if err := c.tx.TouchTask(c.ctx, pc.task.ID, c.now); err != nil {
			return err
		}
		return c.reconcile(pc.taskCtx)
	})
	return err
}

func sameSet(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func sameFields(have []store.Field, want []store.Field) bool {
	if len(have) != len(want) {
		return false
	}
	for i := range have {
		if have[i].Key != want[i].Key || have[i].Label != want[i].Label || have[i].Required != want[i].Required {
			return false
		}
	}
	return true
}

// StepMove moves a step within its section or to another one.
type StepMove struct {
	Section  string // the step's own section when empty
	Position int    // 1-based; 0 puts it last
	Reason   string
}

// MoveStep moves a step. Any member may, done steps included, since moving
// reorganizes the plan without changing the step; agents give a reason.
func (s *Service) MoveStep(ctx context.Context, actor Actor, ref SectionRef, m StepMove) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		st, err := c.step(pc, ref.Name)
		if err != nil {
			return err
		}
		if err := needReason(pc.taskCtx, m.Reason, "change the plan"); err != nil {
			return err
		}
		if m.Position < 0 {
			return Errorf(CodeInvalid, "position %d: positions start at 1", m.Position)
		}
		from := sectionByID(pc.sections, st.SectionID)
		to := from
		if m.Section != "" {
			if to, err = pc.section(m.Section); err != nil {
				return err
			}
		}
		path := pc.itemPath(st.Slug)
		if st.GroupID != 0 && to.ID != from.ID {
			// Steps do not move out of a group, and a group's steps sit in
			// one section.
			return Errorf(CodeInvalid, "%s is in group %s, whose steps stay in one section: move it within the group's run, with --position alone", path, pc.itemPath(pc.groupByID(st.GroupID).Slug))
		}
		var order []int64
		for _, x := range pc.inSection(to.ID) {
			order = append(order, x.ID)
		}
		if err := pc.checkRuns(place(order, st.ID, m.Position), st.ID, st.GroupID, path, "move"); err != nil {
			return err
		}
		before := st.Position
		for i := range pc.steps {
			if pc.steps[i].ID == st.ID {
				pc.steps[i].SectionID = to.ID
			}
		}
		if to.ID != from.ID {
			// Close the gap the step leaves behind.
			var rest []int64
			for _, x := range pc.inSection(from.ID) {
				rest = append(rest, x.ID)
			}
			if len(rest) > 0 {
				if err := c.orderSteps(pc, from.ID, rest[0], 1); err != nil {
					return err
				}
			}
			// Force a write of the new section even if the position number
			// happens to be the same.
			for i := range pc.steps {
				if pc.steps[i].ID == st.ID {
					pc.steps[i].Position = 0
				}
			}
		}
		if err := c.orderSteps(pc, to.ID, st.ID, m.Position); err != nil {
			return err
		}
		moved := pc.stepByID(st.ID)
		if to.ID == from.ID && moved.Position == before {
			return nil
		}
		c.recordTask(pc.taskCtx, st.ID, "step.moved", m.Reason, map[string]any{
			"step": pc.itemPath(st.Slug), "step_title": st.Title,
			"section": pc.itemPath(to.Slug), "section_before": pc.itemPath(from.Slug),
			"position": moved.Position, "position_before": before,
		})
		return c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
	})
	return err
}

func sectionByID(secs []store.Section, id int64) store.Section {
	for _, s := range secs {
		if s.ID == id {
			return s
		}
	}
	return store.Section{}
}
