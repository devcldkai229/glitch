package unit_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/s3store"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/scanasset"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sendmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/upload"
	"github.com/devcldkai229/glitch/services/messaging/internal/auth"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/asset"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// memObjectStore is an in-memory ports.ObjectStore.
type memObjectStore struct {
	mu      sync.Mutex
	objects map[string][]byte
	types   map[string]string
	lastGet struct {
		contentType string
		inline      bool
	}
	err error
}

func newMemStore() *memObjectStore {
	return &memObjectStore{objects: map[string][]byte{}, types: map[string]string{}}
}

func (s *memObjectStore) put(key, ct string, b []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key], s.types[key] = b, ct
}

func (s *memObjectStore) PresignPut(_ context.Context, key, ct string, n int64) (string, error) {
	return fmt.Sprintf("http://localhost:4566/b/%s?ct=%s&len=%d", key, ct, n), s.err
}

func (s *memObjectStore) PresignGet(_ context.Context, key, ct, _ string, inline bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastGet.contentType, s.lastGet.inline = ct, inline
	return "http://localhost:4566/b/" + key + "?get", s.err
}

func (s *memObjectStore) HeadObject(_ context.Context, key string) (string, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.objects[key]
	if !ok {
		return "", 0, ports.ErrObjectMissing
	}
	return s.types[key], int64(len(b)), s.err
}

func (s *memObjectStore) GetObjectHeadBytes(_ context.Context, key string, n int) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return nil, s.err
	}
	b, ok := s.objects[key]
	if !ok {
		return nil, ports.ErrObjectMissing
	}
	return b[:min(n, len(b))], nil
}

// memAssetRepo is an in-memory ports.AssetRepository.
type memAssetRepo struct {
	mu       sync.Mutex
	assets   map[uuid.UUID]*memAsset
	quotaHit bool
}

type memAsset struct {
	ports.NewAsset
	upload, scan string
	attached     bool
	channel      uuid.UUID
	deleted      bool
	modState     string     // moderation_state of the owning message
	author       *uuid.UUID // author of the owning message
}

func (r *memAssetRepo) CreateAsset(_ context.Context, a ports.NewAsset) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.quotaHit {
		return false, nil
	}
	r.assets[a.ID] = &memAsset{NewAsset: a, upload: "INITIATED", scan: "PENDING"}
	return true, nil
}

func (r *memAssetRepo) GetForComplete(_ context.Context, id, owner uuid.UUID) (ports.AssetForComplete, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.assets[id]
	if !ok || a.OwnerUserID != owner {
		return ports.AssetForComplete{}, ports.ErrNotFound
	}
	return ports.AssetForComplete{ObjectKey: a.ObjectKey, ContentType: a.ContentType, SizeBytes: a.SizeBytes, UploadState: a.upload}, nil
}

func (r *memAssetRepo) MarkUploaded(_ context.Context, id, owner uuid.UUID) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a := r.assets[id]
	if a == nil || a.OwnerUserID != owner || a.upload != "INITIATED" {
		return false, nil
	}
	a.upload = "UPLOADED"
	return true, nil
}

func (r *memAssetRepo) GetAccess(_ context.Context, id uuid.UUID) (ports.AssetAccess, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.assets[id]
	if !ok {
		return ports.AssetAccess{}, ports.ErrNotFound
	}
	return ports.AssetAccess{
		OwnerUserID: a.OwnerUserID, ObjectKey: a.ObjectKey, ContentType: a.ContentType, OriginalFilename: a.OriginalFilename,
		ScanState: a.scan, UploadState: a.upload, Attached: a.attached, ChannelID: a.channel, MessageDeleted: a.deleted,
		MessageModerationState: a.modState, MessageAuthorID: a.author,
	}, nil
}

func (r *memAssetRepo) LeaseScanJobs(context.Context, int, time.Duration) ([]ports.ScanJob, error) {
	return nil, nil
}

func (r *memAssetRepo) FinishScan(context.Context, ports.ScanVerdict) error { return nil }

