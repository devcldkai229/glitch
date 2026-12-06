// Package simnet returns money (GL-ADR-058): the simulated card network
// refunds a card payment at once; a PayOS payment is refunded through the
// local PayOS mock (PayOS has no public refund API, so a real merchant
// would refund by bank transfer and record it here as an operator refund).
package simnet

import (
	"context"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/payos"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"
)

// Refunder implements ports.Refunder.
type Refunder struct {
	PayOS *payos.Client // nil: PayOS refunds are unavailable
	// PayOSManual: real PayOS (no refund API). PayOS refunds go straight to
	// FAILED/MANUAL_REQUIRED for an operator bank transfer (DRIFT-26).
	PayOSManual bool
}

var _ ports.Refunder = Refunder{}

// Refund implements ports.Refunder (idempotent on refundID).
func (r Refunder) Refund(ctx context.Context, method string, orderCode *int64, refundID uuid.UUID, amount int64) (string, error) {
	switch method {
	case payment.MethodCard:
		return "simnet-" + refundID.String(), nil
	case payment.MethodPayOS:
		if r.PayOSManual {
			return "", ports.ErrManualRefund
		}
		if r.PayOS == nil || orderCode == nil {
			return "", ports.ErrUnavailable
		}
		return r.PayOS.Refund(ctx, *orderCode, refundID, amount)
	}
	return "", ports.ErrUnavailable
}
