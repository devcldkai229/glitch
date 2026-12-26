package httpapi

import (
	"context"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovery"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/acceptownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/archivecategory"
	"github.com/devcldkai229/glitch/services/community/internal/application/archivechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/archivecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/banhistory"
	"github.com/devcldkai229/glitch/services/community/internal/application/banmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/cancelownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcategory"
	"github.com/devcldkai229/glitch/services/community/internal/application/createchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/createinvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/createownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/createrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/deletechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/deletecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/deleteoverride"
	"github.com/devcldkai229/glitch/services/community/internal/application/deleterole"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovercommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/getchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/getcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/getmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/getpendingownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/grantrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalmemberships"
	"github.com/devcldkai229/glitch/services/community/internal/application/joincommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/kickmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/leavecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/listauditlog"
	"github.com/devcldkai229/glitch/services/community/internal/application/listbans"
	"github.com/devcldkai229/glitch/services/community/internal/application/listchannels"
	"github.com/devcldkai229/glitch/services/community/internal/application/listinvites"
	"github.com/devcldkai229/glitch/services/community/internal/application/listjoinrequests"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmembers"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmycommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/listoverrides"
	"github.com/devcldkai229/glitch/services/community/internal/application/listredemptions"
	"github.com/devcldkai229/glitch/services/community/internal/application/listrolemembers"
	"github.com/devcldkai229/glitch/services/community/internal/application/listroles"
	"github.com/devcldkai229/glitch/services/community/internal/application/movechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/mypermissions"
	"github.com/devcldkai229/glitch/services/community/internal/application/ownedcommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchcategory"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchownnickname"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewinvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/putoverride"
	"github.com/devcldkai229/glitch/services/community/internal/application/redeeminvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/reorderroles"
	"github.com/devcldkai229/glitch/services/community/internal/application/resolvejoinrequest"
	"github.com/devcldkai229/glitch/services/community/internal/application/restorechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/restorecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/revokeinvite"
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
	// Ready probes the dependencies a request needs (the database); nil → 503.
	Ready func(ctx context.Context) error
	// Discovery is Home & Discover (GL-ADR-033); Assets streams community images.
	Discovery              *discovery.Query
	Assets                 AssetReader
	Verifier               auth.Verifier
	InternalKey            string
	InternalAuthz          *internalauthz.Handler
	InternalAuthzBatch     *internalauthz.BatchHandler
	InternalAuthzUsers     *internalauthz.UsersHandler
	InternalAuthzCommunity *internalauthz.CommunityHandler
	// Publishing reads (GL-ADR-038).
	InternalReadable            *internalauthz.ReadableHandler
	PublicCommunities           PublicCommunityReader
	TrendingGlints              TrendingGlintReader
	InternalRoleMembers         *internalauthz.RoleMembersHandler
	InternalChannel             *internalchannel.Handler
	InternalMemberships         *internalmemberships.Handler
	InternalOwnedCommunities    *ownedcommunities.Handler
	Create                      *createcommunity.Handler
	SlugAvailability            *slugavailability.Handler
	Discover                    *discovercommunities.Handler
	Get                         *getcommunity.Handler
	Preview                     *previewcommunity.Handler
	Patch                       *updatecommunity.Handler
	Archive                     *archivecommunity.Handler
	Restore                     *restorecommunity.Handler
	Delete                      *deletecommunity.Handler
	Join                        *joincommunity.Handler
	Leave                       *leavecommunity.Handler
	ListMembers                 *listmembers.Handler
	GetMember                   *getmember.Handler
	PatchOwnNickname            *patchownnickname.Handler
	PatchMember                 *patchmember.Handler
	ListJoinRequests            *listjoinrequests.Handler
	ResolveJoin                 *resolvejoinrequest.Handler
	KickMember                  *kickmember.Handler
	BanMember                   *banmember.Handler
	UnbanMember                 *unbanmember.Handler
	ListBans                    *listbans.Handler
	BanHistory                  *banhistory.Handler
	ListRoles                   *listroles.Handler
	CreateRole                  *createrole.Handler
	PatchRole                   *patchrole.Handler
	DeleteRole                  *deleterole.Handler
	ReorderRoles                *reorderroles.Handler
	GrantRole                   *grantrole.Handler
	RevokeRole                  *revokerole.Handler
	ListRoleMembers             *listrolemembers.Handler
	MyPermissions               *mypermissions.Handler
	MyCommunities               *listmycommunities.Handler
	UploadURL                   *uploadurl.Handler
	ListChannels                *listchannels.Handler
	CreateCategory              *createcategory.Handler
	PatchCategory               *patchcategory.Handler
	ArchiveCategory             *archivecategory.Handler
	CreateChannel               *createchannel.Handler
	GetChannel                  *getchannel.Handler
	PatchChannel                *patchchannel.Handler
	MoveChannel                 *movechannel.Handler
	ArchiveChannel              *archivechannel.Handler
	RestoreChannel              *restorechannel.Handler
	DeleteChannel               *deletechannel.Handler
	ListOverrides               *listoverrides.Handler
	PutOverride                 *putoverride.Handler
	DeleteOverride              *deleteoverride.Handler
	CreateInvite                *createinvite.Handler
	ListInvites                 *listinvites.Handler
	RevokeInvite                *revokeinvite.Handler
	PreviewInvite               *previewinvite.Handler
	RedeemInvite                *redeeminvite.Handler
	ListRedemptions             *listredemptions.Handler
	CreateOwnershipTransfer     *createownershiptransfer.Handler
	AcceptOwnershipTransfer     *acceptownershiptransfer.Handler
	CancelOwnershipTransfer     *cancelownershiptransfer.Handler
	GetPendingOwnershipTransfer *getpendingownershiptransfer.Handler
	ListAuditLog                *listauditlog.Handler
}

