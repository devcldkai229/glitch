// Package pgwatch puts a stopwatch on every SQL call a service makes and
// watches its connection pool.
//
// Each statement is timed from send to the last row read and labelled with
// the repository function that ran it ("CommunityRepo.GetHeaderBatch"), found
// from the call stack, so a new query is measured without extra code:
//
//	db_query_duration_seconds{service,op}   histogram
//	db_slow_queries_total{service,op}       at or above SLOW_QUERY_MS (default 250)
//	db_errors_total{service,op,code}        SQLSTATE, or conn / timeout / canceled
//	db_pool_*{service}                      connections in use, waits for one
//
// A slow statement is also logged ("slow query": op, duration, rows, sql_state).
// So is a failure ("database error": op, code), at most one line per function
// every 5 s: handlers answer 500 without a cause, this line names it.
// SQL text and bind values are never logged: they can hold message bodies.
//
// Environment (all optional): SLOW_QUERY_MS, DB_MAX_CONNS (overrides the
// pool size a service asks for), DB_STATEMENT_TIMEOUT_MS (API pools, default
// 15000, 0 = off).
package pgwatch

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

var (
	queryDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "db_query_duration_seconds", Help: "SQL statement time by repository function, from send to last row.",
		Buckets: []float64{.001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5},
	}, []string{"service", "op"})
	slowQueries = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "db_slow_queries_total", Help: "SQL statements at or above SLOW_QUERY_MS, by repository function.",
	}, []string{"service", "op"})
	dbErrors = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "db_errors_total", Help: "Failed SQL calls by repository function and SQLSTATE (or conn, timeout, canceled).",
	}, []string{"service", "op", "code"})
)

func init() { obs.Registry.MustRegister(queryDuration, slowQueries, dbErrors, pools) }

// Open is pgxpool.NewWithConfig with the stopwatch and pool metrics. For
// workers and relays, whose batch statements may be long.
func Open(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	cfg.ConnConfig.Tracer = newTracer()
	if n, err := strconv.ParseInt(os.Getenv("DB_MAX_CONNS"), 10, 32); err == nil && n > 0 {
		cfg.MaxConns = int32(n)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err == nil {
		pools.add(pool)
	}
	return pool, err
}

// OpenAPI is Open for a process that answers requests: a statement that runs
// past DB_STATEMENT_TIMEOUT_MS is cancelled by the server, so a slow query
// cannot hold every connection of the pool while clients have given up.
func OpenAPI(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	ms := int64(15000)
	if v, err := strconv.ParseInt(os.Getenv("DB_STATEMENT_TIMEOUT_MS"), 10, 64); err == nil && v >= 0 {
		ms = v
	}
	rp := cfg.ConnConfig.RuntimeParams
	if _, set := rp["statement_timeout"]; !set && ms > 0 {
		rp["statement_timeout"] = strconv.FormatInt(ms, 10)
	}
	return Open(ctx, cfg)
}

// New is pgxpool.New with the stopwatch.
func New(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	return Open(ctx, cfg)
}

type tracer struct {
	slow time.Duration
	logs sync.Map // key → *atomic.Int64: when the next slow line may be logged (unix ms)
}

func newTracer() *tracer {
	slow := 250 * time.Millisecond
	if n, err := strconv.Atoi(os.Getenv("SLOW_QUERY_MS")); err == nil && n > 0 {
		slow = time.Duration(n) * time.Millisecond
	}
	return &tracer{slow: slow}
}

type startKey struct{}
type started struct {
	op string
	at time.Time
}

func (t *tracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, startKey{}, started{op: callerOp(), at: time.Now()})
}

func (t *tracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	t.stop(ctx, d.CommandTag.RowsAffected(), d.Err)
}

func (t *tracer) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	return context.WithValue(ctx, startKey{}, started{op: callerOp(), at: time.Now()})
}

func (t *tracer) TraceBatchQuery(context.Context, *pgx.Conn, pgx.TraceBatchQueryData) {}

func (t *tracer) TraceBatchEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceBatchEndData) {
	t.stop(ctx, -1, d.Err)
}

func (t *tracer) stop(ctx context.Context, rows int64, err error) {
	s, ok := ctx.Value(startKey{}).(started)
	if !ok {
		return
	}
	d := time.Since(s.at)
	service := obs.ServiceName()
	obs.Observe(queryDuration.WithLabelValues(service, s.op), ctx, d.Seconds())
	if code := errCode(ctx, err); code != "" {
		t.failed(ctx, s.op, code, err)
	}
	if d < t.slow {
		return
	}
	slowQueries.WithLabelValues(service, s.op).Inc()
	if t.mayLog("slow " + s.op) {
		slog.WarnContext(ctx, "slow query", "op", s.op, "duration_ms", d.Milliseconds(), "rows", rows)
	}
}

func (t *tracer) TraceConnectStart(ctx context.Context, _ pgx.TraceConnectStartData) context.Context {
	return ctx
}

func (t *tracer) TraceConnectEnd(ctx context.Context, d pgx.TraceConnectEndData) {
	if code := errCode(ctx, d.Err); code != "" {
		t.failed(ctx, "connect", code, d.Err)
	}
}

