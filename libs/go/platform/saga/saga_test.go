package saga_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/saga"
)

// memStore is an in-memory saga.Store with the same lease rules as PGStore.
type memStore struct {
	mu    sync.Mutex
	in    map[uuid.UUID]saga.Instance
	lease map[uuid.UUID]string
	until map[uuid.UUID]time.Time
	log   []string
}

func newMem() *memStore {
	return &memStore{in: map[uuid.UUID]saga.Instance{}, lease: map[uuid.UUID]string{}, until: map[uuid.UUID]time.Time{}}
}

func (m *memStore) Create(_ context.Context, in saga.Instance, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.in[in.ID]; !ok {
		m.in[in.ID] = in
	}
	return nil
}

func (m *memStore) Get(_ context.Context, id uuid.UUID) (saga.Instance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	in, ok := m.in[id]
	if !ok {
		return in, saga.ErrNotFound
	}
	return in, nil
}

func (m *memStore) Claim(_ context.Context, id *uuid.UUID, owner string, lease time.Duration, limit int, now time.Time) ([]saga.Instance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []saga.Instance
	for k, in := range m.in {
		if id != nil && k != *id {
			continue
		}
		open := in.State == saga.Running || in.State == saga.Waiting || in.State == saga.Compensating
		if !open || in.NextAt.After(now) || (m.lease[k] != "" && m.until[k].After(now)) {
			continue
		}
		m.lease[k], m.until[k] = owner, now.Add(lease)
		out = append(out, in)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (m *memStore) Save(_ context.Context, in saga.Instance, owner string, release bool, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lease[in.ID] != owner {
		return saga.ErrLeaseLost
	}
	in.Version++
	m.in[in.ID] = in
	if release {
		m.lease[in.ID] = ""
	}
	return nil
}

func (m *memStore) Log(_ context.Context, _ uuid.UUID, step, phase, outcome, _ string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.log = append(m.log, step+":"+phase+":"+outcome)
	return nil
}

func (m *memStore) Resume(_ context.Context, id uuid.UUID, update func(json.RawMessage) (json.RawMessage, error), now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	in, ok := m.in[id]
	if !ok || (in.State != saga.Waiting && in.State != saga.Running) {
		return false, nil
	}
	if update != nil {
		d, err := update(in.Data)
		if err != nil {
			return false, err
		}
		in.Data = d
	}
	in.State, in.NextAt = saga.Running, now
	m.in[id] = in
	return true, nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func orchestrator(s saga.Store, c *clock) *saga.Orchestrator {
	return &saga.Orchestrator{Store: s, Owner: "w1", Lease: time.Minute, Now: c.now}
}

// The happy path runs every step in order once.
func TestSagaCompletes(t *testing.T) {
	ctx := context.Background()
	c := &clock{t: time.Unix(1_000_000, 0)}
	s := newMem()
	o := orchestrator(s, c)
	var ran []string
	step := func(n string) saga.Step {
		return saga.Step{Name: n, Do: func(context.Context, *saga.Instance) saga.Outcome { ran = append(ran, n); return saga.Done() }}
	}
	ended := ""
	o.Register(saga.Definition{Name: "buy", Steps: []saga.Step{step("a"), step("b"), step("c")}, OnEnd: func(_ context.Context, in *saga.Instance) { ended = in.State }})
	in, err := o.Start(ctx, "buy", uuid.New(), map[string]int{"n": 1})
	if err != nil || in.State != saga.Completed || len(ran) != 3 || ended != saga.Completed {
		t.Fatalf("completed: %+v %v %v %q", in, err, ran, ended)
	}
}

// A step that keeps failing is retried with backoff, then the done steps
// are compensated newest first and the saga ends COMPENSATED.
func TestSagaRetriesThenCompensatesInReverse(t *testing.T) {
	ctx := context.Background()
	c := &clock{t: time.Unix(1_000_000, 0)}
	s := newMem()
	o := orchestrator(s, c)
	var undone []string
	calls := 0
	o.Register(saga.Definition{Name: "buy", Steps: []saga.Step{
		{Name: "reserve", Do: func(context.Context, *saga.Instance) saga.Outcome { return saga.Done() },
			Compensate: func(context.Context, *saga.Instance) error { undone = append(undone, "reserve"); return nil }},
		{Name: "debit", Do: func(context.Context, *saga.Instance) saga.Outcome { return saga.Done() },
			Compensate: func(context.Context, *saga.Instance) error { undone = append(undone, "debit"); return nil }},
		{Name: "grant", MaxAttempts: 3, Do: func(context.Context, *saga.Instance) saga.Outcome {
			calls++
			return saga.Retry(errors.New("cosmetics down"))
		}},
	}})
	id := uuid.New()
	in, _ := o.Start(ctx, "buy", id, nil)
	if in.State != saga.Running || in.Attempts != 1 || !in.NextAt.After(c.t) {
		t.Fatalf("first failure waits a backoff: %+v", in)
	}
	for i := 0; i < 5; i++ {
		c.t = c.t.Add(10 * time.Minute)
		if _, err := o.Tick(ctx, 10); err != nil {
			t.Fatal(err)
		}
	}
	in, _ = s.Get(ctx, id)
	if in.State != saga.Compensated || calls != 3 || len(undone) != 2 || undone[0] != "debit" || undone[1] != "reserve" {
		t.Fatalf("compensated in reverse after 3 attempts: %+v calls=%d undone=%v", in, calls, undone)
	}
}

// A waiting step is resumed by a Signal (the awaited event), or fails at
// its deadline and is compensated.
func TestSagaWaitSignalAndDeadline(t *testing.T) {
	ctx := context.Background()
	c := &clock{t: time.Unix(1_000_000, 0)}
	s := newMem()
	o := orchestrator(s, c)
	type data struct{ Paid bool }
	refunded := 0
	o.Register(saga.Definition{Name: "topup", Steps: []saga.Step{
		{Name: "charge", Do: func(context.Context, *saga.Instance) saga.Outcome { return saga.Done() },
			Compensate: func(context.Context, *saga.Instance) error { refunded++; return nil }},
		{Name: "await", Do: func(_ context.Context, in *saga.Instance) saga.Outcome {
			var d data
			_ = in.Decode(&d)
			if d.Paid {
				return saga.Done()
			}
			return saga.Wait(c.t.Add(15 * time.Minute))
		}},
	}})
	paid := uuid.New()
	if in, _ := o.Start(ctx, "topup", paid, data{}); in.State != saga.Waiting {
		t.Fatalf("waits for payment: %+v", in)
	}
	in, err := o.Signal(ctx, paid, func(json.RawMessage) (json.RawMessage, error) { return json.Marshal(data{Paid: true}) })
	if err != nil || in.State != saga.Completed {
		t.Fatalf("signal completes: %+v %v", in, err)
	}
	if in, _ := o.Signal(ctx, paid, nil); in.State != saga.Completed {
		t.Fatal("a repeated event is harmless")
	}
	late := uuid.New()
	_, _ = o.Start(ctx, "topup", late, data{})
	c.t = c.t.Add(16 * time.Minute)
	_, _ = o.Tick(ctx, 10)
	in, _ = s.Get(ctx, late)
	if in.State != saga.Compensated || refunded != 1 {
		t.Fatalf("deadline → compensated: %+v refunded=%d", in, refunded)
	}
}

// A worker whose lease was taken over cannot write the instance.
func TestSagaLeaseLost(t *testing.T) {
	ctx := context.Background()
	c := &clock{t: time.Unix(1_000_000, 0)}
	s := newMem()
	id := uuid.New()
	_ = s.Create(ctx, saga.Instance{ID: id, Saga: "x", State: saga.Running, NextAt: c.t}, c.t)
	if got, _ := s.Claim(ctx, &id, "w1", time.Minute, 1, c.t); len(got) != 1 {
		t.Fatal("claimed")
	}
	if got, _ := s.Claim(ctx, &id, "w2", time.Minute, 1, c.t); len(got) != 0 {
		t.Fatal("a held lease is not claimed again")
	}
	c.t = c.t.Add(2 * time.Minute)
	if got, _ := s.Claim(ctx, &id, "w2", time.Minute, 1, c.t); len(got) != 1 {
		t.Fatal("an expired lease is taken over")
	}
	if err := s.Save(ctx, saga.Instance{ID: id, State: saga.Completed}, "w1", true, c.t); !errors.Is(err, saga.ErrLeaseLost) {
		t.Fatalf("old owner loses: %v", err)
	}
}

// A step that fails (here: at its deadline) is compensated itself before
// the earlier steps: its Do may have had an effect (the payment it waited
// for succeeded in the meantime), so its Compensate decides (refund).
func TestSagaFailingStepIsCompensated(t *testing.T) {
	ctx := context.Background()
	c := &clock{t: time.Unix(1_000_000, 0)}
	s := newMem()
	o := orchestrator(s, c)
	var undone []string
	o.Register(saga.Definition{Name: "topup", Steps: []saga.Step{
		{Name: "attach", Do: func(context.Context, *saga.Instance) saga.Outcome { return saga.Done() },
			Compensate: func(context.Context, *saga.Instance) error { undone = append(undone, "attach"); return nil }},
		{Name: "await", Do: func(context.Context, *saga.Instance) saga.Outcome { return saga.Wait(c.t.Add(time.Minute)) },
			Compensate: func(context.Context, *saga.Instance) error { undone = append(undone, "await"); return nil }},
	}})
	id := uuid.New()
	_, _ = o.Start(ctx, "topup", id, nil)
	c.t = c.t.Add(2 * time.Minute)
	_, _ = o.Tick(ctx, 10)
	in, _ := s.Get(ctx, id)
	if in.State != saga.Compensated || len(undone) != 2 || undone[0] != "await" || undone[1] != "attach" {
		t.Fatalf("failing step compensated first: %+v undone=%v", in, undone)
	}
}

// A RetryForever step (one that must not be undone, e.g. "complete" after
// goods were delivered) never turns exhausted retries into compensation;
// it reports STUCK for the alert and keeps retrying with capped backoff.
func TestSagaRetryForeverNeverCompensates(t *testing.T) {
	ctx := context.Background()
	c := &clock{t: time.Unix(1_000_000, 0)}
	s := newMem()
	o := orchestrator(s, c)
	stuck, undone, calls := 0, 0, 0
	o.Observe = func(_, _, _, outcome string) {
		if outcome == "STUCK" {
			stuck++
		}
	}
	o.Register(saga.Definition{Name: "buy", Steps: []saga.Step{
		{Name: "debit", Do: func(context.Context, *saga.Instance) saga.Outcome { return saga.Done() },
			Compensate: func(context.Context, *saga.Instance) error { undone++; return nil }},
		{Name: "complete", MaxAttempts: 2, RetryForever: true, Do: func(context.Context, *saga.Instance) saga.Outcome {
			calls++
			if calls < 6 {
				return saga.Retry(errors.New("db down"))
			}
			return saga.Done()
		}},
	}})
	id := uuid.New()
	_, _ = o.Start(ctx, "buy", id, nil)
	for i := 0; i < 8; i++ {
		c.t = c.t.Add(10 * time.Minute)
		_, _ = o.Tick(ctx, 10)
	}
	in, _ := s.Get(ctx, id)
	if in.State != saga.Completed || undone != 0 || stuck == 0 {
		t.Fatalf("retried until done, never compensated: %+v undone=%d stuck=%d", in, undone, stuck)
	}
}
