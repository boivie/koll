package domain

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/boivie/koll/internal/slug"
	"github.com/boivie/koll/internal/store"
	"github.com/boivie/koll/internal/when"
)

// Task states.
const (
	TaskActive    = "active"
	TaskOnHold    = "on_hold"
	TaskDone      = "done"
	TaskAbandoned = "abandoned"
)

// Step states.
const (
	StepOpen    = "open"
	StepRunning = "running"
	StepWaiting = "waiting"
	StepDone    = "done"
	StepDropped = "dropped"
)

// DefaultSection is the slug and title of the section every task starts with.
const (
	DefaultSectionSlug  = "steps"
	DefaultSectionTitle = "Steps"
)

// Text limits. They are generous; they exist so one runaway write cannot make
// a task unreadable for everyone who opens it.
const (
	maxTitleLen       = 200
	maxSummaryLen     = 2000
	maxTextLen        = 100_000 // descriptions, Decision values
	maxKeyLen         = 64
	maxFieldLabelLen  = 200
	maxStateReasonLen = 2000
)

// keyPattern is what a Decision or field key looks like: snake_case, so it
// reads the same in a CLI flag (--field call_notes=…) and in JSON.
var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func checkKey(what, k string) error {
	if len(k) > maxKeyLen || !keyPattern.MatchString(k) {
		return Errorf(CodeInvalid, "%s key %q: use lowercase letters, digits and underscores, starting with a letter, at most %d characters (such as budget_sek)", what, k, maxKeyLen)
	}
	return nil
}

// A key ending in _url names a link, for a field or a Decision alike: a
// person opens it with one click, where a bare number (42 for a pull
// request) or a name leads nowhere.
const linkSuffix = "_url"

// checkLink refuses a value for a key ending in _url that is not one
// absolute http or https URL, and returns it without surrounding space.
// Other keys' values are returned as they are.
func checkLink(what, key, value string) (string, error) {
	if !strings.HasSuffix(key, linkSuffix) {
		return value, nil
	}
	s := strings.TrimSpace(value)
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.ContainsAny(s, " \t\r\n") {
		return "", Errorf(CodeInvalid, "%s %s holds a link (its key ends in _url): give one absolute http or https URL, such as https://github.com/acme/app/pull/42, not %q", what, key, value)
	}
	return s, nil
}

func checkText(what, s string, limit int) error {
	if utf8.RuneCountInString(s) > limit {
		return Errorf(CodeInvalid, "%s is longer than %d characters", what, limit)
	}
	return nil
}

func cleanTitle(what, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", Errorf(CodeInvalid, "%s is required", what)
	}
	if err := checkText(what, s, maxTitleLen); err != nil {
		return "", err
	}
	return s, nil
}

// taskCtx is a task a command works on, loaded with what most rules need.
type taskCtx struct {
	board store.Board
	task  store.Task
	me    Member
	loc   *time.Location // the caller's time zone
	// created is set when the command itself created the task: the plan a
	// task is created with is part of creating it, so it needs no reason.
	created bool
	// session is the task session the command writes in (bindSession); 0
	// for none.
	session int64
}

func (tc *taskCtx) path() string { return tc.board.Slug + "/" + tc.task.Slug }

func (tc *taskCtx) itemPath(slug string) string { return tc.path() + "/" + slug }

func (tc *taskCtx) isAgent() bool { return tc.me.Kind == KindAgent }

// openTask loads the task at boardSlug/taskSlug for the calling member to
// write to, in the task session bindSession picks. A task on a board the
// caller is not on is not_found, like one that does not exist.
func (c *cmd) openTask(boardSlug, taskSlug string) (*taskCtx, error) {
	tc, err := c.loadTask(boardSlug, taskSlug)
	if err != nil {
		return nil, err
	}
	if err := c.bindSession(tc); err != nil {
		return nil, err
	}
	c.opened(tc)
	return tc, nil
}

// loadTask is openTask without opening the task for writing: no session is
// bound and nothing is written about it when the command ends.
func (c *cmd) loadTask(boardSlug, taskSlug string) (*taskCtx, error) {
	me, err := c.caller()
	if err != nil {
		return nil, err
	}
	b, err := visibleBoard(c.ctx, c.tx, me.ID, boardSlug)
	if err != nil {
		return nil, err
	}
	t, err := c.tx.TaskBySlug(c.ctx, b.ID, taskSlug)
	if err != nil {
		return nil, notFound(err, "no task %s/%s", boardSlug, taskSlug)
	}
	loc, err := c.location(me)
	if err != nil {
		return nil, err
	}
	return &taskCtx{board: b, task: t, me: me, loc: loc}, nil
}

