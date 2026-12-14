package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
)

type taskPath struct {
	Board string `path:"board" doc:"The board's slug."`
	Task  string `path:"task" doc:"The task's slug."`
}

func (p taskPath) ref() domain.TaskRef { return domain.TaskRef{Board: p.Board, Task: p.Task} }

type stepPath struct {
	Board string `path:"board" doc:"The board's slug."`
	Task  string `path:"task" doc:"The task's slug."`
	Step  string `path:"step" doc:"The step's slug."`
}

func (p stepPath) ref() domain.SectionRef {
	return domain.SectionRef{Board: p.Board, Task: p.Task, Name: p.Step}
}

// Huma reads path parameters only from the input struct's own fields, not
// from an embedded struct, so inputs with a body spell the path out.

type taskInput[T any] struct {
	Board string `path:"board" doc:"The board's slug."`
	Task  string `path:"task" doc:"The task's slug."`
	Body  T
}

func (p *taskInput[T]) ref() domain.TaskRef { return domain.TaskRef{Board: p.Board, Task: p.Task} }

type stepInput[T any] struct {
	Board string `path:"board" doc:"The board's slug."`
	Task  string `path:"task" doc:"The task's slug."`
	Step  string `path:"step" doc:"The step's slug."`
	Body  T
}

func (p *stepInput[T]) ref() domain.SectionRef {
	return domain.SectionRef{Board: p.Board, Task: p.Task, Name: p.Step}
}

type sectionInput[T any] struct {
	Board   string `path:"board" doc:"The board's slug."`
	Task    string `path:"task" doc:"The task's slug."`
	Section string `path:"section" doc:"The section's slug."`
	Body    T
}

func (p *sectionInput[T]) ref() domain.SectionRef {
	return domain.SectionRef{Board: p.Board, Task: p.Task, Name: p.Section}
}

type groupPath struct {
	Board string `path:"board" doc:"The board's slug."`
	Task  string `path:"task" doc:"The task's slug."`
	Group string `path:"group" doc:"The group's slug."`
}

func (p *groupPath) ref() domain.SectionRef {
	return domain.SectionRef{Board: p.Board, Task: p.Task, Name: p.Group}
}

type groupInput[T any] struct {
	Board string `path:"board" doc:"The board's slug."`
	Task  string `path:"task" doc:"The task's slug."`
	Group string `path:"group" doc:"The group's slug."`
	Body  T
}

func (p *groupInput[T]) ref() domain.SectionRef {
	return domain.SectionRef{Board: p.Board, Task: p.Task, Name: p.Group}
}

const taskBase = Prefix + "/boards/{board}/tasks/{task}"

func taskOp(id, method, path, summary string) huma.Operation {
	return huma.Operation{OperationID: id, Method: method, Path: taskBase + path, Summary: summary, Tags: []string{"tasks"}}
}

func toTask(v domain.TaskView) types.Task {
	path := v.Board.Slug + "/" + v.Task.Slug
	t := v.Task
	out := types.Task{
		Path: path, Board: v.Board.Slug, Slug: t.Slug, Title: t.Title, Description: t.Description,
		Summary: t.Summary, State: t.State, StateReason: t.StateReason, Driver: v.Driver, Due: t.Due,
		Version: t.Version, CreatedBy: v.CreatedBy, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
		Decisions: []types.Decision{}, Sections: []types.Section{}, Unattended: t.Unattended,
		Attention: []types.Attention{}, Comments: []types.Comment{}, Artifacts: toArtifacts(v.Artifacts),
	}
	for _, c := range v.Comments {
		out.Comments = append(out.Comments, toComment(path, c))
	}
	for _, at := range v.Attention {
		a := types.Attention{ID: at.ID, Member: at.Member, Reason: at.ReasonKind, ReasonText: at.ReasonText, CreatedAt: at.CreatedAt}
		if at.Step != "" {
			a.Step = path + "/" + at.Step
		}
		out.Attention = append(out.Attention, a)
	}
	for _, d := range v.Decisions {
		out.Decisions = append(out.Decisions, types.Decision{Key: d.Key, Value: d.Value, UpdatedBy: d.UpdatedBy, UpdatedAt: d.UpdatedAt})
	}
	out.Turns = []types.TurnLine{}
	for _, tl := range v.Turns {
		out.Turns = append(out.Turns, toTurnLine(path, tl))
	}
	for _, x := range v.Sections {
		sec := types.Section{Path: path + "/" + x.Slug, Slug: x.Slug, Title: x.Title, Steps: []types.StepSummary{}, Groups: []types.Group{}}
		for _, st := range x.Steps {
			sec.Steps = append(sec.Steps, toStepSummary(path, st))
		}
		for _, g := range x.Groups {
			sec.Groups = append(sec.Groups, toGroup(path, g))
		}
		out.Sections = append(out.Sections, sec)
	}
	return out
}

