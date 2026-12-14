package domain

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/boivie/koll/internal/slug"
	"github.com/boivie/koll/internal/store"
)

// PushbackSpec is what Pushback needs.
type PushbackSpec struct {
	// Note is what came back, kept as a comment on the gate.
	Note string
	// Key names what came back (a review's id, a message-id), so the same
	// answer seen twice pushes back once; "" for none.
	Key string
	// Rework is what to put in front of the gate in place of its prepared
	// rework: nil adds the prepared rework, an empty list adds nothing and
	// holds the gate for the driver.
	Rework *[]ReworkStep
}

// PushbackResult is what a pushback did: the round it opened and the steps
// in it, or that the gate is held for the driver.
type PushbackResult struct {
	Gate      string // path
	Number    int    // the gate's number-th no
	Round     int    // the round it opened: Number+1
	Steps     []string
	Held      bool
	CommentID int64
	Driver    string // who says what follows a held gate
	// Repeated is set when the gate had a pushback with the key already:
	// nothing changed, and the rest is about that pushback.
	Repeated bool
}

// Pushback ends a gate's turn in no: what it waited for, or what was
// checked, came back no. In one change it records the no and its note (a
// comment on the gate, by the pusher, whose @mentions work), puts the gate
// back to open as if its turn had not come, and adds the prepared rework,
// chained, in front of it, in the round the pushback opens; with nothing to
// add, the gate is held and its driver gets a pushed_back item. The steps
// after the gate stay where they are: they waited for a yes. A key the gate
// has used already changes nothing and answers what that pushback did.
// It needs no reason, as working the gate needs none: the note says why.
// Anyone may push back a wait gate, as anyone may complete one; a work gate
// is pushed back by whoever holds it, or by anyone when nobody does, and by
// a human as a human may release any claim.
func (s *Service) Pushback(ctx context.Context, actor Actor, ref SectionRef, spec PushbackSpec) (PushbackResult, error) {
	var out PushbackResult
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, gate, err := c.openStep(ref)
		if err != nil {
			return err
		}
		path := pc.itemPath(gate.Slug)
		note := strings.TrimSpace(spec.Note)
		if note == "" {
			return Errorf(CodeInvalid, "say what came back (--note): the rework's owners, or the driver, read it first")
		}
		if err := checkText("note", note, maxTextLen); err != nil {
			return err
		}
		key := strings.TrimSpace(spec.Key)
		if err := checkText("key", key, maxTitleLen); err != nil {
			return err
		}
		rs, err := loadRounds(c.ctx, c.tx.Reader, pc.task.ID)
		if err != nil {
			return err
		}
		if key != "" {
			if p, ok := rs.byKey(gate.ID, key); ok {
				out = rs.result(pc, gate, p)
				out.Repeated = true
				out.Driver, err = c.handleOf(pc.task.DriverID)
				return err
			}
		}
		if err := c.pushable(pc, gate, rs); err != nil {
			return err
		}
		list, err := reworkOf(gate)
		if err != nil {
			return err
		}
		if spec.Rework != nil {
			list = make([]ReworkStep, len(*spec.Rework))
			for i, r := range *spec.Rework {
				if list[i], err = c.checkReworkStep(pc.taskCtx, r); err != nil {
					if e, ok := AsError(err); ok {
						return Errorf(e.Code, "rework[%d]: %s", i, e.Message)
					}
					return err
				}
			}
		}

		turnAt, err := c.turnStartedAt(pc, gate)
		if err != nil {
			return err
		}
		number := rs.latest[gate.ID].Number + 1
		commentID, err := c.tx.InsertComment(c.ctx, store.Comment{TaskID: pc.task.ID, StepID: gate.ID, AuthorID: pc.me.ID, Body: note, CreatedAt: c.now})
		if err != nil {
			return err
		}
		p := store.Pushback{TaskID: pc.task.ID, GateID: gate.ID, Number: number, TurnStartedAt: turnAt,
			PushedBackAt: c.now, PushedBackBy: pc.me.ID, CommentID: commentID, Key: key, Note: note}
		if p.ID, err = c.tx.InsertPushback(c.ctx, p); err != nil {
			return err
		}

		// The gate goes back as if its turn had not come: the wait ends, a
		// claim is let go, and a due counted from the turn counts again
		// from the next one. An absolute due stays.
		data, err := c.stepData(pc.taskCtx, gate)
		if err != nil {
			return err
		}
		if gate.ClaimedBy != 0 {
			if data["claimed_by"], err = c.handleOf(gate.ClaimedBy); err != nil {
				return err
			}
		}
		if err := c.endWait(gate, data); err != nil {
			return err
		}
		data["state_before"] = gate.State
		gate.State, gate.ClaimedBy, gate.ClaimedAt, gate.SessionID = StepOpen, 0, nil, 0
		gate.StartedAt, gate.UpdatedAt = nil, c.now
		if gate.Within != "" {
			gate.Due = nil
		}
		if err := c.tx.UpdateStep(c.ctx, gate); err != nil {
			return err
		}
		if err := c.tx.SetStepOverdue(c.ctx, gate.ID, nil); err != nil {
			return err
		}
		gate.OverdueAt = nil
		pc.put(gate)
		data["number"], data["round"], data["note"], data["comment_id"] = number, number+1, note, commentID
		data["key"], data["turn_started_at"] = orNil(key), store.FormatTime(p.TurnStartedAt)
		data["pushed_back_at"] = store.FormatTime(c.now)
		c.recordTask(pc.taskCtx, gate.ID, "step.pushed_back", "", data)

		mentioned, _, err := c.mentioned(pc.taskCtx, note)
		if err != nil {
			return err
		}
		handles := make([]string, 0, len(mentioned))
		for _, m := range mentioned {
			handles = append(handles, m.Handle)
		}
		// A comment as any other, but it steers nobody: the rework's owners
		// hear of it when their steps are ready, the driver from the no.
		c.recordTask(pc.taskCtx, gate.ID, "comment.added", "", map[string]any{
			"comment_id": commentID, "body": note, "step": path, "mentions": handles,
			"steering": []string{}, "pushed_back": number,
		})

		added, humans, err := c.addRework(pc, gate, p, list)
		if err != nil {
			return err
		}
		// Queued still: what the pushback added goes in its own entry.
		data["rework"], data["held"], data["human_owners"] = added, len(added) == 0, humans

		for _, m := range mentioned {
			if err := c.addAttentionOnce(pc.taskCtx, m.ID, gate.ID, AttentionMention, pc.me.Handle+" mentioned you in a pushback"); err != nil {
				return err
			}
		}
		if err := c.tx.TouchTask(c.ctx, pc.task.ID, c.now); err != nil {
			return err
		}
		if err := c.reconcile(pc.taskCtx); err != nil {
			return err
		}
		driver, err := c.handleOf(pc.task.DriverID)
		if err != nil {
			return err
		}
		if data["members"], err = c.pushbackMembers(pc, added, driver); err != nil {
			return err
		}
		data["driver"] = driver
		out = PushbackResult{Gate: path, Number: number, Round: number + 1, Steps: added, Held: len(added) == 0,
			CommentID: commentID, Driver: driver}
		return nil
	})
	if err != nil {
		return PushbackResult{}, err
	}
	return out, nil
}

