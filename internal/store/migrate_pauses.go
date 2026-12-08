package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// pausesBecomeSteps is migration 4. Up to schema 3 a work step was paused in
// place on the outside world or the clock (a 'wait' row on the step itself);
// from 4 such waits are steps of their own, in front of the step. Each
// current 'wait' on a step becomes:
//
//   - with an until and nothing it waits on (a step put off, or an agent's
//     "check back in an hour"): a timer, due at the old until;
//   - otherwise: a wait step titled with what it waited on, owned by the
//     step's owner, with its next look at the old until and its due there
//     too, or a week from now without one.
//
// The new step goes just before the step in its section, waiting since the
// old wait began; the step comes after it and is open again, ready once the
// new step is finished. Asks stay as they are. Each change is in history,
// by nobody, as the clock's changes are.
//
// Like every migration it is self-contained: it reads and writes the tables
// as they are at schema 3 and calls nothing else in the package.
func pausesBecomeSteps(ctx context.Context, tx *sql.Tx, now time.Time) error {
	type pause struct {
		waitID, stepID, taskID, boardID, sectionID int64
		position, version                          int
		waitingOn, note, slug, title, ownerKind    string
		ownerID                                    sql.NullInt64
		until                                      sql.NullString
		createdBy                                  int64
		createdAt                                  string
		boardSlug, taskSlug, taskTitle, secSlug    string
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT w.id, w.step_id, s.task_id, t.board_id, s.section_id, s.version,
			w.waiting_on, w.prompt, s.slug, s.title, COALESCE(s.owner_kind, ''), s.owner_member_id,
			w.until, w.created_by, w.created_at, b.slug, t.slug, t.title, x.slug
		FROM waits w
		JOIN steps s ON s.id = w.step_id
		JOIN tasks t ON t.id = s.task_id
		JOIN boards b ON b.id = t.board_id
		JOIN sections x ON x.id = s.section_id
		WHERE w.flavor = 'wait' AND w.resolved_at IS NULL
		ORDER BY w.id`)
	if err != nil {
		return err
	}
	var pauses []pause
	for rows.Next() {
		var p pause
		if err := rows.Scan(&p.waitID, &p.stepID, &p.taskID, &p.boardID, &p.sectionID, &p.version,
			&p.waitingOn, &p.note, &p.slug, &p.title, &p.ownerKind, &p.ownerID,
			&p.until, &p.createdBy, &p.createdAt, &p.boardSlug, &p.taskSlug, &p.taskTitle, &p.secSlug); err != nil {
			rows.Close() //nolint:errcheck,gosec
			return err
		}
		pauses = append(pauses, p)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}

	at := now.UTC().Format(TimeLayout)
	for _, p := range pauses {
		taskPath := p.boardSlug + "/" + p.taskSlug
		owner := p.ownerKind
		if p.ownerKind == "member" {
			if err := tx.QueryRowContext(ctx, `SELECT handle FROM members WHERE id = ?`, p.ownerID.Int64).Scan(&owner); err != nil {
				return fmt.Errorf("the owner of step %s: %w", p.slug, err)
			}
		}

		kind, title, base := "wait", p.waitingOn, p.slug+"-wait"
		var due string
		var ownerKind any
		var ownerID any
		if p.until.Valid && p.waitingOn == "" {
			kind, base = "timer", p.slug+"-timer"
			until, err := time.Parse(TimeLayout, p.until.String)
			if err != nil {
				return fmt.Errorf("the until of wait %d: %w", p.waitID, err)
			}
			title = "Until " + until.UTC().Format("2006-01-02 15:04") + " UTC"
			due = p.until.String
		} else {
			ownerKind, ownerID = nullIfEmpty(p.ownerKind), p.ownerID
			if p.until.Valid {
				due = p.until.String
			} else {
				due = now.UTC().Add(7 * 24 * time.Hour).Format(TimeLayout)
			}
		}
		newOwner := owner
		if kind == "timer" {
			newOwner = ""
		}
		sl, err := freeSlug(ctx, tx, p.taskID, base)
		if err != nil {
			return err
		}

		// Earlier pauses in the section have moved the step down.
		if err := tx.QueryRowContext(ctx, `SELECT position FROM steps WHERE id = ?`, p.stepID).Scan(&p.position); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE steps SET position = position + 1 WHERE section_id = ? AND position >= ?`,
			p.sectionID, p.position); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO steps (task_id, slug, section_id, position, title, description, state, owner_kind,
				owner_member_id, due, version, created_by, created_at, updated_at, kind, started_at)
			VALUES (?, ?, ?, ?, ?, ?, 'waiting', ?, ?, ?, 1, ?, ?, ?, ?, ?)`,
			p.taskID, sl, p.sectionID, p.position, title, p.note, ownerKind, ownerID, due,
			p.createdBy, at, at, kind, p.createdAt)
		if err != nil {
			return fmt.Errorf("add a %s before step %s: %w", kind, p.slug, err)
		}
		newID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE waits SET resolved_at = ? WHERE id = ?`, at, p.waitID); err != nil {
			return err
		}
		waitingOn := ""
		if kind == "wait" {
			waitingOn = title
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO waits (step_id, flavor, waiting_on, until, created_by, created_at)
			VALUES (?, 'wait', ?, ?, ?, ?)`, newID, waitingOn, due, p.createdBy, p.createdAt); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE steps SET state = 'open', version = version + 1, updated_at = ? WHERE id = ?`, at, p.stepID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO step_after (step_id, after_step_id) VALUES (?, ?)`, p.stepID, newID); err != nil {
			return err
		}

		var after []string
		arows, err := tx.QueryContext(ctx, `
			SELECT s.slug FROM step_after a JOIN steps s ON s.id = a.after_step_id
			WHERE a.step_id = ? ORDER BY s.id`, p.stepID)
		if err != nil {
			return err
		}
		for arows.Next() {
			var a string
			if err := arows.Scan(&a); err != nil {
				arows.Close() //nolint:errcheck,gosec
				return err
			}
			after = append(after, taskPath+"/"+a)
		}
		if err := arows.Close(); err != nil {
			return err
		}

		common := func(m map[string]any) map[string]any {
			m["board"], m["task"], m["task_title"] = p.boardSlug, taskPath, p.taskTitle
			return m
		}
		const reason = "waits are steps of their own now: the pause on the step after this one became this step"
		if err := migrationHistory(ctx, tx, p.boardID, p.taskID, newID, at, "step.added", reason, common(map[string]any{
			"step": taskPath + "/" + sl, "step_title": title, "section": taskPath + "/" + p.secSlug,
			"owner": newOwner, "after": []string{}, "due": due, "kind": kind, "within": nil, "every": nil,
			"human_owned_by_agent": false,
		})); err != nil {
			return err
		}
		if err := migrationHistory(ctx, tx, p.boardID, p.taskID, p.stepID, at, "step.edited", reason, common(map[string]any{
			"step": taskPath + "/" + p.slug, "step_title": p.title, "owner": owner,
			"owner_before": owner, "changed": []string{"after"}, "after": after,
			"state_before": "waiting", "wait_id": p.waitID, "human_owned_by_agent": false, "human_owners": []string{},
		})); err != nil {
			return err
		}
	}
	return nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// freeSlug answers base, or base-2, base-3 …, whichever no section or step
// of the task has, cut to the 48 characters a slug may have.
func freeSlug(ctx context.Context, tx *sql.Tx, taskID int64, base string) (string, error) {
	const maxLen = 48
	for i := 1; ; i++ {
		suffix := ""
		if i > 1 {
			suffix = fmt.Sprintf("-%d", i)
		}
		b := base
		if len(b)+len(suffix) > maxLen {
			b = strings.TrimRight(b[:maxLen-len(suffix)], "-")
		}
		sl := b + suffix
		var n int
		if err := tx.QueryRowContext(ctx, `
			SELECT (SELECT COUNT(*) FROM sections WHERE task_id = ?1 AND slug = ?2)
			     + (SELECT COUNT(*) FROM steps WHERE task_id = ?1 AND slug = ?2)`, taskID, sl).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return sl, nil
		}
	}
}

// migrationHistory writes a history entry by nobody.
func migrationHistory(ctx context.Context, tx *sql.Tx, boardID, taskID, stepID int64, at, kind, reason string, data map[string]any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO history (board_id, task_id, step_id, actor_id, at, kind, reason, data)
		VALUES (?, ?, ?, NULL, ?, ?, ?, ?)`, boardID, taskID, stepID, at, kind, reason, string(b))
	return err
}
