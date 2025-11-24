// Package metrics предоставляет метрики в формате Prometheus для мониторинга приложения.
package metrics

import (
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	// totalRequests - счетчик общего числа HTTP-запросов.
	totalRequests = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests.",
		},
		[]string{"method", "endpoint"},
	)

	// requestDuration - гистограмма для отслеживания времени ответа.
	requestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "http_request_duration_seconds",
			Help: "Duration of HTTP requests.",
		},
		[]string{"method", "endpoint"},
	)
)

var registerMetricsOnce sync.Once

func registerMetrics() {
	registerMetricsOnce.Do(func() {
		prometheus.MustRegister(totalRequests)
		prometheus.MustRegister(requestDuration)
	})
}

// PrometheusMiddleware - middleware для сбора метрик Prometheus.
func PrometheusMiddleware(next http.Handler) http.Handler {
	registerMetrics()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Получаем текущий роут для более точных меток
		route := mux.CurrentRoute(r)
		path, _ := route.GetPathTemplate()

		next.ServeHTTP(w, r)

		duration := time.Since(start).Seconds()
		totalRequests.WithLabelValues(r.Method, path).Inc()

		requestDuration.WithLabelValues(r.Method, path).Observe(duration)
	})
}

// RegisterMetricsEndpoint регистрирует эндпоинт /metrics.
func RegisterMetricsEndpoint(router *mux.Router) {
	router.Handle("/metrics", promhttp.Handler())
}
