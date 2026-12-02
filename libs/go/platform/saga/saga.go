// Package saga is a persistent saga orchestrator (GL-ADR-054): a business
// process that spans services runs as an ordered list of steps; the
// orchestrator records where each instance is, retries a failing step with
// jittered backoff, parks an instance that waits for an event (with a
// deadline), and when a step fails for good it runs the compensation of
// that step and then of the steps already done, newest first.
//
// No transaction is held across a step: an instance is claimed with a lease
// (lease_owner, lease_until), the step runs, and the outcome is written back
// only if the lease is still ours. Steps must therefore be idempotent — the
// orchestrator guarantees at-least-once execution, never exactly-once.
//
// The owning service keeps the state in its own schema (saga_instances,
// saga_steps; DDL in Schema) and runs Tick from a worker.
package saga

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
)

// States of an instance.
const (
	Running      = "RUNNING"      // a step is due now or after a retry delay
	Waiting      = "WAITING"      // a step waits for a Signal (or its deadline)
	Compensating = "COMPENSATING" // undoing the steps already done
	Completed    = "COMPLETED"    // every step done
	Compensated  = "COMPENSATED"  // failed and fully undone
	Failed       = "FAILED"       // a compensation could not run: needs an operator
)

// Instance is one run of a saga. Data is the saga's own JSON state.
type Instance struct {
	ID        uuid.UUID
	Saga      string
	State     string
	Step      int
	Data      json.RawMessage
	Attempts  int
	NextAt    time.Time
	Deadline  *time.Time
	LastError string
	Version   int64
}

// Decode reads the instance data into v.
func (i *Instance) Decode(v any) error { return json.Unmarshal(i.Data, v) }

// Encode replaces the instance data.
func (i *Instance) Encode(v any) error {
	raw, err := json.Marshal(v)
	if err == nil {
		i.Data = raw
	}
	return err
}

// Outcome of one step run.
type Outcome struct {
	kind  int
	until time.Time
	err   error
}

const (
	kindDone = iota
	kindWait
	kindRetry
	kindFail
)

// Done: the step finished; go on with the next one.
func Done() Outcome { return Outcome{kind: kindDone} }

// Wait: park until a Signal resumes the step, or until deadline (then the
// step runs again and decides: done, wait more, or fail).
func Wait(deadline time.Time) Outcome { return Outcome{kind: kindWait, until: deadline} }

// Retry: a transient failure (dependency down, timeout); run the step again
// after a jittered backoff, up to the step's MaxAttempts, then compensate.
func Retry(err error) Outcome { return Outcome{kind: kindRetry, err: err} }

// Fail: a permanent failure (business rule, rejected payment): compensate now.
func Fail(err error) Outcome { return Outcome{kind: kindFail, err: err} }

// Step is one action of a saga and the compensation that undoes it.
type Step struct {
	Name string
	Do   func(ctx context.Context, in *Instance) Outcome
	// Compensate undoes Do; nil when there is nothing to undo. It must be
	// idempotent and is retried until it succeeds (MaxCompensations).
	Compensate  func(ctx context.Context, in *Instance) error
	MaxAttempts int // default 8
	// RetryForever: exhausting MaxAttempts does not compensate the saga (the
	// step must not be undone, e.g. "complete" after goods were delivered);
	// every further retry is reported as STUCK (alert) and backs off at most
	// 5 min. An explicit Fail still compensates.
	RetryForever bool
}

// Definition is a saga type.
type Definition struct {
	Name  string
	Steps []Step
	// OnEnd runs once when the instance reaches Completed, Compensated or
	// Failed (e.g. to update the business record); errors are logged only.
	OnEnd func(ctx context.Context, in *Instance)
}

// Store persists instances (see pgstore.go). Claim leases due instances;
// Save writes an instance back only while the lease is still held.
type Store interface {
	Create(ctx context.Context, in Instance, now time.Time) error
	Get(ctx context.Context, id uuid.UUID) (Instance, error)
	Claim(ctx context.Context, id *uuid.UUID, owner string, lease time.Duration, limit int, now time.Time) ([]Instance, error)
	// release drops the lease (the instance is parked or ended).
	Save(ctx context.Context, in Instance, owner string, release bool, now time.Time) error
	Log(ctx context.Context, id uuid.UUID, step, phase, outcome, errText string, now time.Time) error
	// Resume makes a waiting instance due now and applies update to its data.
	Resume(ctx context.Context, id uuid.UUID, update func(data json.RawMessage) (json.RawMessage, error), now time.Time) (bool, error)
}