func (r *memAssetRepo) only() *memAsset {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, a := range r.assets {
		return a
	}
	return nil
}

type upEnv struct {
	mux             http.Handler
	alice, bob, gon string
	aliceID         uuid.UUID
	channel         uuid.UUID
	hidden          uuid.UUID
	repo            *memAssetRepo
	store           *memObjectStore
}

func newUpEnv(t *testing.T) *upEnv {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	aliceID, bobID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	channel, hidden := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	community := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "alice"): {ID: aliceID, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "bob"):   {ID: bobID, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "gone"):  {ID: uuid.Must(uuid.NewV7()), Status: "DISABLED"},
	}}
	authz := &communityclient.MemoryAuthz{Results: map[string]ports.AuthzResult{
		communityclient.Key(aliceID, channel): {Allowed: true, CommunityID: community},
		communityclient.Key(bobID, channel):   {Allowed: true, CommunityID: community},
	}, Lacking: map[string][]string{
		// bob reads the channel but does not moderate it.
		communityclient.Key(bobID, channel): {"MANAGE_MESSAGES"},
	}}
	repo := &memAssetRepo{assets: map[uuid.UUID]*memAsset{}}
	store := newMemStore()
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier:  &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &priv.PublicKey},
		Uploads:   &upload.Create{Users: users, Authz: authz, Repo: repo, Store: store, Bucket: "b", MaxBytes: 1 << 20},
		Completes: &upload.Complete{Users: users, Repo: repo, Store: store},
		AssetURLs: &upload.URL{Users: users, Authz: authz, Repo: repo, Store: store},
	})
	return &upEnv{
		mux: mux, alice: signAccess(t, priv, "alice"), bob: signAccess(t, priv, "bob"), gon: signAccess(t, priv, "gone"),
		aliceID: aliceID, channel: channel, hidden: hidden, repo: repo, store: store,
	}
}

