package store

import (
	"context"
	"fmt"
	"time"
)

// Attention is a row of attention.
type Attention struct {
	ID              int64
	TaskID          int64
	MemberID        int64
	StepID          int64 // 0 when the item is about the task as a whole
	ReasonKind      string
	ReasonText      string
	SourceHistoryID int64
	CreatedAt       time.Time
	ClearedAt       *time.Time
	ClearedBy       int64 // 0 when reconcile cleared it, or while it is open
}

const attentionCols = `id, task_id, member_id, COALESCE(step_id, 0), reason_kind, reason_text, source_history_id,
	created_at, cleared_at, COALESCE(cleared_by, 0)`

func scanAttention(sc scanner) (Attention, error) {
	var a Attention
	var created Time
	var cleared NullTime
	err := sc.Scan(&a.ID, &a.TaskID, &a.MemberID, &a.StepID, &a.ReasonKind, &a.ReasonText, &a.SourceHistoryID,
		&created, &cleared, &a.ClearedBy)
	a.CreatedAt, a.ClearedAt = created.Time, ptr(cleared)
	return a, err
}

// OpenAttention lists a task's open Attention items, oldest first.
func (r Reader) OpenAttention(ctx context.Context, taskID int64) ([]Attention, error) {
	return list(ctx, r.q, "attention", scanAttention, `
		SELECT `+attentionCols+` FROM attention WHERE task_id = ? AND cleared_at IS NULL ORDER BY id`, taskID)
}

// InsertAttention opens an Attention item and answers its id.
func (tx *Tx) InsertAttention(ctx context.Context, a Attention) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO attention (task_id, member_id, step_id, reason_kind, reason_text, source_history_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		a.TaskID, a.MemberID, nullInt(a.StepID), a.ReasonKind, a.ReasonText, a.SourceHistoryID, T(a.CreatedAt))
	if err != nil {
		return 0, fmt.Errorf("insert attention: %w", err)
	}
	return res.LastInsertId()
}

// ClearAttention closes an open Attention item. by is 0 when reconcile
// clears it.
func (tx *Tx) ClearAttention(ctx context.Context, id int64, at time.Time, by int64) error {
	return tx.exec(ctx, "clear attention", `UPDATE attention SET cleared_at = ?, cleared_by = ? WHERE id = ? AND cleared_at IS NULL`,
		T(at), nullInt(by), id)
}

// MoveAttention hands an open Attention item to another member.
func (tx *Tx) MoveAttention(ctx context.Context, id, memberID int64) error {
	return tx.exec(ctx, "move attention", `UPDATE attention SET member_id = ? WHERE id = ?`, memberID, id)
}

// OpenAttentionOf lists a member's open Attention items on a task, oldest
// first.
func (r Reader) OpenAttentionOf(ctx context.Context, taskID, memberID int64) ([]Attention, error) {
	return list(ctx, r.q, "attention", scanAttention, `
		SELECT `+attentionCols+` FROM attention WHERE task_id = ? AND member_id = ? AND cleared_at IS NULL ORDER BY id`,
		taskID, memberID)
}
