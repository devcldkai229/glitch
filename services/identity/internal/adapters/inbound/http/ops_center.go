package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/devcldkai229/glitch/libs/go/platform/events"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/opsflag"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
)

// OpsCenter is the operations center of Identity: user accounts, cases,
// runtime flags and the audit of its own domains (contracts/ops/identity-ops.md,
// contracts/ops/platform-ops.md).
type OpsCenter struct {
	Kit        *opskit.Kit
	UserIssuer string // the user realm: user_profiles.oidc_subject is an auth_accounts id there
	// EvictUser drops a user's cached profile after a status change.
	EvictUser func(ctx context.Context, id uuid.UUID)
	// RemoteAudit reads another service's audit for an export.
	RemoteAudit func(ctx context.Context, service string, from, to time.Time) ([]map[string]any, error)
	Flags       *OpsFlags
}

// auditDomains are the domains recorded in identity.ops_audit.
var auditDomains = []string{"identity", "governance", "platform", "audit", "case", "ai"}

// NewOpsKit is the ops kit of Identity itself, over its in-process guard.
func NewOpsKit(k *opskit.Kit, guard *opsauth.Guard) *opskit.Kit {
	k.Guard, k.Domains = guard, auditDomains
	return k
}

// Register mounts the routes.
func (c *OpsCenter) Register(mux *http.ServeMux) {
	k := c.Kit
	// Every role reads cases, so this is "any operator".
	k.Read(mux, "GET /ops/v1/me", "case.case.read", c.me)
	k.Audit(mux, "GET /ops/v1/audit")
	k.Write(mux, "POST /ops/v1/audit/export", opskit.Op{Perm: "audit.log.export", TargetType: "audit",
		TargetID: func(r *opskit.Request) string { return exportOf(r).Service }, Params: exportParams, Run: c.exportAudit})

	k.Read(mux, "GET /ops/v1/users", "identity.user.read", c.findUsers)
	k.Read(mux, "GET /ops/v1/users/{id}", "identity.user.read", c.getUser)
	user := func(perm string, tx func(context.Context, pgx.Tx, *opskit.Request) (opskit.Result, error)) opskit.Op {
		return opskit.Op{Perm: perm, TargetType: "user", TargetPath: "id", Tx: tx, After: func(r *opskit.Request) {
			if id, err := r.ID("id"); err == nil && c.EvictUser != nil {
				c.EvictUser(context.WithoutCancel(r.Context()), id)
			}
		}}
	}
	k.Write(mux, "POST /ops/v1/users/{id}/pii/reveal", user("identity.user.pii_reveal", c.revealPII))
	k.Write(mux, "POST /ops/v1/users/{id}/sessions/revoke", user("identity.user.sessions_revoke", c.revokeUserSessions))
	k.Write(mux, "POST /ops/v1/users/{id}/suspend", user("identity.user.suspend", c.setUserStatus("ACTIVE", "SUSPENDED", "SUSPENDED")))
	k.Write(mux, "POST /ops/v1/users/{id}/unsuspend", user("identity.user.unsuspend", c.setUserStatus("SUSPENDED", "ACTIVE", "")))
	disable := user("identity.user.disable", c.setUserStatus("", "DEACTIVATED", "DISABLED"))
	disable.Params = func(r *opskit.Request) (map[string]any, error) {
		return map[string]any{"user_id": r.PathValue("id")}, nil
	}
	k.Write(mux, "POST /ops/v1/users/{id}/disable", disable)

	c.registerCases(mux)
	c.registerFlags(mux)
}

func (c *OpsCenter) me(ctx context.Context, r *opskit.Request) (any, error) {
	cl := r.P.Claims
	row, err := opskit.Row(ctx, c.Kit.Pool, `SELECT display_name, email, linked_user_id FROM identity.staff_accounts WHERE id = $1`, cl.StaffID)
	if err != nil {
		return nil, err
	}
	perms, approves := []map[string]any{}, []string{}
	for _, p := range opsauth.Permissions() {
		if p.GrantOnly || !opsauth.Granted(cl.Roles, p.ID) {
			continue
		}
		if p.Approve {
			approves = append(approves, p.ID)
		}
		perms = append(perms, map[string]any{"id": p.ID, "tier": int(p.Tier), "needs_approval": p.NeedsApproval()})
	}
	scope := []string{}
	for _, role := range cl.Roles {
		scope = append(scope, opsauth.AuditScope(role)...)
	}
	email, _ := row["email"].(string)
	return map[string]any{"staff_id": cl.StaffID, "display_name": row["display_name"], "email_masked": staff.MaskEmail(email),
		"roles": cl.Roles, "permissions": perms, "approves": approves, "audit_scope": scope, "reason_codes": opsauth.ReasonCodes(),
		"policy_version": opsauth.PolicyVersion, "mfa_at": cl.MFAAt.Unix()}, nil
}

