// Package httpapi is the cosmetics HTTP adapter (stdlib ServeMux).
package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	app "github.com/devcldkai229/glitch/services/cosmetics/internal/application/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/application/designer"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/auth"
	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/google/uuid"
)

// Deps are the handler dependencies.
type Deps struct {
	Verifier auth.Verifier
	Service  *app.Service
	Designer *designer.Service
	// InternalKey gates /internal/* (empty: 503).
	InternalKey string
}

// NewMux builds the router.
func NewMux(d Deps) *http.ServeMux {
	mux := http.NewServeMux()
	authMW := RequireAccessToken(d.Verifier)
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("GET /v1/catalog", authMW(http.HandlerFunc(catalog(d))))
	mux.Handle("GET /v1/me/inventory", authMW(http.HandlerFunc(inventory(d))))
	mux.Handle("POST /v1/me/claims", authMW(http.HandlerFunc(claim(d))))
	mux.Handle("GET /v1/me/loadout", authMW(http.HandlerFunc(getLoadout(d))))
	mux.Handle("PUT /v1/me/loadout", authMW(http.HandlerFunc(putLoadout(d))))
	mux.Handle("POST /v1/me/loadout/apply-set", authMW(http.HandlerFunc(applySet(d))))
	mux.Handle("POST /v1/loadouts/batch", authMW(http.HandlerFunc(batchLoadouts(d))))
	mux.Handle("POST /v1/effects/entrance", authMW(http.HandlerFunc(entrance(d))))
	mux.Handle("POST /v1/effects/first-message", authMW(http.HandlerFunc(firstMessage(d))))
	mux.Handle("POST /v1/effects/voice-join", authMW(http.HandlerFunc(voiceJoin(d))))
	if d.Designer != nil {
		registerDesigner(mux, d, authMW)
	}
	// Live gift effects (GL-ADR-042).
	mux.Handle("GET /v1/gift-effects", authMW(http.HandlerFunc(giftEffectRevisions(d))))
	mux.Handle("GET /internal/v1/gift-effects", RequireInternalKey(d.InternalKey)(http.HandlerFunc(giftEffects(d))))
	// Packs bought with Coins (GL-ADR-057): Commerce reads the offer and, once
	// paid, asks for the grant (idempotent per order).
	mux.Handle("GET /internal/v1/packs/{slug}/offer", RequireInternalKey(d.InternalKey)(http.HandlerFunc(packOffer(d))))
	mux.Handle("POST /internal/v1/packs/{slug}/grants", RequireInternalKey(d.InternalKey)(http.HandlerFunc(grantPack(d))))
	mux.Handle("POST /internal/v1/orders/{id}/revoke", RequireInternalKey(d.InternalKey)(http.HandlerFunc(revokeOrder(d))))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

func writeAppError(w http.ResponseWriter, err error) {
	var missing *app.MissingItemsError
	switch {
	case errors.As(err, &missing):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "NOT_OWNED", "message": "you do not own every item yet", "items": missing.Items})
	case errors.Is(err, app.ErrNotForSale):
		writeError(w, http.StatusConflict, "NOT_FOR_SALE", "this pack is not on sale yet")
	case errors.Is(err, app.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, app.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "not found")
	case errors.Is(err, app.ErrForbidden):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "you cannot do that here")
	case errors.Is(err, app.ErrConflict):
		writeError(w, http.StatusConflict, "VERSION_CONFLICT", "your look changed elsewhere; reload and try again")
	case errors.Is(err, app.ErrInactive):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "account is not active")
	case errors.Is(err, app.ErrUnavailable):
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusServiceUnavailable, "unavailable", "cosmetics are temporarily unavailable")
	default:
		log.Printf("cosmetics: internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}

func principal(w http.ResponseWriter, r *http.Request) (auth.Principal, bool) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
	}
	return p, ok
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
		return false
	}
	return true
}

func loadoutJSON(l ports.Loadout) map[string]any {
	slots := map[string]any{}
	for _, e := range l.Slots {
		slots[e.Slot] = map[string]any{"item": e.Item, "kind": e.Kind, "revision": e.Revision, "render": e.Render}
	}
	return map[string]any{"user_id": l.UserID.String(), "version": l.Version, "slots": slots}
}

// GET /v1/catalog → collections, items (current revision render spec), sets.
func catalog(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := d.Service.Catalog(r.Context())
		if err != nil {
			writeAppError(w, err)
			return
		}
		cols := make([]map[string]any, 0, len(v.Collections))
		for _, c := range v.Collections {
			cols = append(cols, map[string]any{
				"slug": c.Slug, "theme": c.Theme, "colors": c.Colors, "origin": c.Origin,
				"name":        map[string]string{"en": c.NameEN, "vi": c.NameVI},
				"description": map[string]string{"en": c.DescriptionEN, "vi": c.DescriptionVI},
			})
		}
		items := make([]map[string]any, 0, len(v.Items))
		for _, it := range v.Items {
			items = append(items, map[string]any{
				"slug": it.Slug, "kind": it.Kind, "collection": it.Collection, "rarity": it.Rarity,
				"name": map[string]string{"en": it.NameEN, "vi": it.NameVI}, "status": it.Status,
				"revision": it.Revision, "render": it.Render, "slots": it.Slots, "origin": it.Origin,
				// Launch phase: catalog items are free gifts; Designer Studio items
				// come inside packs only (no Commerce yet).
				"acquire": map[string]string{"type": acquireType(it.Origin)},
			})
		}
		sets := make([]map[string]any, 0, len(v.Sets))
		for _, s := range v.Sets {
			acquire := "LAUNCH_GIFT"
			var coins any
			if s.Price.Priced() {
				acquire = "PRICE" // bought with Coins through Commerce (GL-ADR-057)
				coins = s.Price.Coins()
			}
			sets = append(sets, map[string]any{
				"slug": s.Slug, "collection": s.Collection, "slots": s.Slots, "origin": s.Origin,
				"name":        map[string]string{"en": s.NameEN, "vi": s.NameVI},
				"price":       priceJSON(s.Price),
				"price_coins": coins,
				"acquire":     map[string]string{"type": acquire},
			})
		}
		body, _ := json.Marshal(map[string]any{"collections": cols, "items": items, "sets": sets, "slots": domain.Slots()})
		sum := sha256.Sum256(body)
		etag := `"` + hex.EncodeToString(sum[:8]) + `"`
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, max-age=60")
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(body)
	}
}

