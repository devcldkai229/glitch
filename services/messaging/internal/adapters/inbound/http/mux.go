package httpapi

import (
	"context"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/feed"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sticker"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/batchget"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/botmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/channelactivity"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/contentdeletion"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/deletemessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/directmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/editmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/getmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/lensasset"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/listhistory"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/messagerange"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/pin"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/readstate"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/report"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/retention"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/revisions"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sendmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/thread"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/typing"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/upload"
	"github.com/devcldkai229/glitch/services/messaging/internal/auth"
)

// Deps wires Messaging HTTP handlers.
type Deps struct {
	// Ready probes the dependencies a request needs (the database); nil → 503.
	Ready      func(ctx context.Context) error
	Verifier   auth.Verifier
	Send       *sendmessage.Handler
	List       *listhistory.Handler
	Get        *getmessage.Handler
	Edit       *editmessage.Handler
	Delete     *deletemessage.Handler
	MarkRead   *readstate.Advance
	ReadStates *readstate.Query
	// Feed is the Home slices across channels (GL-ADR-033).
	Feed      *feed.Handler
	Reactions *reaction.Handler
	Reactors  *reaction.Reactors
	Uploads   *upload.Create
	Completes *upload.Complete
	AssetURLs *upload.URL
	// Stickers serves the sticker picker and files (nil → 503).
	Stickers  *sticker.Handler
	Revisions *revisions.Handler
	Threads   *thread.Handler
	Pins      *pin.Handler
	// Reports are message reports and the moderation queue (GL-ADR-056).
	Reports *report.Handler
	// DMs is the 1:1 inbox (GL-ADR-031); messages use the channel routes.
	DMs *directmessage.Handler
	// Typing announces typing in a DM (community channels use the socket).
	Typing *typing.Handler
	// ClearReactions is #12 (moderator).
	ClearReactions *reaction.Clear

	// Internal (plan §3.7): service-to-service, X-Glitch-Internal-Key.
	InternalKey        string // read routes
	ContentDeletionKey string // #28
	RetentionKey       string // retention jobs
	BotKey             string // assistant bot messages (QA, AI-3)
	Bot                *botmessage.Handler
	LensKey            string // Lens channel files (AI-9)
	LensAssets         *lensasset.Handler
	ModerationKey      string // AI moderation findings (AI-1, GL-ADR-070)
	LastSeqs           *channelactivity.Handler
	UserReadStates     *channelactivity.ReadStates
	BatchGet           *batchget.Handler
	Range              *messagerange.Handler
	ContentDeletion    *contentdeletion.Handler
	Retention          *retention.Enqueue
}

