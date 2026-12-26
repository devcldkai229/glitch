// Package sagas builds the Commerce saga orchestrator (GL-ADR-054).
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
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
)

var sagaTransitions = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "saga_transitions_total", Help: "Saga step outcomes (GL-ADR-054).",
}, []string{"service", "saga", "step", "phase", "outcome"})

func init() { obs.Registry.MustRegister(sagaTransitions) }

// New builds the Commerce saga orchestrator (state in
// commerce.saga_instances) with the top-up (GL-ADR-054) and pack-purchase
// (GL-ADR-057) sagas registered.
func New(pool *pgxpool.Pool, svc *app.Service, unit string) *saga.Orchestrator {
	store, err := saga.NewPGStore(pool, "commerce")
	if err != nil {
		log.Fatal(err)
	}
	host, _ := os.Hostname()
	o := &saga.Orchestrator{Store: store, Owner: fmt.Sprintf("commerce-%s@%s:%d", unit, host, os.Getpid()), Lease: 30 * time.Second,
		Observe: func(name, step, phase, outcome string) {
			sagaTransitions.WithLabelValues("commerce", name, step, phase, outcome).Inc()
		}}
	// One clock: steps set deadlines with the service's clock, the
	// orchestrator compares them with its own.
	if svc.Now != nil {
		o.Now = svc.Now
	}
	o.Register(svc.TopupDefinition())
	o.Register(svc.PackDefinition())
	o.Register(svc.LateRefundDefinition())
	return o
}