func (e *upEnv) do(method, path, body, tok string) *httptest.ResponseRecorder {
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	if tok != "" {
		r.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, r)
	return rec
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUploadLifecycleAndAccess(t *testing.T) {
	t.Parallel()
	e := newUpEnv(t)
	img := pngBytes(t, 3, 2)
	body := fmt.Sprintf(`{"filename":"../../etc/cat\u202e.png","content_type":"image/PNG","size":%d}`, len(img))

	rec := e.do(http.MethodPost, "/v1/channels/"+e.channel.String()+"/uploads", body, e.alice)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create=%d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		AssetID string         `json:"asset_id"`
		Method  string         `json:"method"`
		Headers map[string]any `json:"headers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Method != "PUT" || created.Headers["Content-Type"] != "image/png" {
		t.Fatalf("created=%+v err=%v", created, err)
	}
	a := e.repo.only()
	if a.OriginalFilename != "cat.png" || !strings.HasPrefix(a.ObjectKey, "messaging/") || strings.Contains(a.ObjectKey, "cat") {
		t.Fatalf("filename must be sanitized and key server-generated: %+v", a.NewAsset)
	}
	assetPath := "/v1/uploads/" + created.AssetID + "/complete"
	urlPath := "/v1/attachments/" + created.AssetID + "/url"

	if rec := e.do(http.MethodPost, assetPath, "", e.alice); rec.Code != http.StatusConflict {
		t.Fatalf("complete before PUT=%d (want 409 UPLOAD_INCOMPLETE)", rec.Code)
	}
	if rec := e.do(http.MethodGet, urlPath, "", e.alice); rec.Code != http.StatusNotFound {
		t.Fatalf("url before complete=%d", rec.Code)
	}
	e.store.put(a.ObjectKey, "image/png", img[:len(img)-1]) // wrong size
	if rec := e.do(http.MethodPost, assetPath, "", e.alice); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("size mismatch=%d", rec.Code)
	}
	e.store.put(a.ObjectKey, "image/png", img)
	if rec := e.do(http.MethodPost, assetPath, "", e.bob); rec.Code != http.StatusNotFound {
		t.Fatalf("other user's complete must be 404, got %d", rec.Code)
	}
	for range 2 { // idempotent
		if rec := e.do(http.MethodPost, assetPath, "", e.alice); rec.Code != http.StatusNoContent {
			t.Fatalf("complete=%d %s", rec.Code, rec.Body.String())
		}
	}

	// Unattached + PENDING: uploader only.
	if rec := e.do(http.MethodGet, urlPath, "", e.alice); rec.Code != http.StatusOK {
		t.Fatalf("owner preview=%d", rec.Code)
	}
	if rec := e.do(http.MethodGet, urlPath, "", e.bob); rec.Code != http.StatusNotFound {
		t.Fatalf("unattached asset must be invisible to others, got %d", rec.Code)
	}

	// Attached to a message in the channel.
	e.repo.mu.Lock()
	a.attached, a.channel = true, e.channel
	e.repo.mu.Unlock()
	if rec := e.do(http.MethodGet, urlPath, "", e.bob); rec.Code != http.StatusConflict {
		t.Fatalf("PENDING for a reader=%d (want 409 SCAN_PENDING)", rec.Code)
	}
	e.repo.mu.Lock()
	a.scan = "CLEAN"
	e.repo.mu.Unlock()
	rec = e.do(http.MethodGet, urlPath, "", e.bob)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"url"`) {
		t.Fatalf("clean for reader=%d %s", rec.Code, rec.Body.String())
	}
	if e.store.lastGet.contentType != "image/png" || !e.store.lastGet.inline {
		t.Fatalf("GET must pin type and inline for images: %+v", e.store.lastGet)
	}
	// A message moderation restricted: its files follow the same rule as its
	// body (author and moderators only); everyone else gets 404.
	e.repo.mu.Lock()
	a.modState, a.author = "RESTRICTED", &e.aliceID
	e.repo.mu.Unlock()
	if rec := e.do(http.MethodGet, urlPath, "", e.bob); rec.Code != http.StatusNotFound {
		t.Fatalf("restricted message file for a reader=%d (want 404)", rec.Code)
	}
	if rec := e.do(http.MethodGet, urlPath, "", e.alice); rec.Code != http.StatusOK {
		t.Fatalf("restricted message file for its author=%d (want 200)", rec.Code)
	}
	e.repo.mu.Lock()
	a.modState, a.upload = "VISIBLE", "PURGE_PENDING"
	e.repo.mu.Unlock()
	if rec := e.do(http.MethodGet, urlPath, "", e.alice); rec.Code != http.StatusNotFound {
		t.Fatalf("purge-pending asset=%d (want 404)", rec.Code)
	}
	e.repo.mu.Lock()
	a.upload = "FINALIZED"
	e.repo.mu.Unlock()

	for name, mut := range map[string]func(){
		"quarantined": func() { a.scan = "QUARANTINED" },
		"msg_deleted": func() { a.scan = "CLEAN"; a.deleted = true },
		"no_channel":  func() { a.deleted = false; a.channel = e.hidden },
	} {
		e.repo.mu.Lock()
		mut()
		e.repo.mu.Unlock()
		if rec := e.do(http.MethodGet, urlPath, "", e.bob); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: code=%d", name, rec.Code)
		}
	}
}

