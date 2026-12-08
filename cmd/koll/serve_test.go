package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jonboulle/clockwork"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/store"
)

// startServe runs a server on dataDir and answers its base URL and a channel
// that receives runServe's result once ctx is cancelled.
func startServe(t *testing.T, ctx context.Context, dataDir string) (string, <-chan error) {
	t.Helper()
	return startServeLog(t, ctx, dataDir, zap.NewNop())
}

func startServeLog(t *testing.T, ctx context.Context, dataDir string, log *zap.Logger) (string, <-chan error) {
	t.Helper()
	return startServeWith(t, ctx, dataDir, log, clockwork.NewRealClock())
}

func startServeWith(t *testing.T, ctx context.Context, dataDir string, log *zap.Logger, clock clockwork.Clock) (string, <-chan error) {
	t.Helper()
	addr := make(chan net.Addr, 1)
	done := make(chan error, 1)
	cfg := serveConfig{dataDir: dataDir, listen: "127.0.0.1:0", publicURL: "http://localhost:8080", bootstrapAdmin: "admin"}
	go func() {
		done <- runServe(ctx, cfg, log, clock, func(a net.Addr) { addr <- a })
	}()
	select {
	case a := <-addr:
		return "http://" + a.String(), done
	case err := <-done:
		t.Fatalf("serve stopped: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not start")
	}
	return "", nil
}

func TestServe_AnswersVersionAndShutsDown(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	base, done := startServe(t, ctx, dataDir)

	resp, err := http.Get(base + "/api/v1/version")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck
	var v types.Version
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, %v", resp.StatusCode, err)
	}
	if v.SchemaVersion < 1 || v.ServerVersion == "" {
		t.Fatalf("got %+v", v)
	}

	for _, p := range []string{"koll.db", "koll.lock", "blobs/sha256", "backups", "tmp"} {
		if _, err := os.Stat(filepath.Join(dataDir, p)); err != nil {
			t.Errorf("data directory: %v", err)
		}
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("shutdown: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("serve did not shut down")
	}
}

