package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
)

func toMember(m domain.Member) types.Member {
	return types.Member{
		Handle: m.Handle, DisplayName: m.DisplayName, Kind: m.Kind, IsAdmin: m.IsAdmin,
		TimeZone: m.TimeZone, CreatedAt: m.CreatedAt, DisabledAt: m.DisabledAt,
	}
}

func toBoard(b domain.Board, members []domain.Member) types.Board {
	out := types.Board{Slug: b.Slug, Name: b.Name, CreatedAt: b.CreatedAt, ArchivedAt: b.ArchivedAt}
	for _, m := range members {
		out.Members = append(out.Members, types.MemberRef{Handle: m.Handle, DisplayName: m.DisplayName, Kind: m.Kind})
	}
	return out
}

func toLink(l domain.SignInLink) types.SignInLink {
	return types.SignInLink{ID: l.ID, Member: l.MemberHandle, CreatedAt: l.CreatedAt, ExpiresAt: l.ExpiresAt, UsedAt: l.UsedAt}
}

func toToken(t domain.APIToken) types.APIToken {
	return types.APIToken{ID: t.ID, Member: t.MemberHandle, Label: t.Label, CreatedAt: t.CreatedAt,
		LastUsedAt: t.LastUsedAt, RevokedAt: t.RevokedAt, Kind: t.Kind}
}

func toSession(s domain.Session) types.Session {
	return types.Session{ID: s.ID, Member: s.MemberHandle, CreatedAt: s.CreatedAt, LastSeenAt: s.LastSeenAt, RevokedAt: s.RevokedAt}
}

// body wraps a response body for Huma.
type body[T any] struct {
	Body T
}

func out[T any](v T) *body[T] { return &body[T]{Body: v} }

type boardPath struct {
	Board string `path:"board" doc:"The board's slug."`
}

type handlePath struct {
	Handle string `path:"handle" doc:"The member's handle."`
}

type idPath struct {
	ID int64 `path:"id"`
}

func (s *server) registerMe(a huma.API) {
	huma.Register(a, huma.Operation{
		OperationID: "get-me", Method: http.MethodGet, Path: Prefix + "/me",
		Summary: "Who you are, your boards and your time zone", Tags: []string{"me"},
	}, func(ctx context.Context, _ *struct{}) (*body[types.Me], error) {
		return s.me(ctx)
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-me", Method: http.MethodPatch, Path: Prefix + "/me",
		Summary: "Set your own time zone", Tags: []string{"me"},
	}, func(ctx context.Context, in *struct{ Body types.UpdateMe }) (*body[types.Me], error) {
		if in.Body.TimeZone != nil {
			if err := s.svc.SetMyTimeZone(ctx, actor(ctx), *in.Body.TimeZone); err != nil {
				return nil, s.fail(err)
			}
		}
		return s.me(ctx)
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-board", Method: http.MethodGet, Path: Prefix + "/boards/{board}",
		Summary: "A board you are on, with its members", Tags: []string{"boards"},
	}, func(ctx context.Context, in *boardPath) (*body[types.Board], error) {
		b, err := s.svc.BoardFor(ctx, actor(ctx), in.Board)
		if err != nil {
			return nil, s.fail(err)
		}
		return out(toBoard(b.Board, b.Members)), nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-board-presence", Method: http.MethodGet, Path: Prefix + "/boards/{board}/presence",
		Summary: "Who on a board you are on is online, and in which task sessions", Tags: []string{"boards"},
	}, func(ctx context.Context, in *boardPath) (*body[types.BoardPresence], error) {
		ps, err := s.svc.BoardPresence(ctx, actor(ctx), in.Board)
		if err != nil {
			return nil, s.fail(err)
		}
		res := types.BoardPresence{Members: make([]types.MemberPresence, 0, len(ps))}
		for _, p := range ps {
			mp := types.MemberPresence{Handle: p.Handle, Online: p.Online, LastSeenAt: p.LastSeenAt,
				Sessions: make([]types.SessionPresence, 0, len(p.Sessions))}
			for _, sp := range p.Sessions {
				mp.Sessions = append(mp.Sessions, types.SessionPresence{ID: sp.ID, Task: sp.Task, Label: sp.Label,
					Online: sp.Online, LastSeenAt: sp.LastSeenAt})
			}
			res.Members = append(res.Members, mp)
		}
		return out(res), nil
	})
}

