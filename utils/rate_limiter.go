package utils

import (
	"net/http"
	"sync"

	"golang.org/x/time/rate"
)

var (
	_rateLimiter *rate.Limiter
	_once        sync.Once
)

func getRateLimiter() *rate.Limiter {
	_once.Do(func() {
		_rateLimiter = rate.NewLimiter(rate.Limit(1000), 5000)
	})

	return _rateLimiter
}

// RateLimitMiddleware — это middleware для ограничения количества запросов.
func RateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !getRateLimiter().Allow() {
			http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
