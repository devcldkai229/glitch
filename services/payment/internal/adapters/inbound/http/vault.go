package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	app "github.com/devcldkai229/glitch/services/payment/internal/application/intents"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/card"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"
)

// Card vault routes (GL-ADR-059), internal: the owner service decides who
// may manage a holder's cards and calls these with its internal key. Card
// numbers and CVCs are read once and never logged, echoed or stored.

func methodJSON(m ports.PaymentMethod) map[string]any {
	return map[string]any{
		"id": m.ID.String(), "holder_type": m.HolderType, "holder_id": m.HolderID.String(), "brand": m.Brand, "last4": m.Last4,
		"exp_month": m.ExpMonth, "exp_year": m.ExpYear, "holder_name": m.Holder, "is_default": m.IsDefault,
		"created_at": m.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func vaultFail(w http.ResponseWriter, err error) {
	field := map[error]string{app.ErrCardNumber: "number", app.ErrCardExpiry: "expiry", app.ErrCardCVC: "cvc", app.ErrCardHolder: "holder_name"}
	for e, f := range field {
		if errors.Is(err, e) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "CARD_INVALID", "field": f, "message": "card " + f + " is invalid"})
			return
		}
	}
	if errors.Is(err, app.ErrNoVault) {
		writeError(w, http.StatusServiceUnavailable, "vault_off", "card vault not configured")
		return
	}
	fail(w, err)
}

func registerVault(mux *http.ServeMux, d Deps) {
	key := d.InternalKey
	pathID := func(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
		v, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id is a uuid")
		}
		return v, err == nil
	}
	mux.Handle("GET /internal/v1/payment-methods", requireKey(key, func(w http.ResponseWriter, r *http.Request) {
		hid, err := uuid.Parse(r.URL.Query().Get("holder_id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "holder_id is a uuid")
			return
		}
		list, err := d.Service.ListMethods(r.Context(), r.URL.Query().Get("holder_type"), hid)
		if err != nil {
			vaultFail(w, err)
			return
		}
		items := make([]map[string]any, 0, len(list))
		for _, m := range list {
			items = append(items, methodJSON(m))
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}))
	mux.Handle("POST /internal/v1/payment-methods", requireKey(key, func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			HolderType string    `json:"holder_type"`
			HolderID   uuid.UUID `json:"holder_id"`
			Number     string    `json:"number"`
			ExpMonth   int       `json:"exp_month"`
			ExpYear    int       `json:"exp_year"`
			CVC        string    `json:"cvc"`
			HolderName string    `json:"holder_name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&b); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON")
			return
		}
		m, created, err := d.Service.AddMethod(r.Context(), app.AddMethodInput{HolderType: b.HolderType, HolderID: b.HolderID,
			Card: card.Input{Number: b.Number, ExpMonth: b.ExpMonth, ExpYear: b.ExpYear, CVC: b.CVC, Holder: b.HolderName}})
		if err != nil {
			vaultFail(w, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		writeJSON(w, status, methodJSON(m))
	}))
	mux.Handle("GET /internal/v1/payment-methods/{id}", requireKey(key, func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		m, err := d.Service.GetMethod(r.Context(), id)
		if err != nil {
			vaultFail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, methodJSON(m))
	}))
	mux.Handle("DELETE /internal/v1/payment-methods/{id}", requireKey(key, func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if err := d.Service.RemoveMethod(r.Context(), id); err != nil {
			vaultFail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("POST /internal/v1/payment-methods/{id}/default", requireKey(key, func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if err := d.Service.SetDefaultMethod(r.Context(), id); err != nil {
			vaultFail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("POST /internal/v1/holders/{type}/{id}/erase", requireKey(key, func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		n, err := d.Service.EraseHolder(r.Context(), r.PathValue("type"), id)
		if err != nil {
			vaultFail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int64{"removed": n})
	}))
}
