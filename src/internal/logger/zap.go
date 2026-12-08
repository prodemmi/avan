package logger

import (
	"context"
	"strings"

	"avan/internal/config"
	"avan/internal/monitoring"

	sentryzap "github.com/getsentry/sentry-go/zap"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func NewLogger(cfg config.Config) zap.Logger {
	zapCfg := zap.NewDevelopmentConfig()
	zapCfg.Level = zap.NewAtomicLevelAt(parseLevel(cfg.LogsLevel))
	zapCfg.DisableStacktrace = true
	zapCfg.DisableCaller = true
	zapCfg.OutputPaths = []string{"stdout"}
	zapCfg.ErrorOutputPaths = []string{"stderr"}

	logger, err := zapCfg.Build()
	if err != nil {
		logger = zap.NewNop()
	}

	if monitoring.Enabled() {
		sentryCore := sentryzap.NewSentryCore(context.Background(), sentryzap.Option{
			Level: []zapcore.Level{
				zapcore.WarnLevel,
				zapcore.ErrorLevel,
				zapcore.DPanicLevel,
				zapcore.PanicLevel,
				zapcore.FatalLevel,
			},
			AddCaller: true,
		})
		logger = zap.New(zapcore.NewTee(logger.Core(), sentryCore))
	}

	zap.ReplaceGlobals(logger)

	return *logger
}

func parseLevel(level string) zapcore.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return zapcore.DebugLevel
	case "warn", "warning":
		return zapcore.WarnLevel
	case "error":
		return zapcore.ErrorLevel
	case "dpanic":
		return zapcore.DPanicLevel
	case "panic":
		return zapcore.PanicLevel
	case "fatal":
		return zapcore.FatalLevel
	default:
		return zapcore.InfoLevel
	}
}
