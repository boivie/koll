package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gofrs/flock"
	"github.com/jonboulle/clockwork"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/boivie/koll"
	"github.com/boivie/koll/internal/api"
	"github.com/boivie/koll/internal/blob"
	"github.com/boivie/koll/internal/cli"
	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/metrics"
	"github.com/boivie/koll/internal/scheduler"
	"github.com/boivie/koll/internal/store"
	"github.com/boivie/koll/internal/version"
)

// serveConfig is what koll serve's flags say.
type serveConfig struct {
	dataDir        string
	listen         string
	publicURL      string
	bootstrapAdmin string
	maxUpload      string
	metricsListen  string
}

// shutdownGrace is how long in-flight requests get to finish on SIGINT or
// SIGTERM before their connections are closed.
const shutdownGrace = 10 * time.Second

func newServeCmd() *cobra.Command {
	var cfg serveConfig
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the Koll server",
		Long: `Run the Koll server on a data directory. Only one server may run on a data
directory at a time. On an empty database it creates the first admin
(--bootstrap-admin) and logs a sign-in link for them (sign_in_link); open it
at the public URL.`,
		Example: `  koll serve --data-dir ./data --public-url http://localhost:8080`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			log, err := newLogger()
			if err != nil {
				return err
			}
			defer log.Sync() //nolint:errcheck
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return runServe(ctx, cfg, log, clockwork.NewRealClock(), nil)
		},
	}
	f := cmd.Flags()
	f.StringVar(&cfg.dataDir, "data-dir", "", "directory holding the database, uploaded files and backups (required)")
	f.StringVar(&cfg.listen, "listen", "127.0.0.1:8080", "address to serve HTTP on")
	f.StringVar(&cfg.publicURL, "public-url", "", "the URL people and agents reach this server at, used in links (required)")
	f.StringVar(&cfg.bootstrapAdmin, "bootstrap-admin", "admin", "handle of the first admin, created on an empty database")
	f.StringVar(&cfg.maxUpload, "max-upload", "100MiB", "the largest file an upload may be, such as 25MiB or 1GiB")
	f.StringVar(&cfg.metricsListen, "metrics-listen", "", "address to serve Prometheus metrics on (/metrics), such as 127.0.0.1:9090; off when empty")
	_ = cmd.MarkFlagRequired("data-dir")
	_ = cmd.MarkFlagRequired("public-url")
	cmd.AddCommand(newSignInLinkCmd(), newBackupCmd())
	return cmd
}

func newSignInLinkCmd() *cobra.Command {
	var dataDir string
	cmd := &cobra.Command{
		Use:   "sign-in-link <handle>",
		Short: "Print a new sign-in link for a human, from the server host",
		Long: `Print a new one-time sign-in link for a human, such as an admin who is locked
out. It runs on the server host against the data directory, and works while
the server runs. The link uses the --public-url the server last started with.`,
		Example: `  koll serve sign-in-link admin --data-dir /var/lib/koll`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			link, err := signInLink(cmd.Context(), dataDir, args[0], clockwork.NewRealClock())
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s\nSign-in link for %s, valid until %s. It works once.\n",
				link.URL, link.MemberHandle, link.ExpiresAt.UTC().Format(time.RFC3339))
			return err
		},
	}
	cmd.Flags().StringVar(&dataDir, "data-dir", "", "the server's data directory (required)")
	_ = cmd.MarkFlagRequired("data-dir")
	return cmd
}

// signInLink issues a link as the operator. It does not take koll.lock, so it
// works beside a running server, and it never migrates: changing the schema
// under a running server is not its call.
func signInLink(ctx context.Context, dataDir, handle string, clock clockwork.Clock) (domain.IssuedLink, error) {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return domain.IssuedLink{}, err
	}
	db := filepath.Join(abs, "koll.db")
	if _, err := os.Stat(db); err != nil {
		return domain.IssuedLink{}, fmt.Errorf("no Koll database in %s: is that the server's --data-dir?", abs)
	}
	st, err := store.Open(ctx, db, store.Options{BackupsDir: filepath.Join(abs, "backups"), Clock: clock, NoMigrate: true})
	if err != nil {
		return domain.IssuedLink{}, err
	}
	defer st.Close() //nolint:errcheck
	link, err := domain.New(st, clock, zap.NewNop()).IssueSignInLink(ctx, domain.OperatorActor(), handle)
	if de, ok := domain.AsError(err); ok {
		return domain.IssuedLink{}, errors.New(de.Message)
	}
	return link, err
}

