package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Member is a row of members.
type Member struct {
	ID          int64
	Handle      string
	DisplayName string
	Kind        string // "human" or "agent"
	IsAdmin     bool
	TimeZone    string // "" means the instance default
	CreatedAt   time.Time
	DisabledAt  *time.Time
}

// Board is a row of boards.
type Board struct {
	ID         int64
	Slug       string
	Name       string
	CreatedAt  time.Time
	ArchivedAt *time.Time
}

// APIToken is a row of api_tokens, without its hash.
type APIToken struct {
	ID           int64
	MemberID     int64
	MemberHandle string
	Label        string
	CreatedAt    time.Time
	LastUsedAt   *time.Time
	RevokedAt    *time.Time
	Kind         string // "full" or "session"
}

// SignInLink is a row of sign_in_links, without its hash.
type SignInLink struct {
	ID           int64
	MemberID     int64
	MemberHandle string
	CreatedAt    time.Time
	ExpiresAt    time.Time
	UsedAt       *time.Time
}

// Session is a row of sessions, without its hash.
type Session struct {
	ID           int64
	MemberID     int64
	MemberHandle string
	CreatedAt    time.Time
	LastSeenAt   time.Time
	RevokedAt    *time.Time
}

// Settings is the instance_settings row.
type Settings struct {
	DefaultTimeZone string
	PublicURL       string
}

func ptr(n NullTime) *time.Time {
	if !n.Valid {
		return nil
	}
	t := n.Time
	return &t
}

func null(t *time.Time) NullTime {
	if t == nil {
		return NullTime{}
	}
	return NullTime{Time: *t, Valid: true}
}

// one turns a single-row lookup's sql.ErrNoRows into ErrNotFound.
func one(what string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", what, err)
	}
	return nil
}

type scanner interface{ Scan(dest ...any) error }

// Members

const memberCols = `id, handle, display_name, kind, is_admin, COALESCE(time_zone, ''), created_at, disabled_at`

func scanMember(sc scanner) (Member, error) {
	var m Member
	var created Time
	var disabled NullTime
	err := sc.Scan(&m.ID, &m.Handle, &m.DisplayName, &m.Kind, &m.IsAdmin, &m.TimeZone, &created, &disabled)
	m.CreatedAt, m.DisabledAt = created.Time, ptr(disabled)
	return m, err
}

// MemberByID reads one member.
func (r Reader) MemberByID(ctx context.Context, id int64) (Member, error) {
	m, err := scanMember(r.q.QueryRowContext(ctx, `SELECT `+memberCols+` FROM members WHERE id = ?`, id))
	return m, one("member", err)
}

// MemberByHandle reads one member.
func (r Reader) MemberByHandle(ctx context.Context, handle string) (Member, error) {
	m, err := scanMember(r.q.QueryRowContext(ctx, `SELECT `+memberCols+` FROM members WHERE handle = ?`, handle))
	return m, one("member", err)
}

// Members lists every member by handle.
func (r Reader) Members(ctx context.Context) ([]Member, error) {
	return list(ctx, r.q, "members", scanMember, `SELECT `+memberCols+` FROM members ORDER BY handle`)
}

