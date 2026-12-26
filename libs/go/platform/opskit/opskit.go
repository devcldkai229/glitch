// Package opskit mounts a service's /ops/v1 routes (GL-ADR-068): it wires the
// opsauth guard to Identity, runs each operator action with its audit row in
// one transaction, and completes the approval that allowed it. The audit
// table is <schema>.ops_audit (contracts/ops/ops-audit.md).
package opskit

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
)

// Config connects a service to the ops realm. An empty Issuer turns every
// /ops route into 503 ops_disabled.
type Config struct {
	Service     string
	Issuer      string // AUTH_OPS_ISSUER
	IdentityURL string // OPS_IDENTITY_URL
	// ServiceKey is this service's own key (OPS_SERVICE_KEY): it names the
	// service to Identity (introspect, JWKS, approvals) and Identity's
	// reconciler presents it back. Never shared between services.
	ServiceKey string
}

// FromEnv reads the configuration of service.
func FromEnv(service string) Config {
	env := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	c := Config{Service: service, Issuer: env("AUTH_OPS_ISSUER"), IdentityURL: env("OPS_IDENTITY_URL"), ServiceKey: env("OPS_SERVICE_KEY")}
	if c.IdentityURL == "" {
		c.IdentityURL = "http://127.0.0.1:8081"
	}
	c.IdentityURL = strings.TrimRight(c.IdentityURL, "/")
	if c.ServiceKey == "" {
		c.Issuer = ""
	}
	return c
}

// Kit is the ops surface of one service.
type Kit struct {
	Service    string
	Schema     string
	Pool       *pgxpool.Pool
	Guard      *opsauth.Guard // nil: ops routes answer 503
	ServiceKey string
	// Domains are the audit domains this service records (default: Service).
	Domains []string
	// QueueSQL selects (name text, pending bigint, oldest_seconds double precision, dead bigint).
	QueueSQL string
}

var schemaRe = regexp.MustCompile(`^[a-z][a-z_]*$`)

// New builds the kit of a service from its configuration.
func New(cfg Config, pool *pgxpool.Pool, schema string) *Kit {
	if !schemaRe.MatchString(schema) {
		panic("opskit: bad schema " + schema)
	}
	k := &Kit{Service: cfg.Service, Schema: schema, Pool: pool, ServiceKey: cfg.ServiceKey}
	if cfg.Issuer == "" {
		return k
	}
	jwks := &opsauth.JWKS{URL: cfg.IdentityURL + "/internal/v1/ops/jwks", InternalKey: cfg.ServiceKey}
	k.Guard = &opsauth.Guard{
		Service:  cfg.Service,
		Verifier: &opsauth.Verifier{Issuer: cfg.Issuer, Keys: jwks.Key},
		Introspect: &opsauth.CachedIntrospector{Inner: &opsauth.HTTPIntrospector{
			URL: cfg.IdentityURL + "/internal/v1/ops/introspect", InternalKey: cfg.ServiceKey}},
		Approvals: &opsauth.HTTPApprovals{Service: cfg.Service, BaseURL: cfg.IdentityURL, InternalKey: cfg.ServiceKey},
		OnDeny:    k.recordDenial,
	}
	return k
}

// Fail is a refusal an operation decides: a status, a stable code and a
// message safe to show.
type Fail struct {
	Status    int
	Code, Msg string
}

func (f *Fail) Error() string { return "opskit: " + f.Code }

// Errorf builds a *Fail.
func Errorf(status int, code, msg string) *Fail { return &Fail{Status: status, Code: code, Msg: msg} }

// Common refusals.
var (
	ErrNotFound = Errorf(http.StatusNotFound, "not_found", "not found")
	ErrInvalid  = Errorf(http.StatusBadRequest, "invalid_input", "invalid input")
	ErrConflict = Errorf(http.StatusConflict, "conflict", "the object is not in a state that allows this")
)

// Request is one guarded ops request.
type Request struct {
	*http.Request
	P    opsauth.Principal
	Body []byte
}

