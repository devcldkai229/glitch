package httpapi

import (
	"encoding/base64"
	"fmt"
	"hash/fnv"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/billing"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/entitlements"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/manage"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/paymentsim"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/quota"
	"github.com/devcldkai229/glitch/services/subscription/internal/auth"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------ helpers

func unavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
}

func principal(w http.ResponseWriter, r *http.Request) (billing.Principal, bool) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
		return billing.Principal{}, false
	}
	return billing.Principal{Issuer: p.Issuer, Subject: p.Subject}, true
}

func pathUUID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", name+" must be a UUID")
		return uuid.Nil, false
	}
	return id, true
}

// ifMatch reads a numeric If-Match (quoted or bare); required for commands.
func ifMatch(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := strings.Trim(strings.TrimPrefix(strings.TrimSpace(r.Header.Get("If-Match")), "W/"), `"`)
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		writeError(w, http.StatusPreconditionRequired, "PRECONDITION_REQUIRED", "If-Match with the subscription version is required")
		return 0, false
	}
	return v, true
}

func limitParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return 0, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 50 {
		writeError(w, http.StatusBadRequest, "invalid_input", "limit must be 0..50")
		return 0, false
	}
	return n, true
}

// Opaque keyset cursors: base64url("<unix-nanos>.<uuid>").
func encodeCursor(t time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d.%s", t.UnixNano(), id)))
}

func decodeCursor(s string) (time.Time, uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	ts, id, ok := strings.Cut(string(raw), ".")
	if !ok {
		return time.Time{}, uuid.Nil, fmt.Errorf("bad cursor")
	}
	n, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	uid, err := uuid.Parse(id)
	return time.Unix(0, n).UTC(), uid, err
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func tsPtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return ts(*t)
}

func subscriberQuery(w http.ResponseWriter, r *http.Request) (string, uuid.UUID, bool) {
	t := r.URL.Query().Get("subscriber_type")
	if t != "USER" && t != "COMMUNITY" {
		writeError(w, http.StatusBadRequest, "invalid_input", "subscriber_type must be USER or COMMUNITY")
		return "", uuid.Nil, false
	}
	raw := r.URL.Query().Get("subscriber_id")
	if raw == "" && t == "USER" {
		return t, uuid.Nil, true // the caller
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "subscriber_id must be a UUID")
		return "", uuid.Nil, false
	}
	return t, id, true
}

// -------------------------------------------------------------------- JSON

func planJSON(p ports.CatalogPlan) map[string]any {
	ents := make([]map[string]any, 0, len(p.Entitlements))
	for _, e := range p.Entitlements {
		ents = append(ents, map[string]any{"feature": e.FeatureKey, "enabled": e.Enabled, "limit": e.QuotaLimit, "period": e.QuotaPeriod})
	}
	return map[string]any{
		"code": p.Code, "name": p.Name, "scope": p.Scope, "tier_rank": p.TierRank, "billing_period": p.BillingPeriod,
		"price_minor": p.PriceMinor, "currency": p.Currency, "trial_days": p.TrialDays, "entitlements": ents,
	}
}

func invoiceJSON(i ports.Invoice, withLines bool) map[string]any {
	out := map[string]any{
		"id": i.ID.String(), "subscription_id": i.SubscriptionID.String(), "number": i.Number, "status": i.Status,
		"period_start": ts(i.PeriodStart), "period_end": ts(i.PeriodEnd), "subtotal_minor": i.SubtotalMinor,
		"tax_minor": i.TaxMinor, "total_minor": i.TotalMinor, "currency": i.Currency,
		"issued_at": tsPtr(i.IssuedAt), "due_at": tsPtr(i.DueAt), "paid_at": tsPtr(i.PaidAt), "version": i.Version,
	}
	if withLines {
		lines := make([]map[string]any, 0, len(i.Lines))
		for _, l := range i.Lines {
			lines = append(lines, map[string]any{"feature": l.FeatureKey, "description": l.Description,
				"quantity": l.Quantity, "unit_price_minor": l.UnitPriceMinor, "amount_minor": l.AmountMinor})
		}
		out["lines"] = lines
	}
	return out
}

