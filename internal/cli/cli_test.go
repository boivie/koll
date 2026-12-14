package cli_test

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jonboulle/clockwork"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/api"
	"github.com/boivie/koll/internal/blob"
	"github.com/boivie/koll/internal/cli"
	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/store"
	"github.com/boivie/koll/internal/version"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// harness is a server with victor (a human) and pm (an agent) on the board
// house, victor alone on work, and eva on no board. Each has an API token.
type harness struct {
	t      *testing.T
	srv    *httptest.Server
	svc    *domain.Service
	st     *store.Store
	clock  *clockwork.FakeClock
	tokens map[string]string
	cfgDir string
	// workDir holds the directories a test runs commands in, if any.
	workDir string
	out     strings.Builder // the transcript
	// delivered is how many outbox rows the transcript has shown.
	delivered int
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	dir := t.TempDir()
	ctx := context.Background()
	clock := clockwork.NewFakeClockAt(time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC))
	st, err := store.Open(ctx, filepath.Join(dir, "koll.db"), store.Options{BackupsDir: filepath.Join(dir, "backups"), Clock: clock})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() }) //nolint:errcheck
	svc := domain.New(st, clock, zap.NewNop())
	blobs, err := blob.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc.UseBlobs(blobs, 1<<20)
	srv := httptest.NewUnstartedServer(nil)
	srv.Start()
	t.Cleanup(srv.Close)
	pub, _ := url.Parse(srv.URL)
	srv.Config.Handler = api.New(svc, zap.NewNop(), pub, cli.Root(cli.DefaultEnv()), nil, nil, api.NewBroker(svc, zap.NewNop()))

	h := &harness{t: t, srv: srv, svc: svc, st: st, clock: clock, tokens: map[string]string{}, cfgDir: filepath.Join(dir, "config")}
	op := domain.OperatorActor()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []domain.NewMember{
		{Handle: "victor", DisplayName: "Victor", Kind: domain.KindHuman},
		{Handle: "pm", DisplayName: "Project manager", Kind: domain.KindAgent},
		{Handle: "eva", Kind: domain.KindHuman},
	} {
		_, err := svc.CreateMember(ctx, op, m)
		must(err)
		_, token, err := svc.CreateToken(ctx, op, m.Handle, "tests")
		must(err)
		h.tokens[m.Handle] = token
	}
	for _, b := range []string{"House", "Work"} {
		_, err := svc.CreateBoard(ctx, op, domain.NewBoard{Name: b})
		must(err)
	}
	for _, bm := range [][2]string{{"house", "victor"}, {"house", "pm"}, {"work", "victor"}} {
		must(svc.SetBoardMember(ctx, op, bm[0], bm[1], true))
	}
	return h
}

// run is one CLI invocation.
type run struct {
	as      string // whose token; "" for none
	env     map[string]string
	version string // the CLI's version; dev when empty
	stdin   string
	args    []string
	dir     string // the directory it runs in; the test's own when empty
}

// exec runs the CLI as main does and appends it to the transcript.
func (h *harness) exec(r run) int {
	h.t.Helper()
	var stdout, stderr bytes.Buffer
	vars := map[string]string{"KOLL_URL": h.srv.URL}
	if r.as != "" {
		vars["KOLL_TOKEN"] = h.tokens[r.as]
	}
	for k, v := range r.env {
		vars[k] = v
	}
	env := &cli.Env{
		Stdin: strings.NewReader(r.stdin), Stdout: &stdout, Stderr: &stderr,
		Getenv:    func(k string) string { return vars[k] },
		ConfigDir: func() (string, error) { return h.cfgDir, nil },
		HTTP:      h.srv.Client(), Version: "dev",
	}
	if r.dir != "" {
		env.Getwd = func() (string, error) { return r.dir, nil }
	}
	if r.version != "" {
		env.Version = r.version
	}
	root := cli.Root(env)
	root.SetArgs(r.args)
	err := cli.Execute(context.Background(), env, root)
	if err != nil {
		cli.PrintError(&stderr, err)
	}
	code := cli.ExitCode(err)

	who := r.as
	if who == "" {
		who = "-"
	}
	// The server's port and the temporary directories change between runs.
	pairs := []string{h.srv.URL, "$URL", h.cfgDir, "$CONFIG"}
	if h.workDir != "" {
		canon, _ := filepath.EvalSymlinks(h.workDir)
		pairs = append(pairs, canon, "$WORK", h.workDir, "$WORK")
	}
	scrub := strings.NewReplacer(pairs...).Replace
	if r.dir != "" {
		who += ":" + scrub(r.dir)
	}
	fmt.Fprintf(&h.out, "%s$ koll %s\n", who, scrub(quoteArgs(r.args)))
	h.out.WriteString(scrub(stdout.String()))
	for _, line := range strings.SplitAfter(scrub(stderr.String()), "\n") {
		if line != "" {
			h.out.WriteString("stderr| " + line)
		}
	}
	if code != 0 {
		fmt.Fprintf(&h.out, "[exit %d]\n", code)
	}
	h.out.WriteString("\n")
	return code
}