// --- users

// userSQL joins a profile to its account in the user realm ($1 = issuer).
const userSQL = `SELECT p.id, p.handle, p.display_name, p.status, p.status_reason, p.status_changed_at, p.created_at, p.last_seen_at,
		p.version, a.email, a.email_verified_at, a.locked_until, a.password_hash IS NOT NULL AS has_password,
		EXISTS (SELECT 1 FROM identity.auth_external_identities x WHERE x.account_id = a.id) AS google,
		(SELECT count(DISTINCT t.family_id) FROM identity.auth_refresh_tokens t
		  WHERE t.account_id = a.id AND t.revoked_at IS NULL AND t.rotated_at IS NULL AND t.expires_at > now()) AS active_sessions
	FROM identity.user_profiles p
	LEFT JOIN identity.auth_accounts a ON p.oidc_issuer = $1
		AND a.id = CASE WHEN p.oidc_subject ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN p.oidc_subject::uuid END `

func userJSON(m map[string]any) map[string]any {
	email, _ := m["email"].(string)
	var masked any
	if email != "" {
		masked = staff.MaskEmail(email)
	}
	provider := []string{}
	if m["has_password"] == true {
		provider = append(provider, "password")
	}
	if m["google"] == true {
		provider = append(provider, "google")
	}
	return map[string]any{
		"id": m["id"], "handle": m["handle"], "display_name": m["display_name"], "email_masked": masked, "status": m["status"],
		"status_reason": m["status_reason"], "status_changed_at": m["status_changed_at"], "created_at": m["created_at"],
		"last_seen_at": m["last_seen_at"], "version": m["version"],
		"auth":     map[string]any{"providers": provider, "email_verified": m["email_verified_at"] != nil, "locked_until": m["locked_until"], "has_account": email != ""},
		"sessions": map[string]any{"active": m["active_sessions"]},
	}
}

// findUsers answers an exact id, handle or email: no search, so an operator
// cannot browse accounts.
func (c *OpsCenter) findUsers(ctx context.Context, r *opskit.Request) (any, error) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var rows []map[string]any
	var err error
	if q == "" || len(q) > 320 {
		return nil, opskit.ErrInvalid
	}
	switch id, perr := uuid.Parse(q); {
	case perr == nil:
		rows, err = opskit.Rows(ctx, c.Kit.Pool, userSQL+`WHERE p.id = $2`, c.UserIssuer, id)
	case strings.Contains(strings.TrimPrefix(q, "@"), "@"):
		rows, err = opskit.Rows(ctx, c.Kit.Pool, userSQL+`WHERE p.oidc_issuer = $1 AND p.oidc_subject =
			(SELECT id::text FROM identity.auth_accounts WHERE email_normalized = $2)`, c.UserIssuer, strings.ToLower(q))
	default:
		_, norm, ok := userprofile.NormalizeHandle(strings.TrimPrefix(q, "@"))
		if !ok {
			return map[string]any{"items": []any{}}, nil
		}
		rows, err = opskit.Rows(ctx, c.Kit.Pool, userSQL+`WHERE p.handle_normalized = $2 LIMIT 20`, c.UserIssuer, norm)
	}
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i] = userJSON(rows[i])
	}
	return map[string]any{"items": rows}, nil
}

func (c *OpsCenter) getUser(ctx context.Context, r *opskit.Request) (any, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	m, err := opskit.Row(ctx, c.Kit.Pool, userSQL+`WHERE p.id = $2`, c.UserIssuer, id)
	if err != nil {
		return nil, err
	}
	out := userJSON(m)
	out["actions"], err = opskit.Rows(ctx, c.Kit.Pool, `SELECT id, at, action, outcome, reason_code, reason_note, actor_id FROM identity.ops_audit
		WHERE target_type = 'user' AND target_id = $1 AND outcome = 'SUCCEEDED' ORDER BY id DESC LIMIT 20`, id.String())
	return out, err
}

