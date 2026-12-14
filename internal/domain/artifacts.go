package domain

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/url"
	"strings"
	"time"

	"github.com/boivie/koll/internal/blob"
	"github.com/boivie/koll/internal/store"
)

// Artifact kinds.
const (
	ArtifactNote = "note"
	ArtifactLink = "link"
	ArtifactFile = "file"
)

// Artifact limits. A note is a working document (a research log, a phone
// script), so it gets far more room than a description.
const (
	maxNoteLen     = 1_000_000
	maxURLLen      = 4000
	maxFileNameLen = 255
	// DefaultMaxUpload is the upload size limit when the server is not
	// given one: room for phone photos and scanned PDFs.
	DefaultMaxUpload = 100 << 20
)

// UseBlobs gives the service its blob store and the largest file an upload
// may be, in bytes. Without a store, uploads and downloads fail.
func (s *Service) UseBlobs(b *blob.Store, maxUpload int64) {
	s.blobs, s.maxUpload = b, maxUpload
}

// SweepBlobs empties the blob store's staging area and deletes the objects
// no blobs row registers: what a crash or a refused upload left behind. It
// must run before the server accepts requests, since an upload's object is
// unregistered until its command commits.
func (s *Service) SweepBlobs(ctx context.Context) (blob.SweepResult, error) {
	if s.blobs == nil {
		return blob.SweepResult{}, errors.New("sweep: no blob store")
	}
	return s.blobs.Sweep(func(hash string) (bool, error) { return s.store.BlobRegistered(ctx, hash) })
}

// ArtifactView is an artifact with its task and step named by slug and its
// author by handle.
type ArtifactView struct {
	ID        int64
	Board     string
	Task      string // the task's slug
	Step      string // the step's slug, or "" for the task as a whole
	Kind      string
	Title     string
	URL       string // a link's
	Note      string // a link's note
	FileName  string
	MediaType string
	Size      int64
	SHA256    string
	Version   int     // a note's current version; 1 for the others
	Body      *string // a note's current text, where it is asked for
	CreatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

// TaskPath is board/task.
func (v ArtifactView) TaskPath() string { return v.Board + "/" + v.Task }

// NoteVersionView is one saved version of a note.
type NoteVersionView struct {
	Artifact  ArtifactView
	Version   int
	Body      string
	CreatedBy string
	CreatedAt time.Time
}

// NewNote is what AddNote needs.
type NewNote struct {
	Step  string // the slug of the step it is on; "" for the task as a whole
	Title string
	Body  string
}

// NewLink is what AddLink needs.
type NewLink struct {
	Step  string
	URL   string
	Title string // the URL when empty
	Note  string
}

// NewFile is what UploadFile needs.
type NewFile struct {
	Step      string
	Title     string // the file name when empty
	FileName  string
	MediaType string // application/octet-stream when empty or malformed
	Body      io.Reader
}

// NoteEdit changes a note. nil leaves a part as it is.
type NoteEdit struct {
	Version int // the version last read; needed when something changes
	Title   *string
	Body    *string
}

// AddNote adds a markdown note to a task or one of its steps, as its
// version 1. Any member may.
func (s *Service) AddNote(ctx context.Context, actor Actor, ref TaskRef, n NewNote) (ArtifactView, error) {
	var out ArtifactView
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		st, err := c.artifactStep(pc, n.Step)
		if err != nil {
			return err
		}
		title, err := cleanTitle("a note's title", n.Title)
		if err != nil {
			return err
		}
		if err := checkText("the note", n.Body, maxNoteLen); err != nil {
			return err
		}
		a := store.Artifact{TaskID: pc.task.ID, StepID: st.ID, Kind: ArtifactNote, Title: title, Version: 1}
		if a, err = c.insertArtifact(pc, st, a, map[string]any{"version": 1}); err != nil {
			return err
		}
		if err := c.tx.InsertNoteVersion(c.ctx, store.NoteVersion{ArtifactID: a.ID, Version: 1, Body: n.Body, CreatedBy: pc.me.ID, CreatedAt: c.now}); err != nil {
			return err
		}
		out = artifactView(pc.taskCtx, st.Slug, a, pc.me.Handle)
		out.Body = &n.Body
		return nil
	})
	return out, err
}

