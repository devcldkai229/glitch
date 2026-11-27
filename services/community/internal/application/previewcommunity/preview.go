package previewcommunity

import (
	"context"
	"errors"
	"strconv"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// ChannelOut is a guest-visible channel.
type ChannelOut struct {
	ID          uuid.UUID
	CategoryID  *uuid.UUID
	Name        string
	Slug        string
	ChannelType string
	Visibility  string
	Topic       *string
	Position    float64
	NSFW        bool
}

// CategoryOut is a category with at least one visible channel.
type CategoryOut struct {
	ID       uuid.UUID
	Name     string
	Position float64
	Channels []ChannelOut
}

// Result is the guest preview payload.
type Result struct {
	Header      ports.CommunityHeader
	Categories  []CategoryOut
	ETag        string
	NotModified bool
}

// Handler builds guest preview (PUBLIC community + @everyone VIEW_CHANNEL tree).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle returns a guest-filtered tree for PUBLIC ACTIVE communities.
// Guest (empty issuer/subject) is allowed. Authenticated callers still Resolve.
func (h *Handler) Handle(ctx context.Context, issuer, subject, idOrSlug, ifNoneMatch string) (Result, error) {
	if issuer != "" && subject != "" {
		if _, _, err := h.Users.Resolve(ctx, issuer, subject); err != nil {
			return Result{}, mapResolveErr(err)
		}
	}

	asUUID := false
	if _, err := uuid.Parse(idOrSlug); err == nil {
		asUUID = true
	}

	data, err := h.Repo.GetPreviewBatch(ctx, idOrSlug, asUUID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}

	hdr := data.Header
	if hdr.Visibility != "PUBLIC" || hdr.State != "ACTIVE" {
		return Result{}, apperrors.ErrNotFound
	}

	// policy_version covers channels/permissions; version covers name, description,
	// rules and topics (PATCH does not bump policy_version), so both key the cache.
	etag := strconv.FormatInt(hdr.PolicyVersion, 10) + "-" + strconv.FormatInt(hdr.Version, 10)
	if ifNoneMatch != "" && (ifNoneMatch == etag || ifNoneMatch == `"`+etag+`"`) {
		return Result{ETag: etag, NotModified: true}, nil
	}

	base := data.Everyone.Allow.AndNot(data.Everyone.Deny)
	if base.Has(role.BitAdministrator) {
		base = role.AllBits
	}

	overridesByChannel := make(map[uuid.UUID]ports.ChannelOverrideRow, len(data.Overrides))
	for _, o := range data.Overrides {
		overridesByChannel[o.ChannelID] = o
	}

	visibleByCat := make(map[uuid.UUID][]ChannelOut)
	var uncategorized []ChannelOut
	for _, ch := range data.Channels {
		var allow, deny role.PermissionSet
		if o, ok := overridesByChannel[ch.ID]; ok {
			allow, deny = o.Allow, o.Deny
		}
		if !role.GuestCanViewChannel(base, ch.Visibility, allow, deny) {
			continue
		}
		out := ChannelOut{
			ID: ch.ID, CategoryID: ch.CategoryID, Name: ch.Name, Slug: ch.Slug,
			ChannelType: ch.ChannelType, Visibility: ch.Visibility, Topic: ch.Topic,
			Position: ch.Position, NSFW: ch.NSFW,
		}
		if ch.CategoryID == nil {
			uncategorized = append(uncategorized, out)
			continue
		}
		visibleByCat[*ch.CategoryID] = append(visibleByCat[*ch.CategoryID], out)
	}

	categories := make([]CategoryOut, 0, len(data.Categories))
	for _, cat := range data.Categories {
		chans := visibleByCat[cat.ID]
		if len(chans) == 0 {
			continue
		}
		categories = append(categories, CategoryOut{
			ID: cat.ID, Name: cat.Name, Position: cat.Position, Channels: chans,
		})
	}
	// Preserve uncategorized channels under a synthetic empty category list append if needed —
	// plan: only categories with visible channels. Uncategorized with nil category_id are rare;
	// expose them as a trailing category-less group via Categories with empty Name only if present.
	if len(uncategorized) > 0 {
		categories = append(categories, CategoryOut{
			ID: uuid.Nil, Name: "", Position: 0, Channels: uncategorized,
		})
	}

	return Result{
		Header:     hdr,
		Categories: categories,
		ETag:       etag,
	}, nil
}

func mapResolveErr(err error) error {
	switch {
	case errors.Is(err, identityclient.ErrNotFound), errors.Is(err, identityclient.ErrInactive):
		return apperrors.ErrInactive
	case errors.Is(err, identityclient.ErrUnavailable):
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
