package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jonboulle/clockwork"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/blob"
	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/store"
)

// fixture is a server with a bootstrapped admin who holds an API token.
type fixture struct {
	t          *testing.T
	srv        *httptest.Server
	svc        *domain.Service
	clock      *clockwork.FakeClock
	logs       *observer.ObservedLogs
	adminToken string
	adminLink  string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	clock := clockwork.NewFakeClockAt(time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC))
	st, err := store.Open(context.Background(), filepath.Join(dir, "koll.db"), store.Options{BackupsDir: filepath.Join(dir, "backups"), Clock: clock})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() }) //nolint:errcheck
	core, logs := observer.New(zap.InfoLevel)
	log := zap.New(core)
	svc := domain.New(st, clock, log)
	blobs, err := blob.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc.UseBlobs(blobs, 1<<20)

	srv := httptest.NewUnstartedServer(nil)
	srv.Start()
	t.Cleanup(srv.Close)
	pub, _ := url.Parse(srv.URL)
	srv.Config.Handler = New(svc, log, pub, nil, nil, nil, NewBroker(svc, log))

	ctx := context.Background()
	if err := svc.RecordPublicURL(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}
	link, created, err := svc.Bootstrap(ctx, "admin")
	if err != nil || !created {
		t.Fatalf("bootstrap: %v, %v", created, err)
	}
	_, token, err := svc.CreateToken(ctx, domain.OperatorActor(), "admin", "tests")
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, srv: srv, svc: svc, clock: clock, logs: logs, adminToken: token, adminLink: link.URL}
}

// req is one request's options.
type req struct {
	token   string // Authorization: Bearer
	cookie  string // the session cookie
	origin  string // the Origin header
	body    any
	yaml    string // a raw body, sent as application/yaml
	session string // the Koll-Session header
}

type resp struct {
	status int
	header http.Header
	body   []byte
}

func (r resp) errCode() string {
	var e types.Error
	_ = json.Unmarshal(r.body, &e)
	return e.Code
}

