package userprofile

import (
	"time"

	"github.com/google/uuid"
)

// DefaultPreferences returns privacy-safe defaults matching migration 00003 CHECKs.
// Behavior tracking / AI / model training default to false (default-deny).
func DefaultPreferences(id, userID uuid.UUID, now time.Time) Preferences {
	return Preferences{
		ID:                    id,
		UserID:                userID,
		AllowDM:               true, // GL-ADR-031: strangers may DM unless the user turns it off
		AllowMentions:         true,
		AllowDiscovery:        false,
		AllowBehaviorTracking: false,
		AllowAIFeatures:       false,
		AllowModelTraining:    false,
		SafetyFilterLevel:     1,
		NotifyPush:            true,
		NotifyEmail:           false,
		DigestFrequency:       DigestOff,
		CreatedAt:             now,
		UpdatedAt:             now,
		Version:               1,
	}
}
