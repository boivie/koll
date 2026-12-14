package store

import (
	"context"
	"fmt"
	"time"
)

// TaskSession is a row of task_sessions.
type TaskSession struct {
	ID           int64
	MemberID     int64
	MemberHandle string
	TaskID       int64
	TokenID      int64 // 0 when it was not started with an API token
	Label        string
	CreatedAt    time.Time
	LastSeenAt   time.Time
	EndedAt      *time.Time
	EndedReason  string // "" while it is live
	EndedBy      int64  // who ended it, when a member did
	ReplacedBy   int64  // the session that took it over or was switched to
	URL          string // the agent's own session, such as a Claude Code session's link; "" for none
}

const taskSessionCols = `x.id, x.member_id, m.handle, x.task_id, COALESCE(x.token_id, 0), x.label, x.created_at,
	x.last_seen_at, x.ended_at, COALESCE(x.ended_reason, ''), COALESCE(x.ended_by, 0), COALESCE(x.replaced_by, 0), x.url`

const taskSessionFrom = ` FROM task_sessions x JOIN members m ON m.id = x.member_id`

func scanTaskSession(sc scanner) (TaskSession, error) {
	var s TaskSession
	var created, seen Time
	var ended NullTime
	err := sc.Scan(&s.ID, &s.MemberID, &s.MemberHandle, &s.TaskID, &s.TokenID, &s.Label, &created,
		&seen, &ended, &s.EndedReason, &s.EndedBy, &s.ReplacedBy, &s.URL)
	s.CreatedAt, s.LastSeenAt, s.EndedAt = created.Time, seen.Time, ptr(ended)
	return s, err
}

// TaskSessionByID reads one task session, live or ended.
func (r Reader) TaskSessionByID(ctx context.Context, id int64) (TaskSession, error) {
	s, err := scanTaskSession(r.q.QueryRowContext(ctx, `SELECT `+taskSessionCols+taskSessionFrom+` WHERE x.id = ?`, id))
	return s, one("task session", err)
}

// LiveTaskSession reads a member's live session on a task; ErrNotFound when
// there is none.
func (r Reader) LiveTaskSession(ctx context.Context, memberID, taskID int64) (TaskSession, error) {
	s, err := scanTaskSession(r.q.QueryRowContext(ctx, `SELECT `+taskSessionCols+taskSessionFrom+`
		WHERE x.member_id = ? AND x.task_id = ? AND x.ended_at IS NULL`, memberID, taskID))
	return s, one("task session", err)
}

// LiveTaskSessions lists a task's live sessions, oldest first.
func (r Reader) LiveTaskSessions(ctx context.Context, taskID int64) ([]TaskSession, error) {
	return list(ctx, r.q, "task sessions", scanTaskSession, `SELECT `+taskSessionCols+taskSessionFrom+`
		WHERE x.task_id = ? AND x.ended_at IS NULL ORDER BY x.id`, taskID)
}

// LiveBoardTaskSessions lists the live sessions on a board's tasks, oldest
// first.
func (r Reader) LiveBoardTaskSessions(ctx context.Context, boardID int64) ([]TaskSession, error) {
	return list(ctx, r.q, "task sessions", scanTaskSession, `SELECT `+taskSessionCols+taskSessionFrom+`
		JOIN tasks t ON t.id = x.task_id
		WHERE t.board_id = ? AND x.ended_at IS NULL ORDER BY x.id`, boardID)
}

// LiveMemberSessions lists a member's live sessions, oldest first.
func (r Reader) LiveMemberSessions(ctx context.Context, memberID int64) ([]TaskSession, error) {
	return list(ctx, r.q, "task sessions", scanTaskSession, `SELECT `+taskSessionCols+taskSessionFrom+`
		WHERE x.member_id = ? AND x.ended_at IS NULL ORDER BY x.id`, memberID)
}

// LiveTokenSessions lists the live sessions a token started.
func (r Reader) LiveTokenSessions(ctx context.Context, tokenID int64) ([]TaskSession, error) {
	return list(ctx, r.q, "task sessions", scanTaskSession, `SELECT `+taskSessionCols+taskSessionFrom+`
		WHERE x.token_id = ? AND x.ended_at IS NULL ORDER BY x.id`, tokenID)
}

// SessionRunningSteps lists the running steps claimed under a session.
func (r Reader) SessionRunningSteps(ctx context.Context, sessionID int64) ([]Step, error) {
	return list(ctx, r.q, "steps", scanStep, `SELECT `+stepCols+` FROM steps s
		WHERE s.session_id = ? AND s.state = 'running' ORDER BY s.id`, sessionID)
}

// InsertTaskSession adds a live session and answers its id.
func (tx *Tx) InsertTaskSession(ctx context.Context, s TaskSession) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO task_sessions (member_id, task_id, token_id, label, created_at, last_seen_at, url)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		s.MemberID, s.TaskID, nullInt(s.TokenID), s.Label, T(s.CreatedAt), T(s.LastSeenAt), s.URL)
	if err != nil {
		return 0, fmt.Errorf("insert task session: %w", err)
	}
	return res.LastInsertId()
}

// EndTaskSession ends a live session; one already ended keeps how it
// ended.
func (tx *Tx) EndTaskSession(ctx context.Context, id int64, at time.Time, reason string, by, replacedBy int64) error {
	return tx.exec(ctx, "end task session", `
		UPDATE task_sessions SET ended_at = ?, ended_reason = ?, ended_by = ?, replaced_by = ?
		WHERE id = ? AND ended_at IS NULL`, T(at), reason, nullInt(by), nullInt(replacedBy), id)
}

// SetReplacedBy names the session that replaced an ended one: the newer
// session is written after the older one ends, since only one may be live.
func (tx *Tx) SetReplacedBy(ctx context.Context, id, replacedBy int64) error {
	return tx.exec(ctx, "replace task session", `UPDATE task_sessions SET replaced_by = ? WHERE id = ?`, replacedBy, id)
}

// TouchTaskSession sets last_seen_at.
func (tx *Tx) TouchTaskSession(ctx context.Context, id int64, at time.Time) error {
	return tx.exec(ctx, "touch task session", `UPDATE task_sessions SET last_seen_at = ? WHERE id = ?`, T(at), id)
}