// Decode reads the JSON body strictly; an empty body is {}.
func (r *Request) Decode(v any) error {
	b := r.Body
	if len(bytes.TrimSpace(b)) == 0 {
		b = []byte("{}")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return ErrInvalid
	}
	return nil
}

// ID parses a path value as a UUID.
func (r *Request) ID(name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, ErrInvalid
	}
	return id, nil
}

// Limit is the limit query parameter, between 1 and max.
func (r *Request) Limit(def, max int) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n < 1 {
		return def
	}
	return min(n, max)
}

// Cursor is the cursor query parameter: the id after which the page starts.
func (r *Request) Cursor() (*uuid.UUID, error) {
	c := r.URL.Query().Get("cursor")
	if c == "" {
		return nil, nil
	}
	id, err := uuid.Parse(c)
	if err != nil {
		return nil, ErrInvalid
	}
	return &id, nil
}

// Page is a list answer: next_cursor is the last id when the page is full.
func Page(items []map[string]any, limit int) map[string]any {
	if items == nil {
		items = []map[string]any{}
	}
	out := map[string]any{"items": items, "next_cursor": nil}
	if len(items) == limit && limit > 0 {
		out["next_cursor"] = items[len(items)-1]["id"]
	}
	return out
}

// Rows reads a query into JSON objects named by column (uuid as text, time
// as RFC 3339, jsonb as is).
func Rows(ctx context.Context, q Querier, sql string, args ...any) ([]map[string]any, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToMap)
	if err != nil {
		return nil, err
	}
	for _, m := range out {
		for k, v := range m {
			switch t := v.(type) {
			case [16]byte:
				m[k] = uuid.UUID(t).String()
			case time.Time:
				m[k] = t.UTC().Format(time.RFC3339Nano)
			}
		}
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out, nil
}

// Row is the single row of Rows, or ErrNotFound.
func Row(ctx context.Context, q Querier, sql string, args ...any) (map[string]any, error) {
	out, err := Rows(ctx, q, sql, args...)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, ErrNotFound
	}
	return out[0], nil
}

// Querier is a pool or a transaction.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Op is one operator action.
type Op struct {
	Perm string
	// Target is the audit target, from the path.
	TargetType string
	TargetPath string // path value name; "" when the target comes from TargetID
	TargetID   func(r *Request) string
	// Params are the approved parameters (T3 only): Identity compares their
	// hash and the target "<TargetType>:<id>".
	Params func(r *Request) (map[string]any, error)
	// Exactly one of Tx and Run. Tx runs in the kit's transaction with the
	// audit row. Run owns its transactions: its store calls AuditTx before
	// it commits, or the row is written right after.
	Tx  func(ctx context.Context, tx pgx.Tx, r *Request) (Result, error)
	Run func(ctx context.Context, r *Request) (Result, error)
	// After runs once the change is committed (cache drops).
	After func(r *Request)
}

// Result is the answer of an operation and the allow-listed audit details.
type Result struct {
	Body    any
	Details map[string]any
}

const bodyLimit = 64 << 10

func readBody(r *http.Request) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r.Body, bodyLimit+1))
	if err != nil || len(b) > bodyLimit {
		return nil, ErrInvalid
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	return b, nil
}

// Read mounts a T0 route.
func (k *Kit) Read(mux *http.ServeMux, pattern, perm string, fn func(ctx context.Context, r *Request) (any, error)) {
	mux.Handle(pattern, k.Guard.Require(perm, k.readHandler(fn)))
}

