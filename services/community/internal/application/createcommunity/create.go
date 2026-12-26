package createcommunity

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

// Input for POST /v1/communities.
type Input struct {
	Issuer      string
	Subject     string
	Name        string
	Slug        string
	Description *string
	Visibility  string
	JoinPolicy  string
	// TopicKeys are up to community.MaxTopicKeys catalog keys, primary first.
	TopicKeys []string
}

// Result is the created community summary.
type Result struct {
	ID              uuid.UUID
	Slug            string
	Name            string
	Visibility      string
	JoinPolicy      string
	MemberCount     int
	Version         int64
	CreatedAt       time.Time
	GeneralID       uuid.UUID
	AnnouncementsID uuid.UUID
}

// Handler creates a community (§5.1).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
	// Plans is Subscription #13 (community.owned_max for the owner,
	// community.member_limit for the new community). nil = hard caps only.
	Plans ports.Entitlements
}

// Handle resolves the actor then creates the community outside Identity network-in-TX (P10).
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 140 {
		return Result{}, apperrors.ErrInvalidInput
	}
	slug, err := community.NormalizeSlug(in.Slug)
	if err != nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	vis := strings.ToUpper(strings.TrimSpace(in.Visibility))
	if vis == "" {
		vis = "PUBLIC"
	}
	if vis != "PUBLIC" && vis != "PRIVATE" && vis != "UNLISTED" {
		return Result{}, apperrors.ErrInvalidInput
	}
	join := strings.ToUpper(strings.TrimSpace(in.JoinPolicy))
	if join == "" {
		join = "OPEN"
	}
	if join != "OPEN" && join != "APPROVAL" && join != "INVITE_ONLY" {
		return Result{}, apperrors.ErrInvalidInput
	}
	topics, err := community.NormalizeTopicKeys(in.TopicKeys)
	if err != nil {
		return Result{}, apperrors.ErrInvalidInput
	}

	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, mapResolveErr(err)
	}

	owned, err := h.Repo.CountOwned(ctx, userID)
	if err != nil {
		return Result{}, err
	}
	if owned >= apperrors.MaxOwnedCommunities {
		return Result{}, apperrors.ErrQuotaExceeded
	}
	communityID := uuid.Must(uuid.NewV7())
	var memberLimit *int
	if h.Plans != nil {
		// Fail closed: an unknown plan never lets the create through.
		e, err := h.Plans.Feature(ctx, "USER", userID, "community.owned_max")
		if err != nil {
			return Result{}, apperrors.ErrUnavailable
		}
		if !e.Allowed || (e.Limit != nil && int64(owned) >= *e.Limit) {
			return Result{}, quota("community.owned_max", e)
		}
		m, err := h.Plans.Feature(ctx, "COMMUNITY", communityID, "community.member_limit")
		if err != nil {
			return Result{}, apperrors.ErrUnavailable
		}
		if m.Limit != nil {
			n := int(*m.Limit)
			memberLimit = &n
		}
	}

	now := time.Now().UTC()
	out, err := h.Repo.CreateCommunity(ctx, ports.CreateCommunityInput{
		ID:              communityID,
		MemberLimit:     memberLimit,
		OwnerUserID:     userID,
		Slug:            slug,
		SlugNormalized:  slug,
		Name:            name,
		Description:     in.Description,
		Visibility:      vis,
		JoinPolicy:      join,
		TopicKeys:       topics,
		EveryoneAllow:   role.EveryoneDefaultAllow,
		RoleID:          uuid.Must(uuid.NewV7()),
		MembershipID:    uuid.Must(uuid.NewV7()),
		CategoryID:      uuid.Must(uuid.NewV7()),
		GeneralID:       uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()),
		AuditID:         uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()),
		OutboxGeneral:   uuid.Must(uuid.NewV7()),
		OutboxAnnounce:  uuid.Must(uuid.NewV7()),
		Now:             now,
	})
	if err != nil {
		if errors.Is(err, postgres.ErrSlugTaken) {
			return Result{}, apperrors.ErrSlugTaken
		}
		return Result{}, err
	}
	return Result{
		ID: out.ID, Slug: out.Slug, Name: out.Name, Visibility: out.Visibility,
		JoinPolicy: out.JoinPolicy, MemberCount: out.MemberCount, Version: out.Version,
		CreatedAt: out.CreatedAt, GeneralID: out.GeneralID, AnnouncementsID: out.AnnouncementsID,
	}, nil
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

func quota(feature string, e ports.Entitlement) error {
	var limit int64
	if e.Limit != nil {
		limit = *e.Limit
	}
	return &apperrors.QuotaError{Feature: feature, Limit: limit}
}
