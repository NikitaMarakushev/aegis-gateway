package middleware

import (
	"log/slog"
	"net/http"

	"github.com/NikitaMarakushev/aegis-gateway/internal/ratelimit"
)

func RateLimitMiddleware(limiter *ratelimit.DistributedLimiter, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route := r.URL.Path
			
			if !limiter.Allow(route) {
				logger.Warn("rate limit exceeded", "path", route, "remote_addr", r.RemoteAddr)
				http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}