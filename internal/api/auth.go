package api

import (
	"context"
	"encoding/json"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
)

// SessionCookie is the name of the browser session cookie.
const SessionCookie = "koll_session"

// metaPublic marks an operation anyone may call, signed in or not. Every
// other operation refuses a request without a member.
const metaPublic = "koll-public"

// public marks op as callable without signing in.
func public(op huma.Operation) huma.Operation {
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[metaPublic] = true
	return op
}

type ctxKey int

const (
	memberKey ctxKey = iota
	reqInfoKey
)

// reqInfo is what the auth middleware and the router tell the request log,
// which runs outside them and so cannot see the context or the request they
// make.
type reqInfo struct {
	member string
	route  string // the pattern the request matched; empty when none did
}

// caller is who a request was authenticated as: a member, with the API
// token they sent if any, and the task session the request was sent in.
type caller struct {
	member   domain.Member
	byCookie bool
	token    domain.APIToken // ID 0 when signed in by cookie
	session  *domain.TaskSession
}

func callerOf(ctx context.Context) (caller, bool) {
	c, ok := ctx.Value(memberKey).(caller)
	return c, ok
}

// actor is the domain actor for an authenticated request. Operations that are
// not public never run without one.
func actor(ctx context.Context) domain.Actor {
	c, _ := callerOf(ctx)
	a := domain.MemberActor(c.member.ID)
	if c.token.ID != 0 {
		a = a.WithToken(c.token.ID, c.token.Kind == domain.TokenSession)
	}
	if c.session != nil {
		a = a.InSession(c.session.ID)
	}
	return a
}

// authenticate resolves the request's credentials to a member before anything
// else sees it. A bearer token that does not authenticate is refused outright:
// the client asked to act as someone and cannot. A session cookie that does
// not is ignored, so a browser holding an old cookie can still open a sign-in
// link. A request that changes state with a cookie must come from the
// server's own origin, since a browser attaches the cookie to a cross-site
// form post too. A request sent in a task session (the Koll-Session
// header) is refused once that session has ended, whatever it asks.
func (s *server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		var c caller
		found := false
		if h := r.Header.Get("Authorization"); h != "" {
			token, ok := strings.CutPrefix(h, "Bearer ")
			if !ok {
				writeError(w, http.StatusUnauthorized, domain.CodeUnauthenticated, "the Authorization header must be: Bearer <token>")
				return
			}
			m, t, err := s.svc.AuthenticateToken(ctx, strings.TrimSpace(token))
			if err != nil {
				s.writeDomainError(w, err)
				return
			}
			c, found = caller{member: m, token: t}, true
		} else if ck, err := r.Cookie(SessionCookie); err == nil && ck.Value != "" {
			m, renewed, err := s.svc.AuthenticateSession(ctx, ck.Value)
			if de, ok := domain.AsError(err); ok && de.Code == domain.CodeUnauthenticated {
				err = nil // treated as signed out
			} else if err != nil {
				s.writeDomainError(w, err)
				return
			} else {
				c, found = caller{member: m, byCookie: true}, true
				if renewed {
					http.SetCookie(w, s.sessionCookie(ck.Value))
				}
			}
		}
		if found {
			if info, ok := ctx.Value(reqInfoKey).(*reqInfo); ok {
				info.member = c.member.Handle
			}
			if c.byCookie && !safeMethod(r.Method) && !s.sameOrigin(r) {
				writeError(w, http.StatusForbidden, domain.CodeForbidden,
					"a request that changes something with a session cookie must come from "+s.origin)
				return
			}
			if h := r.Header.Get(types.SessionHeader); h != "" {
				id, err := strconv.ParseInt(h, 10, 64)
				if err != nil || id <= 0 {
					writeError(w, http.StatusBadRequest, domain.CodeInvalid, types.SessionHeader+" must be a task session's id")
					return
				}
				ts, err := s.svc.ResolveSession(ctx, c.member.ID, id)
				if err != nil {
					s.writeDomainError(w, err)
					return
				}
				c.session = &ts
			}
			ctx = context.WithValue(ctx, memberKey, c)
			s.svc.Seen(actor(ctx))
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// sameOrigin reports whether the request's Origin header is the public URL's
// origin. A missing Origin is not same-origin: every browser sends one on a
// POST.
func (s *server) sameOrigin(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Origin"), s.origin)
}

// requireMember is the Huma middleware that refuses an operation not marked
// public when the request has no member, so a forgotten check fails closed.
func requireMember(a huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if op := ctx.Operation(); op != nil {
			if pub, _ := op.Metadata[metaPublic].(bool); pub {
				next(ctx)
				return
			}
		}
		if _, ok := callerOf(ctx.Context()); !ok {
			_ = huma.WriteErr(a, ctx, http.StatusUnauthorized,
				"not signed in: send Authorization: Bearer <token>, or sign in with a link from an admin")
			return
		}
		next(ctx)
	}
}

// writeError writes an error body outside Huma, in the same shape.
func writeError(w http.ResponseWriter, status int, code domain.Code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(types.Error{Code: string(code), Message: msg})
}

func (s *server) writeDomainError(w http.ResponseWriter, err error) {
	e := s.fail(err).(*errorResponse)
	writeError(w, e.status, domain.Code(e.Code), e.Message)
}

// sessionCookie carries a session's secret. HttpOnly keeps it from scripts;
// SameSite=Lax keeps it off cross-site posts (the Origin check is the other
// half); Secure is dropped only for a server on plain http on this machine,
// where a browser would otherwise never send it back.
func (s *server) sessionCookie(secret string) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookie,
		Value:    secret,
		Path:     "/",
		MaxAge:   int(domain.SessionLifetime.Seconds()),
		HttpOnly: true,
		Secure:   s.secureCookies,
		SameSite: http.SameSiteLaxMode,
	}
}

