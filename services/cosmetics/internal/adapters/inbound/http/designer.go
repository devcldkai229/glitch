package httpapi

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/application/designer"
	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/google/uuid"
)

// Designer Studio routes (GL-ADR-035). Every /v1/designer route requires an
// active designer grant (checked by the use case, never by the client).

func registerDesigner(mux *http.ServeMux, d Deps, authMW func(http.Handler) http.Handler) {
	h := func(pattern string, f func(Deps) http.HandlerFunc) { mux.Handle(pattern, authMW(f(d))) }
	h("GET /v1/designer/me", designerMe)
	h("GET /v1/designer/assets", listAssets)
	h("POST /v1/designer/assets", importAsset)
	h("GET /v1/designer/workspace", workspace)
	h("POST /v1/designer/items", saveItem)
	h("PUT /v1/designer/items/{slug}", saveItem)
	h("POST /v1/designer/collections", saveCollection)
	h("PUT /v1/designer/collections/{slug}", saveCollection)
	h("POST /v1/designer/collections/{slug}/publish", publish)
	h("POST /v1/designer/collections/{slug}/retire", retire)
	h("POST /v1/designer/collections/{slug}/sets", saveSet)
	h("PUT /v1/designer/sets/{slug}", saveSet)
	h("POST /v1/designer/sets/{slug}/unpublish", unpublishSet)
	h("GET /v1/assets/{id}/sheet.json", assetSheet)
	h("GET /v1/assets/{id}/sheet.png", assetPNG)
	registerDesignerGifts(mux, d, authMW)
	registerAnimations(mux, d, authMW)
}

func writeDesignerError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, designer.ErrInvalidInput):
		msg := "invalid request"
		if s := err.Error(); len(s) > len(designer.ErrInvalidInput.Error())+2 {
			msg = s[len(designer.ErrInvalidInput.Error())+2:]
		}
		writeError(w, http.StatusBadRequest, "invalid_input", msg)
	case errors.Is(err, designer.ErrForbidden):
		writeError(w, http.StatusForbidden, "NOT_DESIGNER", "Designer Studio needs the designer role")
	case errors.Is(err, designer.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "not found")
	case errors.Is(err, designer.ErrConflict):
		writeError(w, http.StatusConflict, "VERSION_CONFLICT", "this was changed elsewhere; reload and try again")
	case errors.Is(err, designer.ErrInactive):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "account is not active")
	case errors.Is(err, designer.ErrUnavailable):
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Designer Studio is temporarily unavailable")
	default:
		log.Printf("cosmetics designer: internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}

func designerMe(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		_, is, err := d.Designer.Actor(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusOK, map[string]any{"designer": is})
	}
}

func assetJSON(a ports.Asset) map[string]any {
	return map[string]any{
		"id": a.ID.String(), "key": "asset/" + a.ID.String(), "name": a.Name, "family": a.Family,
		"width": a.Width, "height": a.Height, "frame_w": a.FrameW, "frame_h": a.FrameH, "frame_count": a.FrameCount,
		"loop": a.Loop, "bytes": a.Bytes, "license": a.License, "attribution": a.Attribution, "source_path": a.SourcePath,
		"created_at": a.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

// GET /v1/designer/assets?q=&family=&cursor=&limit= (cursor = "<unix nanos>_<id>")
func listAssets(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		qs := r.URL.Query()
		q := ports.AssetQuery{Search: qs.Get("q"), Family: qs.Get("family")}
		if v := qs.Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid_input", "bad limit")
				return
			}
			q.Limit = n
		}
		if c := qs.Get("cursor"); c != "" {
			t, id, ok := parseCursor(c)
			if !ok {
				writeError(w, http.StatusBadRequest, "invalid_input", "bad cursor")
				return
			}
			q.AfterTime, q.AfterID = &t, id
		}
		list, err := d.Designer.Assets(r.Context(), p.Issuer, p.Subject, q)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(list))
		for _, a := range list {
			items = append(items, assetJSON(a))
		}
		var next any
		limit := q.Limit
		if limit == 0 {
			limit = designer.DefaultAssetPage
		}
		if len(list) == limit && limit <= designer.MaxAssetPage {
			last := list[len(list)-1]
			next = strconv.FormatInt(last.CreatedAt.UnixNano(), 10) + "_" + last.ID.String()
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "next": next})
	}
}

func parseCursor(c string) (time.Time, uuid.UUID, bool) {
	for i := 0; i < len(c); i++ {
		if c[i] == '_' {
			n, err := strconv.ParseInt(c[:i], 10, 64)
			id, err2 := uuid.Parse(c[i+1:])
			if err != nil || err2 != nil {
				return time.Time{}, uuid.Nil, false
			}
			return time.Unix(0, n).UTC(), id, true
		}
	}
	return time.Time{}, uuid.Nil, false
}

