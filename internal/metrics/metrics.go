// Package metrics holds Koll's Prometheus metrics, served on their own
// listen address (koll serve --metrics-listen), never on the public one.
//
// Counters and histograms are recorded where things happen (a request, a
// delivery attempt, a wait expiring). The outbox backlog is not stored: it is
// read from the database at scrape time, so it cannot drift from the rows.
package metrics

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	// Requests counts HTTP requests by method, route (the pattern the
	// request matched, never its path, so ids and tokens stay out of the
	// labels) and status code.
	Requests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "koll_http_requests_total",
		Help: "HTTP requests by method, route pattern and status code.",
	}, []string{"method", "route", "code"})

	// RequestDuration measures requests by method and route. A download or
	// a backup streams for as long as it takes, hence the long tail.
	RequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "koll_http_request_duration_seconds",
		Help:    "HTTP request duration by method and route pattern.",
		Buckets: []float64{0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 10, 60},
	}, []string{"method", "route"})

	// Deliveries counts deliveries that reached their receiver, by target
	// ("webhook:<subscription id>" or "ntfy:<member id>").
	Deliveries = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "koll_deliveries_total",
		Help: "Webhook and ntfy deliveries that reached their receiver, by target.",
	}, []string{"target"})

	// DeliveryFailures counts failed delivery attempts by target, those
	// retried and those given up on (final="true").
	DeliveryFailures = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "koll_delivery_failures_total",
		Help: "Failed webhook and ntfy delivery attempts, by target and whether the delivery was given up on.",
	}, []string{"target", "final"})

	// WaitExpiryLateness measures how long after its until the scheduler
	// ended a wait. A server that was down shows its downtime here.
	WaitExpiryLateness = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "koll_wait_expiry_lateness_seconds",
		Help:    "How long after its until the scheduler ended a wait.",
		Buckets: []float64{0.01, 0.1, 0.5, 1, 5, 30, 60, 300, 3600, 86400},
	})
)

// Backlog is the pending deliveries to one kind of target.
type Backlog struct {
	Target    string
	Pending   int
	OldestAge time.Duration
}

// BacklogSource answers the outbox backlog at scrape time.
type BacklogSource func(ctx context.Context) ([]Backlog, error)

// ObserveRequest records one HTTP request.
func ObserveRequest(method, route string, code int, d time.Duration) {
	Requests.WithLabelValues(method, route, strconv.Itoa(code)).Inc()
	RequestDuration.WithLabelValues(method, route).Observe(d.Seconds())
}

// ObserveDelivery records one delivery attempt: err nil if it was
// delivered, and gaveUp when it failed for the last time.
func ObserveDelivery(target string, err error, gaveUp bool) {
	switch {
	case err == nil:
		Deliveries.WithLabelValues(target).Inc()
	case gaveUp:
		DeliveryFailures.WithLabelValues(target, "true").Inc()
	default:
		DeliveryFailures.WithLabelValues(target, "false").Inc()
	}
}

// ObserveWaitExpiry records how late a wait was ended.
func ObserveWaitExpiry(late time.Duration) {
	WaitExpiryLateness.Observe(max(late, 0).Seconds())
}

// Handler serves the metrics in the Prometheus exposition format, with the
// outbox backlog read through backlog at each scrape. Each handler has a
// registry of its own, so several servers in one process (tests) do not
// collide; the counters are the process's.
func Handler(backlog BacklogSource) http.Handler {
	r := prometheus.NewRegistry()
	r.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		Requests, RequestDuration, Deliveries, DeliveryFailures, WaitExpiryLateness,
		&backlogCollector{src: backlog},
	)
	return promhttp.HandlerFor(r, promhttp.HandlerOpts{ErrorHandling: promhttp.ContinueOnError})
}

// scrapeTimeout bounds the database read one scrape may do.
const scrapeTimeout = 5 * time.Second

var (
	pendingDesc = prometheus.NewDesc("koll_outbox_pending",
		"Deliveries waiting in the outbox, by target kind (webhook or ntfy).", []string{"target"}, nil)
	oldestDesc = prometheus.NewDesc("koll_outbox_oldest_pending_age_seconds",
		"How long the oldest pending delivery has waited, by target kind; 0 when none is pending.", []string{"target"}, nil)
	scrapeErrDesc = prometheus.NewDesc("koll_outbox_scrape_error",
		"1 when the outbox backlog could not be read for this scrape.", nil, nil)
)

type backlogCollector struct {
	src BacklogSource
}

func (c *backlogCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- pendingDesc
	ch <- oldestDesc
	ch <- scrapeErrDesc
}

func (c *backlogCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), scrapeTimeout)
	defer cancel()
	bs, err := c.src(ctx)
	if err != nil {
		ch <- prometheus.MustNewConstMetric(scrapeErrDesc, prometheus.GaugeValue, 1)
		return
	}
	ch <- prometheus.MustNewConstMetric(scrapeErrDesc, prometheus.GaugeValue, 0)
	for _, b := range bs {
		ch <- prometheus.MustNewConstMetric(pendingDesc, prometheus.GaugeValue, float64(b.Pending), b.Target)
		ch <- prometheus.MustNewConstMetric(oldestDesc, prometheus.GaugeValue, b.OldestAge.Seconds(), b.Target)
	}
}
