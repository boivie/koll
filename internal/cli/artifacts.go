package cli

import (
	"bufio"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/boivie/koll/internal/api/types"
)

func (a *app) artifactCmd() *cobra.Command {
	return group("artifact", "A task's case file: markdown notes, links and uploaded files",
		a.artifactAddNoteCmd(), a.artifactEditNoteCmd(), a.artifactAddLinkCmd(), a.artifactUploadCmd(),
		a.artifactGetCmd(), a.artifactListCmd(), a.artifactRmCmd())
}

// fmtSize writes a byte count for a person: bytes, KiB or MiB.
func fmtSize(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d bytes", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
}

// artifactLine is an artifact in one line: its id (what the artifact
// commands take), kind, title, where it is, and what is particular to it.
func artifactLine(x types.Artifact) string {
	where := x.Task
	if x.Step != "" {
		where = x.Step
	}
	parts := []string{fmt.Sprintf("#%d %s", x.ID, x.Kind), x.Title, "on " + where}
	switch x.Kind {
	case "note":
		parts = append(parts, fmt.Sprintf("version %d", x.Version))
	case "link":
		parts = append(parts, x.URL)
	case "file":
		if x.FileName != x.Title {
			parts = append(parts, x.FileName)
		}
		parts = append(parts, x.MediaType, fmtSize(x.Size))
	}
	parts = append(parts, "by "+x.CreatedBy)
	return strings.Join(parts, " · ")
}

func printArtifacts(w io.Writer, xs []types.Artifact) {
	if len(xs) == 0 {
		return
	}
	fmt.Fprintln(w, "artifacts:")
	for _, x := range xs {
		fmt.Fprintf(w, "  %s\n", artifactLine(x))
		if x.Note != "" {
			indent(w, x.Note, "    ")
		}
	}
}

// artifactID reads an artifact's id, as list prints it (#12) or bare.
func artifactID(s string) (string, error) {
	id := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if n, err := strconv.ParseInt(id, 10, 64); err != nil || n <= 0 {
		return "", usagef("artifact %q: give its id, a number such as 12 (koll artifact list prints them)", s)
	}
	return id, nil
}

func artifactURL(id string) string { return "/artifacts/" + esc(id) }

// artifactTarget resolves what an artifact goes on: a task, or a step of
// one. It answers the task's API path and the step's slug ("" for the
// task).
func (a *app) artifactTarget(cmd *cobra.Command, c *client, ref string) (string, string, error) {
	kind := "any"
	if strings.Count(strings.Trim(ref, "/"), "/") == 2 {
		kind = "step"
	}
	r, err := a.resolve(cmd, c, ref, kind)
	if err != nil {
		return "", "", err
	}
	switch r.Kind {
	case "task":
		return taskURL(r), "", nil
	case "step":
		return taskURL(r), r.Name, nil
	}
	return "", "", usagef("%s is a %s: put the artifact on its task or on one of its steps", r.Path, r.Kind)
}

// readInput reads a file, or stdin for -.
func (a *app) readInput(file, what string) ([]byte, error) {
	var b []byte
	var err error
	if file == "-" {
		b, err = io.ReadAll(a.env.Stdin)
	} else {
		b, err = os.ReadFile(file)
	}
	if err != nil {
		return nil, fmt.Errorf("read the %s: %w", what, err)
	}
	return b, nil
}

func (a *app) emitArtifact(raw []byte, verb string, x types.Artifact) error {
	return a.emit(raw, func(w io.Writer) { fmt.Fprintf(w, "%s %s\n", verb, artifactLine(x)) })
}

func (a *app) artifactAddNoteCmd() *cobra.Command {
	var file string
	var in types.CreateNote
	cmd := &cobra.Command{
		Use:   "add-note <task-or-step>",
		Short: "Add a markdown note to a task or one of its steps",
		Long: `Add a markdown note to a task, or to one of its steps: a research log, a
script, a checklist. The text comes from -f (- reads stdin). The title is
--title, else the file's name without its extension. Notes keep every
version: change one with artifact edit-note.`,
		Example: `  koll artifact add-note house/paint-the-house/call -f phone-script.md
  koll artifact add-note house/paint-the-house -f - --title "Painters" < painters.md`,
		Args: exactArgs("<task-or-step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return usagef("give the note's text with -f <file> (- reads stdin)")
			}
			if in.Title == "" && file != "-" {
				in.Title = strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
			}
			b, err := a.readInput(file, "note")
			if err != nil {
				return err
			}
			in.Body = string(b)
			c, err := a.client()
			if err != nil {
				return err
			}
			base, step, err := a.artifactTarget(cmd, c, args[0])
			if err != nil {
				return err
			}
			in.Step = step
			var x types.Artifact
			raw, err := c.do(cmd.Context(), http.MethodPost, base+"/artifacts/notes", nil, in, &x)
			if err != nil {
				return err
			}
			return a.emitArtifact(raw, "added", x)
		},
	}
	f := cmd.Flags()
	f.StringVarP(&file, "file", "f", "", "the note's markdown text; - reads stdin")
	f.StringVar(&in.Title, "title", "", "the note's title (default: the file's name)")
	return cmd
}