// POST /v1/designer/assets multipart: "png" (file) + "meta" (JSON:
// {name, family, source_path, license, attribution, sheet:{w,h,pivot,loop,frames}}).
func importAsset(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxAssetBytes+128<<10)
		if err := r.ParseMultipartForm(domain.MaxAssetBytes + 64<<10); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "upload must be multipart and at most 4 MB")
			return
		}
		defer func() { _ = r.MultipartForm.RemoveAll() }()
		var meta struct {
			Name        string       `json:"name"`
			Family      string       `json:"family"`
			SourcePath  string       `json:"source_path"`
			License     string       `json:"license"`
			Attribution string       `json:"attribution"`
			Sheet       domain.Sheet `json:"sheet"`
		}
		if err := json.Unmarshal([]byte(r.FormValue("meta")), &meta); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "meta must be JSON")
			return
		}
		f, _, err := r.FormFile("png")
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "png file is required")
			return
		}
		defer f.Close()
		buf, err := io.ReadAll(io.LimitReader(f, domain.MaxAssetBytes+1))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "could not read the file")
			return
		}
		a, created, err := d.Designer.ImportAsset(r.Context(), p.Issuer, p.Subject, designer.ImportInput{
			Meta:  domain.AssetMeta{Name: meta.Name, Family: meta.Family, SourcePath: meta.SourcePath, License: meta.License, Attribution: meta.Attribution},
			Sheet: meta.Sheet, PNG: buf,
		})
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		out := assetJSON(a)
		out["created"] = created
		writeJSON(w, status, out)
	}
}

func priceJSON(p *domain.Price) any {
	if p == nil {
		return nil
	}
	return map[string]any{"amount_minor": p.AmountMinor, "currency": p.Currency}
}

func workspace(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ws, err := d.Designer.Workspace(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		cols := make([]map[string]any, 0, len(ws.Collections))
		for _, c := range ws.Collections {
			cols = append(cols, collectionJSON(c))
		}
		items := make([]map[string]any, 0, len(ws.Items))
		for _, it := range ws.Items {
			items = append(items, itemJSON(it))
		}
		sets := make([]map[string]any, 0, len(ws.Sets))
		for _, s := range ws.Sets {
			sets = append(sets, setJSON(s))
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusOK, map[string]any{"collections": cols, "items": items, "sets": sets})
	}
}

func collectionJSON(c ports.DesignerCollection) map[string]any {
	colors := c.Colors
	if colors == nil {
		colors = []string{}
	}
	return map[string]any{
		"slug": c.Slug, "theme": c.Theme, "colors": colors, "status": c.Status, "version": c.Version,
		"name":        map[string]string{"en": c.NameEN, "vi": c.NameVI},
		"description": map[string]string{"en": c.DescriptionEN, "vi": c.DescriptionVI},
	}
}

func itemJSON(it ports.DesignerItem) map[string]any {
	return map[string]any{
		"slug": it.Slug, "kind": it.Kind, "slots": it.Slots, "collection": it.Collection, "rarity": it.Rarity,
		"name": map[string]string{"en": it.NameEN, "vi": it.NameVI}, "status": it.Status, "revision": it.Revision,
		"render": it.Render, "version": it.Version, "updated_at": it.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func setJSON(s ports.DesignerSet) map[string]any {
	return map[string]any{
		"slug": s.Slug, "collection": s.Collection, "slots": s.Slots, "status": s.Status, "version": s.Version,
		"name":        map[string]string{"en": s.NameEN, "vi": s.NameVI},
		"description": map[string]string{"en": s.DescriptionEN, "vi": s.DescriptionVI},
		"price":       priceJSON(s.Price),
	}
}

type bilingual struct {
	EN string `json:"en"`
	VI string `json:"vi"`
}

// POST /v1/designer/items | PUT /v1/designer/items/{slug}
func saveItem(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			Slot            string            `json:"slot"`
			Collection      string            `json:"collection"`
			Rarity          string            `json:"rarity"`
			Name            bilingual         `json:"name"`
			Render          domain.RenderSpec `json:"render"`
			ExpectedVersion int64             `json:"expected_version"`
		}
		if !decode(w, r, &body) {
			return
		}
		it, err := d.Designer.SaveItem(r.Context(), p.Issuer, p.Subject, ports.ItemInput{
			Slug: r.PathValue("slug"), Slot: body.Slot, Collection: body.Collection, Rarity: body.Rarity,
			NameEN: body.Name.EN, NameVI: body.Name.VI, Render: body.Render, Expected: body.ExpectedVersion,
		})
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, itemJSON(it))
	}
}

