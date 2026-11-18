// Package prefs serves notification preferences (#8–#10, FR-052/053). Rows
// belong to the caller only; ids in the body name the scope, they never pick
// another user.
package prefs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/application/inbox"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
)

// Errors mapped by the HTTP adapter (inbox errors are reused for actor checks).
var (
	ErrInvalidInput = errors.New("prefs: invalid input")
	ErrVersion      = errors.New("prefs: version conflict")
	ErrLimit        = errors.New("prefs: too many overrides")
)

// Bounds.
const (
	MaxRowsPerUser = 500
	ListLimit      = MaxRowsPerUser // #8 returns every row
	MaxMute        = 366 * 24 * time.Hour
)

// Handler holds the preference ports.
type Handler struct {
	Users ports.UserResolver
	Store ports.PreferenceStore
	Now   func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// List is #8.
func (h *Handler) List(ctx context.Context, who inbox.Who, communityID *uuid.UUID) ([]preference.Preference, error) {
	me, err := inbox.Actor(ctx, h.Users, who.Issuer, who.Subject)
	if err != nil {
		return nil, err
	}
	return h.Store.ListForUser(ctx, me, communityID, ListLimit)
}

// PutInput is #9.
type PutInput struct {
	inbox.Who
	Scope           preference.ScopeType
	CommunityID     *uuid.UUID
	ChannelID       *uuid.UUID
	MuteUntil       *time.Time
	MentionsOnly    bool
	DeliverInApp    bool
	DeliverEmail    bool
	QuietHours      json.RawMessage
	DigestMode      preference.DigestMode
	ExpectedVersion *int64 // If-Match; nil = create
}

var hhmm = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// quietHours is the only accepted quiet_hours shape (applies to email, N3).
type quietHours struct {
	Start string `json:"start"`
	End   string `json:"end"`
	TZ    string `json:"tz"`
}

func validScope(scope preference.ScopeType, communityID, channelID *uuid.UUID) bool {
	switch scope {
	case preference.ScopeGlobal:
		return communityID == nil && channelID == nil
	case preference.ScopeCommunity:
		return communityID != nil && channelID == nil
	case preference.ScopeChannel:
		return communityID != nil && channelID != nil
	}
	return false
}

func (in PutInput) validate(now time.Time) error {
	if !validScope(in.Scope, in.CommunityID, in.ChannelID) {
		return ErrInvalidInput
	}
	if in.DigestMode != "" && !in.DigestMode.Valid() {
		return ErrInvalidInput
	}
	if in.MuteUntil != nil && in.MuteUntil.After(now.Add(MaxMute)) {
		return ErrInvalidInput
	}
	if len(in.QuietHours) > 0 && string(in.QuietHours) != "null" {
		var q quietHours
		dec := json.NewDecoder(bytes.NewReader(in.QuietHours))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&q); err != nil || !hhmm.MatchString(q.Start) || !hhmm.MatchString(q.End) {
			return ErrInvalidInput
		}
		if _, err := time.LoadLocation(q.TZ); err != nil || q.TZ == "" || len(q.TZ) > 64 {
			return ErrInvalidInput
		}
	}
	return nil
}

// Put is #9.
func (h *Handler) Put(ctx context.Context, in PutInput) (preference.Preference, error) {
	now := h.now()
	if err := in.validate(now); err != nil {
		return preference.Preference{}, err
	}
	me, err := inbox.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return preference.Preference{}, err
	}
	digest := in.DigestMode
	if digest == "" {
		digest = preference.DigestOff
	}
	quiet := in.QuietHours
	if string(quiet) == "null" {
		quiet = nil
	}
	p, err := h.Store.Upsert(ctx, preference.Preference{
		UserID: me, ScopeType: in.Scope, CommunityID: in.CommunityID, ChannelID: in.ChannelID,
		MuteUntil: in.MuteUntil, MentionsOnly: in.MentionsOnly, DeliverInApp: in.DeliverInApp,
		DeliverEmail: in.DeliverEmail, QuietHours: quiet, DigestMode: digest,
	}, in.ExpectedVersion, MaxRowsPerUser, now)
	switch {
	case errors.Is(err, ports.ErrVersion):
		return preference.Preference{}, ErrVersion
	case errors.Is(err, ports.ErrLimit):
		return preference.Preference{}, ErrLimit
	}
	return p, err
}

// Delete is #10: back to the inherited preference.
func (h *Handler) Delete(ctx context.Context, who inbox.Who, scope preference.ScopeType, communityID, channelID *uuid.UUID) error {
	if !validScope(scope, communityID, channelID) {
		return ErrInvalidInput
	}
	me, err := inbox.Actor(ctx, h.Users, who.Issuer, who.Subject)
	if err != nil {
		return err
	}
	return h.Store.Delete(ctx, me, scope, communityID, channelID)
}
