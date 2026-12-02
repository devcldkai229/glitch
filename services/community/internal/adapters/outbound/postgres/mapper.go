package postgres

import (
	"encoding/json"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres/models"
	domainchannel "github.com/devcldkai229/glitch/services/community/internal/domain/channel"
	domaincommunity "github.com/devcldkai229/glitch/services/community/internal/domain/community"
	"github.com/devcldkai229/glitch/services/community/internal/domain/membership"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
)

// CommunityToModel maps domain Community to a GORM model.
func CommunityToModel(c domaincommunity.Community) models.Community {
	var settings []byte
	if len(c.Settings) > 0 {
		settings = append([]byte(nil), c.Settings...)
	}
	return models.Community{
		ID:                 c.ID,
		OwnerUserID:        c.OwnerUserID,
		Slug:               c.Slug,
		SlugNormalized:     c.SlugNormalized,
		Name:               c.Name,
		Description:        c.Description,
		IconObjectKey:      c.IconObjectKey,
		BannerObjectKey:    c.BannerObjectKey,
		Visibility:         string(c.Visibility),
		JoinPolicy:         string(c.JoinPolicy),
		MemberLimit:        c.MemberLimit,
		MaxMembersReserved: c.MaxMembersReserved,
		MemberCount:        c.MemberCount,
		State:              string(c.State),
		RulesVersion:       c.RulesVersion,
		PolicyVersion:      c.PolicyVersion,
		Settings:           settings,
		ArchivedAt:         c.ArchivedAt,
		DeletedAt:          c.DeletedAt,
		CreatedAt:          c.CreatedAt,
		UpdatedAt:          c.UpdatedAt,
		Version:            c.Version,
	}
}

// CommunityFromModel maps a GORM model to domain Community.
func CommunityFromModel(m models.Community) domaincommunity.Community {
	var settings json.RawMessage
	if len(m.Settings) > 0 {
		settings = append(json.RawMessage(nil), m.Settings...)
	}
	return domaincommunity.Community{
		ID:                 m.ID,
		OwnerUserID:        m.OwnerUserID,
		Slug:               m.Slug,
		SlugNormalized:     m.SlugNormalized,
		Name:               m.Name,
		Description:        m.Description,
		IconObjectKey:      m.IconObjectKey,
		BannerObjectKey:    m.BannerObjectKey,
		Visibility:         domaincommunity.Visibility(m.Visibility),
		JoinPolicy:         domaincommunity.JoinPolicy(m.JoinPolicy),
		MemberLimit:        m.MemberLimit,
		MaxMembersReserved: m.MaxMembersReserved,
		MemberCount:        m.MemberCount,
		State:              domaincommunity.State(m.State),
		RulesVersion:       m.RulesVersion,
		PolicyVersion:      m.PolicyVersion,
		Settings:           settings,
		ArchivedAt:         m.ArchivedAt,
		DeletedAt:          m.DeletedAt,
		CreatedAt:          m.CreatedAt,
		UpdatedAt:          m.UpdatedAt,
		Version:            m.Version,
	}
}

// MembershipToModel maps domain Membership to a GORM model.
func MembershipToModel(m membership.Membership) models.CommunityMembership {
	return models.CommunityMembership{
		ID:              m.ID,
		CommunityID:     m.CommunityID,
		UserID:          m.UserID,
		Status:          string(m.Status),
		JoinedAt:        m.JoinedAt,
		LeftAt:          m.LeftAt,
		BannedUntil:     m.BannedUntil,
		BanReason:       m.BanReason,
		InvitedByUserID: m.InvitedByUserID,
		Nickname:        m.Nickname,
		RolesVersion:    m.RolesVersion,
		LastReadAt:      m.LastReadAt,
		LastActiveAt:    m.LastActiveAt,
		MutedUntil:      m.MutedUntil,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
		Version:         m.Version,
	}
}

