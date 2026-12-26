// Package metrics are the Notification worker's push series (GL-ADR-069);
// the alert rules in deploy/docker/observability/rules/notification.yml read
// them. Labels are bounded: never a user, device, token or notification id.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

var (
	// PushSent counts delivery outcomes: ok, retry, failed, skipped, device_gone.
	PushSent = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "notification_push_sent_total", Help: "Mobile push outcomes by result (ok, retry, failed, skipped, device_gone).",
	}, []string{"result"})
	// PushPending is refreshed by the dispatcher from the database.
	PushPending = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "notification_push_queue_pending", Help: "MOBILE_PUSH deliveries waiting to be sent (PENDING or RETRYING).",
	})
	// PushLastRun is the unix time of the last finished dispatcher loop.
	PushLastRun = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "notification_push_last_run_timestamp_seconds", Help: "Unix time of the last finished push dispatcher loop.",
	})
)

func init() {
	obs.Registry.MustRegister(PushSent, PushPending, PushLastRun)
}
