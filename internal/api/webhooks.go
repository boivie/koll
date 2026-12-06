package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/webhook"
)

func toWebhook(w domain.Webhook) types.Webhook {
	return types.Webhook{ID: w.ID, URL: w.URL, Boards: w.Boards, EventTypes: w.EventTypes, CreatedAt: w.CreatedAt, DisabledAt: w.DisabledAt}
}

func (s *server) registerWebhooks(a huma.API) {
	huma.Register(a, adminOp("list-webhooks", http.MethodGet, "/webhooks", "Every webhook subscription"),
		func(ctx context.Context, _ *struct{}) (*body[types.Webhooks], error) {
			ws, err := s.svc.Webhooks(ctx, actor(ctx))
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.Webhooks{Webhooks: []types.Webhook{}}
			for _, w := range ws {
				res.Webhooks = append(res.Webhooks, toWebhook(w))
			}
			return out(res), nil
		})

	huma.Register(a, created(adminOp("create-webhook", http.MethodPost, "/webhooks",
		"Subscribe a URL to events; the signing secret is shown only now")),
		func(ctx context.Context, in *struct{ Body types.CreateWebhook }) (*body[types.CreatedWebhook], error) {
			spec := domain.WebhookSpec{URL: &in.Body.URL}
			if in.Body.Boards != nil {
				spec.Boards = &in.Body.Boards
			}
			if in.Body.EventTypes != nil {
				spec.EventTypes = &in.Body.EventTypes
			}
			w, secret, err := s.svc.CreateWebhook(ctx, actor(ctx), spec)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(types.CreatedWebhook{Webhook: toWebhook(w), Secret: secret}), nil
		})

	huma.Register(a, adminOp("update-webhook", http.MethodPatch, "/webhooks/{id}",
		"Change a webhook's URL, boards or event types, or disable or enable it"),
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id"`
			Body types.UpdateWebhook
		}) (*body[types.Webhook], error) {
			w, err := s.svc.UpdateWebhook(ctx, actor(ctx), in.ID, domain.WebhookSpec{
				URL: in.Body.URL, Boards: in.Body.Boards, EventTypes: in.Body.EventTypes, Disabled: in.Body.Disabled,
			})
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toWebhook(w)), nil
		})

	huma.Register(a, adminOp("test-webhook", http.MethodPost, "/webhooks/{id}/test",
		"Send a webhook.test event now and say whether it was delivered"),
		func(ctx context.Context, in *idPath) (*body[types.WebhookTestResult], error) {
			d, err := s.svc.WebhookTest(ctx, actor(ctx), in.ID)
			if err != nil {
				return nil, s.fail(err)
			}
			if err := webhook.Send(ctx, s.webhooks, d.URL, d.Secret, 0, d.Body, d.At); err != nil {
				return out(types.WebhookTestResult{Error: err.Error()}), nil
			}
			return out(types.WebhookTestResult{Delivered: true}), nil
		})

	huma.Register(a, adminOp("list-webhook-failures", http.MethodGet, "/webhooks/failures",
		"Recent webhook deliveries whose last attempt failed, newest first"),
		func(ctx context.Context, in *struct {
			Limit int `query:"limit" default:"50" minimum:"1" maximum:"500"`
		}) (*body[types.WebhookFailures], error) {
			fs, err := s.svc.WebhookFailures(ctx, actor(ctx), in.Limit)
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.WebhookFailures{Failures: []types.WebhookFailure{}}
			for _, f := range fs {
				res.Failures = append(res.Failures, types.WebhookFailure{
					DeliveryID: f.ID, Webhook: f.Webhook, URL: f.URL, EventTypes: f.EventTypes, Attempts: f.Attempts,
					LastError: f.LastError, CreatedAt: f.CreatedAt, NextAttemptAt: f.NextAttemptAt, FailedAt: f.FailedAt,
				})
			}
			return out(res), nil
		})
}
