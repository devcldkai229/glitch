package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/avatar"
	"github.com/devcldkai229/glitch/services/identity/internal/application/canceldeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/checkblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/completeonboarding"
	"github.com/devcldkai229/glitch/services/identity/internal/application/confirmreset"
	"github.com/devcldkai229/glitch/services/identity/internal/application/createblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/forgotpassword"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getonboarding"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getpreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getuserstatus"
	"github.com/devcldkai229/glitch/services/identity/internal/application/handleavailability"
	"github.com/devcldkai229/glitch/services/identity/internal/application/interests"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listsessions"
	"github.com/devcldkai229/glitch/services/identity/internal/application/login"
	"github.com/devcldkai229/glitch/services/identity/internal/application/managesessions"
	"github.com/devcldkai229/glitch/services/identity/internal/application/oauthgoogle"
	"github.com/devcldkai229/glitch/services/identity/internal/application/provision"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/application/requestdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resendverification"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebatch"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebyoidc"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/unblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updatepreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updateprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/verifyemail"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/opsflag"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// Deps wires Identity HTTP handlers.
type Deps struct {
	// Ready probes the dependencies a request needs (the database); nil → 503.
	Ready    func(ctx context.Context) error
	Verifier auth.Verifier
	// Tokens rotates/revokes refresh tokens; JWKS publishes the signing keys.
	Tokens             ports.TokenSessions
	JWKS               func() []byte
	Issuer             string
	JWKSURI            string
	Google             *oauthgoogle.Handler
	InternalKey        string
	GetMe              *getme.Handler
	Sync               *syncprofile.Handler
	Provision          *provision.Handler
	GetProfile         *getprofile.Handler
	HandleAvailability *handleavailability.Handler
	Register           *register.Handler
	Verify             *verifyemail.Handler
	Resend             *resendverification.Handler
	Login              *login.Handler
	ForgotPassword     *forgotpassword.Handler
	ConfirmReset       *confirmreset.Handler
	UpdateProfile      *updateprofile.Handler
	GetPreferences     *getpreferences.Handler
	UpdatePreferences  *updatepreferences.Handler
	CreateBlock        *createblock.Handler
	ListBlocks         *listblocks.Handler
	Unblock            *unblock.Handler
	ListSessions       *listsessions.Handler
	ManageSessions     *managesessions.Handler
	RequestDeletion    *requestdeletion.Handler
	GetDeletion        *getdeletion.Handler
	CancelDeletion     *canceldeletion.Handler
	ResolveBatch       *resolvebatch.Handler
	CheckBlocks        *checkblocks.Handler
	ResolveByOIDC      *resolvebyoidc.Handler
	GetUserStatus      *getuserstatus.Handler
	ListTopics         *interests.ListTopicsHandler
	GetInterests       *interests.GetHandler
	PutInterests       *interests.PutHandler
	GetOnboarding      *getonboarding.Handler
	CompleteOnboarding *completeonboarding.Handler
	AvatarIntent       *avatar.IntentHandler
	AvatarComplete     *avatar.CompleteHandler
	AvatarDiceBear     *avatar.DiceBearHandler
	AvatarAccess       *avatar.AccessHandler
	// Friends (GL-ADR-031).
	Friends FriendDeps
	// Follows (GL-ADR-039).
	Follows FollowDeps
	// Staff realm and ops tokens (GL-ADR-068).
	Ops OpsDeps
}

