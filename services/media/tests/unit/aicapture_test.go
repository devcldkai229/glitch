package unit_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/media/internal/application/voice"
	dom "github.com/devcldkai229/glitch/services/media/internal/domain/voice"
)

// AI capture identities (GL-ADR-062) never parse as users or viewers, and
// only known purposes parse at all.
func TestAIIdentity(t *testing.T) {
	t.Parallel()
	sid := uuid.Must(uuid.NewV7())
	id := dom.AIIdentity(dom.AIPurposeInterpreter, sid)
	purpose, got, err := dom.ParseAIIdentity(id)
	if err != nil || purpose != dom.AIPurposeInterpreter || got != sid {
		t.Fatalf("round trip: %q %v %v", purpose, got, err)
	}
	if _, _, err := dom.ParseIdentity(id); err == nil {
		t.Fatal("AI identity parsed as a user admission")
	}
	if voice.IsViewer(id) || voice.IsRecorder(id) {
		t.Fatal("AI identity treated as viewer or recorder")
	}
	memory := dom.AIIdentity(dom.AIPurposeVoiceMemory, sid)
	if p, _, err := dom.ParseAIIdentity(memory); err != nil || p != dom.AIPurposeVoiceMemory {
		t.Fatalf("voice-memory identity: %q %v", p, err)
	}
	user := dom.Identity(uuid.Must(uuid.NewV7()), 1)
	for s, want := range map[string]bool{
		id:                          true,
		memory:                      true,
		user:                        false,
		"ai:memory:" + sid.String(): false, // unknown purpose
		"ai:interpreter:not-a-uuid": false,
		"ai:interpreter":            false,
		"":                          false,
	} {
		if voice.IsAI(s) != want {
			t.Fatalf("IsAI(%q) != %v", s, want)
		}
	}
}
