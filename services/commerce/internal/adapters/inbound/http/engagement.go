package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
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
			v, err := eng.Leaderboard(r.Context(), p, q.Get("period"), q.Get("side"), limit)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			items := make([]map[string]any, len(v.Items))
			for i, it := range v.Items {
				items[i] = map[string]any{"rank": it.Rank, "prev_rank": it.PrevRank, "user_id": it.UserID, "coins": it.Coins, "gifts": it.Gifts}
			}
			var me any
			if v.Me != nil {
				me = map[string]any{"rank": v.Me.Rank, "coins": v.Me.Coins, "gifts": v.Me.Gifts, "to_next": v.Me.ToNext, "beyond": v.Me.Beyond}
			}
			writeJSON(w, http.StatusOK, map[string]any{"period": q.Get("period"), "side": q.Get("side"),
				"from": v.From.Format(time.RFC3339), "to": v.To.Format(time.RFC3339), "items": items, "me": me})
		})
		h("GET /v1/leaderboards/hall", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			q := r.URL.Query()
			n, _ := strconv.Atoi(q.Get("windows"))
			winners, err := eng.Hall(r.Context(), p, q.Get("period"), q.Get("side"), n)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			// Rewards travel with the hall so the page never hard-codes them.
			writeJSON(w, http.StatusOK, map[string]any{"period": q.Get("period"), "side": q.Get("side"), "items": winnersJSON(winners),
				"rewards": map[string][3]int64{"week": app.Rewards["week"], "month": app.Rewards["month"]}})
		})
		h("GET /v1/leaderboards/titles", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			var users []uuid.UUID
			for _, raw := range strings.Split(r.URL.Query().Get("user_ids"), ",") {
				if raw = strings.TrimSpace(raw); raw == "" {
					continue
				}
				id, err := uuid.Parse(raw)
				if err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "user_ids are uuids")
					return
				}
				users = append(users, id)
			}
			winners, err := eng.Titles(r.Context(), p, users)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": winnersJSON(winners)})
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

func winnersJSON(ws []ports.Winner) []map[string]any {
	out := make([]map[string]any, len(ws))
	for i, x := range ws {
		side := "creators"
		if x.Side == "SENT" {
			side = "supporters"
		}
		out[i] = map[string]any{"period": x.Period, "side": side, "window_start": x.WindowStart.UTC().Format(time.RFC3339),
			"rank": x.Rank, "user_id": x.UserID, "coins": x.Coins, "gifts": x.Gifts, "reward_coins": x.RewardCoins}
	}
	return out
}
