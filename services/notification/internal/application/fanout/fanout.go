// Package fanout turns domain events from the durable bus into inbox rows
// (notification-api-plan §3, §4.1). It never fails open: when Community or
// Identity cannot filter recipients the event is retried (SQS redelivery,
// then DLQ), never delivered unfiltered.
package fanout

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
)

// ErrPoison marks an envelope that can never be processed (bad JSON, unknown
// schema version, missing ids). The consumer leaves it for the DLQ.
var ErrPoison = errors.New("fanout: poison message")

// SupportedSchema is the highest envelope schema_version understood.
const SupportedSchema = 1

// Envelope is the relay wire format (event-backbone §2.5).
type Envelope struct {
	EventID       string          `json:"event_id"`
	EventType     string          `json:"event_type"`
	SchemaVersion int             `json:"schema_version"`
	CommunityID   string          `json:"community_id"`
	ChannelID     string          `json:"channel_id"`
	OccurredAt    string          `json:"occurred_at"`
	Payload       json.RawMessage `json:"payload"`
}

// Handler processes one envelope.
type Handler struct {
	Store     ports.Store
	Prefs     ports.PreferenceStore
	Community ports.CommunityAuthz
	Blocks    ports.Blocks
	// Friends is needed for broadcast.started (nil: those events are skipped).
	Friends ports.Friends
	Now     func() time.Time
}

// Result says what one event did (logs and tests).
type Result struct {
	Inserted []ports.Item
	Skipped  bool // event type not handled here
	Updated  int64
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// Decode parses a raw bus message body.
func Decode(body []byte) (Envelope, error) {
	var env Envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return Envelope{}, fmt.Errorf("%w: %v", ErrPoison, err)
	}
	if env.SchemaVersion > SupportedSchema {
		return Envelope{}, fmt.Errorf("%w: schema_version %d", ErrPoison, env.SchemaVersion)
	}
	if _, err := uuid.Parse(env.EventID); err != nil || env.EventType == "" {
		return Envelope{}, fmt.Errorf("%w: event id/type", ErrPoison)
	}
	return env, nil
}

// Handle dispatches by event type. Unknown types are skipped (acked).
func (h *Handler) Handle(ctx context.Context, env Envelope) (Result, error) {
	switch env.EventType {
	case "message.created":
		return h.messageCreated(ctx, env)
	case "message.edited":
		return h.messageEdited(ctx, env)
	case "message.deleted":
		return h.messageDeleted(ctx, env)
	case "member.kicked", "member.banned":
		return h.removed(ctx, env)
	case "community.ownership_transferred":
		return h.system(ctx, env, "from_user_id", "community")
	case "member.joined":
		return h.joinRequested(ctx, env)
	case "member.left":
		return h.joinRejected(ctx, env)
	case "identity.user.deletion_started":
		return h.erase(ctx, env)
	case "identity.friend.requested":
		return h.friend(ctx, env, notification.TypeFriendRequest)
	case "identity.friend.accepted":
		return h.friend(ctx, env, notification.TypeFriendAccepted)
	case "broadcast.started":
		return h.liveStarted(ctx, env)
	case "payment.succeeded", "payment.failed", "payment.refunded", "payment.refund_failed":
		return h.payment(ctx, env)
	case "voice_memory.report.ready", "voice_memory.action_item.confirmed":
		return h.meetingNotes(ctx, env)
	case "catchup.digest_ready":
		return h.dailyDigest(ctx, env)
	}
	return Result{Skipped: true}, nil
}

