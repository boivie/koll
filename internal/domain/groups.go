package domain

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/boivie/koll/internal/slug"
	"github.com/boivie/koll/internal/store"
)

// A group holds a run of a section's steps that lands as one (a commit, a
// pull request, an order), with the handoffs that get it there as ordinary
// steps. It is not a step: it has a table of its own and is in no after
// link, so nothing that reads steps or turns sees one. Its steps are in one
// section with no other step between them, and those made in it carry its
// slug in front of their own. A step's group is set when the step is made,
// or when a run of steps in no group is wrapped in a new one (WrapGroup),
// and never changes after that.

func (pc *planCtx) group(sl string) (store.Group, bool) {
	for _, g := range pc.groups {
		if g.Slug == sl {
			return g, true
		}
	}
	return store.Group{}, false
}

func (pc *planCtx) groupByID(id int64) store.Group {
	for _, g := range pc.groups {
		if g.ID == id {
			return g
		}
	}
	return store.Group{}
}

// inGroup is the slug a step named sl is stored under in the group with
// slug g: the group's slug and a dash in front, so a slug on its own says
// which change the step belongs to. A slug that already starts with the
// group's is kept as it is.
func inGroup(g, sl string) string {
	if g == "" || sl == "" || strings.HasPrefix(sl, g+"-") {
		return sl
	}
	return g + "-" + sl
}

// stepSlug picks a new step's slug, however the step is made: the one
// given, or one made from its title (fallback when the title makes none). A
// numbered slug is a base that takes -2, -3 when it is taken, as prepared
// rework's is at each pushback; any other given slug is refused when taken.
// A step in a group carries the group's slug in front of its own.
func (c *cmd) stepSlug(pc *planCtx, group int64, given, title, fallback string, numbered bool) (string, error) {
	g := ""
	if group != 0 {
		g = pc.groupByID(group).Slug
	}
	taken := c.nameTaken(pc.task.ID)
	if given == "" || numbered {
		base := given
		if base == "" {
			base = slug.Make(title)
		}
		if base == "" {
			base = fallback
		}
		return slug.Unique(slug.Make(inGroup(g, base)), fallback, taken)
	}
	sl, err := groupedSlug(g, given)
	if err != nil {
		return "", err
	}
	return pickSlug(sl, "", fallback, "a section, group or step of "+pc.path(), taken)
}

// groupedSlug is a given step slug as a step in group g stores it, refused
// when it is not a slug or is too long with the group's in front.
func groupedSlug(g, given string) (string, error) {
	if !slug.Valid(given) {
		return "", Errorf(CodeInvalid, "slug %q: use lowercase letters, digits and single hyphens, at most %d characters", given, slug.MaxLen)
	}
	sl := inGroup(g, given)
	if len(sl) > slug.MaxLen {
		return "", Errorf(CodeInvalid, "slug %q is %q in group %s, longer than %d characters: give a shorter one", given, sl, g, slug.MaxLen)
	}
	return sl, nil
}

// lastSteps lists a group's last steps: those no other step of the group
// comes after. A step written after the group is stored after them.
func lastSteps(pc *planCtx, links []store.After, groupID int64) []store.Step {
	inner := map[int64]bool{}
	for _, l := range links {
		if pc.stepByID(l.StepID).GroupID == groupID && pc.stepByID(l.AfterID).GroupID == groupID {
			inner[l.AfterID] = true
		}
	}
	var out []store.Step
	for _, s := range pc.steps {
		if s.GroupID == groupID && !inner[s.ID] {
			out = append(out, s)
		}
	}
	return out
}

// addGroup makes a group for a plan document, before its steps are added
// into it. It records group.added with the paths its steps will have.
func (c *cmd) addGroup(pc *planCtx, g store.Group, steps []string, reason string) (int64, error) {
	g.TaskID, g.Version, g.CreatedBy, g.CreatedAt, g.UpdatedAt = pc.task.ID, 1, pc.me.ID, c.now, c.now
	id, err := c.tx.InsertGroup(c.ctx, g)
	if err != nil {
		return 0, err
	}
	g.ID = id
	pc.groups = append(pc.groups, g)
	paths := make([]string, len(steps))
	for i, s := range steps {
		paths[i] = pc.itemPath(s)
	}
	c.recordTask(pc.taskCtx, 0, "group.added", reason, map[string]any{
		"group": pc.itemPath(g.Slug), "title": g.Title, "steps": paths,
	})
	return id, nil
}

