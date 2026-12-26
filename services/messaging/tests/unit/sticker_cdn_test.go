package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sticker"
	"github.com/devcldkai229/glitch/services/messaging/internal/auth"
	"github.com/devcldkai229/glitch/services/messaging/internal/config"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

type cdnCatalog struct {
	ports.StickerCatalog
	files map[uuid.UUID]ports.StickerFile
}

func (c cdnCatalog) GetFile(_ context.Context, id uuid.UUID, thumb bool) (ports.StickerFile, error) {
	f, ok := c.files[id]
	if !ok {
		return ports.StickerFile{}, ports.ErrNotFound
	}
	if thumb {
		f.ObjectKey = "stickers/thumbs/" + f.SHA256 + ".webp"
	}
	return f, nil
}

type countingObjects struct{ reads int }

func (o *countingObjects) GetObject(context.Context, string) (io.ReadCloser, int64, error) {
	o.reads++
	return io.NopCloser(strings.NewReader("RIFF")), 4, nil
}

func TestStickerFile_CDNRedirectAndStream(t *testing.T) {
	t.Parallel()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier := &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &priv.PublicKey}
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{identityclient.Key(testIssuer, "alice"): {ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE"}}}
	id := uuid.Must(uuid.NewV7())
	catalog := cdnCatalog{files: map[uuid.UUID]ports.StickerFile{
		id: {ObjectKey: "stickers/abc.webp", ContentType: "image/webp", SHA256: "abc"},
	}}
	tok := signAccess(t, priv, "alice")

	get := func(h *sticker.Handler, path string) *httptest.ResponseRecorder {
		t.Helper()
		mux := httpapi.NewMux(httpapi.Deps{Verifier: verifier, Stickers: h})
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	objs := &countingObjects{}
	cdn := &sticker.Handler{Users: users, Catalog: catalog, Objects: objs, PublicBaseURL: "https://d1.cloudfront.net"}
	rec := get(cdn, "/v1/stickers/"+id.String()+"/file?variant=thumb")
	if rec.Code != http.StatusPermanentRedirect {
		t.Fatalf("cdn status=%d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "https://d1.cloudfront.net/stickers/thumbs/abc.webp" {
		t.Fatalf("location=%q", loc)
	}
	if objs.reads != 0 {
		t.Fatalf("CDN mode read the object %d times", objs.reads)
	}
	if rec := get(cdn, "/v1/stickers/"+uuid.Must(uuid.NewV7()).String()+"/file"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown sticker status=%d", rec.Code)
	}
	// Without a token the CDN location is not revealed.
	mux := httpapi.NewMux(httpapi.Deps{Verifier: verifier, Stickers: cdn})
	anon := httptest.NewRecorder()
	mux.ServeHTTP(anon, httptest.NewRequest(http.MethodGet, "/v1/stickers/"+id.String()+"/file", nil))
	if anon.Code != http.StatusUnauthorized || anon.Header().Get("Location") != "" {
		t.Fatalf("anonymous status=%d location=%q", anon.Code, anon.Header().Get("Location"))
	}

	stream := &sticker.Handler{Users: users, Catalog: catalog, Objects: objs}
	rec = get(stream, "/v1/stickers/"+id.String()+"/file")
	if rec.Code != http.StatusOK || rec.Body.String() != "RIFF" || objs.reads != 1 {
		t.Fatalf("stream status=%d body=%q reads=%d", rec.Code, rec.Body.String(), objs.reads)
	}
}

func TestStickerPublicBaseValidation(t *testing.T) {
	t.Parallel()
	ok := []string{"", "https://d1.cloudfront.net", "http://localhost:4566"}
	for _, v := range ok {
		if err := (config.Storage{StickerPublicBaseURL: v}).ValidateStickerBase(); err != nil {
			t.Errorf("%q: %v", v, err)
		}
	}
	bad := []string{"http://d1.cloudfront.net", "https://d1.cloudfront.net/x", "https://d1.cloudfront.net?a=1", "cdn.example.com", "javascript:alert(1)"}
	for _, v := range bad {
		if err := (config.Storage{StickerPublicBaseURL: v}).ValidateStickerBase(); err == nil {
			t.Errorf("%q accepted", v)
		}
	}
}
