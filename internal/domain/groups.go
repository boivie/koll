package domain

import (
	"strings"

	"github.com/boivie/koll/internal/slug"
	"github.com/boivie/koll/internal/store"
)

// A group holds a run of a section's steps that lands as one (a commit, a
// pull request, an order), with the handoffs that get it there as ordinary
// steps. It is not a step: it has a table of its own and is in no after
// link, so nothing that reads steps or turns sees one. Its steps are in one
// section with no other step between them, and carry its slug in front of
// their own. A step's group is set when the step is made and never changes.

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
