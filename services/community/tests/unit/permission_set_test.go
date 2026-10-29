package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
)

func TestPermissionSetRoundTrip(t *testing.T) {
	t.Parallel()
	var p role.PermissionSet
	p[0] = 0x8000_0000_0000_0001
	p[1] = 0x0000_0000_0000_0002

	v, err := p.Value()
	if err != nil {
		t.Fatalf("Value: %v", err)
	}
	s, ok := v.(string)
	if !ok || len(s) != 128 {
		t.Fatalf("Value type/len = %T %v", v, len(s))
	}

	var got role.PermissionSet
	if err := got.Scan(s); err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if got != p {
		t.Fatalf("got %#v want %#v", got, p)
	}
}

func TestPermissionSetScanBytes(t *testing.T) {
	t.Parallel()
	var p role.PermissionSet
	if err := p.Scan([]byte(string(make([]byte, 0)))); err != nil {
		t.Fatalf("empty: %v", err)
	}
	ones := make([]byte, 128)
	for i := range ones {
		ones[i] = '0'
	}
	ones[127] = '1'
	if err := p.Scan(ones); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if p[1] != 1 {
		t.Fatalf("low word = %d, want 1", p[1])
	}
}