// NewMux returns the HTTP handler for Identity.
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

	var flags *OpsFlags
	if deps.Ops.Center != nil {
		flags = deps.Ops.Center.Flags
	}
	mux.Handle("POST /auth/register", flags.gate(opsflag.Registration, authPost(deps.InternalKey, handleRegister(deps.Register))))
	mux.Handle("POST /auth/verify-email", authPost(deps.InternalKey, handleVerifyEmail(deps.Verify)))
	mux.Handle("POST /auth/resend-verification", authPost(deps.InternalKey, handleResendVerification(deps.Resend)))
	mux.Handle("POST /auth/login", authPost(deps.InternalKey, handleLogin(deps.Login)))
	mux.Handle("POST /auth/forgot-password", authPost(deps.InternalKey, handleForgotPassword(deps.ForgotPassword)))
	mux.Handle("POST /auth/confirm-password-reset", authPost(deps.InternalKey, handleConfirmPasswordReset(deps.ConfirmReset)))
	mux.Handle("POST /auth/token/refresh", authPost(deps.InternalKey, handleRefresh(deps.Tokens)))
	mux.Handle("POST /auth/logout", authPost(deps.InternalKey, handleLogout(deps.Tokens)))
	mux.HandleFunc("GET /.well-known/jwks.json", handleJWKS(deps.JWKS))
	mux.Handle("GET /auth/oauth/google/start", flags.gate(opsflag.GoogleSignIn, handleGoogleStart(deps.Google)))
	mux.HandleFunc("GET /auth/oauth/google/callback", handleGoogleCallback(deps.Google))
	mux.Handle("POST /auth/oauth/exchange", authPost(deps.InternalKey, handleOAuthExchange(deps.Google)))
	mux.HandleFunc("GET /.well-known/openid-configuration", handleOpenIDConfig(deps.Issuer, deps.JWKSURI))

	internalMW := RequireInternalKey(deps.InternalKey)
	registerOps(mux, deps.Ops)
	mux.Handle("POST /internal/users/provision", internalMW(http.HandlerFunc(handleProvision(deps.Provision))))
	mux.Handle("POST /internal/users/resolve-batch", internalMW(http.HandlerFunc(handleResolveBatch(deps.ResolveBatch))))
	mux.Handle("POST /internal/users/blocks/check", internalMW(http.HandlerFunc(handleCheckBlocks(deps.CheckBlocks))))
	mux.Handle("GET /internal/users/by-oidc", internalMW(http.HandlerFunc(handleResolveByOIDC(deps.ResolveByOIDC))))
	mux.Handle("POST /internal/users/dm-eligibility", internalMW(http.HandlerFunc(handleDMEligibility(deps.Friends))))
	mux.Handle("POST /internal/users/follows/check", internalMW(http.HandlerFunc(handleFollowsCheck(deps.Follows))))
	mux.Handle("GET /internal/users/{id}/following", internalMW(http.HandlerFunc(handleFollowingPage(deps.Follows))))
	mux.Handle("GET /internal/users/{id}/friends", internalMW(http.HandlerFunc(handleInternalFriendIDs(deps.Friends))))
	mux.Handle("GET /internal/users/{id}/status", internalMW(http.HandlerFunc(handleGetUserStatus(deps.GetUserStatus))))

	authMW := RequireAccessToken(deps.Verifier)
	mux.Handle("GET /me", authMW(http.HandlerFunc(handleGetMe(deps.GetMe))))
	mux.Handle("POST /me/sync", authMW(http.HandlerFunc(handleSyncMe(deps.Sync))))
	mux.Handle("PATCH /me", authMW(http.HandlerFunc(handlePatchMe(deps.UpdateProfile))))
	mux.Handle("GET /me/preferences", authMW(http.HandlerFunc(handleGetPreferences(deps.GetPreferences))))
	mux.Handle("PATCH /me/preferences", authMW(http.HandlerFunc(handlePatchPreferences(deps.UpdatePreferences))))
	mux.Handle("GET /me/blocks", authMW(http.HandlerFunc(handleListBlocks(deps.ListBlocks))))
	mux.Handle("POST /me/blocks", authMW(http.HandlerFunc(handlePostBlock(deps.CreateBlock))))
	mux.Handle("DELETE /me/blocks/{userId}", authMW(http.HandlerFunc(handleDeleteBlock(deps.Unblock))))
	mux.Handle("GET /me/friends", authMW(http.HandlerFunc(handleListFriends(deps.Friends))))
	mux.Handle("POST /me/friends", authMW(http.HandlerFunc(handleRequestFriend(deps.Friends))))
	mux.Handle("GET /me/friends/summary", authMW(http.HandlerFunc(handleFriendSummary(deps.Friends))))
	mux.Handle("GET /me/friends/{userId}", authMW(http.HandlerFunc(handleFriendRelation(deps.Friends))))
	mux.Handle("POST /me/friends/{userId}/accept", authMW(http.HandlerFunc(handleAcceptFriend(deps.Friends))))
	mux.Handle("DELETE /me/friends/{userId}", authMW(http.HandlerFunc(handleRemoveFriend(deps.Friends))))
	mux.Handle("GET /me/follows", authMW(http.HandlerFunc(handleListFollows(deps.Follows))))
	mux.Handle("POST /me/follows", authMW(http.HandlerFunc(handleFollow(deps.Follows))))
	mux.Handle("GET /me/follow-stats", authMW(http.HandlerFunc(handleFollowRelation(deps.Follows, true))))
	mux.Handle("GET /me/follows/{userId}", authMW(http.HandlerFunc(handleFollowRelation(deps.Follows, false))))
	mux.Handle("DELETE /me/follows/{userId}", authMW(http.HandlerFunc(handleRemoveFollow(deps.Follows, true))))
	mux.Handle("POST /me/followers/{userId}/accept", authMW(http.HandlerFunc(handleAcceptFollow(deps.Follows))))
	mux.Handle("DELETE /me/followers/{userId}", authMW(http.HandlerFunc(handleRemoveFollow(deps.Follows, false))))
	mux.Handle("GET /me/sessions", authMW(http.HandlerFunc(handleListSessions(deps.ListSessions, deps.ManageSessions))))
	mux.Handle("POST /me/sessions", authMW(http.HandlerFunc(handleRegisterSession(deps.ManageSessions))))
	mux.Handle("POST /me/sessions/touch", authMW(http.HandlerFunc(handleTouchSession(deps.ManageSessions))))
	mux.Handle("POST /me/sessions/revoke-others", authMW(http.HandlerFunc(handleRevokeOtherSessions(deps.ManageSessions))))
	mux.Handle("DELETE /me/sessions/current", authMW(http.HandlerFunc(handleSignOutSession(deps.ManageSessions))))
	mux.Handle("DELETE /me/sessions/{id}", authMW(http.HandlerFunc(handleRevokeSession(deps.ManageSessions))))
	mux.Handle("POST /me/deletion-requests", authMW(http.HandlerFunc(handlePostDeletionRequest(deps.RequestDeletion))))
	mux.Handle("GET /me/deletion-request", authMW(http.HandlerFunc(handleGetDeletionRequest(deps.GetDeletion))))
	mux.Handle("DELETE /me/deletion-request", authMW(http.HandlerFunc(handleCancelDeletionRequest(deps.CancelDeletion))))
	mux.Handle("GET /users/handle-availability", authMW(http.HandlerFunc(handleHandleAvailability(deps.HandleAvailability))))
	mux.Handle("GET /users/by-handle/{handle}", authMW(http.HandlerFunc(handleGetByHandle(deps.GetProfile))))
	mux.Handle("GET /users/{id}", authMW(http.HandlerFunc(handleGetByID(deps.GetProfile))))
	mux.Handle("GET /avatars/{id}", authMW(http.HandlerFunc(handleUserAvatar(deps.GetProfile, deps.AvatarAccess))))
	mux.Handle("GET /onboarding/topics", authMW(http.HandlerFunc(handleListTopics(deps.ListTopics))))
	mux.Handle("GET /me/interests", authMW(http.HandlerFunc(handleGetInterests(deps.GetInterests))))
	mux.Handle("PUT /me/interests", authMW(http.HandlerFunc(handlePutInterests(deps.PutInterests))))
	mux.Handle("GET /me/onboarding", authMW(http.HandlerFunc(handleGetOnboarding(deps.GetOnboarding))))
	mux.Handle("POST /me/onboarding/complete", authMW(http.HandlerFunc(handleCompleteOnboarding(deps.CompleteOnboarding))))
	mux.Handle("POST /me/avatar/upload-intent", authMW(http.HandlerFunc(handleAvatarUploadIntent(deps.AvatarIntent))))
	mux.Handle("POST /me/avatar/complete", authMW(http.HandlerFunc(handleAvatarComplete(deps.AvatarComplete))))
	mux.Handle("PUT /me/avatar/dicebear", authMW(http.HandlerFunc(handleAvatarDiceBear(deps.AvatarDiceBear))))
	mux.Handle("GET /me/avatar/access", authMW(http.HandlerFunc(handleAvatarAccess(deps.AvatarAccess))))
	return mux
}

func handleLive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
