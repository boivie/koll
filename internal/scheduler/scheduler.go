// Package scheduler does Koll's work that no request does: one goroutine
// ends waits whose until has passed, reports wait steps past their due and
// prunes what has expired, and another
// hands outbox deliveries to a small pool of workers.
package scheduler

import (
	"context"
	"net/http"
	"time"

	"github.com/jonboulle/clockwork"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/metrics"
	"github.com/boivie/koll/internal/webhook"
)

// PruneEvery is how often expired rows are pruned. Nothing reads them, so
// there is no hurry.
const PruneEvery = time.Hour

// retryAfter is how long the scheduler waits after a failure before trying
// again, so a broken disk does not spin it.
const retryAfter = time.Minute

// Workers is how many deliveries are sent at once. One receiver gets one
// at a time, so this bounds how many slow receivers can be waited on
// together without holding up the rest.
const Workers = 4

// Scheduler is what acts because time passed, or because a commit left
// something to deliver.
type Scheduler struct {
	svc         *domain.Service
	clock       clockwork.Clock
	log         *zap.Logger
	wake        chan struct{}
	deliverWake chan struct{}
	client      *http.Client
}

// New makes a scheduler and registers it to hear of commits that start a
// wait, since such a wait may end before the one it sleeps until, and of
// commits that leave deliveries in the outbox.
func New(svc *domain.Service, clock clockwork.Clock, log *zap.Logger) *Scheduler {
	s := &Scheduler{svc: svc, clock: clock, log: log, wake: make(chan struct{}, 1),
		deliverWake: make(chan struct{}, 1), client: webhook.NewClient()}
	svc.OnCommit(func(_ context.Context, c domain.Commit) {
		if c.Deliveries > 0 {
			s.WakeDelivery()
		}
		for _, e := range c.Entries {
			if wakesOn[e.Kind] {
				s.Wake()
				return
			}
		}
	})
	return s
}

// wakesOn are the history entries after which the earliest until or due
// may be sooner than the one the scheduler sleeps until: a wait or an ask
// started or moved, a due moved, a wait step open again with its due ahead, a task
// active again.
var wakesOn = map[string]bool{
	"step.wait_started": true, "step.looked": true, "step.edited": true, "step.resumed": true,
	"step.answered": true, "step.reopened": true, "task.state_changed": true, "step.asked": true,
}

// WakeDelivery makes the delivery loop look for due deliveries. It never
// blocks.
func (s *Scheduler) WakeDelivery() {
	select {
	case s.deliverWake <- struct{}{}:
	default:
	}
}

// Wake makes the scheduler look again for the earliest until. It never
// blocks.
func (s *Scheduler) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run works until ctx ends, and returns once every delivery in flight has
// stopped. It first ends every wait whose until passed while the server was
// stopped, then sleeps until the earliest until, the next prune or a
// wake-up, whichever comes first. Deliveries left pending while the server
// was stopped go out as soon as it runs.
func (s *Scheduler) Run(ctx context.Context) {
	delivered := make(chan struct{})
	go func() {
		defer close(delivered)
		s.deliverLoop(ctx)
	}()
	defer func() { <-delivered }()
	nextPrune := s.clock.Now()
	for {
		wait := s.expire(ctx)
		if !s.clock.Now().Before(nextPrune) {
			s.prune(ctx)
			nextPrune = s.clock.Now().Add(PruneEvery)
		}
		if d := nextPrune.Sub(s.clock.Now()); d < wait {
			wait = d
		}
		timer := s.clock.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.wake:
		case <-timer.Chan():
		}
		timer.Stop()
	}
}

// expire ends the waits that are due and answers how long to sleep until
// the next one.
func (s *Scheduler) expire(ctx context.Context) time.Duration {
	start := s.clock.Now()
	late, err := s.svc.ExpireDueWaitsLate(ctx)
	for _, l := range late {
		metrics.ObserveWaitExpiry(l)
	}
	if n := len(late); n > 0 {
		s.log.Info("waits expired", zap.Int("count", n), zap.Duration("took", s.clock.Since(start)))
	}
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("expire waits", zap.Error(err))
		}
		return retryAfter
	}
	// After the expiry, so a wait step whose look is its due is open when
	// it is reported.
	if _, err := s.svc.ReportOverdue(ctx); err != nil {
		if ctx.Err() == nil {
			s.log.Error("report waits past their due", zap.Error(err))
		}
		return retryAfter
	}
	next, ok, err := s.svc.NextWaitUntil(ctx)
	switch {
	case err != nil:
		if ctx.Err() == nil {
			s.log.Error("find the next wait to expire", zap.Error(err))
		}
		return retryAfter
	case !ok:
		return PruneEvery
	}
	return max(next.Sub(s.clock.Now()), 0)
}

func (s *Scheduler) prune(ctx context.Context) {
	n, err := s.svc.PruneSignInLinks(ctx)
	switch {
	case err != nil:
		if ctx.Err() == nil {
			s.log.Error("prune expired sign-in links", zap.Error(err))
		}
	case n > 0:
		s.log.Info("pruned expired sign-in links", zap.Int64("count", n))
	}
	n, err = s.svc.PruneDeliveries(ctx)
	switch {
	case err != nil:
		if ctx.Err() == nil {
			s.log.Error("prune old deliveries", zap.Error(err))
		}
	case n > 0:
		s.log.Info("pruned old deliveries", zap.Int64("count", n))
	}
}
