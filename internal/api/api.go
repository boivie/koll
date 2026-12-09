// Package api is Koll's HTTP API: Huma handlers under /api/v1 that turn
// requests into domain commands and queries.
package api

import (
	"context"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/live"
	"github.com/boivie/koll/internal/metrics"
	"github.com/boivie/koll/internal/ntfy"
	"github.com/boivie/koll/internal/version"
	"github.com/boivie/koll/internal/webhook"
)

// Prefix is where the API is mounted.
const Prefix = "/api/v1"

func init() {
	// Huma reads this when it builds an error, including while registering
	// operations (to describe the error schema), so it is set before any API
	// exists.
	huma.NewError = newHumaError
}

type server struct {
	svc *domain.Service
	log *zap.Logger
	// origin is the public URL's scheme and host, which a browser's Origin
	// header must match on a cookie-authenticated change.
	origin        string
	secureCookies bool
	// webhooks sends test deliveries, and pushes test pushes.
	webhooks *http.Client
	pushes   *http.Client
}

// New builds the HTTP handler: the API under Prefix, its OpenAPI document at
// Prefix/openapi.json, the guide, the sign-in pages under /auth, the
// documentation under DocsPath, the web app for every other path, and one log
// line and one metric per request. publicURL is the URL browsers reach the
// server at; commands is the command tree of the binary serving, which the
// guide's command reference describes; web holds the web app's files, with
// index.html at its root, and docs the documentation site's, gzipped (nil
// serves none of either); broker serves the live-updates stream (nil serves
// none; see NewBroker).
func New(svc *domain.Service, log *zap.Logger, publicURL *url.URL, commands *cobra.Command, web, docs fs.FS, broker *live.Broker) http.Handler {
	s := &server{svc: svc, log: log, origin: originOf(publicURL), secureCookies: secureCookiesFor(publicURL),
		webhooks: webhook.NewClient(), pushes: ntfy.NewClient()}
	mux := http.NewServeMux()
	cfg := huma.DefaultConfig("Koll API", version.Version)
	cfg.OpenAPIPath = Prefix + "/openapi"
	cfg.DocsPath = Prefix + "/docs"
	cfg.SchemasPath = Prefix + "/schemas"
	// No $schema link in every response body: the CLI prints bodies as they
	// come (--json), and a link to the server's schema is noise to an agent.
	cfg.CreateHooks = nil
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearer":  {Type: "http", Scheme: "bearer", Description: "An API token from an admin."},
		"session": {Type: "apiKey", In: "cookie", Name: SessionCookie, Description: "A browser session, from a sign-in link."},
	}
	cfg.Security = []map[string][]string{{"bearer": {}}, {"session": {}}}
	a := humago.New(mux, cfg)
	// Huma captures middleware when an operation is registered, so this comes
	// first.
	a.UseMiddleware(requireMember(a))

	huma.Register(a, public(huma.Operation{
		OperationID: "get-version",
		Method:      http.MethodGet,
		Path:        Prefix + "/version",
		Summary:     "Server, minimum client and schema versions",
		Tags:        []string{"meta"},
		Security:    []map[string][]string{},
	}), s.getVersion)
	s.registerMe(a)
	s.registerAdmin(a)
	s.registerTasks(a)
	s.registerPlans(a)
	s.registerQueries(a)
	s.registerTaskSessions(a)
	s.registerArtifacts(a)
	s.registerWebhooks(a)
	s.registerNtfy(a)
	s.registerBackup(a)
	s.registerGuide(a, newGuide(commands, publicURL.String()))

	mux.HandleFunc("GET "+domain.LinkPath+"{token}", s.getSignInLink)
	mux.HandleFunc("POST "+domain.LinkPath+"{token}", s.postSignInLink)
	mux.HandleFunc("POST /auth/sign-out", s.postSignOut)
	if broker != nil {
		mux.HandleFunc("GET "+LivePath, s.getLive(broker))
	}
	if docs != nil {
		mux.Handle("GET "+DocsPath+"/", docsSite(docs))
	}
	if web != nil {
		mux.Handle("GET /", webApp(web))
	}

	return logRequests(log, checkClientVersion(s.authenticate(routed(mux))))
}

// routed tells the request log which pattern the request matched, which the
// mux records on the request it is handed.
func routed(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r)
		if info, ok := r.Context().Value(reqInfoKey).(*reqInfo); ok {
			info.route = r.Pattern
		}
	})
}

type versionOutput struct {
	Body types.Version
}

func (s *server) getVersion(ctx context.Context, _ *struct{}) (*versionOutput, error) {
	v, err := s.svc.SchemaVersion(ctx)
	if err != nil {
		return nil, s.fail(err)
	}
	return &versionOutput{Body: types.Version{
		ServerVersion:    version.Version,
		MinClientVersion: version.MinClientVersion,
		SchemaVersion:    v,
	}}, nil
}

// logRequests writes one line per request, with the member it was
// authenticated as. The query string is left out, and a sign-in link's token
// is cut from the path, so no secret ends up in the log.
func logRequests(log *zap.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		info := &reqInfo{}
		next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), reqInfoKey, info)))
		took := time.Since(start)
		metrics.ObserveRequest(r.Method, routeLabel(info.route), rec.status, took)
		log.Info("request",
			zap.String("method", r.Method),
			zap.String("path", redactPath(r.URL.Path)),
			zap.String("member", info.member),
			zap.Int("status", rec.status),
			zap.Int64("bytes", rec.bytes),
			zap.Duration("duration", took),
		)
	})
}

// routeLabel is a request's route for metrics: the pattern it matched
// without its method, or "unmatched", so a label never holds a path, with
// its ids and tokens.
func routeLabel(pattern string) string {
	if pattern == "" {
		return "unmatched"
	}
	if _, path, ok := strings.Cut(pattern, " "); ok {
		return path
	}
	return pattern
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer, which a
// streaming response needs to flush.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
