package obs

import (
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/prometheus/client_golang/prometheus"
)

// DefaultMaxInflight is far above what one process can have in progress when
// healthy (20 database connections at ~2 ms each clear 1000 requests in
// ~100 ms), so reaching it means arrivals outrun the database.
const DefaultMaxInflight = 1000

var (
	httpShed = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_server_shed_total", Help: "Requests refused with 503 because the process was already full (kind: public, internal).",
	}, []string{"service", "kind"})
	httpInflight = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "http_server_inflight_requests", Help: "Requests being served now.",
	}, []string{"service"})
)

func init() { Registry.MustRegister(httpShed, httpInflight) }

// shed refuses work the process cannot finish in useful time. Without it a
// crowd queues on the connection pool until every caller times out, and the
// database keeps working for people who already gave up. With it the served
// requests stay fast and the rest are told at once to come back.
//
// Other services' calls (/internal/) get twice the room, so public traffic is
// refused first and an overload here does not open their breakers. Health
// checks always pass: a busy process is not a dead one.
func shed(service string, next http.Handler) http.Handler {
	limit := int64(DefaultMaxInflight)
	if n, err := strconv.ParseInt(os.Getenv("HTTP_MAX_INFLIGHT"), 10, 64); err == nil && n > 0 {
		limit = n
	}
	var inflight atomic.Int64
	gauge := httpInflight.WithLabelValues(service)
	public, internal := httpShed.WithLabelValues(service, "public"), httpShed.WithLabelValues(service, "internal")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/health/") {
			next.ServeHTTP(w, r)
			return
		}
		n := inflight.Add(1)
		gauge.Inc()
		defer func() { inflight.Add(-1); gauge.Dec() }()
		room, refused := limit, public
		if strings.HasPrefix(r.URL.Path, "/internal/") {
			room, refused = 2*limit, internal
		}
		if n > room {
			refused.Inc()
			w.Header().Set("Retry-After", strconv.FormatInt(1+n%3, 10)) // spread the return
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"error":"overloaded","message":"The service is busy. Try again in a moment."}`)
			return
		}
		next.ServeHTTP(w, r)
	})
}