// CountMembers counts every member, disabled ones included.
func (r Reader) CountMembers(ctx context.Context) (int, error) {
	var n int
	err := r.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM members`).Scan(&n)
	return n, one("members", err)
}

// InsertMember adds m and answers its id.
func (tx *Tx) InsertMember(ctx context.Context, m Member) (int64, error) {
	var tz any
	if m.TimeZone != "" {
		tz = m.TimeZone
	}
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO members (handle, display_name, kind, is_admin, time_zone, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, m.Handle, m.DisplayName, m.Kind, m.IsAdmin, tz, T(m.CreatedAt))
	if err != nil {
		return 0, fmt.Errorf("insert member: %w", err)
	}
	return res.LastInsertId()
}

// SetMemberAdmin sets or clears is_admin.
func (tx *Tx) SetMemberAdmin(ctx context.Context, id int64, admin bool) error {
	return tx.exec(ctx, "update member", `UPDATE members SET is_admin = ? WHERE id = ?`, admin, id)
}

// SetMemberDisabled sets disabled_at, or clears it when at is nil.
func (tx *Tx) SetMemberDisabled(ctx context.Context, id int64, at *time.Time) error {
	return tx.exec(ctx, "update member", `UPDATE members SET disabled_at = ? WHERE id = ?`, null(at), id)
}

// SetMemberTimeZone sets a member's time zone; "" means the instance default.
func (tx *Tx) SetMemberTimeZone(ctx context.Context, id int64, tz string) error {
	var v any
	if tz != "" {
		v = tz
	}
	return tx.exec(ctx, "update member", `UPDATE members SET time_zone = ? WHERE id = ?`, v, id)
}

// Boards

const boardCols = `b.id, b.slug, b.name, b.created_at, b.archived_at`

func scanBoard(sc scanner) (Board, error) {
	var b Board
	var created Time
	var archived NullTime
	err := sc.Scan(&b.ID, &b.Slug, &b.Name, &created, &archived)
	b.CreatedAt, b.ArchivedAt = created.Time, ptr(archived)
	return b, err
}

// BoardBySlug reads one board.
func (r Reader) BoardBySlug(ctx context.Context, slug string) (Board, error) {
	b, err := scanBoard(r.q.QueryRowContext(ctx, `SELECT `+boardCols+` FROM boards b WHERE b.slug = ?`, slug))
	return b, one("board", err)
}

// BoardByID reads one board.
func (r Reader) BoardByID(ctx context.Context, id int64) (Board, error) {
	b, err := scanBoard(r.q.QueryRowContext(ctx, `SELECT `+boardCols+` FROM boards b WHERE b.id = ?`, id))
	return b, one("board", err)
}

// BoardSlugTaken reports whether a board, archived or not, has slug.
func (r Reader) BoardSlugTaken(ctx context.Context, slug string) (bool, error) {
	var n int
	err := r.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM boards WHERE slug = ?`, slug).Scan(&n)
	return n > 0, one("boards", err)
}

// Boards lists every board by slug.
func (r Reader) Boards(ctx context.Context) ([]Board, error) {
	return list(ctx, r.q, "boards", scanBoard, `SELECT `+boardCols+` FROM boards b ORDER BY b.slug`)
}

// BoardsOf lists the boards member is on, by slug.
func (r Reader) BoardsOf(ctx context.Context, memberID int64) ([]Board, error) {
	return list(ctx, r.q, "boards", scanBoard, `
		SELECT `+boardCols+` FROM boards b JOIN board_members bm ON bm.board_id = b.id
		WHERE bm.member_id = ? ORDER BY b.slug`, memberID)
}

// IsBoardMember reports whether member is on board.
func (r Reader) IsBoardMember(ctx context.Context, boardID, memberID int64) (bool, error) {
	var n int
	err := r.q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM board_members WHERE board_id = ? AND member_id = ?`, boardID, memberID).Scan(&n)
	return n > 0, one("board membership", err)
}

// BoardMembers lists a board's members by handle.
func (r Reader) BoardMembers(ctx context.Context, boardID int64) ([]Member, error) {
	return list(ctx, r.q, "board members", scanMember, `
		SELECT `+memberCols+` FROM members WHERE id IN (SELECT member_id FROM board_members WHERE board_id = ?)
		ORDER BY handle`, boardID)
}

// InsertBoard adds b and answers its id.
func (tx *Tx) InsertBoard(ctx context.Context, b Board) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `INSERT INTO boards (slug, name, created_at) VALUES (?, ?, ?)`,
		b.Slug, b.Name, T(b.CreatedAt))
	if err != nil {
		return 0, fmt.Errorf("insert board: %w", err)
	}
	return res.LastInsertId()
}

// SetBoardArchived sets archived_at, or clears it when at is nil.
func (tx *Tx) SetBoardArchived(ctx context.Context, id int64, at *time.Time) error {
	return tx.exec(ctx, "update board", `UPDATE boards SET archived_at = ? WHERE id = ?`, null(at), id)
}

// AddBoardMember puts member on board; it is a no-op when already there.
func (tx *Tx) AddBoardMember(ctx context.Context, boardID, memberID int64, at time.Time) error {
	return tx.exec(ctx, "add board member", `
		INSERT INTO board_members (board_id, member_id, added_at) VALUES (?, ?, ?)
		ON CONFLICT DO NOTHING`, boardID, memberID, T(at))
}

// RemoveBoardMember takes member off board; it is a no-op when not there.
func (tx *Tx) RemoveBoardMember(ctx context.Context, boardID, memberID int64) error {
	return tx.exec(ctx, "remove board member",
		`DELETE FROM board_members WHERE board_id = ? AND member_id = ?`, boardID, memberID)
}

// API tokens

const tokenCols = `x.id, x.member_id, m.handle, x.label, x.created_at, x.last_used_at, x.revoked_at, x.kind`

const tokenFrom = ` FROM api_tokens x JOIN members m ON m.id = x.member_id`

func scanToken(sc scanner) (APIToken, error) {
	var t APIToken
	var created Time
	var used, revoked NullTime
	err := sc.Scan(&t.ID, &t.MemberID, &t.MemberHandle, &t.Label, &created, &used, &revoked, &t.Kind)
	t.CreatedAt, t.LastUsedAt, t.RevokedAt = created.Time, ptr(used), ptr(revoked)
	return t, err
}

// TokenByID reads one token.
func (r Reader) TokenByID(ctx context.Context, id int64) (APIToken, error) {
	t, err := scanToken(r.q.QueryRowContext(ctx, `SELECT `+tokenCols+tokenFrom+` WHERE x.id = ?`, id))
	return t, one("api token", err)
}

// TokenByHash reads the token whose secret hashes to hash.
func (r Reader) TokenByHash(ctx context.Context, hash string) (APIToken, error) {
	t, err := scanToken(r.q.QueryRowContext(ctx, `SELECT `+tokenCols+tokenFrom+` WHERE x.token_hash = ?`, hash))
	return t, one("api token", err)
}

// Tokens lists every token, newest first.
func (r Reader) Tokens(ctx context.Context) ([]APIToken, error) {
	return list(ctx, r.q, "api tokens", scanToken, `SELECT `+tokenCols+tokenFrom+` ORDER BY x.id DESC`)
}

// InsertToken adds t with the hash of its secret and answers its id.
func (tx *Tx) InsertToken(ctx context.Context, t APIToken, hash string) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO api_tokens (member_id, token_hash, label, created_at, kind) VALUES (?, ?, ?, ?, ?)`,
		t.MemberID, hash, t.Label, T(t.CreatedAt), tokenKind(t.Kind))
	if err != nil {
		return 0, fmt.Errorf("insert api token: %w", err)
	}
	return res.LastInsertId()
}