// newLogger writes structured JSON lines to stdout.
func newLogger() (*zap.Logger, error) {
	zc := zap.NewProductionConfig()
	zc.OutputPaths = []string{"stdout"}
	zc.EncoderConfig.TimeKey = "time"
	zc.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	return zc.Build()
}

// runServe runs the server until ctx ends. ready, if set, is told the address
// the server listens on once it accepts connections.
func runServe(ctx context.Context, cfg serveConfig, log *zap.Logger, clock clockwork.Clock, ready func(net.Addr)) error {
	publicURL, err := parsePublicURL(cfg.publicURL)
	if err != nil {
		return err
	}
	maxUpload := int64(domain.DefaultMaxUpload)
	if cfg.maxUpload != "" {
		if maxUpload, err = parseSize(cfg.maxUpload); err != nil {
			return err
		}
	}
	pub, _ := url.Parse(publicURL) // parsePublicURL has checked it
	if pub.Scheme == "http" && pub.Hostname() != "localhost" && !isLoopback(pub.Hostname()) {
		log.Warn("the public URL is plain http on another machine: browsers will not keep the session cookie, so signing in will not work; put the server behind TLS",
			zap.String("public_url", publicURL))
	}
	dirs, err := prepareDataDir(cfg.dataDir)
	if err != nil {
		return err
	}

	lock := flock.New(dirs.lock)
	locked, err := lock.TryLock()
	if err != nil {
		return fmt.Errorf("lock %s: %w", dirs.lock, err)
	}
	if !locked {
		return fmt.Errorf("another koll server is already running on the data directory %s; "+
			"stop it first (only one server may use a data directory)", dirs.root)
	}
	defer lock.Unlock() //nolint:errcheck

	st, err := store.Open(ctx, dirs.db, store.Options{BackupsDir: dirs.backups, Clock: clock, Log: log})
	if err != nil {
		return err
	}
	defer st.Close() //nolint:errcheck

	svc := domain.New(st, clock, log)
	blobs, err := blob.New(dirs.root)
	if err != nil {
		return err
	}
	svc.UseBlobs(blobs, maxUpload)
	svc.UseBackups(dirs.backups)
	// Before the server listens: an upload's file is unregistered until its
	// command commits, so sweeping beside a running upload would delete it.
	swept, err := svc.SweepBlobs(ctx)
	if err != nil {
		return err
	}
	if swept.Staged > 0 || swept.Objects > 0 {
		log.Info("removed files left by interrupted or refused uploads",
			zap.Int("staged", swept.Staged), zap.Int("unregistered_objects", swept.Objects))
	}
	if err := svc.RecordPublicURL(ctx, publicURL); err != nil {
		return err
	}
	link, created, err := svc.Bootstrap(ctx, cfg.bootstrapAdmin)
	if de, ok := domain.AsError(err); ok {
		return fmt.Errorf("--bootstrap-admin: %s", de.Message)
	} else if err != nil {
		return err
	}
	if created {
		log.Info("created the first admin; open this link to sign in (it works once)",
			zap.String("member", link.MemberHandle), zap.String("sign_in_link", link.URL),
			zap.Time("expires_at", link.ExpiresAt))
	}

	// Every commit hook is registered before the scheduler starts: on start
	// it ends the waits that came due while no server ran, and those
	// commits must reach the live streams too (and hooks are not guarded
	// against being added while a command runs).
	broker := api.NewBroker(svc, log)
	// The scheduler stops before the store closes (deferred above, so it
	// runs after this), since it writes through it.
	sched := scheduler.New(svc, clock, log)
	schedCtx, stopSched := context.WithCancel(ctx)
	schedDone := make(chan struct{})
	go func() {
		defer close(schedDone)
		sched.Run(schedCtx)
	}()
	defer func() {
		stopSched()
		<-schedDone
	}()

	srv := &http.Server{
		Handler:           api.New(svc, log, pub, newRootCmd(cli.DefaultEnv()), koll.Web(), koll.Docs(), broker),
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          zap.NewStdLog(log),
	}
	// Live streams never go idle, so Shutdown would wait out its grace for
	// them; ending them lets the browsers reconnect to the next server.
	srv.RegisterOnShutdown(broker.Close)
	ln, err := net.Listen("tcp", cfg.listen)
	if err != nil {
		return err
	}
	if cfg.metricsListen != "" {
		stopMetrics, err := serveMetrics(cfg.metricsListen, svc, log)
		if err != nil {
			_ = ln.Close()
			return err
		}
		defer stopMetrics()
	}
	log.Info("koll serving",
		zap.String("version", version.Version),
		zap.String("built_at", version.BuiltAt),
		zap.String("listen", ln.Addr().String()),
		zap.String("public_url", publicURL),
		zap.String("data_dir", dirs.root),
	)
	if ready != nil {
		ready(ln.Addr())
	}

	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// serveMetrics serves Prometheus metrics on their own address, kept off the
// public one: they say how busy the instance is to anyone who can read them.
// The function it answers stops the server.
func serveMetrics(listen string, svc *domain.Service, log *zap.Logger) (func(), error) {
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, fmt.Errorf("--metrics-listen: %w", err)
	}
	backlog := func(ctx context.Context) ([]metrics.Backlog, error) {
		bs, err := svc.OutboxBacklogs(ctx)
		out := make([]metrics.Backlog, 0, len(bs))
		for _, b := range bs {
			out = append(out, metrics.Backlog{Target: b.Target, Pending: b.Pending, OldestAge: b.OldestAge})
		}
		return out, err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", metrics.Handler(backlog))
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, ErrorLog: zap.NewStdLog(log)}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrics server", zap.Error(err))
		}
	}()
	log.Info("serving metrics", zap.String("listen", ln.Addr().String()))
	return func() { _ = srv.Close() }, nil
}