// location is the time zone the member's times are read in.
func (c *cmd) location(m Member) (*time.Location, error) {
	tz := m.TimeZone
	if tz == "" {
		set, err := c.tx.Settings(c.ctx)
		if err != nil {
			return nil, err
		}
		tz = set.DefaultTimeZone
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC, nil //nolint:nilerr // a zone that no longer loads falls back to UTC rather than blocking every edit
	}
	return loc, nil
}

// record writes a history entry about the task, or one of its steps when
// stepID is not 0. Every entry's data names the task by path and title, so an
// event built from the entry alone can say what it is about.
func (c *cmd) recordTask(tc *taskCtx, stepID int64, kind, reason string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	data["board"] = tc.board.Slug
	data["task"] = tc.path()
	data["task_title"] = tc.task.Title
	if tc.me.ID != 0 {
		data["actor"] = tc.me.Handle
		data["actor_kind"] = tc.me.Kind
	}
	c.record(Entry{BoardID: tc.board.ID, TaskID: tc.task.ID, StepID: stepID, Kind: kind, Reason: strings.TrimSpace(reason), Data: data})
}

// recordClock queues a history entry the clock made, whoever's command it is
// part of.
func (c *cmd) recordClock(tc *taskCtx, stepID int64, kind string, data map[string]any) {
	c.recordTask(tc, stepID, kind, "", data)
	e := &c.entries[len(c.entries)-1]
	delete(e.Data, "actor")
	delete(e.Data, "actor_kind")
	e.ByClock = true
}

// saveTask writes the task row, marking it changed now.
func (c *cmd) saveTask(tc *taskCtx) error {
	tc.task.UpdatedAt = c.now
	return c.tx.UpdateTask(c.ctx, tc.task)
}

// needReason refuses an agent's plan or Decision change without a reason:
// humans read agents' changes later and must be able to tell why.
func needReason(tc *taskCtx, reason, what string) error {
	if tc.isAgent() && !tc.created && strings.TrimSpace(reason) == "" {
		return Errorf(CodeReasonRequired, "agents must give a reason when they %s (--reason)", what)
	}
	return checkText("reason", reason, maxStateReasonLen)
}

// checkVersion refuses an overwriting edit made against a version the row
// has moved past, so two writers never silently overwrite each other.
func checkVersion(what string, current, sent int) error {
	if sent == 0 {
		return Errorf(CodeInvalid, "give the version of %s you last read (--version; koll show prints it)", what)
	}
	if sent != current {
		e := Errorf(CodeConflict, "%s changed since you read it (you sent version %d; it is at version %d): show it again, then retry", what, sent, current)
		e.Details.CurrentVersion = current
		return e
	}
	return nil
}

// boardMember resolves a handle to a member on the board, for a driver or a
// step owner.
func (c *cmd) boardMember(tc *taskCtx, handle, what string) (Member, error) {
	m, err := c.tx.MemberByHandle(c.ctx, handle)
	if errors.Is(err, store.ErrNotFound) {
		return Member{}, Errorf(CodeInvalid, "%s %q: no such member", what, handle)
	}
	if err != nil {
		return Member{}, err
	}
	on, err := c.tx.IsBoardMember(c.ctx, tc.board.ID, m.ID)
	if err != nil {
		return Member{}, err
	}
	if !on {
		return Member{}, Errorf(CodeInvalid, "%s %q is not on board %s", what, handle, tc.board.Slug)
	}
	if m.DisabledAt != nil {
		return Member{}, Errorf(CodeInvalid, "%s %q is disabled", what, handle)
	}
	return m, nil
}

// handleOf answers a member's handle, for history data.
func (c *cmd) handleOf(id int64) (string, error) {
	if id == 0 {
		return "", nil
	}
	m, err := c.tx.MemberByID(c.ctx, id)
	if err != nil {
		return "", err
	}
	return m.Handle, nil
}

