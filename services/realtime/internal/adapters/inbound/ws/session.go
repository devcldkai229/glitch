// Package ws runs protocol v1 over one coder/websocket connection: a reader
// goroutine that handles client ops and a single writer that owns the socket.
package ws

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/coder/websocket"
	"github.com/devcldkai229/glitch/services/realtime/internal/hub"
	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
	"github.com/google/uuid"
)

const (
	writeTimeout = 10 * time.Second
	authzTimeout = 5 * time.Second
	writeBurst   = 32 // frames written per wake-up before checking resyncs
)

// Session wires one connection to the hub.
type Session struct {
	Conn        *websocket.Conn
	Client      *hub.Client
	Hub         *hub.Hub
	Authz       ports.Authorizer
	TokenExp    time.Time
	MaxSubs     int
	Heartbeat   time.Duration
	IdleTimeout time.Duration
}

// Run blocks until the connection ends, then releases every subscription.
func (s *Session) Run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	c := s.Client
	c.Enqueue(protocol.Hello(c.ID, int(s.Heartbeat/time.Millisecond), s.MaxSubs))
	// No reauth in v1: the session ends with the token it was opened with.
	expiry := time.AfterFunc(time.Until(s.TokenExp), func() {
		c.Kill(protocol.CloseTokenExpired, "token expired")
	})
	defer expiry.Stop()

	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		s.writeLoop(ctx)
	}()

	s.readLoop(ctx)
	c.Kill(int(websocket.StatusNormalClosure), "")
	<-writerDone

	uctx, ucancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer ucancel()
	s.Hub.Unregister(uctx, c)
}

func (s *Session) writeLoop(ctx context.Context) {
	c := s.Client
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.Dead():
			code, reason := c.CloseStatus()
			_ = s.Conn.Close(websocket.StatusCode(code), reason)
			return
		case f := <-c.Send():
			if !s.write(ctx, f) {
				return
			}
			for i := 1; i < writeBurst; i++ {
				select {
				case f = <-c.Send():
					if !s.write(ctx, f) {
						return
					}
					continue
				default:
				}
				break
			}
		case <-c.Kick():
		}
		for _, id := range c.TakeResync() {
			if !s.write(ctx, protocol.Resync(id)) {
				return
			}
		}
		if c.TakeUserResync() && !s.write(ctx, protocol.ResyncUser()) {
			return
		}
	}
}

func (s *Session) write(ctx context.Context, frame []byte) bool {
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	if err := s.Conn.Write(wctx, websocket.MessageText, frame); err != nil {
		s.Client.Kill(int(websocket.StatusGoingAway), "write failed")
		return false
	}
	return true
}

func (s *Session) readLoop(ctx context.Context) {
	for {
		// Silence longer than IdleTimeout closes the connection (heartbeat is 30s).
		rctx, cancel := context.WithTimeout(ctx, s.IdleTimeout)
		typ, data, err := s.Conn.Read(rctx)
		cancel()
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			s.Client.Enqueue(protocol.Error(protocol.ErrBadFrame, ""))
			continue
		}
		var in protocol.Inbound
		if err := json.Unmarshal(data, &in); err != nil {
			s.Client.Enqueue(protocol.Error(protocol.ErrBadFrame, ""))
			continue
		}
		switch in.Op {
		case protocol.OpPing:
			s.Client.Enqueue(protocol.Encode(protocol.OpPong, struct{}{}, in.Ref))
		case protocol.OpSub:
			s.handleSub(ctx, in)
		case protocol.OpUnsub:
			s.handleUnsub(ctx, in)
		default:
			s.Client.Enqueue(protocol.Error(protocol.ErrUnknownOp, in.Ref))
		}
	}
}

func parseIDs(raw json.RawMessage) ([]uuid.UUID, bool) {
	var d protocol.ChannelIDs
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, false
	}
	seen := make(map[uuid.UUID]struct{}, len(d.ChannelIDs))
	out := make([]uuid.UUID, 0, len(d.ChannelIDs))
	for _, s := range d.ChannelIDs {
		id, err := uuid.Parse(s)
		if err != nil || id == uuid.Nil {
			return nil, false
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out, true
}

// handleSub authorizes only channels not yet subscribed, with one Community call
// (cache first). Denied channels are reported without a reason (FR-019).
func (s *Session) handleSub(ctx context.Context, in protocol.Inbound) {
	c := s.Client
	ids, ok := parseIDs(in.D)
	if !ok {
		c.Enqueue(protocol.Error(protocol.ErrInvalidChanID, in.Ref))
		return
	}
	okIDs := make([]string, 0, len(ids))
	var fresh []uuid.UUID
	for _, id := range ids {
		if c.Subscribed(id) {
			okIDs = append(okIDs, id.String())
		} else {
			fresh = append(fresh, id)
		}
	}
	if c.SubCount()+len(fresh) > s.MaxSubs {
		c.Enqueue(protocol.Error(protocol.ErrTooManySubs, in.Ref))
		return
	}
	denied := make([]string, 0)
	if len(fresh) > 0 {
		actx, cancel := context.WithTimeout(ctx, authzTimeout)
		allowed, err := s.Authz.CheckBatch(actx, c.UserID, fresh)
		cancel()
		if err != nil {
			log.Printf("realtime: authz check-batch: %v", err)
			c.Enqueue(protocol.Error(protocol.ErrAuthzDown, in.Ref))
			return
		}
		grant := make([]uuid.UUID, 0, len(fresh))
		for _, id := range fresh {
			if allowed[id] {
				grant = append(grant, id)
			} else {
				denied = append(denied, id.String())
			}
		}
		if err := s.Hub.Subscribe(ctx, c, grant); err != nil {
			log.Printf("realtime: broker subscribe: %v", err)
			c.Enqueue(protocol.Error(protocol.ErrBrokerDown, in.Ref))
			return
		}
		for _, id := range grant {
			okIDs = append(okIDs, id.String())
		}
	}
	c.Enqueue(protocol.Encode(protocol.OpSubOK, map[string][]string{"ok": okIDs, "denied": denied}, in.Ref))
}

func (s *Session) handleUnsub(ctx context.Context, in protocol.Inbound) {
	ids, ok := parseIDs(in.D)
	if !ok {
		s.Client.Enqueue(protocol.Error(protocol.ErrInvalidChanID, in.Ref))
		return
	}
	if err := s.Hub.Unsubscribe(ctx, s.Client, ids); err != nil {
		log.Printf("realtime: broker unsubscribe: %v", err)
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	s.Client.Enqueue(protocol.Encode(protocol.OpUnsubOK, map[string][]string{"channel_ids": out}, in.Ref))
}