// AddLink adds a link (an http or https URL) to a task or one of its steps.
// Any member may.
func (s *Service) AddLink(ctx context.Context, actor Actor, ref TaskRef, l NewLink) (ArtifactView, error) {
	var out ArtifactView
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		st, err := c.artifactStep(pc, l.Step)
		if err != nil {
			return err
		}
		link, err := cleanURL(l.URL)
		if err != nil {
			return err
		}
		title := strings.TrimSpace(l.Title)
		if title == "" {
			title = link
		} else if title, err = cleanTitle("a link's title", title); err != nil {
			return err
		}
		note := strings.TrimSpace(l.Note)
		if err := checkText("a link's note", note, maxTextLen); err != nil {
			return err
		}
		a := store.Artifact{TaskID: pc.task.ID, StepID: st.ID, Kind: ArtifactLink, Title: title, URL: link, Note: note, Version: 1}
		if a, err = c.insertArtifact(pc, st, a, map[string]any{"url": link}); err != nil {
			return err
		}
		out = artifactView(pc.taskCtx, st.Slug, a, pc.me.Handle)
		return nil
	})
	return out, err
}

// cleanURL accepts an absolute http or https URL: a link is opened in a
// browser, where any other scheme (javascript:, file:) is a hazard.
func cleanURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if s == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", Errorf(CodeInvalid, "link %q: give an absolute http or https URL, such as https://example.com/quote", s)
	}
	if len(s) > maxURLLen {
		return "", Errorf(CodeInvalid, "a link's URL is longer than %d characters", maxURLLen)
	}
	return s, nil
}

// errTooLarge is what the upload's reader answers once it passes the limit.
var errTooLarge = errors.New("upload too large")

type limitReader struct {
	r    io.Reader
	left int64
}

func (l *limitReader) Read(p []byte) (int, error) {
	if l.left < 0 {
		return 0, errTooLarge
	}
	if int64(len(p)) > l.left+1 {
		p = p[:l.left+1]
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	if l.left < 0 {
		return n, errTooLarge
	}
	return n, err
}

// UploadFile stores a file and attaches it to a task or one of its steps.
// The file is written to the blob store first and registered in the same
// transaction as its artifact, so an artifact never exists without its
// file; a refusal after the file is stored leaves an unregistered object,
// which the next startup sweep removes. Any member may.
func (s *Service) UploadFile(ctx context.Context, actor Actor, ref TaskRef, f NewFile) (ArtifactView, error) {
	if s.blobs == nil {
		return ArtifactView{}, errors.New("upload: no blob store")
	}
	name, title, err := fileNames(f.FileName, f.Title)
	if err != nil {
		return ArtifactView{}, err
	}
	mediaType := cleanMediaType(f.MediaType)
	// Refuse a reference to nothing before storing anything.
	p, err := s.readPlan(ctx, actor, ref)
	if err != nil {
		return ArtifactView{}, err
	}
	if f.Step != "" && !p.hasStep(f.Step) {
		return ArtifactView{}, Errorf(CodeNotFound, "task %s/%s has no step %q", ref.Board, ref.Task, f.Step)
	}
	obj, err := s.blobs.Put(&limitReader{r: f.Body, left: s.maxUpload})
	if errors.Is(err, errTooLarge) {
		return ArtifactView{}, Errorf(CodeInvalid, "the file is larger than this server's upload limit of %s", byteSize(s.maxUpload))
	}
	if err != nil {
		return ArtifactView{}, err
	}
	var out ArtifactView
	_, err = s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		st, err := c.artifactStep(pc, f.Step)
		if err != nil {
			return err
		}
		if err := c.tx.RegisterBlob(c.ctx, obj.SHA256, obj.Size, c.now); err != nil {
			return err
		}
		a := store.Artifact{TaskID: pc.task.ID, StepID: st.ID, Kind: ArtifactFile, Title: title, BlobSHA256: obj.SHA256,
			FileName: name, MediaType: mediaType, Size: obj.Size, Version: 1}
		if a, err = c.insertArtifact(pc, st, a, map[string]any{"file_name": name, "media_type": mediaType, "size": obj.Size}); err != nil {
			return err
		}
		out = artifactView(pc.taskCtx, st.Slug, a, pc.me.Handle)
		return nil
	})
	return out, err
}

func (p plan) hasStep(slug string) bool {
	for _, st := range p.steps {
		if st.Step.Slug == slug {
			return true
		}
	}
	return false
}