// tokenKind is a token's kind as stored: one issued without one is full.
func tokenKind(k string) string {
	if k == "" {
		return "full"
	}
	return k
}

// RevokeToken sets revoked_at unless it is already set.
func (tx *Tx) RevokeToken(ctx context.Context, id int64, at time.Time) error {
	return tx.exec(ctx, "revoke api token",
		`UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, T(at), id)
}

// TouchToken sets last_used_at.
func (tx *Tx) TouchToken(ctx context.Context, id int64, at time.Time) error {
	return tx.exec(ctx, "touch api token", `UPDATE api_tokens SET last_used_at = ? WHERE id = ?`, T(at), id)
}

// Sign-in links

const linkCols = `x.id, x.member_id, m.handle, x.created_at, x.expires_at, x.used_at`

const linkFrom = ` FROM sign_in_links x JOIN members m ON m.id = x.member_id`

func scanLink(sc scanner) (SignInLink, error) {
	var l SignInLink
	var created, expires Time
	var used NullTime
	err := sc.Scan(&l.ID, &l.MemberID, &l.MemberHandle, &created, &expires, &used)
	l.CreatedAt, l.ExpiresAt, l.UsedAt = created.Time, expires.Time, ptr(used)
	return l, err
}

// SignInLinkByHash reads the link whose token hashes to hash.
func (r Reader) SignInLinkByHash(ctx context.Context, hash string) (SignInLink, error) {
	l, err := scanLink(r.q.QueryRowContext(ctx, `SELECT `+linkCols+linkFrom+` WHERE x.token_hash = ?`, hash))
	return l, one("sign-in link", err)
}

// UnusedSignInLinks lists the links not used and not expired at now, newest
// first.
func (r Reader) UnusedSignInLinks(ctx context.Context, now time.Time) ([]SignInLink, error) {
	return list(ctx, r.q, "sign-in links", scanLink, `
		SELECT `+linkCols+linkFrom+` WHERE x.used_at IS NULL AND x.expires_at > ?
		ORDER BY x.id DESC`, T(now))
}

// InsertSignInLink adds l with the hash of its token and answers its id.
func (tx *Tx) InsertSignInLink(ctx context.Context, l SignInLink, hash string) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO sign_in_links (member_id, token_hash, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		l.MemberID, hash, T(l.CreatedAt), T(l.ExpiresAt))
	if err != nil {
		return 0, fmt.Errorf("insert sign-in link: %w", err)
	}
	return res.LastInsertId()
}

// UseSignInLink marks a link used, only if it is unused and unexpired at now,
// and reports whether it did. The condition is in the update itself, so two
// requests racing for one link cannot both win.
func (tx *Tx) UseSignInLink(ctx context.Context, id int64, now time.Time) (bool, error) {
	res, err := tx.tx.ExecContext(ctx, `
		UPDATE sign_in_links SET used_at = ? WHERE id = ? AND used_at IS NULL AND expires_at > ?`,
		T(now), id, T(now))
	if err != nil {
		return false, fmt.Errorf("use sign-in link: %w", err)
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// Sessions

const sessionCols = `x.id, x.member_id, m.handle, x.created_at, x.last_seen_at, x.revoked_at`

const sessionFrom = ` FROM sessions x JOIN members m ON m.id = x.member_id`

func scanSession(sc scanner) (Session, error) {
	var s Session
	var created, seen Time
	var revoked NullTime
	err := sc.Scan(&s.ID, &s.MemberID, &s.MemberHandle, &created, &seen, &revoked)
	s.CreatedAt, s.LastSeenAt, s.RevokedAt = created.Time, seen.Time, ptr(revoked)
	return s, err
}

// SessionByID reads one session.
func (r Reader) SessionByID(ctx context.Context, id int64) (Session, error) {
	s, err := scanSession(r.q.QueryRowContext(ctx, `SELECT `+sessionCols+sessionFrom+` WHERE x.id = ?`, id))
	return s, one("session", err)
}

// SessionByHash reads the session whose token hashes to hash.
func (r Reader) SessionByHash(ctx context.Context, hash string) (Session, error) {
	s, err := scanSession(r.q.QueryRowContext(ctx, `SELECT `+sessionCols+sessionFrom+` WHERE x.token_hash = ?`, hash))
	return s, one("session", err)
}

// LiveSessions lists the sessions neither revoked nor last seen before
// seenSince, newest first.
func (r Reader) LiveSessions(ctx context.Context, seenSince time.Time) ([]Session, error) {
	return list(ctx, r.q, "sessions", scanSession, `
		SELECT `+sessionCols+sessionFrom+` WHERE x.revoked_at IS NULL AND x.last_seen_at > ?
		ORDER BY x.id DESC`, T(seenSince))
}

// InsertSession adds s with the hash of its token and answers its id.
func (tx *Tx) InsertSession(ctx context.Context, s Session, hash string) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO sessions (member_id, token_hash, created_at, last_seen_at) VALUES (?, ?, ?, ?)`,
		s.MemberID, hash, T(s.CreatedAt), T(s.LastSeenAt))
	if err != nil {
		return 0, fmt.Errorf("insert session: %w", err)
	}
	return res.LastInsertId()
}

