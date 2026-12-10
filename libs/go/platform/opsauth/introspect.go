package opsauth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Decision is Identity's current answer for (session, permission). For
// writes it, not the token, decides.
type Decision struct {
	Active        bool       `json:"active"`
	Allowed       bool       `json:"allowed"`
	DeniedReason  string     `json:"denied_reason,omitempty"`
	StaffID       uuid.UUID  `json:"staff_id"`
	Roles         []string   `json:"roles"`
	PolicyVersion int        `json:"policy_version"`
	MFAAt         int64      `json:"mfa_at"`
	LinkedUserID  *uuid.UUID `json:"linked_user_id"`
}

// Denied reasons answered by Identity.
const (
	DeniedSessionInactive  = "session_inactive"
	DeniedStaffInactive    = "staff_inactive"
	DeniedPermission       = "permission_denied"
	DeniedSubjectMismatch  = "sub_mismatch"
	DeniedStepUp           = "step_up_required"
	DeniedReasonMissing    = "reason_required"
	DeniedIdempotencyKey   = "idempotency_key_required"
	DeniedPolicyOutdated   = "policy_outdated"
	DeniedApprovalRequired = "approval_required"
	DeniedSelfAction       = "self_action"
	DeniedApprovalInvalid  = "approval_invalid"
	DeniedInvalidHeader    = "invalid_header"
)

// IntrospectRequest is the body of POST /internal/v1/ops/introspect.
type IntrospectRequest struct {
	SessionID  uuid.UUID `json:"sid"`
	StaffID    uuid.UUID `json:"sub"`
	Permission string    `json:"permission"`
}

// Introspector answers whether a session may use a permission now.
// Implementations return ErrUnavailable when they cannot answer.
type Introspector interface {
	Introspect(ctx context.Context, in IntrospectRequest) (Decision, error)
}

// HTTPIntrospector calls Identity.
type HTTPIntrospector struct {
	URL         string // http://identity:8081/internal/v1/ops/introspect
	InternalKey string
	Client      *http.Client // default: 2s timeout
}

// Introspect implements Introspector.
func (h *HTTPIntrospector) Introspect(ctx context.Context, in IntrospectRequest) (Decision, error) {
	if h.URL == "" || h.InternalKey == "" {
		return Decision{}, ErrUnavailable
	}
	c := h.Client
	if c == nil {
		c = &http.Client{Timeout: 2 * time.Second}
	}
	body, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, bytes.NewReader(body))
	if err != nil {
		return Decision{}, ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", h.InternalKey)
	start := time.Now()
	resp, err := c.Do(req)
	introspectDuration.Observe(time.Since(start).Seconds())
	if err != nil {
		introspectCalls.WithLabelValues("unavailable").Inc()
		return Decision{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		introspectCalls.WithLabelValues("unavailable").Inc()
		return Decision{}, fmt.Errorf("%w: introspect status %d", ErrUnavailable, resp.StatusCode)
	}
	var d Decision
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&d); err != nil {
		introspectCalls.WithLabelValues("unavailable").Inc()
		return Decision{}, fmt.Errorf("%w: decode: %v", ErrUnavailable, err)
	}
	if d.Allowed {
		introspectCalls.WithLabelValues("allowed").Inc()
	} else {
		introspectCalls.WithLabelValues("denied").Inc()
	}
	return d, nil
}

// CachedIntrospector keeps answers for at most TTL (default and maximum
// 10s, contracts/ops/ops-auth.md). Errors are never cached.
type CachedIntrospector struct {
	Inner Introspector
	TTL   time.Duration
	Now   func() time.Time

	mu      sync.Mutex
	entries map[IntrospectRequest]cached
}

type cached struct {
	d  Decision
	at time.Time
}

// Introspect implements Introspector.
func (c *CachedIntrospector) Introspect(ctx context.Context, in IntrospectRequest) (Decision, error) {
	ttl := c.TTL
	if ttl <= 0 || ttl > 10*time.Second {
		ttl = 10 * time.Second
	}
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	c.mu.Lock()
	if e, ok := c.entries[in]; ok && now().Sub(e.at) < ttl {
		c.mu.Unlock()
		return e.d, nil
	}
	c.mu.Unlock()
	d, err := c.Inner.Introspect(ctx, in)
	if err != nil {
		return Decision{}, err
	}
	c.mu.Lock()
	if c.entries == nil || len(c.entries) > 10_000 {
		c.entries = map[IntrospectRequest]cached{}
	}
	c.entries[in] = cached{d: d, at: now()}
	c.mu.Unlock()
	return d, nil
}
