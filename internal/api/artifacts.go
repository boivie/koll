package api

import (
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
)

func toArtifact(v domain.ArtifactView) types.Artifact {
	out := types.Artifact{
		ID: v.ID, Task: v.TaskPath(), Kind: v.Kind, Title: v.Title, URL: v.URL, Note: v.Note, FileName: v.FileName,
		MediaType: v.MediaType, Size: v.Size, SHA256: v.SHA256, Version: v.Version, Body: v.Body,
		CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt, DeletedAt: v.DeletedAt,
	}
	if v.Step != "" {
		out.Step = v.TaskPath() + "/" + v.Step
	}
	return out
}

func toArtifacts(vs []domain.ArtifactView) []types.Artifact {
	out := []types.Artifact{}
	for _, v := range vs {
		a := toArtifact(v)
		a.Body = nil // lists stay compact: a note can be long
		out = append(out, a)
	}
	return out
}

func (s *server) artifact(v domain.ArtifactView, err error) (*body[types.Artifact], error) {
	if err != nil {
		return nil, s.fail(err)
	}
	return out(toArtifact(v)), nil
}

type artifactPath struct {
	ID int64 `path:"id" doc:"The artifact's id."`
}

func artifactOp(id, method, path, summary string) huma.Operation {
	return huma.Operation{OperationID: id, Method: method, Path: Prefix + "/artifacts/{id}" + path, Summary: summary, Tags: []string{"artifacts"}}
}

// maxFormField caps a text field of an upload form (a title, a step slug),
// which is read into memory, unlike the file.
const maxFormField = 64 << 10

// uploadInput is an upload: Huma leaves the body unread (there is no Body
// field), and Resolve hands it to the handler, which streams the file part
// to the blob store instead of holding it in memory or a temporary form.
type uploadInput struct {
	Board string `path:"board" doc:"The board's slug."`
	Task  string `path:"task" doc:"The task's slug."`
	body  io.Reader
	ctype string
}

func (u *uploadInput) Resolve(ctx huma.Context) []error {
	u.body, u.ctype = ctx.BodyReader(), ctx.Header("Content-Type")
	return nil
}

func (s *server) upload(ctx context.Context, in *uploadInput) (*body[types.Artifact], error) {
	mt, params, err := mime.ParseMediaType(in.ctype)
	if err != nil || mt != "multipart/form-data" || params["boundary"] == "" {
		return nil, s.fail(domain.Errorf(domain.CodeInvalid, "send the file as multipart/form-data, with a part named file"))
	}
	mr := multipart.NewReader(in.body, params["boundary"])
	var title, step string
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, s.fail(domain.Errorf(domain.CodeInvalid, "the form has no part named file"))
		}
		if err != nil {
			return nil, s.fail(domain.Errorf(domain.CodeInvalid, "read the upload form: %v", err))
		}
		switch part.FormName() {
		case "file":
			ref := domain.TaskRef{Board: in.Board, Task: in.Task}
			v, err := s.svc.UploadFile(ctx, actor(ctx), ref, domain.NewFile{
				Step: step, Title: title, FileName: part.FileName(), MediaType: part.Header.Get("Content-Type"), Body: part,
			})
			return s.artifact(v, err)
		case "title", "step":
			b, err := io.ReadAll(io.LimitReader(part, maxFormField+1))
			if err != nil {
				return nil, s.fail(domain.Errorf(domain.CodeInvalid, "read the upload form: %v", err))
			}
			if len(b) > maxFormField {
				return nil, s.fail(domain.Errorf(domain.CodeInvalid, "the form field %s is too long", part.FormName()))
			}
			if part.FormName() == "title" {
				title = string(b)
			} else {
				step = strings.TrimSpace(string(b))
			}
		default:
			return nil, s.fail(domain.Errorf(domain.CodeInvalid, "unknown form field %q: send title and step, then file", part.FormName()))
		}
	}
}

// isInline reports whether a file may be shown in the browser rather than
// downloaded: raster images and PDFs, which cannot run script in the page.
// SVG is an image that can, so it is downloaded like anything else.
func isInline(mediaType string) bool {
	base, _, _ := strings.Cut(mediaType, ";")
	switch strings.ToLower(strings.TrimSpace(base)) {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif", "image/bmp", "image/heic", "image/heif",
		"application/pdf":
		return true
	}
	return false
}

