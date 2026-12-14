package domain

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/boivie/koll/internal/store"
)

// A task session is one run of an agent on one task (koll session start). A
// member may run several at once, one per task. A request sent in a session
// writes only to its task and reads its task's queue; a request sent in
// none writes in the member's live session on the task it writes to, if
// there is one.

// How a task session ended.
const (
	SessionTakenOver    = "taken_over"    // a newer session of the member's started on the same task
	SessionSwitched     = "switched"      // its directory started a session on another task
	SessionDeactivated  = "deactivated"   // koll session end
	SessionEnded        = "ended"         // a member ended it, such as a human in the web app
	SessionTokenRevoked = "token_revoked" // the API token that started it was revoked
)

// Token kinds.
const (
	TokenFull    = "full"
	TokenSession = "session"
)

// TaskSession is a task session as a reader sees it.
type TaskSession struct {
	ID        int64
	Member    string
	Board     string
	Task      string // the task's slug
	TaskTitle string
	Label     string
	// URL is the agent's own session, such as its Claude Code session's
	// link; a step claimed in the session gets it as its session_url param.
	URL         string
	CreatedAt   time.Time
	LastSeenAt  time.Time
	EndedAt     *time.Time
	EndedReason string
	EndedBy     string // a handle, when a member ended it
	ReplacedBy  int64
	// ReplacedByLabel is the label of the session that took it over or was
	// switched to.
	ReplacedByLabel string
	// Running are the paths of the steps it holds running; MemberSessions
	// alone fills them.
	Running []string
}

// Path is the session's task, board/task.
func (ts TaskSession) Path() string { return ts.Board + "/" + ts.Task }

// sessionLabel is a session's label, else its id: #12.
func sessionLabel(id int64, label string) string {
	if label != "" {
		return label
	}
	return "#" + strconv.FormatInt(id, 10)
}

// sessionName is how a message names a session: by its label, quoted, else
// its id.
func sessionName(id int64, label string) string {
	if label != "" {
		return strconv.Quote(label)
	}
	return sessionLabel(id, label)
}

// taskSessionView reads what a TaskSession shows beyond its row.
func taskSessionView(ctx context.Context, r store.Reader, x store.TaskSession) (TaskSession, error) {
	t, err := r.TaskByID(ctx, x.TaskID)
	if err != nil {
		return TaskSession{}, err
	}
	b, err := r.BoardByID(ctx, t.BoardID)
	if err != nil {
		return TaskSession{}, err
	}
	v := TaskSession{ID: x.ID, Member: x.MemberHandle, Board: b.Slug, Task: t.Slug, TaskTitle: t.Title, Label: x.Label, URL: x.URL,
		CreatedAt: x.CreatedAt, LastSeenAt: x.LastSeenAt, EndedAt: x.EndedAt, EndedReason: x.EndedReason, ReplacedBy: x.ReplacedBy}
	if x.EndedBy != 0 {
		m, err := r.MemberByID(ctx, x.EndedBy)
		if err != nil {
			return TaskSession{}, err
		}
		v.EndedBy = m.Handle
	}
	if x.ReplacedBy != 0 {
		n, err := r.TaskSessionByID(ctx, x.ReplacedBy)
		if err != nil {
			return TaskSession{}, err
		}
		v.ReplacedByLabel = n.Label
	}
	return v, nil
}

// endedError is the refusal of a request sent in an ended session: which
// session, how and when it ended, and what to do.
func endedError(ts TaskSession) error {
	name, path, at := sessionName(ts.ID, ts.Label), ts.Path(), timeWords(*ts.EndedAt)
	by := sessionName(ts.ReplacedBy, ts.ReplacedByLabel)
	var how string
	switch ts.EndedReason {
	case SessionTakenOver:
		how = fmt.Sprintf("was taken over at %s by session %s, started on the same task from another directory", at, by)
	case SessionSwitched:
		how = fmt.Sprintf("ended at %s when this directory switched to another task (session %s)", at, by)
	case SessionDeactivated:
		how = fmt.Sprintf("was ended with koll session end at %s", at)
	case SessionEnded:
		how = fmt.Sprintf("was ended by %s at %s", ts.EndedBy, at)
	case SessionTokenRevoked:
		how = fmt.Sprintf("ended at %s when the API token that started it was revoked", at)
	default:
		how = "ended at " + at
	}
	return Errorf(CodeSessionEnded, "this directory's session %s on %s %s; stop working on %s here, or run koll session start %s to take it back",
		name, path, how, path, path)
}

