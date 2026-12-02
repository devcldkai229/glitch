package httpapi

import (
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Client-side WebRTC quality (GL-ADR-061): the browser reads RTCPeerConnection
// getStats for its LiveKit room and posts interval summaries here every ~30 s.
// The SFU's own metrics cannot see what a viewer behind a bad network
// receives; these do. Telemetry only: values are clamped, labels are bounded
// enums (context, kind, direction) and never carry a user, room or channel.
//
//	webrtc_client_packet_loss_ratio{context,kind,direction}  share of packets lost in the interval
//	webrtc_client_jitter_seconds{context,kind}               receive jitter
//	webrtc_client_rtt_seconds{context}                       round-trip time to the SFU
//	webrtc_client_freezes_total{context}                     video freezes seen by the receiver
//	webrtc_client_reports_total{context,outcome}             accepted / rate_limited / invalid
var (
	rtcLoss = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "webrtc_client_packet_loss_ratio", Help: "Client-measured packet loss ratio per stats interval.",
		Buckets: []float64{0.001, 0.005, 0.01, 0.02, 0.05, 0.1, 0.2, 0.5},
	}, []string{"context", "kind", "direction"})
	rtcJitter = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "webrtc_client_jitter_seconds", Help: "Client-measured receive jitter.",
		Buckets: []float64{0.005, 0.01, 0.02, 0.03, 0.05, 0.1, 0.2, 0.5},
	}, []string{"context", "kind"})
	rtcRTT = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "webrtc_client_rtt_seconds", Help: "Client-measured round-trip time to the SFU.",
		Buckets: []float64{0.02, 0.05, 0.1, 0.15, 0.25, 0.4, 0.6, 1, 2},
	}, []string{"context"})
	rtcFreezes = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "webrtc_client_freezes_total", Help: "Video freezes reported by receivers.",
	}, []string{"context"})
	rtcReports = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "webrtc_client_reports_total", Help: "Client quality reports by outcome.",
	}, []string{"context", "outcome"})
)

func init() { obs.Registry.MustRegister(rtcLoss, rtcJitter, rtcRTT, rtcFreezes, rtcReports) }

// QualityLimiter accepts one report per user per interval (a client cannot
// flood or skew the histograms). The zero value is ready to use.
type QualityLimiter struct {
	mu    sync.Mutex
	last  map[string]time.Time
	Every time.Duration
	Now   func() time.Time
}

func (l *QualityLimiter) allow(key string) bool {
	now := time.Now()
	if l.Now != nil {
		now = l.Now()
	}
	every := l.Every
	if every == 0 {
		every = 10 * time.Second
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = map[string]time.Time{}
	}
	if t, ok := l.last[key]; ok && now.Sub(t) < every {
		return false
	}
	l.last[key] = now
	if len(l.last) > 50_000 { // bound memory: forget entries older than the interval
		for k, t := range l.last {
			if now.Sub(t) >= every {
				delete(l.last, k)
			}
		}
	}
	return true
}

type qualitySample struct {
	Kind      string   `json:"kind"`      // audio | video
	Direction string   `json:"direction"` // inbound | outbound
	Loss      *float64 `json:"loss"`      // 0..1
	JitterMS  *float64 `json:"jitter_ms"` // inbound only
	RTTMS     *float64 `json:"rtt_ms"`
	Freezes   int      `json:"freezes"`
}

const maxQualitySamples = 16

func quality(lim *QualityLimiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			Context string          `json:"context"` // voice | live
			Samples []qualitySample `json:"samples"`
		}
		if !decode(w, r, &body) {
			return
		}
		if body.Context != "voice" && body.Context != "live" {
			rtcReports.WithLabelValues("unknown", "invalid").Inc()
			writeError(w, http.StatusBadRequest, "invalid_input", "context must be voice or live")
			return
		}
		if len(body.Samples) == 0 || len(body.Samples) > maxQualitySamples || !validSamples(body.Samples) {
			rtcReports.WithLabelValues(body.Context, "invalid").Inc()
			writeError(w, http.StatusBadRequest, "invalid_input", "1 to 16 samples with kind audio|video, direction inbound|outbound and values in range")
			return
		}
		if !lim.allow(p.Issuer + "|" + p.Subject) {
			rtcReports.WithLabelValues(body.Context, "rate_limited").Inc()
			w.WriteHeader(http.StatusNoContent) // dropped quietly: the client keeps its cadence
			return
		}
		for _, s := range body.Samples {
			if s.Loss != nil {
				rtcLoss.WithLabelValues(body.Context, s.Kind, s.Direction).Observe(*s.Loss)
			}
			if s.JitterMS != nil && s.Direction == "inbound" {
				rtcJitter.WithLabelValues(body.Context, s.Kind).Observe(*s.JitterMS / 1000)
			}
			if s.RTTMS != nil {
				rtcRTT.WithLabelValues(body.Context).Observe(*s.RTTMS / 1000)
			}
			if s.Freezes > 0 && s.Kind == "video" {
				rtcFreezes.WithLabelValues(body.Context).Add(float64(s.Freezes))
			}
		}
		rtcReports.WithLabelValues(body.Context, "accepted").Inc()
		w.WriteHeader(http.StatusNoContent)
	}
}

func validSamples(ss []qualitySample) bool {
	in := func(v *float64, lo, hi float64) bool { return v == nil || (*v >= lo && *v <= hi) }
	for _, s := range ss {
		if (s.Kind != "audio" && s.Kind != "video") || (s.Direction != "inbound" && s.Direction != "outbound") {
			return false
		}
		if !in(s.Loss, 0, 1) || !in(s.JitterMS, 0, 10_000) || !in(s.RTTMS, 0, 60_000) || s.Freezes < 0 || s.Freezes > 1000 {
			return false
		}
	}
	return true
}
