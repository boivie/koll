package store

import (
	"context"
	"database/sql"
	"time"
)

// NtfyTarget is a row of ntfy_targets, with its member's handle.
type NtfyTarget struct {
	MemberID   int64
	Handle     string
	URL        string
	Token      string // "" when the topic is not protected
	CreatedAt  time.Time
	DisabledAt *time.Time
}

const ntfyCols = `t.member_id, m.handle, t.url, COALESCE(t.token, ''), t.created_at, t.disabled_at`

func scanNtfyTarget(sc scanner) (NtfyTarget, error) {
	var t NtfyTarget
	var created Time
	var disabled NullTime
	err := sc.Scan(&t.MemberID, &t.Handle, &t.URL, &t.Token, &created, &disabled)
	t.CreatedAt, t.DisabledAt = created.Time, ptr(disabled)
	return t, err
}

// SetNtfyTarget writes a member's target, replacing any earlier one and
// enabling it.
func (tx *Tx) SetNtfyTarget(ctx context.Context, t NtfyTarget) error {
	var token sql.Null[string]
	if t.Token != "" {
		token = sql.Null[string]{V: t.Token, Valid: true}
	}
	return tx.exec(ctx, "set ntfy target", `
		INSERT INTO ntfy_targets (member_id, url, token, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (member_id) DO UPDATE SET
			url = excluded.url, token = excluded.token, created_at = excluded.created_at, disabled_at = NULL`,
		t.MemberID, t.URL, token, T(t.CreatedAt))
}

// DisableNtfyTarget turns a member's target off, and gives up on the
// pushes still pending for it, with why.
func (tx *Tx) DisableNtfyTarget(ctx context.Context, memberID int64, at time.Time, why string) error {
	if err := tx.exec(ctx, "disable ntfy target", `
		UPDATE ntfy_targets SET disabled_at = ? WHERE member_id = ? AND disabled_at IS NULL`, T(at), memberID); err != nil {
		return err
	}
	return tx.exec(ctx, "fail pending pushes", `
		UPDATE outbox SET failed_at = ?, last_error = ?
		WHERE target = 'ntfy' AND member_id = ? AND delivered_at IS NULL AND failed_at IS NULL`, T(at), why, memberID)
}

// NtfyTargetOf reads a member's target, enabled or not.
func (r Reader) NtfyTargetOf(ctx context.Context, memberID int64) (NtfyTarget, error) {
	t, err := scanNtfyTarget(r.q.QueryRowContext(ctx, `
		SELECT `+ntfyCols+` FROM ntfy_targets t JOIN members m ON m.id = t.member_id WHERE t.member_id = ?`, memberID))
	return t, one("ntfy target", err)
}

// PushTargets lists the enabled targets of humans who are not disabled:
// everyone who gets pushes now.
func (r Reader) PushTargets(ctx context.Context) ([]NtfyTarget, error) {
	return list(ctx, r.q, "ntfy targets", scanNtfyTarget, `
		SELECT `+ntfyCols+` FROM ntfy_targets t JOIN members m ON m.id = t.member_id
		WHERE t.disabled_at IS NULL AND m.disabled_at IS NULL AND m.kind = 'human'
		ORDER BY m.handle`)
}