func (k *Kit) readHandler(fn func(ctx context.Context, r *Request) (any, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := opsauth.PrincipalFrom(r.Context())
		out, err := fn(r.Context(), &Request{Request: r, P: p})
		if err != nil {
			k.writeErr(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
}

// Write mounts a T1–T3 route.
func (k *Kit) Write(mux *http.ServeMux, pattern string, op Op) {
	h := k.writeHandler(op)
	if !opsauth.MustLookup(op.Perm).NeedsApproval() {
		mux.Handle(pattern, k.Guard.Require(op.Perm, h))
		return
	}
	if op.Params == nil {
		panic("opskit: " + op.Perm + " needs Params")
	}
	mux.Handle(pattern, k.Guard.RequireApproved(op.Perm, func(r *http.Request, p opsauth.Principal) (opsauth.Claim, error) {
		b, err := readBody(r)
		if err != nil {
			return opsauth.Claim{}, err
		}
		req := &Request{Request: r, P: p, Body: b}
		params, err := op.Params(req)
		if err != nil {
			return opsauth.Claim{}, err
		}
		h, err := opsauth.ParamsHash(params)
		if err != nil {
			return opsauth.Claim{}, err
		}
		return opsauth.Claim{TargetRef: op.TargetType + ":" + op.target(req), ParamsHash: h}, nil
	}, h))
}

func (op Op) target(r *Request) string {
	if op.TargetID != nil {
		return op.TargetID(r)
	}
	return r.PathValue(op.TargetPath)
}

func (k *Kit) writeHandler(op Op) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, hr *http.Request) {
		p, _ := opsauth.PrincipalFrom(hr.Context())
		body, err := readBody(hr)
		if err != nil {
			k.writeErr(w, hr, err)
			return
		}
		r := &Request{Request: hr, P: p, Body: body}
		e := k.entry(p, op.Perm, op.TargetType, op.target(r))
		res, err := k.run(hr.Context(), op, r, e)
		if p.Approval != nil && k.Guard.Approvals != nil {
			// Even when the caller hung up; Identity's reconciler resolves
			// a completion that does not arrive.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(hr.Context()), 3*time.Second)
			if cerr := k.Guard.Approvals.Complete(ctx, p.Approval.ID, err == nil, e.id); cerr != nil {
				obs.Logf(ctx, "ops approval: completion not delivered: %v", cerr)
			}
			cancel()
		}
		var replay *replayed
		switch {
		case errors.As(err, &replay):
			writeJSON(w, http.StatusOK, map[string]any{"replayed": true, "audit_id": replay.id})
			return
		case err != nil:
			k.auditFailure(hr.Context(), e, err)
			k.writeErr(w, hr, err)
			return
		}
		if op.After != nil {
			op.After(r)
		}
		w.Header().Set("X-Glitch-Audit-Id", e.id.String())
		if res.Body == nil {
			res.Body = map[string]any{"ok": true, "audit_id": e.id}
		}
		writeJSON(w, http.StatusOK, res.Body)
	})
}

func (k *Kit) run(ctx context.Context, op Op, r *Request, e *entry) (Result, error) {
	if err := k.checkReplay(ctx, e); err != nil {
		return Result{}, err
	}
	if op.Run != nil {
		res, err := op.Run(context.WithValue(ctx, auditKey{}, e), r)
		if err == nil && !e.written {
			e.details = merge(e.details, res.Details)
			// The change is committed: the row must follow even if the caller left.
			c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			err = e.insert(c, poolExec(k.Pool))
		}
		return res, err
	}
	var res Result
	err := pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		var err error
		if res, err = op.Tx(ctx, tx, r); err != nil {
			return err
		}
		e.details = merge(e.details, res.Details)
		return e.insert(ctx, txExec(tx))
	})
	return res, err
}

func merge(a, b map[string]any) map[string]any {
	if a == nil {
		return b
	}
	for key, v := range b {
		a[key] = v
	}
	return a
}

// --- audit

type auditKey struct{}

// ExecFunc runs one statement in the caller's transaction (pgx or GORM).
type ExecFunc func(ctx context.Context, sql string, args ...any) error

func txExec(tx pgx.Tx) ExecFunc {
	return func(ctx context.Context, sql string, args ...any) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	}
}

func poolExec(p *pgxpool.Pool) ExecFunc {
	return func(ctx context.Context, sql string, args ...any) error {
		_, err := p.Exec(ctx, sql, args...)
		return err
	}
}

