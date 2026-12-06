package unit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/botmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// botRepo is an in-memory MessageRepository covering what botmessage uses.
type botRepo struct {
	ports.MessageRepository
	mu       sync.Mutex
	msgs     map[uuid.UUID]message.Message
	sendErr  error
	lastSend ports.SendInput
}

func newBotRepo() *botRepo { return &botRepo{msgs: map[uuid.UUID]message.Message{}} }

func (r *botRepo) put(m message.Message) { r.mu.Lock(); r.msgs[m.ID] = m; r.mu.Unlock() }

func (r *botRepo) FindByClientDedup(_ context.Context, ch, author, cmid uuid.UUID) (message.Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.msgs {
		if m.ChannelID == ch && m.AuthorUserID != nil && *m.AuthorUserID == author &&
			m.ClientMessageID != nil && *m.ClientMessageID == cmid {
			return m, nil
		}
	}
	return message.Message{}, ports.ErrNotFound
}

func (r *botRepo) GetByIDInChannel(_ context.Context, ch, id uuid.UUID) (message.Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.msgs[id]
	if !ok || m.ChannelID != ch {
		return message.Message{}, ports.ErrNotFound
	}
	return m, nil
}

func (r *botRepo) Send(_ context.Context, in ports.SendInput) (message.Message, error) {
	r.mu.Lock()
	r.lastSend = in
	err := r.sendErr
	r.mu.Unlock()
	if err != nil {
		return message.Message{}, err
	}
	author, cmid, body := in.AuthorUserID, in.ClientMessageID, in.BodyText
	m := message.Message{
		ID: in.MessageID, CommunityID: in.CommunityID, ChannelID: in.ChannelID, ChannelSeq: 7,
		AuthorUserID: &author, ClientMessageID: &cmid, BodyText: &body, BodyFormat: in.BodyFormat,
		ReplyToMessageID: in.ReplyToID, Kind: in.Kind, Status: message.StatusActive,
		ModerationState: message.ModerationVisible,
	}
	r.put(m)
	return m, nil
}

func (r *botRepo) Delete(_ context.Context, ch, id, actor uuid.UUID, asMod bool, _ uuid.UUID, _ time.Time) (message.Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.msgs[id]
	if !ok || m.ChannelID != ch || m.Status != message.StatusActive {
		return message.Message{}, ports.ErrNotFound
	}
	if !asMod && (m.AuthorUserID == nil || *m.AuthorUserID != actor) {
		return message.Message{}, ports.ErrNotFound
	}
	m.Status = message.StatusDeleted
	r.msgs[id] = m
	return m, nil
}

func userMessage(ch, community uuid.UUID) message.Message {
	author := uuid.Must(uuid.NewV7())
	body := "how do I join voice?"
	return message.Message{
		ID: uuid.Must(uuid.NewV7()), CommunityID: community, ChannelID: ch, AuthorUserID: &author,
		BodyText: &body, Kind: message.KindUser, Status: message.StatusActive,
		ModerationState: message.ModerationVisible,
	}
}

func TestBotPost_RepliesAsAssistantInTargetCommunity(t *testing.T) {
	t.Parallel()
	repo := newBotRepo()
	ch, community := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	q := userMessage(ch, community)
	repo.put(q)
	h := &botmessage.Handler{Repo: repo}
	in := botmessage.PostInput{ChannelID: ch, ReplyToID: q.ID, ClientMessageID: uuid.Must(uuid.NewV7()), Body: " Open the channel. "}

	res, err := h.Post(context.Background(), in)
	if err != nil || res.Replayed {
		t.Fatalf("post: %v replayed=%v", err, res.Replayed)
	}
	s := repo.lastSend
	if s.AuthorUserID != message.AssistantUserID || s.Kind != message.KindBot || s.CommunityID != community ||
		s.ReplyToID == nil || *s.ReplyToID != q.ID || s.BodyText != "Open the channel." {
		t.Fatalf("unexpected send input: %+v", s)
	}

	again, err := h.Post(context.Background(), in)
	if err != nil || !again.Replayed || again.Message.ID != res.Message.ID {
		t.Fatalf("replay: %v %+v", err, again)
	}
	in.Body = "different"
	if _, err := h.Post(context.Background(), in); !errors.Is(err, apperrors.ErrIdempotencyMismatch) {
		t.Fatalf("mismatch: got %v", err)
	}
}

func TestBotPost_RejectsBadTargets(t *testing.T) {
	t.Parallel()
	repo := newBotRepo()
	ch := uuid.Must(uuid.NewV7())
	dm := userMessage(ch, uuid.Nil)
	deleted := userMessage(ch, uuid.Must(uuid.NewV7()))
	deleted.Status = message.StatusDeleted
	restricted := userMessage(ch, uuid.Must(uuid.NewV7()))
	restricted.ModerationState = message.ModerationRestricted
	other := userMessage(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()))
	for _, m := range []message.Message{dm, deleted, restricted, other} {
		repo.put(m)
	}
	h := &botmessage.Handler{Repo: repo}
	for name, target := range map[string]uuid.UUID{
		"dm": dm.ID, "deleted": deleted.ID, "restricted": restricted.ID,
		"other_channel": other.ID, "missing": uuid.Must(uuid.NewV7()),
	} {
		_, err := h.Post(context.Background(), botmessage.PostInput{
			ChannelID: ch, ReplyToID: target, ClientMessageID: uuid.Must(uuid.NewV7()), Body: "x",
		})
		if !errors.Is(err, apperrors.ErrNotFound) {
			t.Errorf("%s: got %v, want not found", name, err)
		}
	}
}

