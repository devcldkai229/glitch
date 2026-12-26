// Package report serves message reports and the moderation queue (GL-ADR-056).
//
// A member who can read a community channel reports a message of someone
// else (once per message; a repeat returns the same report). Moderators are
// whoever Community grants MANAGE_MESSAGES on the message's channel: the
// queue of a community shows only the channels the caller moderates, and a
// decision (dismiss, or delete the message through the normal moderator
// delete) closes every open report of that message. Direct messages are not
// reportable here (no community moderates them).
package report

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/deletemessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// Limits.
const (
	MaxNote      = 500
	PerHour      = 20 // reports a member may file per hour
	DefaultLimit = 20
	MaxLimit     = 50
)

// Reasons a member may give.
var Reasons = map[string]bool{"SPAM": true, "HARASSMENT": true, "HATE": true, "SEXUAL": true, "VIOLENCE": true,
	"SELF_HARM": true, "MISINFORMATION": true, "OTHER": true}

// States of a report.
const (
	StateOpen      = "OPEN"
	StateDismissed = "DISMISSED"
	StateActioned  = "ACTIONED"
)

var categoryRe = regexp.MustCompile(`^[a-z_]{2,32}$`)

// ErrOwnMessage: a member cannot report their own message.
var ErrOwnMessage = errors.New("report: own message")

// ErrNotReportable: direct messages and deleted messages cannot be reported.
var ErrNotReportable = errors.New("report: not reportable")

// Handler holds the ports.
type Handler struct {
	Users    ports.UserResolver
	Authz    ports.AuthzChecker
	Batch    ports.AuthzBatchChecker
	Reports  ports.ReportRepository
	Messages ports.MessageRepository
	Limiter  ports.RateLimiter
	// Delete is the moderator delete used by the "delete" decision.
	Delete *deletemessage.Handler
	Now    func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// CreateInput files a report.
type CreateInput struct {
	Issuer, Subject      string
	ChannelID, MessageID uuid.UUID
	Reason, Note         string
}

// Create files a report; created=false when the caller had reported it already.
func (h *Handler) Create(ctx context.Context, in CreateInput) (ports.Report, bool, error) {
	reason := strings.ToUpper(strings.TrimSpace(in.Reason))
	note := strings.TrimSpace(in.Note)
	if in.ChannelID == uuid.Nil || in.MessageID == uuid.Nil || !Reasons[reason] || utf8.RuneCountInString(note) > MaxNote ||
		(reason == "OTHER" && note == "") {
		return ports.Report{}, false, apperrors.ErrInvalidInput
	}
	me, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return ports.Report{}, false, err
	}
	az, err := access.Channel(ctx, h.Authz, me, in.ChannelID, "VIEW_CHANNEL", "READ_HISTORY")
	if err != nil {
		return ports.Report{}, false, err
	}
	if az.CommunityID == uuid.Nil {
		return ports.Report{}, false, ErrNotReportable
	}
	m, err := h.Messages.GetByIDInChannel(ctx, in.ChannelID, in.MessageID)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.Report{}, false, apperrors.ErrNotFound
	}
	if err != nil {
		return ports.Report{}, false, err
	}
	if m.Status != message.StatusActive {
		return ports.Report{}, false, ErrNotReportable
	}
	if m.AuthorUserID != nil && *m.AuthorUserID == me {
		return ports.Report{}, false, ErrOwnMessage
	}
	if h.Limiter != nil {
		if err := h.Limiter.Allow(ctx, "msg-report:"+me.String(), PerHour, time.Hour); err != nil {
			return ports.Report{}, false, err
		}
	}
	r := ports.Report{ID: uuid.Must(uuid.NewV7()), CommunityID: m.CommunityID, ChannelID: in.ChannelID, MessageID: in.MessageID,
		ReporterID: me, Reason: reason, CreatedAt: h.now()}
	if note != "" {
		r.Note = &note
	}
	return h.Reports.Create(ctx, r)
}

// QueueInput pages a community's queue.
type QueueInput struct {
	Issuer, Subject string
	CommunityID     uuid.UUID
	State           string // OPEN (default) | DISMISSED | ACTIONED
	BeforeAt        *time.Time
	BeforeID        uuid.UUID
	Limit           int
}

// QueueItem is a reported message as a moderator sees it.
type QueueItem struct {
	ports.ReportQueueItem
	Message *ports.MessageDTO
}

