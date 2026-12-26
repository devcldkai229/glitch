package opsauth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// ParamsHash is the lowercase hex SHA-256 of the canonical JSON of params
// (contracts/ops/ops-approvals.md): object keys sorted, no insignificant
// whitespace, numbers kept as written. Requester and executor compute it
// from the request itself, never from a client-sent hash.
func ParamsHash(params any) (string, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return "", err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "", err
	}
	canon, err := json.Marshal(v) // maps marshal with sorted keys
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canon)
	return hex.EncodeToString(sum[:]), nil
}

// Claim is the binding a service checks when it executes an approved action.
type Claim struct {
	Service     string    `json:"service"`
	Action      string    `json:"action"`
	TargetRef   string    `json:"target_ref"`
	ParamsHash  string    `json:"params_hash"`
	RequesterID uuid.UUID `json:"requester_id"`
}

// Claimed is Identity's answer to a successful claim.
type Claimed struct {
	ID         uuid.UUID  `json:"id"`
	ReasonCode string     `json:"reason_code"`
	ReasonNote string     `json:"reason_note"`
	CaseID     *uuid.UUID `json:"case_id"`
	ApproverID uuid.UUID  `json:"approver_id"`
}

// Approval claim failures.
var (
	// ErrApprovalInvalid: mismatch, not approved, used or expired (409).
	ErrApprovalInvalid = errors.New("opsauth: approval invalid")
)

// Approvals claims and completes approvals.
type Approvals interface {
	Claim(ctx context.Context, id uuid.UUID, c Claim) (Claimed, error)
	Complete(ctx context.Context, id uuid.UUID, executed bool, auditID uuid.UUID) error
}

// HTTPApprovals calls Identity's internal approval routes.
type HTTPApprovals struct {
	Service     string // the claiming service, e.g. "payment"
	BaseURL     string // http://identity:8081
	InternalKey string
	Client      *http.Client // default: 3s timeout
}

// Claim implements Approvals.
func (h *HTTPApprovals) Claim(ctx context.Context, id uuid.UUID, c Claim) (Claimed, error) {
	var out Claimed
	status, err := h.post(ctx, "/internal/v1/ops/approvals/"+id.String()+"/claim", c, &out)
	if err != nil {
		return Claimed{}, err
	}
	switch status {
	case http.StatusOK:
		return out, nil
	case http.StatusConflict, http.StatusNotFound:
		return Claimed{}, ErrApprovalInvalid
	}
	return Claimed{}, fmt.Errorf("%w: claim status %d", ErrUnavailable, status)
}

// Complete implements Approvals.
func (h *HTTPApprovals) Complete(ctx context.Context, id uuid.UUID, executed bool, auditID uuid.UUID) error {
	outcome := "EXECUTION_FAILED"
	if executed {
		outcome = "EXECUTED"
	}
	status, err := h.post(ctx, "/internal/v1/ops/approvals/"+id.String()+"/complete",
		map[string]any{"service": h.Service, "outcome": outcome, "audit_id": auditID}, nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("%w: complete status %d", ErrUnavailable, status)
	}
	return nil
}

func (h *HTTPApprovals) post(ctx context.Context, path string, body, out any) (int, error) {
	if h.BaseURL == "" || h.InternalKey == "" {
		return 0, ErrUnavailable
	}
	c := h.Client
	if c == nil {
		c = &http.Client{Timeout: 3 * time.Second}
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.BaseURL+path, bytes.NewReader(raw))
	if err != nil {
		return 0, ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", h.InternalKey)
	resp, err := c.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if out != nil && resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(out); err != nil {
			return 0, fmt.Errorf("%w: decode: %v", ErrUnavailable, err)
		}
	}
	return resp.StatusCode, nil
}
