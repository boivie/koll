package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// QueueRow is one thing a cross-board query found: a step, or a task as a
// whole (an Attention item with no step), with what the query's kind needs.
type QueueRow struct {
	Kind      string // running, ready, ask, attention, wait
	BoardSlug string
	TaskSlug  string
	TaskTitle string
	TaskDue   *time.Time
	StepSlug  string // "" for an item about the task as a whole
	StepTitle string
	StepDue   *time.Time
	Since     time.Time // when the item began: claimed, created, asked, added

	StepKind      string     // ready and wait: work, wait or timer
	StartedAt     *time.Time // wait: when the step's turn came
	LookDue       bool       // wait: a wait step whose look has come, open for its owner
	OwnerKind     string     // ready, wait and ask
	OwnerMemberID int64      // ready, wait and ask
	StepParams    string     // Waiting's wait and ask: the step's params as JSON, "" for none
	ClaimedBy     int64      // running
	// running: the task session the step was claimed under (0 for none),
	// whether it is still live, and its label.
	SessionID    int64
	SessionLive  bool
	SessionLabel string
	Wait         Wait // ask and wait
	Attention    Attention
	// running and ready: the pushback whose round the step is in, if any.
	Round QueueRound
	// running, ready and ask: the group the step is in; "" for none.
	GroupSlug  string
	GroupTitle string
}

// QueueRound is the round a step in a queue is in: the gate's slug, the
// round's number, and the pushback that opened it. Number is 0 when the
// step is in no round.
type QueueRound struct {
	Number    int
	Gate      string
	By        int64
	At        *time.Time
	Note      string
	CommentID int64
}

// roundJoin finds the round a step (s) is in, for roundCols.
const roundJoin = `
		LEFT JOIN round_steps rs ON rs.step_id = s.id
		LEFT JOIN pushbacks p ON p.id = rs.pushback_id
		LEFT JOIN steps g ON g.id = p.gate_id
		LEFT JOIN comments c ON c.id = p.comment_id`

const roundCols = `COALESCE(p.number + 1, 0), COALESCE(g.slug, ''), COALESCE(p.pushed_back_by, 0), p.pushed_back_at,
			COALESCE(c.body, ''), COALESCE(p.comment_id, 0)`

func (q *QueueRound) dest(at *NullTime) []any {
	return []any{&q.Number, &q.Gate, &q.By, at, &q.Note, &q.CommentID}
}

// groupJoin finds the group a step (s) is in, for groupCols.
const groupJoin = `
		LEFT JOIN step_groups sg ON sg.id = s.group_id`

const groupCols = `COALESCE(sg.slug, ''), COALESCE(sg.title, '')`

// queueFrom joins a step (s) to its task (t) and board (b), and keeps only
// active tasks on boards the member (?1) is on.
const queueFrom = `
	JOIN tasks t ON t.id = s.task_id
	JOIN boards b ON b.id = t.board_id
	JOIN board_members bm ON bm.board_id = t.board_id AND bm.member_id = ?1`

const queueCols = `b.slug, t.slug, t.title, t.due, COALESCE(s.slug, ''), COALESCE(s.title, ''), s.due`

func scanQueue(kind string, sc scanner, extra ...any) (QueueRow, error) {
	r := QueueRow{Kind: kind}
	var taskDue, stepDue NullTime
	dest := append([]any{&r.BoardSlug, &r.TaskSlug, &r.TaskTitle, &taskDue, &r.StepSlug, &r.StepTitle, &stepDue}, extra...)
	err := sc.Scan(dest...)
	r.TaskDue, r.StepDue = ptr(taskDue), ptr(stepDue)
	return r, err
}