func inventory(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		owned, err := d.Service.Inventory(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(owned))
		for _, o := range owned {
			items = append(items, map[string]any{"item": o.Item, "acquired_at": o.AcquiredAt.UTC().Format(time.RFC3339Nano)})
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// POST /v1/me/claims {items?:[slug], set?:slug} → {granted:[slug]}
func claim(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			Items []string `json:"items"`
			Set   string   `json:"set"`
		}
		if !decode(w, r, &body) {
			return
		}
		granted, err := d.Service.Claim(r.Context(), p.Issuer, p.Subject, body.Items, body.Set)
		if err != nil {
			writeAppError(w, err)
			return
		}
		if granted == nil {
			granted = []string{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"granted": granted})
	}
}

func getLoadout(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		l, err := d.Service.Loadout(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusOK, loadoutJSON(l))
	}
}

// PUT /v1/me/loadout {expected_version, slots:{slot: item|null}}
func putLoadout(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			ExpectedVersion *int64             `json:"expected_version"`
			Slots           map[string]*string `json:"slots"`
		}
		if !decode(w, r, &body) {
			return
		}
		if body.ExpectedVersion == nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "expected_version is required")
			return
		}
		changes := make([]domain.Change, 0, len(body.Slots))
		for slot, item := range body.Slots {
			c := domain.Change{Slot: slot}
			if item != nil {
				c.Item = *item
			}
			changes = append(changes, c)
		}
		l, err := d.Service.SetLoadout(r.Context(), p.Issuer, p.Subject, *body.ExpectedVersion, changes)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, loadoutJSON(l))
	}
}

// POST /v1/me/loadout/apply-set {set, expected_version}
func applySet(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			Set             string `json:"set"`
			ExpectedVersion *int64 `json:"expected_version"`
		}
		if !decode(w, r, &body) {
			return
		}
		if body.ExpectedVersion == nil || body.Set == "" {
			writeError(w, http.StatusBadRequest, "invalid_input", "set and expected_version are required")
			return
		}
		l, err := d.Service.ApplySet(r.Context(), p.Issuer, p.Subject, *body.ExpectedVersion, body.Set)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, loadoutJSON(l))
	}
}

// POST /v1/loadouts/batch {user_ids:[≤100]} → public loadouts (users with none are omitted).
func batchLoadouts(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			UserIDs []uuid.UUID `json:"user_ids"`
		}
		if !decode(w, r, &body) {
			return
		}
		ls, err := d.Service.Loadouts(r.Context(), p.Issuer, p.Subject, body.UserIDs)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(ls))
		for _, l := range ls {
			if len(l.Slots) > 0 {
				items = append(items, loadoutJSON(l))
			}
		}
		w.Header().Set("Cache-Control", "private, max-age=30")
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func triggerJSON(t app.TriggerResult) map[string]any {
	return map[string]any{"played": t.Played, "reason": t.Reason}
}

// POST /v1/effects/entrance {community_id}
func entrance(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			CommunityID uuid.UUID `json:"community_id"`
		}
		if !decode(w, r, &body) {
			return
		}
		if body.CommunityID == uuid.Nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "community_id is required")
			return
		}
		res, err := d.Service.Entrance(r.Context(), p.Issuer, p.Subject, body.CommunityID)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, triggerJSON(res))
	}
}

// POST /v1/effects/first-message {channel_id, message_id}
func firstMessage(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			ChannelID uuid.UUID `json:"channel_id"`
			MessageID uuid.UUID `json:"message_id"`
		}
		if !decode(w, r, &body) {
			return
		}
		if body.ChannelID == uuid.Nil || body.MessageID == uuid.Nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel_id and message_id are required")
			return
		}
		res, err := d.Service.FirstMessage(r.Context(), p.Issuer, p.Subject, body.ChannelID, body.MessageID)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, triggerJSON(res))
	}
}

func acquireType(origin string) string {
	if origin == "DESIGNER" {
		return "PACK_ONLY"
	}
	return "LAUNCH_GIFT"
}

// POST /v1/effects/voice-join {channel_id}
func voiceJoin(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			ChannelID uuid.UUID `json:"channel_id"`
		}
		if !decode(w, r, &body) {
			return
		}
		if body.ChannelID == uuid.Nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel_id is required")
			return
		}
		res, err := d.Service.VoiceJoin(r.Context(), p.Issuer, p.Subject, body.ChannelID)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, triggerJSON(res))
	}
}
