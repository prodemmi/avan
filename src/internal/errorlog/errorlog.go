package errorlog

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"time"

	"avan/internal/monitoring"

	"github.com/getsentry/sentry-go"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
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
// the branch that handled it. The error is also reported to Sentry as an
// exception and counted in the avan.errors.handled metric.
func Error(err error) {
	ErrorWith(err, "handled error")
}

// ErrorWith is like Error but accepts a custom message and structured fields.
// Fields are included in the log entry and attached to the Sentry event as
// extras, so they show up both locally and in Sentry.
func ErrorWith(err error, msg string, fields ...zap.Field) {
	if err == nil {
		return
	}

	source, caller := callSites()
	allFields := append([]zap.Field{
		zap.Error(err),
		zap.String("source", source),
		zap.String("caller", caller),
	}, fields...)

	zap.L().Error(msg, allFields...)

	monitoring.Count("avan.errors.handled", map[string]string{
		"source": source,
	})

	if !monitoring.Enabled() {
		return
	}
	sentry.WithScope(func(scope *sentry.Scope) {
		scope.SetTag("source", source)
		scope.SetTag("caller", caller)
		if extras := fieldsToMap(fields); len(extras) > 0 {
			scope.SetContext("fields", extras)
		}
		sentry.CaptureException(err)
	})
}

// Warn logs a warning and adds it as a Sentry breadcrumb so it provides
// context for subsequent error events.
func Warn(msg string, fields ...zap.Field) {
	zap.L().Warn(msg, fields...)
	if !monitoring.Enabled() {
		return
	}
	sentry.AddBreadcrumb(&sentry.Breadcrumb{
		Message:  msg,
		Level:    sentry.LevelWarning,
		Category: "app",
		Data:     fieldsToMap(fields),
	})
}

// callSites returns the file:line of the code that handled the error and of
// its caller. It skips the errorlog frames (callSites, report path) so the
// reported location is the actual err != nil branch.
func callSites() (source string, caller string) {
	// Stack: callSites(0) <- ErrorWith(1) <- [Error(2)] <- handler <- handler's caller.
	// When Error delegates to ErrorWith, frame 2 is this package and the real
	// call site is one frame deeper.
	_, file, line, _ := runtime.Caller(2)
	callerSkip := 3
	if isErrorlogFrame(file) {
		_, file, line, _ = runtime.Caller(3)
		callerSkip = 4
	}
	_, callerFile, callerLine, _ := runtime.Caller(callerSkip)
	return fmt.Sprintf("%s:%d", filepath.Base(file), line),
		fmt.Sprintf("%s:%d", filepath.Base(callerFile), callerLine)
}

func isErrorlogFrame(file string) bool {
	return filepath.Base(filepath.Dir(file)) == "errorlog"
}

// fieldsToMap converts zap fields into a plain map so they can be attached
// to Sentry events as contexts/extras.
func fieldsToMap(fields []zap.Field) map[string]interface{} {
	if len(fields) == 0 {
		return nil
	}
	out := make(map[string]interface{}, len(fields))
	for _, f := range fields {
		if f.Type == zapcore.SkipType || f.Key == "" {
			continue
		}
		out[f.Key] = fieldValue(f)
	}
	return out
}

func fieldValue(f zap.Field) interface{} {
	switch f.Type {
	case zapcore.StringType:
		return f.String
	case zapcore.Int64Type, zapcore.Int32Type, zapcore.Int16Type, zapcore.Int8Type:
		return f.Integer
	case zapcore.Uint64Type, zapcore.Uint32Type, zapcore.Uint16Type, zapcore.Uint8Type:
		return f.Integer
	case zapcore.Float64Type:
		return math.Float64frombits(uint64(f.Integer))
	case zapcore.Float32Type:
		return float64(math.Float32frombits(uint32(f.Integer)))
	case zapcore.BoolType:
		return f.Integer == 1
	case zapcore.DurationType:
		return time.Duration(f.Integer).String()
	case zapcore.TimeType:
		return f.Interface
	case zapcore.ErrorType:
		if err, ok := f.Interface.(error); ok {
			return err.Error()
		}
		return fmt.Sprint(f.Interface)
	case zapcore.StringerType:
		return fmt.Sprint(f.Interface)
	case zapcore.ReflectType, zapcore.InlineMarshalerType, zapcore.BinaryType:
		return fmt.Sprint(f.Interface)
	default:
		if f.Interface != nil {
			return f.Interface
		}
		return f.String
	}
}