// Queue lists what is a member's turn on the active tasks of their boards:
// the steps they hold, the ready steps owned by them or their pool (pool is
// their kind) or, with unassigned, by nobody, the current asks for them or
// their pool, and their open Attention items. Each lookup is a plain indexed
// one; the caller orders the union. A taskID other than 0 keeps only that
// task's items: a task session's queue.
func (r Reader) Queue(ctx context.Context, memberID int64, pool string, unassigned bool, taskID int64) ([]QueueRow, error) {
	var out []QueueRow

	running, err := list(ctx, r.q, "running steps", func(sc scanner) (QueueRow, error) {
		var at Time
		var sess int64
		var live bool
		var label string
		var round QueueRound
		var pushedAt NullTime
		var gs, gt string
		row, err := scanQueue("running", sc, append([]any{&at, &sess, &live, &label, &gs, &gt}, round.dest(&pushedAt)...)...)
		row.GroupSlug, row.GroupTitle = gs, gt
		row.Since, row.ClaimedBy = at.Time, memberID
		row.SessionID, row.SessionLive, row.SessionLabel = sess, live, label
		round.At = ptr(pushedAt)
		row.Round = round
		return row, err
	}, `
		SELECT `+queueCols+`, s.claimed_at, COALESCE(s.session_id, 0), COALESCE(x.ended_at IS NULL, 0), COALESCE(x.label, ''),
			`+groupCols+`, `+roundCols+`
		FROM steps s`+queueFrom+`
		LEFT JOIN task_sessions x ON x.id = s.session_id`+groupJoin+roundJoin+`
		WHERE s.claimed_by = ?1 AND s.state = 'running' AND t.state = 'active' AND (?2 = 0 OR t.id = ?2)`, memberID, taskID)
	if err != nil {
		return nil, err
	}
	out = append(out, running...)

	// ready is set on open steps of active tasks only.
	ready, err := list(ctx, r.q, "ready steps", func(sc scanner) (QueueRow, error) {
		var at Time
		var kind, stepKind string
		var owner int64
		var round QueueRound
		var pushedAt NullTime
		var gs, gt string
		row, err := scanQueue("ready", sc, append([]any{&kind, &owner, &at, &stepKind, &gs, &gt}, round.dest(&pushedAt)...)...)
		row.GroupSlug, row.GroupTitle = gs, gt
		row.OwnerKind, row.OwnerMemberID, row.Since, row.StepKind = kind, owner, at.Time, stepKind
		round.At = ptr(pushedAt)
		row.Round = round
		return row, err
	}, `
		SELECT `+queueCols+`, COALESCE(s.owner_kind, ''), COALESCE(s.owner_member_id, 0), s.created_at, s.kind,
			`+groupCols+`, `+roundCols+`
		FROM steps s`+queueFrom+groupJoin+roundJoin+`
		WHERE s.ready = 1
		  AND (s.owner_member_id = ?1 OR s.owner_kind = ?2 OR (?3 AND s.owner_kind IS NULL)) AND (?4 = 0 OR t.id = ?4)`,
		memberID, pool, unassigned, taskID)
	if err != nil {
		return nil, err
	}
	out = append(out, ready...)

	asks, err := list(ctx, r.q, "asks", func(sc scanner) (QueueRow, error) {
		var w Wait
		var created Time
		var due NullTime
		var gs, gt string
		row, err := scanQueue("ask", sc, &w.ID, &w.StepID, &w.Prompt, &w.CreatedBy, &created, &due, &gs, &gt)
		w.Flavor, w.CreatedAt, w.Due = "ask", created.Time, ptr(due)
		row.GroupSlug, row.GroupTitle = gs, gt
		row.Wait, row.Since = w, created.Time
		return row, err
	}, `
		SELECT `+queueCols+`, w.id, w.step_id, w.prompt, w.created_by, w.created_at, w.due, `+groupCols+`
		FROM waits w JOIN steps s ON s.id = w.step_id`+queueFrom+groupJoin+`
		WHERE w.resolved_at IS NULL AND w.flavor = 'ask' AND t.state = 'active'
		  AND EXISTS (SELECT 1 FROM wait_targets wt WHERE wt.wait_id = w.id AND (wt.member_id = ?1 OR wt.pool = ?2))
		  AND (?3 = 0 OR t.id = ?3)`,
		memberID, pool, taskID)
	if err != nil {
		return nil, err
	}
	out = append(out, asks...)

	att, err := list(ctx, r.q, "attention", func(sc scanner) (QueueRow, error) {
		var a Attention
		var created Time
		row, err := scanQueue("attention", sc, &a.ID, &a.StepID, &a.ReasonKind, &a.ReasonText, &created)
		a.MemberID, a.CreatedAt = memberID, created.Time
		row.Attention, row.Since = a, created.Time
		return row, err
	}, `
		SELECT b.slug, t.slug, t.title, t.due, COALESCE(s.slug, ''), COALESCE(s.title, ''), s.due,
			a.id, COALESCE(a.step_id, 0), a.reason_kind, a.reason_text, a.created_at
		FROM attention a
		JOIN tasks t ON t.id = a.task_id
		JOIN boards b ON b.id = t.board_id
		JOIN board_members bm ON bm.board_id = t.board_id AND bm.member_id = ?1
		LEFT JOIN steps s ON s.id = a.step_id
		WHERE a.member_id = ?1 AND a.cleared_at IS NULL AND t.state = 'active' AND (?2 = 0 OR t.id = ?2)`, memberID, taskID)
	if err != nil {
		return nil, err
	}
	return append(out, att...), nil
}

