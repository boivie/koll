package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/boivie/koll/internal/auth"
	"github.com/boivie/koll/internal/store"
)

// Delivery targets.
const (
	TargetWebhook = "webhook"
)

// Retries: the first comes a minute after a failure, and each wait doubles
// up to retryCap. A webhook is retried for about a day before it is given
// up on: a receiver that is down for a night still hears everything.
const (
	retryFirst      = time.Minute
	retryCap        = 4 * time.Hour
	webhookRetryFor = 24 * time.Hour
)

// Pruning: delivered rows are kept a week, for debugging a receiver; failed
// ones a month, so an admin who looks in now and then still sees them.
const (
	keepDelivered = 7 * 24 * time.Hour
	keepFailed    = 30 * 24 * time.Hour
)

// maxErrorLen bounds a stored delivery error, which may quote a receiver's
// response.
const maxErrorLen = 500

// enqueue writes the commit's events to the outbox, in its transaction: one
// row per subscription that wants any of them, holding all it wants, so a
// receiver hears of one commit once, and one push per human they concern
// (see enqueuePushes). It answers how many rows it wrote.
func (c *cmd) enqueue() (int, error) {
	evs := events(c.now, c.entries)
	if len(evs) == 0 {
		return 0, nil
	}
	subs, err := c.tx.ActiveWebhooks(c.ctx)
	if err != nil {
		return 0, err
	}
	targets, err := c.tx.PushTargets(c.ctx)
	if err != nil || (len(subs) == 0 && len(targets) == 0) {
		return 0, err
	}
	if err := c.fillEvents(evs); err != nil {
		return 0, err
	}
	n := 0
	for _, sub := range subs {
		var mine []Event
		for _, ev := range evs {
			if wants(sub, ev) {
				mine = append(mine, ev)
			}
		}
		if len(mine) == 0 {
			continue
		}
		payload, err := json.Marshal(mine)
		if err != nil {
			return n, fmt.Errorf("encode events: %w", err)
		}
		if _, err := c.tx.InsertOutbox(c.ctx, store.Outbox{
			Target: TargetWebhook, SubscriptionID: sub.ID, Payload: payload, CreatedAt: c.now, NextAttemptAt: c.now,
		}); err != nil {
			return n, err
		}
		n++
	}
	if len(targets) == 0 {
		return n, nil
	}
	pushes, err := c.enqueuePushes(evs, targets)
	return n + pushes, err
}

// fillEvents adds what an entry does not carry: the board's name and the
// web UI's URLs.
func (c *cmd) fillEvents(evs []Event) error {
	settings, err := c.tx.Settings(c.ctx)
	if err != nil {
		return err
	}
	names := map[int64]string{}
	for i := range evs {
		ev := &evs[i]
		name, ok := names[ev.boardID]
		if !ok {
			b, err := c.tx.BoardByID(c.ctx, ev.boardID)
			if err != nil {
				return err
			}
			name, names[ev.boardID] = b.Name, b.Name
		}
		ev.Board.Name = name
		ev.Task.URL = settings.PublicURL + "/" + ev.Task.Path
		if ev.Step != nil {
			ev.Step.URL = settings.PublicURL + "/" + ev.Step.Path
		}
	}
	return nil
}

// wants reports whether a subscription takes an event.
func wants(sub store.Webhook, ev Event) bool {
	if sub.BoardIDs != nil && !slices.Contains(sub.BoardIDs, ev.boardID) {
		return false
	}
	return len(sub.EventTypes) == 0 || slices.Contains(sub.EventTypes, ev.Type)
}

// Webhook subscriptions

// Webhook is a subscription as admins see it: without its secret.
type Webhook struct {
	ID         int64
	URL        string
	Boards     []string // slugs; empty means every board
	EventTypes []string // empty means every event type
	CreatedAt  time.Time
	DisabledAt *time.Time
}

// WebhookSpec is what CreateWebhook takes, and UpdateWebhook changes (nil
// leaves a field as it is).
type WebhookSpec struct {
	URL        *string
	Boards     *[]string
	EventTypes *[]string
	Disabled   *bool
}

func checkWebhookURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", Errorf(CodeInvalid, "webhook URL %q: want an absolute http or https URL", s)
	}
	return s, nil
}

func checkEventTypes(ts []string) ([]string, error) {
	out := []string{}
	for _, t := range ts {
		t = strings.TrimSpace(t)
		if !slices.Contains(EventTypes, t) {
			return nil, Errorf(CodeInvalid, "event type %q: want one of %s", t, strings.Join(EventTypes, ", "))
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out, nil
}

// boardIDs resolves board slugs; none means every board (nil).
func (c *cmd) boardIDs(slugs []string) ([]int64, error) {
	if len(slugs) == 0 {
		return nil, nil
	}
	ids := []int64{}
	for _, sl := range slugs {
		b, err := c.tx.BoardBySlug(c.ctx, strings.TrimSpace(sl))
		if err != nil {
			return nil, notFound(err, "no board %q", sl)
		}
		if !slices.Contains(ids, b.ID) {
			ids = append(ids, b.ID)
		}
	}
	return ids, nil
}

// webhookView turns a row into what admins see.
func webhookView(w store.Webhook, slugs map[int64]string) Webhook {
	out := Webhook{ID: w.ID, URL: w.URL, Boards: []string{}, EventTypes: w.EventTypes, CreatedAt: w.CreatedAt, DisabledAt: w.DisabledAt}
	for _, id := range w.BoardIDs {
		out.Boards = append(out.Boards, slugs[id])
	}
	if out.EventTypes == nil {
		out.EventTypes = []string{}
	}
	return out
}

func boardSlugs(ctx context.Context, r interface {
	Boards(context.Context) ([]Board, error)
}) (map[int64]string, error) {
	bs, err := r.Boards(ctx)
	if err != nil {
		return nil, err
	}
	out := map[int64]string{}
	for _, b := range bs {
		out[b.ID] = b.Slug
	}
	return out, nil
}

// CreateWebhook adds a subscription and answers it with its secret, which
// is shown only now. Admin only.
func (s *Service) CreateWebhook(ctx context.Context, actor Actor, spec WebhookSpec) (Webhook, string, error) {
	var out Webhook
	var secret string
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		if spec.URL == nil {
			return Errorf(CodeInvalid, "a webhook needs a URL")
		}
		w := store.Webhook{CreatedAt: c.now}
		var err error
		if w.URL, err = checkWebhookURL(*spec.URL); err != nil {
			return err
		}
		if spec.Boards != nil {
			if w.BoardIDs, err = c.boardIDs(*spec.Boards); err != nil {
				return err
			}
		}
		w.EventTypes = []string{}
		if spec.EventTypes != nil {
			if w.EventTypes, err = checkEventTypes(*spec.EventTypes); err != nil {
				return err
			}
		}
		if secret, err = auth.NewSecret(); err != nil {
			return err
		}
		w.Secret = secret
		if w.ID, err = c.tx.InsertWebhook(c.ctx, w); err != nil {
			return err
		}
		slugs, err := boardSlugs(c.ctx, c.tx)
		if err != nil {
			return err
		}
		out = webhookView(w, slugs)
		return nil
	})
	if err != nil {
		return Webhook{}, "", err
	}
	s.audit(actor, "webhook.created", zap.Int64("webhook", out.ID), zap.String("url", out.URL))
	return out, secret, nil
}

