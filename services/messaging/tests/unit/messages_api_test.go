package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/deletemessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/editmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/getmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/listhistory"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/mentions"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sendmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/auth"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

const (
	testIssuer = "https://auth.glitch.test"
	testClient = "messaging-test-client"
)

func signAccess(t *testing.T, priv *rsa.PrivateKey, sub string) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": sub, "iss": testIssuer, "client_id": testClient, "token_use": "access",
		"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
	})
	s, err := tok.SignedString(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type memRepo struct {
	mu       sync.Mutex
	byID     map[uuid.UUID]message.Message
	dedup    map[string]uuid.UUID
	seq      map[uuid.UUID]int64
	outbox   int
	versions map[uuid.UUID]int64
	sent     []ports.SendInput // every durable send, for assertions
}

func newMemRepo() *memRepo {
	return &memRepo{
		byID: map[uuid.UUID]message.Message{}, dedup: map[string]uuid.UUID{},
		seq: map[uuid.UUID]int64{}, versions: map[uuid.UUID]int64{},
	}
}

func dedupKey(ch, author, client uuid.UUID) string {
	return ch.String() + "|" + author.String() + "|" + client.String()
}

func (m *memRepo) FindByClientDedup(_ context.Context, channelID, authorID, clientMessageID uuid.UUID) (message.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.dedup[dedupKey(channelID, authorID, clientMessageID)]
	if !ok {
		return message.Message{}, postgres.ErrNotFound
	}
	return m.byID[id], nil
}

func (m *memRepo) GetByIDInChannel(_ context.Context, channelID, messageID uuid.UUID) (message.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	msg, ok := m.byID[messageID]
	if !ok || msg.ChannelID != channelID {
		return message.Message{}, postgres.ErrNotFound
	}
	return msg, nil
}

func (m *memRepo) LastSeq(_ context.Context, channelID uuid.UUID) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.seq[channelID], nil
}

func (m *memRepo) ListBefore(_ context.Context, channelID uuid.UUID, beforeSeq int64, limit int) ([]message.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []message.Message
	for _, msg := range m.byID {
		if msg.ChannelID == channelID && msg.ChannelSeq < beforeSeq && msg.ThreadRootMessageID == nil {
			all = append(all, msg)
		}
	}
	// naive sort DESC
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			if all[j].ChannelSeq > all[i].ChannelSeq {
				all[i], all[j] = all[j], all[i]
			}
		}
	}
	if len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

func (m *memRepo) ListAfter(_ context.Context, channelID uuid.UUID, afterSeq int64, limit int) ([]message.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []message.Message
	for _, msg := range m.byID {
		if msg.ChannelID == channelID && msg.ChannelSeq > afterSeq {
			all = append(all, msg)
		}
	}
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			if all[j].ChannelSeq < all[i].ChannelSeq {
				all[i], all[j] = all[j], all[i]
			}
		}
	}
	if len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

func (m *memRepo) Send(_ context.Context, in ports.SendInput) (message.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := dedupKey(in.ChannelID, in.AuthorUserID, in.ClientMessageID)
	if _, ok := m.dedup[key]; ok {
		return message.Message{}, postgres.ErrNotFound // shouldn't happen; use unique path
	}
	m.sent = append(m.sent, in)
	m.seq[in.ChannelID]++
	seq := m.seq[in.ChannelID]
	author := in.AuthorUserID
	client := in.ClientMessageID
	body := in.BodyText
	msg := message.Message{
		ID: in.MessageID, CommunityID: in.CommunityID, ChannelID: in.ChannelID, ChannelSeq: seq,
		AuthorUserID: &author, ClientMessageID: &client, BodyText: &body, BodyFormat: in.BodyFormat,
		ReplyToMessageID: in.ReplyToID, ThreadRootMessageID: in.ThreadRootID,
		Kind: message.KindUser, Status: message.StatusActive,
		AttachmentsCount: int16(len(in.AttachmentIDs)),
		ContentRevision:  1, ModerationState: message.ModerationVisible,
		CreatedAt: in.Now, UpdatedAt: in.Now, Version: 1,
	}
	m.byID[msg.ID] = msg
	m.dedup[key] = msg.ID
	m.outbox++
	return msg, nil
}

func (m *memRepo) MyReactions(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID][]string, error) {
	return nil, nil
}

