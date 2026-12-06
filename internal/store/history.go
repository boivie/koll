package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// History is one row of the append-only history.
type History struct {
	BoardID int64
	TaskID  int64
	StepID  sql.Null[int64]
	ActorID sql.Null[int64] // not valid when the clock made the change
	At      time.Time
	Kind    string
	Reason  string
	Data    []byte // a JSON object
}

// InsertHistory appends h and answers its id.
func (tx *Tx) InsertHistory(ctx context.Context, h History) (int64, error) {
	data := h.Data
	if len(data) == 0 {
		data = []byte("{}")
	}
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO history (board_id, task_id, step_id, actor_id, at, kind, reason, data)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		h.BoardID, h.TaskID, h.StepID, h.ActorID, T(h.At), h.Kind, h.Reason, string(data))
	if err != nil {
		return 0, fmt.Errorf("insert history: %w", err)
	}
	return res.LastInsertId()
}

// HistoryForTask lists a task's history, oldest first.
func (s *Store) HistoryForTask(ctx context.Context, taskID int64) ([]HistoryRow, error) {
	rows, err := s.read.QueryContext(ctx, `
		SELECT id, board_id, task_id, step_id, actor_id, at, kind, reason, data
		FROM history WHERE task_id = ? ORDER BY id`, taskID)
	if err != nil {
		return nil, fmt.Errorf("list history: %w", err)
	}
	defer rows.Close() //nolint:errcheck
	var out []HistoryRow
	for rows.Next() {
		var r HistoryRow
		var at Time
		var data string
		if err := rows.Scan(&r.ID, &r.BoardID, &r.TaskID, &r.StepID, &r.ActorID, &at, &r.Kind, &r.Reason, &data); err != nil {
			return nil, fmt.Errorf("list history: %w", err)
		}
		r.At, r.Data = at.Time, []byte(data)
		out = append(out, r)
	}
	return out, rows.Err()
}

// HistoryRow is a stored history entry.
type HistoryRow struct {
	ID int64
	History
}