// ErrNotFound: no such instance.
var ErrNotFound = errors.New("saga: instance not found")

// ErrLeaseLost: another worker took the instance (it will finish it).
var ErrLeaseLost = errors.New("saga: lease lost")

// MaxCompensations bounds retries of one compensation before Failed.
const MaxCompensations = 20

// Orchestrator runs saga instances of the registered definitions.
type Orchestrator struct {
	Store Store
	Owner string // this worker's lease owner (host:pid)
	Lease time.Duration
	Now   func() time.Time
	defs  map[string]Definition
	// Observe is told of every transition (metrics); optional.
	Observe func(saga, step, phase, outcome string)
}

// Register adds a saga type.
func (o *Orchestrator) Register(d Definition) {
	if o.defs == nil {
		o.defs = map[string]Definition{}
	}
	o.defs[d.Name] = d
}

func (o *Orchestrator) now() time.Time {
	if o.Now != nil {
		return o.Now().UTC()
	}
	return time.Now().UTC()
}

func (o *Orchestrator) lease() time.Duration {
	if o.Lease > 0 {
		return o.Lease
	}
	return 30 * time.Second
}

// Start records a new instance with data and runs it as far as it can go now
// (a caller that needs the result reads the instance afterwards).
func (o *Orchestrator) Start(ctx context.Context, saga string, id uuid.UUID, data any) (Instance, error) {
	if _, ok := o.defs[saga]; !ok {
		return Instance{}, fmt.Errorf("saga: unknown saga %q", saga)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return Instance{}, err
	}
	now := o.now()
	in := Instance{ID: id, Saga: saga, State: Running, Data: raw, NextAt: now}
	if err := o.Store.Create(ctx, in, now); err != nil {
		return Instance{}, err
	}
	return o.Run(ctx, id)
}

// Signal resumes a waiting instance (an awaited event arrived), applying
// update to its data first, then runs it. A missing or finished instance is
// not an error: events are delivered at least once.
func (o *Orchestrator) Signal(ctx context.Context, id uuid.UUID, update func(data json.RawMessage) (json.RawMessage, error)) (Instance, error) {
	if _, err := o.Store.Resume(ctx, id, update, o.now()); err != nil {
		return Instance{}, err
	}
	return o.Run(ctx, id)
}

// Run advances one instance now if it is due (and not leased elsewhere).
func (o *Orchestrator) Run(ctx context.Context, id uuid.UUID) (Instance, error) {
	claimed, err := o.Store.Claim(ctx, &id, o.Owner, o.lease(), 1, o.now())
	if err != nil {
		return Instance{}, err
	}
	if len(claimed) == 0 {
		return o.Store.Get(ctx, id) // not due, finished, or another worker has it
	}
	return o.advance(ctx, claimed[0])
}

// Tick advances up to limit due instances (worker loop, crash recovery,
// retries, deadlines); returns how many it touched.
func (o *Orchestrator) Tick(ctx context.Context, limit int) (int, error) {
	claimed, err := o.Store.Claim(ctx, nil, o.Owner, o.lease(), limit, o.now())
	if err != nil {
		return 0, err
	}
	for _, in := range claimed {
		if _, err := o.advance(ctx, in); err != nil && !errors.Is(err, ErrLeaseLost) {
			return len(claimed), err
		}
	}
	return len(claimed), nil
}

// Backoff is the jittered delay before retry n (1-based): 1 s, 2 s, 4 s …
// capped at 5 min, ±20 %.
func Backoff(n int) time.Duration {
	d := time.Second << min(n-1, 9)
	if d > 5*time.Minute {
		d = 5 * time.Minute
	}
	j := 0.8 + rand.Float64()*0.4
	return time.Duration(float64(d) * j)
}

func (o *Orchestrator) note(saga, step, phase, outcome string) {
	if o.Observe != nil {
		o.Observe(saga, step, phase, outcome)
	}
}

