package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/expopush"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/push"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
)

func TestPushTokenAndInputRules(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"ExponentPushToken[abcdefghij0123456789]", "ExpoPushToken[ABC_def-0123456789]"} {
		if !push.ValidToken(ok) {
			t.Errorf("rejected %q", ok)
		}
	}
	for _, bad := range []string{"", "abc", "ExponentPushToken[]", "ExponentPushToken[short]", "ExponentPushToken[a b c d e f g h]", "https://evil/ExponentPushToken[abcdefghijkl]"} {
		if push.ValidToken(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
	if !push.ValidPlatform("android") || push.ValidPlatform("windows") {
		t.Error("platform rule")
	}
	if push.NormalizeLocale("vi-VN") != "vi" || push.NormalizeLocale("fr") != "en" {
		t.Error("locale rule")
	}
	if got := push.CleanLabel("  Pixel\x00 7\n" + strings.Repeat("x", 200)); len([]rune(got)) != 80 || strings.ContainsAny(got, "\x00\n") {
		t.Errorf("label %q", got)
	}
}

func TestPushBodiesAreGeneric(t *testing.T) {
	t.Parallel()
	types := []notification.Type{notification.TypeMention, notification.TypeReply, notification.TypeDirectMessage,
		notification.TypeInvite, notification.TypeFriendRequest, notification.TypeFriendAccepted, notification.TypeLiveStarted,
		notification.TypePayment, notification.TypeMeetingNotes, notification.TypeSystem, notification.Type("NEW_KIND")}
	for _, typ := range types {
		for _, l := range []string{"vi", "en"} {
			b := push.Body(typ, l)
			if b == "" || strings.ContainsAny(b, "{}<>@#") {
				t.Errorf("%s/%s: %q", typ, l, b)
			}
		}
	}
	if push.Body(notification.TypeDirectMessage, "vi") == push.Body(notification.TypeDirectMessage, "en") {
		t.Error("locales share a body")
	}
}

func TestPushBackoff(t *testing.T) {
	t.Parallel()
	want := []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, time.Hour, time.Hour}
	for i, w := range want {
		if got := push.Backoff(i + 1); got != w {
			t.Errorf("attempt %d: %v", i+1, got)
		}
	}
}

func TestExpoClientSendAndReceipts(t *testing.T) {
	t.Parallel()
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/send":
			var msgs []map[string]any
			_ = json.NewDecoder(r.Body).Decode(&msgs)
			if len(msgs) != 2 || msgs[0]["channelId"] != "default" || msgs[0]["title"] != "GLITCH" {
				http.Error(w, "bad", 400)
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"status":"ok","id":"t1"},{"status":"error","message":"secret token echoed","details":{"error":"DeviceNotRegistered"}}]}`))
		case "/getReceipts":
			_, _ = w.Write([]byte(`{"data":{"t1":{"status":"ok"},"t2":{"status":"error","details":{"error":"SomethingNew"}}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := &expopush.Client{BaseURL: srv.URL, AccessToken: "x-token", HTTP: srv.Client()}
	res, err := c.Send(context.Background(), []ports.PushMessage{
		{To: "ExponentPushToken[aaaaaaaaaaaa]", Title: "GLITCH", Body: "b", DeviceID: uuid.Must(uuid.NewV7())},
		{To: "ExponentPushToken[bbbbbbbbbbbb]", Title: "GLITCH", Body: "b", DeviceID: uuid.Must(uuid.NewV7())},
	})
	if err != nil || res[0].TicketID != "t1" || res[1].Error != "DeviceNotRegistered" {
		t.Fatalf("send: %+v %v", res, err)
	}
	if auth != "Bearer x-token" {
		t.Errorf("auth header %q", auth)
	}
	rec, err := c.Receipts(context.Background(), []string{"t1", "t2"})
	if err != nil || rec["t1"] != "" || rec["t2"] != "error" {
		t.Fatalf("receipts: %v %v", rec, err)
	}
}

func TestExpoClientBatchErrors(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "ExponentPushToken[leak]", http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	c := &expopush.Client{BaseURL: srv.URL, HTTP: srv.Client()}
	_, err := c.Send(context.Background(), []ports.PushMessage{{To: "x"}})
	if !errors.Is(err, expopush.ErrBatch) {
		t.Fatalf("want ErrBatch, got %v", err)
	}
	if strings.Contains(err.Error(), "ExponentPushToken") {
		t.Fatal("error leaks the provider body")
	}
	if _, err := c.Send(context.Background(), make([]ports.PushMessage, 101)); !errors.Is(err, expopush.ErrBatch) {
		t.Fatal("over-limit batch accepted")
	}
}
