package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// Webhook is a row of webhook_subscriptions.
type Webhook struct {
	ID         int64
	URL        string
	Secret     string
	BoardIDs   []int64  // nil means every board
	EventTypes []string // empty means every event type
	CreatedAt  time.Time
	DisabledAt *time.Time
}

// Outbox is a row of outbox: one delivery.
type Outbox struct {
	ID             int64
	Target         string // "webhook" or "ntfy"
	SubscriptionID int64  // a webhook's subscription, else 0
	MemberID       int64  // an ntfy push's member, else 0
	Payload        []byte // JSON
	Attempts       int
	CreatedAt      time.Time
	NextAttemptAt  time.Time
	DeliveredAt    *time.Time
	FailedAt       *time.Time
	LastError      string
}

// DueOutbox is a pending delivery and where it goes.
type DueOutbox struct {
	Outbox
	URL    string // a webhook's URL, or an ntfy target's
	Secret string // a webhook's secret
	Token  string // an ntfy target's access token
	Handle string // an ntfy push's member
}

// Webhooks

const webhookCols = `id, url, secret, board_ids, event_types, created_at, disabled_at`

func scanWebhook(sc scanner) (Webhook, error) {
	var w Webhook
	var boards sql.Null[string]
	var types string
	var created Time
	var disabled NullTime
	if err := sc.Scan(&w.ID, &w.URL, &w.Secret, &boards, &types, &created, &disabled); err != nil {
		return w, err
	}
	w.CreatedAt, w.DisabledAt = created.Time, ptr(disabled)
	if boards.Valid {
		w.BoardIDs = []int64{}
		if err := json.Unmarshal([]byte(boards.V), &w.BoardIDs); err != nil {
			return w, fmt.Errorf("webhook %d board_ids: %w", w.ID, err)
		}
	}
	if err := json.Unmarshal([]byte(types), &w.EventTypes); err != nil {
		return w, fmt.Errorf("webhook %d event_types: %w", w.ID, err)
	}
	return w, nil
}

// webhookLists encodes a subscription's board and event type lists.
func webhookLists(w Webhook) (sql.Null[string], string, error) {
	var boards sql.Null[string]
	if w.BoardIDs != nil {
		b, err := json.Marshal(w.BoardIDs)
		if err != nil {
			return boards, "", err
		}
		boards = sql.Null[string]{V: string(b), Valid: true}
	}
	types := w.EventTypes
	if types == nil {
		types = []string{}
	}
	t, err := json.Marshal(types)
	return boards, string(t), err
}