func (f *fixture) do(method, path string, o req) resp {
	f.t.Helper()
	var rd io.Reader
	if o.body != nil {
		b, err := json.Marshal(o.body)
		if err != nil {
			f.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	if o.yaml != "" {
		rd = strings.NewReader(o.yaml)
	}
	u := path
	if !strings.HasPrefix(u, "http") {
		u = f.srv.URL + path
	}
	r, err := http.NewRequest(method, u, rd)
	if err != nil {
		f.t.Fatal(err)
	}
	if o.body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if o.yaml != "" {
		r.Header.Set("Content-Type", "application/yaml")
	}
	if o.token != "" {
		r.Header.Set("Authorization", "Bearer "+o.token)
	}
	if o.cookie != "" {
		r.AddCookie(&http.Cookie{Name: SessionCookie, Value: o.cookie})
	}
	if o.origin != "" {
		r.Header.Set("Origin", o.origin)
	}
	if o.session != "" {
		r.Header.Set(types.SessionHeader, o.session)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(r)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close() //nolint:errcheck
	b, err := io.ReadAll(res.Body)
	if err != nil {
		f.t.Fatal(err)
	}
	return resp{status: res.StatusCode, header: res.Header, body: b}
}

// admin calls the API as the bootstrapped admin and wants want.
func (f *fixture) admin(method, path string, body any, want int) resp {
	f.t.Helper()
	r := f.do(method, path, req{token: f.adminToken, body: body})
	if r.status != want {
		f.t.Fatalf("%s %s: status %d, want %d: %s", method, path, r.status, want, r.body)
	}
	return r
}

// member creates a member with an API token and answers the token.
func (f *fixture) member(handle, kind string) string {
	f.t.Helper()
	f.admin("POST", "/api/v1/admin/members", types.CreateMember{Handle: handle, Kind: kind}, http.StatusCreated)
	r := f.admin("POST", "/api/v1/admin/members/"+handle+"/tokens", types.CreateAPIToken{Label: "test"}, http.StatusCreated)
	var ct types.CreatedAPIToken
	if err := json.Unmarshal(r.body, &ct); err != nil || !strings.HasPrefix(ct.Token, "koll_") {
		f.t.Fatalf("token: %s, %v", r.body, err)
	}
	return ct.Token
}

func sessionFrom(t *testing.T, r resp) string {
	t.Helper()
	for _, c := range (&http.Response{Header: r.header}).Cookies() {
		if c.Name == SessionCookie {
			return c.Value
		}
	}
	t.Fatalf("no session cookie in %v", r.header)
	return ""
}

func TestSignInLink_GetShowsPostUsesOnce(t *testing.T) {
	f := newFixture(t)
	origin := f.srv.URL

	// Opening it, as a chat app's preview does, uses nothing up.
	for range 2 {
		r := f.do("GET", f.adminLink, req{})
		if r.status != http.StatusOK || !strings.Contains(string(r.body), "@admin") || !strings.Contains(string(r.body), `method="post"`) {
			t.Fatalf("GET: %d %s", r.status, r.body)
		}
		if r.header.Get("Referrer-Policy") != "same-origin" || r.header.Get("Cache-Control") != "no-store" {
			t.Errorf("GET headers: %v", r.header)
		}
	}

	r := f.do("POST", f.adminLink, req{origin: origin})
	if r.status != http.StatusSeeOther || r.header.Get("Location") != "/" {
		t.Fatalf("POST: %d %v %s", r.status, r.header, r.body)
	}
	var ck *http.Cookie
	for _, c := range (&http.Response{Header: r.header}).Cookies() {
		if c.Name == SessionCookie {
			ck = c
		}
	}
	if ck == nil || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" || ck.MaxAge < 300*24*3600 {
		t.Fatalf("cookie: %+v", ck)
	}
	// httptest serves plain http on 127.0.0.1, the one place Secure is dropped.
	if ck.Secure {
		t.Errorf("Secure on a loopback http server: the browser would never send it back")
	}

	me := f.do("GET", "/api/v1/me", req{cookie: ck.Value})
	if me.status != http.StatusOK || !strings.Contains(string(me.body), `"handle":"admin"`) {
		t.Fatalf("GET /me with the session: %d %s", me.status, me.body)
	}

	// Used up: a second POST and a GET both fail.
	if r := f.do("POST", f.adminLink, req{origin: origin}); r.status != http.StatusNotFound {
		t.Fatalf("second POST: %d %s", r.status, r.body)
	}
	if r := f.do("GET", f.adminLink, req{}); r.status != http.StatusNotFound || !strings.Contains(string(r.body), "ask an admin") {
		t.Fatalf("GET after use: %d %s", r.status, r.body)
	}
}

func TestSignInLink_ExpiredFails(t *testing.T) {
	f := newFixture(t)
	f.clock.Advance(domain.SignInLinkTTL)
	if r := f.do("GET", f.adminLink, req{}); r.status != http.StatusNotFound {
		t.Fatalf("GET: %d", r.status)
	}
	if r := f.do("POST", f.adminLink, req{origin: f.srv.URL}); r.status != http.StatusNotFound {
		t.Fatalf("POST: %d", r.status)
	}
}

func TestSignInLink_UnknownAndCrossSiteFail(t *testing.T) {
	f := newFixture(t)
	if r := f.do("GET", "/auth/link/nonsense", req{}); r.status != http.StatusNotFound {
		t.Fatalf("unknown: %d", r.status)
	}
	// Another site posting the link would sign the visitor in as the link's
	// member; refused, and the link survives.
	if r := f.do("POST", f.adminLink, req{origin: "https://evil.example"}); r.status != http.StatusForbidden {
		t.Fatalf("cross-site POST: %d", r.status)
	}
	if r := f.do("POST", f.adminLink, req{}); r.status != http.StatusForbidden {
		t.Fatalf("POST without Origin: %d", r.status)
	}
	if r := f.do("GET", f.adminLink, req{}); r.status != http.StatusOK {
		t.Fatalf("the link was used up by a refused POST: %d", r.status)
	}
}

func TestSignInLink_TokenNotLogged(t *testing.T) {
	f := newFixture(t)
	f.do("GET", f.adminLink, req{})
	token := f.adminLink[strings.LastIndex(f.adminLink, "/")+1:]
	for _, e := range f.logs.FilterMessage("request").All() {
		if strings.Contains(e.ContextMap()["path"].(string), token) {
			t.Fatalf("the token reached the log: %v", e.ContextMap())
		}
	}
	if f.logs.FilterMessage("request").FilterField(zap.String("path", "/auth/link/REDACTED")).Len() != 1 {
		t.Fatalf("no redacted request line: %v", f.logs.All())
	}
}

func signIn(t *testing.T, f *fixture, handle string) string {
	t.Helper()
	r := f.admin("POST", "/api/v1/admin/members/"+handle+"/sign-in-links", nil, http.StatusCreated)
	var l types.SignInLink
	if err := json.Unmarshal(r.body, &l); err != nil || !strings.HasPrefix(l.URL, f.srv.URL+"/auth/link/") || l.Member != handle {
		t.Fatalf("link: %s %v", r.body, err)
	}
	return sessionFrom(t, f.do("POST", l.URL, req{origin: f.srv.URL}))
}

func TestCookie_CrossOriginChangeRefused(t *testing.T) {
	f := newFixture(t)
	f.admin("POST", "/api/v1/admin/members", types.CreateMember{Handle: "victor", Kind: "human"}, http.StatusCreated)
	cookie := signIn(t, f, "victor")
	tz := "Europe/Stockholm"
	body := types.UpdateMe{TimeZone: &tz}

	for _, origin := range []string{"https://evil.example", ""} {
		r := f.do("PATCH", "/api/v1/me", req{cookie: cookie, origin: origin, body: body})
		if r.status != http.StatusForbidden || r.errCode() != "forbidden" {
			t.Fatalf("origin %q: %d %s", origin, r.status, r.body)
		}
	}
	// Reads need no Origin.
	if r := f.do("GET", "/api/v1/me", req{cookie: cookie}); r.status != http.StatusOK || strings.Contains(string(r.body), tz) {
		t.Fatalf("GET: %d %s", r.status, r.body)
	}
	r := f.do("PATCH", "/api/v1/me", req{cookie: cookie, origin: f.srv.URL, body: body})
	if r.status != http.StatusOK || !strings.Contains(string(r.body), `"effective_time_zone":"Europe/Stockholm"`) {
		t.Fatalf("same origin: %d %s", r.status, r.body)
	}
	// A bearer token is not sent by a browser on its own, so it needs no Origin.
	agent := f.member("pm", "agent")
	if r := f.do("PATCH", "/api/v1/me", req{token: agent, origin: "https://evil.example", body: body}); r.status != http.StatusOK {
		t.Fatalf("bearer: %d %s", r.status, r.body)
	}
}

func TestSignOut(t *testing.T) {
	f := newFixture(t)
	f.admin("POST", "/api/v1/admin/members", types.CreateMember{Handle: "victor", Kind: "human"}, http.StatusCreated)
	cookie := signIn(t, f, "victor")
	if r := f.do("POST", "/auth/sign-out", req{cookie: cookie, origin: "https://evil.example"}); r.status != http.StatusForbidden {
		t.Fatalf("cross-site sign-out: %d", r.status)
	}
	r := f.do("POST", "/auth/sign-out", req{cookie: cookie, origin: f.srv.URL})
	if r.status != http.StatusSeeOther || sessionFrom(t, r) != "" {
		t.Fatalf("sign-out: %d %v", r.status, r.header)
	}
	if r := f.do("GET", "/api/v1/me", req{cookie: cookie}); r.status != http.StatusUnauthorized || r.errCode() != "unauthenticated" {
		t.Fatalf("after sign-out: %d %s", r.status, r.body)
	}
}

func TestToken_RevokedAndDisabledRefused(t *testing.T) {
	f := newFixture(t)
	token := f.member("pm", "agent")
	if r := f.do("GET", "/api/v1/me", req{token: token}); r.status != http.StatusOK {
		t.Fatalf("before: %d %s", r.status, r.body)
	}

	var list types.APITokens
	_ = json.Unmarshal(f.admin("GET", "/api/v1/admin/tokens", nil, http.StatusOK).body, &list)
	var id int64
	for _, tk := range list.Tokens {
		if tk.Member == "pm" {
			id = tk.ID
		}
	}
	f.admin("POST", "/api/v1/admin/tokens/"+itoa(id)+"/revoke", nil, http.StatusOK)
	r := f.do("GET", "/api/v1/me", req{token: token})
	if r.status != http.StatusUnauthorized || r.errCode() != "unauthenticated" || !strings.Contains(string(r.body), "revoked") {
		t.Fatalf("revoked: %d %s", r.status, r.body)
	}
	// A refused token is refused on public routes too: the client asked to be
	// someone and is not.
	if r := f.do("GET", "/api/v1/version", req{token: token}); r.status != http.StatusUnauthorized {
		t.Fatalf("revoked token on a public route: %d", r.status)
	}

	other := f.member("implementer", "agent")
	f.admin("PATCH", "/api/v1/admin/members/implementer", map[string]any{"disabled": true}, http.StatusOK)
	if r := f.do("GET", "/api/v1/me", req{token: other}); r.status != http.StatusUnauthorized || !strings.Contains(string(r.body), "disabled") {
		t.Fatalf("disabled: %d %s", r.status, r.body)
	}
	f.admin("PATCH", "/api/v1/admin/members/implementer", map[string]any{"disabled": false}, http.StatusOK)
	if r := f.do("GET", "/api/v1/me", req{token: other}); r.status != http.StatusOK {
		t.Fatalf("enabled again: %d %s", r.status, r.body)
	}

	if r := f.do("GET", "/api/v1/me", req{token: "koll_guess"}); r.status != http.StatusUnauthorized {
		t.Fatalf("unknown: %d", r.status)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestAdmin_AgentsAndNonAdmins(t *testing.T) {
	f := newFixture(t)
	agent := f.member("pm", "agent")
	human := f.member("anna", "human")
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/admin/members"},
		{"POST", "/api/v1/admin/members"},
		{"PATCH", "/api/v1/admin/members/pm"},
		{"POST", "/api/v1/admin/members/anna/sign-in-links"},
		{"GET", "/api/v1/admin/sign-in-links"},
		{"POST", "/api/v1/admin/members/pm/tokens"},
		{"GET", "/api/v1/admin/tokens"},
		{"POST", "/api/v1/admin/tokens/1/revoke"},
		{"GET", "/api/v1/admin/sessions"},
		{"POST", "/api/v1/admin/sessions/1/revoke"},
		{"GET", "/api/v1/admin/boards"},
		{"POST", "/api/v1/admin/boards"},
		{"PATCH", "/api/v1/admin/boards/house"},
		{"PUT", "/api/v1/admin/boards/house/members/pm"},
		{"DELETE", "/api/v1/admin/boards/house/members/pm"},
		{"GET", "/api/v1/admin/settings"},
		{"PATCH", "/api/v1/admin/settings"},
	} {
		var body any
		switch c.method {
		case "POST":
			body = map[string]any{}
			if strings.HasSuffix(c.path, "/members") {
				body = types.CreateMember{Handle: "x", Kind: "agent"}
			} else if strings.HasSuffix(c.path, "/boards") {
				body = types.CreateBoard{Name: "House"}
			}
		case "PATCH":
			body = map[string]any{}
			if strings.Contains(c.path, "/boards/") {
				body = map[string]any{"archived": true}
			}
		}
		if r := f.do(c.method, c.path, req{token: agent, body: body}); r.status != http.StatusForbidden || r.errCode() != "forbidden_for_agents" {
			t.Errorf("agent %s %s: %d %s", c.method, c.path, r.status, r.body)
		}
		if r := f.do(c.method, c.path, req{token: human, body: body}); r.status != http.StatusForbidden || r.errCode() != "forbidden" {
			t.Errorf("non-admin %s %s: %d %s", c.method, c.path, r.status, r.body)
		}
	}
}

func TestBoard_NonMemberGetsNotFound(t *testing.T) {
	f := newFixture(t)
	pm := f.member("pm", "agent")
	anna := f.member("anna", "human")
	r := f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "Måla huset"}, http.StatusCreated)
	var b types.Board
	if err := json.Unmarshal(r.body, &b); err != nil || b.Slug != "mala-huset" {
		t.Fatalf("board: %s", r.body)
	}
	f.admin("PUT", "/api/v1/admin/boards/mala-huset/members/pm", nil, http.StatusNoContent)
	f.admin("PUT", "/api/v1/admin/boards/mala-huset/members/pm", nil, http.StatusNoContent) // twice is fine

	r = f.do("GET", "/api/v1/boards/mala-huset", req{token: pm})
	if r.status != http.StatusOK || !strings.Contains(string(r.body), `"handle":"pm"`) {
		t.Fatalf("member: %d %s", r.status, r.body)
	}
	notOn := f.do("GET", "/api/v1/boards/mala-huset", req{token: anna})
	missing := f.do("GET", "/api/v1/boards/no-such-board", req{token: anna})
	if notOn.status != http.StatusNotFound || notOn.errCode() != "not_found" || missing.status != http.StatusNotFound {
		t.Fatalf("non-member: %d %s; missing: %d", notOn.status, notOn.body, missing.status)
	}
	// The admin manages the board but is not on it, so it is hidden here too.
	if r := f.do("GET", "/api/v1/boards/mala-huset", req{token: f.adminToken}); r.status != http.StatusNotFound {
		t.Fatalf("admin not on the board: %d", r.status)
	}

	f.admin("DELETE", "/api/v1/admin/boards/mala-huset/members/pm", nil, http.StatusNoContent)
	if r := f.do("GET", "/api/v1/boards/mala-huset", req{token: pm}); r.status != http.StatusNotFound {
		t.Fatalf("after removal: %d", r.status)
	}
}

func TestBoards_SlugsAndArchive(t *testing.T) {
	f := newFixture(t)
	slugOf := func(r resp) string {
		var b types.Board
		_ = json.Unmarshal(r.body, &b)
		return b.Slug
	}
	if s := slugOf(f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "House"}, http.StatusCreated)); s != "house" {
		t.Fatalf("first: %s", s)
	}
	if s := slugOf(f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "House"}, http.StatusCreated)); s != "house-2" {
		t.Fatalf("second: %s", s)
	}
	// A name that would shadow a server path gets a suffix.
	if s := slugOf(f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "API"}, http.StatusCreated)); s != "api-2" {
		t.Fatalf("reserved: %s", s)
	}
	// The web app creates tasks at /new.
	if s := slugOf(f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "New"}, http.StatusCreated)); s != "new-2" {
		t.Fatalf("reserved new: %s", s)
	}
	if r := f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "Other", Slug: "house"}, http.StatusConflict); r.errCode() != "conflict" {
		t.Fatalf("taken slug: %s", r.body)
	}
	f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "Bad", Slug: "Not A Slug"}, http.StatusBadRequest)

	r := f.admin("PATCH", "/api/v1/admin/boards/house", map[string]any{"archived": true}, http.StatusOK)
	var b types.Board
	if _ = json.Unmarshal(r.body, &b); b.ArchivedAt == nil {
		t.Fatalf("archive: %s", r.body)
	}
	// An archived board still holds its slug.
	if s := slugOf(f.admin("POST", "/api/v1/admin/boards", types.CreateBoard{Name: "House"}, http.StatusCreated)); s != "house-3" {
		t.Fatalf("after archive: %s", s)
	}
}

