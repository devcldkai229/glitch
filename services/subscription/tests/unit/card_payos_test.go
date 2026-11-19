package unit_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/payos"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/card"
)

var fpKey = []byte("test-fingerprint-key-0123456789abcdef")

func TestCardCheck(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	ok := card.Input{Number: "4242 4242 4242 4242", ExpMonth: 12, ExpYear: 30, CVC: "123", Holder: "  nguyen   van a "}
	c, err := card.Check(ok, fpKey, now)
	if err != nil || c.Brand != card.BrandVisa || c.Last4 != "4242" || c.ExpYear != 2030 || c.Holder != "NGUYEN VAN A" || c.Behavior != card.Approve {
		t.Fatalf("valid visa: %+v %v", c, err)
	}
	c2, _ := card.Check(card.Input{Number: "4242-4242-4242-4242", ExpMonth: 1, ExpYear: 2031, CVC: "999", Holder: "x"}, fpKey, now)
	if string(c2.Fingerprint) != string(c.Fingerprint) {
		t.Fatal("same card, same fingerprint")
	}
	if strings.Contains(string(c.Fingerprint), "4242424242424242") {
		t.Fatal("fingerprint must not contain the number")
	}
	cases := []struct {
		in   card.Input
		want error
	}{
		{card.Input{Number: "4242 4242 4242 4241", ExpMonth: 12, ExpYear: 30, CVC: "123", Holder: "A"}, card.ErrNumber},
		{card.Input{Number: "4242x4242", ExpMonth: 12, ExpYear: 30, CVC: "123", Holder: "A"}, card.ErrNumber},
		{card.Input{Number: "4242424242424242", ExpMonth: 10, ExpYear: 2026, CVC: "123", Holder: "A"}, card.ErrExpiry},
		{card.Input{Number: "4242424242424242", ExpMonth: 13, ExpYear: 2030, CVC: "123", Holder: "A"}, card.ErrExpiry},
		{card.Input{Number: "4242424242424242", ExpMonth: 12, ExpYear: 2030, CVC: "12", Holder: "A"}, card.ErrCVC},
		{card.Input{Number: "378282246310005", ExpMonth: 12, ExpYear: 2030, CVC: "123", Holder: "A"}, card.ErrCVC}, // Amex needs 4
		{card.Input{Number: "4242424242424242", ExpMonth: 12, ExpYear: 2030, CVC: "123", Holder: " "}, card.ErrHolder},
	}
	for i, tc := range cases {
		if _, err := card.Check(tc.in, fpKey, now); !errors.Is(err, tc.want) {
			t.Errorf("case %d: got %v want %v", i, err, tc.want)
		}
	}
	// The expiry month itself is still valid.
	if _, err := card.Check(card.Input{Number: "4242424242424242", ExpMonth: 11, ExpYear: 2026, CVC: "123", Holder: "A"}, fpKey, now); err != nil {
		t.Fatalf("expiring this month: %v", err)
	}
	for num, want := range map[string]card.Behavior{"4000000000000002": card.Decline, "4000000000009995": card.InsufficientFunds} {
		if c, err := card.Check(card.Input{Number: num, ExpMonth: 12, ExpYear: 2030, CVC: "123", Holder: "A"}, fpKey, now); err != nil || c.Behavior != want {
			t.Errorf("%s: %v %v", num, c.Behavior, err)
		}
	}
	for num, want := range map[string]card.Brand{"5555555555554444": card.BrandMastercard, "2223003122003222": card.BrandMastercard,
		"378282246310005": card.BrandAmex, "3530111333300000": card.BrandJCB} {
		if got := card.BrandOf(num); got != want {
			t.Errorf("%s: %s", num, got)
		}
	}
}

func signedWebhook(key string, data map[string]any) []byte {
	raw, _ := json.Marshal(data)
	var parsed map[string]any
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	_ = d.Decode(&parsed)
	b, _ := json.Marshal(map[string]any{"code": "00", "success": true, "data": data, "signature": payos.Sign(key, payos.DataSignatureData(parsed))})
	return b
}

func TestPayOSWebhookSignature(t *testing.T) {
	t.Parallel()
	key := "checksum-key-for-tests-0123456789"
	data := map[string]any{"orderCode": 100123, "amount": 99000, "description": "GLITCH INV-1", "code": "00",
		"desc": "success", "reference": "R1", "counterAccountName": nil}
	ev, err := payos.VerifyWebhook(key, signedWebhook(key, data))
	if err != nil || ev.OrderCode != 100123 || ev.Amount != 99000 || !ev.Paid {
		t.Fatalf("valid: %+v %v", ev, err)
	}
	if _, err := payos.VerifyWebhook("another-key-0123456789abcdef", signedWebhook(key, data)); !errors.Is(err, payos.ErrSignature) {
		t.Fatal("wrong key must fail")
	}
	tampered := strings.Replace(string(signedWebhook(key, data)), `"amount":99000`, `"amount":1`, 1)
	if _, err := payos.VerifyWebhook(key, []byte(tampered)); !errors.Is(err, payos.ErrSignature) {
		t.Fatal("tampered amount must fail")
	}
	// Request signature: fixed order of the five fields.
	if got := payos.RequestSignatureData(99000, "c", "d", 7, "r"); got != "amount=99000&cancelUrl=c&description=d&orderCode=7&returnUrl=r" {
		t.Fatal(got)
	}
}