// UpdateWebhook changes a subscription's URL, boards or event types, or
// disables or re-enables it. Disabling gives up on its pending deliveries,
// so re-enabling it later does not send a backlog of old events. Admin
// only.
func (s *Service) UpdateWebhook(ctx context.Context, actor Actor, id int64, spec WebhookSpec) (Webhook, error) {
	var out Webhook
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		w, err := c.tx.WebhookByID(c.ctx, id)
		if err != nil {
			return notFound(err, "no webhook %d", id)
		}
		if spec.URL != nil {
			if w.URL, err = checkWebhookURL(*spec.URL); err != nil {
				return err
			}
		}
		if spec.Boards != nil {
			if w.BoardIDs, err = c.boardIDs(*spec.Boards); err != nil {
				return err
			}
		}
		if spec.EventTypes != nil {
			if w.EventTypes, err = checkEventTypes(*spec.EventTypes); err != nil {
				return err
			}
		}
		if spec.Disabled != nil && *spec.Disabled != (w.DisabledAt != nil) {
			if *spec.Disabled {
				now := c.now
				w.DisabledAt = &now
				if err := c.tx.FailPendingDeliveries(c.ctx, w.ID, c.now, "the webhook was disabled"); err != nil {
					return err
				}
			} else {
				w.DisabledAt = nil
			}
		}
		if err := c.tx.UpdateWebhook(c.ctx, w); err != nil {
			return err
		}
		slugs, err := boardSlugs(c.ctx, c.tx)
		if err != nil {
			return err
		}
		out = webhookView(w, slugs)
		return nil
	})
	if err != nil {
		return Webhook{}, err
	}
	s.audit(actor, "webhook.updated", zap.Int64("webhook", out.ID), zap.String("url", out.URL), zap.Bool("disabled", out.DisabledAt != nil))
	return out, nil
}

// Webhooks lists every subscription. Admin only.
func (s *Service) Webhooks(ctx context.Context, actor Actor) ([]Webhook, error) {
	if err := s.readAdmin(ctx, actor); err != nil {
		return nil, err
	}
	ws, err := s.store.Webhooks(ctx)
	if err != nil {
		return nil, err
	}
	slugs, err := boardSlugs(ctx, s.store)
	if err != nil {
		return nil, err
	}
	out := make([]Webhook, len(ws))
	for i, w := range ws {
		out[i] = webhookView(w, slugs)
	}
	return out, nil
}

// DeliveryFailure is a webhook delivery whose last attempt failed: one being
// retried (NextAttemptAt set) or one given up on (FailedAt set).
type DeliveryFailure struct {
	ID            int64
	Webhook       int64    // a webhook's subscription, else 0
	URL           string   // a webhook's URL
	Member        string   // a push's member, else ""
	EventTypes    []string // the types of the events it carries
	Attempts      int
	LastError     string
	CreatedAt     time.Time
	NextAttemptAt *time.Time
	FailedAt      *time.Time
}

// WebhookFailures lists recent deliveries whose last attempt failed, newest
// first. Admin only.
func (s *Service) WebhookFailures(ctx context.Context, actor Actor, limit int) ([]DeliveryFailure, error) {
	if err := s.readAdmin(ctx, actor); err != nil {
		return nil, err
	}
	rows, err := s.store.DeliveryErrors(ctx, TargetWebhook, limit)
	if err != nil {
		return nil, err
	}
	ws, err := s.store.Webhooks(ctx)
	if err != nil {
		return nil, err
	}
	urls := map[int64]string{}
	for _, w := range ws {
		urls[w.ID] = w.URL
	}
	out := make([]DeliveryFailure, 0, len(rows))
	for _, r := range rows {
		f, err := failureOf(r)
		if err != nil {
			return nil, err
		}
		f.Webhook, f.URL = r.SubscriptionID, urls[r.SubscriptionID]
		out = append(out, f)
	}
	return out, nil
}

// PushFailures lists recent ntfy pushes whose last attempt failed, newest
// first, by whose they are. The target's URL is left out: on ntfy.sh the
// topic works like a password. Admin only.
func (s *Service) PushFailures(ctx context.Context, actor Actor, limit int) ([]DeliveryFailure, error) {
	if err := s.readAdmin(ctx, actor); err != nil {
		return nil, err
	}
	rows, err := s.store.DeliveryErrors(ctx, TargetNtfy, limit)
	if err != nil {
		return nil, err
	}
	ms, err := s.store.Members(ctx)
	if err != nil {
		return nil, err
	}
	handles := map[int64]string{}
	for _, m := range ms {
		handles[m.ID] = m.Handle
	}
	out := make([]DeliveryFailure, 0, len(rows))
	for _, r := range rows {
		f, err := failureOf(r)
		if err != nil {
			return nil, err
		}
		f.Member = handles[r.MemberID]
		out = append(out, f)
	}
	return out, nil
}

