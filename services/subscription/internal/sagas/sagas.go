// Package sagas builds the Subscription saga orchestrator (GL-ADR-054, 059):
// invoice payments through the Payment Service and late-payment refunds.
package sagas

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/saga"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/payments"
)

var sagaTransitions = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "saga_transitions_total", Help: "Saga step outcomes (GL-ADR-054).",
}, []string{"service", "saga", "step", "phase", "outcome"})

func init() { obs.Registry.MustRegister(sagaTransitions) }

// New builds the orchestrator (state in subscription.saga_instances) and
// wires it into h.
func New(pool *pgxpool.Pool, h *payments.Handler, unit string) *saga.Orchestrator {
	store, err := saga.NewPGStore(pool, "subscription")
	if err != nil {
		log.Fatal(err)
	}
	host, _ := os.Hostname()
	o := &saga.Orchestrator{Store: store, Owner: fmt.Sprintf("subscription-%s@%s:%d", unit, host, os.Getpid()), Lease: 30 * time.Second,
		Observe: func(name, step, phase, outcome string) {
			sagaTransitions.WithLabelValues("subscription", name, step, phase, outcome).Inc()
		}}
	// One clock for the steps' deadlines and the orchestrator.
	if h.Now != nil {
		o.Now = h.Now
	}
	o.Register(h.InvoicePayDefinition())
	o.Register(h.LateRefundDefinition())
	h.Sagas = o
	return o
}
