package scheduler

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/metrics"
	"github.com/boivie/koll/internal/ntfy"
	"github.com/boivie/koll/internal/webhook"
)

// deliverLoop hands due deliveries to at most Workers goroutines, never two
// for the same receiver at once, so a receiver that hangs delays only its
// own deliveries. It looks again when a commit leaves deliveries, when a
// worker finishes, and when the next retry falls due. On ctx's end it
// waits for its workers: their requests end with ctx, and a delivery cut
// short stays pending, to go out again after a restart.
func (s *Scheduler) deliverLoop(ctx context.Context) {
	busy := map[string]bool{}
	done := make(chan string)
	running := 0
	defer func() {
		for ; running > 0; running-- {
			<-done
		}
	}()
	for {
		wait := s.dispatch(ctx, busy, &running, done)
		timer := s.clock.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case key := <-done:
			delete(busy, key)
			running--
		case <-s.deliverWake:
		case <-timer.Chan():
		}
		timer.Stop()
	}
}

// dispatch starts workers for the due deliveries it can, and answers how
// long to sleep until the next one that is not yet due.
func (s *Scheduler) dispatch(ctx context.Context, busy map[string]bool, running *int, done chan<- string) time.Duration {
	due, err := s.svc.DueDeliveries(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("find due deliveries", zap.Error(err))
		}
		return retryAfter
	}
	for _, d := range due {
		if *running >= Workers {
			break
		}
		if busy[d.Key] {
			continue
		}
		busy[d.Key] = true
		*running++
		go func() {
			s.deliver(ctx, d)
			done <- d.Key
		}()
	}
	next, ok, err := s.svc.NextDeliveryAt(ctx)
	switch {
	case err != nil:
		if ctx.Err() == nil {
			s.log.Error("find the next delivery", zap.Error(err))
		}
		return retryAfter
	case !ok:
		return PruneEvery
	}
	return max(next.Sub(s.clock.Now()), 0)
}

// deliver makes one attempt and records how it went, with one log line.
func (s *Scheduler) deliver(ctx context.Context, d domain.Delivery) {
	start := s.clock.Now()
	var err error
	switch d.Target {
	case domain.TargetNtfy:
		err = ntfy.Send(ctx, s.client, d.URL, d.Token, ntfy.Message{Title: d.Push.Title, Message: d.Push.Message, Click: d.Push.Click})
	default:
		err = webhook.Send(ctx, s.client, d.URL, d.Secret, d.ID, d.Body, start)
	}
	if ctx.Err() != nil {
		return // shutting down: the delivery stays pending
	}
	fields := []zap.Field{zap.Int64("outbox_id", d.ID), zap.String("target", d.Key),
		zap.Int("attempt", d.Attempts+1), zap.Duration("took", s.clock.Since(start))}
	gaveUp, rerr := s.svc.DeliveryDone(ctx, d.ID, err)
	metrics.ObserveDelivery(d.Key, err, gaveUp)
	switch {
	case rerr != nil:
		s.log.Error("record a delivery attempt", append(fields, zap.Error(rerr))...)
	case err == nil:
		s.log.Info("delivered", fields...)
	case gaveUp:
		s.log.Warn("delivery failed; giving up", append(fields, zap.Error(err))...)
	default:
		s.log.Info("delivery failed; will retry", append(fields, zap.Error(err))...)
	}
}
