package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/boivie/koll/internal/store"
	"github.com/boivie/koll/internal/when"
)

// Step kinds: work a member does, a wait on something outside Koll that its
// owner says has happened, and a timer the clock completes.
const (
	StepKindWork  = "work"
	StepKindWait  = "wait"
	StepKindTimer = "timer"
)

// StepKinds lists the kinds, in the order the help gives them.
var StepKinds = []string{StepKindWork, StepKindWait, StepKindTimer}

// Timing is a step's kind and the times that go with it, as a caller writes
// them. Due is a wait step's due; Within the same counted from its turn.
// Until and For are a timer's due, absolute or counted from its turn. Every
// is how often a wait step's owner looks.
type Timing struct {
	Kind   string
	Due    string
	Within string
	Every  string
	For    string
	Until  string
}

// timing is a step's kind and times as checked and stored.
type timing struct {
	kind          string
	due           *time.Time
	within, every string
}

// readDuration checks a duration a caller wrote for flag.
func readDuration(flag, s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "", nil
	}
	d, err := when.ReadDuration(s)
	if err != nil {
		return "", Errorf(CodeInvalid, "%s: %s", flag, err.Error())
	}
	return d, nil
}

// checkKind reads a step kind; empty is work.
func checkKind(k string) (string, error) {
	switch strings.TrimSpace(k) {
	case "", StepKindWork:
		return StepKindWork, nil
	case StepKindWait, StepKindTimer:
		return strings.TrimSpace(k), nil
	}
	return "", Errorf(CodeInvalid, "kind %q: a step is work, wait (something outside Koll happens) or timer (time passes)", k)
}

// newTiming checks the kind and times of a new step.
func (c *cmd) newTiming(tc *taskCtx, t Timing) (timing, error) {
	kind, err := checkKind(t.Kind)
	if err != nil {
		return timing{}, err
	}
	out := timing{kind: kind}
	if out.within, err = readDuration("within", t.Within); err != nil {
		return timing{}, err
	}
	if out.every, err = readDuration("every", t.Every); err != nil {
		return timing{}, err
	}
	forD, err := readDuration("for", t.For)
	if err != nil {
		return timing{}, err
	}
	due, err := c.parseDue(tc, t.Due)
	if err != nil {
		return timing{}, err
	}
	until, err := c.parseDue(tc, t.Until)
	if err != nil {
		return timing{}, err
	}
	switch kind {
	case StepKindWork:
		if out.within != "" || out.every != "" || forD != "" || until != nil {
			return timing{}, Errorf(CodeInvalid, "within, every, for and until are for waits and timers: give the step a kind (wait or timer), or leave them out")
		}
		out.due = due
	case StepKindWait:
		if forD != "" || until != nil {
			return timing{}, Errorf(CodeInvalid, "for and until are a timer's; a wait step's due is due (a time) or within (counted from its turn)")
		}
		switch {
		case due != nil && out.within != "":
			return timing{}, Errorf(CodeInvalid, "give a wait step one due: due (a time) or within (counted from its turn), not both")
		case due == nil && out.within == "":
			return timing{}, Errorf(CodeInvalid, "a wait step needs a due, so it never waits forever: due (a time, such as fri 09:00) or within (counted from its turn, such as 5d)")
		}
		out.due = due
	case StepKindTimer:
		if out.within != "" || out.every != "" {
			return timing{}, Errorf(CodeInvalid, "within and every are a wait step's; a timer waits for (a duration from its turn) or until (a time)")
		}
		if due != nil {
			if until != nil && !due.Equal(*until) {
				return timing{}, Errorf(CodeInvalid, "a timer's due is its until; give one of them")
			}
			until = due
		}
		switch {
		case until != nil && forD != "":
			return timing{}, Errorf(CodeInvalid, "give a timer one end: for (a duration from its turn) or until (a time), not both")
		case until == nil && forD == "":
			return timing{}, Errorf(CodeInvalid, "a timer needs an end: for (a duration from its turn, such as 2d) or until (a time, such as 2027-05-01)")
		}
		out.due, out.within = until, forD
	}
	return out, nil
}

// checkTimerShape refuses what a timer cannot have: an owner or fields,
// since the clock completes it.
func checkTimerShape(kind, ownerKind string, fields, params int) error {
	if kind != StepKindTimer {
		return nil
	}
	if ownerKind != "" {
		return Errorf(CodeInvalid, "a timer has no owner: the clock completes it (leave the owner out, or give an empty one)")
	}
	if fields > 0 {
		return Errorf(CodeInvalid, "a timer has no fields: the clock completes it")
	}
	if params > 0 {
		return errParamsOnTimer()
	}
	return nil
}

// apply writes t into st, with the zone its durations are read in.
func (t timing) apply(tc *taskCtx, st *store.Step) {
	st.Kind, st.Due, st.Within, st.Every = t.kind, t.due, t.within, t.every
	st.TimeZone = ""
	if t.within != "" || t.every != "" {
		st.TimeZone = tc.loc.String()
	}
}

