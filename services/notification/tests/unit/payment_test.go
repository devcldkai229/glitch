package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/application/fanout"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
)

// Payment events (GL-ADR-058) reach the payer as one PAYMENT row each, even
// with in-app notifications off (transactional): a PayOS payment that
// succeeded, a refund, a delayed refund, a PayOS failure. A late success
// (its refund is announced) and a refused card (answered on screen) are not;
// redelivery inserts nothing new; a payload without ids is poison.
func TestPaymentNotifiesPayer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	payer := id()
	store := &memStore{rows: map[string]ports.NewNotification{}, changed: map[uuid.UUID]*string{},
		prefs: []preference.Preference{{UserID: payer, ScopeType: preference.ScopeGlobal, DeliverInApp: false}}}
	now := time.Now().UTC()
	h := &fanout.Handler{Store: store, Prefs: store, Community: &communityclient.Memory{}, Blocks: &identityclient.MemoryBlocks{},
		Now: func() time.Time { return now }}
	pay := func(eventType string, extra map[string]any) (fanout.Result, error) {
		p := map[string]any{"intent_id": id(), "payer_id": payer, "purpose": "TOPUP", "method": "PAYOS", "amount_minor": 50000, "currency": "VND"}
		for k, v := range extra {
			p[k] = v
		}
		return h.Handle(ctx, envelope(t, eventType, p))
	}

	for _, c := range []struct {
		event string
		extra map[string]any
		rows  int
	}{
		{"payment.succeeded", nil, 1},
		{"payment.refunded", map[string]any{"refund": map[string]any{"reason": "LATE_PAYMENT", "state": "SUCCEEDED"}}, 1},
		{"payment.refund_failed", map[string]any{"refund": map[string]any{"reason": "SAGA_COMPENSATION", "state": "FAILED"}}, 1},
		{"payment.failed", map[string]any{"failure_code": "LINK_NOT_CREATED"}, 1},
		{"payment.succeeded", map[string]any{"late": true}, 0},
		{"payment.failed", map[string]any{"method": "CARD", "failure_code": "CARD_DECLINED"}, 0},
	} {
		res, err := pay(c.event, c.extra)
		if err != nil || len(res.Inserted) != c.rows {
			t.Fatalf("%s %v: %+v %v", c.event, c.extra, res, err)
		}
	}
	if len(store.rows) != 4 {
		t.Fatalf("four payment rows: %d", len(store.rows))
	}
	for _, r := range store.rows {
		if r.Type != notification.TypePayment || r.RecipientID != payer || *r.ObjectType != "payment" || r.BodyPreview == nil {
			t.Fatalf("row shape: %+v", r)
		}
		var preview map[string]any
		if err := json.Unmarshal([]byte(*r.BodyPreview), &preview); err != nil || preview["purpose"] != "TOPUP" {
			t.Fatalf("preview: %s %v", *r.BodyPreview, err)
		}
	}

	env := envelope(t, "payment.refunded", map[string]any{"intent_id": id(), "payer_id": payer, "amount_minor": 1000})
	_, _ = h.Handle(ctx, env)
	before := len(store.rows)
	if res, err := h.Handle(ctx, env); err != nil || len(res.Inserted) != 0 || len(store.rows) != before {
		t.Fatalf("redelivery inserts nothing: %+v %v", res, err)
	}
	if _, err := h.Handle(ctx, envelope(t, "payment.succeeded", map[string]any{"amount_minor": 1})); !errors.Is(err, fanout.ErrPoison) {
		t.Fatalf("missing ids is poison: %v", err)
	}
}
