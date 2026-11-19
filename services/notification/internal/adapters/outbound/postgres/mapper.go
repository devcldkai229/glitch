package postgres

import (
	"encoding/json"

	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
)

// PreferenceToModel maps domain Preference to a GORM model.
func PreferenceToModel(p preference.Preference) models.NotificationPreference {
	var quiet []byte
	if len(p.QuietHours) > 0 {
		quiet = append([]byte(nil), p.QuietHours...)
	}
	return models.NotificationPreference{
		ID:           p.ID,
		UserID:       p.UserID,
		CommunityID:  p.CommunityID,
		ChannelID:    p.ChannelID,
		ScopeType:    string(p.ScopeType),
		MuteUntil:    p.MuteUntil,
		MentionsOnly: p.MentionsOnly,
		DeliverInApp: p.DeliverInApp,
		DeliverEmail: p.DeliverEmail,
		QuietHours:   quiet,
		DigestMode:   string(p.DigestMode),
		CreatedAt:    p.CreatedAt,
		UpdatedAt:    p.UpdatedAt,
		Version:      p.Version,
	}
}

// PreferenceFromModel maps a GORM model to domain Preference.
func PreferenceFromModel(m models.NotificationPreference) preference.Preference {
	var quiet json.RawMessage
	if len(m.QuietHours) > 0 {
		quiet = append(json.RawMessage(nil), m.QuietHours...)
	}
	return preference.Preference{
		ID:           m.ID,
		UserID:       m.UserID,
		CommunityID:  m.CommunityID,
		ChannelID:    m.ChannelID,
		ScopeType:    preference.ScopeType(m.ScopeType),
		MuteUntil:    m.MuteUntil,
		MentionsOnly: m.MentionsOnly,
		DeliverInApp: m.DeliverInApp,
		DeliverEmail: m.DeliverEmail,
		QuietHours:   quiet,
		DigestMode:   preference.DigestMode(m.DigestMode),
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
		Version:      m.Version,
	}
}

// NotificationToModel maps domain Notification to a GORM model.
func NotificationToModel(n notification.Notification) models.Notification {
	return models.Notification{
		ID:               n.ID,
		RecipientUserID:  n.RecipientUserID,
		CommunityID:      n.CommunityID,
		ChannelID:        n.ChannelID,
		SourceEventID:    n.SourceEventID,
		NotificationType: string(n.NotificationType),
		ActorUserID:      n.ActorUserID,
		ObjectType:       n.ObjectType,
		ObjectID:         n.ObjectID,
		ObjectSeq:        n.ObjectSeq,
		ThreadID:         n.ThreadID,
		Title:            n.Title,
		BodyPreview:      n.BodyPreview,
		Priority:         n.Priority,
		State:            string(n.State),
		DeliveredAt:      n.DeliveredAt,
		ReadAt:           n.ReadAt,
		ExpiresAt:        n.ExpiresAt,
		CreatedAt:        n.CreatedAt,
		UpdatedAt:        n.UpdatedAt,
		Version:          n.Version,
	}
}

// NotificationFromModel maps a GORM model to domain Notification.
func NotificationFromModel(m models.Notification) notification.Notification {
	return notification.Notification{
		ID:               m.ID,
		RecipientUserID:  m.RecipientUserID,
		CommunityID:      m.CommunityID,
		ChannelID:        m.ChannelID,
		SourceEventID:    m.SourceEventID,
		NotificationType: notification.Type(m.NotificationType),
		ActorUserID:      m.ActorUserID,
		ObjectType:       m.ObjectType,
		ObjectID:         m.ObjectID,
		ObjectSeq:        m.ObjectSeq,
		ThreadID:         m.ThreadID,
		Title:            m.Title,
		BodyPreview:      m.BodyPreview,
		Priority:         m.Priority,
		State:            notification.State(m.State),
		DeliveredAt:      m.DeliveredAt,
		ReadAt:           m.ReadAt,
		ExpiresAt:        m.ExpiresAt,
		CreatedAt:        m.CreatedAt,
		UpdatedAt:        m.UpdatedAt,
		Version:          m.Version,
	}
}

// DeliveryToModel maps domain Delivery to a GORM model.
func DeliveryToModel(d notification.Delivery) models.NotificationDelivery {
	return models.NotificationDelivery{
		ID:             d.ID,
		NotificationID: d.NotificationID,
		Transport:      string(d.Transport),
		ProviderRef:    d.ProviderRef,
		State:          string(d.State),
		AttemptCount:   d.AttemptCount,
		NextAttemptAt:  d.NextAttemptAt,
		LastErrorCode:  d.LastErrorCode,
		SentAt:         d.SentAt,
		DeliveredAt:    d.DeliveredAt,
		CreatedAt:      d.CreatedAt,
		UpdatedAt:      d.UpdatedAt,
		Version:        d.Version,
	}
}

// DeliveryFromModel maps a GORM model to domain Delivery.
func DeliveryFromModel(m models.NotificationDelivery) notification.Delivery {
	return notification.Delivery{
		ID:             m.ID,
		NotificationID: m.NotificationID,
		Transport:      notification.Transport(m.Transport),
		ProviderRef:    m.ProviderRef,
		State:          notification.DeliveryState(m.State),
		AttemptCount:   m.AttemptCount,
		NextAttemptAt:  m.NextAttemptAt,
		LastErrorCode:  m.LastErrorCode,
		SentAt:         m.SentAt,
		DeliveredAt:    m.DeliveredAt,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
		Version:        m.Version,
	}
}
