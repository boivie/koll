package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Task is a row of tasks.
type Task struct {
	ID          int64
	BoardID     int64
	Slug        string
	Title       string
	Description string
	Summary     string
	State       string
	StateReason string
	DriverID    int64
	Due         *time.Time
	Unattended  bool
	Version     int
	CreatedBy   int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Decision is a row of decisions.
type Decision struct {
	TaskID    int64
	Key       string
	Value     string
	UpdatedBy int64
	UpdatedAt time.Time
}

// Section is a row of sections.
type Section struct {
	ID       int64
	TaskID   int64
	Slug     string
	Title    string
	Position int
}

// Step is a row of steps.
type Step struct {
	ID            int64
	TaskID        int64
	Slug          string
	SectionID     int64
	Position      int
	Title         string
	Description   string
	State         string
	OwnerKind     string // "member", "human", "agent", or "" for unassigned
	OwnerMemberID int64  // set when OwnerKind is "member"
	Due           *time.Time
	ClaimedBy     int64 // 0 when unclaimed
	ClaimedAt     *time.Time
	FinishedBy    int64 // who completed or dropped it; 0 while it is not finished
	FinishedAt    *time.Time
	DropReason    string
	Ready         bool
	Kind          string     // "work", "wait" or "timer"
	StartedAt     *time.Time // when its first turn came; nil until then
	Within        string     // a wait step's due, or a timer's for, counted from its turn: 3d
	Every         string     // how often a wait step's owner looks: 2d
	TimeZone      string     // the zone Within and Every are read in
	// OverdueAt is when a wait step was reported past its current due. It
	// is written only by SetStepOverdue, never by UpdateStep.
	OverdueAt *time.Time
	// SessionID is the task session a running step was claimed under; 0
	// for none. UpdateStep clears it with the claim.
	SessionID int64
	// Rework is the step's prepared rework as JSON, "" when it has none.
	Rework string
	// Params are the step's params as JSON, "" when it has none.
	Params string
	// GroupID is the group the step is in, 0 for none. It is set when the
	// step is made and never changes, so UpdateStep leaves it.
	GroupID   int64
	Version   int
	CreatedBy int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// After is one row of step_after: Step comes after After.
type After struct {
	StepID  int64
	AfterID int64
}

// Field is a row of step_fields.
type Field struct {
	StepID   int64
	Key      string
	Label    string
	Required bool
	Position int
	Value    *string // nil until filled
	FilledBy int64   // 0 until filled
	FilledAt *time.Time
}

func nullInt(id int64) sql.Null[int64] {
	return sql.Null[int64]{V: id, Valid: id != 0}
}

// Tasks

const taskCols = `t.id, t.board_id, t.slug, t.title, t.description, t.summary, t.state, t.state_reason,
	t.driver_id, t.due, t.unattended, t.version, t.created_by, t.created_at, t.updated_at`

func scanTask(sc scanner) (Task, error) {
	var t Task
	var due NullTime
	var created, updated Time
	err := sc.Scan(&t.ID, &t.BoardID, &t.Slug, &t.Title, &t.Description, &t.Summary, &t.State, &t.StateReason,
		&t.DriverID, &due, &t.Unattended, &t.Version, &t.CreatedBy, &created, &updated)
	t.Due, t.CreatedAt, t.UpdatedAt = ptr(due), created.Time, updated.Time
	return t, err
}

// TaskByID reads one task.
func (r Reader) TaskByID(ctx context.Context, id int64) (Task, error) {
	t, err := scanTask(r.q.QueryRowContext(ctx, `SELECT `+taskCols+` FROM tasks t WHERE t.id = ?`, id))
	return t, one("task", err)
}

// TaskBySlug reads the task with this slug on a board.
func (r Reader) TaskBySlug(ctx context.Context, boardID int64, slug string) (Task, error) {
	t, err := scanTask(r.q.QueryRowContext(ctx, `SELECT `+taskCols+` FROM tasks t WHERE t.board_id = ? AND t.slug = ?`, boardID, slug))
	return t, one("task", err)
}

// TaskSlugTaken reports whether a task on the board has this slug, whatever
// its state.
func (r Reader) TaskSlugTaken(ctx context.Context, boardID int64, slug string) (bool, error) {
	var n int
	err := r.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks WHERE board_id = ? AND slug = ?`, boardID, slug).Scan(&n)
	return n > 0, one("task", err)
}

// TasksWithSlugFor lists the tasks with this slug on the boards the member is
// on, by board slug.
func (r Reader) TasksWithSlugFor(ctx context.Context, memberID int64, slug string) ([]Task, error) {
	return list(ctx, r.q, "tasks", scanTask, `
		SELECT `+taskCols+`
		FROM tasks t
		JOIN board_members bm ON bm.board_id = t.board_id AND bm.member_id = ?
		JOIN boards b ON b.id = t.board_id
		WHERE t.slug = ? ORDER BY b.slug`, memberID, slug)
}

// InsertTask adds t and answers its id.
func (tx *Tx) InsertTask(ctx context.Context, t Task) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO tasks (board_id, slug, title, description, summary, state, state_reason, driver_id,
			due, version, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.BoardID, t.Slug, t.Title, t.Description, t.Summary, t.State, t.StateReason, t.DriverID,
		null(t.Due), t.Version, t.CreatedBy, T(t.CreatedAt), T(t.UpdatedAt))
	if err != nil {
		return 0, fmt.Errorf("insert task: %w", err)
	}
	return res.LastInsertId()
}

// UpdateTask writes t's mutable columns. It does not touch unattended, which
// only reconcile writes.
func (tx *Tx) UpdateTask(ctx context.Context, t Task) error {
	return tx.exec(ctx, "update task", `
		UPDATE tasks SET title = ?, description = ?, summary = ?, state = ?, state_reason = ?, driver_id = ?,
			due = ?, version = ?, updated_at = ?
		WHERE id = ?`,
		t.Title, t.Description, t.Summary, t.State, t.StateReason, t.DriverID, null(t.Due), t.Version,
		T(t.UpdatedAt), t.ID)
}

// SetTaskUnattended records whether a task is unattended.
func (tx *Tx) SetTaskUnattended(ctx context.Context, id int64, unattended bool) error {
	return tx.exec(ctx, "set task unattended", `UPDATE tasks SET unattended = ? WHERE id = ?`, unattended, id)
}

// TouchTask records that the task or its plan changed.
func (tx *Tx) TouchTask(ctx context.Context, id int64, at time.Time) error {
	return tx.exec(ctx, "touch task", `UPDATE tasks SET updated_at = ? WHERE id = ?`, T(at), id)
}

// Decisions

func scanDecision(sc scanner) (Decision, error) {
	var d Decision
	var at Time
	err := sc.Scan(&d.TaskID, &d.Key, &d.Value, &d.UpdatedBy, &at)
	d.UpdatedAt = at.Time
	return d, err
}

// Decisions lists a task's Decisions by key.
func (r Reader) Decisions(ctx context.Context, taskID int64) ([]Decision, error) {
	return list(ctx, r.q, "decisions", scanDecision, `
		SELECT task_id, key, value, updated_by, updated_at FROM decisions WHERE task_id = ? ORDER BY key`, taskID)
}

// Decision reads one Decision.
func (r Reader) Decision(ctx context.Context, taskID int64, key string) (Decision, error) {
	d, err := scanDecision(r.q.QueryRowContext(ctx, `
		SELECT task_id, key, value, updated_by, updated_at FROM decisions WHERE task_id = ? AND key = ?`, taskID, key))
	return d, one("decision", err)
}

// PutDecision sets a Decision, adding it if it is new.
func (tx *Tx) PutDecision(ctx context.Context, d Decision) error {
	return tx.exec(ctx, "put decision", `
		INSERT INTO decisions (task_id, key, value, updated_by, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (task_id, key) DO UPDATE SET value = excluded.value, updated_by = excluded.updated_by,
			updated_at = excluded.updated_at`,
		d.TaskID, d.Key, d.Value, d.UpdatedBy, T(d.UpdatedAt))
}

// DeleteDecision removes a Decision.
func (tx *Tx) DeleteDecision(ctx context.Context, taskID int64, key string) error {
	return tx.exec(ctx, "delete decision", `DELETE FROM decisions WHERE task_id = ? AND key = ?`, taskID, key)
}

// Sections

func scanSection(sc scanner) (Section, error) {
	var s Section
	err := sc.Scan(&s.ID, &s.TaskID, &s.Slug, &s.Title, &s.Position)
	return s, err
}

// Sections lists a task's sections in order.
func (r Reader) Sections(ctx context.Context, taskID int64) ([]Section, error) {
	return list(ctx, r.q, "sections", scanSection, `
		SELECT id, task_id, slug, title, position FROM sections WHERE task_id = ? ORDER BY position, id`, taskID)
}

// InsertSection adds s and answers its id.
func (tx *Tx) InsertSection(ctx context.Context, s Section) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `INSERT INTO sections (task_id, slug, title, position) VALUES (?, ?, ?, ?)`,
		s.TaskID, s.Slug, s.Title, s.Position)
	if err != nil {
		return 0, fmt.Errorf("insert section: %w", err)
	}
	return res.LastInsertId()
}

// UpdateSection writes a section's title and position.
func (tx *Tx) UpdateSection(ctx context.Context, s Section) error {
	return tx.exec(ctx, "update section", `UPDATE sections SET title = ?, position = ? WHERE id = ?`, s.Title, s.Position, s.ID)
}

// DeleteSection removes an empty section.
func (tx *Tx) DeleteSection(ctx context.Context, id int64) error {
	return tx.exec(ctx, "delete section", `DELETE FROM sections WHERE id = ?`, id)
}

// NameTaken reports whether a section, a group or a step of the task has
// this slug: the three share one namespace.
func (r Reader) NameTaken(ctx context.Context, taskID int64, slug string) (bool, error) {
	var n int
	err := r.q.QueryRowContext(ctx, `
		SELECT (SELECT COUNT(*) FROM sections WHERE task_id = ?1 AND slug = ?2)
		     + (SELECT COUNT(*) FROM step_groups WHERE task_id = ?1 AND slug = ?2)
		     + (SELECT COUNT(*) FROM steps WHERE task_id = ?1 AND slug = ?2)`, taskID, slug).Scan(&n)
	return n > 0, one("slug", err)
}

// Groups

// Group is a run of a section's steps that lands as one. It is not a step:
// its steps say where it sits and where it stands.
type Group struct {
	ID          int64
	TaskID      int64
	Slug        string
	Title       string
	Description string
	Version     int
	CreatedBy   int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func scanGroup(sc scanner) (Group, error) {
	var g Group
	var created, updated Time
	err := sc.Scan(&g.ID, &g.TaskID, &g.Slug, &g.Title, &g.Description, &g.Version, &g.CreatedBy, &created, &updated)
	g.CreatedAt, g.UpdatedAt = created.Time, updated.Time
	return g, err
}

// Groups lists a task's groups, in the order they were made.
func (r Reader) Groups(ctx context.Context, taskID int64) ([]Group, error) {
	return list(ctx, r.q, "groups", scanGroup, `
		SELECT id, task_id, slug, title, description, version, created_by, created_at, updated_at
		FROM step_groups WHERE task_id = ? ORDER BY id`, taskID)
}

// InsertGroup adds g and answers its id.
func (tx *Tx) InsertGroup(ctx context.Context, g Group) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO step_groups (task_id, slug, title, description, version, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		g.TaskID, g.Slug, g.Title, g.Description, g.Version, g.CreatedBy, T(g.CreatedAt), T(g.UpdatedAt))
	if err != nil {
		return 0, fmt.Errorf("insert group: %w", err)
	}
	return res.LastInsertId()
}

// UpdateGroup writes a group's title, description, version and updated_at.
func (tx *Tx) UpdateGroup(ctx context.Context, g Group) error {
	return tx.exec(ctx, "update group", `UPDATE step_groups SET title = ?, description = ?, version = ?, updated_at = ? WHERE id = ?`,
		g.Title, g.Description, g.Version, T(g.UpdatedAt), g.ID)
}

// SetStepGroup puts a step in a group: wrapping a run of steps in a new
// group is the one change of a step's group after it is made.
func (tx *Tx) SetStepGroup(ctx context.Context, stepID, groupID int64) error {
	return tx.exec(ctx, "set step group", `UPDATE steps SET group_id = ? WHERE id = ?`, nullInt(groupID), stepID)
}

// Steps

const stepCols = `s.id, s.task_id, s.slug, s.section_id, s.position, s.title, s.description, s.state,
	COALESCE(s.owner_kind, ''), COALESCE(s.owner_member_id, 0), s.due, COALESCE(s.claimed_by, 0), s.claimed_at,
	COALESCE(s.finished_by, 0), s.finished_at, s.drop_reason, s.ready, s.version, s.created_by, s.created_at, s.updated_at,
	s.kind, s.started_at, COALESCE(s.within, ''), COALESCE(s.every, ''), COALESCE(s.time_zone, ''), s.overdue_at, COALESCE(s.session_id, 0),
	COALESCE(s.rework, ''), COALESCE(s.params, ''), COALESCE(s.group_id, 0)`

func scanStep(sc scanner) (Step, error) {
	var s Step
	var due, claimed, finished, started, overdue NullTime
	var created, updated Time
	err := sc.Scan(&s.ID, &s.TaskID, &s.Slug, &s.SectionID, &s.Position, &s.Title, &s.Description, &s.State,
		&s.OwnerKind, &s.OwnerMemberID, &due, &s.ClaimedBy, &claimed, &s.FinishedBy, &finished, &s.DropReason, &s.Ready, &s.Version,
		&s.CreatedBy, &created, &updated, &s.Kind, &started, &s.Within, &s.Every, &s.TimeZone, &overdue, &s.SessionID, &s.Rework, &s.Params, &s.GroupID)
	s.Due, s.ClaimedAt, s.FinishedAt, s.StartedAt, s.OverdueAt = ptr(due), ptr(claimed), ptr(finished), ptr(started), ptr(overdue)
	s.CreatedAt, s.UpdatedAt = created.Time, updated.Time
	return s, err
}

// Steps lists a task's steps in plan order: by section, then position.
func (r Reader) Steps(ctx context.Context, taskID int64) ([]Step, error) {
	return list(ctx, r.q, "steps", scanStep, `
		SELECT `+stepCols+` FROM steps s JOIN sections x ON x.id = s.section_id
		WHERE s.task_id = ? ORDER BY x.position, x.id, s.position, s.id`, taskID)
}

// StepBySlug reads the step with this slug in a task.
func (r Reader) StepBySlug(ctx context.Context, taskID int64, slug string) (Step, error) {
	s, err := scanStep(r.q.QueryRowContext(ctx, `SELECT `+stepCols+` FROM steps s WHERE s.task_id = ? AND s.slug = ?`, taskID, slug))
	return s, one("step", err)
}

// StepByID reads one step.
func (r Reader) StepByID(ctx context.Context, id int64) (Step, error) {
	s, err := scanStep(r.q.QueryRowContext(ctx, `SELECT `+stepCols+` FROM steps s WHERE s.id = ?`, id))
	return s, one("step", err)
}

// InsertStep adds s and answers its id.
func (tx *Tx) InsertStep(ctx context.Context, s Step) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO steps (task_id, slug, section_id, position, title, description, state, owner_kind,
			owner_member_id, due, version, created_by, created_at, updated_at, kind, started_at, within, every, time_zone, rework, params, group_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.TaskID, s.Slug, s.SectionID, s.Position, s.Title, s.Description, s.State, nullString(s.OwnerKind),
		nullInt(s.OwnerMemberID), null(s.Due), s.Version, s.CreatedBy, T(s.CreatedAt), T(s.UpdatedAt),
		kindOrWork(s.Kind), null(s.StartedAt), nullString(s.Within), nullString(s.Every), nullString(s.TimeZone), nullString(s.Rework), nullString(s.Params), nullInt(s.GroupID))
	if err != nil {
		return 0, fmt.Errorf("insert step: %w", err)
	}
	return res.LastInsertId()
}

// UpdateStep writes s's mutable columns. It does not touch ready, which only
// reconcile writes.
func (tx *Tx) UpdateStep(ctx context.Context, s Step) error {
	if s.ClaimedBy == 0 {
		s.SessionID = 0
	}
	return tx.exec(ctx, "update step", `
		UPDATE steps SET section_id = ?, position = ?, title = ?, description = ?, state = ?, owner_kind = ?,
			owner_member_id = ?, due = ?, claimed_by = ?, claimed_at = ?, finished_by = ?, finished_at = ?,
			drop_reason = ?, version = ?, updated_at = ?, kind = ?, started_at = ?, within = ?, every = ?, time_zone = ?, session_id = ?, rework = ?, params = ?
		WHERE id = ?`,
		s.SectionID, s.Position, s.Title, s.Description, s.State, nullString(s.OwnerKind),
		nullInt(s.OwnerMemberID), null(s.Due), nullInt(s.ClaimedBy), null(s.ClaimedAt), nullInt(s.FinishedBy), null(s.FinishedAt), s.DropReason, s.Version,
		T(s.UpdatedAt), kindOrWork(s.Kind), null(s.StartedAt), nullString(s.Within), nullString(s.Every), nullString(s.TimeZone), nullInt(s.SessionID), nullString(s.Rework), nullString(s.Params), s.ID)
}

// kindOrWork is a step's kind as stored: a step written without one is work.
func kindOrWork(k string) string {
	if k == "" {
		return "work"
	}
	return k
}

// SetStepOverdue records when a wait step was reported past its due, or
// clears it (nil) so its next due is reported.
func (tx *Tx) SetStepOverdue(ctx context.Context, id int64, at *time.Time) error {
	return tx.exec(ctx, "set step overdue", `UPDATE steps SET overdue_at = ? WHERE id = ?`, null(at), id)
}

// waitDueFrom is the started, unfinished wait steps of active tasks not yet
// reported past their due (the steps_wait_due index).
const waitDueFrom = `FROM steps s JOIN tasks t ON t.id = s.task_id
	WHERE s.kind = 'wait' AND s.overdue_at IS NULL AND s.started_at IS NOT NULL AND s.state IN ('open', 'waiting')
	  AND s.due IS NOT NULL AND t.state = 'active'`

// NextWaitDue is the earliest due of a wait step not yet reported past it,
// on an active task, or nil when there is none.
func (r Reader) NextWaitDue(ctx context.Context) (*time.Time, error) {
	var t NullTime
	if err := r.q.QueryRowContext(ctx, `SELECT MIN(s.due) `+waitDueFrom).Scan(&t); err != nil {
		return nil, fmt.Errorf("read next wait due: %w", err)
	}
	return ptr(t), nil
}

// OverdueWaitTasks lists the tasks with a wait step whose due is at or
// before now and has not been reported.
func (r Reader) OverdueWaitTasks(ctx context.Context, now time.Time) ([]int64, error) {
	return list(ctx, r.q, "tasks", func(sc scanner) (int64, error) {
		var id int64
		return id, sc.Scan(&id)
	}, `SELECT DISTINCT s.task_id `+waitDueFrom+` AND s.due <= ? ORDER BY s.task_id`, T(now))
}

// SetStepReady records a step's readiness.
func (tx *Tx) SetStepReady(ctx context.Context, id int64, ready bool) error {
	return tx.exec(ctx, "set step ready", `UPDATE steps SET ready = ? WHERE id = ?`, ready, id)
}

// ClaimStep moves an open step to running, held by memberID under the task
// session sessionID (0 for none), in one conditional update, and reports
// whether it did. False means the step was no longer open: someone else got
// there first.
func (tx *Tx) ClaimStep(ctx context.Context, id, memberID, sessionID int64, at time.Time) (bool, error) {
	res, err := tx.tx.ExecContext(ctx, `
		UPDATE steps SET state = 'running', claimed_by = ?, claimed_at = ?, updated_at = ?, session_id = ?
		WHERE id = ? AND state = 'open'`, memberID, T(at), T(at), nullInt(sessionID), id)
	if err != nil {
		return false, fmt.Errorf("claim step: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("claim step: %w", err)
	}
	return n == 1, nil
}

// AfterLinks lists every after link between a task's steps.
func (r Reader) AfterLinks(ctx context.Context, taskID int64) ([]After, error) {
	return list(ctx, r.q, "after links", func(sc scanner) (After, error) {
		var a After
		err := sc.Scan(&a.StepID, &a.AfterID)
		return a, err
	}, `
		SELECT a.step_id, a.after_step_id FROM step_after a JOIN steps s ON s.id = a.step_id
		WHERE s.task_id = ? ORDER BY a.step_id, a.after_step_id`, taskID)
}

// SetAfter replaces the steps a step comes after.
func (tx *Tx) SetAfter(ctx context.Context, stepID int64, afterIDs []int64) error {
	if err := tx.exec(ctx, "clear after", `DELETE FROM step_after WHERE step_id = ?`, stepID); err != nil {
		return err
	}
	for _, id := range afterIDs {
		if err := tx.exec(ctx, "add after", `INSERT INTO step_after (step_id, after_step_id) VALUES (?, ?)`, stepID, id); err != nil {
			return err
		}
	}
	return nil
}

// Fields

func scanField(sc scanner) (Field, error) {
	var f Field
	var value sql.Null[string]
	var filled NullTime
	err := sc.Scan(&f.StepID, &f.Key, &f.Label, &f.Required, &f.Position, &value, &f.FilledBy, &filled)
	if value.Valid {
		v := value.V
		f.Value = &v
	}
	f.FilledAt = ptr(filled)
	return f, err
}

const fieldCols = `f.step_id, f.key, f.label, f.required, f.position, f.value, COALESCE(f.filled_by, 0), f.filled_at`

// Fields lists a step's fields in order.
func (r Reader) Fields(ctx context.Context, stepID int64) ([]Field, error) {
	return list(ctx, r.q, "fields", scanField, `
		SELECT `+fieldCols+` FROM step_fields f WHERE f.step_id = ? ORDER BY f.position`, stepID)
}

// TaskFields lists the fields of every step of a task, each step's in order.
func (r Reader) TaskFields(ctx context.Context, taskID int64) ([]Field, error) {
	return list(ctx, r.q, "fields", scanField, `
		SELECT `+fieldCols+` FROM step_fields f JOIN steps s ON s.id = f.step_id
		WHERE s.task_id = ? ORDER BY f.step_id, f.position`, taskID)
}

// ReplaceFields makes fs a step's field definitions, in that order. A field
// whose key is kept keeps its value; the others are removed.
func (tx *Tx) ReplaceFields(ctx context.Context, stepID int64, fs []Field) error {
	keep := make([]any, 0, len(fs)+1)
	keep = append(keep, stepID)
	marks := ""
	for i, f := range fs {
		if i > 0 {
			marks += ", "
		}
		marks += "?"
		keep = append(keep, f.Key)
	}
	del := `DELETE FROM step_fields WHERE step_id = ?`
	if len(fs) > 0 {
		del += ` AND key NOT IN (` + marks + `)`
	}
	if err := tx.exec(ctx, "remove fields", del, keep...); err != nil {
		return err
	}
	for i, f := range fs {
		if err := tx.exec(ctx, "put field", `
			INSERT INTO step_fields (step_id, key, label, required, position) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (step_id, key) DO UPDATE SET label = excluded.label, required = excluded.required,
				position = excluded.position`,
			stepID, f.Key, f.Label, f.Required, i+1); err != nil {
			return err
		}
	}
	return nil
}

// FillField sets a field's value, recording who filled it and when.
func (tx *Tx) FillField(ctx context.Context, stepID int64, key, value string, by int64, at time.Time) error {
	return tx.exec(ctx, "fill field", `UPDATE step_fields SET value = ?, filled_by = ?, filled_at = ? WHERE step_id = ? AND key = ?`,
		value, by, T(at), stepID, key)
}

func nullString(s string) sql.Null[string] { return sql.Null[string]{V: s, Valid: s != ""} }

// InRound reports whether a step is in a round: put in front of a gate
// after one of its pushbacks.
func (r Reader) InRound(ctx context.Context, stepID int64) (bool, error) {
	var n int
	err := r.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM round_steps WHERE step_id = ?`, stepID).Scan(&n)
	return n > 0, one("round", err)
}

// Replacement is one row of replacements: Step was dropped, and the steps
// after it came after By instead.
type Replacement struct {
	StepID int64
	ByID   int64
}

// Replacements lists what replaced a task's steps dropped with --instead.
func (r Reader) Replacements(ctx context.Context, taskID int64) ([]Replacement, error) {
	return list(ctx, r.q, "replacements", func(sc scanner) (Replacement, error) {
		var x Replacement
		return x, sc.Scan(&x.StepID, &x.ByID)
	}, `
		SELECT x.step_id, x.by_id FROM replacements x JOIN steps s ON s.id = x.step_id
		WHERE s.task_id = ? ORDER BY x.step_id, x.by_id`, taskID)
}

// InsertReplacement records that the steps after a dropped step came after
// by instead.
func (tx *Tx) InsertReplacement(ctx context.Context, stepID, byID int64) error {
	return tx.exec(ctx, "insert replacement",
		`INSERT INTO replacements (step_id, by_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, stepID, byID)
}

// Pushback is one row of pushbacks: a no that ended a gate's turn, the
// gate's Number-th, which opened its round Number+1.
type Pushback struct {
	ID            int64
	TaskID        int64
	GateID        int64
	Number        int
	TurnStartedAt time.Time
	PushedBackAt  time.Time
	PushedBackBy  int64
	CommentID     int64  // the note
	Key           string // "" when the pusher gave none
	// Note is the note's text, as Pushbacks reads it from the comment.
	Note string
}

// Pushbacks lists a task's pushbacks, by gate and then number.
func (r Reader) Pushbacks(ctx context.Context, taskID int64) ([]Pushback, error) {
	return list(ctx, r.q, "pushbacks", func(sc scanner) (Pushback, error) {
		var p Pushback
		var turn, at Time
		err := sc.Scan(&p.ID, &p.TaskID, &p.GateID, &p.Number, &turn, &at, &p.PushedBackBy, &p.CommentID, &p.Key, &p.Note)
		p.TurnStartedAt, p.PushedBackAt = turn.Time, at.Time
		return p, err
	}, `
		SELECT p.id, p.task_id, p.gate_id, p.number, p.turn_started_at, p.pushed_back_at, p.pushed_back_by,
			p.comment_id, COALESCE(p.key, ''), c.body
		FROM pushbacks p JOIN comments c ON c.id = p.comment_id
		WHERE p.task_id = ? ORDER BY p.gate_id, p.number`, taskID)
}

// RoundStep is one row of round_steps: Step is in the round Pushback opened.
type RoundStep struct {
	StepID     int64
	PushbackID int64
}

// RoundSteps lists the steps of a task's rounds, oldest step first.
func (r Reader) RoundSteps(ctx context.Context, taskID int64) ([]RoundStep, error) {
	return list(ctx, r.q, "round steps", func(sc scanner) (RoundStep, error) {
		var x RoundStep
		return x, sc.Scan(&x.StepID, &x.PushbackID)
	}, `
		SELECT r.step_id, r.pushback_id FROM round_steps r JOIN pushbacks p ON p.id = r.pushback_id
		WHERE p.task_id = ? ORDER BY r.step_id`, taskID)
}

// InsertPushback records a pushback and answers its id.
func (tx *Tx) InsertPushback(ctx context.Context, p Pushback) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO pushbacks (task_id, gate_id, number, turn_started_at, pushed_back_at, pushed_back_by, comment_id, key)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.TaskID, p.GateID, p.Number, T(p.TurnStartedAt), T(p.PushedBackAt), p.PushedBackBy, p.CommentID, nullString(p.Key))
	if err != nil {
		return 0, fmt.Errorf("insert pushback: %w", err)
	}
	return res.LastInsertId()
}

// AddRoundStep puts a step in the round a pushback opened.
func (tx *Tx) AddRoundStep(ctx context.Context, stepID, pushbackID int64) error {
	return tx.exec(ctx, "add round step", `INSERT INTO round_steps (step_id, pushback_id) VALUES (?, ?)`, stepID, pushbackID)
}
