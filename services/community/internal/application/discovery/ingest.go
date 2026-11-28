package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/google/uuid"
)

func isNotFound(err error) bool { return errors.Is(err, postgres.ErrNotFound) }

// Consumer folds domain events into the discovery read models. Every event
// of a non-public community or a non-guest-visible / NSFW channel is
// acknowledged and dropped; direct messages never count; no body is read.
type Consumer struct {
	Repo  *postgres.DiscoveryRepo
	Guest *GuestCatalog
	Now   func() time.Time
}

type envelope struct {
	EventID    uuid.UUID       `json:"event_id"`
	EventType  string          `json:"event_type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

type messagePayload struct {
	ID            uuid.UUID   `json:"id"`
	ChannelID     uuid.UUID   `json:"channel_id"`
	CommunityID   *uuid.UUID  `json:"community_id"`
	AuthorID      uuid.UUID   `json:"author_id"`
	ThreadID      *uuid.UUID  `json:"thread_id"`
	AttachmentIDs []uuid.UUID `json:"attachment_ids"`
}

type threadPayload struct {
	ThreadID      uuid.UUID  `json:"thread_id"`
	ChannelID     uuid.UUID  `json:"channel_id"`
	CommunityID   *uuid.UUID `json:"community_id"`
	RootMessageID *uuid.UUID `json:"root_message_id"`
	CreatedBy     *uuid.UUID `json:"created_by"`
	Name          string     `json:"name"`
	State         string     `json:"state"`
	ReplyCount    int        `json:"reply_count"`
}

type memberPayload struct {
	CommunityID uuid.UUID `json:"community_id"`
	UserID      uuid.UUID `json:"user_id"`
}

// HandleMessage applies one SNS→SQS envelope. A nil error deletes it.
func (c *Consumer) HandleMessage(ctx context.Context, body []byte) error {
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil || env.EventID == uuid.Nil {
		return nil // not ours / malformed: never block the queue
	}
	at := env.OccurredAt
	if at.IsZero() {
		at = c.now()
	}
	switch env.EventType {
	case "message.created":
		var p messagePayload
		if json.Unmarshal(env.Payload, &p) != nil || p.CommunityID == nil {
			return nil // DMs have no community
		}
		if _, ok, err := c.Guest.PublicChannel(ctx, *p.CommunityID, p.ChannelID); err != nil || !ok {
			return err
		}
		d := postgres.ActivityDelta{Messages: 1, Attachments: len(p.AttachmentIDs)}
		if p.ThreadID != nil {
			d.Replies = 1
		}
		_, err := c.Repo.ApplyActivity(ctx, env.EventID, *p.CommunityID, at, d, p.AuthorID)
		return err
	case "thread.created", "thread.updated":
		var p threadPayload
		if json.Unmarshal(env.Payload, &p) != nil || p.CommunityID == nil || p.ThreadID == uuid.Nil {
			return nil
		}
		if _, ok, err := c.Guest.PublicChannel(ctx, *p.CommunityID, p.ChannelID); err != nil || !ok {
			return err
		}
		if p.State == "LOCKED" {
			return c.Repo.DeleteThread(ctx, p.ThreadID)
		}
		if env.EventType == "thread.created" {
			author := uuid.Nil
			if p.CreatedBy != nil {
				author = *p.CreatedBy
			}
			if _, err := c.Repo.ApplyActivity(ctx, env.EventID, *p.CommunityID, at, postgres.ActivityDelta{Threads: 1}, author); err != nil {
				return err
			}
		}
		if strings.TrimSpace(p.Name) == "" {
			// Unnamed threads have no public title to show.
			return c.Repo.DeleteThread(ctx, p.ThreadID)
		}
		return c.Repo.UpsertThread(ctx, postgres.PublicThread{
			ThreadID: p.ThreadID, CommunityID: *p.CommunityID, ChannelID: p.ChannelID, RootMessageID: p.RootMessageID,
			CreatedBy: p.CreatedBy, Name: p.Name, ReplyCount: p.ReplyCount, CreatedAt: at, LastActivityAt: at,
		})
	case "message.deleted":
		var p messagePayload
		if json.Unmarshal(env.Payload, &p) != nil || p.ID == uuid.Nil {
			return nil
		}
		return c.Repo.DeleteThreadsByRoot(ctx, p.ID)
	case "message.author_purged":
		var p struct {
			AuthorID uuid.UUID `json:"author_id"`
		}
		if json.Unmarshal(env.Payload, &p) != nil || p.AuthorID == uuid.Nil {
			return nil
		}
		return c.Repo.DeleteThreadsByAuthor(ctx, p.AuthorID)
	case "member.joined", "member.left":
		var p memberPayload
		if json.Unmarshal(env.Payload, &p) != nil || p.CommunityID == uuid.Nil {
			return nil
		}
		if _, public, err := c.Guest.Channels(ctx, p.CommunityID); err != nil || !public {
			return err
		}
		d := postgres.ActivityDelta{Joins: 1}
		if env.EventType == "member.left" {
			d = postgres.ActivityDelta{Leaves: 1}
		}
		_, err := c.Repo.ApplyActivity(ctx, env.EventID, p.CommunityID, at, d, uuid.Nil)
		return err
	}
	return nil
}

func (c *Consumer) now() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}