func (a *app) artifactEditNoteCmd() *cobra.Command {
	var file, title string
	var version int
	cmd := &cobra.Command{
		Use:   "edit-note <id>",
		Short: "Save a new version of a note: its text (-f), its title, or both",
		Long: `Save a new version of a note. -f replaces its whole text (- reads stdin);
--title renames it. --version is the version you last read (artifact list
prints it), so you never overwrite someone else's edit unseen. Every
version stays readable with artifact get --version.`,
		Example: `  koll artifact edit-note 3 --version 2 -f phone-script.md`,
		Args:    exactArgs("<id>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := artifactID(args[0])
			if err != nil {
				return err
			}
			var in types.UpdateNote
			in.Version = version
			if cmd.Flags().Changed("title") {
				in.Title = &title
			}
			if file != "" {
				b, err := a.readInput(file, "note")
				if err != nil {
					return err
				}
				body := string(b)
				in.Body = &body
			}
			if in.Title == nil && in.Body == nil {
				return usagef("say what to change: -f <file> for the text, --title for the title")
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var x types.Artifact
			raw, err := c.do(cmd.Context(), http.MethodPatch, artifactURL(id), nil, in, &x)
			if err != nil {
				return err
			}
			return a.emitArtifact(raw, "saved", x)
		},
	}
	f := cmd.Flags()
	f.StringVarP(&file, "file", "f", "", "the note's new markdown text; - reads stdin")
	f.StringVar(&title, "title", "", "the note's new title")
	f.IntVar(&version, "version", 0, "the note's version you last read")
	return cmd
}

func (a *app) artifactAddLinkCmd() *cobra.Command {
	var in types.CreateLink
	cmd := &cobra.Command{
		Use:     "add-link <task-or-step> <url>",
		Short:   "Add a link (an http or https URL) to a task or one of its steps",
		Example: `  koll artifact add-link house/paint-the-house https://example.com/painters --title "Painters' guild" --note "lists local painters"`,
		Args:    exactArgs("<task-or-step>", "<url>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.URL = args[1]
			c, err := a.client()
			if err != nil {
				return err
			}
			base, step, err := a.artifactTarget(cmd, c, args[0])
			if err != nil {
				return err
			}
			in.Step = step
			var x types.Artifact
			raw, err := c.do(cmd.Context(), http.MethodPost, base+"/artifacts/links", nil, in, &x)
			if err != nil {
				return err
			}
			return a.emitArtifact(raw, "added", x)
		},
	}
	f := cmd.Flags()
	f.StringVar(&in.Title, "title", "", "the link's title (default: the URL)")
	f.StringVar(&in.Note, "note", "", "a note on what the link is")
	return cmd
}

func (a *app) artifactUploadCmd() *cobra.Command {
	var title, mediaType string
	cmd := &cobra.Command{
		Use:   "upload <task-or-step> <file>",
		Short: "Upload a file (a PDF, a photo) to a task or one of its steps",
		Long: `Upload a file to a task, or to one of its steps. Its media type is --type, else
guessed from its name or content. Uploaded files never change; uploading the
same content twice stores it once.`,
		Example: `  koll artifact upload house/paint-the-house/call quote.pdf --title "Quote from Måla AB"`,
		Args:    exactArgs("<task-or-step>", "<file>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := os.Open(args[1])
			if err != nil {
				return fmt.Errorf("read the file: %w", err)
			}
			defer f.Close() //nolint:errcheck
			br := bufio.NewReader(f)
			if mediaType == "" {
				mediaType = mime.TypeByExtension(filepath.Ext(args[1]))
			}
			if mediaType == "" {
				head, _ := br.Peek(512)
				mediaType = http.DetectContentType(head)
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			base, step, err := a.artifactTarget(cmd, c, args[0])
			if err != nil {
				return err
			}
			pr, pw := io.Pipe()
			mw := multipart.NewWriter(pw)
			go func() {
				pw.CloseWithError(writeUpload(mw, title, step, filepath.Base(args[1]), mediaType, br))
			}()
			var x types.Artifact
			raw, err := c.stream(cmd.Context(), http.MethodPost, base+"/artifacts/files", nil, mw.FormDataContentType(), pr, &x)
			_ = pr.Close() // stops the writer if the server answered early
			if err != nil {
				return err
			}
			return a.emitArtifact(raw, "uploaded", x)
		},
	}
	f := cmd.Flags()
	f.StringVar(&title, "title", "", "the file's title (default: its name)")
	f.StringVar(&mediaType, "type", "", "the file's media type, such as application/pdf (default: guessed)")
	return cmd
}

// writeUpload writes the upload form: the fields first, since the server
// stores the file as it reads it.
func writeUpload(mw *multipart.Writer, title, step, name, mediaType string, file io.Reader) error {
	for _, kv := range [][2]string{{"title", title}, {"step", step}} {
		if kv[1] == "" {
			continue
		}
		if err := mw.WriteField(kv[0], kv[1]); err != nil {
			return err
		}
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": name}))
	h.Set("Content-Type", mediaType)
	pw, err := mw.CreatePart(h)
	if err != nil {
		return err
	}
	if _, err := io.Copy(pw, file); err != nil {
		return err
	}
	return mw.Close()
}

func (a *app) artifactGetCmd() *cobra.Command {
	var output string
	var version int
	cmd := &cobra.Command{
		Use:   "get <id>",
		Short: "Print an artifact: a note's text, a link, or a file's content",
		Long: `Print a note's markdown text, a link's URL, or a file's content, to stdout or
to a file with -o. --version reads an earlier version of a note. With --json
it prints what Koll knows about the artifact instead of its content.`,
		Example: `  koll artifact get 3
  koll artifact get 4 -o quote.pdf`,
		Args: exactArgs("<id>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := artifactID(args[0])
			if err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			if version != 0 {
				var v types.NoteVersion
				raw, err := c.do(cmd.Context(), http.MethodGet, artifactURL(id)+"/versions/"+strconv.Itoa(version), nil, nil, &v)
				if err != nil {
					return err
				}
				if a.json {
					return a.emit(raw, nil)
				}
				return a.writeOut(output, fmt.Sprintf("note #%s version %d", id, v.Version), func(w io.Writer) error {
					_, err := io.WriteString(w, v.Body)
					return err
				})
			}
			var x types.Artifact
			raw, err := c.do(cmd.Context(), http.MethodGet, artifactURL(id), nil, nil, &x)
			if err != nil {
				return err
			}
			if a.json {
				return a.emit(raw, nil)
			}
			switch x.Kind {
			case "note":
				body := ""
				if x.Body != nil {
					body = *x.Body
				}
				return a.writeOut(output, fmt.Sprintf("note #%d version %d", x.ID, x.Version), func(w io.Writer) error {
					_, err := io.WriteString(w, body)
					return err
				})
			case "file":
				return a.writeOut(output, fmt.Sprintf("file #%d (%s, %s)", x.ID, x.FileName, fmtSize(x.Size)), func(w io.Writer) error {
					return c.download(cmd.Context(), artifactURL(id)+"/content", w)
				})
			}
			return a.writeOut(output, fmt.Sprintf("link #%d", x.ID), func(w io.Writer) error {
				_, err := fmt.Fprintf(w, "%s\n", x.URL)
				return err
			})
		},
	}
	f := cmd.Flags()
	f.StringVarP(&output, "output", "o", "", "write to this file instead of stdout")
	f.IntVar(&version, "version", 0, "read this version of a note instead of its current one")
	return cmd
}

// writeOut writes content to stdout, or to the file path and then says so.
// A failed write leaves no partial file behind.
func (a *app) writeOut(path, what string, write func(io.Writer) error) error {
	if path == "" || path == "-" {
		return write(a.env.Stdout)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := write(f); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(a.env.Stdout, "wrote %s to %s\n", what, path)
	return nil
}

func (a *app) artifactListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list <task-or-step>",
		Short: "List a task's artifacts (on the task and its steps), or one step's",
		Long: `List a task's artifacts, on the task and its steps, or one step's: one line
each with its id (#3), kind, title, where it is, and a note's version (for
artifact edit-note --version). Read one with koll artifact get <id>.`,
		Example: `  koll artifact list house/paint-the-house`,
		Args:    exactArgs("<task-or-step>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			base, step, err := a.artifactTarget(cmd, c, args[0])
			if err != nil {
				return err
			}
			var q url.Values
			if step != "" {
				q = url.Values{"step": {step}}
			}
			var xs types.Artifacts
			raw, err := c.do(cmd.Context(), http.MethodGet, base+"/artifacts", q, nil, &xs)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				if len(xs.Artifacts) == 0 {
					fmt.Fprintln(w, "no artifacts")
				}
				for _, x := range xs.Artifacts {
					fmt.Fprintln(w, artifactLine(x))
					if x.Note != "" {
						indent(w, x.Note, "  ")
					}
				}
			})
		},
	}
}

func (a *app) artifactRmCmd() *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:     "rm <id>",
		Short:   "Delete an artifact (history keeps the record, and a file stays stored)",
		Example: `  koll artifact rm 3 --reason "wrong guild"`,
		Args:    exactArgs("<id>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := artifactID(args[0])
			if err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var q url.Values
			if reason != "" {
				q = url.Values{"reason": {reason}}
			}
			var x types.Artifact
			raw, err := c.do(cmd.Context(), http.MethodDelete, artifactURL(id), q, nil, &x)
			if err != nil {
				return err
			}
			return a.emitArtifact(raw, "deleted", x)
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "why, kept in the task's history")
	return cmd
}