func (c *cmd) parseDue(tc *taskCtx, s string) (*time.Time, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	t, err := c.parseTime(tc, s)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// parseTime reads a time the caller wrote, in their time zone.
func (c *cmd) parseTime(tc *taskCtx, s string) (time.Time, error) {
	t, err := when.Parse(s, c.now, tc.loc)
	if err != nil {
		return time.Time{}, Errorf(CodeInvalid, "%s", err.Error())
	}
	return t, nil
}

func dueData(t *time.Time) any {
	if t == nil {
		return nil
	}
	return store.FormatTime(*t)
}

// NewTask is what CreateTask needs.
type NewTask struct {
	Board       string
	Title       string
	Slug        string // generated from the title when empty
	Description string
	Driver      string // a handle; the creator when empty
	Due         string // in any form when.Parse reads; none when empty
	OnHold      bool
}

// CreateTask adds a task, with its one default section, to a board the
// caller is on. Any member may.
func (s *Service) CreateTask(ctx context.Context, actor Actor, nt NewTask) (TaskRef, error) {
	var ref TaskRef
	_, err := s.run(ctx, actor, func(c *cmd) error {
		tc, err := c.createTask(nt, NewSection{})
		if err != nil {
			return err
		}
		ref = TaskRef{Board: tc.board.Slug, Task: tc.task.Slug}
		return c.reconcile(tc)
	})
	return ref, err
}

// newTaskCtx loads what creating a task on a board needs: the board, which
// must be one the caller is on and not archived, and the caller.
func (c *cmd) newTaskCtx(board string) (*taskCtx, error) {
	me, err := c.caller()
	if err != nil {
		return nil, err
	}
	b, err := visibleBoard(c.ctx, c.tx, me.ID, board)
	if err != nil {
		return nil, err
	}
	if b.ArchivedAt != nil {
		return nil, Errorf(CodeInvalid, "board %s is archived; ask an admin to bring it back", b.Slug)
	}
	loc, err := c.location(me)
	if err != nil {
		return nil, err
	}
	return &taskCtx{board: b, me: me, loc: loc, created: true}, nil
}

// createTask inserts a task and its first section, first (the default
// section when its title is empty). It leaves reconciling to the caller, so
// a command that goes on to add a plan reconciles once, at the end.
func (c *cmd) createTask(nt NewTask, first NewSection) (*taskCtx, error) {
	tc, err := c.newTaskCtx(nt.Board)
	if err != nil {
		return nil, err
	}
	title, err := cleanTitle("title", nt.Title)
	if err != nil {
		return nil, err
	}
	if err := checkText("description", nt.Description, maxTextLen); err != nil {
		return nil, err
	}
	taken := func(sl string) (bool, error) { return c.tx.TaskSlugTaken(c.ctx, tc.board.ID, sl) }
	sl, err := pickSlug(nt.Slug, title, "task", "a task on board "+tc.board.Slug, taken)
	if err != nil {
		return nil, err
	}
	driver, err := c.driverFor(tc, nt.Driver)
	if err != nil {
		return nil, err
	}
	due, err := c.parseDue(tc, nt.Due)
	if err != nil {
		return nil, err
	}
	sec := store.Section{Slug: DefaultSectionSlug, Title: DefaultSectionTitle, Position: 1}
	if first.Title != "" {
		if sec.Title, err = cleanTitle("section title", first.Title); err != nil {
			return nil, err
		}
		nobody := func(string) (bool, error) { return false, nil }
		if sec.Slug, err = pickSlug(first.Slug, sec.Title, "section", "", nobody); err != nil {
			return nil, err
		}
	}
	state := TaskActive
	if nt.OnHold {
		state = TaskOnHold
	}
	tc.task = store.Task{BoardID: tc.board.ID, Slug: sl, Title: title, Description: nt.Description, State: state,
		DriverID: driver.ID, Due: due, Version: 1, CreatedBy: tc.me.ID, CreatedAt: c.now, UpdatedAt: c.now}
	if tc.task.ID, err = c.tx.InsertTask(c.ctx, tc.task); err != nil {
		return nil, err
	}
	c.opened(tc)
	sec.TaskID = tc.task.ID
	if _, err := c.tx.InsertSection(c.ctx, sec); err != nil {
		return nil, err
	}
	c.recordTask(tc, 0, "task.created", "", map[string]any{"state": state, "driver": driver.Handle, "due": dueData(due)})
	return tc, nil
}

// driverFor resolves the driver a new task is given: the caller when
// handle is empty, else a member of the board, never a pool.
func (c *cmd) driverFor(tc *taskCtx, handle string) (Member, error) {
	if handle == "" || handle == tc.me.Handle {
		return tc.me, nil
	}
	if reservedHandles[handle] {
		return Member{}, Errorf(CodeInvalid, "driver %q: a driver is one specific member, not the %s pool", handle, handle)
	}
	return c.boardMember(tc, handle, "driver")
}

// pickSlug checks a slug the caller gave, or makes one from the title.
func pickSlug(given, title, fallback, where string, taken func(string) (bool, error)) (string, error) {
	if given == "" {
		return slug.Unique(slug.Make(title), fallback, taken)
	}
	if !slug.Valid(given) {
		return "", Errorf(CodeInvalid, "slug %q: use lowercase letters, digits and single hyphens, at most %d characters", given, slug.MaxLen)
	}
	used, err := taken(given)
	if err != nil {
		return "", err
	}
	if used {
		return "", Errorf(CodeConflict, "slug %q is taken by %s; choose another or leave it out", given, where)
	}
	return given, nil
}

// TaskRef names a task by its slugs.
type TaskRef struct {
	Board string
	Task  string
}

// TaskEdit changes a task's title, description or due; nil leaves a field as
// it is, and an empty Due clears it. Version is the task's version the caller
// last read.
type TaskEdit struct {
	Version     int
	Title       *string
	Description *string
	Due         *string
}

// EditTask overwrites a task's title, description or due. Any member may.
func (s *Service) EditTask(ctx context.Context, actor Actor, ref TaskRef, e TaskEdit) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		tc, err := c.openTask(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		var changed []string
		data := map[string]any{}
		if e.Title != nil {
			title, err := cleanTitle("title", *e.Title)
			if err != nil {
				return err
			}
			if title != tc.task.Title {
				data["title_before"] = tc.task.Title
				tc.task.Title = title
				changed = append(changed, "title")
			}
		}
		if e.Description != nil && *e.Description != tc.task.Description {
			if err := checkText("description", *e.Description, maxTextLen); err != nil {
				return err
			}
			tc.task.Description = *e.Description
			changed = append(changed, "description")
		}
		if e.Due != nil {
			due, err := c.parseDue(tc, *e.Due)
			if err != nil {
				return err
			}
			if !sameTime(due, tc.task.Due) {
				data["due_before"], data["due"] = dueData(tc.task.Due), dueData(due)
				tc.task.Due = due
				changed = append(changed, "due")
			}
		}
		if len(changed) == 0 {
			return nil
		}
		if err := checkVersion("task "+tc.path(), tc.task.Version, e.Version); err != nil {
			return err
		}
		tc.task.Version++
		if err := c.saveTask(tc); err != nil {
			return err
		}
		data["changed"] = changed
		c.recordTask(tc, 0, "task.edited", "", data)
		return nil
	})
	return err
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// SetSummary overwrites a task's status summary. Any member may.
func (s *Service) SetSummary(ctx context.Context, actor Actor, ref TaskRef, version int, summary string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		tc, err := c.openTask(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		return c.setSummary(tc, version, summary)
	})
	return err
}

