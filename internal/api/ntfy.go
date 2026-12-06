package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/ntfy"
)

func toNtfyTarget(t domain.NtfyTarget) types.NtfyTarget {
	out := types.NtfyTarget{Member: t.Member, URL: t.URL, HasToken: t.HasToken}
	if t.URL != "" {
		at := t.CreatedAt
		out.CreatedAt = &at
	}
	return out
}

// registerNtfy adds the push notification settings: a human's own under
// /me, anyone's for an admin.
func (s *server) registerNtfy(a huma.API) {
	meOp := func(id, method, path, summary string) huma.Operation {
		return huma.Operation{OperationID: id, Method: method, Path: Prefix + "/me" + path, Summary: summary, Tags: []string{"me"}}
	}
	noContent := func(op huma.Operation) huma.Operation {
		op.DefaultStatus = http.StatusNoContent
		return op
	}
	get := func(ctx context.Context, handle string) (*body[types.NtfyTarget], error) {
		t, err := s.svc.NtfyTargetOf(ctx, actor(ctx), handle)
		if err != nil {
			return nil, s.fail(err)
		}
		return out(toNtfyTarget(t)), nil
	}
	set := func(ctx context.Context, handle string, in types.SetNtfyTarget) (*body[types.NtfyTarget], error) {
		t, err := s.svc.SetNtfyTarget(ctx, actor(ctx), handle, in.URL, in.Token)
		if err != nil {
			return nil, s.fail(err)
		}
		return out(toNtfyTarget(t)), nil
	}

	huma.Register(a, meOp("get-my-ntfy", http.MethodGet, "/ntfy", "Where your push notifications go"),
		func(ctx context.Context, _ *struct{}) (*body[types.NtfyTarget], error) { return get(ctx, "") })
	huma.Register(a, meOp("set-my-ntfy", http.MethodPut, "/ntfy", "Send your push notifications to an ntfy topic"),
		func(ctx context.Context, in *struct{ Body types.SetNtfyTarget }) (*body[types.NtfyTarget], error) {
			return set(ctx, "", in.Body)
		})
	huma.Register(a, noContent(meOp("remove-my-ntfy", http.MethodDelete, "/ntfy", "Stop your push notifications")),
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			return nil, s.fail(s.svc.RemoveNtfyTarget(ctx, actor(ctx), ""))
		})
	huma.Register(a, meOp("test-my-ntfy", http.MethodPost, "/ntfy/test", "Send a test push now and say whether it was delivered"),
		func(ctx context.Context, _ *struct{}) (*body[types.NtfyTestResult], error) {
			p, err := s.svc.NtfyTest(ctx, actor(ctx))
			if err != nil {
				return nil, s.fail(err)
			}
			if err := ntfy.Send(ctx, s.pushes, p.URL, p.Token, ntfy.Message{Title: p.Push.Title, Message: p.Push.Message, Click: p.Push.Click}); err != nil {
				return out(types.NtfyTestResult{Error: err.Error()}), nil
			}
			return out(types.NtfyTestResult{Delivered: true}), nil
		})

	huma.Register(a, adminOp("get-member-ntfy", http.MethodGet, "/members/{handle}/ntfy", "Where a human's push notifications go"),
		func(ctx context.Context, in *handlePath) (*body[types.NtfyTarget], error) { return get(ctx, in.Handle) })
	huma.Register(a, adminOp("set-member-ntfy", http.MethodPut, "/members/{handle}/ntfy", "Send a human's push notifications to an ntfy topic"),
		func(ctx context.Context, in *struct {
			Handle string `path:"handle"`
			Body   types.SetNtfyTarget
		}) (*body[types.NtfyTarget], error) {
			return set(ctx, in.Handle, in.Body)
		})
	huma.Register(a, noContent(adminOp("remove-member-ntfy", http.MethodDelete, "/members/{handle}/ntfy", "Stop a human's push notifications")),
		func(ctx context.Context, in *handlePath) (*struct{}, error) {
			return nil, s.fail(s.svc.RemoveNtfyTarget(ctx, actor(ctx), in.Handle))
		})

	huma.Register(a, adminOp("list-push-failures", http.MethodGet, "/ntfy/failures",
		"Recent ntfy pushes whose last attempt failed, newest first"),
		func(ctx context.Context, in *struct {
			Limit int `query:"limit" default:"50" minimum:"1" maximum:"500"`
		}) (*body[types.PushFailures], error) {
			fs, err := s.svc.PushFailures(ctx, actor(ctx), in.Limit)
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.PushFailures{Failures: []types.PushFailure{}}
			for _, f := range fs {
				res.Failures = append(res.Failures, types.PushFailure{
					DeliveryID: f.ID, Member: f.Member, EventTypes: f.EventTypes, Attempts: f.Attempts,
					LastError: f.LastError, CreatedAt: f.CreatedAt, NextAttemptAt: f.NextAttemptAt, FailedAt: f.FailedAt,
				})
			}
			return out(res), nil
		})
}
