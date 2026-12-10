package opsauth

import (
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	// action comes from the catalogue (bounded), never from the request.
	actions = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "ops_actions_total",
		Help: "Operator requests on /ops routes by service, permission, tier and outcome (succeeded, failed, denied).",
	}, []string{"service", "action", "tier", "outcome"})
	introspectCalls = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "ops_introspect_requests_total",
		Help: "Introspection calls to Identity by result (allowed, denied, unavailable).",
	}, []string{"result"})
	introspectDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "ops_introspect_duration_seconds",
		Help:    "Latency of introspection calls to Identity.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2},
	})
)

func init() {
	obs.Registry.MustRegister(actions, introspectCalls, introspectDuration)
	for _, r := range []string{"allowed", "denied", "unavailable"} {
		introspectCalls.WithLabelValues(r)
	}
}