func subscriptionJSON(st ports.SubState) map[string]any {
	s := st.Sub
	out := map[string]any{
		"id": s.ID.String(), "subscriber_type": string(s.SubscriberType), "subscriber_id": s.SubscriberID.String(),
		"status": string(s.Status), "plan": planJSON(st.Plan), "started_at": ts(s.StartedAt),
		"current_period_start": ts(s.CurrentPeriodStart), "current_period_end": ts(s.CurrentPeriodEnd),
		"trial_end": tsPtr(s.TrialEnd), "grace_until": tsPtr(s.GraceUntil), "cancel_at_period_end": s.CancelAtPeriodEnd,
		"canceled_at": tsPtr(s.CanceledAt), "next_transition_at": tsPtr(s.NextTransitionAt), "version": s.Version,
		"scheduled_plan": nil, "open_invoice": nil,
	}
	if st.ScheduledPlan != nil {
		out["scheduled_plan"] = planJSON(*st.ScheduledPlan)
	}
	if st.OpenInvoice != nil {
		out["open_invoice"] = invoiceJSON(*st.OpenInvoice, false)
	}
	return out
}

func entitlementsJSON(e entitlements.Result) map[string]any {
	features := make(map[string]any, len(e.Features))
	for k, f := range e.Features {
		features[k] = map[string]any{"allowed": f.Allowed, "limit": f.Limit}
	}
	return map[string]any{"features": features, "policy_version": e.PolicyVersion, "source": e.Source}
}

func usageJSON(ps []ports.UsagePeriod) []map[string]any {
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, map[string]any{"feature": p.FeatureKey, "consumed": p.Consumed, "reserved": p.Reserved,
			"limit": p.HardLimit, "period_start": ts(p.PeriodStart), "period_end": ts(p.PeriodEnd)})
	}
	return out
}

func reservationJSON(r ports.Reservation) map[string]any {
	return map[string]any{
		"operation_key": r.OperationKey.String(), "state": r.State, "units": r.Units, "feature": r.FeatureKey,
		"leased_until": tsPtr(r.LeasedUntil), "consumed": r.Consumed, "reserved": r.Reserved, "limit": r.HardLimit,
		"replayed": r.Replayed,
	}
}

func writeSubscription(w http.ResponseWriter, status int, st ports.SubState) {
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(st.Sub.Version, 10)))
	writeJSON(w, status, subscriptionJSON(st))
}

// ---------------------------------------------------------------- handlers

// GET /v1/plans?scope= (#1, public, cacheable)
func handlePlans(h *billing.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		plans, err := h.Plans(r.Context(), r.URL.Query().Get("scope"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		// Weak validator over scope + every plan/version: any catalogue edit bumps a plan version.
		h := fnv.New64a()
		_, _ = h.Write([]byte(r.URL.Query().Get("scope")))
		items := make([]map[string]any, 0, len(plans))
		for _, p := range plans {
			items = append(items, planJSON(p))
			_, _ = fmt.Fprintf(h, "|%s:%s:%d", p.Code, p.VersionID, p.Version)
		}
		tag := strconv.Quote(fmt.Sprintf("plans-%x", h.Sum64()))
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", tag)
		w.Header().Set("Cache-Control", "public, max-age=300")
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func writeOverview(w http.ResponseWriter, o billing.Overview) {
	var current any
	if o.Current != nil {
		current = subscriptionJSON(*o.Current)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"subscriber_type": o.SubscriberType, "subscriber_id": o.SubscriberID.String(),
		"subscription": current, "plan": planJSON(o.Plan), "entitlements": entitlementsJSON(o.Entitlements),
		"usage": usageJSON(o.Usage), "usage_period_start": ts(o.PeriodStart), "usage_period_end": ts(o.PeriodEnd),
	})
}

// GET /v1/me/billing (#2)
func handleMyBilling(h *billing.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		o, err := h.Billing(r.Context(), p, "USER", uuid.Nil)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeOverview(w, o)
	}
}

// GET /v1/communities/{id}/billing (#3)
func handleCommunityBilling(h *billing.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id, ok := pathUUID(w, r, "id")
		if !ok {
			return
		}
		o, err := h.Billing(r.Context(), p, "COMMUNITY", id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeOverview(w, o)
	}
}

// POST /v1/subscriptions + Idempotency-Key (#4) → 201 (200 on replay)
func handleSubscribe(h *manage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		key, err := uuid.Parse(r.Header.Get("Idempotency-Key"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "Idempotency-Key header (UUID) is required")
			return
		}
		var body struct {
			SubscriberType string `json:"subscriber_type"`
			SubscriberID   string `json:"subscriber_id"`
			PlanCode       string `json:"plan_code"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		sid, err := uuid.Parse(body.SubscriberID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "subscriber_id must be a UUID")
			return
		}
		st, created, err := h.Subscribe(r.Context(), manage.SubscribeInput{
			Issuer: p.Issuer, Subject: p.Subject, SubscriberType: body.SubscriberType, SubscriberID: sid,
			PlanCode: body.PlanCode, IdempotencyKey: key,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		status := http.StatusCreated
		if !created {
			status = http.StatusOK
		}
		writeSubscription(w, status, st)
	}
}

func commandInput(w http.ResponseWriter, r *http.Request) (manage.CommandInput, bool) {
	p, ok := principal(w, r)
	if !ok {
		return manage.CommandInput{}, false
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return manage.CommandInput{}, false
	}
	v, ok := ifMatch(w, r)
	if !ok {
		return manage.CommandInput{}, false
	}
	return manage.CommandInput{Issuer: p.Issuer, Subject: p.Subject, SubscriptionID: id, ExpectedVersion: v}, true
}

// POST /v1/subscriptions/{id}/change-plan {plan_code} + If-Match (#5)
func handleChangePlan(h *manage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		in, ok := commandInput(w, r)
		if !ok {
			return
		}
		var body struct {
			PlanCode string `json:"plan_code"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		st, err := h.ChangePlan(r.Context(), manage.ChangePlanInput{CommandInput: in, PlanCode: body.PlanCode})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeSubscription(w, http.StatusOK, st)
	}
}

// POST /v1/subscriptions/{id}/cancel {at_period_end} + If-Match (#6)
func handleCancel(h *manage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		in, ok := commandInput(w, r)
		if !ok {
			return
		}
		body := struct {
			AtPeriodEnd *bool `json:"at_period_end"`
		}{}
		if r.ContentLength != 0 && !decodeJSON(w, r, &body) {
			return
		}
		atEnd := true // FR-101 default: keep access until the end of the paid period
		if body.AtPeriodEnd != nil {
			atEnd = *body.AtPeriodEnd
		}
		st, err := h.Cancel(r.Context(), manage.CancelInput{CommandInput: in, AtPeriodEnd: atEnd})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeSubscription(w, http.StatusOK, st)
	}
}