// koll runs a command as a member.
func (h *harness) koll(as string, args ...string) int {
	h.t.Helper()
	return h.exec(run{as: as, args: args})
}

func quoteArgs(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \"'\n$") {
			a = fmt.Sprintf("%q", a)
		}
		out[i] = a
	}
	return strings.Join(out, " ")
}

// golden compares the transcript with testdata/<name>.golden.
func (h *harness) golden(name string) {
	h.t.Helper()
	path := filepath.Join("testdata", name+".golden")
	got := h.out.String()
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			h.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			h.t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		h.t.Fatalf("%v; run go test ./internal/cli -update", err)
	}
	if got != string(want) {
		h.t.Errorf("output differs from %s; run go test ./internal/cli -update and read the diff.\n--- got:\n%s", path, got)
	}
}

func TestTasks(t *testing.T) {
	h := newHarness(t)
	h.koll("pm", "whoami")
	h.koll("pm", "boards")
	h.koll("victor", "boards", "--json")
	h.koll("pm", "task", "create", "--board", "house", "--title", "Paint the house", "--due", "2027-06-01",
		"--description", "Exterior, summer 2027.\nPM may draft emails; a human sends them.")
	h.koll("victor", "task", "create", "--board", "house", "--title", "Internet is down", "--driver", "pm", "--hold")
	h.koll("pm", "show", "house/paint-the-house")
	h.koll("pm", "show", "paint-the-house", "--json")
	h.koll("pm", "task", "edit", "paint-the-house", "--version", "1", "--title", "Paint the house red")
	h.koll("victor", "task", "edit", "house/paint-the-house", "--version", "1", "--due", "")
	h.koll("victor", "task", "edit", "house/paint-the-house", "--title", "x")
	h.koll("pm", "summary", "set", "paint-the-house", "Scoping; need painter quotes.", "--version", "2")
	h.koll("pm", "decision", "set", "paint-the-house", "budget_sek", "45000")
	h.koll("pm", "decision", "set", "paint-the-house", "budget_sek", "45000", "--reason", "victor's limit")
	h.koll("victor", "decision", "set", "paint-the-house", "colour", "Falu red")
	h.koll("victor", "decision", "set", "paint-the-house", "Colour!", "red")
	h.koll("victor", "decision", "unset", "paint-the-house", "colour")
	h.koll("victor", "decision", "unset", "paint-the-house", "colour")
	h.koll("pm", "task", "hold", "paint-the-house")
	h.koll("pm", "task", "activate", "paint-the-house")
	h.koll("victor", "task", "done", "internet-is-down")
	h.koll("victor", "task", "abandon", "internet-is-down", "--reason", "it came back by itself")
	h.koll("victor", "show", "internet-is-down")
	h.koll("pm", "show", "paint-the-house")
	h.golden("tasks")
}

