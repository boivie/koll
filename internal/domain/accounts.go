package domain

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"

	"github.com/boivie/koll/internal/slug"
	"github.com/boivie/koll/internal/store"
)

// The account types are the store's rows: they carry no secrets, and the
// domain adds nothing to them.
type (
	Member     = store.Member
	Board      = store.Board
	APIToken   = store.APIToken
	SignInLink = store.SignInLink
	Session    = store.Session
	Settings   = store.Settings
)

// Member kinds.
const (
	KindHuman = "human"
	KindAgent = "agent"
)

// maxNameLen bounds display names and board names, which are shown in lists
// and notifications.
const maxNameLen = 100

// handlePattern: a lowercase letter, then letters, digits and single hyphens,
// so a handle reads cleanly after an @ and ends where a mention's word ends.
var handlePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

const maxHandleLen = 32

// reservedHandles are the pool names an owner or ask target can be; a member
// with one of these handles would make them ambiguous.
var reservedHandles = map[string]bool{KindHuman: true, KindAgent: true}

// reservedBoardSlugs are top-level paths the server and the web app use, so a
// board's web URL (/<board>) can never shadow one.
var reservedBoardSlugs = map[string]bool{
	"api": true, "auth": true, "admin": true, "assets": true, "static": true,
	"me": true, "needs": true, "waiting": true, "since": true, "boards": true,
	"settings": true, "login": true, "logout": true, "favicon-ico": true, "docs": true,
	"manifest-json": true, "robots-txt": true, "new": true,
}

func checkHandle(h string) error {
	switch {
	case reservedHandles[h]:
		return Errorf(CodeInvalid, "handle %q is reserved: %q and %q name the pools of all humans and all agents", h, KindHuman, KindAgent)
	case len(h) > maxHandleLen || !handlePattern.MatchString(h):
		return Errorf(CodeInvalid, "handle %q: use 1-%d lowercase letters, digits and single hyphens, starting with a letter (such as victor or pm-2)", h, maxHandleLen)
	}
	return nil
}

// cleanName trims a name and checks it is present and not too long.
func cleanName(what, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", Errorf(CodeInvalid, "%s is required", what)
	}
	if utf8.RuneCountInString(s) > maxNameLen {
		return "", Errorf(CodeInvalid, "%s is longer than %d characters", what, maxNameLen)
	}
	return s, nil
}

// checkTimeZone accepts an IANA zone name such as Europe/Stockholm. "Local"
// is refused: it would mean the server's zone, which the caller cannot see.
func checkTimeZone(tz string) error {
	if tz == "" || tz == "Local" {
		return Errorf(CodeInvalid, "time zone %q: give an IANA name such as Europe/Stockholm or UTC", tz)
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return Errorf(CodeInvalid, "time zone %q is not a known IANA zone name, such as Europe/Stockholm or UTC", tz)
	}
	return nil
}

// notFound turns the store's ErrNotFound into a not_found refusal with msg.
func notFound(err error, format string, args ...any) error {
	if errors.Is(err, store.ErrNotFound) {
		return Errorf(CodeNotFound, format, args...)
	}
	return err
}

// caller loads the acting member inside the command's transaction, so a rule
// checks who they are now rather than when the request was authenticated.
func (c *cmd) caller() (Member, error) {
	id, ok := c.actor.MemberID()
	if !ok {
		return Member{}, Errorf(CodeForbidden, "only a member can do this")
	}
	m, err := c.tx.MemberByID(c.ctx, id)
	if err != nil {
		return Member{}, notFound(err, "no member with id %d", id)
	}
	if m.DisabledAt != nil {
		return Member{}, Errorf(CodeUnauthenticated, "member %s is disabled", m.Handle)
	}
	return m, nil
}

// requireAdmin refuses anyone but an admin human or the operator. Agents get
// their own code, so an agent's harness can tell "never for you" from "ask an
// admin".
func (c *cmd) requireAdmin() error {
	if c.actor.IsOperator() {
		return nil
	}
	m, err := c.caller()
	if err != nil {
		return err
	}
	return checkAdmin(m)
}

func checkAdmin(m Member) error {
	switch {
	case m.Kind == KindAgent:
		return Errorf(CodeForbiddenForAgents, "agents cannot manage members, boards, tokens or settings; ask an admin")
	case !m.IsAdmin:
		return Errorf(CodeForbidden, "only an admin can do this; ask an admin")
	}
	return nil
}