// step is the step a command names by slug. A group's slug is refused as a
// section's is, but saying where its turn is: a group has no turn of its
// own, its current steps have.
func (c *cmd) step(pc *planCtx, name string) (store.Step, error) {
	st, err := pc.step(name)
	if err == nil {
		return st, nil
	}
	if g, ok := pc.group(name); ok {
		return st, c.notAStep(pc, g)
	}
	return st, err
}

// notAStep refuses a group where a step is wanted, naming its current
// steps (running, waiting, ready or held), or all its steps when none is.
func (c *cmd) notAStep(pc *planCtx, g store.Group) error {
	rs, err := loadRounds(c.ctx, c.tx.Reader, pc.task.ID)
	if err != nil {
		return err
	}
	return groupNotAStep(pc.itemPath, g, pc.steps, rs)
}

func groupNotAStep(path func(string) string, g store.Group, steps []store.Step, rs *rounds) *Error {
	var current, all []string
	for _, st := range steps {
		if st.GroupID != g.ID {
			continue
		}
		all = append(all, path(st.Slug))
		if isCurrent(st, rs.heldGate(st)) {
			current = append(current, path(st.Slug))
		}
	}
	if len(current) > 0 {
		return Errorf(CodeNotFound, "%s is a group, not a step; its turn is at %s", path(g.Slug), strings.Join(current, ", "))
	}
	return Errorf(CodeNotFound, "%s is a group, not a step; name one of its steps: %s", path(g.Slug), strings.Join(all, ", "))
}

// checkRuns refuses an order of a section's steps (by id) that would break
// a group's run: a group's steps sit together, so a step lands inside a run
// only by joining it, and a step in a group moves only within its run.
// moved is the step being placed, which is in group (0 for none), and what
// is "add" or "move"; name is how the refusal names the step.
func (pc *planCtx) checkRuns(order []int64, moved, group int64, name, what string) error {
	for _, g := range pc.groups {
		first, last, n := -1, -1, 0
		for i, id := range order {
			if pc.stepByID(id).GroupID == g.ID || (id == moved && group == g.ID) {
				if first < 0 {
					first = i
				}
				last, n = i, n+1
			}
		}
		if n == 0 || last-first+1 == n {
			continue
		}
		gp := pc.itemPath(g.Slug)
		if group == g.ID {
			return Errorf(CodeInvalid, "%s is in group %s, whose steps sit together: %s it within the group's run, positions %s", name, gp, what, runSpan(pc, order, moved, g.ID))
		}
		if what == "move" {
			return Errorf(CodeInvalid, "that position is inside group %s (positions %s), and steps do not move into a group: put the step before or after its run", gp, runSpan(pc, order, moved, g.ID))
		}
		return Errorf(CodeInvalid, "that position is inside group %s (positions %s): a step joins a group only when it is put in front of one of its steps, with --before", gp, runSpan(pc, order, moved, g.ID))
	}
	return nil
}

// runSpan is where a group's run sits in its section, as 1-based positions
// in the order without the step being placed.
func runSpan(pc *planCtx, order []int64, moved, group int64) string {
	first, last, i := 0, 0, 0
	for _, id := range order {
		if id == moved {
			continue
		}
		i++
		if pc.stepByID(id).GroupID == group {
			if first == 0 {
				first = i
			}
			last = i
		}
	}
	if first == 0 {
		return ""
	}
	if first == last {
		return fmt.Sprint(first)
	}
	return fmt.Sprintf("%d to %d", first, last)
}

// GroupEdit changes a group; nil leaves a field as it is. Version is the
// group's version the caller last read: it is required to change the
// description, which overwrites the spec, and checked whenever it is given.
type GroupEdit struct {
	Version     int
	Title       *string
	Description *string
	Reason      string
}