func TestBotPost_ValidatesInput(t *testing.T) {
	t.Parallel()
	h := &botmessage.Handler{Repo: newBotRepo()}
	ch, q, c := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for name, in := range map[string]botmessage.PostInput{
		"empty_body":   {ChannelID: ch, ReplyToID: q, ClientMessageID: c, Body: "   "},
		"too_long":     {ChannelID: ch, ReplyToID: q, ClientMessageID: c, Body: strings.Repeat("a", botmessage.MaxBodyRunes+1)},
		"no_channel":   {ReplyToID: q, ClientMessageID: c, Body: "x"},
		"no_reply_to":  {ChannelID: ch, ClientMessageID: c, Body: "x"},
		"no_client_id": {ChannelID: ch, ReplyToID: q, Body: "x"},
	} {
		if _, err := h.Post(context.Background(), in); !errors.Is(err, apperrors.ErrInvalidInput) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestBotPost_DedupRaceBecomesReplay(t *testing.T) {
	t.Parallel()
	repo := newBotRepo()
	ch, community := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	q := userMessage(ch, community)
	repo.put(q)
	cmid := uuid.Must(uuid.NewV7())
	// A concurrent post won the race: the row exists only after our dedup lookup.
	bot, body := message.AssistantUserID, "answer"
	winner := message.Message{ID: uuid.Must(uuid.NewV7()), ChannelID: ch, AuthorUserID: &bot, ClientMessageID: &cmid, BodyText: &body, Kind: message.KindBot}
	repo.sendErr = ports.ErrDedupConflict
	h := &botmessage.Handler{Repo: &raceRepo{botRepo: repo, winner: winner}}
	res, err := h.Post(context.Background(), botmessage.PostInput{ChannelID: ch, ReplyToID: q.ID, ClientMessageID: cmid, Body: body})
	if err != nil || !res.Replayed || res.Message.ID != winner.ID {
		t.Fatalf("got %v %+v", err, res)
	}
}

// raceRepo inserts the winner when Send reports the dedup conflict.
type raceRepo struct {
	*botRepo
	winner message.Message
}

func (r *raceRepo) Send(ctx context.Context, in ports.SendInput) (message.Message, error) {
	_, err := r.botRepo.Send(ctx, in)
	r.put(r.winner)
	return message.Message{}, err
}

func TestBotRetract_OnlyAssistantMessages(t *testing.T) {
	t.Parallel()
	repo := newBotRepo()
	ch, community := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	q := userMessage(ch, community)
	repo.put(q)
	h := &botmessage.Handler{Repo: repo}
	res, err := h.Post(context.Background(), botmessage.PostInput{ChannelID: ch, ReplyToID: q.ID, ClientMessageID: uuid.Must(uuid.NewV7()), Body: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Retract(context.Background(), ch, q.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("retracting a user message: got %v", err)
	}
	m, err := h.Retract(context.Background(), ch, res.Message.ID)
	if err != nil || m.Status != message.StatusDeleted {
		t.Fatalf("retract: %v %+v", err, m)
	}
	if _, err := h.Retract(context.Background(), ch, res.Message.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("second retract: got %v", err)
	}
}

// The bot routes take only MESSAGING_BOT_KEY: the general internal key (held by
// every service that reads messages) must not be able to post as the assistant.
func TestBotRoutes_RequireBotKey(t *testing.T) {
	t.Parallel()
	repo := newBotRepo()
	ch, community := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	q := userMessage(ch, community)
	repo.put(q)
	mux := httpapi.NewMux(httpapi.Deps{InternalKey: "internal", BotKey: "bot", Bot: &botmessage.Handler{Repo: repo}})
	body := `{"channel_id":"` + ch.String() + `","reply_to_id":"` + q.ID.String() +
		`","client_message_id":"` + uuid.Must(uuid.NewV7()).String() + `","body":"hi"}`
	do := func(key string) int {
		req := httptest.NewRequest(http.MethodPost, "/internal/v1/bot-messages", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("X-Glitch-Internal-Key", key)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}
	for name, key := range map[string]string{"missing": "", "internal_key": "internal", "wrong": "nope"} {
		if got := do(key); got != http.StatusUnauthorized {
			t.Errorf("%s: status %d", name, got)
		}
	}
	if got := do("bot"); got != http.StatusCreated {
		t.Fatalf("bot key: %d", got)
	}
	if got := do("bot"); got != http.StatusOK {
		t.Fatalf("replay: %d", got)
	}
	req := httptest.NewRequest(http.MethodDelete, "/internal/v1/channels/"+ch.String()+"/bot-messages/"+q.ID.String(), nil)
	req.Header.Set("X-Glitch-Internal-Key", "bot")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("retract user message: %d", rec.Code)
	}
}
