package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/lensasset"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

type lensReader struct {
	access   map[uuid.UUID]ports.AssetAccess
	items    []ports.ChannelAttachment
	last     int64
	more     bool
	gotLimit int
}

func (r *lensReader) ChannelAttachments(_ context.Context, _ uuid.UUID, _ int64, limit int) ([]ports.ChannelAttachment, int64, bool, error) {
	r.gotLimit = limit
	return r.items, r.last, r.more, nil
}

func (r *lensReader) GetAccess(_ context.Context, id uuid.UUID) (ports.AssetAccess, error) {
	a, ok := r.access[id]
	if !ok {
		return ports.AssetAccess{}, ports.ErrNotFound
	}
	return a, nil
}

type lensPresigner struct {
	calls  int
	inline bool
	err    error
}

func (p *lensPresigner) PresignGet(_ context.Context, key, _, _ string, inline bool) (string, error) {
	p.calls++
	p.inline = inline
	return "https://bucket.example/" + key + "?sig", p.err
}

func cleanAccess(channel uuid.UUID) ports.AssetAccess {
	return ports.AssetAccess{
		ObjectKey: "att/k", ContentType: "application/pdf", OriginalFilename: "spec.pdf",
		ScanState: "CLEAN", UploadState: "FINALIZED", SizeBytes: 2048,
		Attached: true, ChannelID: channel, MessageModerationState: "VISIBLE",
	}
}

func TestLensURL_CleanAttachmentOfChannel(t *testing.T) {
	t.Parallel()
	ch, aid := uuid.New(), uuid.New()
	store := &lensPresigner{}
	h := &lensasset.Handler{
		Repo: &lensReader{access: map[uuid.UUID]ports.AssetAccess{aid: cleanAccess(ch)}}, Store: store,
		Now: func() time.Time { return time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC) },
	}
	out, err := h.URL(context.Background(), lensasset.URLInput{ChannelID: ch, AssetID: aid})
	if err != nil {
		t.Fatalf("URL: %v", err)
	}
	if !strings.Contains(out.URL, "att/k") || out.SizeBytes != 2048 || out.ContentType != "application/pdf" {
		t.Fatalf("unexpected result %+v", out)
	}
	if store.inline {
		t.Fatal("Lens downloads must not be signed inline")
	}
	if want := time.Date(2026, 12, 7, 10, 5, 0, 0, time.UTC); !out.ExpiresAt.Equal(want) {
		t.Fatalf("expires %v, want %v", out.ExpiresAt, want)
	}
}

func TestLensURL_Refusals(t *testing.T) {
	t.Parallel()
	ch := uuid.New()
	mod := func(f func(*ports.AssetAccess)) ports.AssetAccess { a := cleanAccess(ch); f(&a); return a }
	cases := map[string]struct {
		access ports.AssetAccess
		want   error
	}{
		"wrong channel":       {mod(func(a *ports.AssetAccess) { a.ChannelID = uuid.New() }), apperrors.ErrNotFound},
		"not attached":        {mod(func(a *ports.AssetAccess) { a.Attached, a.ChannelID = false, uuid.Nil }), apperrors.ErrNotFound},
		"message deleted":     {mod(func(a *ports.AssetAccess) { a.MessageDeleted = true }), apperrors.ErrNotFound},
		"message restricted":  {mod(func(a *ports.AssetAccess) { a.MessageModerationState = "RESTRICTED" }), apperrors.ErrNotFound},
		"message pending mod": {mod(func(a *ports.AssetAccess) { a.MessageModerationState = "PENDING" }), apperrors.ErrNotFound},
		"scan pending":        {mod(func(a *ports.AssetAccess) { a.ScanState = "PENDING" }), apperrors.ErrScanPending},
		"quarantined":         {mod(func(a *ports.AssetAccess) { a.ScanState = "QUARANTINED" }), apperrors.ErrNotFound},
		"scan failed":         {mod(func(a *ports.AssetAccess) { a.ScanState = "FAILED" }), apperrors.ErrNotFound},
		"purge pending":       {mod(func(a *ports.AssetAccess) { a.UploadState = "PURGE_PENDING" }), apperrors.ErrNotFound},
		"purged":              {mod(func(a *ports.AssetAccess) { a.UploadState = "PURGED" }), apperrors.ErrNotFound},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			aid := uuid.New()
			store := &lensPresigner{}
			h := &lensasset.Handler{Repo: &lensReader{access: map[uuid.UUID]ports.AssetAccess{aid: tc.access}}, Store: store}
			_, err := h.URL(context.Background(), lensasset.URLInput{ChannelID: ch, AssetID: aid})
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if store.calls != 0 {
				t.Fatal("a refused asset must never be signed")
			}
		})
	}
}