// failureOf reads what a failed delivery row says about itself: its
// attempts, error, when it is tried next, and its events' types.
func failureOf(r store.Outbox) (DeliveryFailure, error) {
	f := DeliveryFailure{ID: r.ID, EventTypes: []string{},
		Attempts: r.Attempts, LastError: r.LastError, CreatedAt: r.CreatedAt, FailedAt: r.FailedAt}
	if r.FailedAt == nil && r.DeliveredAt == nil {
		next := r.NextAttemptAt
		f.NextAttemptAt = &next
	}
	var evs []struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(r.Payload, &evs); err != nil {
		return f, fmt.Errorf("delivery %d: %w", r.ID, err)
	}
	for _, e := range evs {
		if !slices.Contains(f.EventTypes, e.Type) {
			f.EventTypes = append(f.EventTypes, e.Type)
		}
	}
	return f, nil
}

// TestDelivery is a test event for a subscription, ready to send.
type TestDelivery struct {
	URL    string
	Secret string
	Body   []byte
	At     time.Time // when it is sent
}

// EventTest is the type of the event a test delivery carries.
const EventTest = "webhook.test"

// WebhookTest builds a test delivery for a subscription, disabled or not,
// to send at once: delivery id 0 and one webhook.test event. Nothing is
// written to the outbox, so the admin sees the result now. Admin only.
func (s *Service) WebhookTest(ctx context.Context, actor Actor, id int64) (TestDelivery, error) {
	if err := s.readAdmin(ctx, actor); err != nil {
		return TestDelivery{}, err
	}
	w, err := s.store.WebhookByID(ctx, id)
	if err != nil {
		return TestDelivery{}, notFound(err, "no webhook %d", id)
	}
	now := s.clock.Now().UTC()
	payload, err := json.Marshal([]Event{{Type: EventTest, At: now, Members: []string{}, Reason: "a test event sent by an admin"}})
	if err != nil {
		return TestDelivery{}, err
	}
	body, err := deliveryBody(0, now, payload)
	if err != nil {
		return TestDelivery{}, err
	}
	return TestDelivery{URL: w.URL, Secret: w.Secret, Body: body, At: now}, nil
}

// Delivery, for the scheduler's workers

// Delivery is a pending delivery, ready to send: a webhook's signed Body,
// or an ntfy Push.
type Delivery struct {
	ID       int64
	Target   string
	Key      string // deliveries with the same key go one at a time
	URL      string
	Secret   string // a webhook's
	Body     []byte // a webhook's
	Token    string // an ntfy target's access token, if any
	Push     Push   // an ntfy target's
	Attempts int    // made so far
}

// deliveryBody is what a receiver gets: the delivery's id and time, and its
// events. It is built from the row alone, so every retry sends the same
// bytes.
func deliveryBody(id int64, at time.Time, events json.RawMessage) ([]byte, error) {
	return json.Marshal(struct {
		DeliveryID int64           `json:"delivery_id"`
		At         time.Time       `json:"at"`
		Events     json.RawMessage `json:"events"`
	}{id, at.UTC(), events})
}

// DueDeliveries lists the deliveries due now, earliest first.
func (s *Service) DueDeliveries(ctx context.Context) ([]Delivery, error) {
	rows, err := s.store.DueDeliveries(ctx, s.clock.Now())
	if err != nil {
		return nil, err
	}
	var needs string
	out := make([]Delivery, 0, len(rows))
	for _, r := range rows {
		d := Delivery{ID: r.ID, Target: r.Target, URL: r.URL, Attempts: r.Attempts}
		switch r.Target {
		case TargetNtfy:
			if needs == "" {
				set, err := s.store.Settings(ctx)
				if err != nil {
					return nil, err
				}
				needs = needsURL(set.PublicURL)
			}
			var evs []Event
			if err := json.Unmarshal(r.Payload, &evs); err != nil {
				return nil, fmt.Errorf("delivery %d: %w", r.ID, err)
			}
			d.Key, d.Token, d.Push = fmt.Sprintf("ntfy:%d", r.MemberID), r.Token, pushOf(r.Handle, evs, needs)
		default:
			body, err := deliveryBody(r.ID, r.CreatedAt, r.Payload)
			if err != nil {
				return nil, fmt.Errorf("delivery %d: %w", r.ID, err)
			}
			d.Key, d.Secret, d.Body = fmt.Sprintf("webhook:%d", r.SubscriptionID), r.Secret, body
		}
		out = append(out, d)
	}
	return out, nil
}

