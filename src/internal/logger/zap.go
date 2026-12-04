package logger

import (
	"go.uber.org/zap"
)

func NewLogger() zap.Logger {
	cfg := zap.NewDevelopmentConfig()
	cfg.DisableStacktrace = true
	cfg.DisableCaller = true
	cfg.OutputPaths = []string{"stdout"}
	cfg.ErrorOutputPaths = []string{"stderr"}

	logger, _ := cfg.Build()
	zap.ReplaceGlobals(logger)

	return *logger
}
