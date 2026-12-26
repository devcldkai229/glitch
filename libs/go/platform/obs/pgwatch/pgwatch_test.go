package pgwatch

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestOpName(t *testing.T) {
	const p = module + "services/community/internal/adapters/outbound/postgres."
	for in, want := range map[string]string{
		p + "(*CommunityRepo).PatchRole":             "CommunityRepo.PatchRole",
		p + "(*CommunityRepo).PatchRole.func1.2":     "CommunityRepo.PatchRole",
		p + "loadRoles":                              "postgres.loadRoles",
		p + "scanAll[...]":                           "postgres.scanAll",
		"github.com/jackc/pgx/v5.(*Conn).Query":      "",
		module + "libs/go/platform/obs/pgwatch.stop": "",
	} {
		if got := opName(in); got != want {
			t.Errorf("opName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSlowQueryIsCountedAndLoggedWithoutSQL(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)

	tr := &tracer{slow: time.Millisecond}
	before := testutil.CollectAndCount(slowQueries)
	for range 3 {
		ctx := tr.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: "SELECT secret_sql", Args: []any{"secret_arg"}})
		time.Sleep(3 * time.Millisecond)
		tr.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{Err: &pgconn.PgError{Code: "57014", Detail: "secret_detail"}})
	}
	out := buf.String()
	if n := strings.Count(out, "slow query"); n != 1 {
		t.Errorf("logged %d lines, want 1 (rate limited)", n)
	}
	if strings.Contains(out, "secret") {
		t.Errorf("log leaks SQL, arguments or detail: %s", out)
	}
	if !strings.Contains(out, "code=57014") {
		t.Errorf("no error code in %s", out)
	}
	if got := testutil.CollectAndCount(slowQueries); got != before+1 {
		t.Errorf("slow counter series = %d, want %d", got, before+1)
	}
}

func TestFastQueryIsNotSlow(t *testing.T) {
	tr := &tracer{slow: time.Hour}
	before := testutil.CollectAndCount(slowQueries)
	tr.TraceQueryEnd(tr.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{}), nil, pgx.TraceQueryEndData{})
	if testutil.CollectAndCount(slowQueries) != before {
		t.Error("fast query counted as slow")
	}
}

func TestExpectedOutcomesAreNotErrors(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		err  error
		want string
	}{
		{nil, ""}, {pgx.ErrNoRows, ""}, {&pgconn.PgError{Code: "23505"}, ""}, {&pgconn.PgError{Code: "P0001"}, ""},
		{&pgconn.PgError{Code: "53300"}, "53300"}, {context.Canceled, "canceled"}, {context.DeadlineExceeded, "timeout"}, {errors.New("reset"), "conn"},
	} {
		if got := errCode(ctx, tc.err); got != tc.want {
			t.Errorf("errCode(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func BenchmarkCallerOp(b *testing.B) {
	for b.Loop() {
		callerOp()
	}
}
