package channel

// CategoryState is the lifecycle of a channel category.
type CategoryState string

const (
	CategoryStateActive   CategoryState = "ACTIVE"
	CategoryStateArchived CategoryState = "ARCHIVED"
	CategoryStateDeleted  CategoryState = "DELETED"
)

func (s CategoryState) Valid() bool {
	switch s {
	case CategoryStateActive, CategoryStateArchived, CategoryStateDeleted:
		return true
	default:
		return false
	}
}

// ChannelType classifies channel behavior.
type ChannelType string

const (
	ChannelTypeText         ChannelType = "TEXT"
	ChannelTypeAnnouncement ChannelType = "ANNOUNCEMENT"
	ChannelTypeLive         ChannelType = "LIVE"
	// ChannelTypeVoice is a persistent voice room (GL-ADR-032); its text chat
	// shares the channel id.
	ChannelTypeVoice ChannelType = "VOICE"
)

// DefaultVoiceUserLimit applies when a VOICE channel has no user_limit.
const DefaultVoiceUserLimit = 25

func (t ChannelType) Valid() bool {
	switch t {
	case ChannelTypeText, ChannelTypeAnnouncement, ChannelTypeLive, ChannelTypeVoice:
		return true
	default:
		return false
	}
}

// Visibility controls channel access relative to the community.
type Visibility string

const (
	VisibilityInherit Visibility = "INHERIT"
	VisibilityPublic  Visibility = "PUBLIC"
	VisibilityPrivate Visibility = "PRIVATE"
)

func (v Visibility) Valid() bool {
	switch v {
	case VisibilityInherit, VisibilityPublic, VisibilityPrivate:
		return true
	default:
		return false
	}
}

// State is the channel lifecycle state.
type State string

const (
	StateActive   State = "ACTIVE"
	StateArchived State = "ARCHIVED"
	StateDeleted  State = "DELETED"
)

func (s State) Valid() bool {
	switch s {
	case StateActive, StateArchived, StateDeleted:
		return true
	default:
		return false
	}
}

// PrincipalType identifies who a permission override applies to.
type PrincipalType string

const (
	PrincipalTypeRole   PrincipalType = "ROLE"
	PrincipalTypeMember PrincipalType = "MEMBER"
)

func (p PrincipalType) Valid() bool {
	switch p {
	case PrincipalTypeRole, PrincipalTypeMember:
		return true
	default:
		return false
	}
}