// POST /v1/subscriptions/{id}/resume + If-Match (#7)
func handleResume(h *manage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		in, ok := commandInput(w, r)
		if !ok {
			return
		}
		st, err := h.Resume(r.Context(), in)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeSubscription(w, http.StatusOK, st)
	}
}

// GET /v1/subscriptions/{id}/transitions?cursor=&limit= (#8)
func handleTransitions(h *billing.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id, ok := pathUUID(w, r, "id")
		if !ok {
			return
		}
		limit, ok := limitParam(w, r)
		if !ok {
			return
		}
		var after *ports.TransitionCursor
		if c := r.URL.Query().Get("cursor"); c != "" {
			t, cid, err := decodeCursor(c)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid cursor")
				return
			}
			after = &ports.TransitionCursor{EffectiveAt: t, ID: cid}
		}
		items, err := h.Transitions(r.Context(), p, id, after, limit)
		if err != nil {
			writeAppError(w, err)
			return
		}
		out := make([]map[string]any, 0, len(items))
		for _, t := range items {
			var actor any
			if t.ActorUserID != nil {
				actor = t.ActorUserID.String()
			}
			out = append(out, map[string]any{"id": t.ID.String(), "from_status": t.FromStatus, "to_status": t.ToStatus,
				"cause": t.Cause, "effective_at": ts(t.EffectiveAt), "actor_id": actor})
		}
		var next any
		if n := len(items); n > 0 && (limit == 0 && n == 20 || n == limit) {
			next = encodeCursor(items[n-1].EffectiveAt, items[n-1].ID)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": out, "next_cursor": next})
	}
}

// GET /v1/invoices?subscriber_type=&subscriber_id=&cursor=&limit= (#9)
func handleInvoices(h *billing.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		st, sid, ok := subscriberQuery(w, r)
		if !ok {
			return
		}
		limit, ok := limitParam(w, r)
		if !ok {
			return
		}
		var after *ports.InvoiceCursor
		if c := r.URL.Query().Get("cursor"); c != "" {
			t, cid, err := decodeCursor(c)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid cursor")
				return
			}
			after = &ports.InvoiceCursor{IssuedAt: t, ID: cid}
		}
		items, err := h.Invoices(r.Context(), p, st, sid, after, limit)
		if err != nil {
			writeAppError(w, err)
			return
		}
		out := make([]map[string]any, 0, len(items))
		for _, i := range items {
			out = append(out, invoiceJSON(i, false))
		}
		var next any
		if n := len(items); n > 0 && items[n-1].IssuedAt != nil && (limit == 0 && n == 20 || n == limit) {
			next = encodeCursor(*items[n-1].IssuedAt, items[n-1].ID)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": out, "next_cursor": next})
	}
}

