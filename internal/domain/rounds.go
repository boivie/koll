package domain

import (
	"context"
	"fmt"

	"github.com/boivie/koll/internal/store"
)

// rounds is a task's pushbacks and the steps of the rounds they opened, as
// the rules about gates read them.
type rounds struct {
	latest  map[int64]store.Pushback // by gate: its last pushback
	byID    map[int64]store.Pushback
	steps   map[int64][]int64 // by pushback: the steps of the round it opened
	roundOf map[int64]int64   // by step: the pushback whose round it is in
}

func loadRounds(ctx context.Context, r store.Reader, taskID int64) (*rounds, error) {
	pbs, err := r.Pushbacks(ctx, taskID)
	if err != nil {
		return nil, err
	}
	rs := &rounds{latest: map[int64]store.Pushback{}, byID: map[int64]store.Pushback{},
		steps: map[int64][]int64{}, roundOf: map[int64]int64{}}
	if len(pbs) == 0 {
		// Most tasks have never been pushed back: no second read.
		return rs, nil
	}
	for _, p := range pbs {
		rs.byID[p.ID] = p
		if p.Number > rs.latest[p.GateID].Number {
			rs.latest[p.GateID] = p
		}
	}
	xs, err := r.RoundSteps(ctx, taskID)
	if err != nil {
		return nil, err
	}
	for _, x := range xs {
		rs.add(x.StepID, x.PushbackID)
	}
	return rs, nil
}

func (rs *rounds) add(stepID, pushbackID int64) {
	rs.steps[pushbackID] = append(rs.steps[pushbackID], stepID)
	rs.roundOf[stepID] = pushbackID
}

// isGate reports whether a step is a gate: pushed back, or carrying
// prepared rework.
func (rs *rounds) isGate(st store.Step) bool {
	_, pushed := rs.latest[st.ID]
	return pushed || st.Rework != ""
}

// inRound answers the pushback whose round a step is in.
func (rs *rounds) inRound(id int64) (store.Pushback, bool) {
	pid, ok := rs.roundOf[id]
	return rs.byID[pid], ok
}

// current answers the pushback that opened a gate's current round: its
// last, until the gate is done or dropped, which ends its loop.
func (rs *rounds) current(st store.Step) (store.Pushback, bool) {
	p, ok := rs.latest[st.ID]
	if !ok || st.State == StepDone || st.State == StepDropped {
		return store.Pushback{}, false
	}
	return p, true
}

// heldGate reports whether a step is a held gate: open, and its current
// round has no steps, so nobody has said what follows its no. Its turn does
// not come while it is held; it is the driver's.
func (rs *rounds) heldGate(st store.Step) bool {
	p, ok := rs.current(st)
	return ok && st.State == StepOpen && len(rs.steps[p.ID]) == 0
}

// held lists a task's held gates.
func (rs *rounds) held(steps []store.Step) map[int64]bool {
	out := map[int64]bool{}
	if len(rs.latest) == 0 {
		return out
	}
	for _, s := range steps {
		if rs.heldGate(s) {
			out[s.ID] = true
		}
	}
	return out
}

// answeredNo reports whether a gate's last answer was no and its turn has
// not come again: from its pushback until a wait gate starts waiting again,
// or a work gate is ready again.
func (rs *rounds) answeredNo(st store.Step) bool {
	if _, ok := rs.current(st); !ok {
		return false
	}
	if kindOf(st) == StepKindWait {
		return st.StartedAt == nil
	}
	return st.State == StepOpen && !st.Ready
}

// inFront maps each gate whose round is under way to the steps in front of
// it, directly or through other steps, and how many links away each is.
func (rs *rounds) inFront(steps []store.Step, links []store.After) map[int64]map[int64]int {
	out := map[int64]map[int64]int{}
	if len(rs.latest) == 0 {
		return out
	}
	after := map[int64][]int64{}
	for _, l := range links {
		after[l.StepID] = append(after[l.StepID], l.AfterID)
	}
	for _, g := range steps {
		if _, ok := rs.current(g); !ok {
			continue
		}
		dist := map[int64]int{}
		queue := []int64{g.ID}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			for _, a := range after[id] {
				if _, seen := dist[a]; seen || a == g.ID {
					continue
				}
				dist[a] = dist[id] + 1
				queue = append(queue, a)
			}
		}
		out[g.ID] = dist
	}
	return out
}

// frontOfGates is what joinRounds compares against: the steps in front of
// each gate whose round is under way, before a command changes links.
func (c *cmd) frontOfGates(pc *planCtx) (*rounds, map[int64]map[int64]int, error) {
	rs, err := loadRounds(c.ctx, c.tx.Reader, pc.task.ID)
	if err != nil || len(rs.latest) == 0 {
		return rs, nil, err
	}
	links, err := c.tx.AfterLinks(c.ctx, pc.task.ID)
	if err != nil {
		return nil, nil, err
	}
	return rs, rs.inFront(pc.steps, links), nil
}

