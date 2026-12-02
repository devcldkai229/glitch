package obs

import (
	"context"
	"fmt"
	"log/slog"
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