func TestMembers_HandleRules(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		handle, kind string
		want         int
	}{
		{"victor", "human", http.StatusCreated},
		{"victor", "human", http.StatusConflict},
		{"human", "human", http.StatusBadRequest},
		{"agent", "agent", http.StatusBadRequest},
		{"Victor", "human", http.StatusBadRequest},
		{"2pm", "agent", http.StatusBadRequest},
		{"pm-2", "agent", http.StatusCreated},
		{"robot", "robot", http.StatusUnprocessableEntity}, // the schema's enum
	} {
		if r := f.do("POST", "/api/v1/admin/members", req{token: f.adminToken, body: types.CreateMember{Handle: c.handle, Kind: c.kind}}); r.status != c.want {
			t.Errorf("%s/%s: %d, want %d: %s", c.handle, c.kind, r.status, c.want, r.body)
		}
	}
	if r := f.do("POST", "/api/v1/admin/members", req{token: f.adminToken, body: types.CreateMember{Handle: "bot", Kind: "agent", IsAdmin: true}}); r.status != http.StatusBadRequest {
		t.Errorf("agent admin: %d", r.status)
	}
	// An admin cannot lock themselves out.
	f.admin("PATCH", "/api/v1/admin/members/admin", map[string]any{"disabled": true}, http.StatusBadRequest)
	f.admin("PATCH", "/api/v1/admin/members/admin", map[string]any{"is_admin": false}, http.StatusBadRequest)
	// Making another human admin lets them manage.
	f.admin("PATCH", "/api/v1/admin/members/victor", map[string]any{"is_admin": true}, http.StatusOK)
	// Agents never sign in with a link.
	f.admin("POST", "/api/v1/admin/members/pm-2/sign-in-links", nil, http.StatusBadRequest)
}

