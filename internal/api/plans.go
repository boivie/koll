package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
)

// SchemaPath is where the plan document's JSON Schema is served.
const SchemaPath = Prefix + "/schema/plan.json"

// documentBody describes a request whose body is a plan document. The
// handler reads the body itself, YAML or JSON, and the domain checks it
// against the schema, so Huma is told not to (it reads only JSON).
func documentBody() *huma.RequestBody {
	var doc map[string]any
	if err := json.Unmarshal(domain.PlanSchema(), &doc); err != nil {
		panic(fmt.Sprintf("plan schema: %v", err))
	}
	// The schema's own refs (#/$defs/…) mean nothing inside the OpenAPI
	// document, so they are written out in place; none of them is
	// recursive.
	defs, _ := doc["$defs"].(map[string]any)
	delete(doc, "$defs")
	raw, err := json.Marshal(inlineDefs(doc, defs))
	if err != nil {
		panic(fmt.Sprintf("plan schema: %v", err))
	}
	var sch huma.Schema
	if err := json.Unmarshal(raw, &sch); err != nil {
		panic(fmt.Sprintf("plan schema: %v", err))
	}
	return &huma.RequestBody{
		Required:    true,
		Description: "A plan document, YAML or JSON; its schema is at " + SchemaPath + ".",
		Content: map[string]*huma.MediaType{
			"application/json": {Schema: &sch},
			"application/yaml": {Schema: &huma.Schema{Type: "string", Description: "The same document as YAML."}},
		},
	}
}

// inlineDefs replaces each {"$ref": "#/$defs/name"} in v with that def.
func inlineDefs(v any, defs map[string]any) any {
	switch x := v.(type) {
	case map[string]any:
		if ref, ok := x["$ref"].(string); ok && strings.HasPrefix(ref, "#/$defs/") {
			def, ok := defs[strings.TrimPrefix(ref, "#/$defs/")]
			if !ok {
				panic("plan schema: no def for " + ref)
			}
			return inlineDefs(def, defs)
		}
		out := map[string]any{}
		for k, e := range x {
			out[k] = inlineDefs(e, defs)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = inlineDefs(e, defs)
		}
		return out
	}
	return v
}

type schemaOutput struct {
	ContentType string `header:"Content-Type"`
	Body        []byte
}

func (s *server) registerPlans(a huma.API) {
	huma.Register(a, public(huma.Operation{
		OperationID: "get-plan-schema", Method: http.MethodGet, Path: SchemaPath,
		Summary: "The plan document's JSON Schema", Tags: []string{"tasks"}, Security: []map[string][]string{},
	}), func(context.Context, *struct{}) (*schemaOutput, error) {
		return &schemaOutput{ContentType: "application/schema+json", Body: domain.PlanSchema()}, nil
	})

	huma.Register(a, created(huma.Operation{
		OperationID: "create-task", Method: http.MethodPost, Path: Prefix + "/boards/{board}/tasks",
		Summary:     "Create a task from a plan document: its Brief and plan, or one sentence and the starter template",
		Tags:        []string{"tasks"},
		RequestBody: documentBody(), SkipValidateBody: true,
	}), func(ctx context.Context, in *struct {
		Board   string `path:"board"`
		RawBody []byte `contentType:"application/yaml"`
	}) (*body[types.Task], error) {
		d, err := domain.ParseDocument(in.RawBody)
		if err != nil {
			return nil, s.fail(err)
		}
		ref, err := s.svc.CreateTaskFromDocument(ctx, actor(ctx), in.Board, d)
		return s.task(ctx, ref, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "export-plan", Method: http.MethodGet, Path: taskBase + "/plan",
		Summary: "A task's whole plan as a plan document, with where each step stands in comments",
		Tags:    []string{"tasks"},
	}, func(ctx context.Context, in *struct {
		Board string `path:"board"`
		Task  string `path:"task"`
	}) (*body[types.PlanExport], error) {
		doc, err := s.svc.ExportPlan(ctx, actor(ctx), domain.TaskRef{Board: in.Board, Task: in.Task})
		if err != nil {
			return nil, s.fail(err)
		}
		return out(types.PlanExport{Document: doc}), nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "apply-plan", Method: http.MethodPost, Path: taskBase + "/plan",
		Summary:     "Add a plan document's sections and steps to a task; a section the task has is appended to",
		Tags:        []string{"tasks"},
		RequestBody: documentBody(), SkipValidateBody: true,
	}, func(ctx context.Context, in *struct {
		Board   string `path:"board"`
		Task    string `path:"task"`
		Reason  string `query:"reason" doc:"Required from agents."`
		RawBody []byte `contentType:"application/yaml"`
	}) (*body[types.Task], error) {
		ref := domain.TaskRef{Board: in.Board, Task: in.Task}
		d, err := domain.ParseDocument(in.RawBody)
		if err != nil {
			return nil, s.fail(err)
		}
		return s.task(ctx, ref, s.svc.ApplyPlan(ctx, actor(ctx), ref, d, in.Reason))
	})
}
