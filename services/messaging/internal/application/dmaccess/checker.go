// Package dmaccess authorizes direct conversations (GL-ADR-031) and routes
// every other channel to Community. It wraps the Community checkers, so all
// channel-scoped use cases (history, send, edit, delete, reactions, read
// cursors) serve DMs unchanged:
//
//   - only the two participants see a conversation; anyone else gets the same
//     "not allowed" as an unknown channel (404 upstream);
//   - a DM grants reading, writing, reactions, files and threads (see
//     dmPerms; MENTION_EVERYONE is harmless: DMs store no mentions); never
//     moderation. Pins are granted by the pin use case to both participants;
//   - every write additionally asks Identity (blocks both ways, allow_dm,
//     account status). Identity down → error (fail closed), never "allowed".
//
// Caches: participants are immutable, so a conversation is cached for 10
// minutes; ids that are not conversations are cached too (community channels
// never become DMs). Identity decisions are cached 5 seconds, so a new block
// stops sends within 5s.
package dmaccess

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// ErrUnavailable means Identity could not decide a DM send (maps to 503).
var ErrUnavailable = apperrors.ErrUnavailable

const (
	convTTL      = 10 * time.Minute
	decisionTTL  = 5 * time.Second
	maxCacheSize = 50_000
)

// dmPerms: what either participant may do. Writing (messages, files, thread
// replies, new threads) also needs Identity's OK; reading never does.
// Moderation (MANAGE_*) is never granted: nobody deletes the other's messages.
var dmPerms = map[string]bool{
	"VIEW_CHANNEL": true, "READ_HISTORY": true, "SEND_MESSAGES": true, "ADD_REACTIONS": true,
	"MENTION_EVERYONE": true, "ATTACH_FILES": true, "CREATE_THREADS": true, "SEND_IN_THREADS": true,
}

// dmWrites need the DM rule (blocks, allow_dm) on top of being a participant.
var dmWrites = map[string]bool{"SEND_MESSAGES": true, "ATTACH_FILES": true, "CREATE_THREADS": true, "SEND_IN_THREADS": true}

type convEntry struct {
	conv    ports.Conversation
	isDM    bool
	expires time.Time
}

type decisionEntry struct {
	reason  string
	expires time.Time
}

// Checker implements ports.AuthzChecker and ports.AuthzBatchChecker.
type Checker struct {
	Community      ports.AuthzChecker
	CommunityBatch ports.AuthzBatchChecker
	DMs            ports.DirectRepository
	Eligibility    ports.DMEligibility
	Now            func() time.Time

	mu        sync.Mutex
	convs     map[uuid.UUID]convEntry
	decisions map[[2]uuid.UUID]decisionEntry
}

func (c *Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Conversation returns the DM behind channelID (ok=false for a community channel).
func (c *Checker) Conversation(ctx context.Context, channelID uuid.UUID) (ports.Conversation, bool, error) {
	now := c.now()
	c.mu.Lock()
	if e, hit := c.convs[channelID]; hit && now.Before(e.expires) {
		c.mu.Unlock()
		return e.conv, e.isDM, nil
	}
	c.mu.Unlock()
	conv, err := c.DMs.Get(ctx, channelID)
	isDM := err == nil
	if err != nil && !errors.Is(err, ports.ErrConversationNotFound) {
		return ports.Conversation{}, false, err
	}
	c.remember(channelID, convEntry{conv: conv, isDM: isDM, expires: now.Add(convTTL)})
	return conv, isDM, nil
}

// Remember seeds the cache with a conversation just opened or loaded.
func (c *Checker) Remember(conv ports.Conversation) {
	c.remember(conv.ID, convEntry{conv: conv, isDM: true, expires: c.now().Add(convTTL)})
}

func (c *Checker) remember(id uuid.UUID, e convEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.convs == nil || len(c.convs) >= maxCacheSize {
		c.convs = make(map[uuid.UUID]convEntry, 1024)
	}
	c.convs[id] = e
}

// SendReason asks Identity (cached 5s) whether sender may write to recipient.
func (c *Checker) SendReason(ctx context.Context, sender, recipient uuid.UUID) (string, error) {
	key := [2]uuid.UUID{sender, recipient}
	now := c.now()
	c.mu.Lock()
	if e, hit := c.decisions[key]; hit && now.Before(e.expires) {
		c.mu.Unlock()
		return e.reason, nil
	}
	c.mu.Unlock()
	if c.Eligibility == nil {
		return "", ErrUnavailable
	}
	reason, _, err := c.Eligibility.DMEligibility(ctx, sender, recipient)
	if err != nil {
		return "", ErrUnavailable
	}
	c.mu.Lock()
	if c.decisions == nil || len(c.decisions) >= maxCacheSize {
		c.decisions = make(map[[2]uuid.UUID]decisionEntry, 1024)
	}
	c.decisions[key] = decisionEntry{reason: reason, expires: now.Add(decisionTTL)}
	c.mu.Unlock()
	return reason, nil
}

// Check implements ports.AuthzChecker.
func (c *Checker) Check(ctx context.Context, userID, channelID uuid.UUID, need []string) (ports.AuthzResult, error) {
	conv, isDM, err := c.Conversation(ctx, channelID)
	if err != nil {
		return ports.AuthzResult{}, err
	}
	if !isDM {
		return c.Community.Check(ctx, userID, channelID, need)
	}
	if !conv.Involves(userID) {
		return ports.AuthzResult{Allowed: false}, nil
	}
	res := ports.AuthzResult{DirectConversationID: conv.ID, PeerUserID: conv.Peer(userID), ChannelType: "DM", ChannelState: "ACTIVE"}
	sending := false
	for _, p := range need {
		if !dmPerms[p] {
			return res, nil // Allowed=false: moderation, threads, pins, files
		}
		sending = sending || dmWrites[p]
	}
	if sending {
		reason, err := c.SendReason(ctx, userID, res.PeerUserID)
		if err != nil {
			return ports.AuthzResult{}, err
		}
		if reason != "OK" {
			res.DenyReason = reason
			return res, nil
		}
	}
	res.Allowed = true
	return res, nil
}

// CheckBatch implements ports.AuthzBatchChecker: conversations are answered
// locally (one GetMany for uncached ids), the rest go to Community #58.
func (c *Checker) CheckBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID, need []string) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(channelIDs))
	now := c.now()
	var unknown, community []uuid.UUID
	c.mu.Lock()
	for _, id := range channelIDs {
		if e, hit := c.convs[id]; hit && now.Before(e.expires) {
			if e.isDM {
				out[id] = e.conv.Involves(userID) && allDM(need)
			} else {
				community = append(community, id)
			}
			continue
		}
		unknown = append(unknown, id)
	}
	c.mu.Unlock()
	if len(unknown) > 0 {
		found, err := c.DMs.GetMany(ctx, unknown)
		if err != nil {
			return nil, err
		}
		for _, id := range unknown {
			conv, isDM := found[id]
			c.remember(id, convEntry{conv: conv, isDM: isDM, expires: now.Add(convTTL)})
			if isDM {
				out[id] = conv.Involves(userID) && allDM(need)
			} else {
				community = append(community, id)
			}
		}
	}
	if len(community) > 0 {
		allowed, err := c.CommunityBatch.CheckBatch(ctx, userID, community, need)
		if err != nil {
			return nil, err
		}
		for id, ok := range allowed {
			out[id] = ok
		}
	}
	return out, nil
}

func allDM(need []string) bool {
	for _, p := range need {
		if !dmPerms[p] || dmWrites[p] {
			return false
		}
	}
	return true
}
