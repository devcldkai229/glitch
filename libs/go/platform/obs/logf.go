package obs

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
)

// Logf is the context-aware replacement for log.Printf (logging contract,
// GL-ADR-061). The line goes through the same JSON, redaction and trace
// handlers, and also carries trace_id, span_id, request_id, correlation_id
// and causation_id from ctx, which log.Printf cannot. msg stays the
// formatted text the call always produced; log_template keeps the format,
// so the same event groups in Loki whatever its values. The level is WARN
// when the format talks about a failure ("fail", "error", "err", "panic",
// "refused", "giving up", "dead"), INFO otherwise.
//
// New code should prefer slog.InfoContext(ctx, "pkg: constant msg", "k", v).
func Logf(ctx context.Context, format string, args ...any) {
	if ctx == nil {
		ctx = context.Background()
	}
	lvl := levelOf(format)
	if !slog.Default().Enabled(ctx, lvl) {
		return
	}
	slog.Log(ctx, lvl, fmt.Sprintf(format, args...), "log_template", format)
}

var failureWords = []string{"fail", "error", "err", "panic", "refused", "giving up", "gave up", "dead", "cannot", "can't", "unable"}

func levelOf(format string) slog.Level {
	f := strings.ToLower(format)
	for _, w := range failureWords {
		if strings.Contains(f, w) {
			return slog.LevelWarn
		}
	}
	return slog.LevelInfo
}

// stdlog receives the standard library's log.Print* and log.Fatal*. The
// default slog bridge writes all of them at INFO, so with LOG_LEVEL=warn a
// service that refused to start exited without a word. Fatal lines are
// ERROR; the others get the same level Logf would give them.
type stdlog struct{}

func (stdlog) Write(p []byte) (int, error) {
	msg := strings.TrimSuffix(string(p), "\n")
	lvl := levelOf(msg)
	var pcs [8]uintptr
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs[:])])
	for {
		f, more := frames.Next()
		if strings.HasPrefix(f.Function, "log.Fatal") || strings.HasPrefix(f.Function, "log.(*Logger).Fatal") {
			lvl = slog.LevelError
		}
		if !more {
			break
		}
	}
	slog.Log(context.Background(), lvl, msg)
	return len(p), nil
}