// paths turns slugs of a task's steps into their paths.
func paths(taskPath string, slugs []string) []string {
	out := []string{}
	for _, sl := range slugs {
		out = append(out, taskPath+"/"+sl)
	}
	return out
}

func toGroup(taskPath string, g domain.GroupView) types.Group {
	return types.Group{
		Path: taskPath + "/" + g.Group.Slug, Slug: g.Group.Slug, Title: g.Group.Title, Description: g.Group.Description,
		Section: g.Section, State: g.State, Progress: types.Progress{Done: g.Progress.Done, Total: g.Progress.Total},
		Steps: paths(taskPath, g.Steps), Current: paths(taskPath, g.Current), Rounds: g.Rounds,
		After: paths(taskPath, g.After), Version: g.Group.Version,
	}
}

func toGroupDetail(d domain.GroupDetail) types.GroupDetail {
	taskPath := d.Board.Slug + "/" + d.Task.Slug
	out := types.GroupDetail{
		Group: toGroup(taskPath, d.Group), Task: taskPath, TaskTitle: d.Task.Title, TaskState: d.Task.State,
		After: []types.StepSummary{}, Steps: []types.StepSummary{}, Turns: []types.TurnLine{},
	}
	for _, a := range d.After {
		out.After = append(out.After, toStepSummary(taskPath, a))
	}
	for _, st := range d.Steps {
		out.Steps = append(out.Steps, toStepSummary(taskPath, st))
	}
	for _, tl := range d.Turns {
		out.Turns = append(out.Turns, toTurnLine(taskPath, tl))
	}
	return out
}

func toTurnLine(path string, tl domain.TurnView) types.TurnLine {
	return types.TurnLine{Gate: path + "/" + tl.Gate, GateTitle: tl.GateTitle, Number: tl.Number,
		By: tl.By, At: tl.At, Note: tl.Note, CommentID: tl.CommentID, Before: path + "/" + tl.Before}
}

func toStepSummary(taskPath string, v domain.StepView) types.StepSummary {
	st := v.Step
	out := types.StepSummary{
		Path: taskPath + "/" + st.Slug, Slug: st.Slug, Title: st.Title, Section: v.Section, Group: v.Group, Kind: st.Kind, State: st.State,
		Ready: st.Ready, Owner: v.Owner, Due: st.Due, Overdue: v.Overdue, Timing: toTiming(v), ClaimedBy: v.ClaimedBy, ClaimedAt: st.ClaimedAt,
		FinishedBy: v.FinishedBy, FinishedAt: st.FinishedAt, After: []string{}, Fields: toFields(v.Fields), Params: toParamTypes(v.Params),
		Version: st.Version,
	}
	if v.Wait != nil {
		w := toWait(*v.Wait)
		// The compact list stays compact: a prompt can be a phone script.
		w.Prompt, w.Note = "", ""
		out.Wait = &w
	}
	for _, a := range v.After {
		out.After = append(out.After, taskPath+"/"+a)
	}
	g := toGate(taskPath, v)
	out.Round, out.PushedBack, out.Held, out.Pushbacks, out.Instead = g.round, g.pushedBack, v.Held, g.pushbacks, g.instead
	for _, r := range toReworkTypes(v.Rework) {
		// The compact list stays compact: a rework step's description
		// is read on the gate.
		r.Description = ""
		out.Rework = append(out.Rework, r)
	}
	return out
}

// gate is what pushback left on a step, as the API names it.
type gate struct {
	round      *types.Round
	pushedBack *types.PushedBack
	pushbacks  []types.Pushback
	instead    []string
}

