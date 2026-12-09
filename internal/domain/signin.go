package domain

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/boivie/koll/internal/auth"
	"github.com/boivie/koll/internal/store"
)

const (
	// SignInLinkTTL is how long a sign-in link stays usable: long enough to
	// survive a weekend in a chat app.
	SignInLinkTTL = 7 * 24 * time.Hour
	// SessionLifetime is how long a session lasts after it was last seen, so
	// a phone in use stays signed in.
	SessionLifetime = 365 * 24 * time.Hour
	// touchEvery bounds how often a request writes last_used_at or
	// last_seen_at: per minute is precise enough to show, and it keeps reads
	// from each taking the write lock.
	touchEvery = time.Minute
)

// LinkPath is the path a sign-in link token is opened at.
const LinkPath = "/auth/link/"

// IssuedLink is a new sign-in link. URL holds the token, which is not stored
// anywhere: this is the only time it can be read.
type IssuedLink struct {
	SignInLink
	URL string
}

var errLinkGone = Errorf(CodeNotFound, "this sign-in link is unknown, already used or expired; ask an admin for a new one")

// RecordPublicURL stores the URL the server is reached at, which sign-in links
// are built from, including those `koll serve sign-in-link` prints while the
// server runs.
func (s *Service) RecordPublicURL(ctx context.Context, u string) error {
	_, err := s.run(ctx, OperatorActor(), func(c *cmd) error { return c.tx.SetPublicURL(c.ctx, u) })
	return err
}

// Bootstrap creates the first admin, a human with this handle, and a sign-in
// link for them, if the instance has no members yet. It answers false, and
// does nothing, on an instance that has any.
func (s *Service) Bootstrap(ctx context.Context, handle string) (IssuedLink, bool, error) {
	var link IssuedLink
	created := false
	_, err := s.run(ctx, OperatorActor(), func(c *cmd) error {
		n, err := c.tx.CountMembers(c.ctx)
		if err != nil || n > 0 {
			return err
		}
		m, err := c.createMember(NewMember{Handle: handle, Kind: KindHuman, IsAdmin: true})
		if err != nil {
			return err
		}
		link, err = c.issueSignInLink(m)
		created = err == nil
		return err
	})
	if err != nil {
		return IssuedLink{}, false, err
	}
	if created {
		s.audit(OperatorActor(), "member.created", zap.String("member", handle), zap.String("kind", KindHuman), zap.Bool("admin", true))
	}
	return link, created, nil
}

// IssueSignInLink makes a one-time sign-in link for a human. Admin only (or
// the operator, for an admin who is locked out).
func (s *Service) IssueSignInLink(ctx context.Context, actor Actor, handle string) (IssuedLink, error) {
	var link IssuedLink
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		m, err := c.tx.MemberByHandle(c.ctx, handle)
		if err != nil {
			return notFound(err, "no member %q", handle)
		}
		switch {
		case m.Kind != KindHuman:
			return Errorf(CodeInvalid, "%s is an agent: agents sign in with an API token, not a link", m.Handle)
		case m.DisabledAt != nil:
			return Errorf(CodeInvalid, "%s is disabled; enable them first", m.Handle)
		}
		link, err = c.issueSignInLink(m)
		return err
	})
	if err != nil {
		return IssuedLink{}, err
	}
	s.audit(actor, "sign_in_link.issued", zap.String("member", handle), zap.Int64("link_id", link.ID))
	return link, nil
}

func (c *cmd) issueSignInLink(m Member) (IssuedLink, error) {
	set, err := c.tx.Settings(c.ctx)
	if err != nil {
		return IssuedLink{}, err
	}
	if set.PublicURL == "" {
		return IssuedLink{}, Errorf(CodeInvalid, "the server's public URL is not known yet; start koll serve with --public-url once")
	}
	token, err := auth.NewSecret()
	if err != nil {
		return IssuedLink{}, err
	}
	l := SignInLink{MemberID: m.ID, MemberHandle: m.Handle, CreatedAt: c.now, ExpiresAt: c.now.Add(SignInLinkTTL)}
	if l.ID, err = c.tx.InsertSignInLink(c.ctx, l, auth.Hash(token)); err != nil {
		return IssuedLink{}, err
	}
	return IssuedLink{SignInLink: l, URL: strings.TrimSuffix(set.PublicURL, "/") + LinkPath + token}, nil
}

// SignInLinks lists the links not yet used or expired. Admin only.
func (s *Service) SignInLinks(ctx context.Context, actor Actor) ([]SignInLink, error) {
	if err := s.readAdmin(ctx, actor); err != nil {
		return nil, err
	}
	return s.store.UnusedSignInLinks(ctx, s.clock.Now())
}