// liveSession reads one of the member's sessions and refuses one that has
// ended or is not theirs.
func liveSession(ctx context.Context, r store.Reader, memberID, id int64) (TaskSession, error) {
	x, err := r.TaskSessionByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && x.MemberID != memberID) {
		return TaskSession{}, Errorf(CodeSessionEnded,
			"this directory's task session %d is not one of yours on this server: run koll session start <task> again", id)
	}
	if err != nil {
		return TaskSession{}, err
	}
	v, err := taskSessionView(ctx, r, x)
	if err != nil {
		return TaskSession{}, err
	}
	if x.EndedAt != nil {
		return TaskSession{}, endedError(v)
	}
	return v, nil
}

// ResolveSession is the live task session a request was sent in, for the
// member it authenticated as. An ended session, or one not theirs, is
// refused: everything sent in it fails until the directory activates again.
func (s *Service) ResolveSession(ctx context.Context, memberID, id int64) (TaskSession, error) {
	v, err := liveSession(ctx, s.store.Reader, memberID, id)
	if err != nil {
		return TaskSession{}, err
	}
	if now := s.clock.Now(); s.stale(&v.LastSeenAt, now) {
		if err := s.store.Tx(ctx, func(tx *store.Tx) error { return tx.TouchTaskSession(ctx, id, now) }); err != nil {
			return TaskSession{}, err
		}
	}
	return v, nil
}

// bindSession decides which task session a write to tc's task is made in,
// or refuses it. Sent in a session, the write must be to that session's
// task. Sent in none, it is made in the member's live session on the task
// (a subagent working from another directory writes into its parent's), and
// a session-only token with no such session is refused.
func (c *cmd) bindSession(tc *taskCtx) error {
	if _, ok := c.actor.MemberID(); !ok {
		return nil
	}
	if id, ok := c.actor.Session(); ok {
		v, err := liveSession(c.ctx, c.tx.Reader, tc.me.ID, id)
		if err != nil {
			return err
		}
		if v.Board != tc.board.Slug || v.Task != tc.task.Slug {
			return Errorf(CodeOutsideSession,
				"this directory is in a session on %s, and %s is another task: work on it from a directory of its own (koll session start %s there)",
				v.Path(), tc.path(), tc.path())
		}
		tc.session = id
		return c.tx.TouchTaskSession(c.ctx, id, c.now)
	}
	x, err := c.tx.LiveTaskSession(c.ctx, tc.me.ID, tc.task.ID)
	switch {
	case err == nil:
		tc.session = x.ID
		return c.tx.TouchTaskSession(c.ctx, x.ID, c.now)
	case !errors.Is(err, store.ErrNotFound):
		return err
	case c.actor.sessionOnly:
		return Errorf(CodeNoSession,
			"you have no live session on %s, and your token writes only in one: run koll session start %s in the directory you work on it from",
			tc.path(), tc.path())
	}
	return nil
}

