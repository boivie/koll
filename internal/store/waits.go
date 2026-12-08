package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Wait is a row of waits: why a waiting step is paused, now or before.
type Wait struct {
	ID         int64
	StepID     int64
	Flavor     string // "ask" or "wait"
	WaitingOn  string
	Until      *time.Time
	Prompt     string  // an ask's question, or a wait's note
	Answer     *string // an ask's answer, once given
	CreatedBy  int64
	CreatedAt  time.Time
	ResolvedAt *time.Time
	ResolvedBy int64      // 0 when the clock resolved it, or while it is current
	Due        *time.Time // an ask's: when it should be answered by
	OverdueAt  *time.Time // when an ask was reported past its due
}

// WaitTarget is a row of wait_targets: a member, or a pool, an ask is for.
type WaitTarget struct {
	MemberID int64  // 0 for a pool
	Pool     string // "human", "agent", or "" for a member
}

const waitCols = `w.id, w.step_id, w.flavor, w.waiting_on, w.until, w.prompt, w.answer, w.created_by, w.created_at,
	w.resolved_at, COALESCE(w.resolved_by, 0), w.due, w.overdue_at`

func scanWait(sc scanner) (Wait, error) {
	var w Wait
	var until, resolved, due, overdue NullTime
	var created Time
	var answer sql.Null[string]
	err := sc.Scan(&w.ID, &w.StepID, &w.Flavor, &w.WaitingOn, &until, &w.Prompt, &answer, &w.CreatedBy, &created,
		&resolved, &w.ResolvedBy, &due, &overdue)
	w.Until, w.CreatedAt, w.ResolvedAt, w.Due, w.OverdueAt = ptr(until), created.Time, ptr(resolved), ptr(due), ptr(overdue)
	if answer.Valid {
		a := answer.V
		w.Answer = &a
	}
	return w, err
}

// CurrentWait reads a step's current wait, or answers ErrNotFound when it
// has none.
func (r Reader) CurrentWait(ctx context.Context, stepID int64) (Wait, error) {
	w, err := scanWait(r.q.QueryRowContext(ctx, `SELECT `+waitCols+` FROM waits w WHERE w.step_id = ? AND w.resolved_at IS NULL`, stepID))
	return w, one("wait", err)
}

// WaitByID reads one wait.
func (r Reader) WaitByID(ctx context.Context, id int64) (Wait, error) {
	w, err := scanWait(r.q.QueryRowContext(ctx, `SELECT `+waitCols+` FROM waits w WHERE w.id = ?`, id))
	return w, one("wait", err)
}

// StepWaits lists a step's waits, current and past, oldest first.
func (r Reader) StepWaits(ctx context.Context, stepID int64) ([]Wait, error) {
	return list(ctx, r.q, "waits", scanWait, `SELECT `+waitCols+` FROM waits w WHERE w.step_id = ? ORDER BY w.id`, stepID)
}

// CurrentWaits lists the current waits of a task's steps.
func (r Reader) CurrentWaits(ctx context.Context, taskID int64) ([]Wait, error) {
	return list(ctx, r.q, "waits", scanWait, `
		SELECT `+waitCols+` FROM waits w JOIN steps s ON s.id = w.step_id
		WHERE s.task_id = ? AND w.resolved_at IS NULL ORDER BY w.id`, taskID)
}

// DueWaits lists the current waits whose until is at or before now,
// earliest first.
func (r Reader) DueWaits(ctx context.Context, now time.Time) ([]Wait, error) {
	return list(ctx, r.q, "waits", scanWait, `
		SELECT `+waitCols+` FROM waits w
		WHERE w.resolved_at IS NULL AND w.until IS NOT NULL AND w.until <= ? ORDER BY w.until, w.id`, T(now))
}

// NextUntil is the earliest until of any current wait, or nil when no
// current wait has one.
func (r Reader) NextUntil(ctx context.Context) (*time.Time, error) {
	var t NullTime
	err := r.q.QueryRowContext(ctx, `SELECT MIN(until) FROM waits WHERE resolved_at IS NULL AND until IS NOT NULL`).Scan(&t)
	if err != nil {
		return nil, fmt.Errorf("read next until: %w", err)
	}
	return ptr(t), nil
}

// WaitTargets lists who an ask is for, in the order they were given.
func (r Reader) WaitTargets(ctx context.Context, waitID int64) ([]WaitTarget, error) {
	return list(ctx, r.q, "wait targets", func(sc scanner) (WaitTarget, error) {
		var t WaitTarget
		err := sc.Scan(&t.MemberID, &t.Pool)
		return t, err
	}, `SELECT COALESCE(member_id, 0), COALESCE(pool, '') FROM wait_targets WHERE wait_id = ? ORDER BY rowid`, waitID)
}