func TestPlan(t *testing.T) {
	h := newHarness(t)
	h.koll("victor", "task", "create", "--board", "house", "--title", "Paint the house", "--driver", "pm")
	h.koll("pm", "step", "add", "paint-the-house", "Find three local painters", "--owner", "pm",
		"--field", "painters:Painters and phone numbers")
	h.koll("pm", "step", "add", "paint-the-house", "Find three local painters", "--owner", "pm",
		"--field", "painters:Painters and phone numbers", "--reason", "need names first")
	h.koll("pm", "step", "add", "paint-the-house", "Phone the painters", "--owner", "human", "--reason", "a human makes calls",
		"--after", "find-three-local-painters", "--field", "call_notes", "--field", "quotes?", "--due", "2027-03-12 17:00",
		"--description", "Script: ask for a quote for the exterior.\nDone when: all three have answered.")
	h.koll("pm", "step", "add", "paint-the-house", "Phone the painters", "--owner", "human", "--reason", "a human makes calls",
		"--after", "find-three-local-painters", "--field", "call_notes", "--field", "quotes?", "--due", "2027-03-12 17:00",
		"--description", "Script: ask for a quote for the exterior.\nDone when: all three have answered.")
	h.koll("victor", "step", "add", "paint-the-house", "Pick a painter", "--slug", "pick", "--after", "phone-the-painters")
	h.koll("victor", "show", "house/paint-the-house/phone-the-painters")
	h.koll("victor", "show", "paint-the-house/pick", "--json")
	h.koll("victor", "step", "edit", "paint-the-house/find-three-local-painters", "--after", "pick")
	h.koll("victor", "step", "edit", "paint-the-house/pick", "--description", "Cheapest wins.")
	h.koll("victor", "step", "edit", "paint-the-house/pick", "--description", "Cheapest wins.", "--version", "1",
		"--owner", "victor", "--field", "chosen:The painter we picked")
	h.koll("pm", "step", "edit", "paint-the-house/pick", "--title", "Choose a painter", "--version", "1", "--reason", "clearer")
	h.koll("pm", "step", "edit", "paint-the-house/phone-the-painters-2", "--owner", "", "--after", "", "--no-fields", "--reason", "duplicate")
	h.koll("victor", "section", "add", "paint-the-house", "Get quotes")
	h.koll("victor", "section", "add", "paint-the-house", "Prep", "--position", "1", "--slug", "prep")
	h.koll("victor", "step", "move", "paint-the-house/find-three-local-painters", "--section", "get-quotes")
	h.koll("victor", "step", "move", "paint-the-house/phone-the-painters", "--section", "house/paint-the-house/get-quotes")
	h.koll("victor", "step", "move", "paint-the-house/pick", "--position", "1")
	h.koll("victor", "section", "rename", "paint-the-house/get-quotes", "Quotes")
	h.koll("victor", "section", "move", "paint-the-house/steps", "--position", "1")
	h.koll("pm", "section", "delete", "paint-the-house/prep", "--reason", "nothing to prep")
	h.koll("pm", "section", "delete", "paint-the-house/steps", "--reason", "fold into quotes")
	h.koll("pm", "section", "delete", "paint-the-house/steps", "--move-steps-to", "get-quotes", "--reason", "fold into quotes")
	h.koll("victor", "show", "paint-the-house")
	h.koll("victor", "show", "paint-the-house/get-quotes")
	h.golden("plan")
}