// fileNames cleans an uploaded file's name to its last path element, and
// picks the title: the one given, else the name.
func fileNames(fileName, title string) (string, string, error) {
	name := strings.TrimSpace(fileName)
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '"' {
			return -1
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." {
		name = "file"
	}
	if err := checkText("the file name", name, maxFileNameLen); err != nil {
		return "", "", err
	}
	if strings.TrimSpace(title) == "" {
		title = name
	}
	title, err := cleanTitle("a file's title", title)
	return name, title, err
}

// cleanMediaType is the media type a file is stored and served with: what
// the uploader said, normalised, or application/octet-stream when it said
// nothing usable.
func cleanMediaType(s string) string {
	mt, params, err := mime.ParseMediaType(strings.TrimSpace(s))
	if err != nil || !strings.Contains(mt, "/") {
		return "application/octet-stream"
	}
	return mime.FormatMediaType(mt, params)
}

// byteSize writes a size in the largest binary unit that keeps it whole.
func byteSize(n int64) string {
	for _, u := range []struct {
		div  int64
		name string
	}{{1 << 30, "GiB"}, {1 << 20, "MiB"}, {1 << 10, "KiB"}} {
		if n >= u.div && n%u.div == 0 {
			return fmt.Sprintf("%d %s", n/u.div, u.name)
		}
	}
	return fmt.Sprintf("%d bytes", n)
}

// artifactStep is the step an artifact goes on: none for "", else the
// task's step with that slug.
func (c *cmd) artifactStep(pc *planCtx, slug string) (store.Step, error) {
	if slug == "" {
		return store.Step{}, nil
	}
	return c.step(pc, slug)
}

// insertArtifact writes a new artifact and its artifact.added entry, whose
// data carries what is particular to the kind (extra).
func (c *cmd) insertArtifact(pc *planCtx, st store.Step, a store.Artifact, extra map[string]any) (store.Artifact, error) {
	a.CreatedBy, a.CreatedAt, a.UpdatedAt = pc.me.ID, c.now, c.now
	id, err := c.tx.InsertArtifact(c.ctx, a)
	if err != nil {
		return a, err
	}
	a.ID = id
	data := artifactData(pc.taskCtx, st.Slug, a)
	for k, v := range extra {
		data[k] = v
	}
	c.recordTask(pc.taskCtx, st.ID, "artifact.added", "", data)
	return a, c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
}

// artifactData is what every artifact entry carries.
func artifactData(tc *taskCtx, stepSlug string, a store.Artifact) map[string]any {
	data := map[string]any{"artifact_id": a.ID, "artifact_kind": a.Kind, "title": a.Title}
	if stepSlug != "" {
		data["step"] = tc.itemPath(stepSlug)
	}
	return data
}

func artifactView(tc *taskCtx, stepSlug string, a store.Artifact, createdBy string) ArtifactView {
	return ArtifactView{
		ID: a.ID, Board: tc.board.Slug, Task: tc.task.Slug, Step: stepSlug, Kind: a.Kind, Title: a.Title, URL: a.URL,
		Note: a.Note, FileName: a.FileName, MediaType: a.MediaType, Size: a.Size, SHA256: a.BlobSHA256, Version: a.Version,
		CreatedBy: createdBy, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt, DeletedAt: a.DeletedAt,
	}
}

// openArtifact loads an artifact that is not deleted, on a task on one of
// the caller's boards, and opens its task for the command.
func (c *cmd) openArtifact(id int64) (*planCtx, store.Artifact, store.Step, error) {
	me, err := c.caller()
	if err != nil {
		return nil, store.Artifact{}, store.Step{}, err
	}
	a, b, t, err := visibleArtifact(c.ctx, c.tx.Reader, me.ID, id)
	if err != nil {
		return nil, store.Artifact{}, store.Step{}, err
	}
	pc, err := c.openPlan(b.Slug, t.Slug)
	if err != nil {
		return nil, store.Artifact{}, store.Step{}, err
	}
	return pc, a, pc.stepByID(a.StepID), nil
}

// visibleArtifact reads an artifact for a member: one that is deleted, or on
// a board they are not on, is not_found like one that never existed.
func visibleArtifact(ctx context.Context, r store.Reader, memberID, id int64) (store.Artifact, store.Board, store.Task, error) {
	missing := Errorf(CodeNotFound, "no artifact %d on your boards", id)
	a, err := r.ArtifactByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return a, store.Board{}, store.Task{}, missing
	}
	if err != nil {
		return a, store.Board{}, store.Task{}, err
	}
	t, err := r.TaskByID(ctx, a.TaskID)
	if err != nil {
		return a, store.Board{}, store.Task{}, err
	}
	b, err := r.BoardByID(ctx, t.BoardID)
	if err != nil {
		return a, store.Board{}, store.Task{}, err
	}
	on, err := r.IsBoardMember(ctx, b.ID, memberID)
	if err != nil {
		return a, store.Board{}, store.Task{}, err
	}
	if !on {
		return a, store.Board{}, store.Task{}, missing
	}
	if a.DeletedAt != nil {
		return a, store.Board{}, store.Task{}, Errorf(CodeNotFound, "artifact %d was deleted", id)
	}
	return a, b, t, nil
}

