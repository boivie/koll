package domain

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/boivie/koll/internal/blob"
)

// withBlobs gives the world a blob store in a directory the test can look
// into, with a small upload limit.
func (w *world) withBlobs() string {
	w.t.Helper()
	dir := w.t.TempDir()
	b, err := blob.New(dir)
	w.must(err)
	w.s.UseBlobs(b, 64)
	return dir
}

// objects lists the files under the blob store's object directory.
func objects(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(filepath.Join(dir, "blobs"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, d.Name())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNotes(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint the house")
	step := w.step(ref, "Call painters")
	n, err := w.s.AddNote(w.ctx, w.pm, ref, NewNote{Step: step.Name, Title: "Phone script", Body: "Hello, v1"})
	w.must(err)
	if n.Version != 1 || n.Step != "call-painters" || n.CreatedBy != "pm" || *n.Body != "Hello, v1" {
		t.Fatalf("added %+v", n)
	}
	_, err = w.s.AddNote(w.ctx, w.pm, ref, NewNote{Title: " ", Body: "x"})
	wantCode(t, err, CodeInvalid)

	body := "Hello, v2"
	_, err = w.s.EditNote(w.ctx, w.victor, n.ID, NoteEdit{Body: &body})
	wantCode(t, err, CodeInvalid) // no version
	e, err := w.s.EditNote(w.ctx, w.victor, n.ID, NoteEdit{Version: 1, Body: &body})
	w.must(err)
	if e.Version != 2 || *e.Body != body {
		t.Fatalf("edited %+v", e)
	}
	// The same text again changes nothing, so it needs no version.
	same, err := w.s.EditNote(w.ctx, w.pm, n.ID, NoteEdit{Body: &body})
	w.must(err)
	if same.Version != 2 {
		t.Fatalf("a no-op edit made version %d", same.Version)
	}
	body3 := "Hello, v3"
	_, err = w.s.EditNote(w.ctx, w.pm, n.ID, NoteEdit{Version: 1, Body: &body3})
	if ce := wantCode(t, err, CodeConflict); ce.Details.CurrentVersion != 2 {
		t.Fatalf("conflict details %+v", ce.Details)
	}
	title := "Painter phone script"
	_, err = w.s.EditNote(w.ctx, w.pm, n.ID, NoteEdit{Version: 2, Title: &title})
	w.must(err)

	for v, want := range map[int]string{1: "Hello, v1", 2: "Hello, v2", 3: "Hello, v2"} {
		nv, err := w.s.NoteVersion(w.ctx, w.victor, n.ID, v)
		w.must(err)
		if nv.Body != want {
			t.Fatalf("version %d: %q, want %q", v, nv.Body, want)
		}
	}
	_, err = w.s.NoteVersion(w.ctx, w.victor, n.ID, 4)
	wantCode(t, err, CodeNotFound)
	got, err := w.s.Artifact(w.ctx, w.victor, n.ID)
	w.must(err)
	if got.Title != title || got.Version != 3 || *got.Body != "Hello, v2" {
		t.Fatalf("read %+v", got)
	}

	hs := w.history(ref)
	var arts []historyEntry
	for _, h := range hs {
		if strings.HasPrefix(h.kind, "artifact.") {
			arts = append(arts, h)
		}
	}
	if k := kinds(arts); !slices.Equal(k, []string{"artifact.added", "artifact.edited", "artifact.edited"}) {
		t.Fatalf("history %v", k)
	}
	if d := arts[0].data; d["step"] != "house/paint-the-house/call-painters" || d["artifact_kind"] != "note" || d["actor"] != "pm" {
		t.Fatalf("added data %v", d)
	}
	if d := arts[2].data; d["title_before"] != "Phone script" {
		t.Fatalf("edited data %v", d)
	}
	if got := describe(arts[0].kind, arts[0].data); got != `added note #1 "Phone script" to house/paint-the-house/call-painters` {
		t.Fatalf("describe: %s", got)
	}
	if got := describe(arts[1].kind, arts[1].data); got != `edited note #1 "Phone script" on house/paint-the-house/call-painters (body; version 2)` {
		t.Fatalf("describe: %s", got)
	}
}

func TestLinksAndVisibility(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint the house")
	l, err := w.s.AddLink(w.ctx, w.pm, ref, NewLink{URL: "https://example.com/painters", Note: "local guild"})
	w.must(err)
	if l.Title != "https://example.com/painters" || l.Step != "" {
		t.Fatalf("added %+v", l)
	}
	for _, bad := range []string{"javascript:alert(1)", "example.com", "file:///etc/passwd", ""} {
		_, err := w.s.AddLink(w.ctx, w.pm, ref, NewLink{URL: bad})
		wantCode(t, err, CodeInvalid)
	}
	_, err = w.s.AddLink(w.ctx, w.pm, ref, NewLink{URL: "https://x.test", Step: "nope"})
	wantCode(t, err, CodeNotFound)
	_, err = w.s.Artifact(w.ctx, w.outsider, l.ID)
	wantCode(t, err, CodeNotFound)
	_, err = w.s.DeleteArtifact(w.ctx, w.outsider, l.ID, "")
	wantCode(t, err, CodeNotFound)
	title := "x"
	_, err = w.s.EditNote(w.ctx, w.pm, l.ID, NoteEdit{Version: 1, Title: &title})
	wantCode(t, err, CodeInvalid)

	v := w.view(ref)
	if len(v.Artifacts) != 1 || v.Artifacts[0].Note != "local guild" {
		t.Fatalf("task view artifacts %+v", v.Artifacts)
	}
	d, err := w.s.DeleteArtifact(w.ctx, w.pm, l.ID, "wrong guild")
	w.must(err)
	if d.DeletedAt == nil {
		t.Fatal("not marked deleted")
	}
	if v := w.view(ref); len(v.Artifacts) != 0 {
		t.Fatalf("a deleted artifact is listed: %+v", v.Artifacts)
	}
	_, err = w.s.Artifact(w.ctx, w.victor, l.ID)
	wantCode(t, err, CodeNotFound)
	last := w.history(ref)
	if h := last[len(last)-1]; h.kind != "artifact.deleted" || h.reason != "wrong guild" {
		t.Fatalf("last entry %+v", h)
	}
}

func TestWritingAnArtifactClearsAttention(t *testing.T) {
	w := newWorld(t)
	ref := w.task("Paint the house")
	w.must(w.s.AddAttention(w.ctx, w.victor, ref, "pm", "", "look at the quotes"))
	_, err := w.s.AddLink(w.ctx, w.pm, ref, NewLink{URL: "https://example.com"})
	w.must(err)
	for _, a := range w.view(ref).Attention {
		if a.Member == "pm" && a.ReasonKind == AttentionManual {
			t.Fatal("pm's item survived pm's write")
		}
	}
}

func TestUploads(t *testing.T) {
	w := newWorld(t)
	dir := w.withBlobs()
	ref := w.task("Paint the house")
	step := w.step(ref, "Collect quotes")

	a, err := w.s.UploadFile(w.ctx, w.victor, ref, NewFile{Step: step.Name, FileName: `C:\scans\quote.pdf`, MediaType: "Application/PDF", Body: strings.NewReader("%PDF quote")})
	w.must(err)
	if a.FileName != "quote.pdf" || a.Title != "quote.pdf" || a.MediaType != "application/pdf" || a.Size != 10 {
		t.Fatalf("uploaded %+v", a)
	}
	b, err := w.s.UploadFile(w.ctx, w.pm, ref, NewFile{Title: "Same quote", FileName: "copy.pdf", Body: strings.NewReader("%PDF quote")})
	w.must(err)
	if b.SHA256 != a.SHA256 || b.MediaType != "application/octet-stream" {
		t.Fatalf("second upload %+v", b)
	}
	if got := objects(t, dir); len(got) != 1 {
		t.Fatalf("identical uploads stored %v", got)
	}
	_, f, err := w.s.OpenFile(w.ctx, w.pm, a.ID)
	w.must(err)
	content, _ := io.ReadAll(f)
	_ = f.Close()
	if string(content) != "%PDF quote" {
		t.Fatalf("read %q", content)
	}

	// Refused before anything is stored: too large, or on a step that does
	// not exist.
	_, err = w.s.UploadFile(w.ctx, w.victor, ref, NewFile{FileName: "big.bin", Body: strings.NewReader(strings.Repeat("x", 65))})
	wantCode(t, err, CodeInvalid)
	_, err = w.s.UploadFile(w.ctx, w.victor, ref, NewFile{Step: "nope", FileName: "a.txt", Body: strings.NewReader("other")})
	wantCode(t, err, CodeNotFound)
	if got := objects(t, dir); len(got) != 1 {
		t.Fatalf("refused uploads stored %v", got)
	}
	if staged, _ := os.ReadDir(filepath.Join(dir, "tmp")); len(staged) != 0 {
		t.Fatalf("refused uploads left %d staged files", len(staged))
	}
	d, err := w.s.StepDetail(w.ctx, w.victor, step)
	w.must(err)
	if len(d.Artifacts) != 1 || d.Artifacts[0].ID != a.ID {
		t.Fatalf("step artifacts %+v", d.Artifacts)
	}
}

// TestUploadFailureLeavesNoArtifact: when the file cannot be stored, no
// artifact row is written, so no artifact ever lacks its file.
func TestUploadFailureLeavesNoArtifact(t *testing.T) {
	w := newWorld(t)
	dir := w.withBlobs()
	ref := w.task("Paint the house")
	objs := filepath.Join(dir, "blobs", "sha256")
	w.must(os.Chmod(objs, 0o500))
	t.Cleanup(func() { _ = os.Chmod(objs, 0o700) })
	_, err := w.s.UploadFile(w.ctx, w.victor, ref, NewFile{FileName: "a.txt", Body: strings.NewReader("abc")})
	if err == nil {
		t.Skip("the object directory is writable anyway (running as root?)")
	}
	if v := w.view(ref); len(v.Artifacts) != 0 {
		t.Fatalf("an artifact without its file: %+v", v.Artifacts)
	}
}

func TestSweepKeepsWhatIsReferenced(t *testing.T) {
	w := newWorld(t)
	dir := w.withBlobs()
	ref := w.task("Paint the house")
	kept, err := w.s.UploadFile(w.ctx, w.victor, ref, NewFile{FileName: "kept.jpg", MediaType: "image/jpeg", Body: strings.NewReader("photo")})
	w.must(err)
	gone, err := w.s.UploadFile(w.ctx, w.victor, ref, NewFile{FileName: "gone.jpg", Body: strings.NewReader("deleted photo")})
	w.must(err)
	_, err = w.s.DeleteArtifact(w.ctx, w.victor, gone.ID, "")
	w.must(err)
	n, err := w.s.AddNote(w.ctx, w.victor, ref, NewNote{Title: "Log", Body: "first"})
	w.must(err)
	second := "second"
	_, err = w.s.EditNote(w.ctx, w.victor, n.ID, NoteEdit{Version: 1, Body: &second})
	w.must(err)

	// A crash between storing an object and committing its artifact: the
	// object is in place, and nothing registers it.
	crashed, err := w.s.blobs.Put(strings.NewReader("never committed"))
	w.must(err)
	w.must(os.WriteFile(filepath.Join(dir, "tmp", "upload-1"), []byte("half"), 0o600))

	res, err := w.s.SweepBlobs(w.ctx)
	w.must(err)
	if res.Objects != 1 || res.Staged != 1 {
		t.Fatalf("swept %+v", res)
	}
	got := objects(t, dir)
	slices.Sort(got)
	want := []string{kept.SHA256, gone.SHA256}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("after the sweep %v, want %v (a soft-deleted file stays; %s goes)", got, want, crashed.SHA256)
	}
	nv, err := w.s.NoteVersion(w.ctx, w.victor, n.ID, 1)
	w.must(err)
	if nv.Body != "first" {
		t.Fatalf("version 1 after the sweep: %q", nv.Body)
	}
}
