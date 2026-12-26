// Package ws runs protocol v1 over one coder/websocket connection: a reader
// goroutine that handles client ops and a single writer that owns the socket.
package ws

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/devcldkai229/glitch/services/realtime/internal/domain/ticket"
	"github.com/devcldkai229/glitch/services/realtime/internal/hub"
	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

const (
	writeTimeout = 10 * time.Second
	authzTimeout = 5 * time.Second
	writeBurst   = 32 // frames written per wake-up before checking resyncs
	// MaxCommunities bounds community streams per connection (the client
	// follows the community on screen, not its whole rail).
	MaxCommunities = 10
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
	// Tickets redeems reauth tickets (nil = no reauth: the session ends at TokenExp).
	Tickets ports.TicketStore
	// Presence counts live connections; Ephemeral publishes typing. Optional.
	Presence  ports.Presence
	Ephemeral ports.Ephemeral
	Now       func() time.Time
	// ReauthLead overrides DefaultReauthLead (tests).
	ReauthLead time.Duration
	// Recheck re-authorizes every subscription (Revalidator.Recheck). It runs
	// every RecheckEvery and after each successful reauth. Nil = off.
	Recheck      func(c *hub.Client)
	RecheckEvery time.Duration

	expMu      sync.Mutex
	reauthWarn *time.Timer
	expiry     *time.Timer
	typedAt    map[uuid.UUID]time.Time
}

// DefaultReauthLead is how long before expiry the client is asked for a new ticket.
const DefaultReauthLead = 60 * time.Second

// TypingInterval throttles typing per (connection, channel); clients hide
// the indicator after about twice this.
const TypingInterval = 3 * time.Second

func (s *Session) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// armExpiry (re)schedules reauth_required at exp-ReauthLead and the close
// at exp. Called at start and after every successful reauth.
func (s *Session) armExpiry(exp time.Time) {
	s.expMu.Lock()
	defer s.expMu.Unlock()
	if s.reauthWarn != nil {
		s.reauthWarn.Stop()
	}
	if s.expiry != nil {
		s.expiry.Stop()
	}
	c := s.Client
	if s.Tickets != nil {
		lead := s.ReauthLead
		if lead <= 0 {
			lead = DefaultReauthLead
		}
		warnIn := time.Until(exp.Add(-lead))
		if warnIn < 0 {
			warnIn = 0
		}
		deadline := exp.UTC().Format(time.RFC3339)
		s.reauthWarn = time.AfterFunc(warnIn, func() {
			c.Enqueue(protocol.Encode(protocol.OpReauthRequired, map[string]string{"deadline": deadline}, ""))
		})
	}
	s.expiry = time.AfterFunc(time.Until(exp), func() {
		c.Kill(protocol.CloseTokenExpired, "token expired")
	})
}

func (s *Session) stopExpiry() {
	s.expMu.Lock()
	defer s.expMu.Unlock()
	if s.reauthWarn != nil {
		s.reauthWarn.Stop()
	}
	if s.expiry != nil {
		s.expiry.Stop()
	}
}

// Run blocks until the connection ends, then releases every subscription.
func (s *Session) Run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	c := s.Client
	c.Enqueue(protocol.Hello(c.ID, int(s.Heartbeat/time.Millisecond), s.MaxSubs))
	s.armExpiry(s.TokenExp)
	defer s.stopExpiry()
	if s.Presence != nil {
		if err := s.Presence.Connect(ctx, c.UserID); err != nil {
			obs.Logf(ctx, "realtime: presence connect: %v", err)
		}
		go s.refreshPresence(ctx)
		defer func() {
			pctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = s.Presence.Disconnect(pctx, c.UserID)
		}()
	}

	if s.Recheck != nil && s.RecheckEvery > 0 {
		go s.recheckLoop(ctx)
	}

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
		for _, id := range c.TakeCommunityResync() {
			if !s.write(ctx, protocol.ResyncCommunity(id)) {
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
		case protocol.OpReauth:
			s.handleReauth(ctx, in)
		case protocol.OpTyping:
			s.handleTyping(ctx, in)
		default:
			s.Client.Enqueue(protocol.Error(protocol.ErrUnknownOp, in.Ref))
		}
	}
}