func TestServe_SecondServerOnTheSameDataDirIsRefused(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, done := startServe(t, ctx, dataDir)

	cfg := serveConfig{dataDir: dataDir, listen: "127.0.0.1:0", publicURL: "http://localhost:8080", bootstrapAdmin: "admin"}
	err := runServe(context.Background(), cfg, zap.NewNop(), clockwork.NewRealClock(), func(net.Addr) {
		t.Error("the second server started")
	})
	abs, _ := filepath.Abs(dataDir)
	if err == nil || !strings.Contains(err.Error(), "already running") || !strings.Contains(err.Error(), abs) {
		t.Fatalf("want a refusal naming %s, got %v", abs, err)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// Once the first has stopped, the data directory is free again.
	ctx2, cancel2 := context.WithCancel(context.Background())
	_, done2 := startServe(t, ctx2, dataDir)
	cancel2()
	if err := <-done2; err != nil {
		t.Fatal(err)
	}
}

func TestParsePublicURL(t *testing.T) {
	for in, want := range map[string]string{
		"http://localhost:8080":     "http://localhost:8080",
		"https://koll.example.com/": "https://koll.example.com",
		"https://example.com/koll/": "https://example.com/koll",
		"":                          "",
		"localhost:8080":            "",
		"ftp://example.com":         "",
		"https://example.com/?a=b":  "",
		"https://example.com/#frag": "",
	} {
		got, err := parsePublicURL(in)
		if (err != nil) != (want == "") || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
}

// linkPage opens a sign-in link against base instead of the public URL it
// names, and answers the status.
func linkPage(t *testing.T, base, link string) int {
	t.Helper()
	const pub = "http://localhost:8080"
	if !strings.HasPrefix(link, pub+"/auth/link/") {
		t.Fatalf("link %q is not under the public URL", link)
	}
	resp, err := http.Get(base + strings.TrimPrefix(link, pub))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close() //nolint:errcheck
	return resp.StatusCode
}

func TestServe_BootstrapsTheFirstAdminOnce(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	core, logs := observer.New(zap.InfoLevel)
	ctx, cancel := context.WithCancel(context.Background())
	base, done := startServeLog(t, ctx, dataDir, zap.New(core))

	created := logs.FilterMessageSnippet("created the first admin").All()
	if len(created) != 1 {
		t.Fatalf("want one bootstrap line, got %v", logs.All())
	}
	link, _ := created[0].ContextMap()["sign_in_link"].(string)
	if code := linkPage(t, base, link); code != http.StatusOK {
		t.Fatalf("the bootstrap link: %d", code)
	}

	// While the server runs, the operator can print another link.
	issued, err := signInLink(context.Background(), dataDir, "admin", clockwork.NewRealClock())
	if err != nil {
		t.Fatal(err)
	}
	if code := linkPage(t, base, issued.URL); code != http.StatusOK {
		t.Fatalf("the operator's link: %d", code)
	}
	if _, err := signInLink(context.Background(), dataDir, "nobody", clockwork.NewRealClock()); err == nil || !strings.Contains(err.Error(), "nobody") {
		t.Fatalf("unknown handle: %v", err)
	}
	if _, err := signInLink(context.Background(), t.TempDir(), "admin", clockwork.NewRealClock()); err == nil || !strings.Contains(err.Error(), "no Koll database") {
		t.Fatalf("empty directory: %v", err)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// A database with members is never bootstrapped again.
	core2, logs2 := observer.New(zap.InfoLevel)
	ctx2, cancel2 := context.WithCancel(context.Background())
	_, done2 := startServeLog(t, ctx2, dataDir, zap.New(core2))
	cancel2()
	if err := <-done2; err != nil {
		t.Fatal(err)
	}
	if logs2.FilterMessageSnippet("created the first admin").Len() != 0 {
		t.Fatal("bootstrapped a second time")
	}
}

func TestServe_BadBootstrapHandleRefused(t *testing.T) {
	cfg := serveConfig{dataDir: filepath.Join(t.TempDir(), "data"), listen: "127.0.0.1:0",
		publicURL: "http://localhost:8080", bootstrapAdmin: "human"}
	err := runServe(context.Background(), cfg, zap.NewNop(), clockwork.NewRealClock(), func(net.Addr) {
		t.Error("started")
	})
	if err == nil || !strings.Contains(err.Error(), "--bootstrap-admin") {
		t.Fatalf("got %v", err)
	}
}

func TestServe_SweepsBeforeListening(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	ctx, cancel := context.WithCancel(context.Background())
	_, done := startServe(t, ctx, dataDir)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// What a crash leaves: a half-written upload in tmp/, and an object
	// moved into place whose artifact never committed.
	staged := filepath.Join(dataDir, "tmp", "upload-1")
	orphan := filepath.Join(dataDir, "blobs", "sha256", "ab", strings.Repeat("ab", 32))
	if err := os.MkdirAll(filepath.Dir(orphan), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{staged, orphan} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	_, done = startServe(t, ctx, dataDir)
	for _, p := range []string{staged, orphan} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s survived the startup sweep: %v", p, err)
		}
	}
	cancel()
	<-done
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string]int64{"100MiB": 100 << 20, "25mb": 25 << 20, "1G": 1 << 30, "512": 512, "64 KiB": 64 << 10, "10B": 10} {
		if got, err := parseSize(in); err != nil || got != want {
			t.Errorf("parseSize(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "0", "-1MiB", "lots", "1.5GiB"} {
		if _, err := parseSize(in); err == nil {
			t.Errorf("parseSize(%q) accepted", in)
		}
	}
}

func TestServe_MetricsOnTheirOwnAddressAndTheWebPlaceholder(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	core, logs := observer.New(zap.InfoLevel)
	addr := make(chan net.Addr, 1)
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := serveConfig{dataDir: dataDir, listen: "127.0.0.1:0", publicURL: "http://localhost:8080",
		bootstrapAdmin: "admin", metricsListen: "127.0.0.1:0"}
	go func() {
		done <- runServe(ctx, cfg, zap.New(core), clockwork.NewRealClock(), func(a net.Addr) { addr <- a })
	}()
	var base string
	select {
	case a := <-addr:
		base = "http://" + a.String()
	case err := <-done:
		t.Fatalf("serve stopped: %v", err)
	}
	lines := logs.FilterMessage("serving metrics").All()
	if len(lines) != 1 {
		t.Fatalf("want one metrics line, got %v", logs.All())
	}
	metricsURL := "http://" + lines[0].ContextMap()["listen"].(string) + "/metrics"

	get(t, base, "", "/api/v1/version")
	// The web app answers every path outside the API, and the API's
	// unknown paths stay 404s.
	for _, p := range []string{"/", "/house/paint-the-house"} {
		if page := get(t, base, "", p); !strings.Contains(string(page), "<title>Koll</title>") {
			t.Errorf("%s: %.200s", p, page)
		}
	}
	if _, code := getStatus(t, base, "", "/api/v1/no-such-thing"); code != http.StatusNotFound {
		t.Errorf("an unknown API path: %d", code)
	}
	// Metrics are not on the public address.
	if _, code := getStatus(t, base, "", "/metrics"); code == http.StatusOK {
		if page := get(t, base, "", "/metrics"); strings.Contains(string(page), "koll_") {
			t.Error("metrics are served on the public address")
		}
	}

	body, err := http.Get(metricsURL)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(body.Body)
	body.Body.Close() //nolint:errcheck
	for _, want := range []string{
		`koll_http_requests_total{code="200",method="GET",route="/api/v1/version"}`,
		`koll_http_requests_total{code="404",method="GET",route="/"}`,
		`koll_outbox_pending{target="webhook"} 0`,
		`koll_outbox_scrape_error 0`,
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %s in the metrics", want)
		}
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// TestServe_WaitDueWhileStoppedWakesOnceAfterRestart: a wait that comes due
// while no server runs ends when the next one starts, and its webhook goes
// out once; a further restart repeats neither.
func TestServe_WaitDueWhileStoppedWakesOnceAfterRestart(t *testing.T) {
	var mu sync.Mutex
	var ready []string // the step.ready events received, by step path and actor
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p struct {
			Events []domain.Event `json:"events"`
		}
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Errorf("webhook body: %v", err)
		}
		mu.Lock()
		for _, ev := range p.Events {
			if ev.Type == domain.EventStepReady && ev.Step != nil {
				ready = append(ready, ev.Step.Path+" by "+ev.Actor)
			}
		}
		mu.Unlock()
	}))
	defer receiver.Close()
	received := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(ready)
	}

	dataDir := filepath.Join(t.TempDir(), "data")
	if _, err := prepareDataDir(dataDir); err != nil {
		t.Fatal(err)
	}
	clock := clockwork.NewFakeClockAt(time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC))
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(dataDir, "koll.db"), store.Options{BackupsDir: filepath.Join(dataDir, "backups"), Clock: clock})
	if err != nil {
		t.Fatal(err)
	}
	svc := domain.New(st, clock, zap.NewNop())
	op := domain.OperatorActor()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = svc.CreateMember(ctx, op, domain.NewMember{Handle: "victor", Kind: domain.KindHuman, IsAdmin: true})
	must(err)
	pm, err := svc.CreateMember(ctx, op, domain.NewMember{Handle: "pm", Kind: domain.KindAgent})
	must(err)
	_, token, err := svc.CreateToken(ctx, op, "pm", "tests")
	must(err)
	_, err = svc.CreateBoard(ctx, op, domain.NewBoard{Name: "House"})
	must(err)
	must(svc.SetBoardMember(ctx, op, "house", "pm", true))
	u := receiver.URL
	_, _, err = svc.CreateWebhook(ctx, op, domain.WebhookSpec{URL: &u, EventTypes: &[]string{domain.EventStepReady}})
	must(err)
	task, err := svc.CreateTask(ctx, domain.MemberActor(pm.ID), domain.NewTask{Board: "house", Title: "Deploy"})
	must(err)
	sl, err := svc.AddStep(ctx, domain.MemberActor(pm.ID), task, domain.NewStep{Title: "Check production", Owner: "pm", Reason: "deploy"})
	must(err)
	sl, err = svc.WaitStep(ctx, domain.MemberActor(pm.ID), domain.SectionRef{Board: task.Board, Task: task.Task, Name: sl},
		domain.WaitSpec{On: "Production deployed", Until: "+1h", Due: "+1d"})
	must(err)
	must(st.Close())
	step := "house/deploy/" + sl

	woken := func() int {
		n := 0
		for _, r := range received() {
			if r == step+" by " { // by the clock, which names no actor
				n++
			}
		}
		return n
	}
	expiries := 0
	run := func(name string, wantWoken int) {
		t.Helper()
		runCtx, cancel := context.WithCancel(ctx)
		base, done := startServeWith(t, runCtx, dataDir, zap.NewNop(), clock)
		for deadline := time.Now().Add(10 * time.Second); woken() < wantWoken && time.Now().Before(deadline); {
			time.Sleep(20 * time.Millisecond)
		}
		// Long enough for a second delivery or expiry to show.
		time.Sleep(300 * time.Millisecond)
		expiries = strings.Count(string(get(t, base, token, "/api/v1/boards/house/tasks/deploy/history")), `"step.wait_expired"`)
		cancel()
		if err := <-done; err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if woken() != wantWoken || expiries != wantWoken {
			t.Fatalf("%s: woken %d times (%v), %d expiries; want %d", name, woken(), received(), expiries, wantWoken)
		}
	}

	run("before it is due", 0)
	clock.Advance(2 * time.Hour) // the wait comes due while no server runs
	run("after it came due", 1)
	run("once more", 1)
}