// EditNote saves a new version of a note: its text, its title or both.
// Every version stays readable. It needs the version last read, so two
// writers never silently overwrite each other; an edit that changes
// nothing writes nothing. Any member may.
func (s *Service) EditNote(ctx context.Context, actor Actor, id int64, e NoteEdit) (ArtifactView, error) {
	var out ArtifactView
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, a, st, err := c.openArtifact(id)
		if err != nil {
			return err
		}
		if a.Kind != ArtifactNote {
			return Errorf(CodeInvalid, "artifact %d is a %s: only notes can be edited (delete it and add a new one)", id, a.Kind)
		}
		cur, err := c.tx.NoteVersion(c.ctx, a.ID, a.Version)
		if err != nil {
			return err
		}
		title, body := a.Title, cur.Body
		var changed []string
		if e.Title != nil {
			t, err := cleanTitle("a note's title", *e.Title)
			if err != nil {
				return err
			}
			if t != title {
				title = t
				changed = append(changed, "title")
			}
		}
		if e.Body != nil {
			if err := checkText("the note", *e.Body, maxNoteLen); err != nil {
				return err
			}
			if *e.Body != body {
				body = *e.Body
				changed = append(changed, "body")
			}
		}
		createdBy, err := c.handleOf(a.CreatedBy)
		if err != nil {
			return err
		}
		if len(changed) == 0 {
			out = artifactView(pc.taskCtx, st.Slug, a, createdBy)
			out.Body = &body
			return nil
		}
		if err := checkVersion(fmt.Sprintf("note %d", id), a.Version, e.Version); err != nil {
			return err
		}
		before := a.Title
		a.Title, a.Version, a.UpdatedAt = title, a.Version+1, c.now
		if err := c.tx.UpdateArtifact(c.ctx, a); err != nil {
			return err
		}
		if err := c.tx.InsertNoteVersion(c.ctx, store.NoteVersion{ArtifactID: a.ID, Version: a.Version, Body: body, CreatedBy: pc.me.ID, CreatedAt: c.now}); err != nil {
			return err
		}
		data := artifactData(pc.taskCtx, st.Slug, a)
		data["changed"] = changed
		data["version"] = a.Version
		if before != title {
			data["title_before"] = before
		}
		c.recordTask(pc.taskCtx, st.ID, "artifact.edited", "", data)
		out = artifactView(pc.taskCtx, st.Slug, a, createdBy)
		out.Body = &body
		return c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
	})
	return out, err
}

// DeleteArtifact deletes an artifact softly: it leaves every list and
// lookup, but its row, a note's versions and a file's object stay. Any
// member may; the reason is kept in history.
func (s *Service) DeleteArtifact(ctx context.Context, actor Actor, id int64, reason string) (ArtifactView, error) {
	var out ArtifactView
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, a, st, err := c.openArtifact(id)
		if err != nil {
			return err
		}
		if err := checkText("reason", reason, maxStateReasonLen); err != nil {
			return err
		}
		if err := c.tx.DeleteArtifact(c.ctx, a.ID, c.now); err != nil {
			return err
		}
		a.DeletedAt, a.UpdatedAt = &c.now, c.now
		c.recordTask(pc.taskCtx, st.ID, "artifact.deleted", reason, artifactData(pc.taskCtx, st.Slug, a))
		createdBy, err := c.handleOf(a.CreatedBy)
		if err != nil {
			return err
		}
		out = artifactView(pc.taskCtx, st.Slug, a, createdBy)
		return c.tx.TouchTask(c.ctx, pc.task.ID, c.now)
	})
	return out, err
}