// joinRounds puts in a gate's current round each step that the command put
// in front of the gate, directly or not, while the round is under way: an
// unfinished step in no round that is not a gate itself (rounds do not
// nest), in the gate's group or, for a gate in none, in no group. A step in
// front of two such gates joins the nearer one's. It
// answers the round each step joined, by step.
func (c *cmd) joinRounds(pc *planCtx, rs *rounds, before map[int64]map[int64]int) (map[int64]int, error) {
	if len(rs.latest) == 0 {
		return nil, nil
	}
	links, err := c.tx.AfterLinks(c.ctx, pc.task.ID)
	if err != nil {
		return nil, err
	}
	now := rs.inFront(pc.steps, links)
	joined := map[int64]int{}
	for _, s := range pc.steps {
		if s.State == StepDone || s.State == StepDropped || rs.isGate(s) {
			continue
		}
		if _, in := rs.roundOf[s.ID]; in {
			continue
		}
		var gate int64
		best := 0
		for _, g := range pc.steps {
			d, ok := now[g.ID][s.ID]
			if !ok || g.GroupID != s.GroupID {
				// A round stays inside its gate's group: a step of another
				// group, or of none, is only in front of the gate.
				continue
			}
			if _, was := before[g.ID][s.ID]; was {
				continue
			}
			if gate == 0 || d < best {
				gate, best = g.ID, d
			}
		}
		if gate == 0 {
			continue
		}
		p := rs.latest[gate]
		if err := c.tx.AddRoundStep(c.ctx, s.ID, p.ID); err != nil {
			return nil, err
		}
		rs.add(s.ID, p.ID)
		joined[s.ID] = p.Number + 1
	}
	return joined, nil
}

// joinedData says in history which round a step joined: round when the
// entry's own step did, and joined for the others the change brought in.
func joinedData(pc *planCtx, data map[string]any, subject int64, joined map[int64]int) {
	var others []map[string]any
	for _, s := range pc.steps {
		n, ok := joined[s.ID]
		switch {
		case !ok:
		case s.ID == subject:
			data["round"] = n
		default:
			others = append(others, map[string]any{"step": pc.itemPath(s.Slug), "round": n})
		}
	}
	if len(others) > 0 {
		data["joined"] = others
	}
}

// heldText is the driver's pushed_back item: what came back, and the three
// ways on.
func heldText(tc *taskCtx, gate store.Step, p store.Pushback) string {
	path := tc.itemPath(gate.Slug)
	return fmt.Sprintf("%s came back no: %s. Say what follows: steps in front of it (koll step add %s \"<title>\" --before %s), "+
		"another way (koll drop %s --reason … --instead <steps>), or give up on it",
		gate.Slug, oneLine(p.Note), tc.path(), gate.Slug, path)
}

// reconcileHolds keeps one pushed_back item open for the driver on each
// held gate of a task that is not finished, and clears the items of gates
// no longer held: a step joined the round, or the gate was completed or
// dropped. Only reconcile writes these items, so the driver's turn lasts
// exactly as long as the hold.
func (c *cmd) reconcileHolds(tc *taskCtx, steps []store.Step, rs *rounds, held map[int64]bool, items []store.Attention) error {
	want := map[int64]bool{}
	if tc.task.State == TaskActive || tc.task.State == TaskOnHold {
		want = held
	}
	have := map[int64]bool{}
	for _, a := range items {
		if a.ReasonKind != AttentionPushedBack {
			continue
		}
		if !want[a.StepID] || have[a.StepID] {
			if err := c.clearAttention(tc, a, 0, "reconcile"); err != nil {
				return err
			}
			continue
		}
		have[a.StepID] = true
	}
	for _, s := range steps {
		if !want[s.ID] || have[s.ID] {
			continue
		}
		if err := c.addAttention(tc, tc.task.DriverID, s.ID, AttentionPushedBack, heldText(tc, s, rs.latest[s.ID])); err != nil {
			return err
		}
	}
	return nil
}

// roundData puts in a step's history entry the round it is in and the
// pushback that opened it, so whoever its step.ready or step.waiting wakes
// knows what came back without reading further. A step in no round gets
// nothing.
func (c *cmd) roundData(tc *taskCtx, rs *rounds, steps []store.Step, stepID int64, data map[string]any) error {
	p, ok := rs.inRound(stepID)
	if !ok {
		return nil
	}
	by, err := c.handleOf(p.PushedBackBy)
	if err != nil {
		return err
	}
	for _, s := range steps {
		if s.ID == p.GateID {
			data["gate"] = tc.itemPath(s.Slug)
		}
	}
	data["round"] = p.Number + 1
	data["pushed_back"] = map[string]any{"by": by, "at": store.FormatTime(p.PushedBackAt), "note": p.Note, "comment_id": p.CommentID}
	return nil
}