// pushbackMembers is whom step.pushed_back is for: the owners of the
// round's steps that are ready now, and the driver.
func (c *cmd) pushbackMembers(pc *planCtx, added []string, driver string) ([]string, error) {
	in := map[string]bool{}
	for _, p := range added {
		in[p] = true
	}
	steps, err := c.tx.Steps(c.ctx, pc.task.ID)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range steps {
		if !s.Ready || !in[pc.itemPath(s.Slug)] {
			continue
		}
		owner, err := c.ownerName(s)
		if err != nil {
			return nil, err
		}
		if owner != "" && !slices.Contains(out, owner) {
			out = append(out, owner)
		}
	}
	if !slices.Contains(out, driver) {
		out = append(out, driver)
	}
	return out, nil
}

// pushable refuses a pushback on a step whose turn it is not: a timer, a
// step in a round, one that is finished, held, before its turn, or paused
// on an ask; and an agent's on a work gate another member holds.
func (c *cmd) pushable(pc *planCtx, gate store.Step, rs *rounds) error {
	path := pc.itemPath(gate.Slug)
	if kindOf(gate) == StepKindTimer {
		return Errorf(CodeConflict, "step %s is a timer: the clock completes it, so it never comes back no; move its due (koll step edit --until) to wait longer", path)
	}
	if p, ok := rs.inRound(gate.ID); ok {
		return Errorf(CodeConflict, "step %s is in round %d of %s, and rounds do not nest: put the steps it needs in front of it (koll step add %s \"<title>\" --before %s); they join the same round",
			path, p.Number+1, pc.itemPath(pc.stepByID(p.GateID).Slug), pc.path(), gate.Slug)
	}
	switch gate.State {
	case StepDone, StepDropped:
		return stateError(pc, gate, "push back")
	}
	if rs.heldGate(gate) {
		return Errorf(CodeConflict, "step %s came back no already and is held: say what follows (koll step add %s \"<title>\" --before %s, or koll drop %s --reason … --instead <steps>)",
			path, pc.path(), gate.Slug, path)
	}
	if kindOf(gate) == StepKindWork {
		// A work gate's turn is while it is ready or worked: the review
		// is someone's work, and its no ends that work.
		if gate.State == StepOpen && !gate.Ready {
			return Errorf(CodeConflict, "step %s is not ready: a no ends a turn, so push it back once its turn has come; until then, put what it needs in front of it (koll step add %s \"<title>\" --before %s)",
				path, pc.path(), gate.Slug)
		}
		if err := c.heldByOther(pc, gate); err != nil {
			return err
		}
	} else if gate.StartedAt == nil {
		return Errorf(CodeConflict, "step %s has not had its turn yet: a no ends a turn, so push it back once it is waiting; if what it waits for already happened, complete it", path)
	}
	if gate.State == StepWaiting {
		w, err := c.tx.CurrentWait(c.ctx, gate.ID)
		if err != nil {
			return err
		}
		if w.Flavor == FlavorAsk {
			return Errorf(CodeConflict, "step %s is paused on an ask: answer it (koll answer) or end it (koll resume) first", path)
		}
		if kindOf(gate) == StepKindWork {
			return Errorf(CodeConflict, "step %s is paused: end the pause first (koll resume)", path)
		}
	}
	return nil
}

