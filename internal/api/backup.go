package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"go.uber.org/zap"
)

func (s *server) registerBackup(a huma.API) {
	op := adminOp("download-backup", http.MethodGet, "/backup",
		"Download a backup archive: the database and every uploaded file, to unpack into an empty data directory")
	op.Responses = map[string]*huma.Response{"200": {
		Description: "A zip archive, streamed.",
		Content:     map[string]*huma.MediaType{"application/zip": {}},
	}}
	huma.Register(a, op, func(ctx context.Context, _ *struct{}) (*huma.StreamResponse, error) {
		// The snapshot is taken before the response starts, so a refusal
		// or a failed snapshot is still an ordinary error answer.
		archive, err := s.svc.TakeBackup(ctx, actor(ctx))
		if err != nil {
			return nil, s.fail(err)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			defer archive.Close() //nolint:errcheck
			r, w := humago.Unwrap(hctx)
			name := fmt.Sprintf("koll-backup-%s.zip", archive.Manifest().CreatedAt.Format("20060102T150405Z"))
			h := w.Header()
			h.Set("Content-Type", "application/zip")
			h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
			h.Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			// Once the archive has started there is no way to answer an
			// error: the response is cut short, and the truncated zip does
			// not open.
			if err := archive.Write(r.Context(), w); err != nil {
				s.log.Error("write a backup archive", zap.Error(err))
				panic(http.ErrAbortHandler)
			}
		}}, nil
	})
}
