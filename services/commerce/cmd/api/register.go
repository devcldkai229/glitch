package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	httpapi "github.com/devcldkai229/glitch/services/commerce/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/internalapi"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/redisboard"
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/catalog"
	"github.com/devcldkai229/glitch/services/commerce/internal/config"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
	"github.com/devcldkai229/glitch/services/commerce/internal/relay"
	"github.com/devcldkai229/glitch/services/commerce/internal/sagas"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// register wires the Flares routes (GL-ADR-042) and starts the catalog sync
// that pins Cosmetics gift effects.
func register(ctx context.Context, cfg config.Config, pool *pgxpool.Pool) func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
	cat, err := catalog.Load()
	if err != nil {
		log.Fatal(err)
	}
	store := &postgres.Store{Pool: pool}
	cosmetics := internalapi.NewCosmetics(cfg.CosmeticsBaseURL, cfg.CosmeticsInternalKey)
	svc := &app.Service{
		Store:          store,
		Users:          internalapi.NewIdentity(cfg.IdentityBaseURL, cfg.IdentityInternalKey),
		Broadcasts:     internalapi.NewBroadcast(cfg.BroadcastBaseURL, cfg.BroadcastInternalKey),
		Effects:        cosmetics,
		TopupReturnURL: cfg.TopupReturnURL,
	}
	// Sagas (GL-ADR-054), state in commerce.saga_instances: Coin top-ups
	// through the Payment Service (GL-ADR-053) and packs bought with Coins
	// from Cosmetics (GL-ADR-057).
	if cfg.PaymentBaseURL != "" && cfg.PaymentInternalKey != "" {
		svc.Payments = internalapi.NewPayment(cfg.PaymentBaseURL, cfg.PaymentInternalKey)
	} else {
		obs.Logf(ctx, "commerce: PAYMENT_INTERNAL_URL / PAYMENT_INTERNAL_API_KEY not set; Coin top-ups are off")
	}
	if cfg.CosmeticsBaseURL != "" && cfg.CosmeticsInternalKey != "" {
		svc.Packs = cosmetics
	}
	svc.Sagas = sagas.New(pool, svc, "api")
	// One minute: a designer's newly published gift is sendable soon after.
	go svc.RunCatalogSync(ctx, cat, time.Minute)
	flares := httpapi.RegisterFlares(svc)
	// Live goals, top supporters, leaderboards (GL-ADR-046).
	eng := &app.Engagement{Service: svc, Store: store}
	// Leaderboard read model (GL-ADR-047). Without Redis the rankings come
	// from Postgres directly (no caller rank, no rank changes).
	if cfg.RedisURL != "" {
		opt, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			log.Fatalf("commerce: REDIS_URL: %v", err)
		}
		opt.DialTimeout, opt.ReadTimeout, opt.WriteTimeout = 2*time.Second, time.Second, time.Second
		eng.Boards = redisboard.Board{R: redis.NewClient(opt)}
	} else {
		obs.Logf(ctx, "commerce: REDIS_URL not set; leaderboards read Postgres directly")
	}
	engagement := httpapi.RegisterEngagement(eng)
	return func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
		flares(mux, authMW, internalMW)
		engagement(mux, authMW, internalMW)
		// Payment Service events for our top-up orders (GL-ADR-053): a
		// structured CloudEvent; the saga is idempotent, so a repeat is a 204.
		mux.Handle("POST /internal/v1/payment-events", internalMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var ev struct {
				Data struct {
					Owner       string    `json:"owner"`
					OwnerRef    string    `json:"owner_ref"`
					IntentID    uuid.UUID `json:"intent_id"`
					State       string    `json:"state"`
					FailureCode string    `json:"failure_code"`
					CardBrand   string    `json:"card_brand"`
					CardLast4   string    `json:"card_last4"`
					Late        bool      `json:"late"`
					Refund      *struct {
						State string `json:"state"`
					} `json:"refund"`
				} `json:"data"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&ev); err != nil {
				http.Error(w, `{"error":"invalid_input"}`, http.StatusBadRequest)
				return
			}
			if ev.Data.Owner != "commerce" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			it := ports.PaymentIntent{ID: ev.Data.IntentID, State: ev.Data.State, FailureCode: ev.Data.FailureCode,
				CardBrand: ev.Data.CardBrand, CardLast4: ev.Data.CardLast4, Late: ev.Data.Late}
			if ev.Data.Refund != nil {
				it.RefundState = ev.Data.Refund.State
			}
			if err := svc.PaymentEvent(r.Context(), ev.Data.OwnerRef, it); err != nil {
				obs.Logf(ctx, "commerce: payment event %s: %v", ev.Data.OwnerRef, err)
				http.Error(w, `{"error":"unavailable"}`, http.StatusServiceUnavailable) // Payment retries
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})))
		// Dead letters of the outbox (GL-ADR-049): list and replay, internal only.
		mux.Handle("GET /internal/v1/outbox/dead-letters", internalMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			items, err := relay.DeadLetters(r.Context(), pool, 100)
			if err != nil {
				http.Error(w, `{"error":"unavailable"}`, http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
		})))
		mux.Handle("POST /internal/v1/outbox/dead-letters/replay", internalMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				EventIDs []uuid.UUID `json:"event_ids"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
				http.Error(w, `{"error":"invalid_input"}`, http.StatusBadRequest)
				return
			}
			n, err := relay.Replay(r.Context(), pool, body.EventIDs)
			if err != nil {
				http.Error(w, `{"error":"unavailable"}`, http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"replayed": n})
		})))
	}
}