// payment tells the payer that their money moved (GL-ADR-058). It is
// transactional: no preference silences it. A late success is not
// announced (its refund is), and a refused card was already answered on
// screen, so only asynchronous outcomes reach the bell. The preview is a
// small JSON object the client renders (no card number, no body).
func (h *Handler) payment(ctx context.Context, env Envelope) (Result, error) {
	var p struct {
		IntentID    string `json:"intent_id"`
		PayerID     string `json:"payer_id"`
		Purpose     string `json:"purpose"`
		Method      string `json:"method"`
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
		FailureCode string `json:"failure_code"`
		Late        bool   `json:"late"`
		Refund      *struct {
			Reason string `json:"reason"`
		} `json:"refund"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	recipient, intent := optID(p.PayerID), optID(p.IntentID)
	if recipient == nil || intent == nil {
		return Result{}, fmt.Errorf("%w: %s ids", ErrPoison, env.EventType)
	}
	if env.EventType == "payment.succeeded" && p.Late || env.EventType == "payment.failed" && p.Method == "CARD" {
		return Result{Skipped: true}, nil
	}
	preview := map[string]any{"purpose": p.Purpose, "amount_minor": p.AmountMinor, "currency": p.Currency}
	if p.FailureCode != "" {
		preview["failure_code"] = p.FailureCode
	}
	if p.Refund != nil && p.Refund.Reason != "" {
		preview["refund_reason"] = p.Refund.Reason
	}
	raw, _ := json.Marshal(preview)
	body, objectType, title := string(raw), "payment", env.EventType // the client maps the code to localized copy
	inserted, err := h.Store.Insert(ctx, []ports.NewNotification{{
		ID: uuid.Must(uuid.NewV7()), RecipientID: *recipient, SourceEventID: uuid.MustParse(env.EventID),
		Type: notification.TypePayment, ObjectType: &objectType, ObjectID: intent, Title: &title, BodyPreview: &body,
	}}, h.now())
	if err != nil {
		return Result{}, err
	}
	return Result{Inserted: inserted}, nil
}

// dailyDigest tells a user that their AI-5 daily digest is ready. The user
// opted in through Catch-up settings, so channel preferences do not apply.
// The payload carries ids and a date only, never digest text; Catch-up
// re-checks access to every community when the digest is opened.
func (h *Handler) dailyDigest(ctx context.Context, env Envelope) (Result, error) {
	var p struct {
		UserID       string   `json:"user_id"`
		LocalDate    string   `json:"local_date"`
		DigestIDs    []string `json:"digest_ids"`
		CommunityIDs []string `json:"community_ids"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	recipient := optID(p.UserID)
	if recipient == nil || len(p.DigestIDs) == 0 {
		return Result{}, fmt.Errorf("%w: %s ids", ErrPoison, env.EventType)
	}
	first := optID(p.DigestIDs[0])
	if first == nil {
		return Result{}, fmt.Errorf("%w: %s digest id", ErrPoison, env.EventType)
	}
	if _, err := time.Parse(time.DateOnly, p.LocalDate); err != nil {
		return Result{}, fmt.Errorf("%w: %s local_date", ErrPoison, env.EventType)
	}
	raw, _ := json.Marshal(map[string]any{"local_date": p.LocalDate, "communities": len(p.CommunityIDs)})
	body, objectType, title := string(raw), "daily_digest", env.EventType // the client maps the code to localized copy
	inserted, err := h.Store.Insert(ctx, []ports.NewNotification{{
		ID: uuid.Must(uuid.NewV7()), RecipientID: *recipient, SourceEventID: uuid.MustParse(env.EventID),
		Type: notification.TypeSystem, ObjectType: &objectType, ObjectID: first, Title: &title, BodyPreview: &body,
	}}, h.now())
	if err != nil {
		return Result{}, err
	}
	return Result{Inserted: inserted}, nil
}

type mentionsPayload struct {
	UserIDs  []string `json:"user_ids"`
	RoleIDs  []string `json:"role_ids"`
	Everyone bool     `json:"everyone"`
}

type messagePayload struct {
	ID                 string          `json:"id"`
	ChannelID          string          `json:"channel_id"`
	CommunityID        string          `json:"community_id"`
	AuthorID           string          `json:"author_id"`
	Body               *string         `json:"body"`
	Seq                int64           `json:"seq"`
	ContentRevision    int64           `json:"content_revision"`
	ThreadID           string          `json:"thread_id"`
	Mentions           mentionsPayload `json:"mentions"`
	ReplyToAuthorID    string          `json:"reply_to_author_id"`
	ThreadRootAuthorID string          `json:"thread_root_author_id"`
	// StickerName is set for a sticker message (Messaging adds it to message.created).
	StickerName *string `json:"sticker_name"`
	// DirectConversationID marks a 1:1 DM (GL-ADR-031): no community, no bell row.
	DirectConversationID string `json:"direct_conversation_id"`
}

// isDirect reports a DM create (it carries direct_conversation_id).
func (p messagePayload) isDirect() bool { return p.DirectConversationID != "" }

// directChange reports a DM edit/delete: Messaging writes community_id as an
// explicit JSON null for a DM message (a community message always has one).
func directChange(raw json.RawMessage) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return false
	}
	v, ok := m["community_id"]
	return ok && string(v) == "null"
}