// GET /v1/invoices/{id} (#10)
func handleInvoice(h *billing.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id, ok := pathUUID(w, r, "id")
		if !ok {
			return
		}
		inv, err := h.Invoice(r.Context(), p, id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, invoiceJSON(inv, true))
	}
}

// GET /v1/usage?subscriber_type=&subscriber_id=&feature= (#11)
func handleUsage(h *billing.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		st, sid, ok := subscriberQuery(w, r)
		if !ok {
			return
		}
		u, err := h.UsageFor(r.Context(), p, st, sid, r.URL.Query().Get("feature"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"period_start": ts(u.PeriodStart), "reset_at": ts(u.ResetAt), "items": usageJSON(u.Periods)})
	}
}

// POST /v1/dev/payment-simulator/invoices/{id} {outcome, event_key} (#12)
func handlePaymentSim(h *paymentsim.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil || !h.Enabled {
			writeAppError(w, apperrors.ErrDisabled) // indistinguishable from an unknown route
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id, ok := pathUUID(w, r, "id")
		if !ok {
			return
		}
		var body struct {
			Outcome  string `json:"outcome"`
			EventKey string `json:"event_key"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		key, err := uuid.Parse(body.EventKey)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "event_key must be a UUID")
			return
		}
		res, err := h.Handle(r.Context(), paymentsim.Input{Issuer: p.Issuer, Subject: p.Subject, InvoiceID: id, EventKey: key, Outcome: body.Outcome})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"invoice": invoiceJSON(res.Invoice, false), "subscription": subscriptionJSON(res.State), "duplicate": res.Duplicate,
		})
	}
}

// POST /internal/v1/entitlements/resolve {subscriber_type, subscriber_id, features} (#13)
func handleResolve(h *entitlements.Resolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		var body struct {
			SubscriberType string   `json:"subscriber_type"`
			SubscriberID   string   `json:"subscriber_id"`
			Features       []string `json:"features"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		sid, err := uuid.Parse(body.SubscriberID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "subscriber_id must be a UUID")
			return
		}
		res, err := h.Resolve(r.Context(), body.SubscriberType, sid, body.Features)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, entitlementsJSON(res))
	}
}

// POST /internal/v1/quota/reserve {operation_key, subscriber_type, subscriber_id, feature, units, lease_seconds} (#14)
func handleReserve(h *quota.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		var body struct {
			OperationKey   string `json:"operation_key"`
			SubscriberType string `json:"subscriber_type"`
			SubscriberID   string `json:"subscriber_id"`
			Feature        string `json:"feature"`
			Units          int64  `json:"units"`
			LeaseSeconds   int64  `json:"lease_seconds"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		key, err1 := uuid.Parse(body.OperationKey)
		sid, err2 := uuid.Parse(body.SubscriberID)
		if err1 != nil || err2 != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "operation_key and subscriber_id must be UUIDs")
			return
		}
		res, err := h.Reserve(r.Context(), quota.ReserveInput{OperationKey: key, SubscriberType: body.SubscriberType,
			SubscriberID: sid, FeatureKey: body.Feature, Units: body.Units, Lease: time.Duration(body.LeaseSeconds) * time.Second})
		if err != nil {
			writeAppError(w, err)
			return
		}
		status := http.StatusCreated
		if res.Replayed {
			status = http.StatusOK
		}
		writeJSON(w, status, reservationJSON(res))
	}
}

// POST /internal/v1/quota/{key}/commit {units_actual} (#15)
func handleCommit(h *quota.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		key, ok := pathUUID(w, r, "key")
		if !ok {
			return
		}
		var body struct {
			UnitsActual int64 `json:"units_actual"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		res, err := h.Commit(r.Context(), key, body.UnitsActual)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, reservationJSON(res))
	}
}

// POST /internal/v1/quota/{key}/release (#16)
func handleRelease(h *quota.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		key, ok := pathUUID(w, r, "key")
		if !ok {
			return
		}
		res, err := h.Release(r.Context(), key)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, reservationJSON(res))
	}
}
