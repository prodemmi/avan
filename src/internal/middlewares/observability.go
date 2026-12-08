package middlewares

import (
	"avan/internal/monitoring"
	"strconv"
	"time"

	sentrygin "github.com/getsentry/sentry-go/gin"
	"github.com/gin-gonic/gin"
)

// SentryMiddleware attaches a Sentry hub to each request so errors, panics
// and traces are correlated with the request. It must run inside gin's
// Recovery middleware (which gin.Default installs first); with Repanic set it
// reports the panic and re-raises it so Recovery can still return a 500.
func SentryMiddleware() gin.HandlerFunc {
	return sentrygin.New(sentrygin.Options{
		Repanic: true,
	})
}

// MetricsMiddleware records HTTP request metrics: a counter per request, a
// duration distribution, and a counter for 5xx responses. Attributes use the
// matched route pattern rather than the raw path to keep cardinality low.
func MetricsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		defer func() {
			if !monitoring.Enabled() {
				return
			}
			route := c.FullPath()
			if route == "" {
				route = "unmatched"
			}
			attrs := map[string]string{
				"method": c.Request.Method,
				"route":  route,
				"status": strconv.Itoa(c.Writer.Status()),
			}
			monitoring.Count("avan.http.requests", attrs)
			monitoring.Distribution("avan.http.request.duration_seconds",
				time.Since(start).Seconds(), attrs)
			if c.Writer.Status() >= 500 {
				monitoring.Count("avan.http.server_errors", attrs)
			}
		}()
		c.Next()
	}
}