// Prepared rework from a file, a step put in front of another, and a drop
// that says what the plan goes on by instead.
func TestReworkBeforeInstead(t *testing.T) {
	h := newHarness(t)
	h.koll("victor", "task", "create", "--board", "house", "--title", "Fix the fence")
	h.koll("victor", "step", "add", "fix-the-fence", "Order paint")
	h.koll("victor", "step", "add", "fix-the-fence", "Paint delivered", "--kind", "wait", "--within", "2d", "--after", "order-paint")
	h.koll("victor", "step", "add", "fix-the-fence", "Paint the fence", "--after", "paint-delivered")
	rework := "- title: Find a store with Falu red\n  owner: victor\n- title: Order the paint there\n  owner: victor\n"
	h.exec(run{as: "pm", stdin: rework, args: []string{"step", "edit", "fix-the-fence/paint-delivered", "--rework", "-", "--reason", "stores run out"}})
	h.exec(run{as: "pm", stdin: "- title: X\n  after: [order-paint]\n", args: []string{"step", "edit", "fix-the-fence/paint-delivered", "--rework", "-", "--reason", "r"}})
	h.exec(run{as: "pm", stdin: "title: X\n", args: []string{"step", "edit", "fix-the-fence/paint-delivered", "--rework", "-", "--reason", "r"}})
	h.koll("pm", "show", "fix-the-fence/paint-delivered", "--json")
	h.koll("victor", "step", "edit", "fix-the-fence/paint-delivered", "--no-rework", "--rework", "x.yaml")
	h.koll("victor", "step", "edit", "fix-the-fence/paint-delivered", "--no-rework")
	h.koll("victor", "complete", "fix-the-fence/order-paint")
	h.koll("victor", "step", "add", "fix-the-fence", "Ask the hardware store", "--before", "paint-delivered", "--position", "1")
	h.koll("victor", "step", "add", "fix-the-fence", "Ask the hardware store", "--before", "fix-the-fence/paint-delivered")
	h.koll("victor", "step", "add", "fix-the-fence", "Fetch the paint at the hardware store", "--after", "ask-the-hardware-store")
	h.koll("victor", "drop", "fix-the-fence/paint-delivered", "--instead", "fetch-the-paint-at-the-hardware-store", "--reason", "out of Falu red")
	h.koll("victor", "show", "fix-the-fence")
	h.koll("victor", "log", "fix-the-fence")
	h.golden("rework")
}

// Params: a step's inputs, set when it is planned, read by whoever works or
// watches it, and changed one key at a time.
func TestParams(t *testing.T) {
	h := newHarness(t)
	h.koll("victor", "task", "create", "--board", "house", "--title", "Fix login")
	h.koll("victor", "step", "add", "fix-login", "Deploy", "--owner", "pm")
	h.koll("victor", "step", "add", "fix-login", "PR merged", "--kind", "wait", "--owner", "pm", "--within", "3d", "--before", "deploy",
		"--param", "pr_url=https://github.com/acme/app/pull/212", "--param", "want=merged")
	h.koll("pm", "show", "fix-login/pr-merged")
	h.koll("pm", "waiting", "--mine", "--json")
	h.koll("pm", "step", "edit", "fix-login/pr-merged", "--param", "pr_url=https://github.com/acme/app/pull/219", "--param", "want=", "--reason", "#212 was closed, reopened as #219")
	h.koll("pm", "step", "edit", "fix-login/pr-merged", "--param", "pr_url", "--reason", "r")
	h.koll("pm", "step", "edit", "fix-login/pr-merged", "--param", "pr_url=219", "--reason", "r")
	h.koll("victor", "step", "add", "fix-login", "Paint dries", "--kind", "timer", "--for", "2d", "--param", "a=b")
	rework := "- title: Address the review\n  owner: pm\n  params:\n    pr: 212\n    branch: fix-login\n"
	h.exec(run{as: "pm", stdin: rework, args: []string{"step", "edit", "fix-login/pr-merged", "--rework", "-", "--reason", "reviews ask for changes"}})
	h.koll("pm", "show", "fix-login/pr-merged")
	h.koll("victor", "step", "add", "fix-login", "Announce", "--owner", "pm")
	h.koll("pm", "claim", "fix-login/announce")
	h.koll("pm", "wait", "fix-login/announce", "--on", "Release notes out", "--until", "+1d", "--param", "notes_url=https://example.com/notes")
	h.koll("pm", "show", "fix-login")
	h.koll("pm", "log", "fix-login")
	h.golden("params")
}