// audit logs an admin action. Admin actions are not task history (history is
// per task), so the log is their record.
func (s *Service) audit(actor Actor, action string, fields ...zap.Field) {
	who := zap.String("actor", "operator")
	if id, ok := actor.MemberID(); ok {
		who = zap.Int64("actor_id", id)
	}
	s.log.Info("admin action", append([]zap.Field{zap.String("action", action), who}, fields...)...)
}

// readAdmin checks that actor may read admin views, outside a command.
func (s *Service) readAdmin(ctx context.Context, actor Actor) error {
	if actor.IsOperator() {
		return nil
	}
	id, ok := actor.MemberID()
	if !ok {
		return Errorf(CodeForbidden, "only a member can do this")
	}
	m, err := s.store.MemberByID(ctx, id)
	if err != nil {
		return notFound(err, "no member with id %d", id)
	}
	if m.DisabledAt != nil {
		return Errorf(CodeUnauthenticated, "member %s is disabled", m.Handle)
	}
	return checkAdmin(m)
}

// Members

// NewMember is what CreateMember needs.
type NewMember struct {
	Handle      string
	DisplayName string // defaults to the handle
	Kind        string
	IsAdmin     bool
}

// CreateMember adds a human or an agent. Admin only.
func (s *Service) CreateMember(ctx context.Context, actor Actor, nm NewMember) (Member, error) {
	var m Member
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		var err error
		m, err = c.createMember(nm)
		return err
	})
	if err != nil {
		return Member{}, err
	}
	s.audit(actor, "member.created", zap.String("member", m.Handle), zap.String("kind", m.Kind), zap.Bool("admin", m.IsAdmin))
	return m, nil
}

func (c *cmd) createMember(nm NewMember) (Member, error) {
	if err := checkHandle(nm.Handle); err != nil {
		return Member{}, err
	}
	if nm.Kind != KindHuman && nm.Kind != KindAgent {
		return Member{}, Errorf(CodeInvalid, "kind %q: want %s or %s", nm.Kind, KindHuman, KindAgent)
	}
	if nm.IsAdmin && nm.Kind != KindHuman {
		return Member{}, Errorf(CodeInvalid, "only humans can be admins")
	}
	if nm.DisplayName == "" {
		nm.DisplayName = nm.Handle
	}
	name, err := cleanName("display name", nm.DisplayName)
	if err != nil {
		return Member{}, err
	}
	if _, err := c.tx.MemberByHandle(c.ctx, nm.Handle); err == nil {
		return Member{}, Errorf(CodeConflict, "handle %q is taken", nm.Handle)
	} else if !errors.Is(err, store.ErrNotFound) {
		return Member{}, err
	}
	m := Member{Handle: nm.Handle, DisplayName: name, Kind: nm.Kind, IsAdmin: nm.IsAdmin, CreatedAt: c.now}
	m.ID, err = c.tx.InsertMember(c.ctx, m)
	return m, err
}

// MemberChange is what UpdateMember changes; nil leaves a field as it is.
type MemberChange struct {
	IsAdmin  *bool
	Disabled *bool
}

// UpdateMember makes a member an admin or not, and disables or re-enables
// them. Admin only. An admin cannot demote or disable themselves, so an
// instance is never left without the admin who was using it.
func (s *Service) UpdateMember(ctx context.Context, actor Actor, handle string, ch MemberChange) (Member, error) {
	var m Member
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		var err error
		m, err = c.tx.MemberByHandle(c.ctx, handle)
		if err != nil {
			return notFound(err, "no member %q", handle)
		}
		self := false
		if id, ok := actor.MemberID(); ok && id == m.ID {
			self = true
		}
		if ch.IsAdmin != nil && *ch.IsAdmin != m.IsAdmin {
			if *ch.IsAdmin && m.Kind != KindHuman {
				return Errorf(CodeInvalid, "only humans can be admins; %s is an agent", m.Handle)
			}
			if self {
				return Errorf(CodeInvalid, "you cannot remove your own admin rights; ask another admin")
			}
			if err := c.tx.SetMemberAdmin(c.ctx, m.ID, *ch.IsAdmin); err != nil {
				return err
			}
			m.IsAdmin = *ch.IsAdmin
		}
		if ch.Disabled != nil && *ch.Disabled != (m.DisabledAt != nil) {
			if self {
				return Errorf(CodeInvalid, "you cannot disable yourself; ask another admin")
			}
			var at *time.Time
			if *ch.Disabled {
				now := c.now
				at = &now
			}
			if err := c.tx.SetMemberDisabled(c.ctx, m.ID, at); err != nil {
				return err
			}
			m.DisabledAt = at
		}
		return nil
	})
	if err != nil {
		return Member{}, err
	}
	s.audit(actor, "member.updated", zap.String("member", m.Handle), zap.Bool("admin", m.IsAdmin), zap.Bool("disabled", m.DisabledAt != nil))
	return m, nil
}

