package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "erp_http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "path", "status", "tenant"},
	)

	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "erp_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path", "tenant"},
	)

	dbConnectionsActive = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "erp_db_connections_active",
			Help: "Active database connections per tenant",
		},
		[]string{"tenant", "db_name"},
	)

	fefoAllocationsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "erp_fefo_allocations_total",
			Help: "Total FEFO allocations made",
		},
		[]string{"tenant", "result"},
	)

	mrpRunDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "erp_mrp_run_duration_seconds",
			Help:    "MRP run duration in seconds",
			Buckets: []float64{1, 5, 10, 30, 60, 120, 300},
		},
		[]string{"tenant"},
	)
)

// MetricsMiddleware — собирает метрики для каждого запроса
func MetricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Wrapped ResponseWriter для перехвата status code
		wrapped := &statusWriter{ResponseWriter: w, status: 200}

		next.ServeHTTP(wrapped, r)

		duration := time.Since(start).Seconds()
		tenant := getTenantCodeFromContext(r.Context())
		path := normalizePath(r.URL.Path)

		httpRequestsTotal.WithLabelValues(r.Method, path, strconv.Itoa(wrapped.status), tenant).Inc()
		httpRequestDuration.WithLabelValues(r.Method, path, tenant).Observe(duration)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func normalizePath(path string) string {
	// Заменяем UUID на :id для группировки метрик
	// /api/products/550e8400-e29b-41d4-a716-446655440000 → /api/products/:id
	return path
}