// turnStartedAt is when a gate's turn began, as Where the time went reads
// it: a wait gate's when it started waiting, a work gate's when it last
// became ready, which its claim and its work come after. Should history
// hold no step.ready for it, its claim, or failing that its creation, is
// the nearest record of its turn: a pushback is never refused for it.
func (c *cmd) turnStartedAt(pc *planCtx, gate store.Step) (time.Time, error) {
	if kindOf(gate) != StepKindWork {
		return *gate.StartedAt, nil
	}
	at, ok, err := c.tx.LastStepEntryAt(c.ctx, pc.task.ID, gate.ID, EventStepReady)
	switch {
	case err != nil:
		return time.Time{}, err
	case ok:
		return at, nil
	case gate.ClaimedAt != nil:
		return *gate.ClaimedAt, nil
	}
	return gate.CreatedAt, nil
}

// addRework adds the steps a pushback puts in front of its gate: chained,
// the last in the gate's after, all just before it in its section, in the
// round the pushback opened. Each is named as koll step add names a step.
// It answers their paths, and the human owners of those an agent added.
func (c *cmd) addRework(pc *planCtx, gate store.Step, p store.Pushback, list []ReworkStep) ([]string, []string, error) {
	paths, humans := []string{}, []string{}
	sec := sectionByID(pc.sections, gate.SectionID)
	var last store.Step
	for _, r := range list {
		base := r.Slug
		if base == "" {
			base = slug.Make(r.Title)
		}
		sl, err := slug.Unique(base, "step", c.nameTaken(pc.task.ID))
		if err != nil {
			return nil, nil, err
		}
		ns := NewStep{Title: r.Title, Slug: sl, Section: sec.Slug, Position: pc.stepByID(gate.ID).Position,
			Owner: r.Owner, Description: r.Description, Fields: fieldDefs(r.Fields), Params: r.Params,
			Kind: r.Kind, Within: r.Within, Every: r.Every, For: r.For,
			working: true, extra: map[string]any{"round": p.Number + 1, "before": pc.itemPath(gate.Slug)}}
		if last.ID != 0 {
			ns.After = []string{last.Slug}
		}
		if _, err := c.addStep(pc, ns); err != nil {
			return nil, nil, err
		}
		if last, err = pc.step(sl); err != nil {
			return nil, nil, err
		}
		if err := c.tx.AddRoundStep(c.ctx, last.ID, p.ID); err != nil {
			return nil, nil, err
		}
		paths = append(paths, pc.itemPath(sl))
		human, err := c.humanOwned(last.OwnerKind, last.OwnerMemberID)
		if err != nil {
			return nil, nil, err
		}
		if human && pc.isAgent() {
			owner, err := c.ownerName(last)
			if err != nil {
				return nil, nil, err
			}
			humans = append(humans, owner)
		}
	}
	if last.ID != 0 {
		if err := c.putInFront(pc, last, pc.stepByID(gate.ID), ""); err != nil {
			return nil, nil, err
		}
	}
	return paths, humans, nil
}

// byKey finds a gate's pushback with a key.
func (rs *rounds) byKey(gateID int64, key string) (store.Pushback, bool) {
	for _, p := range rs.byID {
		if p.GateID == gateID && p.Key == key {
			return p, true
		}
	}
	return store.Pushback{}, false
}

// result says what a pushback did, as its round stands now.
func (rs *rounds) result(pc *planCtx, gate store.Step, p store.Pushback) PushbackResult {
	out := PushbackResult{Gate: pc.itemPath(gate.Slug), Number: p.Number, Round: p.Number + 1, Steps: []string{}, CommentID: p.CommentID}
	for _, id := range rs.steps[p.ID] {
		out.Steps = append(out.Steps, pc.itemPath(pc.stepByID(id).Slug))
	}
	if cur, ok := rs.current(gate); ok && cur.ID == p.ID {
		out.Held = rs.heldGate(gate)
	}
	return out
}