// parsePublicURL checks the URL links are built from, since a wrong one only
// shows when someone opens a link that does not work.
func parsePublicURL(s string) (string, error) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("--public-url %q: want an absolute http or https URL, such as https://koll.example.com", s)
	}
	return strings.TrimSuffix(u.String(), "/"), nil
}

// parseSize reads a size in bytes, optionally with a binary unit: KiB, MiB
// or GiB (K, M, G, KB, MB and GB mean the same).
func parseSize(s string) (int64, error) {
	t := strings.ToUpper(strings.TrimSpace(s))
	mult := int64(1)
	for _, u := range []struct {
		suffixes []string
		mult     int64
	}{{[]string{"GIB", "GB", "G"}, 1 << 30}, {[]string{"MIB", "MB", "M"}, 1 << 20}, {[]string{"KIB", "KB", "K"}, 1 << 10}, {[]string{"B"}, 1}} {
		found := false
		for _, suf := range u.suffixes {
			if rest, ok := strings.CutSuffix(t, suf); ok {
				t, mult, found = strings.TrimSpace(rest), u.mult, true
				break
			}
		}
		if found {
			break
		}
	}
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil || n <= 0 || n > (1<<62)/mult {
		return 0, fmt.Errorf("--max-upload %q: want a positive size, such as 100MiB", s)
	}
	return n * mult, nil
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type dataDirs struct {
	root, db, lock, backups string
}

// prepareDataDir creates the data directory's layout. Everything in it is
// private to the server's user: it holds every task and every token hash.
func prepareDataDir(root string) (dataDirs, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return dataDirs{}, err
	}
	d := dataDirs{
		root:    abs,
		db:      filepath.Join(abs, "koll.db"),
		lock:    filepath.Join(abs, "koll.lock"),
		backups: filepath.Join(abs, "backups"),
	}
	for _, dir := range []string{abs, filepath.Join(abs, "blobs", "sha256"), d.backups, filepath.Join(abs, "tmp")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return dataDirs{}, fmt.Errorf("create the data directory: %w", err)
		}
	}
	return d, nil
}
