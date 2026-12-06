package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jonboulle/clockwork"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/backup"
	"github.com/boivie/koll/internal/blob"
	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/store"
)

// seedInstance fills a data directory through the domain, as a server would:
// an admin and an agent with tokens, a board with two tasks, a note saved
// three times, files (one uploaded twice, one on a step), a link and a
// deleted note. It answers the tokens by handle.
func seedInstance(t *testing.T, dataDir string) map[string]string {
	t.Helper()
	ctx := context.Background()
	if _, err := prepareDataDir(dataDir); err != nil {
		t.Fatal(err)
	}
	clock := clockwork.NewRealClock()
	st, err := store.Open(ctx, filepath.Join(dataDir, "koll.db"), store.Options{BackupsDir: filepath.Join(dataDir, "backups"), Clock: clock})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck
	svc := domain.New(st, clock, zap.NewNop())
	blobs, err := blob.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	svc.UseBlobs(blobs, 1<<20)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	op := domain.OperatorActor()
	tokens := map[string]string{}
	ids := map[string]int64{}
	for _, m := range []domain.NewMember{
		{Handle: "victor", Kind: domain.KindHuman, IsAdmin: true},
		{Handle: "pm", Kind: domain.KindAgent},
	} {
		mm, err := svc.CreateMember(ctx, op, m)
		must(err)
		ids[m.Handle] = mm.ID
		_, tokens[m.Handle], err = svc.CreateToken(ctx, op, m.Handle, "tests")
		must(err)
	}
	_, err = svc.CreateBoard(ctx, op, domain.NewBoard{Name: "House"})
	must(err)
	must(svc.SetBoardMember(ctx, op, "house", "victor", true))
	must(svc.SetBoardMember(ctx, op, "house", "pm", true))
	victor, pm := domain.MemberActor(ids["victor"]), domain.MemberActor(ids["pm"])

	paint, err := svc.CreateTask(ctx, victor, domain.NewTask{Board: "house", Title: "Paint the house", Driver: "pm", Description: "Before summer."})
	must(err)
	_, err = svc.AddStep(ctx, victor, paint, domain.NewStep{Title: "Call painters", Owner: "victor"})
	must(err)
	_, err = svc.CreateTask(ctx, victor, domain.NewTask{Board: "house", Title: "Fix the gutter"})
	must(err)

	note, err := svc.AddNote(ctx, pm, paint, domain.NewNote{Title: "Quotes", Body: "None yet."})
	must(err)
	for i, body := range []string{"One quote: 40k.", "Two quotes: 40k and 35k."} {
		b := body
		_, err = svc.EditNote(ctx, pm, note.ID, domain.NoteEdit{Version: i + 1, Body: &b})
		must(err)
	}
	photo := bytes.Repeat([]byte("not really a jpeg "), 5000)
	for _, f := range []domain.NewFile{
		{FileName: "wall.jpg", MediaType: "image/jpeg", Body: bytes.NewReader(photo)},
		{FileName: "wall-again.jpg", MediaType: "image/jpeg", Body: bytes.NewReader(photo)},
		{Step: "call-painters", FileName: "numbers.txt", MediaType: "text/plain", Body: strings.NewReader("Anna 0701234567\n")},
	} {
		_, err = svc.UploadFile(ctx, victor, paint, f)
		must(err)
	}
	_, err = svc.AddLink(ctx, victor, paint, domain.NewLink{URL: "https://example.com/paint"})
	must(err)
	gone, err := svc.AddNote(ctx, victor, paint, domain.NewNote{Title: "Scratch", Body: "x"})
	must(err)
	_, err = svc.DeleteArtifact(ctx, victor, gone.ID, "")
	must(err)
	return tokens
}

// get reads a path from a server with a token, failing the test unless it
// answers 200.
func get(t *testing.T, base, token, path string) []byte {
	t.Helper()
	body, code := getStatus(t, base, token, path)
	if code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, code, body)
	}
	return body
}

func getStatus(t *testing.T, base, token, path string) ([]byte, int) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, base+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return body, resp.StatusCode
}