func TestWork(t *testing.T) {
	h := newHarness(t)
	h.koll("victor", "task", "create", "--board", "house", "--title", "Paint the house", "--driver", "pm")
	h.koll("pm", "show", "paint-the-house")
	h.koll("victor", "step", "add", "paint-the-house", "Phone the painters", "--slug", "call", "--owner", "human",
		"--field", "call_notes", "--field", "quotes?")
	h.koll("victor", "step", "add", "paint-the-house", "Pick a painter", "--slug", "pick", "--after", "call", "--owner", "victor")
	h.koll("pm", "claim", "paint-the-house/call")
	h.koll("pm", "claim", "house/paint-the-house/call")
	h.koll("victor", "claim", "paint-the-house/call")
	h.koll("pm", "release", "paint-the-house/pick")
	h.koll("pm", "complete", "paint-the-house/call")
	h.koll("pm", "complete", "paint-the-house/call", "--field", "call_notes")
	h.koll("pm", "complete", "paint-the-house/call", "--field", "nope=x")
	h.koll("pm", "complete", "paint-the-house/call", "--field", "call_notes=All three called; two quotes coming.")
	h.koll("pm", "field", "set", "paint-the-house/call", "call_notes", "Fixed")
	h.koll("victor", "field", "set", "paint-the-house/call", "call_notes", "Fixed")
	h.koll("victor", "field", "set", "paint-the-house/call", "call_notes", "All three called.", "--version", "2")
	h.koll("victor", "show", "paint-the-house/call")
	h.koll("pm", "reopen", "paint-the-house/call")
	h.koll("victor", "reopen", "paint-the-house/call")
	h.koll("pm", "drop", "paint-the-house/pick")
	h.koll("pm", "drop", "paint-the-house/pick", "--reason", "victor already picked one")
	h.koll("pm", "claim", "paint-the-house/call", "--json")
	h.koll("victor", "release", "paint-the-house/call")
	h.koll("victor", "complete", "paint-the-house/call")
	h.koll("pm", "show", "paint-the-house")
	h.koll("pm", "ack", "paint-the-house")
	h.koll("pm", "driver", "set", "paint-the-house", "victor")
	h.koll("pm", "driver", "set", "paint-the-house", "victor", "--reason", "a human decides what comes next")
	h.koll("victor", "show", "paint-the-house")
	h.koll("victor", "ack", "house/paint-the-house")
	h.golden("work")
}