// timingData is what history says of a step's kind and times.
func timingData(st store.Step, data map[string]any) {
	data["kind"] = kindOf(st)
	data["within"], data["every"] = orNil(st.Within), orNil(st.Every)
}

func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// kindOf is a step's kind; a step read without one is work.
func kindOf(st store.Step) string {
	if st.Kind == "" {
		return StepKindWork
	}
	return st.Kind
}

// zoneOf is the zone a step's durations are read in.
func zoneOf(st store.Step) *time.Location {
	if st.TimeZone != "" {
		if loc, err := time.LoadLocation(st.TimeZone); err == nil {
			return loc
		}
	}
	return time.UTC
}

// takesTurn reports whether a step that would be ready starts waiting
// instead: a wait step at its first turn, and a timer whenever (nobody
// works a timer, so it is never ready).
func takesTurn(st store.Step) bool {
	switch kindOf(st) {
	case StepKindTimer:
		return true
	case StepKindWait:
		return st.StartedAt == nil
	}
	return false
}

// startTurn is a wait step's or timer's turn: it records when the turn
// came, fixes a due counted from it, and starts waiting until the due (a
// timer) or the owner's next look (a wait step). A timer whose due has
// already passed is completed by the clock at once, and a wait step whose
// due has passed is left open, ready for its owner to look. The wait is
// the step's own, so it is created by whoever added the step, which also
// holds when the clock brings the turn. History has the clock start it.
func (c *cmd) startTurn(tc *taskCtx, rs *rounds, steps []store.Step, st store.Step) error {
	onTurn := st.StartedAt == nil
	if onTurn {
		st.StartedAt = &c.now
		if st.Within != "" {
			due, err := when.After(st.Within, c.now, zoneOf(st))
			if err != nil {
				return err
			}
			st.Due = &due
		}
	}
	data, err := c.stepData(tc, st)
	if err != nil {
		return err
	}
	data["kind"] = kindOf(st)
	if st.Due == nil {
		// The schema holds every wait step and timer to a due or a within;
		// this is a step written before that.
		return fmt.Errorf("step %s is a %s with no due", tc.itemPath(st.Slug), kindOf(st))
	}
	due := *st.Due
	if !due.After(c.now) {
		st.UpdatedAt = c.now
		if kindOf(st) == StepKindTimer {
			st.State, st.FinishedAt, st.FinishedBy = StepDone, &c.now, 0
			if err := c.tx.UpdateStep(c.ctx, st); err != nil {
				return err
			}
			data["fields"], data["state_before"], data["human_owned_by_agent"] = map[string]any{}, StepOpen, false
			c.recordClock(tc, st.ID, "step.completed", data)
			return nil
		}
		return c.tx.UpdateStep(c.ctx, st)
	}
	until := due
	w := store.Wait{StepID: st.ID, Flavor: FlavorWait, CreatedBy: st.CreatedBy, CreatedAt: c.now}
	if kindOf(st) == StepKindWait {
		w.WaitingOn = st.Title
		if st.Every != "" {
			look, err := when.After(st.Every, c.now, zoneOf(st))
			if err != nil {
				return err
			}
			if look.Before(until) {
				until = look
			}
		}
	}
	w.Until = &until
	id, err := c.tx.InsertWait(c.ctx, w, nil)
	if err != nil {
		return err
	}
	st.State, st.UpdatedAt = StepWaiting, c.now
	if err := c.tx.UpdateStep(c.ctx, st); err != nil {
		return err
	}
	data["until"], data["due"], data["wait_id"], data["on_turn"] = store.FormatTime(until), store.FormatTime(due), id, onTurn
	if err := c.roundData(tc, rs, steps, st.ID, data); err != nil {
		return err
	}
	// The turn came; nobody started the wait, least of all whoever finished
	// the step before it.
	c.recordClock(tc, st.ID, "step.wait_started", data)
	return nil
}

// retime moves the current wait of a waiting wait step or timer after its
// due moved: a timer waits until its due, and a wait step's next look is
// never later than its due, and is the due when it was the due before.
func (c *cmd) retime(st store.Step, dueBefore *time.Time) error {
	if st.State != StepWaiting || kindOf(st) == StepKindWork || st.Due == nil {
		return nil
	}
	w, err := c.tx.CurrentWait(c.ctx, st.ID)
	if err != nil {
		return err
	}
	if w.Flavor != FlavorWait || w.Until == nil {
		return nil
	}
	until := *w.Until
	switch {
	case kindOf(st) == StepKindTimer:
		until = *st.Due
	case until.After(*st.Due):
		until = *st.Due
	case dueBefore != nil && until.Equal(*dueBefore):
		until = *st.Due
	}
	if until.Equal(*w.Until) {
		return nil
	}
	return c.tx.SetWaitUntil(c.ctx, w.ID, until)
}

