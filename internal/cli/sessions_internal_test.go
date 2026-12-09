package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionFor_TheDeepestWorkspaceOnTheServerWins(t *testing.T) {
	es := []sessionEntry{
		{Root: "/w", URL: "http://k", ID: 1},
		{Root: "/w/inner", URL: "http://k", ID: 2},
		{Root: "/w/inner/deeper", URL: "http://other", ID: 3},
	}
	for _, c := range []struct {
		dir  string
		want int64
	}{
		{"/w", 1}, {"/w/x", 1}, {"/w/inner", 2}, {"/w/inner/deeper/x", 2}, {"/wx", 0}, {"/", 0},
	} {
		e, ok := sessionFor(es, "http://k", c.dir)
		if got := map[bool]int64{true: e.ID}[ok]; got != c.want {
			t.Errorf("%s: session %d, want %d", c.dir, got, c.want)
		}
	}
}

func TestWorkspaceRoot_IsTheNearestRepository(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(base, "repo", "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := workspaceRoot(deep); got != deep {
		t.Errorf("outside a repository: %s, want %s", got, deep)
	}
	if err := os.Mkdir(filepath.Join(base, "repo", ".jj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := workspaceRoot(deep), filepath.Join(base, "repo"); got != want {
		t.Errorf("in a repository: %s, want %s", got, want)
	}
}

func TestReadSessions_ForgetsDirectoriesThatAreGone(t *testing.T) {
	cfg, keep := t.TempDir(), t.TempDir()
	a := &app{env: &Env{ConfigDir: func() (string, error) { return cfg, nil }}}
	gone := filepath.Join(keep, "gone")
	if err := a.writeSessions([]sessionEntry{{Root: keep, ID: 1}, {Root: gone, ID: 2}}); err != nil {
		t.Fatal(err)
	}
	es, err := a.readSessions()
	if err != nil || len(es) != 1 || es[0].ID != 1 {
		t.Fatalf("sessions %+v, %v", es, err)
	}
	p, _ := a.sessionsPath()
	if b, err := os.ReadFile(p); err != nil || strings.Contains(string(b), gone) {
		t.Fatalf("the file still names %s: %s, %v", gone, b, err)
	}
}
