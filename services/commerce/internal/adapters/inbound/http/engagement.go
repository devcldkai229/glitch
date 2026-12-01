package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/auth"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// RegisterEngagement wires live goals, top supporters and the gift
// leaderboards (GL-ADR-046).
func RegisterEngagement(eng *app.Engagement) func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
	return func(mux *http.ServeMux, authMW, _ func(http.Handler) http.Handler) {
		h := func(pattern string, fn func(http.ResponseWriter, *http.Request, app.Principal)) {
			mux.Handle(pattern, authMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				p, ok := auth.PrincipalFrom(r.Context())
				if !ok {
					writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
					return
				}
				w.Header().Set("Cache-Control", "no-store")
				fn(w, r, app.Principal{Issuer: p.Issuer, Subject: p.Subject})
			})))
		}
		bid := func(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
			id, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				writeError(w, http.StatusNotFound, "not_found", "not found")
				return uuid.Nil, false
			}
			return id, true
		}
		h("GET /v1/broadcasts/{id}/board", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := bid(w, r)
			if !ok {
				return
			}
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			b, err := eng.Board(r.Context(), p, id, limit)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			out := map[string]any{"goal": nil, "supporters": supportersJSON(b.Supporters)}
			if b.Goal != nil {
				out["goal"] = goalJSON(*b.Goal)
			}
			writeJSON(w, http.StatusOK, out)
		})
		h("PUT /v1/broadcasts/{id}/goal", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := bid(w, r)
			if !ok {
				return
			}
			var body struct {
				Title  string `json:"title"`
				Target int64  `json:"target_coins"`
				Items  []struct {
					GiftID   uuid.UUID `json:"gift_id"`
					Quantity int64     `json:"quantity"`
				} `json:"items"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&body); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
				return
			}
			items := make([]app.GoalItemInput, len(body.Items))
			for i, it := range body.Items {
				items[i] = app.GoalItemInput{Gift: it.GiftID, Quantity: it.Quantity}
			}
			g, err := eng.SetGoal(r.Context(), p, id, body.Title, body.Target, items)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, goalJSON(g))
		})
		h("DELETE /v1/broadcasts/{id}/goal", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := bid(w, r)
			if !ok {
				return
			}
			if err := eng.EndGoal(r.Context(), p, id); err != nil {
				writeFlaresError(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		h("GET /v1/leaderboards", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			q := r.URL.Query()
			limit, _ := strconv.Atoi(q.Get("limit"))
			items, from, to, err := eng.Leaderboard(r.Context(), p, q.Get("period"), q.Get("side"), limit)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"period": q.Get("period"), "side": q.Get("side"),
				"from": from.Format(time.RFC3339), "to": to.Format(time.RFC3339), "items": supportersJSON(items)})
		})
	}
}

func goalJSON(g ports.Goal) map[string]any {
	items := make([]map[string]any, len(g.Items))
	for i, it := range g.Items {
		items[i] = map[string]any{"gift_id": it.GiftID, "sku": it.SKU, "quantity": it.Quantity, "progress": it.Progress}
	}
	var target any
	if g.Target > 0 {
		target = g.Target
	}
	return map[string]any{"id": g.ID, "title": g.Title, "target_coins": target, "progress_coins": g.Progress, "items": items,
		"started_at": g.StartedAt.UTC().Format(time.RFC3339Nano), "reached": g.Reached()}
}

func supportersJSON(xs []ports.Supporter) []map[string]any {
	out := make([]map[string]any, len(xs))
	for i, x := range xs {
		out[i] = map[string]any{"rank": i + 1, "user_id": x.UserID, "coins": x.Coins, "gifts": x.Gifts}
	}
	return out
}