func parseIDs(raw []string) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(raw))
	for _, s := range raw {
		if id, err := uuid.Parse(s); err == nil {
			out = append(out, id)
		}
	}
	return out
}

func optID(s string) *uuid.UUID {
	if id, err := uuid.Parse(s); err == nil {
		return &id
	}
	return nil
}

func (h *Handler) messageCreated(ctx context.Context, env Envelope) (Result, error) {
	var p messagePayload
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	if p.isDirect() {
		// DMs surface through the DM unread badge and realtime, not the bell.
		return Result{Skipped: true}, nil
	}
	ev := notification.MessageEvent{
		EventID: uuid.MustParse(env.EventID), Seq: p.Seq,
		MentionUsers: parseIDs(p.Mentions.UserIDs), MentionRoles: parseIDs(p.Mentions.RoleIDs),
		Everyone: p.Mentions.Everyone, ThreadID: optID(p.ThreadID),
		ReplyToAuthorID: optID(p.ReplyToAuthorID), ThreadRootAuthorID: optID(p.ThreadRootAuthorID),
	}
	ids := []*uuid.UUID{optID(p.ID), optID(p.ChannelID), optID(p.CommunityID), optID(p.AuthorID)}
	for _, id := range ids {
		if id == nil {
			return Result{}, fmt.Errorf("%w: message ids", ErrPoison)
		}
	}
	ev.MessageID, ev.ChannelID, ev.CommunityID, ev.AuthorID = *ids[0], *ids[1], *ids[2], *ids[3]
	if p.Body != nil {
		ev.Body = *p.Body
	}
	// A sticker has no text: the preview names the sticker instead of staying empty.
	if ev.Body == "" && p.StickerName != nil && *p.StickerName != "" {
		ev.Body = "Sticker: " + *p.StickerName
	}

	// @role: expand small roles only (N3); a truncated role creates no rows.
	var roleMembers []uuid.UUID
	for i, rid := range ev.MentionRoles {
		if i >= notification.MaxMentionedRoles {
			break
		}
		members, truncated, err := h.Community.RoleMembers(ctx, ev.CommunityID, rid, notification.MaxRoleMembers)
		if err != nil {
			return Result{}, err
		}
		if !truncated {
			roleMembers = append(roleMembers, members...)
		}
	}
	cands := notification.MessageCandidates(ev, roleMembers)
	if len(cands) == 0 {
		return Result{}, nil
	}
	recipients, err := h.filter(ctx, ev, cands)
	if err != nil {
		return Result{}, err
	}
	if len(recipients) == 0 {
		return Result{}, nil
	}
	now := h.now()
	preview := notification.Preview(ev.Body)
	var seq *int64
	if ev.Seq > 0 {
		seq = &ev.Seq
	}
	objType := "message"
	rows := make([]ports.NewNotification, 0, len(recipients))
	for _, c := range recipients {
		r := ports.NewNotification{
			ID: uuid.Must(uuid.NewV7()), RecipientID: c.UserID, SourceEventID: ev.EventID, Type: c.Type,
			CommunityID: &ev.CommunityID, ChannelID: &ev.ChannelID, ActorID: &ev.AuthorID,
			ObjectType: &objType, ObjectID: &ev.MessageID, ObjectSeq: seq, ThreadID: ev.ThreadID,
		}
		if preview != "" {
			r.BodyPreview = &preview
		}
		rows = append(rows, r)
	}
	inserted, err := h.Store.Insert(ctx, rows, now)
	if err != nil {
		return Result{}, err
	}
	return Result{Inserted: inserted}, nil
}