// NewMux returns the HTTP handler for Community.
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

	internalMW := RequireInternalKey(deps.InternalKey)
	mux.Handle("POST /internal/v1/authz/check", internalMW(http.HandlerFunc(handleInternalAuthzCheck(deps.InternalAuthz))))
	mux.Handle("POST /internal/v1/authz/check-batch", internalMW(http.HandlerFunc(handleInternalAuthzCheckBatch(deps.InternalAuthzBatch))))
	mux.Handle("GET /internal/v1/channels/{id}", internalMW(http.HandlerFunc(handleInternalGetChannel(deps.InternalChannel))))
	mux.Handle("GET /internal/v1/users/{id}/memberships", internalMW(http.HandlerFunc(handleInternalMemberships(deps.InternalMemberships))))
	mux.Handle("GET /internal/v1/users/{id}/owned-communities", internalMW(http.HandlerFunc(handleInternalOwnedCommunities(deps.InternalOwnedCommunities))))
	mux.Handle("POST /internal/v1/authz/check-users", internalMW(http.HandlerFunc(handleInternalAuthzCheckUsers(deps.InternalAuthzUsers))))
	mux.Handle("POST /internal/v1/channels/readable", internalMW(http.HandlerFunc(handleInternalReadable(deps.InternalReadable))))
	mux.Handle("POST /internal/v1/communities/public", internalMW(http.HandlerFunc(handleInternalPublicCommunities(deps.PublicCommunities))))
	mux.Handle("GET /internal/v1/discovery/trending-glints", internalMW(http.HandlerFunc(handleInternalTrendingGlints(deps.TrendingGlints))))
	mux.Handle("POST /internal/v1/authz/community-check", internalMW(http.HandlerFunc(handleInternalAuthzCommunityCheck(deps.InternalAuthzCommunity))))
	mux.Handle("GET /internal/v1/communities/{cid}/roles/{rid}/members", internalMW(http.HandlerFunc(handleInternalRoleMembers(deps.InternalRoleMembers))))

	authMW := RequireAccessToken(deps.Verifier)
	optAuthMW := OptionalAccessToken(deps.Verifier)
	// Static / more-specific paths before {idOrSlug}.
	mux.Handle("POST /v1/communities", authMW(http.HandlerFunc(handleCreateCommunity(deps.Create))))
	mux.Handle("GET /v1/communities/slug-availability", authMW(http.HandlerFunc(handleSlugAvailability(deps.SlugAvailability))))
	// Guest public reads (#7 discover, #8 preview) — optional Bearer like invite preview.
	mux.Handle("GET /v1/communities/discover", optAuthMW(http.HandlerFunc(handleDiscover(deps.Discover))))
	mux.Handle("GET /v1/communities/{idOrSlug}/preview", optAuthMW(http.HandlerFunc(handlePreviewCommunity(deps.Preview))))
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
	mux.Handle("GET /v1/communities/{id}/channels", authMW(http.HandlerFunc(handleListChannels(deps.ListChannels))))
	mux.Handle("POST /v1/communities/{id}/channels", authMW(http.HandlerFunc(handleCreateChannel(deps.CreateChannel))))
	mux.Handle("POST /v1/communities/{id}/invites", authMW(http.HandlerFunc(handleCreateInvite(deps.CreateInvite))))
	mux.Handle("GET /v1/communities/{id}/invites", authMW(http.HandlerFunc(handleListInvites(deps.ListInvites))))
	mux.Handle("GET /v1/communities/{id}/invites/{inviteId}/redemptions", authMW(http.HandlerFunc(handleListRedemptions(deps.ListRedemptions))))
	mux.Handle("DELETE /v1/communities/{id}/invites/{inviteId}", authMW(http.HandlerFunc(handleRevokeInvite(deps.RevokeInvite))))
	mux.Handle("GET /v1/invites/{code}", invitePreviewRateLimit(http.HandlerFunc(handlePreviewInvite(deps.PreviewInvite))))
	mux.Handle("POST /v1/invites/{code}/redeem", authMW(http.HandlerFunc(handleRedeemInvite(deps.RedeemInvite))))
	mux.Handle("POST /v1/communities/{id}/ownership-transfers", authMW(http.HandlerFunc(handleCreateOwnershipTransfer(deps.CreateOwnershipTransfer))))
	mux.Handle("GET /v1/communities/{id}/ownership-transfers/pending", authMW(http.HandlerFunc(handleGetPendingOwnershipTransfer(deps.GetPendingOwnershipTransfer))))
	mux.Handle("POST /v1/ownership-transfers/{id}/accept", authMW(http.HandlerFunc(handleAcceptOwnershipTransfer(deps.AcceptOwnershipTransfer))))
	mux.Handle("POST /v1/ownership-transfers/{id}/cancel", authMW(http.HandlerFunc(handleCancelOwnershipTransfer(deps.CancelOwnershipTransfer))))
	mux.Handle("GET /v1/communities/{id}/audit-log", authMW(http.HandlerFunc(handleListAuditLog(deps.ListAuditLog))))
	mux.Handle("POST /v1/communities/{id}/categories", authMW(http.HandlerFunc(handleCreateCategory(deps.CreateCategory))))
	mux.Handle("PATCH /v1/communities/{id}/categories/{catId}", authMW(http.HandlerFunc(handlePatchCategory(deps.PatchCategory))))
	mux.Handle("DELETE /v1/communities/{id}/categories/{catId}", authMW(http.HandlerFunc(handleArchiveCategory(deps.ArchiveCategory))))
	mux.Handle("POST /v1/channels/{channelId}/archive", authMW(http.HandlerFunc(handleArchiveChannel(deps.ArchiveChannel))))
	mux.Handle("POST /v1/channels/{channelId}/restore", authMW(http.HandlerFunc(handleRestoreChannel(deps.RestoreChannel))))
	mux.Handle("POST /v1/channels/{channelId}/move", authMW(http.HandlerFunc(handleMoveChannel(deps.MoveChannel))))
	mux.Handle("GET /v1/channels/{channelId}/permission-overrides", authMW(http.HandlerFunc(handleListOverrides(deps.ListOverrides))))
	mux.Handle("PUT /v1/channels/{channelId}/permission-overrides/{principalType}/{principalId}", authMW(http.HandlerFunc(handlePutOverride(deps.PutOverride))))
	mux.Handle("DELETE /v1/channels/{channelId}/permission-overrides/{principalType}/{principalId}", authMW(http.HandlerFunc(handleDeleteOverride(deps.DeleteOverride))))
	mux.Handle("GET /v1/channels/{channelId}", authMW(http.HandlerFunc(handleGetChannel(deps.GetChannel))))
	mux.Handle("PATCH /v1/channels/{channelId}", authMW(http.HandlerFunc(handlePatchChannel(deps.PatchChannel))))
	mux.Handle("DELETE /v1/channels/{channelId}", authMW(http.HandlerFunc(handleDeleteChannel(deps.DeleteChannel))))
	mux.Handle("DELETE /v1/communities/{id}", authMW(http.HandlerFunc(handleDeleteCommunity(deps.Delete))))
	mux.Handle("GET /v1/communities/{idOrSlug}", authMW(http.HandlerFunc(handleGetCommunity(deps.Get))))
	mux.Handle("PATCH /v1/communities/{id}", authMW(http.HandlerFunc(handlePatchCommunity(deps.Patch))))
	mux.Handle("POST /v1/communities/{id}/assets/upload-url", authMW(http.HandlerFunc(handleUploadURL(deps.UploadURL))))
	mux.Handle("GET /v1/me/communities", authMW(http.HandlerFunc(handleMyCommunities(deps.MyCommunities))))
	registerDiscovery(mux, deps, authMW, optAuthMW, internalMW)
	return mux
}

func handleLive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
