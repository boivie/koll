package api

import (
	"context"
	"net/http"
	"strconv"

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
		b.EndSessions(c.EndedSessions)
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
		out = append(out, live.Entry{ID: e.ID, BoardID: e.BoardID, Board: e.Board, Task: e.Task, Step: e.Step, Kind: e.Kind,
			Actor: e.Actor, Members: e.Members})
	}
	return out
}

// getLive serves the stream to a signed-in member. It is outside Huma, which
// has no use for a response that never ends, and so outside the OpenAPI
// document; the web app opens it with EventSource, other clients with a
// bearer token. ?mine=true sends only the entries that concern the member,
// so an agent or a watcher is woken for its own turns and waits alone. A
// stream opened in a task session (the Koll-Session header) is sent only
// its task's entries, and ends when the session does; reopening it then is
// refused with session_ended, as every request sent in the session is.
func (s *server) getLive(b *live.Broker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := callerOf(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, domain.CodeUnauthenticated,
				"not signed in: send Authorization: Bearer <token>, or sign in with a link from an admin")
			return
		}
		var keeps []func(live.Entry) bool
		var session int64
		if c.session != nil {
			session = c.session.ID
			task := c.session.Path()
			keeps = append(keeps, func(e live.Entry) bool { return e.Task == task })
		}
		if v := r.URL.Query().Get("mine"); v != "" {
			mine, err := strconv.ParseBool(v)
			if err != nil {
				writeError(w, http.StatusBadRequest, domain.CodeInvalid, "mine must be true or false, not "+strconv.Quote(v))
				return
			}
			if mine {
				handle, kind := c.member.Handle, c.member.Kind
				keeps = append(keeps, func(e live.Entry) bool { return domain.LiveConcerns(e.Kind, e.Members, handle, kind) })
			}
		}
		var keep func(live.Entry) bool
		if len(keeps) > 0 {
			keep = func(e live.Entry) bool {
				for _, k := range keeps {
					if !k(e) {
						return false
					}
				}
				return true
			}
		}
		defer s.svc.StreamOpened(actor(r.Context()))()
		b.Serve(w, r, c.member.ID, session, keep)
	}
}
