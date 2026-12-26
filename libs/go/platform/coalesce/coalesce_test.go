package coalesce

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSimultaneousCallersShareTwoReads(t *testing.T) {
	var g Group[int]
	var reads atomic.Int32
	gate := make(chan struct{})
	var wg sync.WaitGroup
	for range 1000 {
		wg.Go(func() {
			v, err := g.Do(context.Background(), "k", func(context.Context) (int, error) {
				reads.Add(1)
				<-gate
				return 7, nil
			})
			if v != 7 || err != nil {
				t.Errorf("got %d, %v", v, err)
			}
		})
	}
	time.Sleep(50 * time.Millisecond) // everyone has arrived
	close(gate)
	wg.Wait()
	if n := reads.Load(); n != 2 {
		t.Errorf("reads = %d, want 2", n)
	}
	if len(g.slots) != 0 {
		t.Errorf("%d slots leaked", len(g.slots))
	}
}

// A caller that arrives after a write must never get the value read before it.
func TestNeverServesAReadThatStartedEarlier(t *testing.T) {
	var g Group[int64]
	var db atomic.Int64
	read := func(context.Context) (int64, error) {
		v := db.Load()
		time.Sleep(time.Millisecond) // the answer travels
		return v, nil
	}
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			for range 50 {
				want := db.Add(1)
				if got, _ := g.Do(context.Background(), "k", read); got < want {
					t.Errorf("read %d after writing %d", got, want)
				}
			}
		})
	}
	wg.Wait()
}

func TestCallerTimeoutDoesNotFailOthers(t *testing.T) {
	var g Group[int]
	gate := make(chan struct{})
	fn := func(ctx context.Context) (int, error) { <-gate; return 1, ctx.Err() }
	short, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	first := make(chan error, 1)
	go func() { _, err := g.Do(short, "k", fn); first <- err }()
	if err := <-first; !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("first caller: %v", err)
	}
	close(gate)
	if v, err := g.Do(context.Background(), "k", fn); v != 1 || err != nil {
		t.Errorf("second caller: %d, %v", v, err)
	}
}

func TestPanicBecomesAnError(t *testing.T) {
	var g Group[int]
	if _, err := g.Do(context.Background(), "k", func(context.Context) (int, error) { panic("boom") }); err == nil {
		t.Error("no error after a panic")
	}
}

func TestMemoRefreshesOnceAndServesOldMeanwhile(t *testing.T) {
	var c Memo[int32]
	var loads atomic.Int32
	load := func(context.Context) (int32, error) { time.Sleep(5 * time.Millisecond); return loads.Add(1), nil }
	ttl := 60 * time.Millisecond
	get := func() int32 {
		v, err := c.Get(context.Background(), "k", ttl, load)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if get() != 1 || get() != 1 {
		t.Fatal("second read was not cached")
	}
	time.Sleep(ttl + 5*time.Millisecond)
	for range 100 {
		if v := get(); v != 1 {
			t.Fatalf("stale read = %d, want the old value at once", v)
		}
	}
	time.Sleep(20 * time.Millisecond)
	if v := get(); v != 2 || loads.Load() != 2 {
		t.Errorf("after refresh: value %d, loads %d, want 2 and 2", v, loads.Load())
	}
	c.Reset()
	if v := get(); v != 3 {
		t.Errorf("after Reset: %d, want a new load", v)
	}
}

func TestMemoIsBounded(t *testing.T) {
	c := Memo[int]{Max: 10}
	for i := range 100 {
		_, _ = c.Get(context.Background(), string(rune('a'+i)), time.Hour, func(context.Context) (int, error) { return i, nil })
	}
	if len(c.m) > 10 {
		t.Errorf("%d entries, want at most 10", len(c.m))
	}
}
