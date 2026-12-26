package integration_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/notification/internal/application/pushdispatch"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/push"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
)

const (
	tokenA = "ExponentPushToken[aaaaaaaaaaaaaaaaaaaaaa]"
	tokenB = "ExponentPushToken[bbbbbbbbbbbbbbbbbbbbbb]"
)

func putDevice(e *env, sub, token string) (int, map[string]any) {
	code, body, _ := e.do(sub, "PUT", "/v1/push-devices",
		fmt.Sprintf(`{"token":%q,"platform":"android","device_label":"Pixel 7","locale":"vi"}`, token))
	return code, body
}

func TestPushDevicesAPI(t *testing.T) {
	e := newEnv(t)

	if code, _, _ := e.do("", "PUT", "/v1/push-devices", `{"token":"`+tokenA+`","platform":"android"}`); code != 401 {
		t.Fatalf("missing token: %d", code)
	}
	if code, _ := putDevice(e, "inactive", tokenA); code != 403 {
		t.Fatalf("inactive account: %d", code)
	}
	if code, _ := putDevice(e, "me", "not-a-token"); code != 400 {
		t.Fatalf("bad token: %d", code)
	}
	code, dev := putDevice(e, "me", tokenA)
	if code != 200 || dev["platform"] != "android" || dev["device_label"] != "Pixel 7" {
		t.Fatalf("register: %d %v", code, dev)
	}
	if _, has := dev["token"]; has {
		t.Fatal("token must never be returned")
	}
	// Idempotent per token.
	if code, again := putDevice(e, "me", tokenA); code != 200 || again["id"] != dev["id"] {
		t.Fatalf("re-register: %d %v", code, again)
	}
	_, list, _ := e.do("me", "GET", "/v1/push-devices", "")
	if items := list["items"].([]any); len(items) != 1 {
		t.Fatalf("list: %v", list)
	}

	// Another user cannot remove my device (404 hides it).
	if code, _, _ := e.do("other", "DELETE", "/v1/push-devices/"+dev["id"].(string), ""); code != 404 {
		t.Fatalf("other user's delete: %d", code)
	}
	// A token in active use is not taken by another account (a token proves
	// nothing about who holds the phone).
	if code, body := putDevice(e, "other", tokenA); code != 409 || body["error"] != "token_in_use" {
		t.Fatalf("takeover of an active token: %d %v", code, body)
	}
	// Unused by its owner for over a day (the phone changed hands without a
	// sign-out): the token moves.
	if _, err := e.db.Exec(`UPDATE notification.push_devices SET last_seen_at = now() - interval '25 hours'`); err != nil {
		t.Fatal(err)
	}
	if code, _ := putDevice(e, "other", tokenA); code != 200 {
		t.Fatalf("move: %d", code)
	}
	_, mine, _ := e.do("me", "GET", "/v1/push-devices", "")
	if items := mine["items"].([]any); len(items) != 0 {
		t.Fatalf("token still listed for the old user: %v", mine)
	}
	if code, _, _ := e.do("other", "DELETE", "/v1/push-devices/"+dev["id"].(string), ""); code != 204 {
		t.Fatalf("owner delete: %d", code)
	}
	if code, _, _ := e.do("other", "DELETE", "/v1/push-devices/"+dev["id"].(string), ""); code != 404 {
		t.Fatalf("second delete: %d", code)
	}
}

func TestPushDeviceCap(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < 12; i++ {
		if code, _ := putDevice(e, "me", fmt.Sprintf("ExponentPushToken[device%016d]", i)); code != 200 {
			t.Fatalf("register %d: %d", i, code)
		}
	}
	// Devices beyond the cap are deleted, so the table stays bounded.
	if n := e.count(`SELECT count(*) FROM notification.push_devices WHERE user_id=$1`, e.me); n != 10 {
		t.Fatalf("rows=%d, want the cap of 10", n)
	}
	if n := e.count(`SELECT count(*) FROM notification.push_devices WHERE expo_token LIKE '%0000000000000000]' OR expo_token LIKE '%0000000000000001]'`); n != 0 {
		t.Fatalf("the oldest devices were kept: %d", n)
	}
}

// Concurrent registrations of one user never pass the cap (advisory lock).
func TestPushDeviceCapConcurrent(t *testing.T) {
	e := newEnv(t)
	var wg sync.WaitGroup
	codes := make([]int, 20)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = putDevice(e, "me", fmt.Sprintf("ExponentPushToken[parallel%016d]", i))
		}()
	}
	wg.Wait()
	for i, c := range codes {
		if c != 200 {
			t.Fatalf("register %d: %d", i, c)
		}
	}
	if n := e.count(`SELECT count(*) FROM notification.push_devices WHERE user_id=$1`, e.me); n != 10 {
		t.Fatalf("rows=%d, want 10", n)
	}
}