// POST /v1/designer/collections | PUT /v1/designer/collections/{slug}
func saveCollection(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			Theme           string    `json:"theme"`
			Name            bilingual `json:"name"`
			Description     bilingual `json:"description"`
			Colors          []string  `json:"colors"`
			ExpectedVersion int64     `json:"expected_version"`
		}
		if !decode(w, r, &body) {
			return
		}
		c, err := d.Designer.SaveCollection(r.Context(), p.Issuer, p.Subject, ports.CollectionInput{
			Slug: r.PathValue("slug"), Theme: body.Theme, NameEN: body.Name.EN, NameVI: body.Name.VI,
			DescriptionEN: body.Description.EN, DescriptionVI: body.Description.VI, Colors: body.Colors, Expected: body.ExpectedVersion,
		})
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, collectionJSON(c))
	}
}

// POST /v1/designer/collections/{slug}/sets | PUT /v1/designer/sets/{slug}
func saveSet(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			Collection      string            `json:"collection"`
			Name            bilingual         `json:"name"`
			Description     bilingual         `json:"description"`
			Slots           map[string]string `json:"slots"`
			Price           *domain.Price     `json:"price"`
			ExpectedVersion int64             `json:"expected_version"`
		}
		if !decode(w, r, &body) {
			return
		}
		in := ports.SetInput{Collection: body.Collection, NameEN: body.Name.EN, NameVI: body.Name.VI,
			DescriptionEN: body.Description.EN, DescriptionVI: body.Description.VI, Slots: body.Slots, Price: body.Price,
			Expected: body.ExpectedVersion}
		if r.Method == http.MethodPost {
			in.Collection = r.PathValue("slug")
		} else {
			in.Slug = r.PathValue("slug")
		}
		s, err := d.Designer.SaveSet(r.Context(), p.Issuer, p.Subject, in)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, setJSON(s))
	}
}

func versionBody(w http.ResponseWriter, r *http.Request) (int64, bool) {
	var body struct {
		ExpectedVersion *int64 `json:"expected_version"`
	}
	if !decode(w, r, &body) {
		return 0, false
	}
	if body.ExpectedVersion == nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "expected_version is required")
		return 0, false
	}
	return *body.ExpectedVersion, true
}

func publish(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		v, ok := versionBody(w, r)
		if !ok {
			return
		}
		res, err := d.Designer.Publish(r.Context(), p.Issuer, p.Subject, r.PathValue("slug"), v)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": res.Items, "sets": res.Sets})
	}
}

func retire(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		v, ok := versionBody(w, r)
		if !ok {
			return
		}
		if err := d.Designer.Retire(r.Context(), p.Issuer, p.Subject, r.PathValue("slug"), v); err != nil {
			writeDesignerError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /v1/designer/sets/{slug}/unpublish {expected_version} → the pack, back to DRAFT.
func unpublishSet(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		v, ok := versionBody(w, r)
		if !ok {
			return
		}
		set, err := d.Designer.UnpublishSet(r.Context(), p.Issuer, p.Subject, r.PathValue("slug"), v)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, setJSON(set))
	}
}

func assetID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "bad asset id")
		return uuid.Nil, false
	}
	return id, true
}

func assetCache(w http.ResponseWriter, r *http.Request, a ports.Asset, suffix string) bool {
	etag := `"` + hex.EncodeToString(a.ContentHash[:12]) + suffix + `"`
	w.Header().Set("ETag", etag)
	// Asset content never changes (content hash); visibility is checked per request.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return true
	}
	return false
}

// GET /v1/assets/{id}/sheet.json → the frame manifest the renderer reads.
func assetSheet(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id, ok := assetID(w, r)
		if !ok {
			return
		}
		a, _, _, err := d.Designer.AssetFile(r.Context(), p.Issuer, p.Subject, id, false)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		if assetCache(w, r, a, "j") {
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(a.Sheet)
	}
}

// GET /v1/assets/{id}/sheet.png → the sprite sheet bytes (from S3).
func assetPNG(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id, ok := assetID(w, r)
		if !ok {
			return
		}
		a, body, size, err := d.Designer.AssetFile(r.Context(), p.Issuer, p.Subject, id, r.Header.Get("If-None-Match") == "")
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		if body != nil {
			defer body.Close()
		}
		if assetCache(w, r, a, "p") {
			return
		}
		if body == nil { // a stale If-None-Match: fetch the bytes now
			_, body, size, err = d.Designer.AssetFile(r.Context(), p.Issuer, p.Subject, id, true)
			if err != nil {
				writeDesignerError(w, err)
				return
			}
			defer body.Close()
		}
		w.Header().Set("Content-Type", "image/png")
		if size > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		}
		_, _ = io.Copy(w, body)
	}
}
