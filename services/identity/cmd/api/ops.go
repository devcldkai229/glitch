package main

import (
	"context"
	"log"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/localauth"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/opsapprovals"
	"github.com/devcldkai229/glitch/services/identity/internal/application/opsintrospect"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffadmin"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffenrol"
	"github.com/devcldkai229/glitch/services/identity/internal/application/stafflogin"
	"github.com/devcldkai229/glitch/services/identity/internal/config"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/secretbox"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	opsLogins = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "ops_auth_logins_total",
		Help: "Staff sign-in steps by result (password_ok, ok, invalid, locked, inactive, mfa_missing).",
	}, []string{"result"})
	opsStepUps = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "ops_auth_stepups_total",
		Help: "Staff step-up MFA confirmations by result (ok, invalid).",
	}, []string{"result"})
	opsAuditExpired = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "ops_audit_expired_total",
		Help: "identity.ops_audit rows deleted after the 365-day retention.",
	})
	opsRetentionLast = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "ops_audit_retention_last_run_timestamp_seconds",
		Help: "Unix time of the last completed ops audit retention pass.",
	})
	// domain is bounded by the permission catalogue (validated on create).
	opsApprovalsPending = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "ops_approvals_pending",
		Help: "PENDING four-eyes approvals by domain.",
	}, []string{"domain"})
	opsApprovalsOldest = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "ops_approvals_oldest_pending_age_seconds",
		Help: "Age of the oldest PENDING approval by domain (0 when none).",
	}, []string{"domain"})
	opsApprovalsStuck = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "ops_approvals_executing_stuck",
		Help: "Claims older than 10 minutes that the reconciler could not resolve.",
	})
	opsApprovalsExpired = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "ops_approvals_expired_total",
		Help: "Approvals that expired undecided or unused.",
	})
	opsReconcileLast = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "ops_approvals_reconcile_last_run_timestamp_seconds",
		Help: "Unix time of the last completed approval reconciler pass.",
	})
)

func init() {
	obs.Registry.MustRegister(opsLogins, opsStepUps, opsAuditExpired, opsRetentionLast,
		opsApprovalsPending, opsApprovalsOldest, opsApprovalsStuck, opsApprovalsExpired, opsReconcileLast)
	for _, p := range opsauth.Permissions() {
		if p.NeedsApproval() {
			opsApprovalsPending.WithLabelValues(p.Domain())
			opsApprovalsOldest.WithLabelValues(p.Domain())
		}
	}
	for _, r := range []string{"password_ok", "ok", "invalid", "locked", "inactive", "mfa_missing"} {
		opsLogins.WithLabelValues(r)
	}
	for _, r := range []string{"ok", "invalid"} {
		opsStepUps.WithLabelValues(r)
	}
}

func countOps(result string) {
	switch result {
	case "stepup_ok":
		opsStepUps.WithLabelValues("ok").Inc()
	case "stepup_invalid":
		opsStepUps.WithLabelValues("invalid").Inc()
	default:
		opsLogins.WithLabelValues(result).Inc()
	}
}