// InsertWebhook adds a subscription and answers its id.
func (tx *Tx) InsertWebhook(ctx context.Context, w Webhook) (int64, error) {
	boards, types, err := webhookLists(w)
	if err != nil {
		return 0, fmt.Errorf("insert webhook: %w", err)
	}
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO webhook_subscriptions (url, secret, board_ids, event_types, created_at)
		VALUES (?, ?, ?, ?, ?)`, w.URL, w.Secret, boards, types, T(w.CreatedAt))
	if err != nil {
		return 0, fmt.Errorf("insert webhook: %w", err)
	}
	return res.LastInsertId()
}

// UpdateWebhook writes a subscription's URL, lists and disabled_at.
func (tx *Tx) UpdateWebhook(ctx context.Context, w Webhook) error {
	boards, types, err := webhookLists(w)
	if err != nil {
		return fmt.Errorf("update webhook: %w", err)
	}
	return tx.exec(ctx, "update webhook", `
		UPDATE webhook_subscriptions SET url = ?, board_ids = ?, event_types = ?, disabled_at = ? WHERE id = ?`,
		w.URL, boards, types, null(w.DisabledAt), w.ID)
}

// WebhookByID reads one subscription.
func (r Reader) WebhookByID(ctx context.Context, id int64) (Webhook, error) {
	w, err := scanWebhook(r.q.QueryRowContext(ctx, `SELECT `+webhookCols+` FROM webhook_subscriptions WHERE id = ?`, id))
	return w, one("webhook", err)
}

// Webhooks lists every subscription, oldest first.
func (r Reader) Webhooks(ctx context.Context) ([]Webhook, error) {
	return list(ctx, r.q, "webhooks", scanWebhook, `SELECT `+webhookCols+` FROM webhook_subscriptions ORDER BY id`)
}

// ActiveWebhooks lists the subscriptions that are not disabled.
func (r Reader) ActiveWebhooks(ctx context.Context) ([]Webhook, error) {
	return list(ctx, r.q, "webhooks", scanWebhook,
		`SELECT `+webhookCols+` FROM webhook_subscriptions WHERE disabled_at IS NULL ORDER BY id`)
}

// FailPendingDeliveries marks every pending delivery of a subscription
// failed, with why.
func (tx *Tx) FailPendingDeliveries(ctx context.Context, subscriptionID int64, at time.Time, why string) error {
	return tx.exec(ctx, "fail pending deliveries", `
		UPDATE outbox SET failed_at = ?, last_error = ?
		WHERE subscription_id = ? AND delivered_at IS NULL AND failed_at IS NULL`, T(at), why, subscriptionID)
}

// Outbox

const outboxCols = `o.id, o.target, COALESCE(o.subscription_id, 0), COALESCE(o.member_id, 0), o.payload, o.attempts,
	o.created_at, o.next_attempt_at, o.delivered_at, o.failed_at, o.last_error`

func scanOutbox(sc scanner, extra ...any) (Outbox, error) {
	var o Outbox
	var payload string
	var created, next Time
	var delivered, failed NullTime
	dest := append([]any{&o.ID, &o.Target, &o.SubscriptionID, &o.MemberID, &payload, &o.Attempts,
		&created, &next, &delivered, &failed, &o.LastError}, extra...)
	err := sc.Scan(dest...)
	o.Payload, o.CreatedAt, o.NextAttemptAt = []byte(payload), created.Time, next.Time
	o.DeliveredAt, o.FailedAt = ptr(delivered), ptr(failed)
	return o, err
}

// InsertOutbox adds a delivery and answers its id.
func (tx *Tx) InsertOutbox(ctx context.Context, o Outbox) (int64, error) {
	var sub, member sql.Null[int64]
	if o.SubscriptionID != 0 {
		sub = sql.Null[int64]{V: o.SubscriptionID, Valid: true}
	}
	if o.MemberID != 0 {
		member = sql.Null[int64]{V: o.MemberID, Valid: true}
	}
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO outbox (target, subscription_id, member_id, payload, created_at, next_attempt_at)
		VALUES (?, ?, ?, ?, ?, ?)`, o.Target, sub, member, string(o.Payload), T(o.CreatedAt), T(o.NextAttemptAt))
	if err != nil {
		return 0, fmt.Errorf("insert outbox: %w", err)
	}
	return res.LastInsertId()
}

// DueDeliveries lists the pending deliveries whose next attempt is due at
// now, earliest first, leaving out those of a disabled subscription or
// ntfy target.
func (r Reader) DueDeliveries(ctx context.Context, now time.Time) ([]DueOutbox, error) {
	return list(ctx, r.q, "due deliveries", func(sc scanner) (DueOutbox, error) {
		var d DueOutbox
		var err error
		d.Outbox, err = scanOutbox(sc, &d.URL, &d.Secret, &d.Token, &d.Handle)
		return d, err
	}, `
		SELECT `+outboxCols+`, COALESCE(w.url, t.url, ''), COALESCE(w.secret, ''), COALESCE(t.token, ''),
			COALESCE(m.handle, '')
		FROM outbox o LEFT JOIN webhook_subscriptions w ON w.id = o.subscription_id
			LEFT JOIN ntfy_targets t ON t.member_id = o.member_id
			LEFT JOIN members m ON m.id = o.member_id
		WHERE o.delivered_at IS NULL AND o.failed_at IS NULL AND o.next_attempt_at <= ?
		  AND (o.target <> 'webhook' OR w.disabled_at IS NULL)
		  AND (o.target <> 'ntfy' OR (t.member_id IS NOT NULL AND t.disabled_at IS NULL))
		ORDER BY o.next_attempt_at, o.id`, T(now))
}