func (m *memRepo) Enrich(_ context.Context, _ uuid.UUID, msgs []message.Message) ([]ports.MessageDTO, error) {
	out := make([]ports.MessageDTO, 0, len(msgs))
	for _, msg := range msgs {
		deleted := msg.Status == message.StatusDeleted
		var body *string
		if !deleted {
			body = msg.BodyText
		}
		out = append(out, ports.MessageDTO{
			ID: msg.ID, ChannelID: msg.ChannelID, Seq: msg.ChannelSeq, AuthorID: msg.AuthorUserID,
			Kind: string(msg.Kind), Body: body, Format: string(msg.BodyFormat),
			EditedAt: msg.EditedAt, Deleted: deleted, Pinned: msg.PinnedAt != nil,
			ModerationState: string(msg.ModerationState), CreatedAt: msg.CreatedAt, Version: msg.Version,
			Attachments: []ports.AttachmentDTO{}, Reactions: []ports.ReactionSummary{},
		})
	}
	return out, nil
}

func (m *memRepo) Edit(_ context.Context, channelID, messageID, authorID uuid.UUID, newBody string, expectedVersion int64, _, _ uuid.UUID, now time.Time) (message.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	msg, ok := m.byID[messageID]
	if !ok || msg.ChannelID != channelID || msg.AuthorUserID == nil || *msg.AuthorUserID != authorID || msg.Status != message.StatusActive {
		return message.Message{}, postgres.ErrNotFound
	}
	if msg.Version != expectedVersion {
		return message.Message{}, postgres.ErrVersionConflict
	}
	msg.BodyText = &newBody
	msg.ContentRevision++
	msg.Version++
	msg.EditedAt = &now
	msg.UpdatedAt = now
	m.byID[messageID] = msg
	m.outbox++
	return msg, nil
}

func (m *memRepo) Delete(_ context.Context, channelID, messageID, actorID uuid.UUID, asModerator bool, _ uuid.UUID, now time.Time) (message.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	msg, ok := m.byID[messageID]
	if !ok || msg.ChannelID != channelID {
		return message.Message{}, postgres.ErrNotFound
	}
	isAuthor := msg.AuthorUserID != nil && *msg.AuthorUserID == actorID
	if !isAuthor && !asModerator {
		return message.Message{}, postgres.ErrNotFound
	}
	if msg.Status == message.StatusDeleted {
		return msg, nil
	}
	reason := message.DeleteReasonUser
	if asModerator && !isAuthor {
		reason = message.DeleteReasonModerator
	}
	msg.Status = message.StatusDeleted
	msg.BodyText = nil
	msg.DeletedAt = &now
	msg.DeleteReason = &reason
	msg.Version++
	msg.UpdatedAt = now
	m.byID[messageID] = msg
	m.outbox++
	return msg, nil
}