// NextDeliveryAt answers when the next pending delivery that is not yet due
// falls due, and false when none is waiting.
func (s *Service) NextDeliveryAt(ctx context.Context) (time.Time, bool, error) {
	t, err := s.store.NextDeliveryAfter(ctx, s.clock.Now())
	if err != nil || t == nil {
		return time.Time{}, false, err
	}
	return *t, true, nil
}

// DeliveryDone records an attempt's outcome: delivered when failure is nil,
// else retried later with backoff, or given up on once the next attempt
// would come after the target's retry period. It answers whether the
// delivery was given up on.
func (s *Service) DeliveryDone(ctx context.Context, id int64, failure error) (bool, error) {
	gaveUp := false
	err := s.store.Tx(ctx, func(tx *store.Tx) error {
		o, err := tx.OutboxByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			return nil // pruned meanwhile
		}
		if err != nil {
			return err
		}
		if o.DeliveredAt != nil || o.FailedAt != nil {
			return nil // disabled meanwhile
		}
		now := s.clock.Now().UTC()
		o.Attempts++
		if failure == nil {
			o.DeliveredAt, o.LastError = &now, ""
			return tx.DeliveryAttempted(ctx, o)
		}
		o.LastError = failure.Error()
		if r := []rune(o.LastError); len(r) > maxErrorLen {
			o.LastError = string(r[:maxErrorLen-1]) + "…"
		}
		o.NextAttemptAt = now.Add(backoff(o.Attempts))
		retryFor := webhookRetryFor
		if o.Target == TargetNtfy {
			retryFor = pushRetryFor
		}
		if o.NextAttemptAt.After(o.CreatedAt.Add(retryFor)) {
			o.FailedAt, gaveUp = &now, true
		}
		return tx.DeliveryAttempted(ctx, o)
	})
	return gaveUp, err
}

// backoff is how long to wait after the n-th failed attempt.
func backoff(n int) time.Duration {
	d := retryFirst
	for i := 1; i < n && d < retryCap; i++ {
		d *= 2
	}
	return min(d, retryCap)
}

// PruneDeliveries deletes old delivered and failed deliveries, and answers
// how many.
func (s *Service) PruneDeliveries(ctx context.Context) (int64, error) {
	var n int64
	now := s.clock.Now()
	err := s.store.Tx(ctx, func(tx *store.Tx) error {
		var err error
		n, err = tx.PruneOutbox(ctx, now.Add(-keepDelivered), now.Add(-keepFailed))
		return err
	})
	return n, err
}

// OutboxBacklog is the pending deliveries to one kind of target.
type OutboxBacklog struct {
	Target    string // TargetWebhook or TargetNtfy
	Pending   int
	OldestAge time.Duration // how long the oldest has waited
}

// OutboxBacklogs answers the pending deliveries for each kind of target,
// with every kind listed, for monitoring.
func (s *Service) OutboxBacklogs(ctx context.Context) ([]OutboxBacklog, error) {
	rows, err := s.store.PendingOutbox(ctx)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	out := []OutboxBacklog{{Target: TargetNtfy}, {Target: TargetWebhook}}
	for _, r := range rows {
		for i := range out {
			if out[i].Target == r.Target {
				out[i].Pending, out[i].OldestAge = r.Pending, max(now.Sub(r.Oldest), 0)
			}
		}
	}
	return out, nil
}