// EditGroup changes a group's title or description, the spec its steps are
// worked from. Any member may; agents give a reason. A group has no state
// or turn, so finished groups are edited as open ones are.
func (s *Service) EditGroup(ctx context.Context, actor Actor, ref SectionRef, e GroupEdit) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		g, ok := pc.group(ref.Name)
		if !ok {
			return Errorf(CodeNotFound, "task %s has no group %q", pc.path(), ref.Name)
		}
		path := pc.itemPath(g.Slug)
		if err := needReason(pc.taskCtx, e.Reason, "change the plan"); err != nil {
			return err
		}
		data := map[string]any{"group": path}
		var changed []string
		if e.Title != nil {
			title, err := cleanTitle("group title", *e.Title)
			if err != nil {
				return err
			}
			if title != g.Title {
				data["title_before"] = g.Title
				g.Title = title
				changed = append(changed, "title")
			}
		}
		if e.Description != nil && *e.Description != g.Description {
			if err := checkText("description", *e.Description, maxTextLen); err != nil {
				return err
			}
			if e.Version == 0 {
				return checkVersion("group "+path, g.Version, 0)
			}
			g.Description = *e.Description
			changed = append(changed, "description")
		}
		if len(changed) == 0 {
			return nil
		}
		if e.Version != 0 {
			if err := checkVersion("group "+path, g.Version, e.Version); err != nil {
				return err
			}
		}
		g.Version++
		g.UpdatedAt = c.now
		if err := c.tx.UpdateGroup(c.ctx, g); err != nil {
			return err
		}
		data["changed"], data["title"] = changed, g.Title
		c.recordTask(pc.taskCtx, 0, "group.edited", e.Reason, data)
		return c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
	})
	return err
}

// NewGroup is what WrapGroup needs: the group, and the steps it wraps.
type NewGroup struct {
	Title       string
	Slug        string // generated from the title when empty
	Description string
	Steps       []string // slugs (or paths) of steps that sit together in one section
	Reason      string
}

// WrapGroup wraps a run of a section's steps in a new group, for a plan that
// started flat and grew. The steps must sit together in one section, in no
// group, and a round's steps go with their gate, so the group holds a run
// as a plan document's would. The steps keep their slugs and their after
// links: slugs never change, so a wrapped step's does not carry the group's
// in front, and nothing is chained. Any member may; agents give a reason.
func (s *Service) WrapGroup(ctx context.Context, actor Actor, ref TaskRef, ng NewGroup) (string, error) {
	var sl string
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		sl, err = c.wrapGroup(pc, ng)
		return err
	})
	return sl, err
}