type fakeSender struct {
	mu       sync.Mutex
	sent     []ports.PushMessage
	err      error
	receipts map[string]string
}

func (f *fakeSender) Send(_ context.Context, msgs []ports.PushMessage) ([]ports.PushSendResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	out := make([]ports.PushSendResult, len(msgs))
	for i, m := range msgs {
		f.sent = append(f.sent, m)
		out[i] = ports.PushSendResult{TicketID: fmt.Sprintf("ticket-%d", len(f.sent))}
	}
	return out, nil
}

func (f *fakeSender) Receipts(_ context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		out[id] = f.receipts[id]
	}
	return out, nil
}

func TestPushQueuedWithInboxAndDispatched(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if code, _ := putDevice(e, "me", tokenA); code != 200 {
		t.Fatal(code)
	}
	author := uuid.Must(uuid.NewV7())
	// Only "me" has a phone: one MOBILE_PUSH delivery, written with the inbox row.
	e.mention(author, 1, e.me, e.other)
	if n := e.count(`SELECT count(*) FROM notification.notification_deliveries WHERE transport='MOBILE_PUSH'`); n != 1 {
		t.Fatalf("deliveries=%d", n)
	}

	now := time.Now().UTC()
	sender := &fakeSender{}
	d := &pushdispatch.Dispatcher{Store: e.store, Sender: sender, Now: func() time.Time { return now }}
	if n, err := d.RunOnce(ctx); err != nil || n != 1 {
		t.Fatalf("run: %d %v", n, err)
	}
	if len(sender.sent) != 1 || sender.sent[0].To != tokenA {
		t.Fatalf("sent: %+v", sender.sent)
	}
	// Generic text only: the message body ("ping 1") never reaches Expo.
	m := sender.sent[0]
	if strings.Contains(m.Body, "ping") || m.Body != "Bạn được nhắc đến trong một tin nhắn" {
		t.Fatalf("push body leaks or wrong locale: %q", m.Body)
	}
	if n := e.count(`SELECT count(*) FROM notification.notification_deliveries WHERE state='DELIVERED' AND sent_at IS NOT NULL`); n != 1 {
		t.Fatalf("delivered=%d", n)
	}
	if n, _ := d.RunOnce(ctx); n != 0 {
		t.Fatalf("second run claimed %d", n)
	}

	// Receipt says the app was uninstalled: the device and its ticket are deleted.
	sender.receipts = map[string]string{"ticket-1": "DeviceNotRegistered"}
	now = now.Add(20 * time.Minute)
	if n, err := d.CheckReceipts(ctx); err != nil || n != 1 {
		t.Fatalf("receipts: %d %v", n, err)
	}
	if n := e.count(`SELECT count(*) FROM notification.push_devices`); n != 0 {
		t.Fatal("gone device not removed")
	}
	if n := e.count(`SELECT count(*) FROM notification.push_tickets`); n != 0 {
		t.Fatalf("tickets left: %d", n)
	}
	// No device: the next mention queues no push.
	e.mention(author, 2, e.me)
	if n := e.count(`SELECT count(*) FROM notification.notification_deliveries WHERE transport='MOBILE_PUSH'`); n != 1 {
		t.Fatalf("deliveries after device gone=%d", n)
	}
}