func TestSettingsAndTimeZones(t *testing.T) {
	f := newFixture(t)
	token := f.member("pm", "agent")
	var me types.Me
	_ = json.Unmarshal(f.do("GET", "/api/v1/me", req{token: token}).body, &me)
	if me.EffectiveTimeZone != "UTC" || me.Member.TimeZone != "" {
		t.Fatalf("default: %+v", me)
	}
	f.admin("PATCH", "/api/v1/admin/settings", map[string]any{"default_time_zone": "Europe/Stockholm"}, http.StatusOK)
	f.admin("PATCH", "/api/v1/admin/settings", map[string]any{"default_time_zone": "Mars/Olympus"}, http.StatusBadRequest)
	f.admin("PATCH", "/api/v1/admin/settings", map[string]any{"default_time_zone": "Local"}, http.StatusBadRequest)
	_ = json.Unmarshal(f.do("GET", "/api/v1/me", req{token: token}).body, &me)
	if me.EffectiveTimeZone != "Europe/Stockholm" {
		t.Fatalf("instance default: %+v", me)
	}
	if r := f.do("PATCH", "/api/v1/me", req{token: token, body: map[string]any{"time_zone": "America/New_York"}}); r.status != http.StatusOK {
		t.Fatalf("own: %d %s", r.status, r.body)
	}
	_ = json.Unmarshal(f.do("GET", "/api/v1/me", req{token: token}).body, &me)
	if me.EffectiveTimeZone != "America/New_York" || me.Member.TimeZone != "America/New_York" {
		t.Fatalf("own zone: %+v", me)
	}
	if r := f.do("PATCH", "/api/v1/me", req{token: token, body: map[string]any{"time_zone": ""}}); r.status != http.StatusOK {
		t.Fatalf("clear: %d", r.status)
	}
	_ = json.Unmarshal(f.do("GET", "/api/v1/me", req{token: token}).body, &me)
	if me.EffectiveTimeZone != "Europe/Stockholm" {
		t.Fatalf("cleared: %+v", me)
	}
}