// AuditTx writes the audit row of the running operation in tx; without one
// (an ordinary request) it does nothing. Stores call it before they commit.
func AuditTx(ctx context.Context, tx pgx.Tx, details map[string]any) error {
	e, _ := ctx.Value(auditKey{}).(*entry)
	if e == nil || e.written {
		return nil
	}
	e.details = merge(e.details, details)
	return e.insert(ctx, txExec(tx))
}

type entry struct {
	k         *Kit
	id        uuid.UUID
	p         opsauth.Principal
	action    string
	ttype     string
	tid       string
	outcome   string
	denied    string
	reason    string
	note      string
	caseID    *uuid.UUID
	approval  *uuid.UUID
	details   map[string]any
	written   bool
	requestID string
	corr      string
	staff     uuid.UUID
	session   uuid.UUID
	policy    int
	idem      string
}

func (k *Kit) entry(p opsauth.Principal, action, ttype, tid string) *entry {
	e := &entry{k: k, id: uuid.Must(uuid.NewV7()), p: p, action: action, ttype: ttype, tid: tid, outcome: "SUCCEEDED",
		reason: p.ReasonCode, note: p.ReasonNote, caseID: p.CaseID, approval: p.ApprovalID, requestID: p.RequestID,
		corr: p.CorrelationID, staff: p.Claims.StaffID, session: p.Claims.SessionID, policy: p.PolicyVersion, idem: p.IdempotencyKey}
	// An approved action runs for the reason the approver saw.
	if c := p.Approval; c != nil {
		e.reason, e.note, e.caseID, e.approval = c.ReasonCode, c.ReasonNote, c.CaseID, &c.ID
	}
	return e
}

func (e *entry) insert(ctx context.Context, exec ExecFunc) error {
	details := []byte("{}")
	if len(e.details) > 0 {
		b, err := json.Marshal(e.details)
		if err != nil || len(b) > 6000 {
			return fmt.Errorf("opskit: audit details: %w", errors.Join(err, errors.New("unusable")))
		}
		details = b
	}
	err := exec(ctx, `INSERT INTO `+e.k.Schema+`.ops_audit
		(id, actor_type, actor_id, ops_session_id, action, target_type, target_id, reason_code, reason_note,
		 case_id, approval_id, idempotency_key, request_id, correlation_id, policy_version, outcome, denied_reason, details)
		VALUES ($1, 'OPERATOR', $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17::jsonb)`,
		e.id, e.staff, e.session, e.action, e.ttype, null(clip(e.tid, 128)), null(e.reason), null(e.note), e.caseID,
		e.approval, null(e.idem), null(clip(e.requestID, 64)), null(clip(e.corr, 64)), e.policy, e.outcome, null(e.denied), string(details))
	if err != nil {
		return fmt.Errorf("opskit: audit: %w", err)
	}
	if e.outcome == "SUCCEEDED" {
		e.written = true
	}
	return nil
}

func null(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// replayed: this operator already ran this key for this target.
type replayed struct{ id uuid.UUID }

func (*replayed) Error() string { return "opskit: replayed" }

func (k *Kit) checkReplay(ctx context.Context, e *entry) error {
	if e.idem == "" {
		return nil
	}
	var id uuid.UUID
	var action, target string
	err := k.Pool.QueryRow(ctx, `SELECT id, action, coalesce(target_id, '') FROM `+k.Schema+`.ops_audit
		WHERE actor_id = $1 AND idempotency_key = $2 AND outcome = 'SUCCEEDED' LIMIT 1`, e.staff, e.idem).Scan(&id, &action, &target)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("opskit: replay check: %w", err)
	case action == e.action && target == clip(e.tid, 128):
		return &replayed{id: id}
	}
	return Errorf(http.StatusConflict, "idempotency_conflict", "this Idempotency-Key was used for another action")
}