func TestPushRetryThenSkipWhenRead(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	putDevice(e, "me", tokenB)
	e.mention(uuid.Must(uuid.NewV7()), 1, e.me)

	now := time.Now().UTC()
	sender := &fakeSender{err: fmt.Errorf("expo down")}
	d := &pushdispatch.Dispatcher{Store: e.store, Sender: sender, Now: func() time.Time { return now }}
	if _, err := d.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM notification.notification_deliveries WHERE state='RETRYING' AND attempt_count=1`); n != 1 {
		t.Fatal("not rescheduled")
	}
	// Read on another device before the retry: nothing is sent.
	if _, err := e.db.Exec(`UPDATE notification.notifications SET read_at = now() WHERE recipient_user_id=$1`, e.me); err != nil {
		t.Fatal(err)
	}
	sender.err = nil
	now = now.Add(time.Minute)
	if n, err := d.RunOnce(ctx); err != nil || n != 1 {
		t.Fatalf("retry run: %d %v", n, err)
	}
	if len(sender.sent) != 0 {
		t.Fatalf("sent a read notification: %+v", sender.sent)
	}
	if n := e.count(`SELECT count(*) FROM notification.notification_deliveries WHERE state='FAILED' AND last_error_code='SKIPPED'`); n != 1 {
		t.Fatal("not skipped")
	}
}

func TestPushClaimSkipLocked(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	putDevice(e, "me", tokenA)
	author := uuid.Must(uuid.NewV7())
	for i := int64(1); i <= 40; i++ {
		e.mention(author, i, e.me)
	}
	now := time.Now().UTC().Add(time.Second)
	var wg sync.WaitGroup
	got := make([][]ports.PushJob, 4)
	for w := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			jobs, err := e.store.ClaimPushes(ctx, now, time.Minute, 15, push.MaxAttempts)
			if err != nil {
				t.Error(err)
			}
			got[w] = jobs
		}()
	}
	wg.Wait()
	seen := map[uuid.UUID]bool{}
	total := 0
	for _, jobs := range got {
		for _, j := range jobs {
			if seen[j.DeliveryID] {
				t.Fatalf("delivery %s claimed twice", j.DeliveryID)
			}
			seen[j.DeliveryID] = true
			total++
		}
	}
	if total != 40 {
		t.Fatalf("claimed %d of 40", total)
	}
}

func TestPushDevicesErased(t *testing.T) {
	e := newEnv(t)
	putDevice(e, "me", tokenA)
	ctx := context.Background()
	for {
		done, err := e.store.EraseUserStep(ctx, e.me, uuid.Must(uuid.NewV7()), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
	}
	if n := e.count(`SELECT count(*) FROM notification.push_devices WHERE user_id=$1`, e.me); n != 0 {
		t.Fatalf("devices left after erasure: %d", n)
	}
}

// A worker whose lease expired cannot overwrite the outcome of the worker that
// claimed the row after it, and its tickets are not kept.
func TestPushLeaseFencing(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	putDevice(e, "me", tokenA)
	e.mention(uuid.Must(uuid.NewV7()), 1, e.me)
	now := time.Now().UTC().Add(time.Second)

	a, err := e.store.ClaimPushes(ctx, now, time.Second, 10, push.MaxAttempts)
	if err != nil || len(a) != 1 || a[0].Attempt != 1 {
		t.Fatalf("claim A: %v %+v", err, a)
	}
	later := now.Add(2 * time.Second) // A's lease is over
	b, err := e.store.ClaimPushes(ctx, later, time.Minute, 10, push.MaxAttempts)
	if err != nil || len(b) != 1 || b[0].Attempt != 2 {
		t.Fatalf("claim B: %v %+v", err, b)
	}
	dev := b[0].Targets[0].DeviceID
	if err := e.store.CompletePushes(ctx, []ports.PushOutcome{{DeliveryID: b[0].DeliveryID, Attempt: 2,
		State: ports.PushDelivered, Tickets: []ports.PushTicket{{TicketID: "ticket-b", DeviceID: dev}}}}, later, later); err != nil {
		t.Fatal(err)
	}
	next := later.Add(time.Minute)
	if err := e.store.CompletePushes(ctx, []ports.PushOutcome{{DeliveryID: a[0].DeliveryID, Attempt: 1,
		State: ports.PushRetrying, NextAttemptAt: &next, ErrorCode: "RETRY",
		Tickets: []ports.PushTicket{{TicketID: "ticket-a", DeviceID: dev}}}}, later, later); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM notification.notification_deliveries WHERE transport='MOBILE_PUSH' AND state='DELIVERED' AND next_attempt_at IS NULL`); n != 1 {
		t.Fatal("the stale worker overwrote the newer outcome")
	}
	if n := e.count(`SELECT count(*) FROM notification.push_tickets WHERE ticket_id='ticket-a'`); n != 0 {
		t.Fatal("the stale worker's ticket was kept")
	}
	if n := e.count(`SELECT count(*) FROM notification.push_tickets WHERE ticket_id='ticket-b'`); n != 1 {
		t.Fatal("the owner's ticket is missing")
	}
}

// A delivery that already used every attempt (its outcome was never written)
// is failed, not sent again.
func TestPushAttemptsExhausted(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	putDevice(e, "me", tokenA)
	e.mention(uuid.Must(uuid.NewV7()), 1, e.me)
	if _, err := e.db.Exec(`UPDATE notification.notification_deliveries SET attempt_count = $1 WHERE transport='MOBILE_PUSH'`, push.MaxAttempts); err != nil {
		t.Fatal(err)
	}
	jobs, err := e.store.ClaimPushes(ctx, time.Now().UTC().Add(time.Second), time.Minute, 10, push.MaxAttempts)
	if err != nil || len(jobs) != 0 {
		t.Fatalf("claimed an exhausted delivery: %v %+v", err, jobs)
	}
	if n := e.count(`SELECT count(*) FROM notification.notification_deliveries WHERE state='FAILED' AND last_error_code='ATTEMPTS'`); n != 1 {
		t.Fatal("exhausted delivery not failed")
	}
}
