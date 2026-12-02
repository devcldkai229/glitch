// Package redisx holds Realtime's Redis adapters: one-time tickets and the
// node's single Pub/Sub connection (event-backbone §5).
package redisx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/devcldkai229/glitch/services/realtime/internal/domain/ticket"
	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
	"github.com/redis/go-redis/v9"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Open parses the URL and pings within 3s (fail fast at startup).
func Open(ctx context.Context, url string) (*redis.Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("redis: parse url: %w", err)
	}
	client := redis.NewClient(opts)
	pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := client.Ping(pctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("redis: ping: %w", err)
	}
	return client, nil
}

const ticketPrefix = "rt:ticket:"

// TicketStore implements ports.TicketStore: SET NX EX on issue, GETDEL on redeem (single use).
type TicketStore struct {
	Client *redis.Client
}

var _ ports.TicketStore = (*TicketStore)(nil)

// Issue stores the ticket under its hash for ttl.
func (s *TicketStore) Issue(ctx context.Context, hash string, t ticket.Ticket, ttl time.Duration) error {
	val, err := json.Marshal(t)
	if err != nil {
		return err
	}
	ok, err := s.Client.SetNX(ctx, ticketPrefix+hash, val, ttl).Result()
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("redis: ticket hash collision")
	}
	return nil
}

// Redeem atomically reads and deletes the ticket.
func (s *TicketStore) Redeem(ctx context.Context, hash string) (ticket.Ticket, error) {
	raw, err := s.Client.GetDel(ctx, ticketPrefix+hash).Bytes()
	if errors.Is(err, redis.Nil) {
		return ticket.Ticket{}, ports.ErrTicketNotFound
	}
	if err != nil {
		return ticket.Ticket{}, fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	var t ticket.Ticket
	if err := json.Unmarshal(raw, &t); err != nil {
		return ticket.Ticket{}, ports.ErrTicketNotFound
	}
	return t, nil
}

// PubSub implements ports.PubSub over one dedicated go-redis PubSub connection.
type PubSub struct {
	ps *redis.PubSub
}

var _ ports.PubSub = (*PubSub)(nil)

// NewPubSub opens the subscribe connection with no channels yet.
func NewPubSub(ctx context.Context, client *redis.Client) *PubSub {
	return &PubSub{ps: client.Subscribe(ctx)}
}

// Subscribe writes SUBSCRIBE for the channels (confirmation arrives on Run's loop).
func (p *PubSub) Subscribe(ctx context.Context, channels ...string) error {
	if err := p.ps.Subscribe(ctx, channels...); err != nil {
		return fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	return nil
}

// Unsubscribe writes UNSUBSCRIBE for the channels.
func (p *PubSub) Unsubscribe(ctx context.Context, channels ...string) error {
	if err := p.ps.Unsubscribe(ctx, channels...); err != nil {
		return fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	return nil
}

// Close closes the subscribe connection.
func (p *PubSub) Close() error { return p.ps.Close() }

// healthInterval bounds how long a dead connection goes unnoticed.
const healthInterval = 15 * time.Second

// Run delivers messages to sink until ctx ends. go-redis reconnects and
// re-subscribes on the next receive after a failure; because messages published
// meanwhile are lost, the first successful receive after a failure triggers
// sink.ResyncAll() (realtime-api-plan §4.3).
func (p *PubSub) Run(ctx context.Context, sink ports.Sink) {
	lost := false
	backoff := 100 * time.Millisecond
	for {
		msg, err := p.ps.ReceiveTimeout(ctx, healthInterval)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			var nerr net.Error
			if errors.As(err, &nerr) && nerr.Timeout() {
				// Idle: probe the connection; a failed PING marks it lost.
				if perr := p.ps.Ping(ctx); perr != nil && ctx.Err() == nil {
					lost = true
				}
				continue
			}
			if !lost {
				obs.Logf(ctx, "realtime: redis pubsub receive: %v", err)
			}
			lost = true
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 2*time.Second)
			continue
		}
		backoff = 100 * time.Millisecond
		if lost {
			lost = false
			obs.Logf(ctx, "realtime: redis pubsub restored; resyncing subscribed channels")
			sink.ResyncAll()
		}
		if m, ok := msg.(*redis.Message); ok {
			sink.Dispatch(m.Channel, []byte(m.Payload))
		}
	}
}
