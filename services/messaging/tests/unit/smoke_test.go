package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/messaging/internal/config"
)

func TestDefaultPort(t *testing.T) {
	t.Parallel()
	if got := config.DefaultPort; got != "8083" {
		t.Fatalf("DefaultPort = %q, want %q", got, "8083")
	}
}
