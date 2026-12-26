// Package metrics are the Payment Service's Prometheus series (GL-ADR-058);
// the alert rules in deploy/docker/observability/rules/payment.yml read them.
package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

var (
	ProviderCalls = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "payment_provider_calls_total", Help: "Calls to a payment provider by operation and outcome (OK, REJECTED, ERROR, TIMEOUT).",
	}, []string{"provider", "op", "outcome"})
	ProviderLatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "payment_provider_call_duration_seconds", Help: "Latency of payment provider calls.",
		Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10},
	}, []string{"provider", "op"})
	Transitions = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "payment_intent_transitions_total", Help: "Payment intent state changes by owner, states and source.",
	}, []string{"owner", "from", "to", "source"})
	Refunds = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "payment_refunds_total", Help: "Refund outcomes by reason (requested, succeeded, retry, failed).",
	}, []string{"reason", "outcome"})
	WebhookSignatureFailures = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "payment_webhook_signature_failures_total", Help: "Provider webhooks rejected because the signature did not verify.",
	}, []string{"provider", "reason"})
	Webhooks = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "payment_webhooks_total", Help: "Provider webhook outcomes (accepted, duplicate, rejected) and inbox results.",
	}, []string{"provider", "outcome"})
	// Gauges refreshed by the worker from the database.
	ReconcileUnresolved = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "payment_reconcile_unresolved", Help: "Intents past expiry + grace whose provider state is still unknown.",
	})
	LateUnrefunded = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "payment_late_success_unrefunded", Help: "Late successes older than 1 h without a refund (the owner did not refund).",
	})
	RefundsFailed = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "payment_refunds_failed", Help: "Refunds in FAILED (need an operator).",
	})
	OutboxOldest = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "outbox_oldest_pending_seconds", Help: "Age of the oldest undelivered outbox event (callback and bus).",
		ConstLabels: prometheus.Labels{"service": "payment"},
	})
	WebhookOldest = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "payment_webhook_oldest_pending_seconds", Help: "Age of the oldest verified webhook not applied yet (inbox lag).",
	})
	DeadLetters = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "outbox_dead_letters", Help: "Outbox events that gave up (dead letters).",
		ConstLabels: prometheus.Labels{"service": "payment"},
	})
)

func init() {
	obs.Registry.MustRegister(ProviderCalls, ProviderLatency, Transitions, Refunds, WebhookSignatureFailures, Webhooks,
		ReconcileUnresolved, LateUnrefunded, RefundsFailed, DeadLetters, OutboxOldest, WebhookOldest)
}

// Call records one provider call.
func Call(provider, op, outcome string, d time.Duration) {
	ProviderCalls.WithLabelValues(provider, op, outcome).Inc()
	ProviderLatency.WithLabelValues(provider, op).Observe(d.Seconds())
}

// Use cases report through Recorder (ports.Metrics).
type Recorder struct{}

func (Recorder) Transition(owner, from, to, source string) {
	if from == "" {
		from = "NEW"
	}
	Transitions.WithLabelValues(owner, from, to, source).Inc()
}
func (Recorder) Refund(reason, outcome string) { Refunds.WithLabelValues(reason, outcome).Inc() }
func (Recorder) ProviderEvent(outcome string) {
	Webhooks.WithLabelValues("payos", "inbox_"+outcome).Inc()
}
