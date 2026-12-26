package unit_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/media/internal/application/voice"
	dom "github.com/devcldkai229/glitch/services/media/internal/domain/voice"
)

// Egress recorders stay in a stage room; nothing else gets that pass.
func TestIsRecorder(t *testing.T) {
	t.Parallel()
	user := dom.Identity(uuid.Must(uuid.NewV7()), 3)
	for id, want := range map[string]bool{
		"EG_h9Ka7M6txrdJ": true,
		user:              false,
		"eg_lower":        false,
		"":                false,
		"PA_x":            false,
	} {
		if voice.IsRecorder(id) != want {
			t.Fatalf("IsRecorder(%q) != %v", id, want)
		}
	}
}
