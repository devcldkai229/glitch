package updatecommunity

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/community"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

const (
	maxRulesCount = 20
	maxRuleLen    = 280
)

// Input for PATCH /v1/communities/{id}.
type Input struct {
	Issuer          string
	Subject         string
	CommunityID     uuid.UUID
	ExpectedVersion int64
	Name            *string
	Description     *string
	Visibility      *string
	JoinPolicy      *string
	IconObjectKey   *string
	BannerObjectKey *string
	Rules           *[]string
	// AI replaces settings.ai (consent for AI features, GL-ADR-029).
	AI *ports.AISettings
	// TopicKeys replaces settings.topic_keys (catalog keys, at most 3).
	TopicKeys *[]string
	// PrimaryLanguage sets the main language ("" clears).
	PrimaryLanguage *string
}

// Handler patches community fields with MANAGE_COMMUNITY / owner authz.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle authorizes then patches.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.CommunityHeader, error) {
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.CommunityHeader{}, mapResolveErr(err)
	}
	if in.CommunityID == uuid.Nil || in.ExpectedVersion < 1 {
		return ports.CommunityHeader{}, apperrors.ErrInvalidInput
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len(n) > 140 {
			return ports.CommunityHeader{}, apperrors.ErrInvalidInput
		}
		in.Name = &n
	}
	if in.Visibility != nil {
		v := strings.ToUpper(strings.TrimSpace(*in.Visibility))
		if v != "PUBLIC" && v != "PRIVATE" && v != "UNLISTED" {
			return ports.CommunityHeader{}, apperrors.ErrInvalidInput
		}
		in.Visibility = &v
	}
	if in.JoinPolicy != nil {
		j := strings.ToUpper(strings.TrimSpace(*in.JoinPolicy))
		if j != "OPEN" && j != "APPROVAL" && j != "INVITE_ONLY" {
			return ports.CommunityHeader{}, apperrors.ErrInvalidInput
		}
		in.JoinPolicy = &j
	}
	if in.Rules != nil {
		normalized, err := normalizeRules(*in.Rules)
		if err != nil {
			return ports.CommunityHeader{}, err
		}
		in.Rules = &normalized
	}

	if in.AI != nil {
		if err := validateAI(in.AI); err != nil {
			return ports.CommunityHeader{}, err
		}
	}

	if in.PrimaryLanguage != nil && !community.ValidLanguage(*in.PrimaryLanguage) {
		return ports.CommunityHeader{}, apperrors.ErrInvalidInput
	}
	if in.TopicKeys != nil {
		topics, err := community.NormalizeTopicKeys(*in.TopicKeys)
		if err != nil {
			return ports.CommunityHeader{}, apperrors.ErrInvalidInput
		}
		in.TopicKeys = &topics
	}

	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.CommunityHeader{}, apperrors.ErrNotFound
		}
		return ports.CommunityHeader{}, err
	}
	isOwner := header.OwnerUserID == userID
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && (!isMember || !perms.Has(role.BitManageCommunity)) {
		return ports.CommunityHeader{}, apperrors.ErrForbidden
	}

	out, err := h.Repo.PatchCommunity(ctx, ports.PatchCommunityInput{
		ID:              in.CommunityID,
		ExpectedVersion: in.ExpectedVersion,
		Name:            in.Name,
		Description:     in.Description,
		Visibility:      in.Visibility,
		JoinPolicy:      in.JoinPolicy,
		IconObjectKey:   in.IconObjectKey,
		BannerObjectKey: in.BannerObjectKey,
		Rules:           in.Rules,
		AI:              in.AI,
		TopicKeys:       in.TopicKeys,
		PrimaryLanguage: in.PrimaryLanguage,
		ActorUserID:     userID,
		AuditID:         uuid.Must(uuid.NewV7()),
		OutboxID:        uuid.Must(uuid.NewV7()),
		AIOutboxID:      uuid.Must(uuid.NewV7()),
		Now:             time.Now().UTC(),
	})
	if err != nil {
		if errors.Is(err, postgres.ErrVersionConflict) {
			return ports.CommunityHeader{}, apperrors.ErrVersionConflict
		}
		if errors.Is(err, postgres.ErrInvalidState) {
			return ports.CommunityHeader{}, apperrors.ErrInvalidState // the platform holds it
		}
		return ports.CommunityHeader{}, err
	}
	return out, nil
}

// validateAI bounds the opt-out list to the channel cap and rejects nil or
// duplicate ids. Channel ids are not checked for membership in the community:
// unknown ids are inert (Search only consults them for its own channels).
func validateAI(ai *ports.AISettings) error {
	if len(ai.DisabledChannelIDs) > apperrors.MaxChannelsPerCommunity {
		return apperrors.ErrInvalidInput
	}
	seen := make(map[uuid.UUID]struct{}, len(ai.DisabledChannelIDs))
	for _, id := range ai.DisabledChannelIDs {
		if id == uuid.Nil {
			return apperrors.ErrInvalidInput
		}
		if _, dup := seen[id]; dup {
			return apperrors.ErrInvalidInput
		}
		seen[id] = struct{}{}
	}
	return nil
}

func normalizeRules(raw []string) ([]string, error) {
	if len(raw) > maxRulesCount {
		return nil, apperrors.ErrInvalidInput
	}
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		s := strings.TrimSpace(r)
		if s == "" || len(s) > maxRuleLen {
			return nil, apperrors.ErrInvalidInput
		}
		out = append(out, s)
	}
	return out, nil
}

func mapResolveErr(err error) error {
	switch {
	case err == identityclient.ErrNotFound, err == identityclient.ErrInactive:
		return apperrors.ErrInactive
	case err == identityclient.ErrUnavailable:
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