// Waiting lists what is in flight outside a member's hands on the active
// tasks of their boards: the current waits, the wait steps whose look has
// come (they still wait on the outside world, and an overdue one is what a
// person must hear of), the current asks for neither them nor their pool,
// and the steps others hold. With mine, it lists only the wait steps the
// member owns, waiting or due a look.
func (r Reader) Waiting(ctx context.Context, memberID int64, pool string, mine bool) ([]QueueRow, error) {
	var out []QueueRow
	scanWaitRow := func(kind string) func(sc scanner) (QueueRow, error) {
		return func(sc scanner) (QueueRow, error) {
			var w Wait
			var until, due, started NullTime
			var created Time
			var ownerKind, stepKind, params string
			var owner int64
			row, err := scanQueue(kind, sc, &w.ID, &w.StepID, &w.Flavor, &w.WaitingOn, &until, &w.Prompt, &w.CreatedBy, &created,
				&ownerKind, &owner, &stepKind, &due, &started, &params)
			w.Until, w.CreatedAt, w.Due = ptr(until), created.Time, ptr(due)
			row.Wait, row.Since, row.StartedAt = w, created.Time, ptr(started)
			row.OwnerKind, row.OwnerMemberID, row.StepKind, row.StepParams = ownerKind, owner, stepKind, params
			return row, err
		}
	}
	const waitSelect = `SELECT ` + queueCols + `, w.id, w.step_id, w.flavor, w.waiting_on, w.until, w.prompt, w.created_by, w.created_at,
			COALESCE(s.owner_kind, ''), COALESCE(s.owner_member_id, 0), s.kind, w.due, s.started_at, COALESCE(s.params, '')
		FROM waits w JOIN steps s ON s.id = w.step_id` + queueFrom + `
		WHERE w.resolved_at IS NULL AND t.state = 'active'`

	// A wait step whose look has come is ready (ready is set on open steps
	// of active tasks only). It is in flight since its last wait ended, or
	// since its turn when its due had passed by then.
	const lookSelect = `SELECT ` + queueCols + `, COALESCE(s.owner_kind, ''), COALESCE(s.owner_member_id, 0), s.started_at,
			COALESCE((SELECT MAX(w.resolved_at) FROM waits w WHERE w.step_id = s.id), s.started_at, s.created_at),
			COALESCE(s.params, '')
		FROM steps s` + queueFrom + `
		WHERE s.ready = 1 AND s.kind = 'wait'`
	scanLook := func(sc scanner) (QueueRow, error) {
		var started NullTime
		var since Time
		var ownerKind, params string
		var owner int64
		row, err := scanQueue("wait", sc, &ownerKind, &owner, &started, &since, &params)
		row.OwnerKind, row.OwnerMemberID, row.StartedAt, row.Since, row.StepParams = ownerKind, owner, ptr(started), since.Time, params
		row.StepKind, row.LookDue = "wait", true
		return row, err
	}

	if mine {
		waits, err := list(ctx, r.q, "waits", scanWaitRow("wait"), waitSelect+` AND w.flavor = 'wait'
			AND s.kind = 'wait' AND s.owner_member_id = ?1`, memberID)
		if err != nil {
			return nil, err
		}
		looks, err := list(ctx, r.q, "looks", scanLook, lookSelect+` AND s.owner_member_id = ?1`, memberID)
		return append(waits, looks...), err
	}
	waits, err := list(ctx, r.q, "waits", scanWaitRow("wait"), waitSelect+` AND w.flavor = 'wait'`, memberID)
	if err != nil {
		return nil, err
	}
	out = append(out, waits...)

	looks, err := list(ctx, r.q, "looks", scanLook, lookSelect, memberID)
	if err != nil {
		return nil, err
	}
	out = append(out, looks...)

	asks, err := list(ctx, r.q, "asks", scanWaitRow("ask"), waitSelect+` AND w.flavor = 'ask'
		AND NOT EXISTS (SELECT 1 FROM wait_targets wt WHERE wt.wait_id = w.id AND (wt.member_id = ?1 OR wt.pool = ?2))`,
		memberID, pool)
	if err != nil {
		return nil, err
	}
	out = append(out, asks...)

	running, err := list(ctx, r.q, "running steps", func(sc scanner) (QueueRow, error) {
		var at Time
		var by int64
		row, err := scanQueue("running", sc, &by, &at)
		row.ClaimedBy, row.Since = by, at.Time
		return row, err
	}, `
		SELECT `+queueCols+`, s.claimed_by, s.claimed_at FROM steps s`+queueFrom+`
		WHERE s.state = 'running' AND s.claimed_by <> ?1 AND t.state = 'active'`, memberID)
	if err != nil {
		return nil, err
	}
	return append(out, running...), nil
}

// BoardTasks lists every task on a board, whatever its state, by id.
func (r Reader) BoardTasks(ctx context.Context, boardID int64) ([]Task, error) {
	return list(ctx, r.q, "tasks", scanTask, `SELECT `+taskCols+` FROM tasks t WHERE t.board_id = ? ORDER BY t.id`, boardID)
}

// History pages

