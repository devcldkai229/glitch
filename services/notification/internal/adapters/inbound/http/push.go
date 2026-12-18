package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/application/pushdevices"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
)

// Mobile push devices (GL-ADR-069, contracts/notification-push.md). The
// token is accepted on PUT and never returned.

type pushDeviceDTO struct {
	ID          string `json:"id"`
	Platform    string `json:"platform"`
	DeviceLabel string `json:"device_label"`
	Locale      string `json:"locale"`
	CreatedAt   string `json:"created_at"`
	LastSeenAt  string `json:"last_seen_at"`
}

func toPushDeviceDTO(d ports.PushDevice) pushDeviceDTO {
	return pushDeviceDTO{
		ID: d.ID.String(), Platform: d.Platform, DeviceLabel: d.Label, Locale: d.Locale,
		CreatedAt: d.CreatedAt.UTC().Format(time.RFC3339Nano), LastSeenAt: d.LastSeenAt.UTC().Format(time.RFC3339Nano),
	}
}

// PUT /v1/push-devices
func handlePushDevicePut(h *pushdevices.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Token       string `json:"token"`
			Platform    string `json:"platform"`
			DeviceLabel string `json:"device_label"`
			Locale      string `json:"locale"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		d, err := h.Register(r.Context(), pushdevices.RegisterInput{
			Who: who(r), Token: body.Token, Platform: body.Platform, Label: body.DeviceLabel, Locale: body.Locale,
		})
		if err != nil {
			writePushError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toPushDeviceDTO(d))
	}
}

// GET /v1/push-devices
func handlePushDeviceList(h *pushdevices.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := h.List(r.Context(), who(r))
		if err != nil {
			writePushError(w, err)
			return
		}
		items := make([]pushDeviceDTO, 0, len(list))
		for _, d := range list {
			items = append(items, toPushDeviceDTO(d))
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// DELETE /v1/push-devices/{id}
func handlePushDeviceDelete(h *pushdevices.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "push device not found")
			return
		}
		if err := h.Remove(r.Context(), who(r), id); err != nil {
			writePushError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func writePushError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pushdevices.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid push device")
	case errors.Is(err, pushdevices.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "push device not found")
	case errors.Is(err, pushdevices.ErrTokenInUse):
		writeError(w, http.StatusConflict, "token_in_use", "this push token is in use by another account")
	default:
		writeAppError(w, err)
	}
}