func toGate(taskPath string, v domain.StepView) gate {
	var out gate
	if r := v.Round; r != nil {
		out.round = &types.Round{Gate: taskPath + "/" + r.Gate, Number: r.Number, Over: r.Over}
		out.pushedBack = &types.PushedBack{By: r.By, At: r.At, Note: r.Note, CommentID: r.CommentID}
	}
	for _, p := range v.Pushbacks {
		tp := types.Pushback{Number: p.Number, TurnStartedAt: p.TurnStartedAt, PushedBackAt: p.PushedBackAt,
			PushedBackBy: p.PushedBackBy, Note: p.Note, Key: p.Key, CommentID: p.CommentID, Steps: []string{}, RoundOver: p.RoundOver}
		for _, sl := range p.Steps {
			tp.Steps = append(tp.Steps, taskPath+"/"+sl)
		}
		out.pushbacks = append(out.pushbacks, tp)
	}
	for _, sl := range v.Instead {
		out.instead = append(out.instead, taskPath+"/"+sl)
	}
	return out
}

func toFields(fs []domain.FieldView) []types.Field {
	out := []types.Field{}
	for _, f := range fs {
		out = append(out, types.Field{Key: f.Key, Label: f.Label, Required: f.Required, Value: f.Value, FilledBy: f.FilledBy, FilledAt: f.FilledAt})
	}
	return out
}

func toStep(d domain.StepDetail) types.Step {
	taskPath := d.Board.Slug + "/" + d.Task.Slug
	v, st := d.Step, d.Step.Step
	out := types.Step{
		Path: taskPath + "/" + st.Slug, Slug: st.Slug, Title: st.Title, Task: taskPath, TaskTitle: d.Task.Title,
		TaskState: d.Task.State, Section: v.Section, Kind: st.Kind, State: st.State, Ready: st.Ready, Owner: v.Owner, Due: st.Due,
		Overdue: v.Overdue, Timing: toTiming(v),
		ClaimedBy: v.ClaimedBy, ClaimedAt: st.ClaimedAt, FinishedBy: v.FinishedBy, FinishedAt: st.FinishedAt,
		DropReason: st.DropReason, Description: st.Description,
		After: []types.StepSummary{}, Fields: toFields(v.Fields), Params: toParamTypes(v.Params), Version: st.Version, CreatedBy: v.CreatedBy,
		CreatedAt: st.CreatedAt, UpdatedAt: st.UpdatedAt, PastWaits: []types.Wait{}, Artifacts: toArtifacts(d.Artifacts),
		GroupFields: []types.GroupField{},
	}
	if d.Group != nil {
		g := toGroup(taskPath, *d.Group)
		out.Group = &g
	}
	for _, f := range d.GroupFields {
		out.GroupFields = append(out.GroupFields, types.GroupField{Step: taskPath + "/" + f.Step, Key: f.Key, Label: f.Label,
			Value: *f.Value, FilledBy: f.FilledBy, FilledAt: f.FilledAt})
	}
	for _, w := range d.Waits {
		tw := toWait(w)
		if w.ResolvedAt == nil {
			out.Wait = &tw
		} else {
			out.PastWaits = append(out.PastWaits, tw)
		}
	}
	for _, a := range d.After {
		out.After = append(out.After, toStepSummary(taskPath, a))
	}
	out.Rework = toReworkTypes(v.Rework)
	g := toGate(taskPath, v)
	out.Round, out.PushedBack, out.Held, out.Pushbacks, out.Instead = g.round, g.pushedBack, v.Held, g.pushbacks, g.instead
	return out
}

func toReworkTypes(in []domain.ReworkStep) []types.ReworkStep {
	var out []types.ReworkStep
	for _, r := range in {
		fields := make([]types.FieldDef, len(r.Fields))
		for i, f := range r.Fields {
			fields[i] = types.FieldDef{Key: f.Key, Label: f.Label, Optional: f.Optional}
		}
		rs := types.ReworkStep{Slug: r.Slug, Title: r.Title, Description: r.Description, Owner: r.Owner,
			Fields: fields, Kind: r.Kind, Within: r.Within, Every: r.Every, For: r.For}
		if len(r.Params) > 0 {
			rs.Params = toParamTypes(r.Params)
		}
		out = append(out, rs)
	}
	return out
}

func toReworkSteps(in []types.ReworkStep) []domain.ReworkStep {
	out := make([]domain.ReworkStep, len(in))
	for i, r := range in {
		fields := make([]domain.DocField, len(r.Fields))
		for j, f := range r.Fields {
			fields[j] = domain.DocField{Key: f.Key, Label: f.Label, Optional: f.Optional}
		}
		out[i] = domain.ReworkStep{Slug: r.Slug, Title: r.Title, Description: r.Description, Owner: r.Owner,
			Fields: fields, Params: toParams(r.Params), Kind: r.Kind, Within: r.Within, Every: r.Every, For: r.For}
	}
	return out
}