func (c *OpsCenter) revealPII(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
	id, err := r.ID("id")
	if err != nil {
		return opskit.Result{}, err
	}
	var b struct {
		Fields []string `json:"fields"`
	}
	if err := r.Decode(&b); err != nil || len(b.Fields) != 1 || b.Fields[0] != "email" {
		return opskit.Result{}, opskit.ErrInvalid
	}
	m, err := opskit.Row(ctx, tx, userSQL+`WHERE p.id = $2`, c.UserIssuer, id)
	if err != nil {
		return opskit.Result{}, err
	}
	if m["email"] == nil {
		return opskit.Result{}, opskit.ErrNotFound
	}
	return opskit.Result{Body: map[string]any{"email": m["email"]}, Details: map[string]any{"fields": b.Fields}}, nil
}

// revokeFamilies ends every refresh token of the account behind a profile.
func (c *OpsCenter) revokeFamilies(ctx context.Context, tx pgx.Tx, user uuid.UUID, reason string) (int64, error) {
	var families int64
	err := tx.QueryRow(ctx, `WITH acc AS (
			SELECT oidc_subject::uuid AS id FROM identity.user_profiles WHERE id = $1 AND oidc_issuer = $2
			  AND oidc_subject ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'),
		rev AS (UPDATE identity.auth_refresh_tokens t SET revoked_at = now(), revoke_reason = $3
			FROM acc WHERE t.account_id = acc.id AND t.revoked_at IS NULL RETURNING t.family_id)
		SELECT count(DISTINCT family_id) FROM rev`, user, c.UserIssuer, reason).Scan(&families)
	return families, err
}

// selfAction refuses an operator acting on their own user account.
func selfAction(r *opskit.Request, id uuid.UUID) error {
	if d := r.P.Decision; d != nil && d.LinkedUserID != nil && *d.LinkedUserID == id {
		return opskit.Errorf(http.StatusForbidden, "self_action", "nobody acts on their own account")
	}
	return nil
}

func (c *OpsCenter) revokeUserSessions(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
	id, err := r.ID("id")
	if err != nil {
		return opskit.Result{}, err
	}
	if err := selfAction(r, id); err != nil {
		return opskit.Result{}, err
	}
	var one int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM identity.user_profiles WHERE id = $1 FOR UPDATE`, id).Scan(&one); err != nil {
		return opskit.Result{}, err
	}
	n, err := c.revokeFamilies(ctx, tx, id, "OPERATOR")
	if err != nil {
		return opskit.Result{}, err
	}
	return opskit.Result{Body: map[string]any{"revoked": n}, Details: map[string]any{"revoked": n}}, nil
}

// setUserStatus moves an account to status (from "" means ACTIVE or
// SUSPENDED), ends its sessions with revoke (unless empty) and tells the
// platform with identity.user.status_changed.
func (c *OpsCenter) setUserStatus(from, to, revoke string) func(context.Context, pgx.Tx, *opskit.Request) (opskit.Result, error) {
	return func(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
		var none opskit.Result
		id, err := r.ID("id")
		if err != nil {
			return none, err
		}
		if err := selfAction(r, id); err != nil {
			return none, err
		}
		var prev string
		var version int64
		if err := tx.QueryRow(ctx, `SELECT status, version FROM identity.user_profiles WHERE id = $1 FOR UPDATE`, id).Scan(&prev, &version); err != nil {
			return none, err
		}
		if m := strings.Trim(r.Header.Get("If-Match"), `"`); m != "" && m != strconv.FormatInt(version, 10) {
			return none, opskit.Errorf(http.StatusConflict, "version_conflict", "the account changed meanwhile")
		}
		if prev != from && (from != "" || (prev != "ACTIVE" && prev != "SUSPENDED")) {
			return none, opskit.Errorf(http.StatusConflict, "invalid_transition", "the account is "+prev)
		}
		reason := "OPS_" + r.P.ReasonCode
		if to == "ACTIVE" {
			reason = ""
		}
		var at time.Time
		if err := tx.QueryRow(ctx, `UPDATE identity.user_profiles SET status = $2, status_reason = nullif($3, ''), status_changed_at = now(),
			updated_at = now(), version = version + 1 WHERE id = $1 RETURNING status_changed_at, version`, id, to, reason).Scan(&at, &version); err != nil {
			return none, err
		}
		var revoked int64
		if revoke != "" {
			if revoked, err = c.revokeFamilies(ctx, tx, id, revoke); err != nil {
				return none, err
			}
		}
		if to == "DEACTIVATED" {
			if _, err := tx.Exec(ctx, `UPDATE identity.auth_accounts a SET status = 'DISABLED', updated_at = now(), version = a.version + 1
				FROM identity.user_profiles p WHERE p.id = $1 AND p.oidc_issuer = $2 AND p.oidc_subject = a.id::text`, id, c.UserIssuer); err != nil {
				return none, err
			}
		}
		payload, err := json.Marshal(map[string]any{"user_id": id, "status": to, "previous_status": prev,
			"changed_at": at.UTC().Format(time.RFC3339Nano), "version": version})
		if err != nil {
			return none, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO identity.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
			    event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
			VALUES ($1, 'user_profiles', $2, $3, 'identity.user.status_changed', 1, now(), now(), $4::jsonb, now(), $5)`,
			uuid.Must(uuid.NewV7()), id, version, string(payload), traceparent(ctx)); err != nil {
			return none, err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_notify('identity_outbox', '')`); err != nil {
			return none, err
		}
		m, err := opskit.Row(ctx, tx, userSQL+`WHERE p.id = $2`, c.UserIssuer, id)
		if err != nil {
			return none, err
		}
		return opskit.Result{Body: userJSON(m), Details: map[string]any{"from": prev, "to": to, "sessions_revoked": revoked}}, nil
	}
}