// MembershipFromModel maps a GORM model to domain Membership.
func MembershipFromModel(m models.CommunityMembership) membership.Membership {
	return membership.Membership{
		ID:              m.ID,
		CommunityID:     m.CommunityID,
		UserID:          m.UserID,
		Status:          membership.Status(m.Status),
		JoinedAt:        m.JoinedAt,
		LeftAt:          m.LeftAt,
		BannedUntil:     m.BannedUntil,
		BanReason:       m.BanReason,
		InvitedByUserID: m.InvitedByUserID,
		Nickname:        m.Nickname,
		RolesVersion:    m.RolesVersion,
		LastReadAt:      m.LastReadAt,
		LastActiveAt:    m.LastActiveAt,
		MutedUntil:      m.MutedUntil,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
		Version:         m.Version,
	}
}

// RoleToModel maps domain Role to a GORM model.
func RoleToModel(r role.Role) models.CommunityRole {
	return models.CommunityRole{
		ID:          r.ID,
		CommunityID: r.CommunityID,
		Name:        r.Name,
		Priority:    r.Priority,
		AllowBits:   r.AllowBits,
		DenyBits:    r.DenyBits,
		IsDefault:   r.IsDefault,
		IsManaged:   r.IsManaged,
		ColorHex:    r.ColorHex,
		Position:    r.Position,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
		Version:     r.Version,
	}
}

// RoleFromModel maps a GORM model to domain Role.
func RoleFromModel(m models.CommunityRole) role.Role {
	return role.Role{
		ID:          m.ID,
		CommunityID: m.CommunityID,
		Name:        m.Name,
		Priority:    m.Priority,
		AllowBits:   m.AllowBits,
		DenyBits:    m.DenyBits,
		IsDefault:   m.IsDefault,
		IsManaged:   m.IsManaged,
		ColorHex:    m.ColorHex,
		Position:    m.Position,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
		Version:     m.Version,
	}
}

// ChannelToModel maps domain Channel to a GORM model.
func ChannelToModel(c domainchannel.Channel) models.Channel {
	return models.Channel{
		ID:                c.ID,
		CommunityID:       c.CommunityID,
		CategoryID:        c.CategoryID,
		Name:              c.Name,
		Slug:              c.Slug,
		ChannelType:       string(c.ChannelType),
		Visibility:        string(c.Visibility),
		Topic:             c.Topic,
		Position:          c.Position,
		SlowmodeSeconds:   c.SlowmodeSeconds,
		UserLimit:         c.UserLimit,
		NSFW:              c.NSFW,
		RetentionDays:     c.RetentionDays,
		MessageCount:      c.MessageCount,
		LastMessageID:     c.LastMessageID,
		PermissionVersion: c.PermissionVersion,
		State:             string(c.State),
		ArchivedAt:        c.ArchivedAt,
		CreatedAt:         c.CreatedAt,
		UpdatedAt:         c.UpdatedAt,
		Version:           c.Version,
	}
}

// ChannelFromModel maps a GORM model to domain Channel.
func ChannelFromModel(m models.Channel) domainchannel.Channel {
	return domainchannel.Channel{
		ID:                m.ID,
		CommunityID:       m.CommunityID,
		CategoryID:        m.CategoryID,
		Name:              m.Name,
		Slug:              m.Slug,
		ChannelType:       domainchannel.ChannelType(m.ChannelType),
		Visibility:        domainchannel.Visibility(m.Visibility),
		Topic:             m.Topic,
		Position:          m.Position,
		SlowmodeSeconds:   m.SlowmodeSeconds,
		UserLimit:         m.UserLimit,
		NSFW:              m.NSFW,
		RetentionDays:     m.RetentionDays,
		MessageCount:      m.MessageCount,
		LastMessageID:     m.LastMessageID,
		PermissionVersion: m.PermissionVersion,
		State:             domainchannel.State(m.State),
		ArchivedAt:        m.ArchivedAt,
		CreatedAt:         m.CreatedAt,
		UpdatedAt:         m.UpdatedAt,
		Version:           m.Version,
	}
}
