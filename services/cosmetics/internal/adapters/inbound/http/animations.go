package httpapi

import (
	"bytes"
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
	h("GET /v1/animations/{id}/file/{name}", animationVariant)
}

func animationJSON(a ports.Animation, created bool) map[string]any {
	key, duration := "svga/"+a.ID.String(), a.Frames*1000/max(a.FPS, 1)
	if a.Format == "VIDEO" {
		key = "video/" + a.ID.String()
		if d, ok := a.Variants["duration_ms"].(float64); ok {
			duration = int(d)
		}
	}
	return map[string]any{
		"id": a.ID, "key": key, "name": a.Name, "format": a.Format, "bytes": a.Bytes,
		"width": a.Width, "height": a.Height, "fps": a.FPS, "frames": a.Frames, "duration_ms": duration,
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

// POST /v1/designer/animations — multipart: meta {name, license, attribution}
// + an `svga` file (<= 16 MB) or a transparent WebM `video` (<= 48 MB).
func importAnimation(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxVideoUploadBytes+128<<10)
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "upload must be multipart: an SVGA up to 16 MB or a WebM up to 48 MB")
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
		if vf, _, err := r.FormFile("video"); err == nil {
			defer vf.Close()
			buf, err := io.ReadAll(io.LimitReader(vf, domain.MaxVideoUploadBytes+1))
			if err != nil || len(buf) > domain.MaxVideoUploadBytes {
				writeError(w, http.StatusBadRequest, "invalid_input", "the video must be at most 48 MB")
				return
			}
			a, created, err := d.Designer.ImportVideo(r.Context(), p.Issuer, p.Subject, designer.AnimationInput{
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
			return
		}
		f, _, err := r.FormFile("svga")
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "an svga or video file is required")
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

// GET /v1/animations/{id}/file/{movie.webm|alpha.mp4|poster.png} — a VIDEO
// gift's files. Range requests are served (Safari plays video only with
// them); content never changes for an id.
func animationVariant(d Deps) http.HandlerFunc {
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
		name := r.PathValue("name")
		a, body, _, err := d.Designer.AnimationVariant(r.Context(), p.Issuer, p.Subject, id, name)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		defer body.Close()
		raw, err := io.ReadAll(io.LimitReader(body, 64<<20))
		if err != nil {
			writeError(w, http.StatusBadGateway, "unavailable", "storage read failed")
			return
		}
		enc, _ := a.Variants["enc"].(string)
		w.Header().Set("ETag", `"`+hex.EncodeToString(a.SHA256[:12])+"-"+enc+"-"+name+`"`)
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		w.Header().Set("Content-Type", designer.VideoFiles[name])
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, name, a.CreatedAt, bytes.NewReader(raw))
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