// traceparent is the producing request's trace for the outbox row, or nil.
func traceparent(ctx context.Context) *string {
	if tp := events.TraceParent(ctx); tp != "" {
		return &tp
	}
	return nil
}

// --- audit export

type exportRequest struct {
	Service string `json:"service"`
	From    string `json:"from"`
	To      string `json:"to"`
}

func exportOf(r *opskit.Request) exportRequest {
	var b exportRequest
	_ = r.Decode(&b)
	return b
}

func exportParams(r *opskit.Request) (map[string]any, error) {
	b := exportOf(r)
	return map[string]any{"service": b.Service, "from": b.From, "to": b.To}, nil
}

// exportAudit answers up to opskit.ExportMax audit rows of one service.
func (c *OpsCenter) exportAudit(ctx context.Context, r *opskit.Request) (opskit.Result, error) {
	b := exportOf(r)
	from, err1 := time.Parse(time.RFC3339, b.From)
	to, err2 := time.Parse(time.RFC3339, b.To)
	if err1 != nil || err2 != nil || !from.Before(to) || b.Service == "" {
		return opskit.Result{}, opskit.ErrInvalid
	}
	var items []map[string]any
	var err error
	if b.Service == "identity" {
		items, err = c.Kit.ExportRows(ctx, from, to)
	} else if c.RemoteAudit != nil {
		items, err = c.RemoteAudit(ctx, b.Service, from, to)
	} else {
		err = opskit.ErrNotFound
	}
	if err != nil {
		return opskit.Result{}, err
	}
	return opskit.Result{Body: map[string]any{"service": b.Service, "items": items, "truncated": len(items) == opskit.ExportMax},
		Details: map[string]any{"service": b.Service, "from": b.From, "to": b.To, "rows": len(items)}}, nil
}

// --- cases

const caseSQL = `SELECT c.id, c.number, c.subject, c.kind, c.status, c.priority, c.target_type, c.target_id, c.opened_by,
	o.display_name AS opened_by_name, c.assignee_id, a.display_name AS assignee_name, c.created_at, c.updated_at, c.closed_at, c.version
	FROM identity.ops_cases c JOIN identity.staff_accounts o ON o.id = c.opened_by
	LEFT JOIN identity.staff_accounts a ON a.id = c.assignee_id `

