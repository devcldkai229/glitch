package obs

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestBreakerClientTripsOn5xxAndFailsFast(t *testing.T) {
	var hits atomic.Int32
	code := atomic.Int32{}
	code.Store(http.StatusServiceUnavailable)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(int(code.Load()))
	}))
	defer srv.Close()
	c := BreakerClient(time.Second, NewBreaker("test", "dep-5xx"))

	for i := 0; i < 5; i++ {
		res, err := c.Get(srv.URL)
		if err != nil {
			t.Fatalf("call %d: want the 503 response, got %v", i, err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("call %d: status %d", i, res.StatusCode)
		}
	}
	_, err := c.Get(srv.URL)
	if !errors.Is(err, ErrOpen) {
		t.Fatalf("after 5 failures want ErrOpen, got %v", err)
	}
	if hits.Load() != 5 {
		t.Fatalf("open breaker must not send: %d hits", hits.Load())
	}
}

func TestBreakerClientTreats4xxAsAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	c := BreakerClient(time.Second, NewBreaker("test", "dep-4xx"))
	for i := 0; i < 10; i++ {
		res, err := c.Get(srv.URL)
		if err != nil {
			t.Fatalf("call %d: 404 must not trip the breaker: %v", i, err)
		}
		_ = res.Body.Close()
	}
}

func TestBreakerClientTripsOnTransportErrors(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // connection refused from now on
	c := BreakerClient(time.Second, NewBreaker("test", "dep-down"))
	for i := 0; i < 5; i++ {
		if _, err := c.Get(url); err == nil || errors.Is(err, ErrOpen) {
			t.Fatalf("call %d: want a dial error, got %v", i, err)
		}
	}
	if _, err := c.Get(url); !errors.Is(err, ErrOpen) {
		t.Fatalf("want ErrOpen, got %v", err)
	}
}