// Activate starts a task session for the caller on a task and answers it.
// Their live session on the same task, if any, is taken over: it ends, and
// everything sent in it is refused from then on. replaces is the session
// the caller's directory was in (0 for none); one on another task ends too,
// as switched from, unless it holds running steps, which refuses the
// switch. label names the session to people, such as its directory, and
// sessionURL, when not empty, links to the agent's own session (a Claude
// Code or Antigravity session), which the steps it claims carry as their
// session_url param. The session taken over, if any, is answered too, as
// it ended.
func (s *Service) Activate(ctx context.Context, actor Actor, ref TaskRef, label, sessionURL string, replaces int64) (TaskSession, *TaskSession, error) {
	var v TaskSession
	var tookOver *TaskSession
	_, err := s.run(ctx, actor, func(c *cmd) error {
		tc, err := c.loadTask(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		label = strings.TrimSpace(label)
		if err := checkText("label", label, maxNameLen); err != nil {
			return err
		}
		if given := strings.TrimSpace(sessionURL); given != "" {
			if sessionURL, err = checkParamValue(SessionURLParam, given); err != nil {
				return Errorf(CodeInvalid, "the session's url is one absolute http or https URL, such as https://claude.ai/code/session_01abc, not %q", given)
			}
		}
		var ended []int64
		if replaces != 0 {
			old, err := c.tx.TaskSessionByID(c.ctx, replaces)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
			if err == nil && old.MemberID == tc.me.ID && old.EndedAt == nil && old.TaskID != tc.task.ID {
				if err := c.refuseRunning(old, "switch this directory to "+tc.path()); err != nil {
					return err
				}
				if err := c.endSession(old.ID, c.now, SessionSwitched, tc.me.ID, 0); err != nil {
					return err
				}
				ended = append(ended, old.ID)
			}
		}
		old, err := c.tx.LiveTaskSession(c.ctx, tc.me.ID, tc.task.ID)
		took := err == nil
		switch {
		case took:
			if err := c.endSession(old.ID, c.now, SessionTakenOver, tc.me.ID, 0); err != nil {
				return err
			}
			ended = append(ended, old.ID)
		case !errors.Is(err, store.ErrNotFound):
			return err
		}
		x := store.TaskSession{MemberID: tc.me.ID, MemberHandle: tc.me.Handle, TaskID: tc.task.ID, TokenID: c.actor.token,
			Label: label, URL: sessionURL, CreatedAt: c.now, LastSeenAt: c.now}
		if x.ID, err = c.tx.InsertTaskSession(c.ctx, x); err != nil {
			return err
		}
		for _, id := range ended {
			if err := c.tx.SetReplacedBy(c.ctx, id, x.ID); err != nil {
				return err
			}
		}
		if took {
			if old, err = c.tx.TaskSessionByID(c.ctx, old.ID); err != nil {
				return err
			}
			o, err := taskSessionView(c.ctx, c.tx.Reader, old)
			if err != nil {
				return err
			}
			tookOver = &o
		}
		v, err = taskSessionView(c.ctx, c.tx.Reader, x)
		return err
	})
	if err != nil {
		return TaskSession{}, nil, err
	}
	s.log.Info("task session started", zap.Int64("session_id", v.ID), zap.String("member", v.Member), zap.String("task", v.Path()))
	return v, tookOver, nil
}

// TaskSessionByID reads a task session, live or ended: its own member's, or
// one on a board the caller is on. Reading it is not sending in it, so a
// directory whose session has ended can still learn how.
func (s *Service) TaskSessionByID(ctx context.Context, actor Actor, id int64) (TaskSession, error) {
	me, ok := actor.MemberID()
	if !ok {
		return TaskSession{}, Errorf(CodeUnauthenticated, "not signed in")
	}
	x, err := s.store.TaskSessionByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return TaskSession{}, Errorf(CodeNotFound, "no task session %d", id)
	}
	if err != nil {
		return TaskSession{}, err
	}
	if x.MemberID != me {
		t, err := s.store.TaskByID(ctx, x.TaskID)
		if err != nil {
			return TaskSession{}, err
		}
		on, err := s.store.IsBoardMember(ctx, t.BoardID, me)
		if err != nil {
			return TaskSession{}, err
		}
		if !on {
			return TaskSession{}, Errorf(CodeNotFound, "no task session %d", id)
		}
	}
	return taskSessionView(ctx, s.store.Reader, x)
}

// refuseRunning refuses ending a session that holds running steps: they
// would be left claimed by a session nobody works in.
func (c *cmd) refuseRunning(x store.TaskSession, what string) error {
	steps, err := c.tx.SessionRunningSteps(c.ctx, x.ID)
	if err != nil || len(steps) == 0 {
		return err
	}
	v, err := taskSessionView(c.ctx, c.tx.Reader, x)
	if err != nil {
		return err
	}
	paths := make([]string, len(steps))
	for i, st := range steps {
		paths[i] = v.Path() + "/" + st.Slug
	}
	return Errorf(CodeConflict, "cannot %s: session %s holds running steps (%s); complete or release them first",
		what, sessionName(x.ID, x.Label), strings.Join(paths, ", "))
}

// Deactivate ends one of the caller's own task sessions, refused while it
// holds running steps. A session that has already ended is answered as it
// is, so its directory can forget it.
func (s *Service) Deactivate(ctx context.Context, actor Actor, id int64) (TaskSession, error) {
	var v TaskSession
	_, err := s.run(ctx, actor, func(c *cmd) error {
		me, err := c.caller()
		if err != nil {
			return err
		}
		x, err := c.tx.TaskSessionByID(c.ctx, id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && x.MemberID != me.ID) {
			return Errorf(CodeNotFound, "you have no task session %d", id)
		}
		if err != nil {
			return err
		}
		if x.EndedAt == nil {
			if err := c.refuseRunning(x, "end the session"); err != nil {
				return err
			}
			if err := c.endSession(id, c.now, SessionDeactivated, me.ID, 0); err != nil {
				return err
			}
			if x, err = c.tx.TaskSessionByID(c.ctx, id); err != nil {
				return err
			}
		}
		v, err = taskSessionView(c.ctx, c.tx.Reader, x)
		return err
	})
	return v, err
}