func (s *server) me(ctx context.Context) (*body[types.Me], error) {
	me, err := s.svc.Me(ctx, actor(ctx))
	if err != nil {
		return nil, s.fail(err)
	}
	res := types.Me{Member: toMember(me.Member), EffectiveTimeZone: me.EffectiveTimeZone, Boards: []types.Board{},
		Session: callerSession(ctx)}
	if c, _ := callerOf(ctx); c.token.ID != 0 {
		res.TokenKind = c.token.Kind
	}
	for _, b := range me.Boards {
		res.Boards = append(res.Boards, toBoard(b, nil))
	}
	return out(res), nil
}

// adminOp is an operation under /admin.
func adminOp(id, method, path, summary string) huma.Operation {
	return huma.Operation{OperationID: id, Method: method, Path: Prefix + "/admin" + path, Summary: summary, Tags: []string{"admin"}}
}

func created(op huma.Operation) huma.Operation {
	op.DefaultStatus = http.StatusCreated
	return op
}

func (s *server) registerAdmin(a huma.API) {
	// Members

	huma.Register(a, adminOp("list-members", http.MethodGet, "/members", "Every member"),
		func(ctx context.Context, _ *struct{}) (*body[types.Members], error) {
			ms, err := s.svc.Members(ctx, actor(ctx))
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.Members{Members: []types.Member{}}
			for _, m := range ms {
				res.Members = append(res.Members, toMember(m))
			}
			return out(res), nil
		})

	huma.Register(a, created(adminOp("create-member", http.MethodPost, "/members", "Add a human or an agent")),
		func(ctx context.Context, in *struct{ Body types.CreateMember }) (*body[types.Member], error) {
			m, err := s.svc.CreateMember(ctx, actor(ctx), domain.NewMember{
				Handle: in.Body.Handle, DisplayName: in.Body.DisplayName, Kind: in.Body.Kind, IsAdmin: in.Body.IsAdmin,
			})
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toMember(m)), nil
		})

	huma.Register(a, adminOp("update-member", http.MethodPatch, "/members/{handle}", "Make a member admin or not, or disable or enable them"),
		func(ctx context.Context, in *struct {
			Handle string `path:"handle"`
			Body   types.UpdateMember
		}) (*body[types.Member], error) {
			m, err := s.svc.UpdateMember(ctx, actor(ctx), in.Handle, domain.MemberChange{IsAdmin: in.Body.IsAdmin, Disabled: in.Body.Disabled})
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toMember(m)), nil
		})

	// Sign-in links

	huma.Register(a, created(adminOp("create-sign-in-link", http.MethodPost, "/members/{handle}/sign-in-links",
		"Make a one-time sign-in link for a human; its URL is shown only now")),
		func(ctx context.Context, in *handlePath) (*body[types.SignInLink], error) {
			l, err := s.svc.IssueSignInLink(ctx, actor(ctx), in.Handle)
			if err != nil {
				return nil, s.fail(err)
			}
			res := toLink(l.SignInLink)
			res.URL = l.URL
			return out(res), nil
		})

	huma.Register(a, adminOp("list-sign-in-links", http.MethodGet, "/sign-in-links", "Sign-in links not yet used or expired"),
		func(ctx context.Context, _ *struct{}) (*body[types.SignInLinks], error) {
			ls, err := s.svc.SignInLinks(ctx, actor(ctx))
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.SignInLinks{Links: []types.SignInLink{}}
			for _, l := range ls {
				res.Links = append(res.Links, toLink(l))
			}
			return out(res), nil
		})

	// API tokens

	huma.Register(a, created(adminOp("create-api-token", http.MethodPost, "/members/{handle}/tokens",
		"Issue an API token for a member; the token is shown only now")),
		func(ctx context.Context, in *struct {
			Handle string `path:"handle"`
			Body   types.CreateAPIToken
		}) (*body[types.CreatedAPIToken], error) {
			t, secret, err := s.svc.IssueToken(ctx, actor(ctx), in.Handle, in.Body.Label, in.Body.Kind)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(types.CreatedAPIToken{APIToken: toToken(t), Token: secret}), nil
		})

	huma.Register(a, adminOp("list-api-tokens", http.MethodGet, "/tokens", "Every API token"),
		func(ctx context.Context, _ *struct{}) (*body[types.APITokens], error) {
			ts, err := s.svc.Tokens(ctx, actor(ctx))
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.APITokens{Tokens: []types.APIToken{}}
			for _, t := range ts {
				res.Tokens = append(res.Tokens, toToken(t))
			}
			return out(res), nil
		})

	huma.Register(a, adminOp("revoke-api-token", http.MethodPost, "/tokens/{id}/revoke", "Revoke an API token for good"),
		func(ctx context.Context, in *idPath) (*body[types.APIToken], error) {
			t, err := s.svc.RevokeToken(ctx, actor(ctx), in.ID)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toToken(t)), nil
		})

	// Sessions

	huma.Register(a, adminOp("list-sessions", http.MethodGet, "/sessions", "Browser sessions still live"),
		func(ctx context.Context, _ *struct{}) (*body[types.Sessions], error) {
			ss, err := s.svc.Sessions(ctx, actor(ctx))
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.Sessions{Sessions: []types.Session{}}
			for _, x := range ss {
				res.Sessions = append(res.Sessions, toSession(x))
			}
			return out(res), nil
		})

	huma.Register(a, adminOp("revoke-session", http.MethodPost, "/sessions/{id}/revoke", "End a browser session"),
		func(ctx context.Context, in *idPath) (*body[types.Session], error) {
			x, err := s.svc.RevokeSession(ctx, actor(ctx), in.ID)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toSession(x)), nil
		})

	// Boards

	huma.Register(a, adminOp("list-all-boards", http.MethodGet, "/boards", "Every board, with its members"),
		func(ctx context.Context, _ *struct{}) (*body[types.Boards], error) {
			bs, err := s.svc.AdminBoards(ctx, actor(ctx))
			if err != nil {
				return nil, s.fail(err)
			}
			res := types.Boards{Boards: []types.Board{}}
			for _, b := range bs {
				res.Boards = append(res.Boards, toBoard(b.Board, b.Members))
			}
			return out(res), nil
		})

	huma.Register(a, created(adminOp("create-board", http.MethodPost, "/boards", "Create a board")),
		func(ctx context.Context, in *struct{ Body types.CreateBoard }) (*body[types.Board], error) {
			b, err := s.svc.CreateBoard(ctx, actor(ctx), domain.NewBoard{Name: in.Body.Name, Slug: in.Body.Slug})
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toBoard(b, nil)), nil
		})

	huma.Register(a, adminOp("update-board", http.MethodPatch, "/boards/{board}", "Archive a board or bring it back"),
		func(ctx context.Context, in *struct {
			Board string `path:"board"`
			Body  types.UpdateBoard
		}) (*body[types.Board], error) {
			b, err := s.svc.SetBoardArchived(ctx, actor(ctx), in.Board, in.Body.Archived)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(toBoard(b, nil)), nil
		})

	type boardMemberPath struct {
		Board  string `path:"board"`
		Handle string `path:"handle"`
	}
	noContent := func(op huma.Operation) huma.Operation {
		op.DefaultStatus = http.StatusNoContent
		return op
	}
	huma.Register(a, noContent(adminOp("add-board-member", http.MethodPut, "/boards/{board}/members/{handle}", "Put a member on a board")),
		func(ctx context.Context, in *boardMemberPath) (*struct{}, error) {
			return nil, s.fail(s.svc.SetBoardMember(ctx, actor(ctx), in.Board, in.Handle, true))
		})
	huma.Register(a, noContent(adminOp("remove-board-member", http.MethodDelete, "/boards/{board}/members/{handle}", "Take a member off a board")),
		func(ctx context.Context, in *boardMemberPath) (*struct{}, error) {
			return nil, s.fail(s.svc.SetBoardMember(ctx, actor(ctx), in.Board, in.Handle, false))
		})

	// Settings

	huma.Register(a, adminOp("get-settings", http.MethodGet, "/settings", "The instance settings"),
		func(ctx context.Context, _ *struct{}) (*body[types.Settings], error) {
			set, err := s.svc.Settings(ctx, actor(ctx))
			if err != nil {
				return nil, s.fail(err)
			}
			return out(types.Settings{DefaultTimeZone: set.DefaultTimeZone}), nil
		})

	huma.Register(a, adminOp("update-settings", http.MethodPatch, "/settings", "Change the instance settings"),
		func(ctx context.Context, in *struct{ Body types.UpdateSettings }) (*body[types.Settings], error) {
			if in.Body.DefaultTimeZone == nil {
				set, err := s.svc.Settings(ctx, actor(ctx))
				if err != nil {
					return nil, s.fail(err)
				}
				return out(types.Settings{DefaultTimeZone: set.DefaultTimeZone}), nil
			}
			set, err := s.svc.SetDefaultTimeZone(ctx, actor(ctx), *in.Body.DefaultTimeZone)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(types.Settings{DefaultTimeZone: set.DefaultTimeZone}), nil
		})
}
