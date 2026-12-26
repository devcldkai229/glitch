// Package pushdispatch sends the MOBILE_PUSH deliveries through Expo and
// reads the receipts (GL-ADR-069, contracts/notification-push.md).
//
// A delivery is leased (FOR UPDATE SKIP LOCKED, next_attempt_at moved past
// the lease) before the send, so several workers are safe and a crash only
// delays a push. No transaction is held across the Expo call. Pushes carry
// generic text only.
package pushdispatch

import (
	"context"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/domain/push"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
)

// Batch and lease sizes.
const (
	ClaimLimit = 100
	Lease      = 2 * time.Minute
	// sendBudget stops sending well before the lease ends, so the outcomes
	// are written while this worker still holds the rows. Unsent messages
	// count as a retry.
	sendBudget = Lease - 30*time.Second
	// MaxMessages is Expo's batch limit.
	MaxMessages = 100
)

// Result labels for the push metric (bounded).
const (
	ResultOK         = "ok"
	ResultRetry      = "retry"
	ResultFailed     = "failed"
	ResultSkipped    = "skipped"
	ResultDeviceGone = "device_gone"
)

// Counter receives one count per result (nil = no metrics).
type Counter func(result string, n int)

// Dispatcher holds the ports.
type Dispatcher struct {
	Store  ports.PushStore
	Sender ports.PushSender
	Now    func() time.Time
	Count  Counter
}

func (d *Dispatcher) now() time.Time {
	if d.Now != nil {
		return d.Now().UTC()
	}
	return time.Now().UTC()
}

func (d *Dispatcher) count(result string, n int) {
	if d.Count != nil && n > 0 {
		d.Count(result, n)
	}
}

type sent struct {
	job    int
	device uuid.UUID
}

// RunOnce claims one batch, sends it and writes the outcomes. It returns
// how many deliveries it handled (0 = nothing due).
func (d *Dispatcher) RunOnce(ctx context.Context) (int, error) {
	now := d.now()
	jobs, err := d.Store.ClaimPushes(ctx, now, Lease, ClaimLimit, push.MaxAttempts)
	if err != nil {
		return 0, fmt.Errorf("pushdispatch: claim: %w", err)
	}
	if len(jobs) == 0 {
		return 0, nil
	}

	outcomes := make([]ports.PushOutcome, len(jobs))
	var msgs []ports.PushMessage
	var refs []sent
	for i, j := range jobs {
		outcomes[i] = ports.PushOutcome{DeliveryID: j.DeliveryID, Attempt: j.Attempt}
		if j.Skip || len(j.Targets) == 0 {
			// Read, cancelled, or every device gone meanwhile: nothing to send.
			outcomes[i].State, outcomes[i].ErrorCode = ports.PushFailed, "SKIPPED"
			d.count(ResultSkipped, 1)
			continue
		}
		for _, t := range j.Targets {
			msgs = append(msgs, ports.PushMessage{
				To: t.Token, Title: push.Title, Body: push.Body(j.Type, t.Locale), DeviceID: t.DeviceID,
				Data: map[string]string{"notification_id": j.NotificationID.String(), "type": string(j.Type)},
			})
			refs = append(refs, sent{job: i, device: t.DeviceID})
		}
	}

	// Per job: did any device accept, did any fail for a transient reason.
	okAny := make([]bool, len(jobs))
	retryAny := make([]bool, len(jobs))
	var gone []uuid.UUID
	sendCtx, cancel := context.WithTimeout(ctx, sendBudget)
	defer cancel()
	for start := 0; start < len(msgs); start += MaxMessages {
		end := min(start+MaxMessages, len(msgs))
		var results []ports.PushSendResult
		err := sendCtx.Err()
		if err == nil {
			results, err = d.Sender.Send(sendCtx, msgs[start:end])
		}
		if err != nil {
			for _, r := range refs[start:end] {
				retryAny[r.job] = true
			}
			continue
		}
		for k, res := range results {
			r := refs[start+k]
			switch res.Error {
			case "":
				okAny[r.job] = true
				if !push.ValidTicketID(res.TicketID) {
					continue // accepted, but no receipt can be checked
				}
				outcomes[r.job].Tickets = append(outcomes[r.job].Tickets, ports.PushTicket{TicketID: res.TicketID, DeviceID: r.device})
			case "DeviceNotRegistered":
				gone = append(gone, r.device)
			case "MessageRateExceeded", "error":
				retryAny[r.job] = true
			default:
				// MessageTooBig, InvalidCredentials, MismatchSenderId: retrying
				// will not help this message.
			}
		}
	}

	for i, j := range jobs {
		if outcomes[i].State != "" {
			continue // skipped above
		}
		switch {
		case okAny[i]:
			outcomes[i].State = ports.PushDelivered
			d.count(ResultOK, 1)
		case retryAny[i] && j.Attempt < push.MaxAttempts:
			next := now.Add(push.Backoff(j.Attempt))
			outcomes[i].State, outcomes[i].NextAttemptAt, outcomes[i].ErrorCode = ports.PushRetrying, &next, "RETRY"
			d.count(ResultRetry, 1)
		default:
			outcomes[i].State, outcomes[i].ErrorCode = ports.PushFailed, "FAILED"
			d.count(ResultFailed, 1)
		}
	}

	if len(gone) > 0 {
		if err := d.Store.RemoveDevices(ctx, gone); err != nil {
			return 0, fmt.Errorf("pushdispatch: remove gone devices: %w", err)
		}
		d.count(ResultDeviceGone, len(gone))
	}
	if err := d.Store.CompletePushes(ctx, outcomes, now.Add(push.ReceiptDelay), now); err != nil {
		// The lease expires and the batch is sent again: Expo may show a
		// duplicate, never a lost push. Rows another worker claimed meanwhile
		// are fenced by their attempt number and left alone.
		return 0, fmt.Errorf("pushdispatch: complete: %w", err)
	}
	return len(jobs), nil
}

// CheckReceipts reads due receipts once and disables devices Expo reports
// gone. Tickets Expo no longer knows (receipts expire after a day) are
// dropped. Returns the number of tickets handled.
func (d *Dispatcher) CheckReceipts(ctx context.Context) (int, error) {
	now := d.now()
	tickets, err := d.Store.DueTickets(ctx, now, MaxMessages)
	if err != nil {
		return 0, fmt.Errorf("pushdispatch: due tickets: %w", err)
	}
	if len(tickets) == 0 {
		return 0, nil
	}
	ids := make([]string, len(tickets))
	for i, t := range tickets {
		ids[i] = t.TicketID
	}
	receipts, err := d.Sender.Receipts(ctx, ids)
	if err != nil {
		return 0, fmt.Errorf("pushdispatch: receipts: %w", err)
	}
	var gone []uuid.UUID
	for _, t := range tickets {
		if receipts[t.TicketID] == "DeviceNotRegistered" {
			gone = append(gone, t.DeviceID)
		}
	}
	if err := d.Store.RemoveDevices(ctx, gone); err != nil {
		return 0, fmt.Errorf("pushdispatch: remove gone devices: %w", err)
	}
	d.count(ResultDeviceGone, len(gone))
	if err := d.Store.DeleteTickets(ctx, ids); err != nil {
		return 0, fmt.Errorf("pushdispatch: delete tickets: %w", err)
	}
	return len(tickets), nil
}
