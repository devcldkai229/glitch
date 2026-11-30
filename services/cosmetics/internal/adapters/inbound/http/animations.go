package httpapi

import (
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/application/designer"
	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

// registerAnimations wires SVGA animations for Live gift effects.
func registerAnimations(mux *http.ServeMux, d Deps, authMW func(http.Handler) http.Handler) {
	h := func(pattern string, f func(Deps) http.HandlerFunc) { mux.Handle(pattern, authMW(f(d))) }
	h("GET /v1/designer/animations", listAnimations)
	h("POST /v1/designer/animations", importAnimation)
	h("GET /v1/animations/{id}/movie.svga", animationFile)
	h("GET /v1/animations/{id}", animationMeta)
	h("GET /v1/animations/{id}/audio/{n}", animationAudio)
}

func animationJSON(a ports.Animation, created bool) map[string]any {
	return map[string]any{
		"id": a.ID, "key": "svga/" + a.ID.String(), "name": a.Name, "format": a.Format, "bytes": a.Bytes,
		"width": a.Width, "height": a.Height, "fps": a.FPS, "frames": a.Frames, "duration_ms": a.Frames * 1000 / max(a.FPS, 1),
		"has_audio": a.HasAudio, "audio": audioView(a.Audio), "license": a.License, "attribution": a.Attribution,
		"created_at": a.CreatedAt.UTC().Format(time.RFC3339Nano), "created": created,
	}
}

func audioView(as []ports.AnimationAudio) []map[string]int {
	out := make([]map[string]int, len(as))
	for i, a := range as {
		out[i] = map[string]int{"n": a.N, "start_ms": a.StartMs, "offset_ms": a.OffsetMs}
	}
	return out
}

// GET /v1/animations/{id} — size, timing and sounds (what a player needs).
func animationMeta(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "not found")
			return
		}
		a, err := d.Designer.AnimationMeta(r.Context(), p.Issuer, p.Subject, id)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=300")
		writeJSON(w, http.StatusOK, map[string]any{"id": a.ID, "width": a.Width, "height": a.Height, "fps": a.FPS,
			"frames": a.Frames, "duration_ms": a.Frames * 1000 / max(a.FPS, 1), "audio": audioView(a.Audio)})
	}
}

// GET /v1/animations/{id}/audio/{n} — one MP3 sound of the movie.
func animationAudio(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		n, err2 := strconv.Atoi(r.PathValue("n"))
		if err != nil || err2 != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "not found")
			return
		}
		_, body, size, err := d.Designer.AnimationAudio(r.Context(), p.Issuer, p.Subject, id, n)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		defer body.Close()
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if size > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, body)
	}
}

func listAnimations(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		as, err := d.Designer.Animations(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		items := make([]map[string]any, len(as))
		for i, a := range as {
			items[i] = animationJSON(a, false)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// POST /v1/designer/animations — multipart: meta {name, license, attribution} + svga file.
func importAnimation(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxSVGABytes+128<<10)
		if err := r.ParseMultipartForm(domain.MaxSVGABytes + 64<<10); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "upload must be multipart and at most 16 MB")
			return
		}
		defer func() { _ = r.MultipartForm.RemoveAll() }()
		var meta struct {
			Name        string `json:"name"`
			License     string `json:"license"`
			Attribution string `json:"attribution"`
		}
		if err := json.Unmarshal([]byte(r.FormValue("meta")), &meta); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "meta must be JSON")
			return
		}
		f, _, err := r.FormFile("svga")
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "svga file is required")
			return
		}
		defer f.Close()
		buf, err := io.ReadAll(io.LimitReader(f, domain.MaxSVGABytes+1))
		if err != nil || len(buf) > domain.MaxSVGABytes {
			writeError(w, http.StatusBadRequest, "invalid_input", "the SVGA must be at most 16 MB")
			return
		}
		a, created, err := d.Designer.ImportAnimation(r.Context(), p.Issuer, p.Subject, designer.AnimationInput{
			Name: meta.Name, License: meta.License, Attribution: meta.Attribution, Data: buf,
		})
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		writeJSON(w, status, animationJSON(a, created))
	}
}

// GET /v1/animations/{id}/movie.svga — content never changes for an id.
func animationFile(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "not found")
			return
		}
		a, body, size, err := d.Designer.AnimationFile(r.Context(), p.Issuer, p.Subject, id)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		defer body.Close()
		etag := `"` + hex.EncodeToString(a.SHA256[:12]) + `"`
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if size > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, body)
	}
}