// readArtifact reads an artifact for the caller, with a note's current
// text.
func (s *Service) readArtifact(ctx context.Context, actor Actor, id int64) (ArtifactView, error) {
	me, ok := actor.MemberID()
	if !ok {
		return ArtifactView{}, Errorf(CodeNotFound, "no artifact %d on your boards", id)
	}
	r := s.store.Reader
	a, b, t, err := visibleArtifact(ctx, r, me, id)
	if err != nil {
		return ArtifactView{}, err
	}
	tc := &taskCtx{board: b, task: t}
	stepSlug := ""
	if a.StepID != 0 {
		st, err := r.StepByID(ctx, a.StepID)
		if err != nil {
			return ArtifactView{}, err
		}
		stepSlug = st.Slug
	}
	by, err := r.MemberByID(ctx, a.CreatedBy)
	if err != nil {
		return ArtifactView{}, err
	}
	v := artifactView(tc, stepSlug, a, by.Handle)
	if a.Kind == ArtifactNote {
		nv, err := r.NoteVersion(ctx, a.ID, a.Version)
		if err != nil {
			return ArtifactView{}, err
		}
		v.Body = &nv.Body
	}
	return v, nil
}

// Artifact reads one artifact, with a note's current text.
func (s *Service) Artifact(ctx context.Context, actor Actor, id int64) (ArtifactView, error) {
	return s.readArtifact(ctx, actor, id)
}

// NoteVersion reads one saved version of a note.
func (s *Service) NoteVersion(ctx context.Context, actor Actor, id int64, version int) (NoteVersionView, error) {
	v, err := s.readArtifact(ctx, actor, id)
	if err != nil {
		return NoteVersionView{}, err
	}
	if v.Kind != ArtifactNote {
		return NoteVersionView{}, Errorf(CodeInvalid, "artifact %d is a %s: only notes have versions", id, v.Kind)
	}
	nv, err := s.store.NoteVersion(ctx, id, version)
	if errors.Is(err, store.ErrNotFound) {
		return NoteVersionView{}, Errorf(CodeNotFound, "note %d has versions 1 to %d, not %d", id, v.Version, version)
	}
	if err != nil {
		return NoteVersionView{}, err
	}
	by, err := s.store.MemberByID(ctx, nv.CreatedBy)
	if err != nil {
		return NoteVersionView{}, err
	}
	return NoteVersionView{Artifact: v, Version: nv.Version, Body: nv.Body, CreatedBy: by.Handle, CreatedAt: nv.CreatedAt}, nil
}

// OpenFile opens an uploaded file's content for reading. The caller closes
// it.
func (s *Service) OpenFile(ctx context.Context, actor Actor, id int64) (ArtifactView, io.ReadSeekCloser, error) {
	v, err := s.readArtifact(ctx, actor, id)
	if err != nil {
		return ArtifactView{}, nil, err
	}
	if v.Kind != ArtifactFile {
		return ArtifactView{}, nil, Errorf(CodeInvalid, "artifact %d is a %s, not a file", id, v.Kind)
	}
	if s.blobs == nil {
		return ArtifactView{}, nil, errors.New("download: no blob store")
	}
	f, err := s.blobs.Open(v.SHA256)
	if err != nil {
		return ArtifactView{}, nil, fmt.Errorf("open the file of artifact %d: %w", id, err)
	}
	return v, f, nil
}

// Artifacts lists a task's artifacts (on the task and on its steps), or
// with step set only that step's, oldest first.
func (s *Service) Artifacts(ctx context.Context, actor Actor, ref TaskRef, step string) ([]ArtifactView, error) {
	p, err := s.readPlan(ctx, actor, ref)
	if err != nil {
		return nil, err
	}
	if step != "" && !p.hasStep(step) {
		return nil, Errorf(CodeNotFound, "task %s/%s has no step %q", ref.Board, ref.Task, step)
	}
	all, err := p.artifacts(ctx, s.store.Reader)
	if err != nil {
		return nil, err
	}
	out := []ArtifactView{}
	for _, a := range all {
		if step == "" || a.Step == step {
			out = append(out, a)
		}
	}
	return out, nil
}

// artifacts lists the task's artifacts that are not deleted.
func (p plan) artifacts(ctx context.Context, r store.Reader) ([]ArtifactView, error) {
	rows, err := r.Artifacts(ctx, p.task.ID)
	if err != nil {
		return nil, err
	}
	slugOf := map[int64]string{}
	for _, st := range p.steps {
		slugOf[st.Step.ID] = st.Step.Slug
	}
	tc := &taskCtx{board: p.board, task: p.task}
	out := make([]ArtifactView, 0, len(rows))
	for _, a := range rows {
		out = append(out, artifactView(tc, slugOf[a.StepID], a, p.handles[a.CreatedBy]))
	}
	return out, nil
}