// NewMux returns the HTTP handler for Messaging.
func NewMux(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", handleLive)
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if deps.Ready == nil || deps.Ready(ctx) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("not ready"))
			return
		}
		_, _ = w.Write([]byte("ready"))
	})

	authMW := RequireAccessToken(deps.Verifier)
	mux.Handle("POST /v1/channels/{cid}/messages", authMW(http.HandlerFunc(handleSendMessage(deps.Send))))
	mux.Handle("GET /v1/channels/{cid}/messages/{mid}", authMW(http.HandlerFunc(handleGetMessage(deps.Get))))
	mux.Handle("PATCH /v1/channels/{cid}/messages/{mid}", authMW(http.HandlerFunc(handleEditMessage(deps.Edit))))
	mux.Handle("DELETE /v1/channels/{cid}/messages/{mid}", authMW(http.HandlerFunc(handleDeleteMessage(deps.Delete))))
	mux.Handle("GET /v1/channels/{cid}/messages", authMW(http.HandlerFunc(handleListMessages(deps.List))))
	mux.Handle("PUT /v1/channels/{cid}/messages/{mid}/reactions/{key}/@me", authMW(http.HandlerFunc(handleReaction(deps.Reactions, true))))
	mux.Handle("DELETE /v1/channels/{cid}/messages/{mid}/reactions/{key}/@me", authMW(http.HandlerFunc(handleReaction(deps.Reactions, false))))
	mux.Handle("GET /v1/channels/{cid}/messages/{mid}/reactions/{key}", authMW(http.HandlerFunc(handleListReactors(deps.Reactors))))
	mux.Handle("DELETE /v1/channels/{cid}/messages/{mid}/reactions/{key}", authMW(http.HandlerFunc(handleClearReaction(deps.ClearReactions))))
	mux.Handle("PUT /v1/channels/{cid}/read", authMW(http.HandlerFunc(handleMarkRead(deps.MarkRead))))
	mux.Handle("POST /v1/read-states/query", authMW(http.HandlerFunc(handleQueryReadStates(deps.ReadStates))))
	mux.Handle("POST /v1/channels/{cid}/uploads", authMW(http.HandlerFunc(handleCreateUpload(deps.Uploads))))
	mux.Handle("POST /v1/uploads/{assetId}/complete", authMW(http.HandlerFunc(handleCompleteUpload(deps.Completes))))
	mux.Handle("GET /v1/attachments/{assetId}/url", authMW(http.HandlerFunc(handleAttachmentURL(deps.AssetURLs))))
	mux.Handle("GET /v1/sticker-packs", authMW(http.HandlerFunc(handleStickerPacks(deps.Stickers))))
	mux.Handle("GET /v1/sticker-packs/{packId}/stickers", authMW(http.HandlerFunc(handleStickerPackPage(deps.Stickers))))
	mux.Handle("GET /v1/stickers/search", authMW(http.HandlerFunc(handleStickerSearch(deps.Stickers))))
	mux.Handle("GET /v1/stickers/{stickerId}/file", authMW(http.HandlerFunc(handleStickerFile(deps.Stickers))))
	mux.Handle("GET /v1/me/sticker-favorites", authMW(http.HandlerFunc(handleStickerList(deps.Stickers, false))))
	mux.Handle("PUT /v1/me/sticker-favorites/{stickerId}", authMW(http.HandlerFunc(handleStickerFavorite(deps.Stickers, true))))
	mux.Handle("DELETE /v1/me/sticker-favorites/{stickerId}", authMW(http.HandlerFunc(handleStickerFavorite(deps.Stickers, false))))
	mux.Handle("GET /v1/me/sticker-recents", authMW(http.HandlerFunc(handleStickerList(deps.Stickers, true))))
	mux.Handle("POST /v1/dms", authMW(http.HandlerFunc(handleOpenDM(deps.DMs))))
	mux.Handle("GET /v1/dms", authMW(http.HandlerFunc(handleListDMs(deps.DMs))))
	mux.Handle("GET /v1/dms/unread", authMW(http.HandlerFunc(handleDMUnread(deps.DMs))))
	mux.Handle("GET /v1/dms/{did}", authMW(http.HandlerFunc(handleGetDM(deps.DMs))))
	mux.Handle("POST /v1/channels/{cid}/typing", authMW(http.HandlerFunc(handleTyping(deps.Typing))))
	mux.Handle("DELETE /v1/dms/{did}", authMW(http.HandlerFunc(handleHideDM(deps.DMs))))
	// M2: revisions, threads (replies share the send use case), pins.
	mux.Handle("GET /v1/channels/{cid}/messages/{mid}/revisions", authMW(http.HandlerFunc(handleListRevisions(deps.Revisions))))
	mux.Handle("POST /v1/channels/{cid}/messages/{mid}/thread", authMW(http.HandlerFunc(handleCreateThread(deps.Threads))))
	mux.Handle("GET /v1/channels/{cid}/threads", authMW(http.HandlerFunc(handleListThreads(deps.Threads))))
	mux.Handle("GET /v1/threads/{tid}/messages", authMW(http.HandlerFunc(handleThreadReplies(deps.Threads))))
	mux.Handle("POST /v1/threads/{tid}/messages", authMW(http.HandlerFunc(handleThreadReply(deps.Send))))
	mux.Handle("PATCH /v1/threads/{tid}", authMW(http.HandlerFunc(handleUpdateThread(deps.Threads))))
	mux.Handle("POST /v1/feed/channels", authMW(http.HandlerFunc(handleFeed(deps.Feed))))
	mux.Handle("PUT /v1/channels/{cid}/pins/{mid}", authMW(http.HandlerFunc(handlePin(deps.Pins, true))))
	mux.Handle("DELETE /v1/channels/{cid}/pins/{mid}", authMW(http.HandlerFunc(handlePin(deps.Pins, false))))
	mux.Handle("GET /v1/channels/{cid}/pins", authMW(http.HandlerFunc(handleListPins(deps.Pins))))
	mux.Handle("POST /v1/channels/{cid}/messages/{mid}/reports", authMW(http.HandlerFunc(handleCreateReport(deps.Reports))))
	mux.Handle("GET /v1/communities/{community_id}/reports", authMW(http.HandlerFunc(handleReportQueue(deps.Reports))))
	mux.Handle("POST /v1/reports/{id}/resolve", authMW(http.HandlerFunc(handleResolveReport(deps.Reports))))
	mux.Handle("POST /v1/channels/{cid}/messages/{mid}/appeal", authMW(http.HandlerFunc(handleAppeal(deps.Reports))))
	// One key per caller class: a leaked read key cannot delete content.
	readMW := RequireInternalKey(deps.InternalKey)
	deletionMW := RequireInternalKey(deps.ContentDeletionKey)
	retentionMW := RequireInternalKey(deps.RetentionKey)
	botMW := RequireInternalKey(deps.BotKey)
	lensMW := RequireInternalKey(deps.LensKey)
	moderationMW := RequireInternalKey(deps.ModerationKey)
	mux.Handle("POST /internal/v1/channels/{cid}/messages/{mid}/moderation", moderationMW(http.HandlerFunc(handleModerate(deps.Reports))))
	mux.Handle("POST /internal/v1/channels/last-seq", readMW(http.HandlerFunc(handleLastSeqs(deps.LastSeqs))))
	mux.Handle("POST /internal/v1/messages/batch-get", readMW(http.HandlerFunc(handleBatchGet(deps.BatchGet))))
	mux.Handle("POST /internal/v1/messages/range", readMW(http.HandlerFunc(handleRange(deps.Range))))
	mux.Handle("POST /internal/v1/users/{uid}/read-states", readMW(http.HandlerFunc(handleUserReadStates(deps.UserReadStates))))
	mux.Handle("POST /internal/v1/users/{uid}/content-deletion", deletionMW(http.HandlerFunc(handleContentDeletion(deps.ContentDeletion))))
	mux.Handle("POST /internal/v1/bot-messages", botMW(http.HandlerFunc(handlePostBotMessage(deps.Bot))))
	mux.Handle("DELETE /internal/v1/channels/{cid}/bot-messages/{mid}", botMW(http.HandlerFunc(handleRetractBotMessage(deps.Bot))))
	mux.Handle("POST /internal/v1/channels/{cid}/retention-jobs", retentionMW(http.HandlerFunc(handleEnqueueRetention(deps.Retention))))
	mux.Handle("POST /internal/v1/channels/{cid}/attachments", lensMW(http.HandlerFunc(handleLensAttachments(deps.LensAssets))))
	mux.Handle("POST /internal/v1/channels/{cid}/assets/{aid}/download-url", lensMW(http.HandlerFunc(handleLensDownloadURL(deps.LensAssets))))

	return mux
}

func handleLive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