// toParamTypes answers params as the API gives them: a list, empty for none.
func toParamTypes(in domain.Params) []types.Param {
	out := make([]types.Param, len(in))
	for i, p := range in {
		out[i] = types.Param{Key: p.Key, Value: p.Value}
	}
	return out
}

func toParams(in []types.Param) domain.Params {
	if len(in) == 0 {
		return nil
	}
	out := make(domain.Params, len(in))
	for i, p := range in {
		out[i] = domain.Param{Key: p.Key, Value: p.Value}
	}
	return out
}

// toTiming answers a step's times as the API names them: the duration a
// timer's due is counted by is its for, a wait step's its within.
func toTiming(v domain.StepView) types.Timing {
	st := v.Step
	out := types.Timing{StartedAt: st.StartedAt, Every: st.Every}
	if st.Kind == domain.StepKindTimer {
		out.For = st.Within
	} else {
		out.Within = st.Within
	}
	return out
}

func toWait(w domain.WaitView) types.Wait {
	out := types.Wait{
		ID: w.ID, Flavor: w.Flavor, To: w.To, WaitingOn: w.WaitingOn, Until: w.Until, Answer: w.Answer, Due: w.Due,
		CreatedBy: w.CreatedBy, CreatedAt: w.CreatedAt, ResolvedAt: w.ResolvedAt, ResolvedBy: w.ResolvedBy,
		Turn: w.Turn, Look: w.Look, DueBefore: w.DueBefore, DueMoved: w.DueMoved,
	}
	if w.Flavor == domain.FlavorAsk {
		out.Prompt = w.Prompt
	} else {
		out.Note = w.Prompt
	}
	return out
}

func toComment(taskPath string, c domain.CommentView) types.Comment {
	out := types.Comment{
		ID: c.ID, Task: taskPath, Author: c.Author, Body: c.Body, CreatedAt: c.CreatedAt,
		Mentioned: c.Mentioned, Ignored: c.Ignored, Steered: c.Steered, Asked: c.Asked,
	}
	if c.Step != "" {
		out.Step = taskPath + "/" + c.Step
	}
	return out
}

func toWaitSpec(w *types.WaitStep) *domain.WaitSpec {
	if w == nil {
		return nil
	}
	return &domain.WaitSpec{On: w.WaitingOn, Until: w.Until, Due: w.Due, Owner: w.Owner, Note: w.Note, Params: toParams(w.Params)}
}

func toFieldDefs(in []types.FieldDef) []domain.FieldDef {
	out := make([]domain.FieldDef, len(in))
	for i, f := range in {
		out[i] = domain.FieldDef{Key: f.Key, Label: f.Label, Optional: f.Optional}
	}
	return out
}

// task answers the task after a command on it: commands answer the state they
// left behind, so a client needs no second request to see it.
func (s *server) task(ctx context.Context, ref domain.TaskRef, err error) (*body[types.Task], error) {
	if err != nil {
		return nil, s.fail(err)
	}
	v, err := s.svc.TaskView(ctx, actor(ctx), ref)
	if err != nil {
		return nil, s.fail(err)
	}
	return out(toTask(v)), nil
}

// section answers a section after a command on it.
func (s *server) section(ctx context.Context, ref domain.SectionRef, err error) (*body[types.Section], error) {
	if err != nil {
		return nil, s.fail(err)
	}
	t, err := s.task(ctx, domain.TaskRef{Board: ref.Board, Task: ref.Task}, nil)
	if err != nil {
		return nil, err
	}
	for _, sec := range t.Body.Sections {
		if sec.Slug == ref.Name {
			return out(sec), nil
		}
	}
	return nil, s.fail(domain.Errorf(domain.CodeNotFound, "task %s/%s has no section %q", ref.Board, ref.Task, ref.Name))
}

// group answers a group, after a command on it or on its own.
func (s *server) group(ctx context.Context, ref domain.SectionRef, err error) (*body[types.GroupDetail], error) {
	if err != nil {
		return nil, s.fail(err)
	}
	d, err := s.svc.GroupDetail(ctx, actor(ctx), ref)
	if err != nil {
		return nil, s.fail(err)
	}
	return out(toGroupDetail(d)), nil
}