// notForWaits refuses what only work steps take: being claimed, paused in
// place, and the like. Nobody works a wait step or a timer.
func notForWaits(pc *planCtx, st store.Step, what string) error {
	switch kindOf(st) {
	case StepKindWait:
		return Errorf(CodeConflict, "step %s is a wait step: nobody works it, so it cannot be %s; complete it when it has happened", pc.itemPath(st.Slug), what)
	case StepKindTimer:
		return Errorf(CodeConflict, "step %s is a timer: the clock completes it, so it cannot be %s; move its due (koll step edit --until), or complete it to end it now", pc.itemPath(st.Slug), what)
	}
	return nil
}

// editTiming applies a step edit's kind and times to st, holding the result
// to the rules a new step is held to, and notes the change in data. It
// answers what changed, for step.edited. A kind changes only while the step
// is open and has never started; a due counted from the turn (within, for)
// is fixed at the turn, so once a step has started its due moves instead.
func (c *cmd) editTiming(pc *planCtx, st *store.Step, e StepEdit, data map[string]any) ([]string, error) {
	if e.Kind == nil && e.Due == nil && e.Within == nil && e.Every == nil && e.For == nil && e.Until == nil {
		return nil, nil
	}
	path := pc.itemPath(st.Slug)
	kind := kindOf(*st)
	if e.Kind != nil {
		k, err := checkKind(*e.Kind)
		if err != nil {
			return nil, err
		}
		if k != kind {
			if st.State != StepOpen || st.StartedAt != nil {
				return nil, Errorf(CodeConflict, "step %s has started (it is %s): its kind can change only before its first turn; add a step of the kind you need instead", path, st.State)
			}
			kind = k
		}
	}
	started := st.StartedAt != nil
	due, within, every := st.Due, st.Within, st.Every
	switch kind {
	case StepKindWork:
		within, every = "", ""
	case StepKindTimer:
		every = ""
	}
	givesDue := false
	readDue := func(s *string) error {
		d, err := c.parseDue(pc.taskCtx, *s)
		if err != nil {
			return err
		}
		due, givesDue = d, d != nil
		if d != nil && !started {
			within = ""
		}
		return nil
	}
	if e.Due != nil {
		if err := readDue(e.Due); err != nil {
			return nil, err
		}
	}
	if e.Until != nil {
		if kind != StepKindTimer {
			return nil, Errorf(CodeInvalid, "until is a timer's due; a %s step's due is due", kind)
		}
		if err := readDue(e.Until); err != nil {
			return nil, err
		}
	}
	counted := func(flag, owner, moveWith string, s *string) error {
		if kind != owner {
			return Errorf(CodeInvalid, "%s is for a %s step; step %s is %s", flag, owner, path, kind)
		}
		if started {
			return Errorf(CodeConflict, "step %s has started, so its due is fixed: move it with %s", path, moveWith)
		}
		d, err := readDuration(flag, *s)
		if err != nil {
			return err
		}
		if d != "" && givesDue {
			return Errorf(CodeInvalid, "give step %s one due: a time, or %s counted from its turn, not both", path, flag)
		}
		within = d
		if d != "" {
			due = nil
		}
		return nil
	}
	if e.Within != nil {
		if err := counted("within", StepKindWait, "--due", e.Within); err != nil {
			return nil, err
		}
	}
	if e.For != nil {
		if err := counted("for", StepKindTimer, "--until", e.For); err != nil {
			return nil, err
		}
	}
	if e.Every != nil {
		d, err := readDuration("every", *e.Every)
		if err != nil {
			return nil, err
		}
		if d != "" && kind != StepKindWait {
			return nil, Errorf(CodeInvalid, "every is for a wait step; step %s is %s", path, kind)
		}
		every = d
	}
	if kind != StepKindWork {
		switch {
		case started && due == nil:
			return nil, Errorf(CodeInvalid, "step %s has started and waits until its due: move the due rather than clear it", path)
		case due == nil && within == "" && kind == StepKindWait:
			return nil, Errorf(CodeInvalid, "a wait step needs a due, so it never waits forever: due (a time) or within (counted from its turn)")
		case due == nil && within == "":
			return nil, Errorf(CodeInvalid, "a timer needs an end: for (a duration from its turn) or until (a time)")
		}
	}

	var changed []string
	if kind != kindOf(*st) {
		data["kind_before"] = kindOf(*st)
		changed = append(changed, "kind")
	}
	if !sameTime(due, st.Due) {
		data["due_before"], data["due"] = dueData(st.Due), dueData(due)
		changed = append(changed, "due")
	}
	if within != st.Within {
		changed = append(changed, "within")
	}
	if every != st.Every {
		changed = append(changed, "every")
	}
	if len(changed) == 0 {
		return nil, nil
	}
	timesChanged := within != st.Within || every != st.Every
	st.Kind, st.Due, st.Within, st.Every = kind, due, within, every
	if timesChanged {
		st.TimeZone = ""
		if within != "" || every != "" {
			st.TimeZone = pc.loc.String()
		}
	}
	timingData(*st, data)
	return changed, nil
}
