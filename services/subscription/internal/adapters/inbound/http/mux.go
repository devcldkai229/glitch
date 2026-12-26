package httpapi

import (
	"net/http"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/billing"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/entitlements"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/manage"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/payments"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/paymentsim"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/quota"
	"github.com/devcldkai229/glitch/services/subscription/internal/auth"
)

// Deps wires Subscription HTTP handlers.
type Deps struct {
	Verifier     auth.Verifier
	Billing      *billing.Handler
	Manage       *manage.Handler
	Payments     *paymentsim.Handler
	Pay          *payments.Handler
	Entitlements *entitlements.Resolver
	Quota        *quota.Handler

	// EntitlementsKey gates #13; QuotaKey gates #14–#16; PaymentEventsKey
	// gates the Payment Service's callback (one key per caller class).
	EntitlementsKey  string
	QuotaKey         string
	PaymentEventsKey string
}

// NewMux returns the HTTP handler for Subscription (subscription-api-plan §3).
func NewMux(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", handleLive)

	// #1 is public (catalogue). Traefik routes it without ForwardAuth.
	mux.HandleFunc("GET /v1/plans", handlePlans(d.Billing))

	authMW := RequireAccessToken(d.Verifier)
	mux.Handle("GET /v1/me/billing", authMW(http.HandlerFunc(handleMyBilling(d.Billing))))
	mux.Handle("GET /v1/communities/{id}/billing", authMW(http.HandlerFunc(handleCommunityBilling(d.Billing))))
	mux.Handle("POST /v1/subscriptions", authMW(http.HandlerFunc(handleSubscribe(d.Manage))))
	mux.Handle("POST /v1/subscriptions/{id}/change-plan", authMW(http.HandlerFunc(handleChangePlan(d.Manage))))
	mux.Handle("POST /v1/subscriptions/{id}/cancel", authMW(http.HandlerFunc(handleCancel(d.Manage))))
	mux.Handle("POST /v1/subscriptions/{id}/resume", authMW(http.HandlerFunc(handleResume(d.Manage))))
	mux.Handle("GET /v1/subscriptions/{id}/transitions", authMW(http.HandlerFunc(handleTransitions(d.Billing))))
	mux.Handle("GET /v1/invoices", authMW(http.HandlerFunc(handleInvoices(d.Billing))))
	mux.Handle("GET /v1/invoices/{id}", authMW(http.HandlerFunc(handleInvoice(d.Billing))))
	mux.Handle("GET /v1/usage", authMW(http.HandlerFunc(handleUsage(d.Billing))))
	// Payments (GL-ADR-028).
	mux.Handle("GET /v1/payment-methods", authMW(http.HandlerFunc(handleListCards(d.Pay))))
	mux.Handle("POST /v1/payment-methods", authMW(http.HandlerFunc(handleAddCard(d.Pay))))
	mux.Handle("DELETE /v1/payment-methods/{id}", authMW(http.HandlerFunc(handleRemoveCard(d.Pay))))
	mux.Handle("POST /v1/payment-methods/{id}/default", authMW(http.HandlerFunc(handleDefaultCard(d.Pay))))
	mux.Handle("POST /v1/invoices/{id}/checkout", authMW(http.HandlerFunc(handleCheckout(d.Pay))))
	mux.Handle("GET /v1/payments/{id}", authMW(http.HandlerFunc(handleGetPayment(d.Pay))))
	if d.Payments != nil && d.Payments.Enabled {
		// #12 exists only when SUBSCRIPTION_SIMULATOR=enabled; otherwise the route is absent (404).
		mux.Handle("POST /v1/dev/payment-simulator/invoices/{id}", authMW(http.HandlerFunc(handlePaymentSim(d.Payments))))
	}

	entMW := RequireInternalKey(d.EntitlementsKey)
	quotaMW := RequireInternalKey(d.QuotaKey)
	mux.Handle("POST /internal/v1/entitlements/resolve", entMW(http.HandlerFunc(handleResolve(d.Entitlements))))
	mux.Handle("POST /internal/v1/quota/reserve", quotaMW(http.HandlerFunc(handleReserve(d.Quota))))
	mux.Handle("POST /internal/v1/quota/{key}/commit", quotaMW(http.HandlerFunc(handleCommit(d.Quota))))
	mux.Handle("POST /internal/v1/quota/{key}/release", quotaMW(http.HandlerFunc(handleRelease(d.Quota))))
	// Payment Service callback (GL-ADR-059): its webhook replaces ours.
	mux.Handle("POST /internal/v1/payment-events", RequireInternalKey(d.PaymentEventsKey)(http.HandlerFunc(handlePaymentEvent(d.Pay))))
	return mux
}

func handleLive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