func parseIDs(raw json.RawMessage) ([]uuid.UUID, bool) {
	channels, _, ok := parseSubIDs(raw)
	return channels, ok
}

// parseSubIDs decodes channel_ids and community_ids (deduplicated).
func parseSubIDs(raw json.RawMessage) (channels, communities []uuid.UUID, ok bool) {
	var d protocol.ChannelIDs
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, nil, false
	}
	parse := func(in []string) ([]uuid.UUID, bool) {
		seen := make(map[uuid.UUID]struct{}, len(in))
		out := make([]uuid.UUID, 0, len(in))
		for _, s := range in {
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
	if channels, ok = parse(d.ChannelIDs); !ok {
		return nil, nil, false
	}
	if communities, ok = parse(d.CommunityIDs); !ok {
		return nil, nil, false
	}
	return channels, communities, true
}

// handleSub authorizes only channels not yet subscribed, with one Community call
// (cache first). Denied channels are reported without a reason (FR-019).
func (s *Session) handleSub(ctx context.Context, in protocol.Inbound) {
	c := s.Client
	ids, comms, ok := parseSubIDs(in.D)
	if !ok {
		c.Enqueue(protocol.Error(protocol.ErrInvalidChanID, in.Ref))
		return
	}
	okComms, deniedComms, done := s.subCommunities(ctx, in.Ref, comms)
	if done {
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
			obs.Logf(ctx, "realtime: authz check-batch: %v", err)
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
			obs.Logf(ctx, "realtime: broker subscribe: %v", err)
			c.Enqueue(protocol.Error(protocol.ErrBrokerDown, in.Ref))
			return
		}
		for _, id := range grant {
			okIDs = append(okIDs, id.String())
		}
	}
	c.Enqueue(protocol.Encode(protocol.OpSubOK, map[string][]string{"ok": okIDs, "denied": denied,
		"communities_ok": okComms, "communities_denied": deniedComms}, in.Ref))
}

// subCommunities authorizes community streams with Community #65 (active
// member). done=true means an error frame was already sent.
func (s *Session) subCommunities(ctx context.Context, ref string, ids []uuid.UUID) (ok, denied []string, done bool) {
	c := s.Client
	ok, denied = []string{}, []string{}
	var fresh []uuid.UUID
	for _, id := range ids {
		if c.InCommunity(id) {
			ok = append(ok, id.String())
		} else {
			fresh = append(fresh, id)
		}
	}
	if c.CommunityCount()+len(fresh) > MaxCommunities {
		c.Enqueue(protocol.Error(protocol.ErrTooManySubs, ref))
		return nil, nil, true
	}
	grant := make([]uuid.UUID, 0, len(fresh))
	for _, id := range fresh {
		actx, cancel := context.WithTimeout(ctx, authzTimeout)
		member, err := s.Authz.CommunityMember(actx, c.UserID, id)
		cancel()
		if err != nil {
			obs.Logf(ctx, "realtime: authz community-check: %v", err)
			c.Enqueue(protocol.Error(protocol.ErrAuthzDown, ref))
			return nil, nil, true
		}
		if member {
			grant = append(grant, id)
		} else {
			denied = append(denied, id.String())
		}
	}
	if err := s.Hub.SubscribeCommunities(ctx, c, grant); err != nil {
		obs.Logf(ctx, "realtime: broker subscribe community: %v", err)
		c.Enqueue(protocol.Error(protocol.ErrBrokerDown, ref))
		return nil, nil, true
	}
	for _, id := range grant {
		ok = append(ok, id.String())
	}
	return ok, denied, false
}

