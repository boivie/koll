package cli_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/boivie/koll/internal/cli"
)

// nextWait runs `koll next --wait` as a member outside the transcript, so it
// can run beside other commands.
func (h *harness) nextWait(as, wait string) (string, time.Duration) {
	var stdout, stderr bytes.Buffer
	vars := map[string]string{"KOLL_URL": h.srv.URL, "KOLL_TOKEN": h.tokens[as]}
	env := &cli.Env{
		Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		Getenv:    func(k string) string { return vars[k] },
		ConfigDir: func() (string, error) { return h.cfgDir, nil },
		HTTP:      h.srv.Client(), Version: "dev",
	}
	root := cli.Root(env)
	root.SetArgs([]string{"next", "--wait", wait})
	start := time.Now()
	if err := cli.Execute(context.Background(), env, root); err != nil {
		cli.PrintError(&stderr, err)
	}
	return stdout.String() + stderr.String(), time.Since(start)
}

func TestNextWait(t *testing.T) {
	h := newHarness(t)

	// Nothing is pm's turn: it waits the whole time, then says so.
	out, took := h.nextWait("pm", "300ms")
	if out != "nothing needs you now\n" || took < 300*time.Millisecond {
		t.Fatalf("after %v: %q", took, out)
	}

	// Something that becomes pm's turn while it waits ends the wait at once.
	type result struct {
		out  string
		took time.Duration
	}
	done := make(chan result)
	go func() {
		out, took := h.nextWait("pm", "30s")
		done <- result{out, took}
	}()
	time.Sleep(200 * time.Millisecond)
	if code := h.koll("victor", "task", "create", "--board", "house", "--driver", "pm", "Paint the fence"); code != 0 {
		t.Fatalf("create: exit %d\n%s", code, h.out.String())
	}
	select {
	case r := <-done:
		if !strings.Contains(r.out, "house/paint-the-fence/") || r.took > 10*time.Second {
			t.Fatalf("after %v: %q", r.took, r.out)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("next --wait did not wake when a step became pm's turn")
	}

	// With something already there it answers at once.
	out, took = h.nextWait("pm", "30s")
	if !strings.Contains(out, "house/paint-the-fence/") || took > 5*time.Second {
		t.Fatalf("after %v: %q", took, out)
	}
}