func TestLensURL_UnknownAssetAndNoStorage(t *testing.T) {
	t.Parallel()
	h := &lensasset.Handler{Repo: &lensReader{}, Store: &lensPresigner{}}
	if _, err := h.URL(context.Background(), lensasset.URLInput{ChannelID: uuid.New(), AssetID: uuid.New()}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("unknown asset: %v", err)
	}
	noStore := &lensasset.Handler{Repo: &lensReader{}}
	if _, err := noStore.URL(context.Background(), lensasset.URLInput{ChannelID: uuid.New(), AssetID: uuid.New()}); !errors.Is(err, apperrors.ErrUnavailable) {
		t.Fatalf("no storage: %v", err)
	}
	failing := &lensasset.Handler{Repo: &lensReader{access: map[uuid.UUID]ports.AssetAccess{}}, Store: &lensPresigner{err: errors.New("s3 down")}}
	ch, aid := uuid.New(), uuid.New()
	failing.Repo.(*lensReader).access[aid] = cleanAccess(ch)
	if _, err := failing.URL(context.Background(), lensasset.URLInput{ChannelID: ch, AssetID: aid}); !errors.Is(err, apperrors.ErrUnavailable) {
		t.Fatalf("presign failure: %v", err)
	}
}

func TestLensList_BoundsAndCursor(t *testing.T) {
	t.Parallel()
	repo := &lensReader{items: []ports.ChannelAttachment{{AssetID: uuid.New(), ChannelSeq: 4}}, last: 9, more: true}
	h := &lensasset.Handler{Repo: repo}
	page, err := h.List(context.Background(), lensasset.ListInput{ChannelID: uuid.New()})
	if err != nil || repo.gotLimit != lensasset.DefaultLimit || page.NextAfterSeq == nil || *page.NextAfterSeq != 9 {
		t.Fatalf("page %+v err %v limit %d", page, err, repo.gotLimit)
	}
	repo.more = false
	if page, _ = h.List(context.Background(), lensasset.ListInput{ChannelID: uuid.New()}); page.NextAfterSeq != nil {
		t.Fatal("no cursor expected on the last page")
	}
	for _, in := range []lensasset.ListInput{
		{ChannelID: uuid.Nil},
		{ChannelID: uuid.New(), AfterSeq: -1},
		{ChannelID: uuid.New(), Limit: lensasset.MaxLimit + 1},
	} {
		if _, err := h.List(context.Background(), in); !errors.Is(err, apperrors.ErrInvalidInput) {
			t.Fatalf("%+v: %v", in, err)
		}
	}
}

func TestLensRoutes_KeyIsolation(t *testing.T) {
	t.Parallel()
	ch, aid := uuid.New(), uuid.New()
	h := &lensasset.Handler{Repo: &lensReader{access: map[uuid.UUID]ports.AssetAccess{aid: cleanAccess(ch)}}, Store: &lensPresigner{}}
	mux := httpapi.NewMux(httpapi.Deps{InternalKey: "internal", BotKey: "bot", LensKey: "lens", LensAssets: h})
	urlPath := "/internal/v1/channels/" + ch.String() + "/assets/" + aid.String() + "/download-url"
	for key, want := range map[string]int{"": 401, "internal": 401, "bot": 401, "lens": 200} {
		req := httptest.NewRequest(http.MethodPost, urlPath, nil)
		if key != "" {
			req.Header.Set("X-Glitch-Internal-Key", key)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("key %q: status %d, want %d", key, rec.Code, want)
		}
		if want == 200 {
			var body map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if body["url"] == nil || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("body %v headers %v", body, rec.Header())
			}
		}
	}
	// Wrong channel through HTTP answers 404, not 403.
	req := httptest.NewRequest(http.MethodPost, "/internal/v1/channels/"+uuid.NewString()+"/assets/"+aid.String()+"/download-url", nil)
	req.Header.Set("X-Glitch-Internal-Key", "lens")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("wrong channel: %d", rec.Code)
	}
	// Unset key: the group answers 503 (fail closed).
	off := httpapi.NewMux(httpapi.Deps{LensAssets: h})
	req = httptest.NewRequest(http.MethodPost, "/internal/v1/channels/"+ch.String()+"/attachments", strings.NewReader(`{}`))
	req.Header.Set("X-Glitch-Internal-Key", "lens")
	rec = httptest.NewRecorder()
	off.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unset key: %d", rec.Code)
	}
}