func (c *OpsCenter) registerCases(mux *http.ServeMux) {
	k := c.Kit
	k.Read(mux, "GET /ops/v1/cases", "case.case.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		q := r.URL.Query()
		where, args := []string{"true"}, []any{}
		add := func(cond string, v any) {
			args = append(args, v)
			where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
		}
		switch s := q.Get("status"); s {
		case "", "open":
			where = append(where, "c.status NOT IN ('RESOLVED', 'CLOSED')")
		case "all":
		default:
			add("c.status = ?", s)
		}
		switch q.Get("assignee") {
		case "me":
			add("c.assignee_id = ?", r.P.Claims.StaffID)
		case "none":
			where = append(where, "c.assignee_id IS NULL")
		}
		if t := q.Get("target"); t != "" {
			add("c.target_id = ?", t)
		}
		cur, err := r.Cursor()
		if err != nil {
			return nil, err
		}
		if cur != nil {
			add("c.id < ?", *cur)
		}
		limit := r.Limit(50, 100)
		items, err := opskit.Rows(ctx, k.Pool, caseSQL+`WHERE `+strings.Join(where, " AND ")+` ORDER BY c.id DESC LIMIT `+strconv.Itoa(limit), args...)
		if err != nil {
			return nil, err
		}
		return opskit.Page(items, limit), nil
	})
	k.Read(mux, "GET /ops/v1/cases/{id}", "case.case.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		id, err := r.ID("id")
		if err != nil {
			return nil, err
		}
		return c.caseDetail(ctx, k.Pool, id)
	})
	k.Write(mux, "POST /ops/v1/cases", opskit.Op{Perm: "case.case.manage", TargetType: "case", TargetID: func(*opskit.Request) string { return "new" },
		Tx: func(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
			var b struct {
				Subject    string  `json:"subject"`
				Kind       string  `json:"kind"`
				Priority   string  `json:"priority"`
				TargetType *string `json:"target_type"`
				TargetID   *string `json:"target_id"`
				Note       string  `json:"note"`
			}
			if err := r.Decode(&b); err != nil {
				return opskit.Result{}, err
			}
			b.Subject = strings.TrimSpace(b.Subject)
			if b.Priority == "" {
				b.Priority = "P3"
			}
			id, me := uuid.Must(uuid.NewV7()), r.P.Claims.StaffID
			if _, err := tx.Exec(ctx, `INSERT INTO identity.ops_cases (id, subject, kind, priority, target_type, target_id, opened_by)
				VALUES ($1, $2, $3, $4, $5, $6, $7)`, id, b.Subject, b.Kind, b.Priority, b.TargetType, b.TargetID, me); err != nil {
				return opskit.Result{}, opskit.CheckInvalid(err)
			}
			if err := addNote(ctx, tx, id, me, b.Note); err != nil {
				return opskit.Result{}, err
			}
			out, err := c.caseDetail(ctx, tx, id)
			return opskit.Result{Body: out, Details: map[string]any{"case_id": id, "kind": b.Kind}}, err
		}})
	k.Write(mux, "POST /ops/v1/cases/{id}", opskit.Op{Perm: "case.case.manage", TargetType: "case", TargetPath: "id",
		Tx: func(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			var b struct {
				Status   string `json:"status"`
				Priority string `json:"priority"`
				Note     string `json:"note"`
			}
			if err := r.Decode(&b); err != nil {
				return opskit.Result{}, err
			}
			tag, err := tx.Exec(ctx, `UPDATE identity.ops_cases SET status = coalesce(nullif($2, ''), status),
				priority = coalesce(nullif($3, ''), priority), updated_at = now(), version = version + 1,
				closed_at = CASE WHEN coalesce(nullif($2, ''), status) IN ('RESOLVED', 'CLOSED') THEN coalesce(closed_at, now()) END
				WHERE id = $1`, id, b.Status, b.Priority)
			if err != nil {
				return opskit.Result{}, opskit.CheckInvalid(err)
			}
			if tag.RowsAffected() == 0 {
				return opskit.Result{}, opskit.ErrNotFound
			}
			if err := addNote(ctx, tx, id, r.P.Claims.StaffID, b.Note); err != nil {
				return opskit.Result{}, err
			}
			out, err := c.caseDetail(ctx, tx, id)
			return opskit.Result{Body: out, Details: map[string]any{"status": b.Status, "priority": b.Priority, "note": b.Note != ""}}, err
		}})
	k.Write(mux, "POST /ops/v1/cases/{id}/assign", opskit.Op{Perm: "case.case.assign", TargetType: "case", TargetPath: "id",
		Tx: func(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			var b struct {
				Assignee *string `json:"assignee_id"` // a staff id, "me", or null
			}
			if err := r.Decode(&b); err != nil {
				return opskit.Result{}, err
			}
			var to *uuid.UUID
			if b.Assignee != nil {
				sid := r.P.Claims.StaffID
				if *b.Assignee != "me" {
					if sid, err = uuid.Parse(*b.Assignee); err != nil {
						return opskit.Result{}, opskit.ErrInvalid
					}
				}
				var active bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM identity.staff_accounts WHERE id = $1 AND status = 'ACTIVE')`, sid).Scan(&active); err != nil {
					return opskit.Result{}, err
				}
				if !active {
					return opskit.Result{}, opskit.Errorf(http.StatusBadRequest, "invalid_assignee", "the assignee is not an active staff member")
				}
				to = &sid
			}
			tag, err := tx.Exec(ctx, `UPDATE identity.ops_cases SET assignee_id = $2, updated_at = now(), version = version + 1 WHERE id = $1`, id, to)
			if err != nil {
				return opskit.Result{}, err
			}
			if tag.RowsAffected() == 0 {
				return opskit.Result{}, opskit.ErrNotFound
			}
			out, err := c.caseDetail(ctx, tx, id)
			return opskit.Result{Body: out, Details: map[string]any{"assignee_id": to}}, err
		}})
}

func addNote(ctx context.Context, tx pgx.Tx, caseID, author uuid.UUID, body string) error {
	if body = strings.TrimSpace(body); body == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO identity.ops_case_notes (id, case_id, author_id, body) VALUES ($1, $2, $3, $4)`,
		uuid.Must(uuid.NewV7()), caseID, author, body)
	return opskit.CheckInvalid(err)
}

func (c *OpsCenter) caseDetail(ctx context.Context, q opskit.Querier, id uuid.UUID) (map[string]any, error) {
	out, err := opskit.Row(ctx, q, caseSQL+`WHERE c.id = $1`, id)
	if err != nil {
		return nil, err
	}
	out["notes"], err = opskit.Rows(ctx, q, `SELECT n.id, n.body, n.created_at, n.author_id, s.display_name AS author_name
		FROM identity.ops_case_notes n JOIN identity.staff_accounts s ON s.id = n.author_id WHERE n.case_id = $1 ORDER BY n.id LIMIT 500`, id)
	return out, err
}

// --- flags

const flagSQL = `SELECT f.key, f.scope_type, f.scope_id, f.value, f.updated_at, f.version, s.display_name AS updated_by_name
	FROM identity.ops_flags f JOIN identity.staff_accounts s ON s.id = f.updated_by `

func (c *OpsCenter) registerFlags(mux *http.ServeMux) {
	k := c.Kit
	state := func(prefix string) func(context.Context, *opskit.Request) (any, error) {
		return func(ctx context.Context, _ *opskit.Request) (any, error) {
			rows, err := opskit.Rows(ctx, k.Pool, flagSQL+`WHERE f.key LIKE $1 ORDER BY f.key, f.scope_type, f.scope_id LIMIT 2000`, prefix+"%")
			if err != nil {
				return nil, err
			}
			defs := []opsflag.Def{}
			for _, d := range opsflag.All() {
				if strings.HasPrefix(d.Key, prefix) {
					defs = append(defs, d)
				}
			}
			return map[string]any{"flags": defs, "overrides": rows}, nil
		}
	}
	k.Read(mux, "GET /ops/v1/config", "platform.config.read", state("platform."))
	k.Read(mux, "GET /ops/v1/ai/state", "ai.usage.read", state("ai."))

	// The approved flags (T3): the parameters an approver sees are the key
	// and its new value.
	approved := func(perm, ttype string) opskit.Op {
		return opskit.Op{Perm: perm, TargetType: ttype, TargetPath: "key", After: c.flagChanged,
			Params: func(r *opskit.Request) (map[string]any, error) {
				b, err := flagBody(r)
				return map[string]any{"key": r.PathValue("key"), "value": b.Value}, err
			},
			Tx: func(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
				return c.setFlag(ctx, tx, r, perm, r.PathValue("key"), false)
			}}
	}
	k.Write(mux, "POST /ops/v1/config/{key}", approved(opsflag.PermConfig, "config"))
	k.Write(mux, "POST /ops/v1/ai/policies/{key}", approved(opsflag.PermPolicy, "ai_policy"))

	direct := func(pattern, perm, prefix string, scoped bool) {
		k.Write(mux, pattern, opskit.Op{Perm: perm, TargetType: "flag", After: c.flagChanged,
			TargetID: func(r *opskit.Request) string { return prefix + r.PathValue("name") },
			Tx: func(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
				return c.setFlag(ctx, tx, r, perm, prefix+r.PathValue("name"), scoped)
			}})
	}
	direct("POST /ops/v1/ai/stop/{name}", opsflag.PermStop, "ai.feature.", false)
	direct("POST /ops/v1/ai/stop-all", opsflag.PermStop, "ai.enabled", false)
	direct("POST /ops/v1/ai/providers/{name}", opsflag.PermProvider, "ai.provider.", false)
	direct("POST /ops/v1/ai/budgets", opsflag.PermBudget, "ai.budget.monthly_tokens", true)
	direct("POST /ops/v1/ai/scopes/lens", "ai.lens.disable", "ai.feature.lens", true)
	direct("POST /ops/v1/ai/scopes/interpreter", "ai.interpreter.disable", "ai.feature.interpreter", true)
	direct("POST /ops/v1/ai/scopes/voice_memory", "ai.voicememory.disable", "ai.feature.voice_memory", true)
}

func (c *OpsCenter) flagChanged(*opskit.Request) {
	if c.Flags != nil {
		c.Flags.Reset()
	}
}

type flagRequest struct {
	Value     any    `json:"value"` // null removes the override
	ScopeType string `json:"scope_type"`
	ScopeID   string `json:"scope_id"`
}

func flagBody(r *opskit.Request) (flagRequest, error) {
	var b flagRequest
	err := r.Decode(&b)
	if b.ScopeType == "" {
		b.ScopeType = "global"
	}
	return b, err
}

// setFlag writes (or with value null removes) one override. perm must be
// the one the catalogue names for that flag and scope.
func (c *OpsCenter) setFlag(ctx context.Context, tx pgx.Tx, r *opskit.Request, perm, key string, scoped bool) (opskit.Result, error) {
	none := opskit.Result{}
	b, err := flagBody(r)
	if err != nil {
		return none, err
	}
	d, ok := opsflag.Lookup(key)
	if !ok {
		return none, opskit.ErrNotFound
	}
	need := d.Perm
	if b.ScopeType != "global" {
		need = d.ScopedPerm
		id, err := uuid.Parse(b.ScopeID)
		if err != nil {
			return none, opskit.ErrInvalid
		}
		b.ScopeID = id.String()
	} else if b.ScopeID != "" {
		return none, opskit.ErrInvalid
	}
	if need != perm || !d.ValidScope(b.ScopeType) || (b.ScopeType != "global" && !scoped) {
		return none, opskit.ErrInvalid
	}
	var old *string
	if err := tx.QueryRow(ctx, `SELECT value::text FROM identity.ops_flags WHERE key = $1 AND scope_type = $2 AND scope_id = $3 FOR UPDATE`,
		key, b.ScopeType, b.ScopeID).Scan(&old); err != nil && err != pgx.ErrNoRows {
		return none, err
	}
	details := map[string]any{"key": key, "scope_type": b.ScopeType, "scope_id": b.ScopeID, "from": old, "to": b.Value}
	if b.Value == nil {
		_, err = tx.Exec(ctx, `DELETE FROM identity.ops_flags WHERE key = $1 AND scope_type = $2 AND scope_id = $3`, key, b.ScopeType, b.ScopeID)
		return opskit.Result{Details: details}, err
	}
	v, ok := d.Encode(b.Value)
	if !ok {
		return none, opskit.ErrInvalid
	}
	_, err = tx.Exec(ctx, `INSERT INTO identity.ops_flags (key, scope_type, scope_id, value, updated_by) VALUES ($1, $2, $3, $4::jsonb, $5)
		ON CONFLICT (key, scope_type, scope_id) DO UPDATE SET value = excluded.value, updated_by = excluded.updated_by,
			updated_at = now(), version = identity.ops_flags.version + 1`, key, b.ScopeType, b.ScopeID, string(v), r.P.Claims.StaffID)
	return opskit.Result{Details: details}, err
}

// handleInternalFlags answers every override to the services that obey them.
func (c *OpsCenter) handleInternalFlags() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rows, err := opskit.Rows(r.Context(), c.Kit.Pool, `SELECT key, scope_type, scope_id, value FROM identity.ops_flags ORDER BY key LIMIT 10000`)
		if err != nil {
			obs.Logf(r.Context(), "ops flags: %v", err)
			writeError(w, http.StatusInternalServerError, "internal", "internal error")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"flags": rows})
	})
}

