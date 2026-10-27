package httpapi

import (
	"net/http"

	"github.com/devcldkai229/glitch/services/community/internal/application/archivecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/banhistory"
	"github.com/devcldkai229/glitch/services/community/internal/application/banmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/createrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/deletecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/deleterole"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovercommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/getcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/getmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/grantrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/joincommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/kickmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/leavecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/listbans"
	"github.com/devcldkai229/glitch/services/community/internal/application/listjoinrequests"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmembers"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmycommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/listrolemembers"
	"github.com/devcldkai229/glitch/services/community/internal/application/listroles"
	"github.com/devcldkai229/glitch/services/community/internal/application/mypermissions"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchownnickname"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/reorderroles"
	"github.com/devcldkai229/glitch/services/community/internal/application/resolvejoinrequest"
	"github.com/devcldkai229/glitch/services/community/internal/application/restorecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/revokerole"
	"github.com/devcldkai229/glitch/services/community/internal/application/slugavailability"
	"github.com/devcldkai229/glitch/services/community/internal/application/unbanmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/updatecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/uploadurl"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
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
	Join             *joincommunity.Handler
	Leave            *leavecommunity.Handler
	ListMembers      *listmembers.Handler
	GetMember        *getmember.Handler
	PatchOwnNickname *patchownnickname.Handler
	PatchMember      *patchmember.Handler
	ListJoinRequests *listjoinrequests.Handler
	ResolveJoin      *resolvejoinrequest.Handler
	KickMember       *kickmember.Handler
	BanMember        *banmember.Handler
	UnbanMember      *unbanmember.Handler
	ListBans         *listbans.Handler
	BanHistory       *banhistory.Handler
	ListRoles        *listroles.Handler
	CreateRole       *createrole.Handler
	PatchRole        *patchrole.Handler
	DeleteRole       *deleterole.Handler
	ReorderRoles     *reorderroles.Handler
	GrantRole        *grantrole.Handler
	RevokeRole       *revokerole.Handler
	ListRoleMembers  *listrolemembers.Handler
	MyPermissions    *mypermissions.Handler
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
	mux.Handle("POST /v1/communities/{id}/join", authMW(http.HandlerFunc(handleJoinCommunity(deps.Join))))
	mux.Handle("POST /v1/communities/{id}/leave", authMW(http.HandlerFunc(handleLeaveCommunity(deps.Leave))))
	mux.Handle("GET /v1/communities/{id}/members", authMW(http.HandlerFunc(handleListMembers(deps.ListMembers))))
	mux.Handle("PATCH /v1/communities/{id}/members/@me", authMW(http.HandlerFunc(handlePatchOwnNickname(deps.PatchOwnNickname))))
	mux.Handle("PUT /v1/communities/{id}/members/{userId}/roles/{roleId}", authMW(http.HandlerFunc(handleGrantRole(deps.GrantRole))))
	mux.Handle("DELETE /v1/communities/{id}/members/{userId}/roles/{roleId}", authMW(http.HandlerFunc(handleRevokeRole(deps.RevokeRole))))
	mux.Handle("PATCH /v1/communities/{id}/members/{userId}", authMW(http.HandlerFunc(handlePatchMember(deps.PatchMember))))
	mux.Handle("POST /v1/communities/{id}/members/{userId}/kick", authMW(http.HandlerFunc(handleKickMember(deps.KickMember))))
	mux.Handle("GET /v1/communities/{id}/members/{userId}/ban-history", authMW(http.HandlerFunc(handleBanHistory(deps.BanHistory))))
	mux.Handle("GET /v1/communities/{id}/members/{userId}", authMW(http.HandlerFunc(handleGetMember(deps.GetMember))))
	mux.Handle("PUT /v1/communities/{id}/bans/{userId}", authMW(http.HandlerFunc(handleBanMember(deps.BanMember))))
	mux.Handle("DELETE /v1/communities/{id}/bans/{userId}", authMW(http.HandlerFunc(handleUnbanMember(deps.UnbanMember))))
	mux.Handle("GET /v1/communities/{id}/bans", authMW(http.HandlerFunc(handleListBans(deps.ListBans))))
	mux.Handle("GET /v1/communities/{id}/roles", authMW(http.HandlerFunc(handleListRoles(deps.ListRoles))))
	mux.Handle("POST /v1/communities/{id}/roles", authMW(http.HandlerFunc(handleCreateRole(deps.CreateRole))))
	mux.Handle("PATCH /v1/communities/{id}/roles/order", authMW(http.HandlerFunc(handleReorderRoles(deps.ReorderRoles))))
	mux.Handle("GET /v1/communities/{id}/roles/{roleId}/members", authMW(http.HandlerFunc(handleListRoleMembers(deps.ListRoleMembers))))
	mux.Handle("PATCH /v1/communities/{id}/roles/{roleId}", authMW(http.HandlerFunc(handlePatchRole(deps.PatchRole))))
	mux.Handle("DELETE /v1/communities/{id}/roles/{roleId}", authMW(http.HandlerFunc(handleDeleteRole(deps.DeleteRole))))
	mux.Handle("GET /v1/communities/{id}/join-requests", authMW(http.HandlerFunc(handleListJoinRequests(deps.ListJoinRequests))))
	mux.Handle("POST /v1/communities/{id}/join-requests/{userId}/approve", authMW(http.HandlerFunc(handleResolveJoinRequest(deps.ResolveJoin, ports.ResolveJoinApprove))))
	mux.Handle("POST /v1/communities/{id}/join-requests/{userId}/reject", authMW(http.HandlerFunc(handleResolveJoinRequest(deps.ResolveJoin, ports.ResolveJoinReject))))
	mux.Handle("GET /v1/communities/{id}/me/permissions", authMW(http.HandlerFunc(handleMyPermissions(deps.MyPermissions))))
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