// Members lists every member. Admin only.
func (s *Service) Members(ctx context.Context, actor Actor) ([]Member, error) {
	if err := s.readAdmin(ctx, actor); err != nil {
		return nil, err
	}
	return s.store.Members(ctx)
}

// Boards

// BoardWithMembers is a board and who is on it.
type BoardWithMembers struct {
	Board
	Members []Member
}

// NewBoard is what CreateBoard needs.
type NewBoard struct {
	Name string
	Slug string // generated from the name when empty
}

// CreateBoard adds a board with nobody on it. Admin only.
func (s *Service) CreateBoard(ctx context.Context, actor Actor, nb NewBoard) (Board, error) {
	var b Board
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		name, err := cleanName("board name", nb.Name)
		if err != nil {
			return err
		}
		taken := func(s string) (bool, error) {
			if reservedBoardSlugs[s] {
				return true, nil
			}
			return c.tx.BoardSlugTaken(c.ctx, s)
		}
		sl := nb.Slug
		if sl != "" {
			if !slug.Valid(sl) {
				return Errorf(CodeInvalid, "slug %q: use lowercase letters, digits and single hyphens, at most %d characters", sl, slug.MaxLen)
			}
			if reservedBoardSlugs[sl] {
				return Errorf(CodeInvalid, "slug %q is reserved for the server's own paths; choose another", sl)
			}
			used, err := taken(sl)
			if err != nil {
				return err
			}
			if used {
				return Errorf(CodeConflict, "a board with slug %q exists; choose another", sl)
			}
		} else if sl, err = slug.Unique(slug.Make(name), "board", taken); err != nil {
			return err
		}
		b = Board{Slug: sl, Name: name, CreatedAt: c.now}
		b.ID, err = c.tx.InsertBoard(c.ctx, b)
		return err
	})
	if err != nil {
		return Board{}, err
	}
	s.audit(actor, "board.created", zap.String("board", b.Slug))
	return b, nil
}

// SetBoardArchived archives a board, or brings it back. Admin only.
func (s *Service) SetBoardArchived(ctx context.Context, actor Actor, boardSlug string, archived bool) (Board, error) {
	var b Board
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		var err error
		b, err = c.tx.BoardBySlug(c.ctx, boardSlug)
		if err != nil {
			return notFound(err, "no board %q", boardSlug)
		}
		if archived == (b.ArchivedAt != nil) {
			return nil
		}
		var at *time.Time
		if archived {
			now := c.now
			at = &now
		}
		b.ArchivedAt = at
		return c.tx.SetBoardArchived(c.ctx, b.ID, at)
	})
	if err != nil {
		return Board{}, err
	}
	s.audit(actor, "board.archived", zap.String("board", b.Slug), zap.Bool("archived", archived))
	return b, nil
}

// AdminBoards lists every board with its members. Admin only.
func (s *Service) AdminBoards(ctx context.Context, actor Actor) ([]BoardWithMembers, error) {
	if err := s.readAdmin(ctx, actor); err != nil {
		return nil, err
	}
	boards, err := s.store.Boards(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]BoardWithMembers, len(boards))
	for i, b := range boards {
		out[i].Board = b
		if out[i].Members, err = s.store.BoardMembers(ctx, b.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SetBoardMember puts a member on a board, or takes them off. Admin only.
// Either is a no-op when it is already so.
func (s *Service) SetBoardMember(ctx context.Context, actor Actor, boardSlug, handle string, on bool) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		b, err := c.tx.BoardBySlug(c.ctx, boardSlug)
		if err != nil {
			return notFound(err, "no board %q", boardSlug)
		}
		m, err := c.tx.MemberByHandle(c.ctx, handle)
		if err != nil {
			return notFound(err, "no member %q", handle)
		}
		if on {
			return c.tx.AddBoardMember(c.ctx, b.ID, m.ID, c.now)
		}
		return c.tx.RemoveBoardMember(c.ctx, b.ID, m.ID)
	})
	if err != nil {
		return err
	}
	action := "board.member_removed"
	if on {
		action = "board.member_added"
	}
	s.audit(actor, action, zap.String("board", boardSlug), zap.String("member", handle))
	return nil
}

