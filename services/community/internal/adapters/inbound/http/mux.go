package httpapi

import (
	"net/http"

	"github.com/devcldkai229/glitch/services/community/internal/application/archivecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/deletecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovercommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/getcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmycommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/restorecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/slugavailability"
	"github.com/devcldkai229/glitch/services/community/internal/application/updatecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/uploadurl"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
)

// Deps wires Community HTTP handlers.
type Deps struct {
	Verifier         auth.Verifier
	Create           *createcommunity.Handler
	SlugAvailability *slugavailability.Handler
	Discover         *discovercommunities.Handler
	Get              *getcommunity.Handler
	Preview          *previewcommunity.Handler
	Patch            *updatecommunity.Handler
	Archive          *archivecommunity.Handler
	Restore          *restorecommunity.Handler
	Delete           *deletecommunity.Handler
	MyCommunities    *listmycommunities.Handler
	UploadURL        *uploadurl.Handler
}

// NewMux returns the HTTP handler for Community.
func NewMux(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", handleLive)

	authMW := RequireAccessToken(deps.Verifier)
	// Static / more-specific paths before {idOrSlug}.
	mux.Handle("POST /v1/communities", authMW(http.HandlerFunc(handleCreateCommunity(deps.Create))))
	mux.Handle("GET /v1/communities/slug-availability", authMW(http.HandlerFunc(handleSlugAvailability(deps.SlugAvailability))))
	mux.Handle("GET /v1/communities/discover", authMW(http.HandlerFunc(handleDiscover(deps.Discover))))
	mux.Handle("GET /v1/communities/{idOrSlug}/preview", authMW(http.HandlerFunc(handlePreviewCommunity(deps.Preview))))
	mux.Handle("POST /v1/communities/{id}/archive", authMW(http.HandlerFunc(handleArchiveCommunity(deps.Archive))))
	mux.Handle("POST /v1/communities/{id}/restore", authMW(http.HandlerFunc(handleRestoreCommunity(deps.Restore))))
	mux.Handle("DELETE /v1/communities/{id}", authMW(http.HandlerFunc(handleDeleteCommunity(deps.Delete))))
	mux.Handle("GET /v1/communities/{idOrSlug}", authMW(http.HandlerFunc(handleGetCommunity(deps.Get))))
	mux.Handle("PATCH /v1/communities/{id}", authMW(http.HandlerFunc(handlePatchCommunity(deps.Patch))))
	mux.Handle("POST /v1/communities/{id}/assets/upload-url", authMW(http.HandlerFunc(handleUploadURL(deps.UploadURL))))
	mux.Handle("GET /v1/me/communities", authMW(http.HandlerFunc(handleMyCommunities(deps.MyCommunities))))
	return mux
}

func handleLive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