// advance runs steps of a claimed instance until it waits, retries later,
// or ends; every transition is saved under the lease.
func (o *Orchestrator) advance(ctx context.Context, in Instance) (Instance, error) {
	def, ok := o.defs[in.Saga]
	if !ok {
		return in, fmt.Errorf("saga: unknown saga %q", in.Saga)
	}
	for {
		now := o.now()
		switch in.State {
		case Running, Waiting:
			if in.Step >= len(def.Steps) {
				in.State = Completed
				return o.finish(ctx, def, in)
			}
			st := def.Steps[in.Step]
			out := st.Do(ctx, &in)
			max := st.MaxAttempts
			if max <= 0 {
				max = 8
			}
			switch out.kind {
			case kindDone:
				_ = o.Store.Log(ctx, in.ID, st.Name, "DO", "OK", "", now)
				o.note(in.Saga, st.Name, "DO", "OK")
				in.Step++
				in.State, in.Attempts, in.LastError, in.Deadline, in.NextAt = Running, 0, "", nil, now
				if err := o.Store.Save(ctx, in, o.Owner, false, now); err != nil {
					return in, err
				}
				continue
			case kindWait:
				if in.Deadline != nil && !now.Before(*in.Deadline) {
					out = Fail(fmt.Errorf("saga: %s timed out", st.Name))
					break
				}
				if in.Deadline == nil {
					d := out.until
					in.Deadline = &d
				}
				_ = o.Store.Log(ctx, in.ID, st.Name, "DO", "WAIT", "", now)
				o.note(in.Saga, st.Name, "DO", "WAIT")
				in.State, in.NextAt = Waiting, *in.Deadline
				return in, o.Store.Save(ctx, in, o.Owner, true, now)
			case kindRetry:
				in.Attempts++
				in.LastError = errText(out.err)
				if in.Attempts < max || st.RetryForever {
					outcome := "RETRY"
					if in.Attempts >= max {
						outcome = "STUCK"
					}
					_ = o.Store.Log(ctx, in.ID, st.Name, "DO", outcome, in.LastError, now)
					o.note(in.Saga, st.Name, "DO", outcome)
					in.State, in.NextAt = Running, now.Add(Backoff(in.Attempts))
					return in, o.Store.Save(ctx, in, o.Owner, true, now)
				}
				out = Fail(fmt.Errorf("saga: %s gave up after %d attempts: %v", st.Name, in.Attempts, out.err))
			}
			if out.kind == kindFail {
				in.LastError = errText(out.err)
				_ = o.Store.Log(ctx, in.ID, st.Name, "DO", "FAILED", in.LastError, now)
				o.note(in.Saga, st.Name, "DO", "FAILED")
				// Compensate the failing step itself first (its Do may have had
				// an effect: the payment it waited for succeeded meanwhile),
				// then the steps already done, newest first. Compensations
				// must therefore tolerate a Do that did nothing.
				in.State, in.Attempts, in.Deadline, in.NextAt = Compensating, 0, nil, now
				if err := o.Store.Save(ctx, in, o.Owner, false, now); err != nil {
					return in, err
				}
				continue
			}
		case Compensating:
			if in.Step < 0 {
				in.State = Compensated
				return o.finish(ctx, def, in)
			}
			st := def.Steps[in.Step]
			if st.Compensate != nil {
				if err := st.Compensate(ctx, &in); err != nil {
					in.Attempts++
					_ = o.Store.Log(ctx, in.ID, st.Name, "COMPENSATE", "RETRY", errText(err), now)
					o.note(in.Saga, st.Name, "COMPENSATE", "RETRY")
					if in.Attempts >= MaxCompensations {
						in.State, in.LastError = Failed, "compensation of "+st.Name+": "+errText(err)
						return o.finish(ctx, def, in)
					}
					in.NextAt = now.Add(Backoff(in.Attempts))
					return in, o.Store.Save(ctx, in, o.Owner, true, now)
				}
				_ = o.Store.Log(ctx, in.ID, st.Name, "COMPENSATE", "OK", "", now)
				o.note(in.Saga, st.Name, "COMPENSATE", "OK")
			}
			in.Step--
			in.Attempts, in.NextAt = 0, now
			if err := o.Store.Save(ctx, in, o.Owner, false, now); err != nil {
				return in, err
			}
		default:
			return in, nil // already ended
		}
	}
}

func (o *Orchestrator) finish(ctx context.Context, def Definition, in Instance) (Instance, error) {
	now := o.now()
	in.Deadline = nil
	if err := o.Store.Save(ctx, in, o.Owner, true, now); err != nil {
		return in, err
	}
	o.note(in.Saga, "", "END", in.State)
	if def.OnEnd != nil {
		def.OnEnd(ctx, &in)
	}
	return in, nil
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if len(s) > 500 {
		s = s[:500]
	}
	return s
}
