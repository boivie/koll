package metrics

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func scrape(t *testing.T, src BacklogSource) string {
	t.Helper()
	rec := httptest.NewRecorder()
	Handler(src).ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	b, _ := io.ReadAll(rec.Body)
	return string(b)
}

func TestHandler_ServesWhatWasObserved(t *testing.T) {
	ObserveRequest("GET", "/api/v1/version", 200, 3*time.Millisecond)
	ObserveDelivery("webhook:1", nil, false)
	ObserveDelivery("webhook:1", errors.New("503"), false)
	ObserveDelivery("ntfy:2", errors.New("503"), true)
	ObserveWaitExpiry(90 * time.Second)

	body := scrape(t, func(context.Context) ([]Backlog, error) {
		return []Backlog{{Target: "ntfy"}, {Target: "webhook", Pending: 3, OldestAge: 42 * time.Second}}, nil
	})
	for _, want := range []string{
		`koll_http_requests_total{code="200",method="GET",route="/api/v1/version"}`,
		`koll_http_request_duration_seconds_count{method="GET",route="/api/v1/version"}`,
		`koll_deliveries_total{target="webhook:1"}`,
		`koll_delivery_failures_total{final="false",target="webhook:1"}`,
		`koll_delivery_failures_total{final="true",target="ntfy:2"}`,
		`koll_wait_expiry_lateness_seconds_bucket{le="300"}`,
		`koll_outbox_pending{target="webhook"} 3`,
		`koll_outbox_pending{target="ntfy"} 0`,
		`koll_outbox_oldest_pending_age_seconds{target="webhook"} 42`,
		`koll_outbox_scrape_error 0`,
		`go_goroutines`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in:\n%s", want, body)
		}
	}
}

func TestHandler_ReportsAnUnreadableBacklog(t *testing.T) {
	body := scrape(t, func(context.Context) ([]Backlog, error) { return nil, errors.New("disk on fire") })
	if !strings.Contains(body, "koll_outbox_scrape_error 1") || strings.Contains(body, "koll_outbox_pending{") {
		t.Errorf("got:\n%s", body)
	}
}
