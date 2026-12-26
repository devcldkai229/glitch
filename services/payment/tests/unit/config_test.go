package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/payment/internal/config"
)

// Real PayOS has no refund API: only a loopback mock gets automatic PayOS
// refunds unless the operator says otherwise (DRIFT-26).
func TestPayOSRefundModeDefaults(t *testing.T) {
	cases := []struct{ base, mode, want string }{
		{"http://127.0.0.1:8099", "", "mock"},
		{"http://localhost:8099", "", "mock"},
		{"https://api-merchant.payos.vn", "", "manual"},
		{"", "", "manual"},
		{"https://api-merchant.payos.vn", "mock", "mock"},
		{"http://127.0.0.1:8099", "manual", "manual"},
	}
	for _, c := range cases {
		t.Setenv("DATABASE_URL", "postgres://x")
		t.Setenv("PAYOS_BASE_URL", c.base)
		t.Setenv("PAYOS_REFUND_MODE", c.mode)
		cfg, err := config.Load()
		if err != nil || cfg.PayOSRefundMode != c.want {
			t.Fatalf("base=%q mode=%q: got %q %v, want %q", c.base, c.mode, cfg.PayOSRefundMode, err, c.want)
		}
	}
	t.Setenv("PAYOS_REFUND_MODE", "auto")
	if _, err := config.Load(); err == nil {
		t.Fatal("an unknown PAYOS_REFUND_MODE must fail at startup")
	}
}