func (c *cmd) setSummary(tc *taskCtx, version int, summary string) error {
	summary = strings.TrimSpace(summary)
	if err := checkText("summary", summary, maxSummaryLen); err != nil {
		return err
	}
	// A summary is meant to be overwritten, so the version is checked only
	// when the writer sends one.
	if version != 0 {
		if err := checkVersion("task "+tc.path(), tc.task.Version, version); err != nil {
			return err
		}
	}
	if summary == tc.task.Summary {
		return nil
	}
	tc.task.Summary = summary
	// A task's first version includes what it was created with.
	if !tc.created {
		tc.task.Version++
	}
	if err := c.saveTask(tc); err != nil {
		return err
	}
	c.recordTask(tc, 0, "task.summary_set", "", map[string]any{"summary": summary})
	return nil
}

// SetDecision sets one of a task's Decisions. Any member may; agents give a
// reason.
func (s *Service) SetDecision(ctx context.Context, actor Actor, ref TaskRef, key, value, reason string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		tc, err := c.openTask(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		return c.setDecision(tc, key, value, reason)
	})
	return err
}

func (c *cmd) setDecision(tc *taskCtx, key, value, reason string) error {
	value, err := checkDecision(key, value)
	if err != nil {
		return err
	}
	if err := needReason(tc, reason, "set a Decision"); err != nil {
		return err
	}
	data := map[string]any{"key": key, "value": value}
	old, err := c.tx.Decision(c.ctx, tc.task.ID, key)
	switch {
	case err == nil:
		if old.Value == value {
			return nil
		}
		data["previous"] = old.Value
	case !errors.Is(err, store.ErrNotFound):
		return err
	}
	if err := c.tx.PutDecision(c.ctx, store.Decision{TaskID: tc.task.ID, Key: key, Value: value, UpdatedBy: tc.me.ID, UpdatedAt: c.now}); err != nil {
		return err
	}
	if err := c.tx.TouchTask(c.ctx, tc.task.ID, c.now); err != nil {
		return err
	}
	c.recordTask(tc, 0, "decision.set", reason, data)
	return nil
}

