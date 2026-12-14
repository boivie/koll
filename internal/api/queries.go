package api

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
)

func meOp(id, method, path, summary string) huma.Operation {
	return huma.Operation{OperationID: id, Method: method, Path: Prefix + "/me" + path, Summary: summary, Tags: []string{"queries"}}
}

func itemPath(board, task, step string) string {
	p := board + "/" + task
	if step != "" {
		p += "/" + step
	}
	return p
}

func toQueue(items []domain.QueueItem) types.Queue {
	out := types.Queue{Items: []types.QueueItem{}}
	for _, it := range items {
		title := it.StepTitle
		if it.Step == "" {
			title = it.TaskTitle
		}
		out.Items = append(out.Items, types.QueueItem{
			Kind: it.Kind, Path: itemPath(it.Board, it.Task, it.Step), Task: itemPath(it.Board, it.Task, ""),
			TaskTitle: it.TaskTitle, Title: title, Reason: it.Reason, Due: it.Due, Overdue: it.Overdue, Since: it.Since,
			StepKind: it.StepKind, Owner: it.Owner, AskedBy: it.AskedBy, Prompt: it.Prompt, WaitID: it.WaitID,
			AttentionID: it.AttentionID, AttentionKind: it.AttentionKind, AttentionText: it.AttentionText,
			Session: it.Session, ThisSession: it.ThisSession, GroupTitle: it.GroupTitle,
		})
		if it.Group != "" {
			out.Items[len(out.Items)-1].Group = itemPath(it.Board, it.Task, it.Group)
		}
		if r := it.Round; r != nil {
			last := &out.Items[len(out.Items)-1]
			last.Round = &types.Round{Gate: itemPath(it.Board, it.Task, r.Gate), Number: r.Number}
			last.PushedBack = &types.PushedBack{By: r.By, At: r.At, Note: r.Note, CommentID: r.CommentID}
		}
	}
	return out
}

func toWaiting(items []domain.WaitingItem) types.Waiting {
	out := types.Waiting{Items: []types.WaitingItem{}}
	for _, it := range items {
		out.Items = append(out.Items, types.WaitingItem{
			Kind: it.Kind, Path: itemPath(it.Board, it.Task, it.Step), Task: itemPath(it.Board, it.Task, ""),
			TaskTitle: it.TaskTitle, Title: it.StepTitle, Due: it.Due, Overdue: it.Overdue, Since: it.Since,
			WaitID: it.WaitID, WaitingOn: it.WaitingOn, Until: it.Until, To: it.To, AskedBy: it.AskedBy, ClaimedBy: it.ClaimedBy,
			Owner: it.Owner, StepKind: it.StepKind, StartedAt: it.StartedAt, LookDue: it.LookDue,
		})
		if len(it.Params) > 0 {
			out.Items[len(out.Items)-1].Params = toParamTypes(it.Params)
		}
	}
	return out
}

func toEntry(h domain.HistoryView) types.HistoryEntry {
	data := h.Data
	if data == nil {
		data = map[string]any{}
	}
	return types.HistoryEntry{
		ID: h.ID, At: h.At, Kind: h.Kind, Actor: h.Actor, ActorKind: h.ActorKind, Step: h.Step, Text: h.Text,
		Reason: h.Reason, HumanOwnedByAgent: h.HumanOwnedByAgent, Data: data,
	}
}

func toTurn(taskPath string, t *domain.Turn) *types.Turn {
	if t == nil {
		return nil
	}
	out := &types.Turn{Needs: []types.TurnNeed{}, Running: []types.TurnRunning{}, Waiting: []types.TurnWaiting{}, Unattended: t.Unattended, Why: t.Why}
	for _, n := range t.Needs {
		out.Needs = append(out.Needs, types.TurnNeed{Who: n.Who, Count: n.Count})
	}
	for _, r := range t.Running {
		out.Running = append(out.Running, types.TurnRunning{Step: taskPath + "/" + r.Step, Member: r.Member, Since: r.Since})
	}
	for _, w := range t.Waiting {
		out.Waiting = append(out.Waiting, types.TurnWaiting{Step: taskPath + "/" + w.Step, StepKind: w.StepKind,
			WaitingOn: w.WaitingOn, Owner: w.Owner, Until: w.Until, Due: w.Due})
	}
	return out
}