func TestWaiting(t *testing.T) {
	h := newHarness(t)
	h.koll("victor", "task", "create", "--board", "house", "--title", "Paint the house", "--driver", "pm")
	h.koll("victor", "step", "add", "paint-the-house", "Pick a colour", "--slug", "colour", "--owner", "pm")
	h.koll("victor", "step", "add", "paint-the-house", "Get quotes", "--slug", "quotes", "--owner", "pm", "--field", "quotes")
	h.koll("victor", "step", "add", "paint-the-house", "Not before spring", "--slug", "spring", "--kind", "timer", "--until", "2027-05-01", "--owner", "pm")
	h.koll("victor", "step", "add", "paint-the-house", "Not before spring", "--slug", "spring", "--kind", "timer", "--until", "2027-05-01")
	h.koll("victor", "step", "add", "paint-the-house", "Paint", "--slug", "paint", "--after", "colour,quotes,spring")
	h.koll("victor", "step", "add", "paint-the-house", "Painters confirm a date", "--slug", "date", "--kind", "wait",
		"--owner", "victor", "--after", "quotes", "--within", "5d", "--every", "2d")
	h.koll("pm", "claim", "paint-the-house/colour")
	h.koll("pm", "ask", "paint-the-house/colour", "--to", "victor")
	h.koll("pm", "ask", "paint-the-house/colour", "--to", "eva", "--prompt", "Which colour?")
	h.koll("pm", "ask", "paint-the-house/colour", "--to", "victor,human", "--prompt", "Which colour, and what is the budget?")
	h.koll("pm", "claim", "paint-the-house/colour")
	h.koll("pm", "answer", "paint-the-house/colour", "Red")
	h.koll("pm", "show", "paint-the-house")
	h.koll("victor", "answer", "paint-the-house/colour", "Barn red; at most 45000 SEK.")
	h.koll("pm", "show", "paint-the-house/colour")
	h.koll("pm", "wait", "paint-the-house/quotes")
	h.koll("pm", "wait", "paint-the-house/quotes", "--until", "yesterday")
	h.koll("pm", "claim", "paint-the-house/quotes")
	h.koll("pm", "wait", "paint-the-house/quotes", "--on", "3 painters send quotes", "--until", "+2d", "--due", "+5d", "--note", "Chase them on Friday.")
	h.koll("pm", "show", "paint-the-house/quotes")
	h.koll("pm", "show", "paint-the-house/3-painters-send-quotes")
	h.koll("pm", "answer", "paint-the-house/3-painters-send-quotes", "x")
	h.koll("pm", "claim", "paint-the-house/3-painters-send-quotes")
	h.koll("pm", "waiting", "--mine")
	h.koll("victor", "waiting", "--mine")
	h.clock.Advance(49 * time.Hour)
	if _, err := h.svc.ExpireDueWaits(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.koll("pm", "next")
	h.koll("pm", "waiting", "--mine")
	h.koll("pm", "wait", "paint-the-house/3-painters-send-quotes", "--on", "the last painter")
	h.koll("pm", "wait", "paint-the-house/3-painters-send-quotes", "--until", "+4d")
	h.koll("pm", "wait", "paint-the-house/3-painters-send-quotes", "--until", "+1d", "--note", "2 of 3 in")
	h.koll("victor", "resume", "paint-the-house/3-painters-send-quotes")
	h.koll("pm", "complete", "paint-the-house/3-painters-send-quotes")
	h.koll("pm", "show", "paint-the-house/3-painters-send-quotes")
	h.koll("pm", "complete", "paint-the-house/quotes", "--field", "quotes=3 quotes, 38-52k")
	h.koll("pm", "show", "paint-the-house/date")
	h.koll("pm", "wait", "paint-the-house/spring", "--until", "+1d")
	// A watcher's wait past its due: pm, the driver, hears of it.
	h.koll("victor", "step", "add", "paint-the-house", "Paint delivered", "--slug", "delivery", "--kind", "wait", "--owner", "agent", "--within", "1d")
	h.clock.Advance(25 * time.Hour)
	if _, err := h.svc.ExpireDueWaits(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.koll("pm", "next")
	h.koll("victor", "waiting")
	h.koll("pm", "show", "paint-the-house")
	h.koll("pm", "show", "paint-the-house/delivery")
	h.koll("pm", "wait", "paint-the-house/delivery", "--note", "not yet")
	h.koll("pm", "wait", "paint-the-house/delivery", "--due", "+1d", "--note", "the shop says tomorrow")
	h.koll("pm", "show", "paint-the-house/delivery")
	h.koll("pm", "log", "paint-the-house", "--limit", "8")
	h.koll("pm", "step", "edit", "paint-the-house/spring", "--until", "2027-04-15", "--reason", "an early spring")
	h.koll("pm", "step", "edit", "paint-the-house/spring", "--kind", "work", "--reason", "no need to wait")
	h.koll("pm", "show", "paint-the-house", "--json")
	h.golden("waiting")
}

// A step is claimed only once the steps it comes after are done. The
// painters are to be called on Wednesday, but Tuesday turns out to suit:
// the timer is ended, on the record, and then the call is claimed.
func TestNotReady(t *testing.T) {
	h := newHarness(t)
	h.koll("victor", "task", "create", "--board", "house", "--title", "Paint the house", "--driver", "pm")
	h.koll("victor", "step", "add", "paint-the-house", "Pick a colour", "--slug", "colour", "--owner", "victor")
	h.koll("victor", "step", "add", "paint-the-house", "Not before Wednesday", "--slug", "wednesday", "--kind", "timer", "--until", "wed 09:00")
	h.koll("victor", "step", "add", "paint-the-house", "Call the painters", "--slug", "call", "--owner", "pm", "--after", "wednesday")
	h.koll("victor", "step", "add", "paint-the-house", "Paint", "--slug", "paint", "--after", "colour,wednesday,call")
	h.koll("pm", "claim", "paint-the-house/call")
	h.koll("pm", "complete", "paint-the-house/call")
	h.koll("pm", "claim", "paint-the-house/paint")
	h.koll("pm", "complete", "paint-the-house/wednesday")
	h.koll("pm", "claim", "paint-the-house/call")
	h.koll("pm", "log", "paint-the-house", "--limit", "3")
	h.koll("victor", "task", "hold", "paint-the-house")
	h.koll("victor", "claim", "paint-the-house/colour")
	h.golden("ready")
}

func TestComments(t *testing.T) {
	h := newHarness(t)
	h.koll("victor", "task", "create", "--board", "house", "--title", "Paint the house", "--driver", "pm")
	h.koll("victor", "step", "add", "paint-the-house", "Phone the painters", "--slug", "call", "--owner", "pm")
	h.koll("pm", "ack", "paint-the-house")
	h.koll("victor", "comment", "paint-the-house", "Go for red, not blue.")
	h.koll("pm", "show", "paint-the-house")
	h.koll("pm", "comment", "paint-the-house", "Noted, @victor. I will ask @eva too.", "--step", "call")
	h.koll("pm", "show", "paint-the-house")
	h.koll("victor", "comment", "paint-the-house", "Which number?", "--step", "call", "--pause-as-ask")
	h.koll("pm", "comment", "paint-the-house", "@victor which number should I use?", "--step", "paint-the-house/call", "--pause-as-ask")
	h.koll("victor", "show", "paint-the-house")
	h.koll("victor", "answer", "paint-the-house/call", "555-1234")
	h.koll("victor", "attention", "add", "paint-the-house", "agent")
	h.koll("victor", "attention", "add", "paint-the-house", "pm", "--step", "call", "--reason", "check the number")
	h.koll("victor", "attention", "add", "paint-the-house", "victor", "--reason", "follow up on Friday")
	h.koll("victor", "show", "paint-the-house")
	h.koll("pm", "comment", "paint-the-house", "Done.", "--json")
	h.golden("comments")
}

func TestReferences(t *testing.T) {
	h := newHarness(t)
	h.koll("victor", "task", "create", "--board", "house", "--title", "Paint")
	h.koll("victor", "task", "create", "--board", "work", "--title", "Paint")
	h.koll("victor", "task", "create", "--board", "work", "--title", "Report")
	h.koll("victor", "step", "add", "work/report", "Write it")
	h.koll("victor", "show", "paint")
	h.koll("pm", "show", "paint")
	h.koll("victor", "show", "report/write-it")
	h.koll("victor", "show", "work/report")
	h.koll("victor", "show", "nope")
	h.koll("victor", "show", "house/paint/nope")
	h.koll("victor", "show", "Not A Ref")
	h.koll("eva", "show", "house/paint")
	h.koll("pm", "task", "create", "--board", "work", "--title", "Sneak in")
	h.golden("references")
}

func TestErrors(t *testing.T) {
	h := newHarness(t)
	h.exec(run{args: []string{"whoami"}, env: map[string]string{"KOLL_URL": ""}})
	h.exec(run{args: []string{"whoami"}, env: map[string]string{"KOLL_TOKEN": "koll_nonsense"}})
	h.exec(run{args: []string{"whoami"}, env: map[string]string{"KOLL_URL": "http://127.0.0.1:1", "KOLL_TOKEN": "koll_x"}})
	h.exec(run{as: "pm", version: "0.0.0", args: []string{"whoami"}})
	h.exec(run{as: "pm", version: "v" + version.MinClientVersion, args: []string{"whoami"}})
	h.koll("pm", "frobnicate")
	h.koll("pm", "task", "frobnicate")
	h.koll("pm", "task", "create", "--board", "house")
	h.koll("pm", "show")
	h.koll("pm", "task", "create", "--board", "house", "--title", "x", "--bogus")
	h.koll("pm", "task", "create", "--board", "house", "--title", "x", "--due", "someday")
	h.koll("pm", "step", "add", "house/x", "y", "--field", "?")
	h.golden("errors")
}

func TestLogin(t *testing.T) {
	h := newHarness(t)
	h.exec(run{args: []string{"login", h.srv.URL}, env: map[string]string{"KOLL_URL": ""}, stdin: "koll_wrong\n"})
	h.exec(run{args: []string{"login", h.srv.URL}, env: map[string]string{"KOLL_URL": ""}, stdin: h.tokens["pm"] + "\n"})
	// With nothing in the environment, the saved login is used.
	h.exec(run{args: []string{"whoami"}, env: map[string]string{"KOLL_URL": ""}})
	h.golden("login")

	p := filepath.Join(h.cfgDir, "koll", "config")
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("config mode %v, want 0600", fi.Mode().Perm())
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), h.tokens["pm"]) {
		t.Fatalf("config %s", b)
	}
}

