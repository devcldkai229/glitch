package httpapi

import (
	"net/http"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/botmessage"
	"github.com/google/uuid"
)

// POST /internal/v1/bot-messages {channel_id, reply_to_id, client_message_id, body}
// (QA service, MESSAGING_BOT_KEY). 201 created, 200 replay.
func handlePostBotMessage(h *botmessage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var body struct {
			ChannelID       string `json:"channel_id"`
			ReplyToID       string `json:"reply_to_id"`
			ClientMessageID string `json:"client_message_id"`
			Body            string `json:"body"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		ids, ok := parseUUIDList(w, []string{body.ChannelID, body.ReplyToID, body.ClientMessageID}, "channel_id, reply_to_id and client_message_id")
		if !ok {
			return
		}
		res, err := h.Post(r.Context(), botmessage.PostInput{ChannelID: ids[0], ReplyToID: ids[1], ClientMessageID: ids[2], Body: body.Body})
		if err != nil {
			writeAppError(w, err)
			return
		}
		status := http.StatusCreated
		if res.Replayed {
			status = http.StatusOK
		}
		writeJSON(w, status, map[string]any{
			"id": res.Message.ID.String(), "channel_id": res.Message.ChannelID.String(),
			"seq": res.Message.ChannelSeq, "replayed": res.Replayed,
		})
	}
}

// DELETE /internal/v1/channels/{cid}/bot-messages/{mid} → 204 (assistant messages only).
func handleRetractBotMessage(h *botmessage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		cid, err1 := uuid.Parse(r.PathValue("cid"))
		mid, err2 := uuid.Parse(r.PathValue("mid"))
		if err1 != nil || err2 != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel and message ids must be UUIDs")
			return
		}
		if _, err := h.Retract(r.Context(), cid, mid); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