// wireOps builds the staff realm, or a disabled one when AUTH_OPS_ISSUER is
// unset. userSigner is the user realm signer: the ops key must differ.
func wireOps(ctx context.Context, cfg config.Config, db *postgres.DB, userSigner *localauth.Signer, mail ports.StaffMailer, evictUser func(context.Context, uuid.UUID)) httpapi.OpsDeps {
	if !cfg.OpsEnabled() {
		log.Printf("ops realm: disabled (AUTH_OPS_ISSUER unset); /ops routes answer 503")
		return httpapi.OpsDeps{}
	}
	signer, err := localauth.NewSigner(localauth.SignerConfig{
		Issuer: cfg.OpsIssuer, ClientID: "glitch-ops", AccessTTL: staff.TokenTTL,
		KeyFile: cfg.OpsSigningKeyFile, PreviousKeys: cfg.OpsPreviousKeyFiles,
	})
	if err != nil {
		log.Fatalf("ops realm: signer: %v", err)
	}
	// One key must never sign both realms: a user verifier would then accept
	// the signature of an ops token (token_use still differs, but keep both walls).
	if signer.PublicKey(userSigner.CurrentKID()) != nil || userSigner.PublicKey(signer.CurrentKID()) != nil {
		log.Fatalf("ops realm: the ops signing key must not be a user signing key")
	}
	box, err := secretbox.FromFile(cfg.OpsMFAKeyFile)
	if err != nil {
		log.Fatalf("ops realm: mfa key: %v", err)
	}
	// Its own argon2 slots: a flood of staff logins must not queue user logins.
	hasher, err := localauth.NewHasher(2)
	if err != nil {
		log.Fatalf("ops realm: hasher: %v", err)
	}
	store := postgres.NewStaffRepo(db)
	introspect := &opsintrospect.Handler{Store: store}
	approvals := &opsapprovals.Service{Store: store}
	go expireOpsAudit(ctx, store)
	calls := &httpapi.ServiceCalls{Keys: cfg.OpsServiceKeys, URLs: cfg.OpsServiceURLs,
		Client: obs.BreakerClient(10*time.Second, obs.NewBreaker("identity", "ops-services"))}
	lookups := map[string]opsapprovals.ExecutionLookup{}
	for service := range cfg.OpsServiceKeys {
		lookups[service] = calls.Lookup(service)
	}
	go reconcileApprovals(ctx, &opsapprovals.Reconciler{Service: approvals, Lookups: lookups})
	guard := httpapi.NewOpsGuard(cfg.OpsIssuer, signer.PublicKey, introspect, approvals, store.AppendAudit)
	kit := httpapi.NewOpsKit(opskit.New(opskit.Config{Service: "identity"}, db.Pool, "identity"), guard)
	log.Printf("ops realm: enabled issuer=%s services=%d", cfg.OpsIssuer, len(cfg.OpsServiceKeys))
	return httpapi.OpsDeps{
		BFFKey: cfg.OpsBFFKey,
		Login: &stafflogin.Service{
			Store: store, Hasher: hasher, Sealer: box, Tokens: signer.OpsTokens(), Metrics: countOps,
		},
		Enrol:       &staffenrol.Service{Store: store, Hasher: hasher, Sealer: box},
		Introspect:  introspect,
		JWKS:        signer.JWKS,
		ServiceKeys: cfg.OpsServiceKeys,
		Center: &httpapi.OpsCenter{Kit: kit, UserIssuer: cfg.Issuer, EvictUser: evictUser,
			RemoteAudit: calls.Audit, Flags: httpapi.NewOpsFlags(kit)},
		V1: httpapi.OpsV1Deps{
			Guard: guard, Approvals: approvals,
			Staff: &staffadmin.Service{Store: store, Approvals: approvals, Mail: mail},
		},
	}
}

// reconcileApprovals expires approvals and resolves stale claims each minute.
func reconcileApprovals(ctx context.Context, r *opsapprovals.Reconciler) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		st, err := r.RunOnce(ctx)
		if err != nil {
			obs.Logf(ctx, "ops approvals reconcile: %v", err)
		} else {
			opsApprovalsExpired.Add(float64(st.Expired))
			opsApprovalsStuck.Set(float64(st.Stuck))
			now := time.Now()
			for _, p := range opsauth.Permissions() {
				if !p.NeedsApproval() {
					continue
				}
				d := p.Domain()
				opsApprovalsPending.WithLabelValues(d).Set(float64(st.Pending[d]))
				age := 0.0
				if o, ok := st.Oldest[d]; ok {
					age = now.Sub(o).Seconds()
				}
				opsApprovalsOldest.WithLabelValues(d).Set(age)
			}
			opsReconcileLast.SetToCurrentTime()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// expireOpsAudit deletes audit rows past the retention, hourly, in batches.
func expireOpsAudit(ctx context.Context, store *postgres.StaffRepo) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		for range 20 {
			n, err := store.ExpireAudit(ctx, 5000)
			if err != nil {
				obs.Logf(ctx, "ops audit retention: %v", err)
				break
			}
			opsAuditExpired.Add(float64(n))
			if n < 5000 {
				break
			}
		}
		opsRetentionLast.SetToCurrentTime()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