// InsertWait starts a wait, with its targets, and answers its id.
func (tx *Tx) InsertWait(ctx context.Context, w Wait, targets []WaitTarget) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO waits (step_id, flavor, waiting_on, until, prompt, created_by, created_at, due)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		w.StepID, w.Flavor, w.WaitingOn, null(w.Until), w.Prompt, w.CreatedBy, T(w.CreatedAt), null(w.Due))
	if err != nil {
		return 0, fmt.Errorf("insert wait: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("insert wait: %w", err)
	}
	for _, t := range targets {
		if err := tx.exec(ctx, "insert wait target", `INSERT INTO wait_targets (wait_id, member_id, pool) VALUES (?, ?, ?)`,
			id, nullInt(t.MemberID), nullString(t.Pool)); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// ResolveWait ends a current wait, with an ask's answer when there is one,
// and reports whether it did: false means it had already ended. by is 0
// when the clock ends it.
func (tx *Tx) ResolveWait(ctx context.Context, id int64, at time.Time, by int64, answer *string) (bool, error) {
	var a sql.Null[string]
	if answer != nil {
		a.V, a.Valid = *answer, true
	}
	res, err := tx.tx.ExecContext(ctx, `
		UPDATE waits SET resolved_at = ?, resolved_by = ?, answer = ? WHERE id = ? AND resolved_at IS NULL`,
		T(at), nullInt(by), a, id)
	if err != nil {
		return false, fmt.Errorf("resolve wait: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("resolve wait: %w", err)
	}
	return n == 1, nil
}

// Comment is a row of comments.
type Comment struct {
	ID        int64
	TaskID    int64
	StepID    int64 // 0 for a comment on the task as a whole
	AuthorID  int64
	Body      string
	CreatedAt time.Time
}

// InsertComment adds a comment and answers its id.
func (tx *Tx) InsertComment(ctx context.Context, c Comment) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `INSERT INTO comments (task_id, step_id, author_id, body, created_at) VALUES (?, ?, ?, ?, ?)`,
		c.TaskID, nullInt(c.StepID), c.AuthorID, c.Body, T(c.CreatedAt))
	if err != nil {
		return 0, fmt.Errorf("insert comment: %w", err)
	}
	return res.LastInsertId()
}

// RecentComments lists a task's last limit comments, oldest first.
func (r Reader) RecentComments(ctx context.Context, taskID int64, limit int) ([]Comment, error) {
	return list(ctx, r.q, "comments", func(sc scanner) (Comment, error) {
		var c Comment
		var at Time
		err := sc.Scan(&c.ID, &c.TaskID, &c.StepID, &c.AuthorID, &c.Body, &at)
		c.CreatedAt = at.Time
		return c, err
	}, `
		SELECT id, task_id, step_id, author_id, body, created_at FROM (
			SELECT id, task_id, COALESCE(step_id, 0) AS step_id, author_id, body, created_at
			FROM comments WHERE task_id = ? ORDER BY id DESC LIMIT ?
		) ORDER BY id`, taskID, limit)
}

// SetWaitOverdue records when an ask was reported past its due.
func (tx *Tx) SetWaitOverdue(ctx context.Context, id int64, at time.Time) error {
	return tx.exec(ctx, "set wait overdue", `UPDATE waits SET overdue_at = ? WHERE id = ?`, T(at), id)
}

// askDueFrom is the current asks on active tasks not yet reported past
// their due (the waits_ask_due index).
const askDueFrom = `FROM waits w JOIN steps s ON s.id = w.step_id JOIN tasks t ON t.id = s.task_id
	WHERE w.resolved_at IS NULL AND w.overdue_at IS NULL AND w.due IS NOT NULL AND t.state = 'active'`

// NextAskDue is the earliest due of a current ask not yet reported past it,
// on an active task, or nil when there is none.
func (r Reader) NextAskDue(ctx context.Context) (*time.Time, error) {
	var t NullTime
	if err := r.q.QueryRowContext(ctx, `SELECT MIN(w.due) `+askDueFrom).Scan(&t); err != nil {
		return nil, fmt.Errorf("read next ask due: %w", err)
	}
	return ptr(t), nil
}

// OverdueAskTasks lists the tasks with a current ask whose due is at or
// before now and has not been reported.
func (r Reader) OverdueAskTasks(ctx context.Context, now time.Time) ([]int64, error) {
	return list(ctx, r.q, "tasks", func(sc scanner) (int64, error) {
		var id int64
		return id, sc.Scan(&id)
	}, `SELECT DISTINCT s.task_id `+askDueFrom+` AND w.due <= ? ORDER BY s.task_id`, T(now))
}

// SetWaitUntil moves a current wait's until, as when the due of the wait
// step or timer it belongs to moves.
func (tx *Tx) SetWaitUntil(ctx context.Context, id int64, until time.Time) error {
	return tx.exec(ctx, "set wait until", `UPDATE waits SET until = ? WHERE id = ? AND resolved_at IS NULL`, T(until), id)
}
