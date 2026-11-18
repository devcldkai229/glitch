package integration_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// TestMessageCreatedPayloadForNotification: the event carries what Notification
// fans out on (mentions, reply target author, thread root author).
func TestMessageCreatedPayloadForNotification(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	repo := postgres.NewMessageRepo(pool)
	community, channel := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	rootAuthor, replier, mentioned, role := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	root, err := repo.Send(ctx, sendInput(community, channel, rootAuthor, "root"))
	if err != nil {
		t.Fatal(err)
	}
	in := sendInput(community, channel, replier, "hi")
	in.ReplyToID = &root.ID
	in.Mentions = []ports.ParsedMention{
		{Type: message.MentionTypeUser, UserID: &mentioned},
		{Type: message.MentionTypeRole, RoleID: &role},
		{Type: message.MentionTypeEveryone},
	}
	reply, err := repo.Send(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := db.QueryRow(`SELECT payload FROM messaging.outbox_events WHERE event_type='message.created' AND aggregate_id=$1`, reply.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var p struct {
		ReplyToAuthorID    *string `json:"reply_to_author_id"`
		ThreadRootAuthorID *string `json:"thread_root_author_id"`
		Mentions           struct {
			UserIDs  []string `json:"user_ids"`
			RoleIDs  []string `json:"role_ids"`
			Everyone bool     `json:"everyone"`
		} `json:"mentions"`
		Seq int64 `json:"seq"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if p.ReplyToAuthorID == nil || *p.ReplyToAuthorID != rootAuthor.String() || p.ThreadRootAuthorID != nil {
		t.Fatalf("authors: reply_to=%v thread_root=%v", p.ReplyToAuthorID, p.ThreadRootAuthorID)
	}
	if len(p.Mentions.UserIDs) != 1 || p.Mentions.UserIDs[0] != mentioned.String() ||
		len(p.Mentions.RoleIDs) != 1 || p.Mentions.RoleIDs[0] != role.String() || !p.Mentions.Everyone || p.Seq != 2 {
		t.Fatalf("mentions/seq: %+v", p)
	}
}
