package monitoring

import (
	"context"
	"os"
	"strconv"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/getsentry/sentry-go/attribute"
	"go.uber.org/zap"
)

var enabled bool

// Init initializes the Sentry SDK from environment variables. It is a no-op
// when SENTRY_DSN is not set, so local development works without a project.
//
// Recognized environment variables:
//   - SENTRY_DSN: Sentry project DSN (required to enable)
//   - APP_ENV / SENTRY_ENVIRONMENT: environment tag (e.g. production, staging)
//   - SENTRY_TRACES_SAMPLE_RATE: trace sample rate, defaults to 0.1
func Init() {
	dsn := os.Getenv("SENTRY_DSN")
	if dsn == "" {
		zap.L().Info("sentry disabled: SENTRY_DSN is not set")
		return
	}

	environment := os.Getenv("APP_ENV")
	if environment == "" {
		environment = os.Getenv("SENTRY_ENVIRONMENT")
	}

	tracesSampleRate := 0.1
	if v := os.Getenv("SENTRY_TRACES_SAMPLE_RATE"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			tracesSampleRate = f
		} else {
			zap.L().Warn("invalid SENTRY_TRACES_SAMPLE_RATE, using default", zap.String("value", v), zap.Float64("default", tracesSampleRate))
		}
	}

	if err := sentry.Init(sentry.ClientOptions{
		Dsn:              dsn,
		Environment:      environment,
		Release:          os.Getenv("SENTRY_RELEASE"),
		EnableTracing:    true,
		TracesSampleRate: tracesSampleRate,
		AttachStacktrace: true,
	}); err != nil {
		zap.L().Error("failed to initialize sentry", zap.Error(err))
		return
	}

	enabled = true
	zap.L().Info("sentry initialized",
		zap.String("environment", environment),
		zap.Float64("traces_sample_rate", tracesSampleRate),
	)
}

// Enabled reports whether the Sentry SDK was initialized successfully.
func Enabled() bool {
	return enabled
}

// Flush waits up to timeout for pending Sentry events to be delivered.
func Flush(timeout time.Duration) {
	if !enabled {
		return
	}
	sentry.Flush(timeout)
}

// Count records a count metric with the given string attributes.
func Count(name string, attrs map[string]string) {
	if !enabled {
		return
	}
	meter := sentry.NewMeter(context.Background())
	meter.Count(name, 1, sentry.WithAttributes(builders(attrs)...))
}

// Add increments a count metric by the given amount.
func Add(name string, value int64, attrs map[string]string) {
	if !enabled || value == 0 {
		return
	}
	meter := sentry.NewMeter(context.Background())
	meter.Count(name, value, sentry.WithAttributes(builders(attrs)...))
}

// Distribution records a distribution metric (e.g. durations in seconds).
func Distribution(name string, value float64, attrs map[string]string) {
	if !enabled {
		return
	}
	meter := sentry.NewMeter(context.Background())
	meter.Distribution(name, value, sentry.WithAttributes(builders(attrs)...))
}

// Gauge records a gauge metric.
func Gauge(name string, value float64, attrs map[string]string) {
	if !enabled {
		return
	}
	meter := sentry.NewMeter(context.Background())
	meter.Gauge(name, value, sentry.WithAttributes(builders(attrs)...))
}

func builders(attrs map[string]string) []attribute.Builder {
	out := make([]attribute.Builder, 0, len(attrs))
	for k, v := range attrs {
		out = append(out, attribute.String(k, v))
	}
	return out
}