func (s *server) step(ctx context.Context, ref domain.SectionRef, err error) (*body[types.Step], error) {
	if err != nil {
		return nil, s.fail(err)
	}
	d, err := s.svc.StepDetail(ctx, actor(ctx), ref)
	if err != nil {
		return nil, s.fail(err)
	}
	return out(toStep(d)), nil
}

func (s *server) registerTasks(a huma.API) {
	huma.Register(a, huma.Operation{
		OperationID: "resolve-ref", Method: http.MethodGet, Path: Prefix + "/resolve",
		Summary: "Turn a reference, full or without the board, into its full path", Tags: []string{"tasks"},
	}, func(ctx context.Context, in *struct {
		Ref  string `query:"ref" required:"true" doc:"board/task, board/task/step, or the same without the board."`
		Kind string `query:"kind" enum:"task,step,section,group,any" default:"any"`
	}) (*body[types.Resolved], error) {
		r, err := s.svc.Resolve(ctx, actor(ctx), in.Ref, in.Kind)
		if err != nil {
			return nil, s.fail(err)
		}
		return out(types.Resolved{Kind: r.Kind, Path: r.Path(), Board: r.Board, Task: r.Task, Name: r.Name}), nil
	})

	huma.Register(a, taskOp("get-task", http.MethodGet, "", "Task-level inspect: the brief, sections and a compact step list"),
		func(ctx context.Context, in *taskPath) (*body[types.Task], error) {
			return s.task(ctx, in.ref(), nil)
		})

	huma.Register(a, taskOp("update-task", http.MethodPatch, "", "Change a task's title, description or due"),
		func(ctx context.Context, in *taskInput[types.UpdateTask]) (*body[types.Task], error) {
			b := in.Body
			err := s.svc.EditTask(ctx, actor(ctx), in.ref(), domain.TaskEdit{Version: b.Version, Title: b.Title, Description: b.Description, Due: b.Due})
			return s.task(ctx, in.ref(), err)
		})

	huma.Register(a, taskOp("set-summary", http.MethodPut, "/summary", "Set a task's status summary"),
		func(ctx context.Context, in *taskInput[types.SetSummary]) (*body[types.Task], error) {
			return s.task(ctx, in.ref(), s.svc.SetSummary(ctx, actor(ctx), in.ref(), in.Body.Version, in.Body.Summary))
		})

	huma.Register(a, taskOp("set-task-state", http.MethodPost, "/state", "Put a task on hold, make it active, mark it done or abandon it"),
		func(ctx context.Context, in *taskInput[types.SetTaskState]) (*body[types.Task], error) {
			return s.task(ctx, in.ref(), s.svc.SetTaskState(ctx, actor(ctx), in.ref(), in.Body.State, in.Body.Reason, in.Body.At))
		})

	huma.Register(a, taskOp("set-decision", http.MethodPut, "/decisions/{key}", "Set one of a task's Decisions"),
		func(ctx context.Context, in *struct {
			Board string `path:"board"`
			Task  string `path:"task"`
			Key   string `path:"key"`
			Body  types.SetDecision
		}) (*body[types.Task], error) {
			ref := domain.TaskRef{Board: in.Board, Task: in.Task}
			return s.task(ctx, ref, s.svc.SetDecision(ctx, actor(ctx), ref, in.Key, in.Body.Value, in.Body.Reason))
		})

	huma.Register(a, taskOp("unset-decision", http.MethodDelete, "/decisions/{key}", "Remove one of a task's Decisions"),
		func(ctx context.Context, in *struct {
			Board  string `path:"board"`
			Task   string `path:"task"`
			Key    string `path:"key"`
			Reason string `query:"reason" doc:"Required from agents."`
		}) (*body[types.Task], error) {
			ref := domain.TaskRef{Board: in.Board, Task: in.Task}
			return s.task(ctx, ref, s.svc.UnsetDecision(ctx, actor(ctx), ref, in.Key, in.Reason))
		})

	// Sections

	huma.Register(a, created(taskOp("create-section", http.MethodPost, "/sections", "Add a section to a task's plan")),
		func(ctx context.Context, in *taskInput[types.CreateSection]) (*body[types.Section], error) {
			b := in.Body
			sl, err := s.svc.AddSection(ctx, actor(ctx), in.ref(), domain.NewSection{Title: b.Title, Slug: b.Slug, Position: b.Position, Reason: b.Reason})
			return s.section(ctx, domain.SectionRef{Board: in.Board, Task: in.Task, Name: sl}, err)
		})

	huma.Register(a, taskOp("update-section", http.MethodPatch, "/sections/{section}", "Rename a section"),
		func(ctx context.Context, in *sectionInput[types.UpdateSection]) (*body[types.Section], error) {
			return s.section(ctx, in.ref(), s.svc.RenameSection(ctx, actor(ctx), in.ref(), in.Body.Title, in.Body.Reason))
		})

	huma.Register(a, taskOp("move-section", http.MethodPost, "/sections/{section}/move", "Move a section"),
		func(ctx context.Context, in *sectionInput[types.MoveSection]) (*body[types.Section], error) {
			return s.section(ctx, in.ref(), s.svc.MoveSection(ctx, actor(ctx), in.ref(), in.Body.Position, in.Body.Reason))
		})

	huma.Register(a, taskOp("delete-section", http.MethodDelete, "/sections/{section}", "Delete a section, moving its steps to another"),
		func(ctx context.Context, in *struct {
			Board       string `path:"board"`
			Task        string `path:"task"`
			Section     string `path:"section"`
			MoveStepsTo string `query:"move_steps_to" doc:"The section the steps go to; required when the section has steps."`
			Reason      string `query:"reason" doc:"Required from agents."`
		}) (*body[types.Task], error) {
			ref := domain.SectionRef{Board: in.Board, Task: in.Task, Name: in.Section}
			return s.task(ctx, domain.TaskRef{Board: ref.Board, Task: ref.Task}, s.svc.DeleteSection(ctx, actor(ctx), ref, in.MoveStepsTo, in.Reason))
		})

	// Groups

	huma.Register(a, taskOp("get-group", http.MethodGet, "/groups/{group}", "Group-level inspect: the group's description, what it comes after, and its steps in full"),
		func(ctx context.Context, in *groupPath) (*body[types.GroupDetail], error) {
			return s.group(ctx, in.ref(), nil)
		})

	huma.Register(a, created(taskOp("create-group", http.MethodPost, "/groups", "Wrap a run of a section's steps in a new group")),
		func(ctx context.Context, in *taskInput[types.CreateGroup]) (*body[types.GroupDetail], error) {
			b := in.Body
			sl, err := s.svc.WrapGroup(ctx, actor(ctx), in.ref(), domain.NewGroup{
				Title: b.Title, Slug: b.Slug, Description: b.Description, Steps: b.Steps, Reason: b.Reason,
			})
			return s.group(ctx, domain.SectionRef{Board: in.Board, Task: in.Task, Name: sl}, err)
		})

	huma.Register(a, taskOp("update-group", http.MethodPatch, "/groups/{group}", "Change a group's title or description"),
		func(ctx context.Context, in *groupInput[types.UpdateGroup]) (*body[types.GroupDetail], error) {
			b := in.Body
			ref := in.ref()
			return s.group(ctx, ref, s.svc.EditGroup(ctx, actor(ctx), ref, domain.GroupEdit{Version: b.Version, Title: b.Title, Description: b.Description, Reason: b.Reason}))
		})

	// Steps

	huma.Register(a, created(taskOp("create-step", http.MethodPost, "/steps", "Add a step to a task's plan")),
		func(ctx context.Context, in *taskInput[types.CreateStep]) (*body[types.Step], error) {
			b := in.Body
			sl, err := s.svc.AddStep(ctx, actor(ctx), in.ref(), domain.NewStep{
				Title: b.Title, Slug: b.Slug, Section: b.Section, Position: b.Position, After: b.After, Owner: b.Owner,
				Due: b.Due, Description: b.Description, Fields: toFieldDefs(b.Fields),
				Kind: b.Kind, Within: b.Within, Every: b.Every, For: b.For, Until: b.Until, Before: b.Before,
				Rework: toReworkSteps(b.Rework), Params: toParams(b.Params), Reason: b.Reason,
			})
			return s.step(ctx, domain.SectionRef{Board: in.Board, Task: in.Task, Name: sl}, err)
		})

	huma.Register(a, taskOp("get-step", http.MethodGet, "/steps/{step}", "Step-level inspect: the step in full, with the outcomes of the steps it comes after"),
		func(ctx context.Context, in *stepPath) (*body[types.Step], error) {
			return s.step(ctx, in.ref(), nil)
		})

	huma.Register(a, taskOp("update-step", http.MethodPatch, "/steps/{step}", "Change a step"),
		func(ctx context.Context, in *stepInput[types.UpdateStep]) (*body[types.Step], error) {
			b := in.Body
			e := domain.StepEdit{Version: b.Version, Title: b.Title, Description: b.Description, Owner: b.Owner, Due: b.Due, After: b.After,
				Kind: b.Kind, Within: b.Within, Every: b.Every, For: b.For, Until: b.Until, Params: toParams(b.Params), Reason: b.Reason}
			if b.Fields != nil {
				defs := toFieldDefs(*b.Fields)
				e.Fields = &defs
			}
			if b.Rework != nil {
				rework := toReworkSteps(*b.Rework)
				e.Rework = &rework
			}
			return s.step(ctx, in.ref(), s.svc.EditStep(ctx, actor(ctx), in.ref(), e))
		})

	huma.Register(a, taskOp("claim-step", http.MethodPost, "/steps/{step}/claim", "Claim a step: it is running, and yours, until you finish, pause or release it"),
		func(ctx context.Context, in *stepPath) (*body[types.Step], error) {
			return s.step(ctx, in.ref(), s.svc.ClaimStep(ctx, actor(ctx), in.ref()))
		})

	huma.Register(a, taskOp("start-step-now", http.MethodPost, "/steps/{step}/start-now",
		"Claim a step that only timers hold, ending them first: each is completed, then the step is claimed, in one change"),
		func(ctx context.Context, in *stepPath) (*body[types.Step], error) {
			return s.step(ctx, in.ref(), s.svc.ClaimStepNow(ctx, actor(ctx), in.ref()))
		})

	huma.Register(a, taskOp("release-step", http.MethodPost, "/steps/{step}/release", "Give up a claim: the step is open again"),
		func(ctx context.Context, in *stepPath) (*body[types.Step], error) {
			return s.step(ctx, in.ref(), s.svc.ReleaseStep(ctx, actor(ctx), in.ref()))
		})

	huma.Register(a, taskOp("complete-step", http.MethodPost, "/steps/{step}/complete", "Mark a step done, filling fields first; refused while a required field is empty"),
		func(ctx context.Context, in *stepInput[types.CompleteStep]) (*body[types.Step], error) {
			return s.step(ctx, in.ref(), s.svc.CompleteStep(ctx, actor(ctx), in.ref(), in.Body.Fields))
		})

	huma.Register(a, taskOp("set-field", http.MethodPut, "/steps/{step}/fields/{key}", "Fill one of a step's fields, or change a filled one"),
		func(ctx context.Context, in *struct {
			Board string `path:"board"`
			Task  string `path:"task"`
			Step  string `path:"step"`
			Key   string `path:"key"`
			Body  types.SetField
		}) (*body[types.Step], error) {
			ref := domain.SectionRef{Board: in.Board, Task: in.Task, Name: in.Step}
			return s.step(ctx, ref, s.svc.SetField(ctx, actor(ctx), ref, in.Key, in.Body.Value, in.Body.Version))
		})

	huma.Register(a, taskOp("drop-step", http.MethodPost, "/steps/{step}/drop", "Drop a step that is no longer needed"),
		func(ctx context.Context, in *stepInput[types.DropStep]) (*body[types.Step], error) {
			return s.step(ctx, in.ref(), s.svc.DropStepInstead(ctx, actor(ctx), in.ref(), in.Body.Reason, in.Body.Instead))
		})

	huma.Register(a, taskOp("pushback-step", http.MethodPost, "/steps/{step}/pushback",
		"A gate's turn ended in no: record it, then put its prepared rework (or the steps given) in front of it, or hold it for the driver. A key already used changes nothing"),
		func(ctx context.Context, in *stepInput[types.PushbackStep]) (*body[types.PushbackResult], error) {
			b := in.Body
			spec := domain.PushbackSpec{Note: b.Note, Key: b.Key}
			if b.Rework != nil {
				rework := toReworkSteps(*b.Rework)
				spec.Rework = &rework
			}
			r, err := s.svc.Pushback(ctx, actor(ctx), in.ref(), spec)
			if err != nil {
				return nil, s.fail(err)
			}
			steps := r.Steps
			if steps == nil {
				steps = []string{}
			}
			return out(types.PushbackResult{Gate: r.Gate, Number: r.Number, Round: r.Round, Steps: steps, Held: r.Held,
				Driver: r.Driver, CommentID: r.CommentID, Repeated: r.Repeated}), nil
		})

	huma.Register(a, taskOp("reopen-step", http.MethodPost, "/steps/{step}/reopen", "Put a done (humans only) or dropped step back to open"),
		func(ctx context.Context, in *stepInput[types.ReopenStep]) (*body[types.Step], error) {
			return s.step(ctx, in.ref(), s.svc.ReopenStep(ctx, actor(ctx), in.ref(), in.Body.Reason))
		})

	huma.Register(a, taskOp("set-driver", http.MethodPut, "/driver", "Hand a task to another driver"),
		func(ctx context.Context, in *taskInput[types.SetDriver]) (*body[types.Task], error) {
			return s.task(ctx, in.ref(), s.svc.SetDriver(ctx, actor(ctx), in.ref(), in.Body.Driver, in.Body.Reason))
		})

	huma.Register(a, taskOp("ack", http.MethodPost, "/ack", "Clear your open Attention items on a task"),
		func(ctx context.Context, in *taskPath) (*body[types.Task], error) {
			_, err := s.svc.Ack(ctx, actor(ctx), in.ref())
			return s.task(ctx, in.ref(), err)
		})

	huma.Register(a, taskOp("ask-step", http.MethodPost, "/steps/{step}/ask", "Pause a step on a question or request to members: it waits until one of them answers"),
		func(ctx context.Context, in *stepInput[types.AskStep]) (*body[types.Step], error) {
			return s.step(ctx, in.ref(), s.svc.AskStep(ctx, actor(ctx), in.ref(), domain.Ask{To: in.Body.To, Prompt: in.Body.Prompt, Due: in.Body.Due}))
		})

	huma.Register(a, taskOp("answer-step", http.MethodPost, "/steps/{step}/answer", "Answer the ask a step waits on: the step opens again for its owner"),
		func(ctx context.Context, in *stepInput[types.AnswerStep]) (*body[types.Step], error) {
			return s.step(ctx, in.ref(), s.svc.AnswerStep(ctx, actor(ctx), in.ref(), in.Body.Answer))
		})

	huma.Register(a, taskOp("wait-step", http.MethodPost, "/steps/{step}/wait",
		"On a wait step, not yet: it waits until its next look. On a work step, add a wait step in front of it. Answers the step that now waits"),
		func(ctx context.Context, in *stepInput[types.WaitStep]) (*body[types.Step], error) {
			ref := in.ref()
			sl, err := s.svc.WaitStep(ctx, actor(ctx), ref, *toWaitSpec(&in.Body))
			ref.Name = sl
			return s.step(ctx, ref, err)
		})

	huma.Register(a, taskOp("resume-step", http.MethodPost, "/steps/{step}/resume", "End a step's wait early: the step is open again; on a waiting wait step, look now"),
		func(ctx context.Context, in *stepPath) (*body[types.Step], error) {
			return s.step(ctx, in.ref(), s.svc.ResumeStep(ctx, actor(ctx), in.ref()))
		})

	huma.Register(a, created(taskOp("create-comment", http.MethodPost, "/comments", "Comment on a task, optionally about a step; @mentions add members to Attention")),
		func(ctx context.Context, in *taskInput[types.CreateComment]) (*body[types.Comment], error) {
			b := in.Body
			c, err := s.svc.AddComment(ctx, actor(ctx), in.ref(), domain.NewComment{Body: b.Body, Step: b.Step, PauseAsAsk: b.PauseAsAsk})
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toComment(in.Board+"/"+in.Task, c)), nil
		})

	huma.Register(a, taskOp("add-attention", http.MethodPost, "/attention", "Add a member to a task's Attention, optionally about a step"),
		func(ctx context.Context, in *taskInput[types.AddAttention]) (*body[types.Task], error) {
			b := in.Body
			return s.task(ctx, in.ref(), s.svc.AddAttention(ctx, actor(ctx), in.ref(), b.Member, b.Step, b.Reason))
		})

	huma.Register(a, taskOp("move-step", http.MethodPost, "/steps/{step}/move", "Move a step within its section or to another"),
		func(ctx context.Context, in *stepInput[types.MoveStep]) (*body[types.Step], error) {
			b := in.Body
			return s.step(ctx, in.ref(), s.svc.MoveStep(ctx, actor(ctx), in.ref(), domain.StepMove{Section: b.Section, Position: b.Position, Reason: b.Reason}))
		})
}