// SignInLinkMember is who a sign-in link would sign in, without using it up:
// what the confirmation page shows.
func (s *Service) SignInLinkMember(ctx context.Context, token string) (Member, error) {
	l, err := s.store.SignInLinkByHash(ctx, auth.Hash(token))
	if err != nil {
		return Member{}, notFound(err, "%s", errLinkGone.Message)
	}
	if l.UsedAt != nil || !s.clock.Now().Before(l.ExpiresAt) {
		return Member{}, errLinkGone
	}
	m, err := s.store.MemberByID(ctx, l.MemberID)
	if err != nil {
		return Member{}, err
	}
	if m.DisabledAt != nil {
		return Member{}, errLinkGone
	}
	return m, nil
}

// SignIn uses up a sign-in link and starts a session, answering the session's
// secret (for the cookie) and the member.
func (s *Service) SignIn(ctx context.Context, token string) (string, Member, error) {
	var secret string
	var m Member
	now := s.clock.Now()
	// Not a command: nobody is signed in yet to act, and nothing here belongs
	// in a task's history.
	err := s.store.Tx(ctx, func(tx *store.Tx) error {
		l, err := tx.SignInLinkByHash(ctx, auth.Hash(token))
		if err != nil {
			return notFound(err, "%s", errLinkGone.Message)
		}
		if m, err = tx.MemberByID(ctx, l.MemberID); err != nil {
			return err
		}
		if m.DisabledAt != nil {
			return errLinkGone
		}
		used, err := tx.UseSignInLink(ctx, l.ID, now)
		if err != nil {
			return err
		}
		if !used {
			return errLinkGone
		}
		if secret, err = auth.NewSecret(); err != nil {
			return err
		}
		_, err = tx.InsertSession(ctx, Session{MemberID: m.ID, CreatedAt: now, LastSeenAt: now}, auth.Hash(secret))
		return err
	})
	if err != nil {
		return "", Member{}, err
	}
	s.log.Info("signed in", zap.String("member", m.Handle))
	return secret, m, nil
}

// SignOut ends the session with this secret. An unknown or ended session is
// not an error: the caller is signed out either way.
func (s *Service) SignOut(ctx context.Context, secret string) error {
	return s.store.Tx(ctx, func(tx *store.Tx) error {
		sess, err := tx.SessionByHash(ctx, auth.Hash(secret))
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return tx.RevokeSession(ctx, sess.ID, s.clock.Now())
	})
}

// Sessions lists the sessions still live. Admin only.
func (s *Service) Sessions(ctx context.Context, actor Actor) ([]Session, error) {
	if err := s.readAdmin(ctx, actor); err != nil {
		return nil, err
	}
	return s.store.LiveSessions(ctx, s.clock.Now().Add(-SessionLifetime))
}

// RevokeSession ends a session, signing its browser out. Admin only.
func (s *Service) RevokeSession(ctx context.Context, actor Actor, id int64) (Session, error) {
	var sess Session
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		if err := c.tx.RevokeSession(c.ctx, id, c.now); err != nil {
			return err
		}
		var err error
		sess, err = c.tx.SessionByID(c.ctx, id)
		return notFound(err, "no session %d", id)
	})
	if err != nil {
		return Session{}, err
	}
	s.audit(actor, "session.revoked", zap.Int64("session_id", id), zap.String("member", sess.MemberHandle))
	return sess, nil
}

// API tokens

// CreateToken issues a full API token for a member and answers it with its
// secret, which is not stored and cannot be read again. Admin only.
func (s *Service) CreateToken(ctx context.Context, actor Actor, handle, label string) (APIToken, string, error) {
	return s.IssueToken(ctx, actor, handle, label, TokenFull)
}

// IssueToken is CreateToken for a token of a kind: full, or session-only
// (it writes only to tasks its member has a live task session on).
func (s *Service) IssueToken(ctx context.Context, actor Actor, handle, label, kind string) (APIToken, string, error) {
	if kind == "" {
		kind = TokenFull
	}
	if kind != TokenFull && kind != TokenSession {
		return APIToken{}, "", Errorf(CodeInvalid, "a token's kind is %s or %s, not %q", TokenFull, TokenSession, kind)
	}
	var t APIToken
	var secret string
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		m, err := c.tx.MemberByHandle(c.ctx, handle)
		if err != nil {
			return notFound(err, "no member %q", handle)
		}
		if m.DisabledAt != nil {
			return Errorf(CodeInvalid, "%s is disabled; enable them first", m.Handle)
		}
		label = strings.TrimSpace(label)
		if len(label) > maxNameLen {
			return Errorf(CodeInvalid, "label is longer than %d characters", maxNameLen)
		}
		if secret, err = auth.NewToken(); err != nil {
			return err
		}
		t = APIToken{MemberID: m.ID, MemberHandle: m.Handle, Label: label, CreatedAt: c.now, Kind: kind}
		t.ID, err = c.tx.InsertToken(c.ctx, t, auth.Hash(secret))
		return err
	})
	if err != nil {
		return APIToken{}, "", err
	}
	s.audit(actor, "api_token.created", zap.String("member", handle), zap.Int64("token_id", t.ID), zap.String("kind", kind))
	return t, secret, nil
}

