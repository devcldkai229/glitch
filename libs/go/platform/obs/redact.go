package obs

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
)

// Redaction (GL-ADR-061, logging contract §5): a log line never carries a
// credential, a payment signature, a card number or private content, even
// when a caller logs one by mistake. Two nets:
//
//   - by key: an attribute whose key names a secret is replaced whole;
//   - by value: any string value is scrubbed of JWTs, bearer tokens, Slack
//     webhook URLs, AWS access keys and card-like digit runs.
//
// The handler sits under every logger built by Setup.

// Redacted is the replacement text.
const Redacted = "[REDACTED]"

var secretKeys = []string{
	"authorization", "password", "passwd", "secret", "token", "cookie", "signature", "api_key", "apikey",
	"private_key", "checksum", "cvc", "cvv", "card_number", "pan", "webhook_url", "refresh", "credential",
	"body", "payload", "message_body",
}

// keyIsSecret: exact names and suffixes (_token, _secret, …). "token_use" and
// counters such as "tokens" are allowed: they are not secrets.
func keyIsSecret(k string) bool {
	k = strings.ToLower(k)
	switch k {
	case "token_use", "tokens", "token_count", "prompt_tokens", "completion_tokens", "body_bytes", "payload_bytes":
		return false
	}
	for _, s := range secretKeys {
		if k == s || strings.HasSuffix(k, "_"+s) || strings.HasPrefix(k, s+"_") {
			return true
		}
	}
	return false
}

var secretValues = []*regexp.Regexp{
	regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`),         // JWT
	regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._~+/=-]{16,}`),                               // bearer header
	regexp.MustCompile(`https://hooks\.slack\.com/services/[A-Za-z0-9/_-]+`),                 // Slack webhook
	regexp.MustCompile(`\b(AKIA|ASIA)[A-Z0-9]{16}\b`),                                        // AWS access key id
	regexp.MustCompile(`(?i)(x-glitch-internal-key|x-api-key)\s*[:=]\s*[A-Za-z0-9._~+/=-]+`), // keyed headers
}

// cardLike: 13–19 digits, optionally grouped by spaces or dashes; redacted
// only when the digits pass Luhn (ids and timestamps rarely do).
var cardLike = regexp.MustCompile(`\b(?:\d[ -]?){12,18}\d\b`)

func luhn(d string) bool {
	sum, double := 0, false
	for i := len(d) - 1; i >= 0; i-- {
		n := int(d[i] - '0')
		if double {
			if n *= 2; n > 9 {
				n -= 9
			}
		}
		sum += n
		double = !double
	}
	return sum%10 == 0
}

// RedactString scrubs secret-looking substrings from s.
func RedactString(s string) string {
	for _, re := range secretValues {
		s = re.ReplaceAllString(s, Redacted)
	}
	return cardLike.ReplaceAllStringFunc(s, func(m string) string {
		d := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, m)
		if len(d) >= 13 && len(d) <= 19 && luhn(d) {
			return Redacted
		}
		return m
	})
}

func redactAttr(a slog.Attr) slog.Attr {
	if keyIsSecret(a.Key) {
		return slog.String(a.Key, Redacted)
	}
	switch a.Value.Kind() {
	case slog.KindString:
		if v := a.Value.String(); v != "" {
			if r := RedactString(v); r != v {
				return slog.String(a.Key, r)
			}
		}
	case slog.KindGroup:
		attrs := a.Value.Group()
		out := make([]any, 0, len(attrs))
		for _, g := range attrs {
			out = append(out, redactAttr(g))
		}
		return slog.Group(a.Key, out...)
	case slog.KindAny:
		if err, ok := a.Value.Any().(error); ok && err != nil {
			if r := RedactString(err.Error()); r != err.Error() {
				return slog.String(a.Key, r)
			}
		}
	}
	return a
}

// redactHandler applies redaction to the message and every attribute.
type redactHandler struct{ slog.Handler }

func (h redactHandler) Handle(ctx context.Context, r slog.Record) error {
	out := slog.NewRecord(r.Time, r.Level, RedactString(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		out.AddAttrs(redactAttr(a))
		return true
	})
	return h.Handler.Handle(ctx, out)
}

func (h redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clean := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		clean[i] = redactAttr(a)
	}
	return redactHandler{h.Handler.WithAttrs(clean)}
}

func (h redactHandler) WithGroup(name string) slog.Handler {
	return redactHandler{h.Handler.WithGroup(name)}
}

// NewRedactingHandler wraps h (exported for tests and for services that
// build their own logger).
func NewRedactingHandler(h slog.Handler) slog.Handler { return redactHandler{h} }