// auditFailure records a refused or failed operation in its own statement.
func (k *Kit) auditFailure(ctx context.Context, e *entry, cause error) {
	var f *Fail
	e.id, e.outcome, e.details = uuid.Must(uuid.NewV7()), "FAILED", nil
	if errors.As(cause, &f) {
		e.details = map[string]any{"error": f.Code}
		if f.Status == http.StatusForbidden {
			e.outcome, e.denied, e.details = "DENIED", clip(f.Code, 40), nil
		}
	}
	e.idem = "" // a failed try must not block a retry with the same key
	c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := e.insert(c, poolExec(k.Pool)); err != nil {
		obs.Logf(c, "ops audit: failure not recorded: %v", err)
	}
}

func (k *Kit) recordDenial(ctx context.Context, d opsauth.Denial) {
	action := d.Permission.ID
	if action == "" {
		action = k.Service + ".ops.request"
		action = strings.ReplaceAll(action, "-", "_")
	}
	e := &entry{k: k, id: uuid.Must(uuid.NewV7()), action: action, ttype: "request", tid: d.TargetPath, outcome: "DENIED",
		denied: clip(d.Reason, 40), caseID: d.CaseID, approval: d.ApprovalID, requestID: d.RequestID, corr: d.Correlation,
		staff: d.Claims.StaffID, session: d.Claims.SessionID, policy: d.PolicyVer}
	if opsauth.ValidReason(d.ReasonCode) {
		e.reason = d.ReasonCode
	}
	c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := e.insert(c, poolExec(k.Pool)); err != nil {
		obs.Logf(c, "ops audit: denial not recorded: %v", err)
	}
}

// MountCommon registers the routes every ops service has: its audit, the
// reconciler lookup, its queue depth.
func (k *Kit) MountCommon(mux *http.ServeMux) {
	k.Audit(mux, "GET /ops/v1/audit")
	mux.Handle("GET /internal/v1/ops/audit/by-approval/{id}", k.requireServiceKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			k.writeErr(w, r, ErrInvalid)
			return
		}
		var audit uuid.UUID
		err = k.Pool.QueryRow(r.Context(), `SELECT id FROM `+k.Schema+`.ops_audit WHERE approval_id = $1 AND outcome = 'SUCCEEDED' LIMIT 1`, id).Scan(&audit)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeJSON(w, http.StatusOK, map[string]any{"found": false})
		case err != nil:
			k.writeErr(w, r, err)
		default:
			writeJSON(w, http.StatusOK, map[string]any{"found": true, "audit_id": audit})
		}
	})))
	// Identity collects an approved export (audit.log.export) from here.
	mux.Handle("GET /internal/v1/ops/audit/export", k.requireServiceKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from, err1 := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
		to, err2 := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
		if err1 != nil || err2 != nil {
			k.writeErr(w, r, ErrInvalid)
			return
		}
		items, err := k.ExportRows(r.Context(), from, to)
		if err != nil {
			k.writeErr(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})))
	if k.QueueSQL != "" {
		k.Read(mux, "GET /ops/v1/queue", "platform.queue.read", func(ctx context.Context, _ *Request) (any, error) {
			items, err := Rows(ctx, k.Pool, k.QueueSQL)
			return map[string]any{"service": k.Service, "items": items}, err
		})
	}
}

// ExportMax bounds one audit export.
const ExportMax = 10_000

// ExportRows reads the audit rows of [from, to), oldest first.
func (k *Kit) ExportRows(ctx context.Context, from, to time.Time) ([]map[string]any, error) {
	return Rows(ctx, k.Pool, `SELECT id, at, actor_type, actor_id, action, target_type, target_id, reason_code, reason_note,
		case_id, approval_id, outcome, denied_reason, details, request_id, policy_version FROM `+k.Schema+`.ops_audit
		WHERE at >= $1 AND at < $2 ORDER BY at, id LIMIT $3`, from, to, ExportMax)
}

// CheckInvalid turns a refused value (CHECK, NOT NULL, length) into ErrInvalid.
func CheckInvalid(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (pg.Code == "23514" || pg.Code == "23502" || pg.Code == "22001") {
		return ErrInvalid
	}
	return err
}