func (t *tracer) failed(ctx context.Context, op, code string, err error) {
	dbErrors.WithLabelValues(obs.ServiceName(), op, code).Inc()
	if code == "canceled" || !t.mayLog("error "+op) {
		return
	}
	attrs := []any{"op", op, "code", code}
	var ne net.Error
	if errors.As(err, &ne) { // a transport error names an address, never row data
		attrs = append(attrs, "cause", ne.Error())
	}
	slog.WarnContext(ctx, "database error", attrs...)
}

// errCode is "" for success and for the outcomes repositories expect as
// answers: no rows, unique and check violations, raised business rules.
func errCode(ctx context.Context, err error) string {
	if err == nil || errors.Is(err, pgx.ErrNoRows) {
		return ""
	}
	var pe *pgconn.PgError
	switch {
	case errors.As(err, &pe):
		if strings.HasPrefix(pe.Code, "23") || strings.HasPrefix(pe.Code, "P0") {
			return ""
		}
		return pe.Code
	case errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "timeout"
	}
	return "conn"
}

// mayLog lets one line per key through every 5 s: a slow database must
// not turn into a flood of log lines (the counter still counts them all).
func (t *tracer) mayLog(key string) bool {
	v, _ := t.logs.LoadOrStore(key, new(atomic.Int64))
	next, now := v.(*atomic.Int64), time.Now().UnixMilli()
	at := next.Load()
	return now >= at && next.CompareAndSwap(at, now+5000)
}

// ops caches the label of a program counter ("" = not repository code), so
// the stack is resolved to names once per call site.
var ops sync.Map // uintptr → string

func callerOp() string {
	var pcs [48]uintptr
	n := runtime.Callers(3, pcs[:])
	for _, pc := range pcs[:n] {
		if v, ok := ops.Load(pc); ok {
			if op := v.(string); op != "" {
				return op
			}
			continue
		}
		op := ""
		frames := runtime.CallersFrames([]uintptr{pc})
		for {
			f, more := frames.Next()
			if op = opName(f.Function); op != "" || !more {
				break
			}
		}
		ops.Store(pc, op)
		if op != "" {
			return op
		}
	}
	return "other"
}

const module = "github.com/devcldkai229/glitch/"

// opName turns a GLITCH function's full name into a short label:
// "…/postgres.(*CommunityRepo).PatchRole.func1" → "CommunityRepo.PatchRole".
func opName(fn string) string {
	if !strings.HasPrefix(fn, module) || strings.Contains(fn, "/obs/pgwatch.") {
		return ""
	}
	name := fn[strings.LastIndexByte(fn, '/')+1:]
	pkg, rest, ok := strings.Cut(name, ".")
	if !ok {
		return name
	}
	if i := strings.Index(rest, "["); i >= 0 { // generic instantiation
		rest = rest[:i]
	}
	if i := strings.Index(rest, ".func"); i > 0 { // closure inside the function
		rest = rest[:i]
	}
	if strings.HasPrefix(rest, "(*") {
		return strings.Replace(rest[2:], ")", "", 1)
	}
	if strings.Contains(rest, ".") {
		return rest
	}
	return pkg + "." + rest
}

// poolCollector exports the state of every pool of the process, summed.
type poolCollector struct {
	mu    sync.Mutex
	pools []*pgxpool.Pool
}

var (
	pools         = &poolCollector{}
	poolMax       = prometheus.NewDesc("db_pool_max_conns", "Size limit of the connection pools.", []string{"service"}, nil)
	poolUsed      = prometheus.NewDesc("db_pool_acquired_conns", "Connections in use.", []string{"service"}, nil)
	poolWaits     = prometheus.NewDesc("db_pool_empty_acquire_total", "Acquires that had to wait for a connection.", []string{"service"}, nil)
	poolWaitTime  = prometheus.NewDesc("db_pool_empty_acquire_wait_seconds_total", "Time spent waiting for a connection.", []string{"service"}, nil)
	poolCancelled = prometheus.NewDesc("db_pool_canceled_acquire_total", "Acquires given up before a connection was free.", []string{"service"}, nil)
)

func (c *poolCollector) add(p *pgxpool.Pool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pools = append(c.pools, p)
}

func (c *poolCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{poolMax, poolUsed, poolWaits, poolWaitTime, poolCancelled} {
		ch <- d
	}
}

func (c *poolCollector) Collect(ch chan<- prometheus.Metric) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var limit, used, waits, waitSec, cancelled float64
	for _, p := range c.pools {
		s := p.Stat()
		limit += float64(s.MaxConns())
		used += float64(s.AcquiredConns())
		waits += float64(s.EmptyAcquireCount())
		waitSec += s.EmptyAcquireWaitTime().Seconds()
		cancelled += float64(s.CanceledAcquireCount())
	}
	svc := obs.ServiceName()
	ch <- prometheus.MustNewConstMetric(poolMax, prometheus.GaugeValue, limit, svc)
	ch <- prometheus.MustNewConstMetric(poolUsed, prometheus.GaugeValue, used, svc)
	ch <- prometheus.MustNewConstMetric(poolWaits, prometheus.CounterValue, waits, svc)
	ch <- prometheus.MustNewConstMetric(poolWaitTime, prometheus.CounterValue, waitSec, svc)
	ch <- prometheus.MustNewConstMetric(poolCancelled, prometheus.CounterValue, cancelled, svc)
}