// RevokeSession sets revoked_at unless it is already set.
func (tx *Tx) RevokeSession(ctx context.Context, id int64, at time.Time) error {
	return tx.exec(ctx, "revoke session",
		`UPDATE sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, T(at), id)
}

// TouchSession sets last_seen_at.
func (tx *Tx) TouchSession(ctx context.Context, id int64, at time.Time) error {
	return tx.exec(ctx, "touch session", `UPDATE sessions SET last_seen_at = ? WHERE id = ?`, T(at), id)
}

// Instance settings

// Settings reads the instance settings.
func (r Reader) Settings(ctx context.Context) (Settings, error) {
	var s Settings
	err := r.q.QueryRowContext(ctx,
		`SELECT default_time_zone, public_url FROM instance_settings WHERE id = 1`).Scan(&s.DefaultTimeZone, &s.PublicURL)
	return s, one("instance settings", err)
}

// SetDefaultTimeZone sets the instance's default time zone.
func (tx *Tx) SetDefaultTimeZone(ctx context.Context, tz string) error {
	return tx.exec(ctx, "update settings", `UPDATE instance_settings SET default_time_zone = ? WHERE id = 1`, tz)
}

// SetPublicURL records the URL the server was started with.
func (tx *Tx) SetPublicURL(ctx context.Context, u string) error {
	return tx.exec(ctx, "update settings", `UPDATE instance_settings SET public_url = ? WHERE id = 1`, u)
}

// Helpers

func (tx *Tx) exec(ctx context.Context, what, query string, args ...any) error {
	if _, err := tx.tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func list[T any](ctx context.Context, q querier, what string, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", what, err)
	}
	defer rows.Close() //nolint:errcheck
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("list %s: %w", what, err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// DeleteExpiredSignInLinks removes the sign-in links that expired before
// now, used or not, and answers how many there were.
func (tx *Tx) DeleteExpiredSignInLinks(ctx context.Context, now time.Time) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `DELETE FROM sign_in_links WHERE expires_at < ?`, T(now))
	if err != nil {
		return 0, fmt.Errorf("delete expired sign-in links: %w", err)
	}
	return res.RowsAffected()
}