// planDocument is the design's example, waiting until a date after the
// harness's clock.
const planDocument = `board: house
title: Paint the house
slug: paint-the-house
description: |
  Exterior, summer 2027. PM may contact painters by email drafts only;
  a human sends them.
driver: pm
summary: Scoping; need painter quotes.
decisions:
  budget_sek: "45000"
sections:
  - slug: quotes
    title: Get quotes
    steps:
      - slug: list-painters
        title: Find three local painters
        owner: pm
        fields:
          - { key: painters, label: Painters and phone numbers }
      - slug: call-painters
        title: Phone the painters
        owner: human
        after: [list-painters]
        description: |
          Script: …
          Done when: all three have answered or declined.
        fields:
          - { key: call_notes }
          - { key: quotes, optional: true }
      - slug: quotes-in
        title: Painters send their quotes
        kind: wait
        owner: human
        after: [call-painters]
        due: "2027-04-12T09:00"
`

func TestDocuments(t *testing.T) {
	h := newHarness(t)
	file := filepath.Join(h.cfgDir, "plan.yaml")
	if err := os.MkdirAll(h.cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(planDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	h.koll("pm", "task", "create", "-f", file)
	h.koll("pm", "show", "house/paint-the-house")
	h.koll("pm", "show", "house/paint-the-house/quotes-in")

	// One sentence and the starter template.
	h.koll("victor", "task", "create", "--board", "house", "--driver", "pm", "I want my house painted next year")
	h.koll("pm", "show", "house/i-want-my-house-painted-next-year/scope-this-task")

	// Every error at once, and nothing created.
	h.exec(run{as: "victor", stdin: `
board: house
title: Fix the roof
driver: human
due: someday
decisions: { Budget: "1" }
sections:
  - slug: work
    title: Work
    steps:
      - { slug: Bad Slug, title: One }
      - { slug: two, title: Two, owner: bob, after: [three, nowhere] }
      - { slug: three, title: Three, after: [two] }
      - { slug: two, title: Again, kind: wait }
`, args: []string{"task", "create", "-f", "-"}})
	h.exec(run{as: "victor", stdin: "title: 5\ncolour: red\ndecisions: { budget: 45000 }\nsections: [{ steps: [{ slug: a }] }]\n",
		args: []string{"task", "create", "--board", "house", "-f", "-"}})
	h.exec(run{as: "victor", stdin: "title: [oops\n", args: []string{"task", "create", "-f", "-"}})
	h.exec(run{as: "victor", stdin: `{"board": "work", "title": "Wrong board"}`, args: []string{"task", "create", "--board", "house", "-f", "-"}})
	h.koll("victor", "show", "fix-the-roof")

	// Adding to a task's plan.
	apply := `sections:
  - slug: quotes
    steps:
      - { slug: sign, title: Sign the contract, owner: victor, after: [pick] }
      - { slug: pick, title: Pick a painter, owner: human, after: [quotes-in] }
  - title: Painting
    steps:
      - { title: Paint, after: [sign] }
`
	h.exec(run{as: "pm", stdin: apply, args: []string{"plan", "apply", "paint-the-house", "-f", "-"}})
	h.exec(run{as: "pm", stdin: apply, args: []string{"plan", "apply", "paint-the-house", "-f", "-", "--reason", "the plan victor approved"}})
	h.exec(run{as: "victor", stdin: "title: X\nsections: [{ slug: nope, steps: [{ slug: sign, title: Again }] }]\n",
		args: []string{"plan", "apply", "house/paint-the-house", "-f", "-"}})
	h.koll("victor", "plan", "apply", "house/paint-the-house")

	// Usage.
	h.koll("victor", "task", "create", "--board", "house")
	h.koll("victor", "task", "create", "--board", "house", "--title", "A", "A sentence")
	h.koll("victor", "task", "create", "-f", file, "--due", "+1d")
	h.koll("victor", "task", "create", "--board", "house", "--description", "x", "A sentence")
	h.koll("victor", "task", "create", "--title", "No board")
	h.golden("documents")
}
