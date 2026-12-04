package errorlog

import (
	"fmt"
	"path/filepath"
	"runtime"

	"go.uber.org/zap"
)

func init() {
	cfg := zap.NewDevelopmentConfig()
	cfg.OutputPaths = []string{"stdout"}
	cfg.ErrorOutputPaths = []string{"stderr"}
	cfg.DisableCaller = true
	cfg.DisableStacktrace = true
	if logger, err := cfg.Build(); err == nil {
		zap.ReplaceGlobals(logger)
	}
}

// Error records a handled error with the call site so the log points back to
// the branch that handled it.
func Error(err error) {
	if err == nil {
		return
	}
	_, file, line, _ := runtime.Caller(1)
	_, callerFile, callerLine, _ := runtime.Caller(2)
	zap.L().Error("handled error",
		zap.Error(err),
		zap.String("source", fmt.Sprintf("%s:%d", filepath.Base(file), line)),
		zap.String("caller", fmt.Sprintf("%s:%d", filepath.Base(callerFile), callerLine)),
	)
}