// checkDecision checks a Decision and returns its value as it is kept.
func checkDecision(key, value string) (string, error) {
	if err := checkKey("decision", key); err != nil {
		return "", err
	}
	value, err := checkLink("decision", key, value)
	if err != nil {
		return "", err
	}
	return value, checkText("decision value", value, maxTextLen)
}

// UnsetDecision removes one of a task's Decisions. Any member may; agents
// give a reason.
func (s *Service) UnsetDecision(ctx context.Context, actor Actor, ref TaskRef, key, reason string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		tc, err := c.openTask(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		if err := needReason(tc, reason, "remove a Decision"); err != nil {
			return err
		}
		old, err := c.tx.Decision(c.ctx, tc.task.ID, key)
		if err != nil {
			return notFound(err, "task %s has no Decision %q", tc.path(), key)
		}
		if err := c.tx.DeleteDecision(c.ctx, tc.task.ID, key); err != nil {
			return err
		}
		if err := c.tx.TouchTask(c.ctx, tc.task.ID, c.now); err != nil {
			return err
		}
		c.recordTask(tc, 0, "decision.unset", reason, map[string]any{"key": key, "previous": old.Value})
		return nil
	})
	return err
}

// SetTaskState moves a task to any state from any other. Any member may. The
// reason is kept with the state (an abandoned task says why); setting the
// state it already has changes nothing.
//
// A task marked done or abandoned late can say when it really finished
// (at, in any form when.Parse reads): no later than now and no earlier
// than its state last changed. The history entry is still dated now, as
// every change is, and carries the time it finished as at, which is where
// the task's timeline ends.
func (s *Service) SetTaskState(ctx context.Context, actor Actor, ref TaskRef, state, reason, at string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		tc, err := c.openTask(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		switch state {
		case TaskActive, TaskOnHold, TaskDone, TaskAbandoned:
		default:
			return Errorf(CodeInvalid, "state %q: want %s, %s, %s or %s", state, TaskActive, TaskOnHold, TaskDone, TaskAbandoned)
		}
		reason = strings.TrimSpace(reason)
		if err := checkText("reason", reason, maxStateReasonLen); err != nil {
			return err
		}
		if state == tc.task.State {
			return nil
		}
		var ended *time.Time
		if strings.TrimSpace(at) != "" {
			if ended, err = c.endedAt(tc, state, at); err != nil {
				return err
			}
		}
		from := tc.task.State
		tc.task.State, tc.task.StateReason = state, reason
		if err := c.saveTask(tc); err != nil {
			return err
		}
		driver, err := c.handleOf(tc.task.DriverID)
		if err != nil {
			return err
		}
		data := map[string]any{"from": from, "to": state, "driver": driver}
		if ended != nil {
			data["at"] = store.FormatTime(*ended)
		}
		c.recordTask(tc, 0, "task.state_changed", reason, data)
		return c.reconcile(tc)
	})
	return err
}

// endedAt reads when a task being marked done or abandoned really
// finished: before now, and not before its state last changed, so a
// timeline that ends there ends after everything it was before. A time
// from now to a minute ahead (a clock a little fast) is now: nil.
func (c *cmd) endedAt(tc *taskCtx, state, at string) (*time.Time, error) {
	if state != TaskDone && state != TaskAbandoned {
		return nil, Errorf(CodeInvalid, "only a task marked %s or %s can say when it finished", TaskDone, TaskAbandoned)
	}
	t, err := c.parseTime(tc, at)
	if err != nil {
		return nil, err
	}
	if !t.Before(c.now) {
		if t.Sub(c.now) > time.Minute {
			return nil, Errorf(CodeInvalid, "at %s is in the future", timeWords(t))
		}
		return nil, nil
	}
	since := tc.task.CreatedAt
	last, err := c.tx.LastStateChange(c.ctx, tc.task.ID)
	if err != nil {
		return nil, err
	}
	if last.Valid && last.Time.After(since) {
		since = last.Time
	}
	if t.Before(since) {
		return nil, Errorf(CodeInvalid, "at %s is before the task became %s, at %s", timeWords(t), stateWord(tc.task.State), timeWords(since))
	}
	return &t, nil
}