// RevokeToken revokes an API token for good, ending the task sessions it
// started. Admin only.
func (s *Service) RevokeToken(ctx context.Context, actor Actor, id int64) (APIToken, error) {
	var t APIToken
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		if err := c.tx.RevokeToken(c.ctx, id, c.now); err != nil {
			return err
		}
		by, _ := c.actor.MemberID()
		if err := c.endTokenSessions(id, by); err != nil {
			return err
		}
		var err error
		t, err = c.tx.TokenByID(c.ctx, id)
		return notFound(err, "no API token %d", id)
	})
	if err != nil {
		return APIToken{}, err
	}
	s.audit(actor, "api_token.revoked", zap.Int64("token_id", id), zap.String("member", t.MemberHandle))
	return t, nil
}

// Tokens lists every API token. Admin only.
func (s *Service) Tokens(ctx context.Context, actor Actor) ([]APIToken, error) {
	if err := s.readAdmin(ctx, actor); err != nil {
		return nil, err
	}
	return s.store.Tokens(ctx)
}

// Authentication

func errUnauthenticated(format string, args ...any) error {
	return Errorf(CodeUnauthenticated, format, args...)
}

// stale reports whether a last-used stamp is old enough to write again.
func (s *Service) stale(last *time.Time, now time.Time) bool {
	return last == nil || now.Sub(*last) >= touchEvery
}

// AuthenticateToken answers the member an API token acts as, and the token.
// An unknown or revoked token, or one whose member is disabled, is refused.
func (s *Service) AuthenticateToken(ctx context.Context, token string) (Member, APIToken, error) {
	if !strings.HasPrefix(token, auth.TokenPrefix) {
		return Member{}, APIToken{}, errUnauthenticated("not a Koll API token (they start with %s)", auth.TokenPrefix)
	}
	t, err := s.store.TokenByHash(ctx, auth.Hash(token))
	if errors.Is(err, store.ErrNotFound) {
		return Member{}, APIToken{}, errUnauthenticated("unknown API token; ask an admin for one")
	}
	if err != nil {
		return Member{}, APIToken{}, err
	}
	if t.RevokedAt != nil {
		return Member{}, APIToken{}, errUnauthenticated("this API token was revoked; ask an admin for a new one")
	}
	m, err := s.activeMember(ctx, t.MemberID)
	if err != nil {
		return Member{}, APIToken{}, err
	}
	if now := s.clock.Now(); s.stale(t.LastUsedAt, now) {
		if err := s.store.Tx(ctx, func(tx *store.Tx) error { return tx.TouchToken(ctx, t.ID, now) }); err != nil {
			return Member{}, APIToken{}, err
		}
	}
	return m, t, nil
}

// AuthenticateSession answers the member a session cookie belongs to, and
// whether the session was just extended (so the cookie should be sent again
// with a fresh lifetime).
func (s *Service) AuthenticateSession(ctx context.Context, secret string) (Member, bool, error) {
	sess, err := s.store.SessionByHash(ctx, auth.Hash(secret))
	if errors.Is(err, store.ErrNotFound) {
		return Member{}, false, errUnauthenticated("unknown session; sign in again")
	}
	if err != nil {
		return Member{}, false, err
	}
	now := s.clock.Now()
	if sess.RevokedAt != nil || now.Sub(sess.LastSeenAt) >= SessionLifetime {
		return Member{}, false, errUnauthenticated("this session has ended; sign in again")
	}
	m, err := s.activeMember(ctx, sess.MemberID)
	if err != nil {
		return Member{}, false, err
	}
	if !s.stale(&sess.LastSeenAt, now) {
		return m, false, nil
	}
	if err := s.store.Tx(ctx, func(tx *store.Tx) error { return tx.TouchSession(ctx, sess.ID, now) }); err != nil {
		return Member{}, false, err
	}
	return m, true, nil
}

func (s *Service) activeMember(ctx context.Context, id int64) (Member, error) {
	m, err := s.store.MemberByID(ctx, id)
	if err != nil {
		return Member{}, err
	}
	if m.DisabledAt != nil {
		return Member{}, errUnauthenticated("member %s is disabled", m.Handle)
	}
	return m, nil
}