func TestMessagesAPI_SendHistoryEditDelete(t *testing.T) {
	t.Parallel()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier := &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &priv.PublicKey}
	userID := uuid.Must(uuid.NewV7())
	channelID := uuid.Must(uuid.NewV7())
	communityID := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "alice"): {ID: userID, Status: "ACTIVE"},
	}}
	authz := &communityclient.MemoryAuthz{Results: map[string]ports.AuthzResult{
		communityclient.Key(userID, channelID): {
			Allowed: true, CommunityID: communityID, ChannelType: "TEXT", ChannelState: "ACTIVE",
		},
	}}
	repo := newMemRepo()
	limiter := redisx.NewMemoryLimiter()
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier: verifier,
		Send:     &sendmessage.Handler{Users: users, Authz: authz, Limiter: limiter, Repo: repo},
		List:     &listhistory.Handler{Users: users, Authz: authz, Repo: repo},
		Get:      &getmessage.Handler{Users: users, Authz: authz, Repo: repo},
		Edit:     &editmessage.Handler{Users: users, Authz: authz, Repo: repo},
		Delete:   &deletemessage.Handler{Users: users, Authz: authz, Repo: repo},
	})
	tok := signAccess(t, priv, "alice")
	clientMsg := uuid.Must(uuid.NewV7())

	do := func(method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		} else {
			req = httptest.NewRequest(method, path, nil)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	sendBody := fmt.Sprintf(`{"client_message_id":%q,"body":"hello world","format":"PLAIN"}`, clientMsg.String())
	rec := do(http.MethodPost, "/v1/channels/"+channelID.String()+"/messages", sendBody, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("send=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID      string `json:"id"`
		Seq     int64  `json:"seq"`
		Version int64  `json:"version"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.Seq != 1 || created.Body != "hello world" {
		t.Fatalf("created=%+v", created)
	}

	// idempotent replay
	rec = do(http.MethodPost, "/v1/channels/"+channelID.String()+"/messages", sendBody, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("replay=%d", rec.Code)
	}

	// mismatch
	rec = do(http.MethodPost, "/v1/channels/"+channelID.String()+"/messages",
		fmt.Sprintf(`{"client_message_id":%q,"body":"other","format":"PLAIN"}`, clientMsg.String()), nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("mismatch=%d", rec.Code)
	}

	rec = do(http.MethodGet, "/v1/channels/"+channelID.String()+"/messages?before_seq=100", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("history=%d body=%s", rec.Code, rec.Body.String())
	}
	var page struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&page)
	if len(page.Items) != 1 {
		t.Fatalf("items=%d", len(page.Items))
	}

	rec = do(http.MethodGet, "/v1/channels/"+channelID.String()+"/messages/"+created.ID, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get=%d", rec.Code)
	}

	rec = do(http.MethodPatch, "/v1/channels/"+channelID.String()+"/messages/"+created.ID,
		`{"body":"edited"}`, map[string]string{"If-Match": "1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("edit=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = do(http.MethodDelete, "/v1/channels/"+channelID.String()+"/messages/"+created.ID, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete=%d body=%s", rec.Code, rec.Body.String())
	}
	var deleted struct {
		Deleted bool    `json:"deleted"`
		Body    *string `json:"body"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&deleted)
	if !deleted.Deleted || deleted.Body != nil {
		t.Fatalf("tombstone=%+v", deleted)
	}

	// history keeps tombstone
	rec = do(http.MethodGet, "/v1/channels/"+channelID.String()+"/messages?before_seq=100", "", nil)
	_ = json.NewDecoder(rec.Body).Decode(&page)
	if len(page.Items) != 1 || page.Items[0]["deleted"] != true {
		t.Fatalf("history after delete=%v", page.Items)
	}
}

func TestMessagesAPI_RateLimited(t *testing.T) {
	t.Parallel()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier := &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &priv.PublicKey}
	userID := uuid.Must(uuid.NewV7())
	channelID := uuid.Must(uuid.NewV7())
	communityID := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "bob"): {ID: userID, Status: "ACTIVE"},
	}}
	otherChannel := uuid.Must(uuid.NewV7())
	authz := &communityclient.MemoryAuthz{Results: map[string]ports.AuthzResult{
		communityclient.Key(userID, channelID):    {Allowed: true, CommunityID: communityID, ChannelType: "TEXT", ChannelState: "ACTIVE"},
		communityclient.Key(userID, otherChannel): {Allowed: true, CommunityID: communityID, ChannelType: "TEXT", ChannelState: "ACTIVE"},
	}}
	lim := redisx.NewMemoryLimiter() // default policy: 5 messages / 5s / user / channel
	repo := newMemRepo()
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier: verifier,
		Send:     &sendmessage.Handler{Users: users, Authz: authz, Limiter: lim, Repo: repo},
	})
	tok := signAccess(t, priv, "bob")
	var sendTo func(ch, clientID uuid.UUID, body string) *httptest.ResponseRecorder
	do := func(clientID uuid.UUID, body string) *httptest.ResponseRecorder {
		return sendTo(channelID, clientID, body)
	}
	sendTo = func(ch, clientID uuid.UUID, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/channels/"+ch.String()+"/messages",
			strings.NewReader(fmt.Sprintf(`{"client_message_id":%q,"body":%q,"format":"PLAIN"}`, clientID.String(), body)))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	for i := 1; i <= 5; i++ {
		if rec := do(uuid.Must(uuid.NewV7()), fmt.Sprintf("burst %d", i)); rec.Code != http.StatusCreated {
			t.Fatalf("message %d=%d %s", i, rec.Code, rec.Body.String())
		}
	}
	if rec := do(uuid.Must(uuid.NewV7()), "sixth"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("sixth=%d want 429 body=%s", rec.Code, rec.Body.String())
	}
	// The budget is per channel: another channel is unaffected.
	if rec := sendTo(otherChannel, uuid.Must(uuid.NewV7()), "elsewhere"); rec.Code != http.StatusCreated {
		t.Fatalf("other channel=%d %s", rec.Code, rec.Body.String())
	}
	_ = apperrors.ErrRateLimited
}

func TestParseMentions(t *testing.T) {
	t.Parallel()
	uid := uuid.Must(uuid.NewV7())
	rid := uuid.Must(uuid.NewV7())
	body := fmt.Sprintf("hi <@%s> and <@&%s> @everyone", uid.String(), rid.String())
	got := mentions.Parse(body)
	if len(got) != 3 {
		t.Fatalf("got %d mentions: %+v", len(got), got)
	}
	if !mentions.NeedsEveryone(got) {
		t.Fatal("expected everyone")
	}
}