func (s *Session) handleUnsub(ctx context.Context, in protocol.Inbound) {
	ids, comms, ok := parseSubIDs(in.D)
	if !ok {
		s.Client.Enqueue(protocol.Error(protocol.ErrInvalidChanID, in.Ref))
		return
	}
	if err := s.Hub.Unsubscribe(ctx, s.Client, ids); err != nil {
		obs.Logf(ctx, "realtime: broker unsubscribe: %v", err)
	}
	if err := s.Hub.UnsubscribeCommunities(ctx, s.Client, comms); err != nil {
		obs.Logf(ctx, "realtime: broker unsubscribe community: %v", err)
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	s.Client.Enqueue(protocol.Encode(protocol.OpUnsubOK, map[string][]string{"channel_ids": out}, in.Ref))
}

// recheckLoop re-authorizes the subscriptions every RecheckEvery until the
// connection ends.
func (s *Session) recheckLoop(ctx context.Context) {
	t := time.NewTicker(s.RecheckEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.Client.Dead():
			return
		case <-t.C:
			s.Recheck(s.Client)
		}
	}
}

func (s *Session) refreshPresence(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Presence.Refresh(ctx, s.Client.UserID); err != nil && ctx.Err() == nil {
				obs.Logf(ctx, "realtime: presence refresh: %v", err)
			}
		}
	}
}

// handleReauth swaps in the expiry of a fresh ticket. The ticket must belong
// to the same user; a failure keeps the old deadline (the client retries or
// the connection closes at expiry with 4401).
func (s *Session) handleReauth(ctx context.Context, in protocol.Inbound) {
	c := s.Client
	if s.Tickets == nil {
		c.Enqueue(protocol.Error(protocol.ErrUnknownOp, in.Ref))
		return
	}
	var d struct {
		Ticket string `json:"ticket"`
	}
	if err := json.Unmarshal(in.D, &d); err != nil || ticket.Validate(d.Ticket) != nil {
		c.Enqueue(protocol.Error(protocol.ErrReauthFailed, in.Ref))
		return
	}
	actx, cancel := context.WithTimeout(ctx, authzTimeout)
	t, err := s.Tickets.Redeem(actx, ticket.Hash(d.Ticket))
	cancel()
	if err != nil || t.UserID != c.UserID || !t.TokenExp.After(s.now()) {
		c.Enqueue(protocol.Error(protocol.ErrReauthFailed, in.Ref))
		return
	}
	s.armExpiry(t.TokenExp)
	if s.Recheck != nil {
		// A fresh ticket proves the account still signs in, not that it may
		// still read every stream: check them again.
		s.Recheck(c)
	}
	c.Enqueue(protocol.Encode(protocol.OpReauthOK, map[string]string{"expires_at": t.TokenExp.UTC().Format(time.RFC3339)}, in.Ref))
}

// handleTyping publishes an ephemeral typing event to a channel this
// connection is subscribed to (subscription = read access already checked).
func (s *Session) handleTyping(ctx context.Context, in protocol.Inbound) {
	c := s.Client
	var d struct {
		ChannelID string `json:"channel_id"`
	}
	if err := json.Unmarshal(in.D, &d); err != nil {
		c.Enqueue(protocol.Error(protocol.ErrBadFrame, in.Ref))
		return
	}
	id, err := uuid.Parse(d.ChannelID)
	if err != nil || id == uuid.Nil {
		c.Enqueue(protocol.Error(protocol.ErrInvalidChanID, in.Ref))
		return
	}
	if !c.Subscribed(id) {
		c.Enqueue(protocol.Error(protocol.ErrNotSubscribed, in.Ref))
		return
	}
	if s.Ephemeral == nil {
		return
	}
	now := s.now()
	if s.typedAt == nil {
		s.typedAt = map[uuid.UUID]time.Time{}
	}
	if last, ok := s.typedAt[id]; ok && now.Sub(last) < TypingInterval {
		return // throttled silently
	}
	s.typedAt[id] = now
	if err := s.Ephemeral.PublishTyping(ctx, id, c.UserID); err != nil {
		obs.Logf(ctx, "realtime: typing publish: %v", err)
	}
}