// filter applies, in this order: channel ACL (#64 VIEW_CHANNEL), blocks in
// either direction (FR-005), then preferences (mute, in-app, mentions-only).
func (h *Handler) filter(ctx context.Context, ev notification.MessageEvent, cands []notification.Candidate) ([]notification.Candidate, error) {
	ids := make([]uuid.UUID, len(cands))
	for i, c := range cands {
		ids[i] = c.UserID
	}
	allowed, err := h.Community.CheckUsers(ctx, ev.ChannelID, ids, []string{"VIEW_CHANNEL"})
	if err != nil {
		return nil, err
	}
	visible := ids[:0:0]
	for _, id := range ids {
		if allowed[id] {
			visible = append(visible, id)
		}
	}
	if len(visible) == 0 {
		return nil, nil
	}
	blocked, err := h.Blocks.Blocked(ctx, ev.AuthorID, visible)
	if err != nil {
		return nil, err
	}
	prefs, err := h.Prefs.ForRecipients(ctx, visible, &ev.CommunityID, &ev.ChannelID)
	if err != nil {
		return nil, err
	}
	now := h.now()
	out := make([]notification.Candidate, 0, len(visible))
	for _, c := range cands {
		if !allowed[c.UserID] || blocked[c.UserID] {
			continue
		}
		eff := preference.Resolve(prefs, c.UserID, ev.CommunityID, ev.ChannelID, now)
		if !eff.AllowsActivity(c.Type == notification.TypeMention) {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

func (h *Handler) messageEdited(ctx context.Context, env Envelope) (Result, error) {
	var p messagePayload
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	if directChange(env.Payload) {
		return Result{Skipped: true}, nil // no notification exists for a DM message
	}
	id := optID(p.ID)
	if id == nil {
		return Result{}, fmt.Errorf("%w: message id", ErrPoison)
	}
	// No body = not VISIBLE any more (moderation): drop the stored preview.
	var preview *string
	if p.Body != nil {
		if s := notification.Preview(*p.Body); s != "" {
			preview = &s
		}
	}
	if p.ContentRevision < 2 {
		return Result{}, fmt.Errorf("%w: content_revision", ErrPoison) // revision 1 is the original
	}
	n, err := h.Store.OnMessageChanged(ctx, *id, p.ContentRevision, preview, false, h.now())
	return Result{Updated: n}, err
}

func (h *Handler) messageDeleted(ctx context.Context, env Envelope) (Result, error) {
	var p messagePayload
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	if directChange(env.Payload) {
		return Result{Skipped: true}, nil
	}
	id := optID(p.ID)
	if id == nil {
		return Result{}, fmt.Errorf("%w: message id", ErrPoison)
	}
	n, err := h.Store.OnMessageChanged(ctx, *id, 0, nil, true, h.now())
	return Result{Updated: n}, err
}

// system creates one SYSTEM row for the user named by recipientField. The
// moderator is never recorded (plan §3: no moderator identity leak).
func (h *Handler) system(ctx context.Context, env Envelope, recipientField, objectType string) (Result, error) {
	var p map[string]any
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	str := func(k string) string { s, _ := p[k].(string); return s }
	recipient, community := optID(str(recipientField)), optID(str("community_id"))
	if recipient == nil || community == nil {
		return Result{}, fmt.Errorf("%w: %s ids", ErrPoison, env.EventType)
	}
	now := h.now()
	title := env.EventType // the client maps the event code to localized copy
	inserted, err := h.Store.Insert(ctx, []ports.NewNotification{{
		ID: uuid.Must(uuid.NewV7()), RecipientID: *recipient, SourceEventID: uuid.MustParse(env.EventID),
		Type: notification.TypeSystem, CommunityID: community, ObjectType: &objectType, ObjectID: community,
		Title: &title,
	}}, now)
	if err != nil {
		return Result{}, err
	}
	return Result{Inserted: inserted}, nil
}

// joinRequested turns a PENDING member.joined (a join request, from an
// APPROVAL community or an approval-required invite) into one SYSTEM row per
// approver. Community names the approvers (owner + MANAGE_MEMBERS) in the
// event, so Notification never decides who may approve. ACTIVE joins are skipped.
func (h *Handler) joinRequested(ctx context.Context, env Envelope) (Result, error) {
	var p struct {
		CommunityID  string   `json:"community_id"`
		UserID       string   `json:"user_id"`
		MembershipID string   `json:"membership_id"`
		Status       string   `json:"status"`
		Via          string   `json:"via"`
		ActorUserID  string   `json:"actor_user_id"`
		Approvers    []string `json:"approver_user_ids"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	if p.Status == "ACTIVE" && p.Via == "approve" {
		// The requester learns their request was accepted (realtime via notification.created).
		return h.joinOutcome(ctx, env, p.UserID, p.CommunityID, p.MembershipID, p.ActorUserID, "member.join_approved")
	}
	if p.Status != "PENDING" || len(p.Approvers) == 0 {
		return Result{Skipped: true}, nil
	}
	community, requester, membership := optID(p.CommunityID), optID(p.UserID), optID(p.MembershipID)
	if community == nil || requester == nil || membership == nil {
		return Result{}, fmt.Errorf("%w: %s ids", ErrPoison, env.EventType)
	}
	title := "member.join_requested" // the client maps the code to localized copy
	objectType := "membership"
	rows := make([]ports.NewNotification, 0, len(p.Approvers))
	seen := map[uuid.UUID]bool{}
	for _, a := range p.Approvers {
		id := optID(a)
		if id == nil || *id == *requester || seen[*id] {
			continue
		}
		seen[*id] = true
		rows = append(rows, ports.NewNotification{
			ID: uuid.Must(uuid.NewV7()), RecipientID: *id, SourceEventID: uuid.MustParse(env.EventID),
			Type: notification.TypeSystem, CommunityID: community, ActorID: requester,
			ObjectType: &objectType, ObjectID: membership, Title: &title,
		})
	}
	if len(rows) == 0 {
		return Result{Skipped: true}, nil
	}
	inserted, err := h.Store.Insert(ctx, rows, h.now())
	if err != nil {
		return Result{}, err
	}
	return Result{Inserted: inserted}, nil
}

// joinRejected tells a requester their join request was declined
// (member.left with reason "rejected"); other departures are skipped.
func (h *Handler) joinRejected(ctx context.Context, env Envelope) (Result, error) {
	var p struct {
		CommunityID  string `json:"community_id"`
		UserID       string `json:"user_id"`
		MembershipID string `json:"membership_id"`
		Reason       string `json:"reason"`
		ActorUserID  string `json:"actor_user_id"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	if p.Reason != "rejected" {
		return Result{Skipped: true}, nil
	}
	return h.joinOutcome(ctx, env, p.UserID, p.CommunityID, p.MembershipID, p.ActorUserID, "member.join_rejected")
}

// joinOutcome writes one SYSTEM row to the requester; the actor (approver) is
// optional because older events did not carry it.
func (h *Handler) joinOutcome(ctx context.Context, env Envelope, userID, communityID, membershipID, actorID, code string) (Result, error) {
	user, community, membership := optID(userID), optID(communityID), optID(membershipID)
	if user == nil || community == nil || membership == nil {
		return Result{}, fmt.Errorf("%w: %s ids", ErrPoison, env.EventType)
	}
	objectType := "membership"
	inserted, err := h.Store.Insert(ctx, []ports.NewNotification{{
		ID: uuid.Must(uuid.NewV7()), RecipientID: *user, SourceEventID: uuid.MustParse(env.EventID),
		Type: notification.TypeSystem, CommunityID: community, ActorID: optID(actorID),
		ObjectType: &objectType, ObjectID: membership, Title: &code,
	}}, h.now())
	if err != nil {
		return Result{}, err
	}
	return Result{Inserted: inserted}, nil
}

// removed handles member.kicked / member.banned: the member's message
// notifications of that community lose their previews (they can no longer read
// those channels, N5), then the member gets one SYSTEM row.
func (h *Handler) removed(ctx context.Context, env Envelope) (Result, error) {
	var p struct {
		UserID      string `json:"user_id"`
		CommunityID string `json:"community_id"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	user, community := optID(p.UserID), optID(p.CommunityID)
	if user == nil || community == nil {
		return Result{}, fmt.Errorf("%w: %s ids", ErrPoison, env.EventType)
	}
	n, err := h.Store.CancelMemberMessages(ctx, *user, *community, h.now())
	if err != nil {
		return Result{}, err
	}
	res, err := h.system(ctx, env, "user_id", "community")
	res.Updated = n
	return res, err
}

// erase runs Notification's step of the account erasure saga (batched,
// idempotent: a replay finds nothing left and answers again).
func (h *Handler) erase(ctx context.Context, env Envelope) (Result, error) {
	var p struct {
		UserID    string   `json:"user_id"`
		RequestID string   `json:"request_id"`
		Services  []string `json:"services"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	user, request := optID(p.UserID), optID(p.RequestID)
	if user == nil || request == nil {
		return Result{}, fmt.Errorf("%w: erasure ids", ErrPoison)
	}
	if len(p.Services) > 0 && !slices.Contains(p.Services, "notification") {
		return Result{Skipped: true}, nil
	}
	for i := 0; i < 1000; i++ {
		done, err := h.Store.EraseUserStep(ctx, *user, *request, h.now())
		if err != nil || done {
			return Result{}, err
		}
	}
	return Result{}, fmt.Errorf("fanout: erasure of %s not finished", *request)
}

// friend writes one FRIEND_REQUEST / FRIEND_ACCEPTED row for payload user_id
// (Identity names the recipient; the actor is the requester or the accepter).
// A block in either direction drops it (FR-005); the bell's in-app switch
// (GLOBAL preference) applies like any activity.
func (h *Handler) friend(ctx context.Context, env Envelope, t notification.Type) (Result, error) {
	var p struct {
		UserID       string `json:"user_id"`
		ActorUserID  string `json:"actor_user_id"`
		FriendshipID string `json:"friendship_id"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	recipient, actor, friendship := optID(p.UserID), optID(p.ActorUserID), optID(p.FriendshipID)
	if recipient == nil || actor == nil || friendship == nil || *recipient == *actor {
		return Result{}, fmt.Errorf("%w: %s ids", ErrPoison, env.EventType)
	}
	blocked, err := h.Blocks.Blocked(ctx, *actor, []uuid.UUID{*recipient})
	if err != nil {
		return Result{}, err
	}
	if blocked[*recipient] {
		return Result{Skipped: true}, nil
	}
	prefs, err := h.Prefs.ForRecipients(ctx, []uuid.UUID{*recipient}, nil, nil)
	if err != nil {
		return Result{}, err
	}
	if !preference.Resolve(prefs, *recipient, uuid.Nil, uuid.Nil, h.now()).AllowsActivity(false) {
		return Result{Skipped: true}, nil
	}
	objectType, title := "friendship", env.EventType // the client maps the code to localized copy
	inserted, err := h.Store.Insert(ctx, []ports.NewNotification{{
		ID: uuid.Must(uuid.NewV7()), RecipientID: *recipient, SourceEventID: uuid.MustParse(env.EventID),
		Type: t, ActorID: actor, ObjectType: &objectType, ObjectID: friendship, Title: &title,
	}}, h.now())
	if err != nil {
		return Result{}, err
	}
	return Result{Inserted: inserted}, nil
}

// maxMeetingRecipients bounds one report.ready fanout (a voice room is small).
const maxMeetingRecipients = 200

// meetingNotes handles AI-11 Voice Memory events (GL-ADR-064). Payloads carry
// ids only, never meeting text: report.ready tells each participant that the
// notes of a meeting they took part in are ready; action_item.confirmed tells
// the assignee (not when they confirmed it themselves). Recipients must still
// see the channel (Community, fail closed) and the channel's activity
// preferences apply. Voice Memory re-checks access when the notes are opened.
func (h *Handler) meetingNotes(ctx context.Context, env Envelope) (Result, error) {
	var p struct {
		SessionID      string   `json:"session_id"`
		Status         string   `json:"status"`
		ParticipantIDs []string `json:"participant_ids"`
		ItemID         string   `json:"item_id"`
		AssigneeID     string   `json:"assignee_id"`
		ConfirmedBy    string   `json:"confirmed_by"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	session, community, channel := optID(p.SessionID), optID(env.CommunityID), optID(env.ChannelID)
	if session == nil || community == nil || channel == nil {
		return Result{}, fmt.Errorf("%w: %s ids", ErrPoison, env.EventType)
	}
	var recipients []uuid.UUID
	var actor *uuid.UUID
	preview := map[string]any{}
	switch env.EventType {
	case "voice_memory.report.ready":
		for _, raw := range p.ParticipantIDs {
			if u := optID(raw); u != nil && !slices.Contains(recipients, *u) && len(recipients) < maxMeetingRecipients {
				recipients = append(recipients, *u)
			}
		}
		preview["status"] = p.Status
	default: // voice_memory.action_item.confirmed
		assignee, item := optID(p.AssigneeID), optID(p.ItemID)
		if assignee == nil || item == nil {
			return Result{}, fmt.Errorf("%w: %s ids", ErrPoison, env.EventType)
		}
		actor = optID(p.ConfirmedBy)
		if actor != nil && *actor == *assignee {
			return Result{Skipped: true}, nil
		}
		recipients = []uuid.UUID{*assignee}
		preview["item_id"] = item.String()
	}
	if len(recipients) == 0 {
		return Result{Skipped: true}, nil
	}
	allowed, err := h.Community.CheckUsers(ctx, *channel, recipients, []string{"VIEW_CHANNEL"})
	if err != nil {
		return Result{}, err
	}
	visible := recipients[:0:0]
	for _, u := range recipients {
		if allowed[u] {
			visible = append(visible, u)
		}
	}
	if len(visible) == 0 {
		return Result{Skipped: true}, nil
	}
	prefs, err := h.Prefs.ForRecipients(ctx, visible, community, channel)
	if err != nil {
		return Result{}, err
	}
	now := h.now()
	raw, _ := json.Marshal(preview)
	body, objectType, title := string(raw), "meeting", env.EventType // the client maps the code to localized copy
	rows := make([]ports.NewNotification, 0, len(visible))
	for _, u := range visible {
		if !preference.Resolve(prefs, u, *community, *channel, now).AllowsActivity(false) {
			continue
		}
		rows = append(rows, ports.NewNotification{
			ID: uuid.Must(uuid.NewV7()), RecipientID: u, SourceEventID: uuid.MustParse(env.EventID),
			Type: notification.TypeMeetingNotes, CommunityID: community, ChannelID: channel, ActorID: actor,
			ObjectType: &objectType, ObjectID: session, Title: &title, BodyPreview: &body,
		})
	}
	if len(rows) == 0 {
		return Result{Skipped: true}, nil
	}
	inserted, err := h.Store.Insert(ctx, rows, now)
	if err != nil {
		return Result{}, err
	}
	return Result{Inserted: inserted}, nil
}