func scanHistory(sc scanner) (HistoryRow, error) {
	var h HistoryRow
	var at Time
	var data string
	err := sc.Scan(&h.ID, &h.BoardID, &h.TaskID, &h.StepID, &h.ActorID, &at, &h.Kind, &h.Reason, &data, &h.SessionID)
	h.At, h.Data = at.Time, []byte(data)
	return h, err
}

const historyCols = `h.id, h.board_id, h.task_id, h.step_id, h.actor_id, h.at, h.kind, h.reason, h.data, COALESCE(h.session_id, 0)`

// HistorySince lists up to limit history entries after id `after` on the
// boards the member is on, oldest first.
func (r Reader) HistorySince(ctx context.Context, memberID, after int64, limit int) ([]HistoryRow, error) {
	return list(ctx, r.q, "history", scanHistory, `
		SELECT `+historyCols+` FROM history h
		WHERE h.board_id IN (SELECT board_id FROM board_members WHERE member_id = ?) AND h.id > ?
		ORDER BY h.id LIMIT ?`, memberID, after, limit)
}

// TaskHistory lists up to limit of a task's newest history entries before id
// `before` (0 for the newest), newest first.
func (r Reader) TaskHistory(ctx context.Context, taskID, before int64, limit int) ([]HistoryRow, error) {
	if before <= 0 {
		before = 1<<63 - 1
	}
	return list(ctx, r.q, "history", scanHistory, `
		SELECT `+historyCols+` FROM history h WHERE h.task_id = ? AND h.id < ?
		ORDER BY h.id DESC LIMIT ?`, taskID, before, limit)
}

// TaskActor is how many of a task's history entries a member made, and when
// the last one was.
type TaskActor struct {
	MemberID int64
	Changes  int
	LastAt   time.Time
}

// TaskActors lists the members who made any of a task's history entries.
func (r Reader) TaskActors(ctx context.Context, taskID int64) ([]TaskActor, error) {
	return list(ctx, r.q, "task actors", func(sc scanner) (TaskActor, error) {
		var a TaskActor
		var last Time
		err := sc.Scan(&a.MemberID, &a.Changes, &last)
		a.LastAt = last.Time
		return a, err
	}, `SELECT h.actor_id, COUNT(*), MAX(h.at) FROM history h
		WHERE h.task_id = ? AND h.actor_id IS NOT NULL GROUP BY h.actor_id`, taskID)
}

// WaitHistory lists the entries that started waits on a task's steps, or
// on one of them when stepID is not 0 (step.wait_started, and step.looked
// for a wait step's "not yet"), oldest first.
func (r Reader) WaitHistory(ctx context.Context, taskID, stepID int64) ([]HistoryRow, error) {
	return list(ctx, r.q, "history", scanHistory, `
		SELECT `+historyCols+` FROM history h
		WHERE h.task_id = ?1 AND (?2 = 0 OR h.step_id = ?2) AND h.kind IN ('step.wait_started', 'step.looked')
		ORDER BY h.id`, taskID, stepID)
}

// LastStepEntryAt is when a step's newest history entry of a kind was
// written; ok is false when it has none.
func (r Reader) LastStepEntryAt(ctx context.Context, taskID, stepID int64, kind string) (at time.Time, ok bool, err error) {
	var t NullTime
	err = r.q.QueryRowContext(ctx, `
		SELECT h.at FROM history h WHERE h.task_id = ? AND h.step_id = ? AND h.kind = ?
		ORDER BY h.id DESC LIMIT 1`, taskID, stepID, kind).Scan(&t)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("read last %s of step %d: %w", kind, stepID, err)
	}
	return t.Time, t.Valid, nil
}

// LastHistoryID is the newest history entry's id, or 0 when there is none.
func (r Reader) LastHistoryID(ctx context.Context) (int64, error) {
	var id sql.Null[int64]
	if err := r.q.QueryRowContext(ctx, `SELECT MAX(id) FROM history`).Scan(&id); err != nil {
		return 0, fmt.Errorf("read last history id: %w", err)
	}
	return id.V, nil
}

// Cursor is how far a member has marked "since you last looked" as seen: a
// history id, 0 when they never have.
func (r Reader) Cursor(ctx context.Context, memberID int64) (int64, error) {
	var id int64
	err := r.q.QueryRowContext(ctx, `SELECT last_seen_history_id FROM member_cursors WHERE member_id = ?`, memberID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read cursor: %w", err)
	}
	return id, nil
}

// SetCursor records how far a member has seen. It never moves the cursor
// back.
func (tx *Tx) SetCursor(ctx context.Context, memberID, historyID int64) error {
	return tx.exec(ctx, "set cursor", `
		INSERT INTO member_cursors (member_id, last_seen_history_id) VALUES (?, ?)
		ON CONFLICT (member_id) DO UPDATE SET last_seen_history_id = MAX(last_seen_history_id, excluded.last_seen_history_id)`,
		memberID, historyID)
}