// OpsFlags reads Identity's own global flags, cached for a few seconds. A
// read error keeps the last known values: a flag is a switch, not a guard.
type OpsFlags struct{ kit *opskit.FlagCache }

// NewOpsFlags reads the flags from the kit's pool.
func NewOpsFlags(k *opskit.Kit) *OpsFlags {
	return &OpsFlags{kit: &opskit.FlagCache{Load: func(ctx context.Context) ([]opskit.Flag, error) {
		rows, err := k.Pool.Query(ctx, `SELECT key, scope_type, scope_id, value FROM identity.ops_flags WHERE key LIKE 'platform.%'`)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowToStructByPos[opskit.Flag])
	}}}
}

// Reset reads the flags again at the next use.
func (f *OpsFlags) Reset() { f.kit.Reset() }

// gate answers 503 feature_disabled while the flag is off; a nil f never does.
func (f *OpsFlags) gate(key string, next http.Handler) http.Handler {
	if f == nil {
		return next
	}
	return f.kit.Gate(key, next)
}

// ServiceCalls reaches the ops internal routes of the owning services with
// each service's own key (reconciler lookups, audit export).
type ServiceCalls struct {
	Keys   map[string]string
	URLs   map[string]string
	Client *http.Client
}

func (s *ServiceCalls) get(ctx context.Context, service, path string, out any) error {
	base, key := s.URLs[service], s.Keys[service]
	if base == "" || key == "" {
		return opskit.Errorf(http.StatusServiceUnavailable, "service_unavailable", "the service is not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Glitch-Internal-Key", key)
	res, err := s.Client.Do(req)
	if err != nil {
		return opskit.Errorf(http.StatusServiceUnavailable, "service_unavailable", "the service did not answer")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return opskit.Errorf(http.StatusServiceUnavailable, "service_unavailable", "the service refused")
	}
	return json.NewDecoder(http.MaxBytesReader(nil, res.Body, 32<<20)).Decode(out)
}

// Audit is OpsCenter.RemoteAudit.
func (s *ServiceCalls) Audit(ctx context.Context, service string, from, to time.Time) ([]map[string]any, error) {
	var out struct {
		Items []map[string]any `json:"items"`
	}
	q := url.Values{"from": {from.Format(time.RFC3339)}, "to": {to.Format(time.RFC3339)}}
	err := s.get(ctx, service, "/internal/v1/ops/audit/export?"+q.Encode(), &out)
	return out.Items, err
}

// Lookup asks one service who executed an approval (opsapprovals.ExecutionLookup).
func (s *ServiceCalls) Lookup(service string) ServiceLookup { return ServiceLookup{s, service} }

// ServiceLookup is opsapprovals.ExecutionLookup over HTTP.
type ServiceLookup struct {
	calls   *ServiceCalls
	service string
}

// Execution finds the audit row of an approval in the owning service.
func (l ServiceLookup) Execution(ctx context.Context, id uuid.UUID) (uuid.UUID, bool, error) {
	var out struct {
		Found   bool      `json:"found"`
		AuditID uuid.UUID `json:"audit_id"`
	}
	err := l.calls.get(ctx, l.service, "/internal/v1/ops/audit/by-approval/"+id.String(), &out)
	return out.AuditID, out.Found, err
}

// Off reports whether a switch is off.
func (f *OpsFlags) Off(ctx context.Context, key string) bool { return f != nil && f.kit.Off(ctx, key) }