// Audit mounts the audit view: audit.log.read_all, or read_own by a role
// whose audit_scope holds this service's domain.
func (k *Kit) Audit(mux *http.ServeMux, pattern string) {
	domains := k.Domains
	if len(domains) == 0 {
		domains = []string{k.Service}
	}
	resolve := func(_ *http.Request, c opsauth.Claims) (string, opsauth.Checks, error) {
		if opsauth.Granted(c.Roles, "audit.log.read_all") {
			return "audit.log.read_all", opsauth.Checks{}, nil
		}
		if len(scoped(c.Roles, domains)) > 0 {
			return "audit.log.read_own", opsauth.Checks{}, nil
		}
		return "", opsauth.Checks{}, &opsauth.RequestError{Status: http.StatusForbidden, Code: opsauth.DeniedPermission, Msg: "this audit is outside your scope"}
	}
	mux.Handle(pattern, k.Guard.RequireDynamic(resolve, k.readHandler(func(ctx context.Context, r *Request) (any, error) {
		q := r.URL.Query()
		where, args := []string{"true"}, []any{}
		add := func(cond string, v any) {
			args = append(args, v)
			where = append(where, fmt.Sprintf(cond, len(args)))
		}
		if !opsauth.Granted(r.P.Claims.Roles, "audit.log.read_all") {
			add("split_part(action, '.', 1) = ANY($%d)", scoped(r.P.Claims.Roles, domains))
		}
		if v := q.Get("actor"); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				return nil, ErrInvalid
			}
			add("actor_id = $%d", id)
		}
		for name, cond := range map[string]string{"target": "target_id = $%d", "action": "action = $%d", "outcome": "outcome = $%d"} {
			if v := q.Get(name); v != "" {
				add(cond, v)
			}
		}
		for name, cond := range map[string]string{"from": "at >= $%d", "to": "at < $%d"} {
			if v := q.Get(name); v != "" {
				t, err := time.Parse(time.RFC3339, v)
				if err != nil {
					return nil, ErrInvalid
				}
				add(cond, t)
			}
		}
		cur, err := r.Cursor()
		if err != nil {
			return nil, err
		}
		if cur != nil {
			add("id < $%d", *cur)
		}
		limit := r.Limit(50, 100)
		items, err := Rows(ctx, k.Pool, `SELECT id, at, actor_type, actor_id, action, target_type, target_id, reason_code, reason_note,
			case_id, approval_id, outcome, denied_reason, details, request_id FROM `+k.Schema+`.ops_audit
			WHERE `+strings.Join(where, " AND ")+` ORDER BY id DESC LIMIT `+strconv.Itoa(limit), args...)
		if err != nil {
			return nil, err
		}
		return Page(items, limit), nil
	})))
}

// scoped is which of domains the roles may audit with audit.log.read_own.
func scoped(roles, domains []string) []string {
	var out []string
	for _, role := range roles {
		if !opsauth.Granted([]string{role}, "audit.log.read_own") {
			continue
		}
		for _, d := range opsauth.AuditScope(role) {
			if slices.Contains(domains, d) && !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
	}
	return out
}

func (k *Kit) requireServiceKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if k.ServiceKey == "" {
			opsauth.WriteError(w, http.StatusServiceUnavailable, "ops_disabled", "ops routes are not configured")
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Glitch-Internal-Key")), []byte(k.ServiceKey)) != 1 {
			opsauth.WriteError(w, http.StatusUnauthorized, "unauthorized", "invalid internal key")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (k *Kit) writeErr(w http.ResponseWriter, r *http.Request, err error) {
	var f *Fail
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &f):
		opsauth.WriteError(w, f.Status, f.Code, f.Msg)
	case errors.Is(err, pgx.ErrNoRows):
		opsauth.WriteError(w, http.StatusNotFound, "not_found", "not found")
	case errors.As(err, &pg) && pg.ConstraintName == "uq_ops_audit_idempotency":
		opsauth.WriteError(w, http.StatusConflict, "idempotency_conflict", "this Idempotency-Key is already in use")
	default:
		obs.Logf(r.Context(), "ops v1 (%s): %v", k.Service, err)
		opsauth.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
