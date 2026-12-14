package cli_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/boivie/koll/internal/cli"
	"github.com/boivie/koll/internal/domain"
)

// TestTaskSessions: pm runs on house/paint from the worktree wt-a with a
// session-only token, while a subagent of it writes from a directory of its
// own; then a second run takes the task over from wt-b, and wt-a fails
// loudly from then on.
func TestTaskSessions(t *testing.T) {
	h := newHarness(t)
	h.workDir = t.TempDir()
	dir := func(parts ...string) string {
		p := filepath.Join(append([]string{h.workDir}, parts...)...)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	dir("wt-a", ".git")
	dir("wt-b", ".jj")
	wtA, wtASub, wtB, sub := dir("wt-a"), dir("wt-a", "src", "pkg"), dir("wt-b"), dir("scratch", "subagent")
	_, token, err := h.svc.IssueToken(context.Background(), domain.OperatorActor(), "pm", "worktrees", domain.TokenSession)
	if err != nil {
		t.Fatal(err)
	}
	h.tokens["pm-wt"] = token
	in := func(d, as string, args ...string) int {
		t.Helper()
		return h.exec(run{as: as, dir: d, args: args})
	}
	want := func(code, wantCode int) {
		t.Helper()
		if code != wantCode {
			t.Fatalf("exit %d, want %d:\n%s", code, wantCode, h.out.String())
		}
	}

	in(sub, "victor", "task", "create", "--board", "house", "--title", "Paint")
	in(sub, "victor", "step", "add", "house/paint", "Buy paint")
	in(sub, "victor", "step", "add", "house/paint", "Prime the walls")
	in(sub, "victor", "task", "create", "--board", "house", "--title", "Fence")
	in(sub, "victor", "step", "add", "house/fence", "Measure")

	// A session-only token has no queue and no writes outside a session.
	want(in(wtASub, "pm-wt", "next"), cli.ExitRefused)
	want(in(wtASub, "pm-wt", "claim", "house/paint/buy-paint"), cli.ExitRefused)
	want(in(wtASub, "pm-wt", "session", "show"), 0)

	// The parent starts its session from a subdirectory of its worktree: the
	// session is the worktree's.
	want(in(wtASub, "pm-wt", "session", "start", "house/paint"), 0)
	in(wtASub, "pm-wt", "whoami")
	want(in(wtA, "pm-wt", "session", "show"), 0)
	in(wtA, "pm-wt", "next")
	want(in(wtA, "pm-wt", "claim", "house/paint/buy-paint"), 0)

	// A subagent in a directory of its own writes into the parent's
	// session, found from the task it writes to; another task has none.
	want(in(sub, "pm-wt", "claim", "house/paint/prime-the-walls"), 0)
	want(in(sub, "pm-wt", "claim", "house/fence/measure"), cli.ExitRefused)
	// From the session, another task is out of bounds.
	want(in(wtA, "pm-wt", "claim", "house/fence/measure"), cli.ExitRefused)
	in(wtASub, "pm-wt", "next")
	// Every live session of the member, with what it holds, from anywhere.
	want(in(wtA, "pm-wt", "session", "list"), 0)
	// A full token outside any session sees whose the steps are.
	in(sub, "pm", "next")
	// Nothing ends while it runs.
	want(in(wtA, "pm-wt", "session", "end"), cli.ExitRefused)
	want(in(wtA, "pm-wt", "session", "start", "house/fence"), cli.ExitRefused)

	// Another run takes the task over from wt-b; wt-a fails loudly.
	h.clock.Advance(10 * time.Minute)
	want(in(wtB, "pm-wt", "session", "start", "house/paint", "--label", "rerun", "--url", "ftp://nope"), cli.ExitUsage)
	want(in(wtB, "pm-wt", "session", "start", "house/paint", "--label", "rerun", "--url", "https://claude.ai/code/session_01abc"), 0)
	want(in(wtA, "pm-wt", "next"), cli.ExitError)
	want(in(wtASub, "pm-wt", "complete", "house/paint/buy-paint"), cli.ExitError)
	want(in(wtA, "pm-wt", "session", "list"), 0)
	// whoami and session show say how it ended, and the guide and the
	// session's help still read there.
	want(in(wtASub, "pm-wt", "whoami"), 0)
	want(in(wtASub, "pm-wt", "session", "show"), 0)
	want(in(wtA, "pm-wt", "session", "--help"), 0)
	for _, args := range [][]string{{"--help"}, {"help", "concepts"}} {
		before := h.out.String()
		want(in(wtA, "pm-wt", args...), 0)
		if got := strings.TrimPrefix(h.out.String(), before); !strings.Contains(got, "koll session start") {
			t.Fatalf("koll %v in an ended session:\n%s", args, got)
		}
		// The guide is too long for the transcript.
		h.out.Reset()
		h.out.WriteString(before)
	}
	in(wtB, "pm-wt", "next")
	want(in(wtB, "pm-wt", "claim", "house/paint/buy-paint"), 0)
	// The step claimed in a session with a URL keeps the link to the run.
	want(in(wtB, "pm-wt", "show", "house/paint/buy-paint"), 0)
	want(in(wtB, "pm-wt", "session", "show"), 0)
	want(in(wtB, "pm-wt", "complete", "house/paint/buy-paint"), 0)
	want(in(wtB, "pm-wt", "complete", "house/paint/prime-the-walls"), 0)
	in(wtB, "pm-wt", "next")

	// wt-a forgets its ended session; wt-b switches to another task.
	want(in(wtA, "pm-wt", "session", "end"), 0)
	want(in(wtA, "pm-wt", "next"), cli.ExitRefused)
	want(in(wtB, "pm-wt", "session", "start", "house/fence"), 0)
	in(wtB, "pm-wt", "next")
	want(in(wtB, "pm-wt", "session", "end"), 0)
	want(in(wtB, "pm-wt", "session", "end"), cli.ExitUsage)
	want(in(wtB, "pm-wt", "session", "list"), 0)
	h.golden("sessions")
}