func (s *server) registerQueries(a huma.API) {
	queue := func(ctx context.Context, _ *struct{}) (*body[types.Queue], error) {
		items, err := s.svc.Queue(ctx, actor(ctx))
		if err != nil {
			return nil, s.fail(err)
		}
		q := toQueue(items)
		q.Session = callerSession(ctx)
		return out(q), nil
	}
	huma.Register(a, meOp("get-next", http.MethodGet, "/next",
		"What is your turn now across your boards: steps you hold, ready steps for you, asks for you and your Attention items"), queue)
	huma.Register(a, meOp("get-needs", http.MethodGet, "/needs",
		"Needs me: the same queue as /me/next, under the web UI's name"), queue)

	huma.Register(a, meOp("get-waiting", http.MethodGet, "/waiting",
		"What is in flight outside your hands: wait steps and timers waiting, asks for others, steps others hold"),
		func(ctx context.Context, in *struct {
			Mine bool `query:"mine" doc:"Only the waiting wait steps you own: what a watcher reads when it starts."`
		}) (*body[types.Waiting], error) {
			items, err := s.svc.Waiting(ctx, actor(ctx), in.Mine)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toWaiting(items)), nil
		})

	huma.Register(a, meOp("get-since", http.MethodGet, "/since",
		"What changed on your boards since you last marked it seen, grouped by task"),
		func(ctx context.Context, in *struct {
			Limit int `query:"limit" minimum:"0" maximum:"1000" doc:"How many entries to read at most (default 200); the page may show fewer, since your own changes are left out."`
		}) (*body[types.Since], error) {
			v, err := s.svc.Since(ctx, actor(ctx), in.Limit)
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.Since{Cursor: v.Cursor, LastID: v.LastID, More: v.More, Tasks: []types.TaskEntries{}}
			for _, t := range v.Tasks {
				te := types.TaskEntries{Task: t.Board + "/" + t.Task, Title: t.TaskTitle, Entries: []types.HistoryEntry{}}
				for _, e := range t.Entries {
					te.Entries = append(te.Entries, toEntry(e))
				}
				res.Tasks = append(res.Tasks, te)
			}
			return out(res), nil
		})

	huma.Register(a, meOp("mark-since-seen", http.MethodPost, "/since/seen",
		"Mark what you were shown as seen, up to its last_id: the next /me/since starts after it"),
		func(ctx context.Context, in *struct{ Body types.MarkSeen }) (*body[types.SinceCursor], error) {
			c, err := s.svc.MarkSeen(ctx, actor(ctx), in.Body.UpTo)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(types.SinceCursor{Cursor: c}), nil
		})

	huma.Register(a, huma.Operation{
		OperationID: "list-board-tasks", Method: http.MethodGet, Path: Prefix + "/boards/{board}/tasks",
		Summary: "A board's tasks: active ones with whose turn each is, then on-hold, then finished ones", Tags: []string{"boards"},
	}, func(ctx context.Context, in *boardPath) (*body[types.BoardTasks], error) {
		v, err := s.svc.BoardTasks(ctx, actor(ctx), in.Board)
		if err != nil {
			return nil, s.fail(err)
		}
		bm, err := s.svc.BoardFor(ctx, actor(ctx), in.Board)
		if err != nil {
			return nil, s.fail(err)
		}
		res := types.BoardTasks{Board: v.Board.Slug, Name: v.Board.Name, Members: toBoard(bm.Board, bm.Members).Members, Tasks: []types.BoardTask{}}
		if res.Members == nil {
			res.Members = []types.MemberRef{}
		}
		for _, bt := range v.Tasks {
			t := bt.Task
			path := v.Board.Slug + "/" + t.Slug
			res.Tasks = append(res.Tasks, types.BoardTask{
				Path: path, Title: t.Title, State: t.State, Driver: bt.Driver, Due: t.Due, Overdue: bt.Overdue,
				Summary: t.Summary, UpdatedAt: t.UpdatedAt, Turn: toTurn(path, bt.Turn),
				Progress: types.Progress{Done: bt.Progress.Done, Total: bt.Progress.Total},
			})
		}
		return out(res), nil
	})

	huma.Register(a, taskOp("get-task-time", http.MethodGet, "/time", "Where a task's time went: work, asks, the world, queues"),
		func(ctx context.Context, in *taskPath) (*body[types.TaskTime], error) {
			v, err := s.svc.TaskTime(ctx, actor(ctx), domain.TaskRef{Board: in.Board, Task: in.Task})
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toTaskTime(v)), nil
		})

	huma.Register(a, taskOp("get-task-history", http.MethodGet, "/history", "A page of a task's activity log, oldest first"),
		func(ctx context.Context, in *struct {
			Board  string `path:"board"`
			Task   string `path:"task"`
			Before int64  `query:"before" minimum:"0" doc:"Only entries older than this id: the before of the previous page."`
			Limit  int    `query:"limit" minimum:"0" maximum:"500" doc:"How many entries (default 50)."`
		}) (*body[types.TaskHistory], error) {
			v, err := s.svc.TaskHistory(ctx, actor(ctx), domain.TaskRef{Board: in.Board, Task: in.Task}, in.Before, in.Limit)
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.TaskHistory{Task: v.Board.Slug + "/" + v.Task.Slug, Title: v.Task.Title, Entries: []types.HistoryEntry{}, Before: v.Before}
			for _, e := range v.Entries {
				res.Entries = append(res.Entries, toEntry(e))
			}
			return out(res), nil
		})
}

func toTaskTime(v domain.TaskTimeView) types.TaskTime {
	path := v.Board.Slug + "/" + v.Task.Slug
	tl := v.Timeline
	step := func(id int64, round int) types.TimeStep {
		st := v.Steps[id]
		return types.TimeStep{Path: path + "/" + st.Slug, Title: st.Title, Round: round}
	}
	secs := func(k string) int64 { return int64(tl.Totals[k] / time.Second) }
	res := types.TaskTime{
		Task: path, From: tl.From, To: tl.To, Ended: tl.Ended, Segments: []types.TimeSegment{}, Queued: []types.QueuedStep{},
		Totals: types.TimeTotals{
			Work: secs(domain.TimeWork), Ask: secs(domain.TimeAsk), World: secs(domain.TimeWorld),
			Queue: secs(domain.TimeQueue), Nothing: secs(domain.TimeNothing),
		},
	}
	for _, sg := range tl.Segments {
		ts := types.TimeSegment{Kind: sg.Kind, From: sg.From, To: sg.To, Steps: []types.TimeStep{}}
		for _, x := range sg.Steps {
			if _, ok := v.Steps[x.ID]; ok {
				ts.Steps = append(ts.Steps, step(x.ID, x.Round))
			}
		}
		res.Segments = append(res.Segments, ts)
	}
	ids := make([]int64, 0, len(tl.ReadySince))
	for id := range tl.ReadySince {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		res.Queued = append(res.Queued, types.QueuedStep{Path: step(id, 0).Path, Since: tl.ReadySince[id]})
	}
	return res
}