func TestUploadValidationAndAuth(t *testing.T) {
	t.Parallel()
	e := newUpEnv(t)
	path := "/v1/channels/" + e.channel.String() + "/uploads"
	cases := map[string]struct {
		path, body, tok string
		want            int
	}{
		"svg_rejected":   {path, `{"filename":"x.svg","content_type":"image/svg+xml","size":10}`, e.alice, http.StatusBadRequest},
		"html_rejected":  {path, `{"filename":"x.html","content_type":"text/html","size":10}`, e.alice, http.StatusBadRequest},
		"too_large":      {path, `{"filename":"x.png","content_type":"image/png","size":2097152}`, e.alice, http.StatusBadRequest},
		"zero_size":      {path, `{"filename":"x.png","content_type":"image/png","size":0}`, e.alice, http.StatusBadRequest},
		"empty_name":     {path, `{"filename":"..","content_type":"image/png","size":10}`, e.alice, http.StatusBadRequest},
		"no_token":       {path, `{"filename":"x.png","content_type":"image/png","size":10}`, "", http.StatusUnauthorized},
		"inactive":       {path, `{"filename":"x.png","content_type":"image/png","size":10}`, e.gon, http.StatusForbidden},
		"hidden_channel": {"/v1/channels/" + e.hidden.String() + "/uploads", `{"filename":"x.png","content_type":"image/png","size":10}`, e.alice, http.StatusNotFound},
		"bad_asset_id":   {"/v1/uploads/nope/complete", "", e.alice, http.StatusBadRequest},
		"unknown_asset":  {"/v1/attachments/" + uuid.Must(uuid.NewV7()).String() + "/url", "", e.alice, http.StatusNotFound},
		"oversized_body": {path, strings.Repeat("x", 2<<20), e.alice, http.StatusBadRequest},
	}
	for name, tc := range cases {
		method := http.MethodPost
		if strings.HasSuffix(tc.path, "/url") {
			method = http.MethodGet
		}
		if rec := e.do(method, tc.path, tc.body, tc.tok); rec.Code != tc.want {
			t.Fatalf("%s: code=%d body=%s", name, rec.Code, rec.Body.String())
		}
	}
	if len(e.repo.assets) != 0 {
		t.Fatal("rejected uploads must not create rows")
	}
	e.repo.quotaHit = true
	if rec := e.do(http.MethodPost, path, `{"filename":"x.png","content_type":"image/png","size":10}`, e.alice); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("quota=%d", rec.Code)
	}
}

func TestScanClassify(t *testing.T) {
	t.Parallel()
	img := pngBytes(t, 7, 5)
	state, w, h := scanasset.Classify("image/png", img)
	if state != "CLEAN" || w == nil || *w != 7 || *h != 5 {
		t.Fatalf("png: %s %v %v", state, w, h)
	}
	cases := []struct {
		declared string
		head     []byte
		want     string
	}{
		{"image/png", []byte("<html><script>alert(1)</script>"), "QUARANTINED"}, // polyglot / lie
		{"image/jpeg", img, "QUARANTINED"},                                      // PNG declared as JPEG
		{"application/pdf", []byte("%PDF-1.7\n..."), "CLEAN"},
		{"text/plain", []byte("hello world"), "CLEAN"},
		{"text/html", []byte("<html>"), "QUARANTINED"}, // never allowlisted
		{"application/zip", []byte("PK\x03\x04rest"), "CLEAN"},
	}
	for _, tc := range cases {
		if got, _, _ := scanasset.Classify(tc.declared, tc.head); got != tc.want {
			t.Fatalf("Classify(%s, %q)=%s want %s", tc.declared, tc.head[:min(8, len(tc.head))], got, tc.want)
		}
	}
}

// scanRepo returns one job then records the verdict.
type scanRepo struct {
	memAssetRepo
	jobs     []ports.ScanJob
	verdicts []ports.ScanVerdict
}

func (r *scanRepo) LeaseScanJobs(context.Context, int, time.Duration) ([]ports.ScanJob, error) {
	j := r.jobs
	r.jobs = nil
	return j, nil
}

func (r *scanRepo) FinishScan(_ context.Context, v ports.ScanVerdict) error {
	r.verdicts = append(r.verdicts, v)
	return nil
}