func (c *cmd) wrapGroup(pc *planCtx, ng NewGroup) (string, error) {
	if err := needReason(pc.taskCtx, ng.Reason, "change the plan"); err != nil {
		return "", err
	}
	title, err := cleanTitle("group title", ng.Title)
	if err != nil {
		return "", err
	}
	if err := checkText("description", ng.Description, maxTextLen); err != nil {
		return "", err
	}
	if len(ng.Steps) == 0 {
		return "", Errorf(CodeInvalid, "name the steps to wrap: a group holds at least one step")
	}
	wrapped := map[int64]bool{}
	var steps []store.Step
	for _, name := range ng.Steps {
		name = strings.TrimSpace(name)
		if i := strings.LastIndexByte(name, '/'); i >= 0 {
			name = name[i+1:]
		}
		st, err := c.step(pc, name)
		if err != nil {
			return "", err
		}
		path := pc.itemPath(st.Slug)
		if wrapped[st.ID] {
			return "", Errorf(CodeInvalid, "%s is named twice", path)
		}
		if st.GroupID != 0 {
			return "", Errorf(CodeInvalid, "%s is in group %s already, and groups do not nest", path, pc.itemPath(pc.groupByID(st.GroupID).Slug))
		}
		if len(steps) > 0 && st.SectionID != steps[0].SectionID {
			return "", Errorf(CodeInvalid, "%s is in section %s and %s in section %s: a group's steps are in one section",
				pc.itemPath(steps[0].Slug), sectionByID(pc.sections, steps[0].SectionID).Slug, path, sectionByID(pc.sections, st.SectionID).Slug)
		}
		wrapped[st.ID] = true
		steps = append(steps, st)
	}
	// The steps sit together: nothing of the section between the first and
	// the last of them, whatever order they were named in.
	run := pc.inSection(steps[0].SectionID)
	first, last := -1, -1
	for i, st := range run {
		if wrapped[st.ID] {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	for _, st := range run[first : last+1] {
		if !wrapped[st.ID] {
			return "", Errorf(CodeInvalid, "%s sits between the steps to wrap: a group's steps sit together, so wrap it too, or move it out of the run with koll step move", pc.itemPath(st.Slug))
		}
	}
	// A no stays inside the group: a round's steps go with their gate.
	rs, err := loadRounds(c.ctx, c.tx.Reader, pc.task.ID)
	if err != nil {
		return "", err
	}
	for _, st := range run[first : last+1] {
		if p, ok := rs.inRound(st.ID); ok && !wrapped[p.GateID] {
			return "", Errorf(CodeInvalid, "%s is in a round of %s, which is not wrapped: a round's steps are in their gate's group, so wrap both", pc.itemPath(st.Slug), pc.itemPath(pc.stepByID(p.GateID).Slug))
		}
		if _, ok := rs.latest[st.ID]; ok {
			for _, p := range rs.byID {
				if p.GateID != st.ID {
					continue
				}
				for _, id := range rs.steps[p.ID] {
					if !wrapped[id] {
						return "", Errorf(CodeInvalid, "%s is in a round of %s, which is wrapped: a round's steps are in their gate's group, so wrap both", pc.itemPath(pc.stepByID(id).Slug), pc.itemPath(st.Slug))
					}
				}
			}
		}
	}
	given := ng.Slug
	if given != "" && len(given) > maxGroupSlug {
		return "", Errorf(CodeInvalid, "slug %q: a group's slug is at most %d characters, so the slugs of steps added to it have room after it", given, maxGroupSlug)
	}
	base := title
	if given == "" {
		base = slug.Cut(slug.Make(title), genGroupSlug)
	}
	sl, err := pickSlug(given, base, "group", "a section, group or step of "+pc.path(), c.nameTaken(pc.task.ID))
	if err != nil {
		return "", err
	}
	names := make([]string, 0, last-first+1)
	for _, st := range run[first : last+1] {
		names = append(names, st.Slug)
	}
	id, err := c.addGroup(pc, store.Group{Slug: sl, Title: title, Description: ng.Description}, names, ng.Reason)
	if err != nil {
		return "", err
	}
	for _, st := range run[first : last+1] {
		if err := c.tx.SetStepGroup(c.ctx, st.ID, id); err != nil {
			return "", err
		}
		st.GroupID = id
		pc.put(st)
	}
	return sl, c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
}

// Group states, worked out from a group's steps when the plan is read and
// never stored.
const (
	GroupNotReached = "not_reached" // no step has had its turn
	GroupUnderWay   = "under_way"   // a step has had its turn, and a step is unfinished
	GroupDone       = "done"        // every step is finished, and one is done
	GroupDropped    = "dropped"     // every step is dropped
)

// GroupView is a group as the plan is read: its spec, its steps, and where
// it stands, worked out from them.
type GroupView struct {
	Group   store.Group
	Section string   // its section's slug
	Steps   []string // its steps' slugs, in plan order
	State   string   // GroupNotReached, GroupUnderWay, GroupDone or GroupDropped
	// Current are the slugs of the steps whose turn it is: running,
	// waiting, ready or held.
	Current []string
	// Progress counts its steps as a task's progress does, leaving out the
	// rework of rounds that are over, which fold away.
	Progress Progress
	// Rounds is how far its gate has gone round: 0 before any no, then the
	// round under way (2 after the first no) and, once the group is
	// finished, how many rounds it took. With more than one gate, the one
	// that went round most.
	Rounds int
	// After are the slugs of the steps outside the group that its first
	// steps come after: what the group comes after, in plan order.
	After []string
}

// GroupField is a filled field of a step in a group: what the change has so
// far, whichever step filled it.
type GroupField struct {
	Step string // the step's slug
	FieldView
}

// isCurrent reports whether it is a step's turn: it is running or waiting,
// ready, or a held gate.
func isCurrent(st store.Step, held bool) bool {
	return st.State == StepRunning || st.State == StepWaiting || (st.State == StepOpen && st.Ready) || held
}

// hadTurn reports whether a step's turn has come at some point: it is
// current or done, or it started (a wait step or timer). A dropped step
// whose turn never came, or an open one not reached, has not.
func hadTurn(st StepView) bool {
	return isCurrent(st.Step, st.Held) || st.Step.State == StepDone || st.Step.StartedAt != nil
}

// readGroups works out each group's state from its steps, in plan order.
func (p *plan) readGroups(groups []store.Group) {
	if len(groups) == 0 {
		return
	}
	byID := map[int64]store.Group{}
	for _, g := range groups {
		byID[g.ID] = g
	}
	index := map[string]int{} // by step slug: its index in p.steps
	at := map[int64]int{}     // by group id: its index in p.groups
	var steps [][]StepView    // each group's steps, in plan order
	for i, st := range p.steps {
		index[st.Step.Slug] = i
		id := st.Step.GroupID
		if id == 0 {
			continue
		}
		j, ok := at[id]
		if !ok {
			j, at[id] = len(p.groups), len(p.groups)
			p.groups = append(p.groups, GroupView{Group: byID[id], Section: st.Section})
			steps = append(steps, nil)
		}
		steps[j] = append(steps[j], st)
	}
	for i := range p.groups {
		g := &p.groups[i]
		ss := steps[i]
		in := map[string]bool{}
		for _, st := range ss {
			in[st.Step.Slug] = true
		}
		var counted []store.Step
		finished, done, turned, after := 0, false, false, map[string]bool{}
		for _, st := range ss {
			g.Steps = append(g.Steps, st.Step.Slug)
			if isCurrent(st.Step, st.Held) {
				g.Current = append(g.Current, st.Step.Slug)
			}
			if st.Step.State == StepDone || st.Step.State == StepDropped {
				finished++
			}
			done = done || st.Step.State == StepDone
			turned = turned || hadTurn(st)
			if st.Round == nil || !st.Round.Over {
				counted = append(counted, st.Step)
			}
			if n := len(st.Pushbacks); n > 0 {
				g.Rounds = max(g.Rounds, n+1)
			}
			first := true
			for _, a := range st.After {
				first = first && !in[a]
			}
			if first {
				for _, a := range st.After {
					after[a] = true
				}
			}
		}
		g.Progress = progressOf(counted)
		switch {
		case finished == len(ss) && done:
			g.State = GroupDone
		case finished == len(ss):
			g.State = GroupDropped
		case turned:
			g.State = GroupUnderWay
		default:
			g.State = GroupNotReached
		}
		for a := range after {
			g.After = append(g.After, a)
		}
		slices.SortFunc(g.After, func(a, b string) int { return cmp.Compare(index[a], index[b]) })
	}
}

// group is the group with this slug, if the plan has one.
func (p *plan) group(sl string) (GroupView, bool) {
	if sl == "" {
		return GroupView{}, false
	}
	for _, g := range p.groups {
		if g.Group.Slug == sl {
			return g, true
		}
	}
	return GroupView{}, false
}

// groupFields are the filled fields of the steps of group g other than the
// step named except, in plan order: what the change has so far.
func (p *plan) groupFields(g GroupView, except string) []GroupField {
	var out []GroupField
	for _, st := range p.steps {
		if st.Group != g.Group.Slug || st.Step.Slug == except {
			continue
		}
		for _, f := range st.Fields {
			if f.Value != nil {
				out = append(out, GroupField{Step: st.Step.Slug, FieldView: f})
			}
		}
	}
	return out
}

// GroupDetail is group-level inspect: the group's description, which is
// the spec, what it comes after, and its steps in full with their rounds.
type GroupDetail struct {
	Board store.Board
	Task  store.Task
	Group GroupView
	After []StepView // the steps outside it that its first steps come after
	Steps []StepView // its steps, in plan order
	Turns []TurnView // its gates' ended turns, in plan order
}

// GroupDetail answers group-level inspect for a group of a task on one of
// the caller's boards.
func (s *Service) GroupDetail(ctx context.Context, actor Actor, ref SectionRef) (GroupDetail, error) {
	p, err := s.readPlan(ctx, actor, ref.task())
	if err != nil {
		return GroupDetail{}, err
	}
	g, ok := p.group(ref.Name)
	if !ok {
		return GroupDetail{}, Errorf(CodeNotFound, "task %s/%s has no group %q", ref.Board, ref.Task, ref.Name)
	}
	d := GroupDetail{Board: p.board, Task: p.task, Group: g}
	gates := map[string]bool{}
	for _, st := range p.steps {
		if st.Group == g.Group.Slug {
			d.Steps = append(d.Steps, st)
			gates[st.Step.Slug] = true
		}
		if slices.Contains(g.After, st.Step.Slug) {
			d.After = append(d.After, st)
		}
	}
	for _, t := range p.turns {
		if gates[t.Gate] {
			d.Turns = append(d.Turns, t)
		}
	}
	return d, nil
}
