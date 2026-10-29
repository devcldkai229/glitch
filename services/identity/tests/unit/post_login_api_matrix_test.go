package unit_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

type memObjectStore struct {
	mu      sync.Mutex
	objects map[string][]byte
	cts     map[string]string
}

func newMemObjectStore() *memObjectStore {
	return &memObjectStore{
		objects: map[string][]byte{},
		cts:     map[string]string{},
	}
}

func (m *memObjectStore) PresignPut(_ context.Context, objectKey, contentType string, _ int64) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.objects[objectKey]; !ok {
		m.objects[objectKey] = tinyPNG()
		m.cts[objectKey] = contentType
	}
	return "https://localstack.test/put/" + objectKey, nil
}

func (m *memObjectStore) PresignGet(_ context.Context, objectKey string) (string, error) {
	return "https://localstack.test/get/" + objectKey, nil
}

func (m *memObjectStore) HeadObject(_ context.Context, objectKey string) (string, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.objects[objectKey]
	if !ok {
		return "", 0, context.Canceled // mapped as unavailable unless we use s3store.ErrNotFound — put before complete
	}
	ct := m.cts[objectKey]
	if ct == "" {
		ct = "image/png"
	}
	return ct, int64(len(b)), nil
}

func (m *memObjectStore) GetObjectHeadBytes(_ context.Context, objectKey string, n int) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.objects[objectKey]
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	if n > 0 && len(b) > n {
		return b[:n], nil
	}
	return b, nil
}

func tinyPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestPostLoginAPIMatrix(t *testing.T) {
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	bob := putProfile(repo, "sub-bob", "bob")
	catalog := map[string]userprofile.TopicCatalogEntry{
		"tech": {TopicKey: "tech", Label: "Tech", Active: true, SortOrder: 1},
		"art":  {TopicKey: "art", Label: "Art", Active: true, SortOrder: 2},
	}
	ir := &memInterestRepo{catalog: catalog, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}
	prefs := newMemPrefs()
	blocks := newMemBlocks()
	sessions := newMemSessions()
	dels := newMemDeletions()
	dels.profiles = repo
	store := newMemObjectStore()
	mux := onboardingMuxWithStore(repo, ir, prefs, blocks, sessions, dels, store)

	auth := func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer test")
	}
	internal := func(req *http.Request) {
		req.Header.Set("X-Glitch-Internal-Key", "test-internal-key")
	}
	do := func(t *testing.T, method, path, body string, hdr func(*http.Request), want int) *httptest.ResponseRecorder {
		t.Helper()
		var rdr io.Reader
		if body != "" {
			rdr = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, rdr)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if hdr != nil {
			hdr(req)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s status=%d want=%d body=%s", method, path, rec.Code, want, rec.Body.String())
		}
		if rec.Code >= 500 {
			t.Fatalf("unexpected 5xx: %s", rec.Body.String())
		}
		raw := strings.ToLower(rec.Body.String())
		for _, leak := range []string{"session_hash", "status_reason", `"oidc_issuer"`, `"oidc_subject"`} {
			if strings.Contains(raw, leak) {
				t.Fatalf("%s %s leaked %q in %s", method, path, leak, rec.Body.String())
			}
		}
		return rec
	}

	t.Run("unauthorized_me", func(t *testing.T) {
		do(t, http.MethodGet, "/me", "", nil, http.StatusUnauthorized)
	})
	t.Run("unauthorized_internal", func(t *testing.T) {
		do(t, http.MethodPost, "/internal/users/resolve-batch", `{"user_ids":["`+alice.ID.String()+`"]}`, nil, http.StatusUnauthorized)
	})
	t.Run("health", func(t *testing.T) {
		do(t, http.MethodGet, "/health/live", "", nil, http.StatusOK)
	})

	// Happy-path sequence (deletion last).
	do(t, http.MethodPost, "/me/sync", "", auth, http.StatusOK)
	do(t, http.MethodGet, "/me", "", auth, http.StatusOK)
	do(t, http.MethodPatch, "/me", `{"display_name":"Alice A"}`, auth, http.StatusOK)

	do(t, http.MethodGet, "/me/preferences", "", auth, http.StatusOK)
	prefsRec := do(t, http.MethodGet, "/me/preferences", "", auth, http.StatusOK)
	var prefsBody map[string]any
	_ = json.Unmarshal(prefsRec.Body.Bytes(), &prefsBody)
	ver := int64(1)
	if v, ok := prefsBody["version"].(float64); ok {
		ver = int64(v)
	}
	do(t, http.MethodPatch, "/me/preferences", `{"version":`+itoa(ver)+`,"allow_mentions":false}`, auth, http.StatusOK)

	do(t, http.MethodGet, "/onboarding/topics", "", auth, http.StatusOK)
	do(t, http.MethodGet, "/me/interests", "", auth, http.StatusOK)
	do(t, http.MethodPut, "/me/interests", `{"topic_keys":["tech"]}`, auth, http.StatusOK)
	do(t, http.MethodGet, "/me/onboarding", "", auth, http.StatusOK)
	do(t, http.MethodPost, "/me/onboarding/complete", "", auth, http.StatusOK)

	intentRec := do(t, http.MethodPost, "/me/avatar/upload-intent", `{"content_type":"image/png","size":128}`, auth, http.StatusOK)
	var intent map[string]any
	_ = json.Unmarshal(intentRec.Body.Bytes(), &intent)
	objectKey, _ := intent["object_key"].(string)
	if objectKey == "" {
		t.Fatal("missing object_key")
	}
	// Ensure store has PNG bytes for complete (PresignPut already seeded).
	do(t, http.MethodPost, "/me/avatar/complete", `{"object_key":"`+objectKey+`"}`, auth, http.StatusOK)
	do(t, http.MethodGet, "/me/avatar/access", "", auth, http.StatusOK)
	do(t, http.MethodPut, "/me/avatar/dicebear", `{"style":"critters","seed":"nexus"}`, auth, http.StatusOK)

	do(t, http.MethodPost, "/me/blocks", `{"blocked_user_id":"`+bob.ID.String()+`"}`, auth, http.StatusOK)
	do(t, http.MethodGet, "/me/blocks", "", auth, http.StatusOK)
	do(t, http.MethodDelete, "/me/blocks/"+bob.ID.String(), "", auth, http.StatusNoContent)

	do(t, http.MethodGet, "/me/sessions", "", auth, http.StatusOK)

	do(t, http.MethodGet, "/users/handle-availability?handle=carol", "", auth, http.StatusOK)
	do(t, http.MethodGet, "/users/"+bob.ID.String(), "", auth, http.StatusOK)
	do(t, http.MethodGet, "/users/by-handle/bob", "", auth, http.StatusOK)

	do(t, http.MethodPost, "/internal/users/provision",
		`{"oidc_issuer":"https://cognito-idp.example.com/pool","oidc_subject":"sub-provisioned","preferred_handle":"provuser"}`,
		internal, http.StatusOK)
	batchBody := `{"user_ids":["` + bob.ID.String() + `","` + alice.ID.String() + `","` + uuid.Must(uuid.NewV7()).String() + `"]}`
	batchRec := do(t, http.MethodPost, "/internal/users/resolve-batch", batchBody, internal, http.StatusOK)
	var batch map[string]any
	_ = json.Unmarshal(batchRec.Body.Bytes(), &batch)
	items, _ := batch["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("batch items=%v", batch["items"])
	}
	do(t, http.MethodGet, "/internal/users/"+alice.ID.String()+"/status", "", internal, http.StatusOK)

	idem := uuid.Must(uuid.NewV7()).String()
	delReq := httptest.NewRequest(http.MethodPost, "/me/deletion-requests", strings.NewReader("{}"))
	delReq.Header.Set("Authorization", "Bearer test")
	delReq.Header.Set("Content-Type", "application/json")
	delReq.Header.Set("Idempotency-Key", idem)
	delRec := httptest.NewRecorder()
	mux.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusAccepted {
		t.Fatalf("deletion status=%d body=%s", delRec.Code, delRec.Body.String())
	}
	if strings.Contains(strings.ToLower(delRec.Body.String()), "permanently deleted") {
		t.Fatal("misleading deletion message")
	}

	_ = ports.ObjectStore(store) // compile-time check
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