// EndTaskSession ends a live task session from outside it: its own member,
// or a human on its task's board, may. The steps it holds stay claimed;
// the member's next session on the task resumes them.
func (s *Service) EndTaskSession(ctx context.Context, actor Actor, id int64) (TaskSession, error) {
	var v TaskSession
	_, err := s.run(ctx, actor, func(c *cmd) error {
		me, err := c.caller()
		if err != nil {
			return err
		}
		x, err := c.tx.TaskSessionByID(c.ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			return Errorf(CodeNotFound, "no task session %d", id)
		}
		if err != nil {
			return err
		}
		t, err := c.tx.TaskByID(c.ctx, x.TaskID)
		if err != nil {
			return err
		}
		on, err := c.tx.IsBoardMember(c.ctx, t.BoardID, me.ID)
		if err != nil {
			return err
		}
		switch {
		case x.MemberID == me.ID:
		case !on:
			return Errorf(CodeNotFound, "no task session %d", id)
		case me.Kind != KindHuman:
			return Errorf(CodeForbiddenForAgents, "task session %d is %s's; only they or a human can end it", id, x.MemberHandle)
		}
		if x.EndedAt == nil {
			if err := c.endSession(id, c.now, SessionEnded, me.ID, 0); err != nil {
				return err
			}
			if x, err = c.tx.TaskSessionByID(c.ctx, id); err != nil {
				return err
			}
		}
		v, err = taskSessionView(c.ctx, c.tx.Reader, x)
		return err
	})
	if err != nil {
		return TaskSession{}, err
	}
	s.audit(actor, "task_session.ended", zap.Int64("session_id", id), zap.String("member", v.Member))
	return v, nil
}

// TaskSessions lists a task's live sessions, oldest first.
func (s *Service) TaskSessions(ctx context.Context, actor Actor, ref TaskRef) ([]TaskSession, error) {
	q, err := s.queueReader(ctx, actor)
	if err != nil {
		return nil, err
	}
	b, err := visibleBoard(ctx, s.store, q.me.ID, ref.Board)
	if err != nil {
		return nil, err
	}
	t, err := s.store.TaskBySlug(ctx, b.ID, ref.Task)
	if err != nil {
		return nil, notFound(err, "no task %s/%s", ref.Board, ref.Task)
	}
	xs, err := s.store.LiveTaskSessions(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	out := make([]TaskSession, 0, len(xs))
	for _, x := range xs {
		v, err := taskSessionView(ctx, s.store.Reader, x)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// endSession ends a live task session and notes it on the commit, so the
// streams sent in it are closed once the command commits.
func (c *cmd) endSession(id int64, at time.Time, reason string, by, replacedBy int64) error {
	if err := c.tx.EndTaskSession(c.ctx, id, at, reason, by, replacedBy); err != nil {
		return err
	}
	c.endedSessions = append(c.endedSessions, id)
	return nil
}

// SessionURLParam is the param a step claimed in a task session with a URL
// carries: the link to the agent's own session that worked it. It stays
// after the session ends.
const SessionURLParam = "session_url"

// sessionURLParam sets the session_url param on a step claimed in a task
// session that has a URL, and answers the URL; "" when it changed nothing.
// The step is written by the caller.
func (c *cmd) sessionURLParam(session int64, st *store.Step) (string, error) {
	if session == 0 {
		return "", nil
	}
	x, err := c.tx.TaskSessionByID(c.ctx, session)
	if err != nil || x.URL == "" {
		return "", err
	}
	ps, err := paramsOf(*st)
	if err != nil {
		return "", err
	}
	if v, ok := ps.get(SessionURLParam); ok && v == x.URL {
		return "", nil
	}
	ps, _, err = editParams(ps, []Param{{Key: SessionURLParam, Value: x.URL}})
	if err != nil {
		// A step with every param slot taken keeps its params: the
		// session's link is a convenience, never a reason to refuse.
		return "", nil
	}
	if st.Params, err = encodeParams(ps); err != nil {
		return "", err
	}
	return x.URL, nil
}

// MemberSessions lists the caller's live task sessions across every task,
// oldest first, each with the steps it holds running.
func (s *Service) MemberSessions(ctx context.Context, actor Actor) ([]TaskSession, error) {
	me, ok := actor.MemberID()
	if !ok {
		return nil, Errorf(CodeUnauthenticated, "not signed in")
	}
	xs, err := s.store.LiveMemberSessions(ctx, me)
	if err != nil {
		return nil, err
	}
	out := make([]TaskSession, 0, len(xs))
	for _, x := range xs {
		v, err := taskSessionView(ctx, s.store.Reader, x)
		if err != nil {
			return nil, err
		}
		steps, err := s.store.SessionRunningSteps(ctx, x.ID)
		if err != nil {
			return nil, err
		}
		v.Running = []string{}
		for _, st := range steps {
			v.Running = append(v.Running, v.Path()+"/"+st.Slug)
		}
		out = append(out, v)
	}
	return out, nil
}

// endTokenSessions ends the live sessions a revoked token started.
func (c *cmd) endTokenSessions(tokenID int64, by int64) error {
	xs, err := c.tx.LiveTokenSessions(c.ctx, tokenID)
	if err != nil {
		return err
	}
	for _, x := range xs {
		if err := c.endSession(x.ID, c.now, SessionTokenRevoked, by, 0); err != nil {
			return err
		}
	}
	return nil
}