func TestLastUsed_AtMostOnceAMinute(t *testing.T) {
	f := newFixture(t)
	token := f.member("pm", "agent")
	lastUsed := func() time.Time {
		var list types.APITokens
		_ = json.Unmarshal(f.admin("GET", "/api/v1/admin/tokens", nil, http.StatusOK).body, &list)
		for _, tk := range list.Tokens {
			if tk.Member == "pm" && tk.LastUsedAt != nil {
				return *tk.LastUsedAt
			}
		}
		return time.Time{}
	}
	start := f.clock.Now()
	f.do("GET", "/api/v1/me", req{token: token})
	if !lastUsed().Equal(start) {
		t.Fatalf("first use: %v", lastUsed())
	}
	f.clock.Advance(30 * time.Second)
	f.do("GET", "/api/v1/me", req{token: token})
	if !lastUsed().Equal(start) {
		t.Fatalf("within the minute it was written again: %v", lastUsed())
	}
	f.clock.Advance(31 * time.Second)
	f.do("GET", "/api/v1/me", req{token: token})
	if !lastUsed().Equal(f.clock.Now()) {
		t.Fatalf("after a minute: %v", lastUsed())
	}
}

func TestSession_ExtendedWhileUsedAndRevocable(t *testing.T) {
	f := newFixture(t)
	f.admin("POST", "/api/v1/admin/members", types.CreateMember{Handle: "victor", Kind: "human"}, http.StatusCreated)
	cookie := signIn(t, f, "victor")

	// Used again after the touch interval, the cookie is sent again.
	f.clock.Advance(2 * time.Minute)
	if r := f.do("GET", "/api/v1/me", req{cookie: cookie}); sessionFrom(t, r) != cookie {
		t.Fatalf("not renewed: %v", r.header)
	}
	// Unused for a year, it ends.
	f.clock.Advance(domain.SessionLifetime)
	if r := f.do("GET", "/api/v1/me", req{cookie: cookie}); r.status != http.StatusUnauthorized {
		t.Fatalf("a year idle: %d", r.status)
	}

	cookie = signIn(t, f, "victor")
	var list types.Sessions
	_ = json.Unmarshal(f.admin("GET", "/api/v1/admin/sessions", nil, http.StatusOK).body, &list)
	if len(list.Sessions) != 1 || list.Sessions[0].Member != "victor" {
		t.Fatalf("sessions: %+v", list)
	}
	f.admin("POST", "/api/v1/admin/sessions/"+itoa(list.Sessions[0].ID)+"/revoke", nil, http.StatusOK)
	if r := f.do("GET", "/api/v1/me", req{cookie: cookie}); r.status != http.StatusUnauthorized {
		t.Fatalf("revoked: %d", r.status)
	}
	// A dead cookie does not stand in the way of signing in again.
	r := f.admin("POST", "/api/v1/admin/members/victor/sign-in-links", nil, http.StatusCreated)
	var l types.SignInLink
	_ = json.Unmarshal(r.body, &l)
	if r := f.do("GET", l.URL, req{cookie: cookie}); r.status != http.StatusOK {
		t.Fatalf("link with a dead cookie: %d", r.status)
	}
}

// Every operation not marked public refuses a request without a member, so
// one registered without thought fails closed.
func TestEveryOperationNeedsAMember(t *testing.T) {
	f := newFixture(t)
	r := f.do("GET", "/api/v1/openapi.json", req{})
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(r.body, &doc); err != nil {
		t.Fatal(err)
	}
	publicOps := map[string]bool{"get-version": true, "get-plan-schema": true, "get-guide": true, "get-guide-topic": true}
	n := 0
	for path, ops := range doc.Paths {
		for method, op := range ops {
			p := strings.NewReplacer("{board}", "house", "{handle}", "victor", "{id}", "1").Replace(path)
			r := f.do(strings.ToUpper(method), p, req{body: map[string]any{}})
			if publicOps[op.OperationID] {
				continue
			}
			n++
			if r.status != http.StatusUnauthorized || r.errCode() != "unauthenticated" {
				t.Errorf("%s %s without a member: %d %s", method, path, r.status, r.body)
			}
		}
	}
	if n < 15 {
		t.Fatalf("only %d operations checked", n)
	}
}