func TestScannerRetriesThenFails(t *testing.T) {
	t.Parallel()
	store := newMemStore()
	store.err = errors.New("localstack down")
	repo := &scanRepo{jobs: []ports.ScanJob{{ID: uuid.Must(uuid.NewV7()), ObjectKey: "k", ContentType: "image/png", Attempts: 1}}}
	h := &scanasset.Handler{Repo: repo, Store: store}
	if n, err := h.RunOnce(context.Background()); err != nil || n != 0 || len(repo.verdicts) != 0 {
		t.Fatalf("transient error must leave PENDING for retry: n=%d err=%v %+v", n, err, repo.verdicts)
	}
	repo.jobs = []ports.ScanJob{{ID: uuid.Must(uuid.NewV7()), ObjectKey: "k", ContentType: "image/png", Attempts: asset.ScanMaxAttempts}}
	if n, _ := h.RunOnce(context.Background()); n != 1 || repo.verdicts[0].ScanState != "FAILED" {
		t.Fatalf("max attempts must FAIL: %+v", repo.verdicts)
	}
}

func TestAssetPolicy(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"photo.png":              "photo.png",
		`C:\Users\me\a b.pdf`:    "a b.pdf",
		"../../x\x00y.txt":       "xy.txt",
		"evil\u202egnp.exe":      "evilgnp.exe",
		strings.Repeat("é", 300): strings.Repeat("é", 255),
	} {
		got, err := asset.SanitizeFilename(in)
		if err != nil || got != want {
			t.Fatalf("SanitizeFilename(%q)=%q,%v want %q", in, got, err, want)
		}
	}
	if _, err := asset.SanitizeFilename("  "); err == nil {
		t.Fatal("blank filename must fail")
	}
	if asset.Inline("application/pdf") || !asset.Inline("image/webp") {
		t.Fatal("inline policy")
	}
}

func TestS3RejectsAWSEndpoint(t *testing.T) {
	t.Parallel()
	_, err := s3store.New(s3store.Config{Endpoint: "https://s3.ap-southeast-1.amazonaws.com", PresignEndpoint: "http://localhost:4566", Bucket: "b"})
	if !errors.Is(err, s3store.ErrInvalidConfig) {
		t.Fatalf("AWS endpoint must be refused, got %v", err)
	}
	if _, err := s3store.New(s3store.Config{Endpoint: "http://127.0.0.1:4566", PresignEndpoint: "http://localhost:4566", Bucket: "b"}); err != nil {
		t.Fatalf("LocalStack endpoint: %v", err)
	}
}

func TestSendAttachmentValidation(t *testing.T) {
	t.Parallel()
	userID, channel := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	h := &sendmessage.Handler{
		Users: &identityclient.MemoryResolver{Users: map[string]struct {
			ID     uuid.UUID
			Status string
		}{identityclient.Key(testIssuer, "alice"): {ID: userID, Status: "ACTIVE"}}},
		Authz: &communityclient.MemoryAuthz{Results: map[string]ports.AuthzResult{
			communityclient.Key(userID, channel): {Allowed: true, CommunityID: uuid.Must(uuid.NewV7())},
		}},
		Repo: newMemRepo(),
	}
	send := func(body string, ids ...uuid.UUID) error {
		_, err := h.Handle(context.Background(), sendmessage.Input{
			Issuer: testIssuer, Subject: "alice", ChannelID: channel, ClientMessageID: uuid.Must(uuid.NewV7()),
			Body: body, AttachmentIDs: ids,
		})
		return err
	}
	one := uuid.Must(uuid.NewV7())
	if err := send("", one); err != nil {
		t.Fatalf("file-only message must be accepted: %v", err)
	}
	if err := send(""); !errors.Is(err, apperrors.ErrInvalidInput) {
		t.Fatalf("empty message without files: %v", err)
	}
	if err := send("x", one, one); !errors.Is(err, apperrors.ErrInvalidInput) {
		t.Fatalf("duplicate ids: %v", err)
	}
	eleven := make([]uuid.UUID, asset.MaxPerMessage+1)
	for i := range eleven {
		eleven[i] = uuid.Must(uuid.NewV7())
	}
	if err := send("x", eleven...); !errors.Is(err, apperrors.ErrInvalidInput) {
		t.Fatalf(">10 attachments: %v", err)
	}
}