// boardReader is what visibleBoard reads through: the read pool for a query,
// the transaction for a command.
type boardReader interface {
	BoardBySlug(ctx context.Context, slug string) (store.Board, error)
	IsBoardMember(ctx context.Context, boardID, memberID int64) (bool, error)
}

// visibleBoard is the board with this slug if the member is on it. A board
// the member is not on answers not_found, exactly like one that does not
// exist, so a non-member learns nothing of it.
func visibleBoard(ctx context.Context, r boardReader, memberID int64, boardSlug string) (Board, error) {
	missing := Errorf(CodeNotFound, "no board %q among your boards", boardSlug)
	b, err := r.BoardBySlug(ctx, boardSlug)
	if errors.Is(err, store.ErrNotFound) {
		return Board{}, missing
	}
	if err != nil {
		return Board{}, err
	}
	on, err := r.IsBoardMember(ctx, b.ID, memberID)
	if err != nil {
		return Board{}, err
	}
	if !on {
		return Board{}, missing
	}
	return b, nil
}

// BoardFor answers a board the actor is on, with its members.
func (s *Service) BoardFor(ctx context.Context, actor Actor, boardSlug string) (BoardWithMembers, error) {
	id, ok := actor.MemberID()
	if !ok {
		return BoardWithMembers{}, Errorf(CodeNotFound, "no board %q among your boards", boardSlug)
	}
	b, err := visibleBoard(ctx, s.store, id, boardSlug)
	if err != nil {
		return BoardWithMembers{}, err
	}
	ms, err := s.store.BoardMembers(ctx, b.ID)
	if err != nil {
		return BoardWithMembers{}, err
	}
	return BoardWithMembers{Board: b, Members: ms}, nil
}

// Me

// Me is the acting member, the boards they are on and the time zone their
// times are read in.
type Me struct {
	Member
	// EffectiveTimeZone is the member's own zone, else the instance default.
	EffectiveTimeZone string
	Boards            []Board
}

// Me answers who the actor is.
func (s *Service) Me(ctx context.Context, actor Actor) (Me, error) {
	id, ok := actor.MemberID()
	if !ok {
		return Me{}, Errorf(CodeUnauthenticated, "not signed in")
	}
	m, err := s.store.MemberByID(ctx, id)
	if err != nil {
		return Me{}, notFound(err, "no member with id %d", id)
	}
	set, err := s.store.Settings(ctx)
	if err != nil {
		return Me{}, err
	}
	boards, err := s.store.BoardsOf(ctx, id)
	if err != nil {
		return Me{}, err
	}
	tz := m.TimeZone
	if tz == "" {
		tz = set.DefaultTimeZone
	}
	return Me{Member: m, EffectiveTimeZone: tz, Boards: boards}, nil
}

// SetMyTimeZone sets the actor's own time zone; "" goes back to the instance
// default. Any member may.
func (s *Service) SetMyTimeZone(ctx context.Context, actor Actor, tz string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		m, err := c.caller()
		if err != nil {
			return err
		}
		if tz != "" {
			if err := checkTimeZone(tz); err != nil {
				return err
			}
		}
		return c.tx.SetMemberTimeZone(c.ctx, m.ID, tz)
	})
	return err
}

// Settings

// Settings reads the instance settings. Admin only.
func (s *Service) Settings(ctx context.Context, actor Actor) (Settings, error) {
	if err := s.readAdmin(ctx, actor); err != nil {
		return Settings{}, err
	}
	return s.store.Settings(ctx)
}

// SetDefaultTimeZone sets the zone members without their own read times in.
// Admin only.
func (s *Service) SetDefaultTimeZone(ctx context.Context, actor Actor, tz string) (Settings, error) {
	var set Settings
	_, err := s.run(ctx, actor, func(c *cmd) error {
		if err := c.requireAdmin(); err != nil {
			return err
		}
		if err := checkTimeZone(tz); err != nil {
			return err
		}
		if err := c.tx.SetDefaultTimeZone(c.ctx, tz); err != nil {
			return err
		}
		var err error
		set, err = c.tx.Settings(c.ctx)
		return err
	})
	if err != nil {
		return Settings{}, err
	}
	s.audit(actor, "settings.updated", zap.String("default_time_zone", tz))
	return set, nil
}