// unpack restores an archive the documented way: unzip it into an empty
// data directory.
func unpack(t *testing.T, archive []byte, dataDir string) backup.Manifest {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	var m backup.Manifest
	for i, f := range zr.File {
		if i == 0 && f.Name != backup.ManifestName {
			t.Errorf("the archive starts with %s, not the manifest", f.Name)
		}
		dest := filepath.Join(dataDir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			t.Fatal(err)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close() //nolint:errcheck
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == backup.ManifestName {
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(dest, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

// snapshotReads is everything a member can read about the seeded board's
// tasks, by path: each task, its history, its artifacts, every version of
// every note, every file's bytes.
func snapshotReads(t *testing.T, base, token string) map[string]string {
	t.Helper()
	reads := map[string]string{}
	read := func(path string) []byte {
		b := get(t, base, token, path)
		reads[path] = string(b)
		return b
	}
	var board types.BoardTasks
	if err := json.Unmarshal(read("/api/v1/boards/house/tasks"), &board); err != nil {
		t.Fatal(err)
	}
	if len(board.Tasks) != 2 {
		t.Fatalf("want two tasks, got %+v", board.Tasks)
	}
	for _, task := range board.Tasks {
		base := "/api/v1/boards/" + strings.Replace(task.Path, "/", "/tasks/", 1)
		read(base)
		read(base + "/history")
		var arts types.Artifacts
		if err := json.Unmarshal(read(base+"/artifacts"), &arts); err != nil {
			t.Fatal(err)
		}
		for _, a := range arts.Artifacts {
			p := fmt.Sprintf("/api/v1/artifacts/%d", a.ID)
			read(p)
			switch a.Kind {
			case "note":
				for v := 1; v <= a.Version; v++ {
					read(fmt.Sprintf("%s/versions/%d", p, v))
				}
			case "file":
				read(p + "/content")
			}
		}
	}
	return reads
}

func TestBackup_RoundTrip(t *testing.T) {
	root := t.TempDir()
	dataA := filepath.Join(root, "a")
	tokens := seedInstance(t, dataA)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	baseA, doneA := startServe(t, ctx, dataA)
	want := snapshotReads(t, baseA, tokens["victor"])
	if n := len(want); n < 14 {
		t.Fatalf("the seed reads too little to compare (%d reads)", n)
	}

	// Only an admin downloads a backup.
	if _, code := getStatus(t, baseA, tokens["pm"], "/api/v1/admin/backup"); code != http.StatusForbidden {
		t.Errorf("an agent downloading a backup: %d", code)
	}
	if _, code := getStatus(t, baseA, "", "/api/v1/admin/backup"); code != http.StatusUnauthorized {
		t.Errorf("no token downloading a backup: %d", code)
	}
	fromAPI := get(t, baseA, tokens["victor"], "/api/v1/admin/backup")

	// From the host, beside the running server.
	out := filepath.Join(root, "host-backup.zip")
	var stdout bytes.Buffer
	hostManifest, err := writeBackup(context.Background(), dataA, out, &stdout, clockwork.NewRealClock())
	if err != nil {
		t.Fatal(err)
	}
	fromHost, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("the temporary archive is left behind: %v", err)
	}
	if hostManifest.Files != 2 {
		t.Errorf("want the two distinct files in the host's manifest, got %+v", hostManifest)
	}
	if entries, _ := os.ReadDir(filepath.Join(dataA, "backups")); len(entries) != 0 {
		t.Errorf("a snapshot is left in backups/: %v", entries)
	}

	for name, archive := range map[string][]byte{"api": fromAPI, "host": fromHost} {
		t.Run(name, func(t *testing.T) {
			dataB := filepath.Join(root, "restored-"+name)
			m := unpack(t, archive, dataB)
			if m.Format != backup.Format || m.FormatVersion != backup.FormatVersion || m.SchemaVersion != store.SchemaVersion() ||
				m.KollVersion == "" || m.CreatedAt.IsZero() || m.Database != "koll.db" || m.Files != 2 || m.FileBytes != int64(len("Anna 0701234567\n")+5000*len("not really a jpeg ")) {
				t.Errorf("manifest: %+v", m)
			}
			ctxB, cancelB := context.WithCancel(context.Background())
			baseB, doneB := startServe(t, ctxB, dataB)
			got := snapshotReads(t, baseB, tokens["victor"])
			for path, w := range want {
				if got[path] != w {
					t.Errorf("%s reads differently after the restore:\nbefore: %.300s\nafter:  %.300s", path, w, got[path])
				}
			}
			if len(got) != len(want) {
				t.Errorf("%d reads after the restore, %d before", len(got), len(want))
			}
			cancelB()
			if err := <-doneB; err != nil {
				t.Fatal(err)
			}
		})
	}

	cancel()
	if err := <-doneA; err != nil {
		t.Fatal(err)
	}
}

func TestBackup_RefusesADirectoryWithoutADatabase(t *testing.T) {
	_, err := writeBackup(context.Background(), t.TempDir(), filepath.Join(t.TempDir(), "x.zip"), io.Discard, clockwork.NewRealClock())
	if err == nil || !strings.Contains(err.Error(), "no Koll database") {
		t.Fatalf("got %v", err)
	}
}