// NextDeliveryAfter answers the earliest next attempt of a pending delivery
// later than now, or nil when there is none.
func (r Reader) NextDeliveryAfter(ctx context.Context, now time.Time) (*time.Time, error) {
	var next NullTime
	err := r.q.QueryRowContext(ctx, `
		SELECT MIN(next_attempt_at) FROM outbox
		WHERE delivered_at IS NULL AND failed_at IS NULL AND next_attempt_at > ?`, T(now)).Scan(&next)
	if err != nil {
		return nil, fmt.Errorf("next delivery: %w", err)
	}
	return ptr(next), nil
}

// OutboxByID reads one delivery.
func (r Reader) OutboxByID(ctx context.Context, id int64) (Outbox, error) {
	o, err := scanOutbox(r.q.QueryRowContext(ctx, `SELECT `+outboxCols+` FROM outbox o WHERE o.id = ?`, id))
	return o, one("delivery", err)
}

// DeliveryAttempted records an attempt: delivered, or failed with lastError
// and tried again at next, or failed for good when failedAt is set.
func (tx *Tx) DeliveryAttempted(ctx context.Context, o Outbox) error {
	return tx.exec(ctx, "record delivery attempt", `
		UPDATE outbox SET attempts = ?, next_attempt_at = ?, delivered_at = ?, failed_at = ?, last_error = ?
		WHERE id = ?`,
		o.Attempts, T(o.NextAttemptAt), null(o.DeliveredAt), null(o.FailedAt), o.LastError, o.ID)
}

// DeliveryErrors lists the deliveries whose last attempt failed, those
// still being retried and those given up on, newest first.
func (r Reader) DeliveryErrors(ctx context.Context, target string, limit int) ([]Outbox, error) {
	return list(ctx, r.q, "delivery errors", func(sc scanner) (Outbox, error) { return scanOutbox(sc) }, `
		SELECT `+outboxCols+` FROM outbox o
		WHERE o.last_error <> '' AND o.target = ? ORDER BY o.id DESC LIMIT ?`, target, limit)
}

// OutboxRows lists every delivery, oldest first.
func (r Reader) OutboxRows(ctx context.Context) ([]Outbox, error) {
	return list(ctx, r.q, "outbox", func(sc scanner) (Outbox, error) { return scanOutbox(sc) },
		`SELECT `+outboxCols+` FROM outbox o ORDER BY o.id`)
}

// PruneOutbox deletes deliveries delivered before deliveredBefore and those
// that failed before failedBefore, and answers how many it deleted.
func (tx *Tx) PruneOutbox(ctx context.Context, deliveredBefore, failedBefore time.Time) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		DELETE FROM outbox WHERE delivered_at < ? OR failed_at < ?`, T(deliveredBefore), T(failedBefore))
	if err != nil {
		return 0, fmt.Errorf("prune outbox: %w", err)
	}
	return res.RowsAffected()
}

// OutboxBacklog is how many deliveries to one kind of target are pending,
// and when the oldest of them was written.
type OutboxBacklog struct {
	Target  string
	Pending int
	Oldest  time.Time
}

// PendingOutbox counts the pending deliveries by target, listing only the
// targets that have some.
func (r Reader) PendingOutbox(ctx context.Context) ([]OutboxBacklog, error) {
	return list(ctx, r.q, "outbox backlog", func(sc scanner) (OutboxBacklog, error) {
		var b OutboxBacklog
		var oldest Time
		err := sc.Scan(&b.Target, &b.Pending, &oldest)
		b.Oldest = oldest.Time
		return b, err
	}, `
		SELECT target, COUNT(*), MIN(created_at) FROM outbox
		WHERE delivered_at IS NULL AND failed_at IS NULL
		GROUP BY target ORDER BY target`)
}
