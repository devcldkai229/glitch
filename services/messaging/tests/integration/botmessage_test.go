package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/botmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/google/uuid"
)

// TestBotMessageLifecycle: an assistant reply is stored as kind=BOT under the
// assistant author, replays on the same client_message_id, carries kind and the
// asker in message.created, and retract tombstones only assistant messages.
func TestBotMessageLifecycle(t *testing.T) {
	pool, db := migrated(t)
	repo := postgres.NewMessageRepo(pool)
	ctx := context.Background()
	community, channel, asker := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	q, err := repo.Send(ctx, sendInput(community, channel, asker, "how do I join voice?"))
	if err != nil {
		t.Fatal(err)
	}
	h := &botmessage.Handler{Repo: repo}
	in := botmessage.PostInput{ChannelID: channel, ReplyToID: q.ID, ClientMessageID: uuid.Must(uuid.NewV7()), Body: "Open the voice channel."}
	res, err := h.Post(ctx, in)
	if err != nil || res.Replayed || res.Message.ChannelSeq != 2 {
		t.Fatalf("post: %v %+v", err, res)
	}
	var kind, author, format string
	if err := db.QueryRow(`SELECT kind, author_user_id::text, body_format FROM messaging.messages WHERE id=$1`, res.Message.ID).
		Scan(&kind, &author, &format); err != nil {
		t.Fatal(err)
	}
	if kind != "BOT" || author != message.AssistantUserID.String() || format != "MARKDOWN" {
		t.Fatalf("stored kind=%s author=%s format=%s", kind, author, format)
	}
	if got := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.created'
		AND payload->>'id'=$1 AND payload->>'kind'='BOT' AND payload->>'reply_to_author_id'=$2`,
		res.Message.ID.String(), asker.String()); got != 1 {
		t.Fatalf("message.created with kind and reply author: %d", got)
	}

	again, err := h.Post(ctx, in)
	if err != nil || !again.Replayed || again.Message.ID != res.Message.ID {
		t.Fatalf("replay: %v %+v", err, again)
	}
	if last, _ := repo.LastSeq(ctx, channel); last != 2 {
		t.Fatalf("replay consumed a seq: %d", last)
	}

	if _, err := h.Retract(ctx, channel, q.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("retracting the asker's message: %v", err)
	}
	if st, _, _ := messageState(t, db, q.ID); st != "ACTIVE" {
		t.Fatalf("asker message status=%s", st)
	}
	if _, err := h.Retract(ctx, channel, res.Message.ID); err != nil {
		t.Fatalf("retract: %v", err)
	}
	if st, body, _ := messageState(t, db, res.Message.ID); st != "DELETED" || body != nil {
		t.Fatalf("retracted status=%s body=%v", st, body)
	}
	// A deleted question cannot receive a new answer.
	if _, err := h.Post(ctx, botmessage.PostInput{ChannelID: channel, ReplyToID: res.Message.ID, ClientMessageID: uuid.Must(uuid.NewV7()), Body: "x"}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("reply to deleted: %v", err)
	}
}