func (s *server) registerArtifacts(a huma.API) {
	huma.Register(a, taskOp("list-artifacts", http.MethodGet, "/artifacts", "List a task's artifacts, or one step's"),
		func(ctx context.Context, in *struct {
			Board string `path:"board"`
			Task  string `path:"task"`
			Step  string `query:"step" doc:"Only the artifacts on this step (its slug)."`
		}) (*body[types.Artifacts], error) {
			vs, err := s.svc.Artifacts(ctx, actor(ctx), domain.TaskRef{Board: in.Board, Task: in.Task}, in.Step)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(types.Artifacts{Artifacts: toArtifacts(vs)}), nil
		})

	huma.Register(a, created(taskOp("create-note", http.MethodPost, "/artifacts/notes", "Add a markdown note to a task or one of its steps")),
		func(ctx context.Context, in *taskInput[types.CreateNote]) (*body[types.Artifact], error) {
			b := in.Body
			return s.artifact(s.svc.AddNote(ctx, actor(ctx), in.ref(), domain.NewNote{Step: b.Step, Title: b.Title, Body: b.Body}))
		})

	huma.Register(a, created(taskOp("create-link", http.MethodPost, "/artifacts/links", "Add a link to a task or one of its steps")),
		func(ctx context.Context, in *taskInput[types.CreateLink]) (*body[types.Artifact], error) {
			b := in.Body
			return s.artifact(s.svc.AddLink(ctx, actor(ctx), in.ref(), domain.NewLink{Step: b.Step, URL: b.URL, Title: b.Title, Note: b.Note}))
		})

	huma.Register(a, created(taskOp("upload-file", http.MethodPost, "/artifacts/files",
		"Upload a file to a task or one of its steps (multipart: title and step, then file)")), s.upload)
	// Described only in the OpenAPI document: given a schema at
	// registration, Huma would read the whole body to validate it, and the
	// file must stream.
	if pi := a.OpenAPI().Paths[taskBase+"/artifacts/files"]; pi != nil && pi.Post != nil {
		pi.Post.RequestBody = &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{
			"multipart/form-data": {Schema: &huma.Schema{
				Type: "object",
				Properties: map[string]*huma.Schema{
					"title": {Type: "string", Description: "The file name when left out."},
					"step":  {Type: "string", Description: "The slug of the step it is on; left out, it is on the task."},
					"file":  {Type: "string", Format: "binary", Description: "The file, last: it is stored as it streams in."},
				},
				Required: []string{"file"},
			}},
		}}
	}

	huma.Register(a, artifactOp("get-artifact", http.MethodGet, "", "Read an artifact, with a note's current text"),
		func(ctx context.Context, in *artifactPath) (*body[types.Artifact], error) {
			return s.artifact(s.svc.Artifact(ctx, actor(ctx), in.ID))
		})

	huma.Register(a, artifactOp("update-note", http.MethodPatch, "", "Save a new version of a note"),
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id"`
			Body types.UpdateNote
		}) (*body[types.Artifact], error) {
			b := in.Body
			return s.artifact(s.svc.EditNote(ctx, actor(ctx), in.ID, domain.NoteEdit{Version: b.Version, Title: b.Title, Body: b.Body}))
		})

	huma.Register(a, artifactOp("delete-artifact", http.MethodDelete, "", "Delete an artifact (a file stays stored)"),
		func(ctx context.Context, in *struct {
			ID     int64  `path:"id"`
			Reason string `query:"reason" doc:"Why, kept in the task's history."`
		}) (*body[types.Artifact], error) {
			return s.artifact(s.svc.DeleteArtifact(ctx, actor(ctx), in.ID, in.Reason))
		})

	huma.Register(a, artifactOp("get-note-version", http.MethodGet, "/versions/{version}", "Read one saved version of a note"),
		func(ctx context.Context, in *struct {
			ID      int64 `path:"id"`
			Version int   `path:"version"`
		}) (*body[types.NoteVersion], error) {
			v, err := s.svc.NoteVersion(ctx, actor(ctx), in.ID, in.Version)
			if err != nil {
				return nil, s.fail(err)
			}
			return out(types.NoteVersion{
				Artifact: v.Artifact.ID, Version: v.Version, Current: v.Version == v.Artifact.Version, Title: v.Artifact.Title,
				Body: v.Body, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt,
			}), nil
		})

	downloadOp := artifactOp("download-file", http.MethodGet, "/content", "Download a file")
	downloadOp.Responses = map[string]*huma.Response{"200": {
		Description: "The file, with its stored media type.",
		Content:     map[string]*huma.MediaType{"application/octet-stream": {}},
	}}
	huma.Register(a, downloadOp, func(ctx context.Context, in *artifactPath) (*huma.StreamResponse, error) {
		v, f, err := s.svc.OpenFile(ctx, actor(ctx), in.ID)
		if err != nil {
			return nil, s.fail(err)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			defer f.Close() //nolint:errcheck
			r, w := humago.Unwrap(hctx)
			disposition := "attachment"
			if isInline(v.MediaType) {
				disposition = "inline"
			}
			h := w.Header()
			h.Set("Content-Type", v.MediaType)
			if cd := mime.FormatMediaType(disposition, map[string]string{"filename": v.FileName}); cd != "" {
				disposition = cd
			}
			h.Set("Content-Disposition", disposition)
			// The stored type is what the uploader said; a browser must not
			// second-guess it into HTML.
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Cache-Control", "private")
			http.ServeContent(w, r, "", v.CreatedAt, f)
		}}, nil
	})
}
