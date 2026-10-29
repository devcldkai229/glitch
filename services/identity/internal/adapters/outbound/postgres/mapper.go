package postgres

import (
	"net/netip"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/session"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
)

// ProfileToModel maps a domain Profile to a GORM model.
func ProfileToModel(p userprofile.Profile) models.UserProfile {
	kind := string(p.AvatarKind)
	if kind == "" {
		kind = string(userprofile.AvatarKindNone)
	}
	return models.UserProfile{
		ID:                    p.ID,
		OIDCIssuer:            p.OIDCIssuer,
		OIDCSubject:           p.OIDCSubject,
		Handle:                p.Handle,
		HandleNormalized:      p.HandleNormalized,
		DisplayName:           p.DisplayName,
		Bio:                   p.Bio,
		AvatarKind:            kind,
		AvatarStyle:           p.AvatarStyle,
		AvatarSeed:            p.AvatarSeed,
		AvatarObjectKey:       p.AvatarObjectKey,
		Locale:                p.Locale,
		Timezone:              p.Timezone,
		Status:                string(p.Status),
		StatusReason:          p.StatusReason,
		StatusChangedAt:       p.StatusChangedAt,
		LastSeenAt:            p.LastSeenAt,
		ProfileVisibility:     string(p.ProfileVisibility),
		OnboardingCompletedAt: p.OnboardingCompletedAt,
		DeletedAt:             p.DeletedAt,
		CreatedAt:             p.CreatedAt,
		UpdatedAt:             p.UpdatedAt,
		Version:               p.Version,
	}
}

// ProfileFromModel maps a GORM model to a domain Profile.
func ProfileFromModel(m models.UserProfile) userprofile.Profile {
	kind := userprofile.AvatarKind(m.AvatarKind)
	if kind == "" {
		kind = userprofile.AvatarKindNone
	}
	return userprofile.Profile{
		ID:                    m.ID,
		OIDCIssuer:            m.OIDCIssuer,
		OIDCSubject:           m.OIDCSubject,
		Handle:                m.Handle,
		HandleNormalized:      m.HandleNormalized,
		DisplayName:           m.DisplayName,
		Bio:                   m.Bio,
		AvatarKind:            kind,
		AvatarStyle:           m.AvatarStyle,
		AvatarSeed:            m.AvatarSeed,
		AvatarObjectKey:       m.AvatarObjectKey,
		Locale:                m.Locale,
		Timezone:              m.Timezone,
		Status:                userprofile.UserStatus(m.Status),
		StatusReason:          m.StatusReason,
		StatusChangedAt:       m.StatusChangedAt,
		LastSeenAt:            m.LastSeenAt,
		ProfileVisibility:     userprofile.Visibility(m.ProfileVisibility),
		OnboardingCompletedAt: m.OnboardingCompletedAt,
		DeletedAt:             m.DeletedAt,
		CreatedAt:             m.CreatedAt,
		UpdatedAt:             m.UpdatedAt,
		Version:               m.Version,
	}
}

// PreferencesToModel maps domain Preferences to a GORM model.
func PreferencesToModel(p userprofile.Preferences) models.UserPreferences {
	return models.UserPreferences{
		ID:                    p.ID,
		UserID:                p.UserID,
		AllowDM:               p.AllowDM,
		AllowMentions:         p.AllowMentions,
		AllowDiscovery:        p.AllowDiscovery,
		AllowBehaviorTracking: p.AllowBehaviorTracking,
		AllowAIFeatures:       p.AllowAIFeatures,
		AllowModelTraining:    p.AllowModelTraining,
		SafetyFilterLevel:     p.SafetyFilterLevel,
		NotifyPush:            p.NotifyPush,
		NotifyEmail:           p.NotifyEmail,
		DigestFrequency:       string(p.DigestFrequency),
		PrivacyPolicyVersion:  p.PrivacyPolicyVersion,
		ConsentUpdatedAt:      p.ConsentUpdatedAt,
		CreatedAt:             p.CreatedAt,
		UpdatedAt:             p.UpdatedAt,
		Version:               p.Version,
	}
}

// PreferencesFromModel maps a GORM model to domain Preferences.
func PreferencesFromModel(m models.UserPreferences) userprofile.Preferences {
	return userprofile.Preferences{
		ID:                    m.ID,
		UserID:                m.UserID,
		AllowDM:               m.AllowDM,
		AllowMentions:         m.AllowMentions,
		AllowDiscovery:        m.AllowDiscovery,
		AllowBehaviorTracking: m.AllowBehaviorTracking,
		AllowAIFeatures:       m.AllowAIFeatures,
		AllowModelTraining:    m.AllowModelTraining,
		SafetyFilterLevel:     m.SafetyFilterLevel,
		NotifyPush:            m.NotifyPush,
		NotifyEmail:           m.NotifyEmail,
		DigestFrequency:       userprofile.DigestFrequency(m.DigestFrequency),
		PrivacyPolicyVersion:  m.PrivacyPolicyVersion,
		ConsentUpdatedAt:      m.ConsentUpdatedAt,
		CreatedAt:             m.CreatedAt,
		UpdatedAt:             m.UpdatedAt,
		Version:               m.Version,
	}
}

