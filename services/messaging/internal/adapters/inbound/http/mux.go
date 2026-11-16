package httpapi

import (
	"net/http"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/deletemessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/editmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/getmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/listhistory"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/readstate"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sendmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/upload"
	"github.com/devcldkai229/glitch/services/messaging/internal/auth"
)

// Deps wires Messaging HTTP handlers.
type Deps struct {
	Verifier   auth.Verifier
	Send       *sendmessage.Handler
	List       *listhistory.Handler
	Get        *getmessage.Handler
	Edit       *editmessage.Handler
	Delete     *deletemessage.Handler
	MarkRead   *readstate.Advance
	ReadStates *readstate.Query
	Reactions  *reaction.Handler
	Uploads    *upload.Create
	Completes  *upload.Complete
	AssetURLs  *upload.URL
}

// NewMux returns the HTTP handler for Messaging.
func NewMux(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", handleLive)

	authMW := RequireAccessToken(deps.Verifier)
	mux.Handle("POST /v1/channels/{cid}/messages", authMW(http.HandlerFunc(handleSendMessage(deps.Send))))
	mux.Handle("GET /v1/channels/{cid}/messages/{mid}", authMW(http.HandlerFunc(handleGetMessage(deps.Get))))
	mux.Handle("PATCH /v1/channels/{cid}/messages/{mid}", authMW(http.HandlerFunc(handleEditMessage(deps.Edit))))
	mux.Handle("DELETE /v1/channels/{cid}/messages/{mid}", authMW(http.HandlerFunc(handleDeleteMessage(deps.Delete))))
	mux.Handle("GET /v1/channels/{cid}/messages", authMW(http.HandlerFunc(handleListMessages(deps.List))))
	mux.Handle("PUT /v1/channels/{cid}/messages/{mid}/reactions/{key}/@me", authMW(http.HandlerFunc(handleReaction(deps.Reactions, true))))
	mux.Handle("DELETE /v1/channels/{cid}/messages/{mid}/reactions/{key}/@me", authMW(http.HandlerFunc(handleReaction(deps.Reactions, false))))
	mux.Handle("PUT /v1/channels/{cid}/read", authMW(http.HandlerFunc(handleMarkRead(deps.MarkRead))))
	mux.Handle("POST /v1/read-states/query", authMW(http.HandlerFunc(handleQueryReadStates(deps.ReadStates))))
	mux.Handle("POST /v1/channels/{cid}/uploads", authMW(http.HandlerFunc(handleCreateUpload(deps.Uploads))))
	mux.Handle("POST /v1/uploads/{assetId}/complete", authMW(http.HandlerFunc(handleCompleteUpload(deps.Completes))))
	mux.Handle("GET /v1/attachments/{assetId}/url", authMW(http.HandlerFunc(handleAttachmentURL(deps.AssetURLs))))
	return mux
}

func handleLive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
