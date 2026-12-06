package scheduler

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/webhook"
)

// receiver is a webhook endpoint that records what it gets.
type receiver struct {
	srv    *httptest.Server
	mu     sync.Mutex
	got    []received
	status int
	hang   chan struct{} // while open, requests hang
}

type received struct {
	header http.Header
	body   []byte
}

func (f *fixture) receiver() *receiver {
	f.t.Helper()
	rc := &receiver{status: http.StatusNoContent}
	rc.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		rc.mu.Lock()
		hang, status := rc.hang, rc.status
		rc.mu.Unlock()
		if hang != nil {
			select {
			case <-hang:
			case <-r.Context().Done():
				return
			}
		}
		rc.mu.Lock()
		rc.got = append(rc.got, received{header: r.Header.Clone(), body: body})
		rc.mu.Unlock()
		w.WriteHeader(status)
	}))
	// Registered before the scheduler starts, so it closes after the
	// scheduler stops.
	f.t.Cleanup(rc.srv.Close)
	return rc
}

func (rc *receiver) count() int {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return len(rc.got)
}

func (rc *receiver) set(status int) {
	rc.mu.Lock()
	rc.status = status
	rc.mu.Unlock()
}

// subscribe points a webhook at rc and answers its secret.
func (f *fixture) subscribe(rc *receiver) string {
	f.t.Helper()
	u := rc.srv.URL
	_, secret, err := f.svc.CreateWebhook(f.ctx, domain.OperatorActor(), domain.WebhookSpec{URL: &u})
	f.must(err)
	return secret
}

// addStep adds a step, which becomes ready: one event.
func (f *fixture) addStep(title string) {
	f.t.Helper()
	_, err := f.svc.AddStep(f.ctx, f.pm, f.task, domain.NewStep{Title: title, Reason: "r"})
	f.must(err)
}

func (f *fixture) pending() int {
	f.t.Helper()
	rows, err := f.st.OutboxRows(f.ctx)
	f.must(err)
	n := 0
	for _, r := range rows {
		if r.DeliveredAt == nil && r.FailedAt == nil {
			n++
		}
	}
	return n
}

func TestDeliversSigned(t *testing.T) {
	f := newFixture(t)
	rc := f.receiver()
	secret := f.subscribe(rc)
	f.start()
	f.addStep("Build")
	f.eventually("the delivery arrives", func() bool { return rc.count() == 1 })
	f.eventually("the delivery is recorded", func() bool { return f.pending() == 0 })

	got := rc.got[0]
	if !webhook.Verify(secret, got.header.Get(webhook.HeaderTimestamp), got.header.Get(webhook.HeaderSignature), got.body) {
		t.Fatalf("signature does not verify: %v", got.header)
	}
	var body struct {
		DeliveryID int64          `json:"delivery_id"`
		Events     []domain.Event `json:"events"`
	}
	f.must(json.Unmarshal(got.body, &body))
	if body.DeliveryID == 0 || got.header.Get(webhook.HeaderDelivery) == "" || len(body.Events) != 1 ||
		body.Events[0].Type != domain.EventStepReady || body.Events[0].Step.Path != "house/deploy/build" {
		t.Fatalf("body %s", got.body)
	}
	f.sleeping()
	if rc.count() != 1 {
		t.Fatalf("delivered %d times", rc.count())
	}
}

// TestDeliveriesSurviveARestart: deliveries committed while no scheduler
// runs go out when one starts, once.
func TestDeliveriesSurviveARestart(t *testing.T) {
	f := newFixture(t)
	rc := f.receiver()
	f.subscribe(rc)
	f.addStep("Build")
	f.addStep("Test")
	if f.pending() != 2 {
		t.Fatalf("%d pending", f.pending())
	}
	_, stop := f.start()
	f.eventually("both deliveries arrive", func() bool { return rc.count() == 2 && f.pending() == 0 })
	f.sleeping()
	stop()
	_, stop = f.start()
	f.sleeping()
	stop()
	if rc.count() != 2 {
		t.Fatalf("delivered %d", rc.count())
	}
}

// TestHangingReceiverDelaysOnlyItself: a receiver that never answers holds
// up its own deliveries only.
func TestHangingReceiverDelaysOnlyItself(t *testing.T) {
	f := newFixture(t)
	slow, fast := f.receiver(), f.receiver()
	slow.hang = make(chan struct{})
	f.subscribe(slow)
	f.subscribe(fast)
	f.start()
	f.addStep("Build")
	f.eventually("the other receiver hears", func() bool { return fast.count() == 1 })
	f.addStep("Test")
	f.eventually("the other receiver hears again", func() bool { return fast.count() == 2 })
	if slow.count() != 0 {
		t.Fatal("the hanging receiver answered")
	}
	// Once it answers, it gets the rest, one at a time.
	close(slow.hang)
	f.eventually("the hanging receiver catches up", func() bool { return slow.count() == 2 && f.pending() == 0 })
}

// TestRetriesAfterAFailure: a failed delivery is tried again a minute
// later, by the clock.
func TestRetriesAfterAFailure(t *testing.T) {
	f := newFixture(t)
	rc := f.receiver()
	rc.set(http.StatusServiceUnavailable)
	f.subscribe(rc)
	f.start()
	f.addStep("Build")
	f.eventually("the first attempt", func() bool { return rc.count() == 1 })
	f.eventually("the failure is recorded", func() bool {
		rows, err := f.st.OutboxRows(f.ctx)
		return err == nil && rows[0].Attempts == 1
	})
	f.sleeping()
	rc.set(http.StatusOK)
	f.clock.Advance(59 * time.Second)
	f.sleeping()
	if rc.count() != 1 {
		t.Fatal("retried early")
	}
	f.clock.Advance(time.Second)
	f.eventually("the retry is delivered", func() bool { return rc.count() == 2 && f.pending() == 0 })
}

// TestPushes: a push reaches the human's ntfy topic as JSON, with the
// access token, titles and a link, and no task content.
func TestPushes(t *testing.T) {
	f := newFixture(t)
	rc := f.receiver()
	op := domain.OperatorActor()
	_, err := f.svc.CreateMember(f.ctx, op, domain.NewMember{Handle: "victor", Kind: domain.KindHuman})
	f.must(err)
	f.must(f.svc.SetBoardMember(f.ctx, op, "house", "victor", true))
	f.must(f.svc.RecordPublicURL(f.ctx, "https://koll.example.com"))
	_, err = f.svc.SetNtfyTarget(f.ctx, op, "victor", rc.srv.URL+"/koll-victor", "tk_1")
	f.must(err)
	f.start()
	_, err = f.svc.AddStep(f.ctx, f.pm, f.task, domain.NewStep{Title: "Approve", Owner: "victor",
		Description: "a secret description", Reason: "r"})
	f.must(err)
	f.eventually("the push arrives", func() bool { return rc.count() == 1 && f.pending() == 0 })

	got := rc.got[0]
	var body map[string]any
	f.must(json.Unmarshal(got.body, &body))
	if got.header.Get("Authorization") != "Bearer tk_1" || body["topic"] != "koll-victor" || body["title"] != "Deploy" ||
		body["message"] != "Approve is ready for you" || body["click"] != "https://koll.example.com/house/deploy" {
		t.Fatalf("push %v %s", got.header, got.body)
	}
	if strings.Contains(string(got.body), "secret") {
		t.Fatalf("content leaked: %s", got.body)
	}
}