// originOf is a URL's scheme and host, as a browser writes it in Origin.
func originOf(u *url.URL) string { return strings.ToLower(u.Scheme + "://" + u.Host) }

// secureCookiesFor reports whether cookies need Secure: everywhere except
// plain http on a loopback name.
func secureCookiesFor(u *url.URL) bool {
	if u.Scheme != "http" {
		return true
	}
	h := u.Hostname()
	if h == "localhost" {
		return false
	}
	ip := net.ParseIP(h)
	return ip == nil || !ip.IsLoopback()
}

// The sign-in pages are rendered on the server, so signing in works without
// the web app and never depends on its scripts.

var signInPage = template.Must(template.New("sign-in").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>Sign in to Koll</title>
<style>
body { font-family: system-ui, sans-serif; max-width: 26rem; margin: 4rem auto; padding: 0 1rem; line-height: 1.5; }
button { font: inherit; font-size: 1.1rem; padding: .7rem 1.4rem; border-radius: .4rem; border: 0; background: #1d4ed8; color: #fff; width: 100%; }
.muted { color: #666; font-size: .9rem; }
</style>
</head>
<body>
{{if .Member}}
<h1>Sign in to Koll</h1>
<p>You are signing in as <strong>{{.Member.DisplayName}}</strong> (@{{.Member.Handle}}).</p>
<form method="post">
<button type="submit">Sign in</button>
</form>
<p class="muted">The link works once. If this is not you, close this page.</p>
{{else}}
<h1>This link does not work</h1>
<p>{{.Message}}</p>
{{end}}
</body>
</html>
`))

type signInView struct {
	Member  *domain.Member
	Message string
}

func (s *server) renderSignIn(w http.ResponseWriter, status int, v signInView) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	// The token is in the URL; never pass it on to another site. Not
	// no-referrer: under it a browser sends the Sign in button's same-origin
	// POST with "Origin: null", which the origin check must refuse.
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := signInPage.Execute(w, v); err != nil {
		s.log.Warn("render sign-in page", zap.Error(err))
	}
}

func (s *server) linkFailed(w http.ResponseWriter, err error) {
	if de, ok := domain.AsError(err); ok && de.Code == domain.CodeNotFound {
		s.renderSignIn(w, http.StatusNotFound, signInView{Message: de.Message})
		return
	}
	s.log.Error("sign-in link", zap.Error(err))
	s.renderSignIn(w, http.StatusInternalServerError, signInView{Message: "The server failed to handle the link; try again."})
}

// getSignInLink shows who a link signs in, without using it up: chat apps
// open links to build previews.
func (s *server) getSignInLink(w http.ResponseWriter, r *http.Request) {
	m, err := s.svc.SignInLinkMember(r.Context(), r.PathValue("token"))
	if err != nil {
		s.linkFailed(w, err)
		return
	}
	s.renderSignIn(w, http.StatusOK, signInView{Member: &m})
}

// postSignInLink uses up the link, starts a session and goes to the app.
func (s *server) postSignInLink(w http.ResponseWriter, r *http.Request) {
	// Without this, another site could sign a visitor in as someone else by
	// posting a link of its own.
	if !s.sameOrigin(r) {
		s.renderSignIn(w, http.StatusForbidden, signInView{
			Message: "Open the link in your browser and press Sign in there (the request did not come from " + s.origin + ").",
		})
		return
	}
	secret, _, err := s.svc.SignIn(r.Context(), r.PathValue("token"))
	if err != nil {
		s.linkFailed(w, err)
		return
	}
	http.SetCookie(w, s.sessionCookie(secret))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// postSignOut ends the browser's session and clears its cookie. A request
// carrying a live session has already passed the Origin check.
func (s *server) postSignOut(w http.ResponseWriter, r *http.Request) {
	if ck, err := r.Cookie(SessionCookie); err == nil && ck.Value != "" {
		if _, signedIn := callerOf(r.Context()); signedIn {
			if err := s.svc.SignOut(r.Context(), ck.Value); err != nil {
				s.writeDomainError(w, err)
				return
			}
		}
	}
	gone := s.sessionCookie("")
	gone.MaxAge = -1
	http.SetCookie(w, gone)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// redactPath keeps tokens in paths out of the request log.
func redactPath(p string) string {
	if strings.HasPrefix(p, domain.LinkPath) {
		return domain.LinkPath + "REDACTED"
	}
	return p
}
