package api

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"testing"

	"github.com/boivie/koll/internal/api/types"
)

// upload posts a multipart form: fields in order, then the file when name
// is not empty.
func (f *fixture) upload(token string, fields [][2]string, name, mediaType, content string) resp {
	f.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, kv := range fields {
		if err := mw.WriteField(kv[0], kv[1]); err != nil {
			f.t.Fatal(err)
		}
	}
	if name != "" {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
		if mediaType != "" {
			h.Set("Content-Type", mediaType)
		}
		pw, err := mw.CreatePart(h)
		if err != nil {
			f.t.Fatal(err)
		}
		_, _ = io.WriteString(pw, content)
	}
	_ = mw.Close()
	r, err := http.NewRequest("POST", f.srv.URL+"/api/v1/boards/house/tasks/paint-the-house/artifacts/files", &buf)
	if err != nil {
		f.t.Fatal(err)
	}
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close() //nolint:errcheck
	b, _ := io.ReadAll(res.Body)
	return resp{status: res.StatusCode, header: res.Header, body: b}
}

func TestArtifacts_Files(t *testing.T) {
	f, victor, pm, eva := taskFixture(t)
	f.do("POST", "/api/v1/boards/house/tasks", req{token: victor, body: types.CreateTask{Title: "Paint the house"}})
	f.do("POST", "/api/v1/boards/house/tasks/paint-the-house/steps", req{token: victor, body: types.CreateStep{Title: "Call"}})

	r := f.upload(pm, [][2]string{{"title", "Quote"}, {"step", "call"}}, "quote.pdf", "application/pdf", "%PDF quote")
	if r.status != http.StatusCreated {
		t.Fatalf("upload: %d %s", r.status, r.body)
	}
	pdf := decode[types.Artifact](t, r)
	if pdf.Title != "Quote" || pdf.Step != "house/paint-the-house/call" || pdf.MediaType != "application/pdf" || pdf.Size != 10 {
		t.Fatalf("uploaded %+v", pdf)
	}
	html := decode[types.Artifact](t, f.upload(pm, nil, "page.html", "text/html", "<script>alert(1)</script>"))
	svg := decode[types.Artifact](t, f.upload(pm, nil, "pic.svg", "image/svg+xml", "<svg/>"))

	for _, c := range []struct {
		id          int64
		ctype, disp string
	}{
		{pdf.ID, "application/pdf", `inline; filename=quote.pdf`},
		{html.ID, "text/html", `attachment; filename=page.html`},
		{svg.ID, "image/svg+xml", `attachment; filename=pic.svg`},
	} {
		r := f.do("GET", "/api/v1/artifacts/"+itoa(c.id)+"/content", req{token: victor})
		if r.status != http.StatusOK || r.header.Get("Content-Type") != c.ctype || r.header.Get("Content-Disposition") != c.disp ||
			r.header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("download %d: %d %v", c.id, r.status, r.header)
		}
	}
	r = f.do("GET", "/api/v1/artifacts/"+itoa(pdf.ID)+"/content", req{token: victor})
	if string(r.body) != "%PDF quote" {
		t.Fatalf("content %q", r.body)
	}
	if r := f.do("GET", "/api/v1/artifacts/"+itoa(pdf.ID)+"/content", req{token: eva}); r.status != http.StatusNotFound {
		t.Fatalf("eva downloads: %d", r.status)
	}

	if r := f.upload(pm, [][2]string{{"title", "x"}}, "", "", ""); r.status != http.StatusBadRequest || !strings.Contains(string(r.body), "no part named file") {
		t.Fatalf("no file: %d %s", r.status, r.body)
	}
	if r := f.upload(pm, [][2]string{{"colour", "red"}}, "a.txt", "", "a"); r.status != http.StatusBadRequest {
		t.Fatalf("unknown field: %d %s", r.status, r.body)
	}
	if r := f.upload(pm, nil, "big.bin", "", strings.Repeat("x", 1<<20+1)); r.status != http.StatusBadRequest || !strings.Contains(string(r.body), "1 MiB") {
		t.Fatalf("too large: %d %s", r.status, r.body)
	}
	r = f.do("POST", "/api/v1/boards/house/tasks/paint-the-house/artifacts/files", req{token: pm, body: map[string]string{"file": "x"}})
	if r.status != http.StatusBadRequest {
		t.Fatalf("JSON upload: %d %s", r.status, r.body)
	}

	r = f.do("GET", "/api/v1/openapi.json", req{})
	if !strings.Contains(string(r.body), `"multipart/form-data"`) {
		t.Fatal("the upload's form is not in the OpenAPI document")
	}
}

func TestArtifacts_Notes(t *testing.T) {
	f, victor, pm, _ := taskFixture(t)
	f.do("POST", "/api/v1/boards/house/tasks", req{token: victor, body: types.CreateTask{Title: "Paint the house"}})
	r := f.do("POST", "/api/v1/boards/house/tasks/paint-the-house/artifacts/notes", req{token: pm, body: types.CreateNote{Title: "Log", Body: "one"}})
	if r.status != http.StatusCreated {
		t.Fatalf("add note: %d %s", r.status, r.body)
	}
	n := decode[types.Artifact](t, r)
	two := "two"
	r = f.do("PATCH", "/api/v1/artifacts/"+itoa(n.ID), req{token: victor, body: types.UpdateNote{Version: 1, Body: &two}})
	if e := decode[types.Artifact](t, r); r.status != http.StatusOK || e.Version != 2 || *e.Body != "two" {
		t.Fatalf("edit: %d %s", r.status, r.body)
	}
	r = f.do("GET", "/api/v1/artifacts/"+itoa(n.ID)+"/versions/1", req{token: victor})
	if v := decode[types.NoteVersion](t, r); v.Body != "one" || v.Current {
		t.Fatalf("version 1: %s", r.body)
	}
	r = f.do("GET", "/api/v1/boards/house/tasks/paint-the-house", req{token: victor})
	if task := decode[types.Task](t, r); len(task.Artifacts) != 1 || task.Artifacts[0].Body != nil {
		t.Fatalf("task artifacts: %+v", task.Artifacts)
	}
	r = f.do("DELETE", "/api/v1/artifacts/"+itoa(n.ID)+"?reason=done", req{token: victor})
	if d := decode[types.Artifact](t, r); r.status != http.StatusOK || d.DeletedAt == nil {
		t.Fatalf("delete: %d %s", r.status, r.body)
	}
}
