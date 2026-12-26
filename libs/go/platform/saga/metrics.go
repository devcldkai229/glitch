package saga

import (
	"context"
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Business-flow gauges (GL-ADR-061, business observability): "HTTP 200" does
// not mean the purchase was fulfilled. These read the saga state itself:
//
//	saga_open_instances{service,saga,step,state}     how many are in flight, per step
//	saga_open_oldest_seconds{service,saga,step,state} age of the oldest one (created_at)
//	saga_failed_instances{service,saga}               ended FAILED (needs an operator)
//
// A top-up sitting in credit_coins for minutes is "paid but not credited";
// an invoicepay.v1 in apply_invoice is "paid but not activated". Labels are
// bounded: saga and step names are code constants. Telemetry only — the
// saga tables stay the source of truth.
var (
	openInstances = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "saga_open_instances", Help: "Saga instances in flight by step and state.",
	}, []string{"service", "saga", "step", "state"})
	openOldest = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "saga_open_oldest_seconds", Help: "Age of the oldest in-flight saga instance by step and state.",
	}, []string{"service", "saga", "step", "state"})
	failedInstances = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "saga_failed_instances", Help: "Saga instances that ended FAILED (operator needed).",
	}, []string{"service", "saga"})
)

func init() { obs.Registry.MustRegister(openInstances, openOldest, failedInstances) }

// OpenStat is one (saga, step, state) group of in-flight instances.
type OpenStat struct {
	Saga, State string
	Step        int
	Count       int
	Oldest      time.Duration
}

// OpenStats groups the in-flight instances (idx_saga_instances_due covers
// the state filter) and counts the FAILED ones per saga.
func (s *PGStore) OpenStats(ctx context.Context, now time.Time) ([]OpenStat, map[string]int, error) {
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`SELECT saga, step, state, count(*), extract(epoch FROM $1::timestamptz - min(created_at))
		FROM %s WHERE state IN ('RUNNING', 'WAITING', 'COMPENSATING') GROUP BY saga, step, state`, s.t("saga_instances")), now)
	if err != nil {
		return nil, nil, err
	}
	var out []OpenStat
	for rows.Next() {
		var st OpenStat
		var secs float64
		if err := rows.Scan(&st.Saga, &st.Step, &st.State, &st.Count, &secs); err != nil {
			rows.Close()
			return nil, nil, err
		}
		st.Oldest = time.Duration(secs * float64(time.Second))
		out = append(out, st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	failed := map[string]int{}
	frows, err := s.pool.Query(ctx, fmt.Sprintf(`SELECT saga, count(*) FROM %s WHERE state = 'FAILED' GROUP BY saga`, s.t("saga_instances")))
	if err != nil {
		return out, failed, err
	}
	defer frows.Close()
	for frows.Next() {
		var name string
		var n int
		if err := frows.Scan(&name, &n); err != nil {
			return out, failed, err
		}
		failed[name] = n
	}
	return out, failed, frows.Err()
}

// ObserveOpen refreshes the gauges of service from the orchestrator's store
// (call it every ~30 s from the worker). Step indexes become step names.
func ObserveOpen(ctx context.Context, o *Orchestrator, service string) error {
	pg, ok := o.Store.(*PGStore)
	if !ok {
		return nil
	}
	stats, failed, err := pg.OpenStats(ctx, o.now())
	if err != nil {
		return err
	}
	openInstances.Reset()
	openOldest.Reset()
	for _, st := range stats {
		step := fmt.Sprint(st.Step)
		if d, ok := o.defs[st.Saga]; ok && st.Step >= 0 && st.Step < len(d.Steps) {
			step = d.Steps[st.Step].Name
		}
		openInstances.WithLabelValues(service, st.Saga, step, st.State).Add(float64(st.Count))
		openOldest.WithLabelValues(service, st.Saga, step, st.State).Set(st.Oldest.Seconds())
	}
	for name := range o.defs {
		failedInstances.WithLabelValues(service, name).Set(float64(failed[name]))
	}
	return nil
}
