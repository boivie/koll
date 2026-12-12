package api

import (
	"context"
	"net/http"

	"go.uber.org/zap"

	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/live"
)

// LivePath is the server-sent events stream that the web app, koll next --wait
// and other clients (watchers, runners) follow. Its events are documented for
// clients, so their shape is kept.
const LivePath = Prefix + "/live"

// NewBroker makes the live-updates broker and feeds it every commit the
// service makes, the scheduler's included.
func NewBroker(svc *domain.Service, log *zap.Logger) *live.Broker {
	b := live.New(liveSource{svc})
	b.OnError = func(err error) { log.Error("live stream", zap.Error(err)) }
	svc.OnCommit(func(_ context.Context, c domain.Commit) {
		b.Publish(toLive(domain.LiveEntries(c)))
	})
	return b
}

type liveSource struct{ svc *domain.Service }

func (s liveSource) Boards(ctx context.Context, memberID int64) (map[int64]bool, bool, error) {
	return s.svc.LiveBoards(ctx, memberID)
}

func (s liveSource) Replay(ctx context.Context, memberID, after int64, limit int) ([]live.Entry, error) {
	es, err := s.svc.LiveReplay(ctx, memberID, after, limit)
	return toLive(es), err
}

func (s liveSource) LastID(ctx context.Context) (int64, error) { return s.svc.LastHistoryID(ctx) }

func toLive(es []domain.LiveEntry) []live.Entry {
	out := make([]live.Entry, 0, len(es))
	for _, e := range es {
		out = append(out, live.Entry{ID: e.ID, BoardID: e.BoardID, Board: e.Board, Task: e.Task, Step: e.Step, Kind: e.Kind})
	}
	return out
}

// getLive serves the stream to a signed-in member. It is outside Huma, which
// has no use for a response that never ends, and so outside the OpenAPI
// document; the web app opens it with EventSource, other clients with a
// bearer token.
func (s *server) getLive(b *live.Broker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := callerOf(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, domain.CodeUnauthenticated,
				"not signed in: send Authorization: Bearer <token>, or sign in with a link from an admin")
			return
		}
		b.Serve(w, r, c.member.ID)
	}
}