// TopicInterestToModel maps domain TopicInterest to a GORM model.
func TopicInterestToModel(t userprofile.TopicInterest) models.UserTopicInterest {
	return models.UserTopicInterest{
		ID:         t.ID,
		UserID:     t.UserID,
		TopicKey:   t.TopicKey,
		Weight:     t.Weight,
		Source:     string(t.Source),
		CapturedAt: t.CapturedAt,
		ExpiresAt:  t.ExpiresAt,
		CreatedAt:  t.CreatedAt,
		UpdatedAt:  t.UpdatedAt,
		Version:    t.Version,
	}
}

// TopicInterestFromModel maps a GORM model to domain TopicInterest.
func TopicInterestFromModel(m models.UserTopicInterest) userprofile.TopicInterest {
	return userprofile.TopicInterest{
		ID:         m.ID,
		UserID:     m.UserID,
		TopicKey:   m.TopicKey,
		Weight:     m.Weight,
		Source:     userprofile.InterestSource(m.Source),
		CapturedAt: m.CapturedAt,
		ExpiresAt:  m.ExpiresAt,
		CreatedAt:  m.CreatedAt,
		UpdatedAt:  m.UpdatedAt,
		Version:    m.Version,
	}
}

// BlockToModel maps domain Block to a GORM model.
func BlockToModel(b userprofile.Block) models.UserBlock {
	var reason *string
	if b.ReasonCode != nil {
		s := string(*b.ReasonCode)
		reason = &s
	}
	return models.UserBlock{
		ID:            b.ID,
		BlockerUserID: b.BlockerUserID,
		BlockedUserID: b.BlockedUserID,
		ReasonCode:    reason,
		ExpiresAt:     b.ExpiresAt,
		CreatedAt:     b.CreatedAt,
		UpdatedAt:     b.UpdatedAt,
		Version:       b.Version,
	}
}

// BlockFromModel maps a GORM model to domain Block.
func BlockFromModel(m models.UserBlock) userprofile.Block {
	var reason *userprofile.BlockReason
	if m.ReasonCode != nil {
		r := userprofile.BlockReason(*m.ReasonCode)
		reason = &r
	}
	return userprofile.Block{
		ID:            m.ID,
		BlockerUserID: m.BlockerUserID,
		BlockedUserID: m.BlockedUserID,
		ReasonCode:    reason,
		ExpiresAt:     m.ExpiresAt,
		CreatedAt:     m.CreatedAt,
		UpdatedAt:     m.UpdatedAt,
		Version:       m.Version,
	}
}

// SessionAuditToModel maps domain session.Audit to a GORM model.
func SessionAuditToModel(a session.Audit) models.UserSessionAudit {
	var ip *string
	if a.IPPrefix != nil {
		s := a.IPPrefix.String()
		ip = &s
	}
	return models.UserSessionAudit{
		ID:               a.ID,
		UserID:           a.UserID,
		SessionHash:      a.SessionHash,
		DeviceLabel:      a.DeviceLabel,
		StartedAt:        a.StartedAt,
		LastActiveAt:     a.LastActiveAt,
		RevokedAt:        a.RevokedAt,
		RevocationReason: a.RevocationReason,
		IPPrefix:         ip,
		UserAgentHash:    a.UserAgentHash,
		CreatedAt:        a.CreatedAt,
		UpdatedAt:        a.UpdatedAt,
		Version:          a.Version,
	}
}

// SessionAuditFromModel maps a GORM model to domain session.Audit.
func SessionAuditFromModel(m models.UserSessionAudit) (session.Audit, error) {
	var ip *netip.Prefix
	if m.IPPrefix != nil && *m.IPPrefix != "" {
		p, err := netip.ParsePrefix(*m.IPPrefix)
		if err != nil {
			return session.Audit{}, err
		}
		ip = &p
	}
	return session.Audit{
		ID:               m.ID,
		UserID:           m.UserID,
		SessionHash:      m.SessionHash,
		DeviceLabel:      m.DeviceLabel,
		StartedAt:        m.StartedAt,
		LastActiveAt:     m.LastActiveAt,
		RevokedAt:        m.RevokedAt,
		RevocationReason: m.RevocationReason,
		IPPrefix:         ip,
		UserAgentHash:    m.UserAgentHash,
		CreatedAt:        m.CreatedAt,
		UpdatedAt:        m.UpdatedAt,
		Version:          m.Version,
	}, nil
}

// DeletionRequestToModel maps domain deletion Request to a GORM model.
func DeletionRequestToModel(r accountdeletion.Request) models.AccountDeletionRequest {
	return models.AccountDeletionRequest{
		ID:             r.ID,
		UserID:         r.UserID,
		RequestedAt:    r.RequestedAt,
		ScheduledFor:   r.ScheduledFor,
		State:          string(r.State),
		LegalHold:      r.LegalHold,
		ProcessedAt:    r.ProcessedAt,
		FailureCode:    r.FailureCode,
		IdempotencyKey: r.IdempotencyKey,
		CreatedAt:      r.CreatedAt,
		UpdatedAt:      r.UpdatedAt,
		Version:        r.Version,
	}
}

// DeletionRequestFromModel maps a GORM model to domain deletion Request.
func DeletionRequestFromModel(m models.AccountDeletionRequest) accountdeletion.Request {
	return accountdeletion.Request{
		ID:             m.ID,
		UserID:         m.UserID,
		RequestedAt:    m.RequestedAt,
		ScheduledFor:   m.ScheduledFor,
		State:          accountdeletion.State(m.State),
		LegalHold:      m.LegalHold,
		ProcessedAt:    m.ProcessedAt,
		FailureCode:    m.FailureCode,
		IdempotencyKey: m.IdempotencyKey,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
		Version:        m.Version,
	}
}
