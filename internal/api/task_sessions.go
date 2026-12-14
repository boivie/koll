package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
)

func toTaskSession(v domain.TaskSession) types.TaskSession {
	return types.TaskSession{ID: v.ID, Member: v.Member, Task: v.Path(), TaskTitle: v.TaskTitle, Label: v.Label, URL: v.URL,
		CreatedAt: v.CreatedAt, LastSeenAt: v.LastSeenAt, EndedAt: v.EndedAt, EndedReason: v.EndedReason,
		EndedBy: v.EndedBy, ReplacedBy: v.ReplacedBy, ReplacedByLabel: v.ReplacedByLabel, Running: v.Running}
}

// callerSession is the task session the request was sent in, nil for none.
func callerSession(ctx context.Context) *types.TaskSession {
	c, _ := callerOf(ctx)
	if c.session == nil {
		return nil
	}
	v := toTaskSession(*c.session)
	return &v
}

func sessionOp(id, method, path, summary string) huma.Operation {
	return huma.Operation{OperationID: id, Method: method, Path: Prefix + "/task-sessions/{id}" + path, Summary: summary, Tags: []string{"sessions"}}
}

func (s *server) registerTaskSessions(a huma.API) {
	huma.Register(a, created(taskOp("activate-task-session", http.MethodPost, "/sessions",
		"Start a task session on the task (koll session start); your live session on it, if any, is taken over")),
		func(ctx context.Context, in *taskInput[types.Activate]) (*body[types.Activated], error) {
			v, took, err := s.svc.Activate(ctx, actor(ctx), in.ref(), in.Body.Label, in.Body.URL, in.Body.Replaces)
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.Activated{TaskSession: toTaskSession(v)}
			if took != nil {
				t := toTaskSession(*took)
				res.TookOver = &t
			}
			return out(res), nil
		})

	huma.Register(a, taskOp("list-task-people", http.MethodGet, "/people",
		"Who is involved in the task: its driver, owners of steps still to do, whom open questions are for, members in a session on it, and anyone who changed it"),
		func(ctx context.Context, in *taskPath) (*body[types.TaskPeople], error) {
			ps, err := s.svc.TaskPeople(ctx, actor(ctx), in.ref())
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.TaskPeople{People: make([]types.TaskPerson, 0, len(ps))}
			for _, p := range ps {
				res.People = append(res.People, types.TaskPerson{Handle: p.Handle, Driver: p.Driver, OpenSteps: p.OpenSteps,
					Asked: p.Asked, AskedToLook: p.AskedToLook, InSession: p.InSession, Changes: p.Changes, LastChangeAt: p.LastChangeAt})
			}
			return out(res), nil
		})

	huma.Register(a, taskOp("list-task-sessions", http.MethodGet, "/sessions", "The task's live task sessions"),
		func(ctx context.Context, in *taskPath) (*body[types.TaskSessions], error) {
			vs, err := s.svc.TaskSessions(ctx, actor(ctx), in.ref())
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.TaskSessions{Sessions: []types.TaskSession{}}
			for _, v := range vs {
				res.Sessions = append(res.Sessions, toTaskSession(v))
			}
			return out(res), nil
		})

	huma.Register(a, huma.Operation{OperationID: "list-my-task-sessions", Method: http.MethodGet, Path: Prefix + "/me/sessions",
		Summary: "Your live task sessions across every task (koll session list), with the steps each holds running", Tags: []string{"sessions"}},
		func(ctx context.Context, _ *struct{}) (*body[types.TaskSessions], error) {
			vs, err := s.svc.MemberSessions(ctx, actor(ctx))
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.TaskSessions{Sessions: []types.TaskSession{}}
			for _, v := range vs {
				res.Sessions = append(res.Sessions, toTaskSession(v))
			}
			return out(res), nil
		})

	huma.Register(a, sessionOp("get-task-session", http.MethodGet, "",
		"A task session, live or ended: yours, or one on a board you are on"),
		func(ctx context.Context, in *idPath) (*body[types.TaskSession], error) {
			v, err := s.svc.TaskSessionByID(ctx, actor(ctx), in.ID)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toTaskSession(v)), nil
		})

	huma.Register(a, sessionOp("deactivate-task-session", http.MethodPost, "/deactivate",
		"End one of your task sessions (koll session end); refused while it holds running steps"),
		func(ctx context.Context, in *idPath) (*body[types.TaskSession], error) {
			v, err := s.svc.Deactivate(ctx, actor(ctx), in.ID)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toTaskSession(v)), nil
		})

	huma.Register(a, sessionOp("end-task-session", http.MethodPost, "/end",
		"End a task session: its member, or a human on its task's board, may; the steps it holds stay claimed"),
		func(ctx context.Context, in *idPath) (*body[types.TaskSession], error) {
			v, err := s.svc.EndTaskSession(ctx, actor(ctx), in.ID)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toTaskSession(v)), nil
		})
}