// Queue returns the reports of the channels the caller moderates. A caller
// who moderates none of the community's reported channels gets an empty
// queue (not an error: they may simply have nothing to review).
func (h *Handler) Queue(ctx context.Context, in QueueInput) ([]QueueItem, error) {
	state := strings.ToUpper(in.State)
	if state == "" {
		state = StateOpen
	}
	if in.CommunityID == uuid.Nil || (state != StateOpen && state != StateDismissed && state != StateActioned) {
		return nil, apperrors.ErrInvalidInput
	}
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	me, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return nil, err
	}
	channels, err := h.Reports.QueueChannels(ctx, in.CommunityID, state)
	if err != nil || len(channels) == 0 {
		return nil, err
	}
	allowed, err := h.Batch.CheckBatch(ctx, me, channels, []string{"VIEW_CHANNEL", "MANAGE_MESSAGES"})
	if err != nil {
		return nil, access.MapAuthzErr(err)
	}
	var mine []uuid.UUID
	for _, c := range channels {
		if allowed[c] {
			mine = append(mine, c)
		}
	}
	if len(mine) == 0 {
		return nil, nil
	}
	beforeAt, beforeID := time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), uuid.Max
	if in.BeforeAt != nil {
		beforeAt, beforeID = *in.BeforeAt, in.BeforeID
	}
	items, err := h.Reports.Queue(ctx, in.CommunityID, state, mine, beforeAt, beforeID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]QueueItem, len(items))
	for i, it := range items {
		out[i].ReportQueueItem = it
		// The message as the moderator sees it (deleted ones come back tombstoned).
		if m, err := h.Messages.GetByIDInChannel(ctx, it.Report.ChannelID, it.Report.MessageID); err == nil {
			if dtos, err := h.Messages.Enrich(ctx, me, []message.Message{m}); err == nil && len(dtos) == 1 {
				out[i].Message = &dtos[0]
			}
		}
	}
	return out, nil
}

// ResolveInput decides on a reported message.
type ResolveInput struct {
	Issuer, Subject string
	ReportID        uuid.UUID
	Action          string // DISMISS | DELETE_MESSAGE
}

// ModerateInput is one finding of the Moderation service (GL-ADR-070).
type ModerateInput struct {
	ChannelID, MessageID uuid.UUID
	ContentRevision      int64
	Reason, Category     string
	Confidence           *float32
	Note                 string
	Hide                 bool
}

// Moderate files an AI finding in the queue and hides the message when asked.
// Only the Moderation service reaches it (its own internal key). It never
// deletes, and never touches a direct message.
func (h *Handler) Moderate(ctx context.Context, in ModerateInput) (ports.ModerationOutcome, error) {
	reason, note := strings.ToUpper(strings.TrimSpace(in.Reason)), strings.TrimSpace(in.Note)
	if in.ChannelID == uuid.Nil || in.MessageID == uuid.Nil || in.ContentRevision < 1 || !Reasons[reason] ||
		!categoryRe.MatchString(in.Category) || utf8.RuneCountInString(note) > MaxNote ||
		(in.Confidence != nil && !(*in.Confidence >= 0 && *in.Confidence <= 1)) {
		return ports.ModerationOutcome{}, apperrors.ErrInvalidInput
	}
	mi := ports.ModerationInput{ReportID: uuid.Must(uuid.NewV7()), ChannelID: in.ChannelID, MessageID: in.MessageID,
		ContentRevision: in.ContentRevision, Reason: reason, Category: in.Category, Confidence: in.Confidence, Hide: in.Hide, Now: h.now()}
	if note != "" {
		mi.Note = &note
	}
	out, err := h.Reports.Moderate(ctx, mi)
	if errors.Is(err, ports.ErrNotFound) {
		return out, apperrors.ErrNotFound
	}
	return out, err
}

// Appeal lets the author of a hidden message ask for a second look. The
// message must be theirs and hidden, otherwise 404; a repeat changes nothing.
func (h *Handler) Appeal(ctx context.Context, issuer, subject string, channelID, messageID uuid.UUID, note string) error {
	note = strings.TrimSpace(note)
	if channelID == uuid.Nil || messageID == uuid.Nil || utf8.RuneCountInString(note) > MaxNote {
		return apperrors.ErrInvalidInput
	}
	me, err := access.Actor(ctx, h.Users, issuer, subject)
	if err != nil {
		return err
	}
	if _, err := access.Channel(ctx, h.Authz, me, channelID, "VIEW_CHANNEL"); err != nil {
		return err
	}
	var n *string
	if note != "" {
		n = &note
	}
	ok, err := h.Reports.Appeal(ctx, channelID, messageID, me, n, h.now())
	if err == nil && !ok {
		return apperrors.ErrNotFound
	}
	return err
}

// Resolve applies a decision to every open report of the report's message.
// Someone who cannot moderate the channel gets 404 (the report stays hidden).
func (h *Handler) Resolve(ctx context.Context, in ResolveInput) (closed int64, err error) {
	action := strings.ToUpper(in.Action)
	if in.ReportID == uuid.Nil || (action != "DISMISS" && action != "DELETE_MESSAGE") {
		return 0, apperrors.ErrInvalidInput
	}
	me, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return 0, err
	}
	rep, err := h.Reports.Get(ctx, in.ReportID)
	if errors.Is(err, ports.ErrNotFound) {
		return 0, apperrors.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if _, err := access.Channel(ctx, h.Authz, me, rep.ChannelID, "VIEW_CHANNEL", "MANAGE_MESSAGES"); err != nil {
		return 0, err
	}
	state := StateDismissed
	if action == "DELETE_MESSAGE" {
		if h.Delete == nil {
			return 0, apperrors.ErrUnavailable
		}
		_, err := h.Delete.Handle(ctx, deletemessage.Input{Issuer: in.Issuer, Subject: in.Subject, ChannelID: rep.ChannelID, MessageID: rep.MessageID})
		if err != nil && !errors.Is(err, apperrors.ErrNotFound) { // already deleted: still close the reports
			return 0, err
		}
		state = StateActioned
	}
	return h.Reports.Resolve(ctx, rep.MessageID, state, me, h.now())
}
