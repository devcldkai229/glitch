package localauth

import (
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	logins = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "identity_auth_logins_total",
		Help: "Password and Google logins by result (ok, invalid, unconfirmed, locked, blocked).",
	}, []string{"result"})
	refreshReuse = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "identity_auth_refresh_reuse_total",
		Help: "Rotated refresh tokens presented again; each one revoked its whole family.",
	})
	mailFailures = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "identity_auth_email_send_failures_total",
		Help: "Code or notice emails that could not be sent.",
	})
)

func init() {
	obs.Registry.MustRegister(logins, refreshReuse, mailFailures)
	for _, r := range []string{"ok", "invalid", "unconfirmed", "locked", "blocked"} {
		logins.WithLabelValues(r)
	}
}
