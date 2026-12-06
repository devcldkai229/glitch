package unit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/simnet"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"
)

func TestCardRules(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	ok := payment.CardInput{Number: "5555 5555 5555 4444", CVC: "123", Name: "Tran Thi B", Expiry: "12/26"}
	c, err := payment.CheckCard(ok, now)
	if err != nil || c.Brand != "MASTERCARD" || c.Last4 != "4444" {
		t.Fatalf("valid card: %+v %v", c, err)
	}
	for name, in := range map[string]payment.CardInput{
		"luhn":   {Number: "4242424242424241", CVC: "123", Name: "A B", Expiry: "12/30"},
		"cvc":    {Number: "4242424242424242", CVC: "12", Name: "A B", Expiry: "12/30"},
		"name":   {Number: "4242424242424242", CVC: "123", Name: "A1", Expiry: "12/30"},
		"format": {Number: "4242424242424242", CVC: "123", Name: "A B", Expiry: "13/30"},
	} {
		if _, err := payment.CheckCard(in, now); !errors.Is(err, payment.ErrCard) {
			t.Fatalf("%s: want ErrCard, got %v", name, err)
		}
	}
	if _, err := payment.CheckCard(payment.CardInput{Number: "4242424242424242", CVC: "123", Name: "A B", Expiry: "11/26"}, now); !errors.Is(err, payment.ErrExpired) {
		t.Fatalf("expired: %v", err)
	}
}

func TestStateMachine(t *testing.T) {
	for _, c := range []struct {
		from, to string
		ok       bool
	}{
		{payment.StatePending, payment.StateSucceeded, true},
		{payment.StatePending, payment.StateExpired, true},
		{payment.StateSucceeded, payment.StateRefunded, true},
		{payment.StateSucceeded, payment.StateFailed, false},
		{payment.StateFailed, payment.StateSucceeded, false},
		{payment.StateRefunded, payment.StateSucceeded, false},
		// Provider truth wins (GL-ADR-058): a payment confirmed after a local close.
		{payment.StateCancelled, payment.StateSucceeded, true},
		{payment.StateExpired, payment.StateSucceeded, true},
		{payment.StateCancelled, payment.StateRefunded, false},
		{payment.StateExpired, payment.StatePending, false},
	} {
		if payment.CanMove(c.from, c.to) != c.ok {
			t.Fatalf("%s → %s", c.from, c.to)
		}
	}
	if !payment.Final(payment.StateRefunded) || payment.Final(payment.StatePending) || payment.EventType(payment.StateSucceeded) != "payment.succeeded" {
		t.Fatal("final states and event names")
	}
	if !payment.LateSuccess(payment.StateExpired, payment.StateSucceeded) || payment.LateSuccess(payment.StatePending, payment.StateSucceeded) {
		t.Fatal("late success is a move out of a local close")
	}
	if payment.DeclineCode("0002") != "CARD_DECLINED" || payment.DeclineCode("9995") != "INSUFFICIENT_FUNDS" || payment.DeclineCode("4242") != "" {
		t.Fatal("test-card table")
	}
}

func TestSimnetRefunderManualPayOS(t *testing.T) {
	t.Parallel()
	r := simnet.Refunder{PayOSManual: true}
	code := int64(42)
	if _, err := r.Refund(context.Background(), payment.MethodPayOS, &code, uuid.Must(uuid.NewV7()), 1000); !errors.Is(err, ports.ErrManualRefund) {
		t.Fatalf("real PayOS refunds are manual: %v", err)
	}
	if ref, err := r.Refund(context.Background(), payment.MethodCard, nil, uuid.Must(uuid.NewV7()), 1000); err != nil || ref == "" {
		t.Fatalf("card refunds stay automatic: %q %v", ref, err)
	}
}
