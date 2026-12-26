// Package push holds the rules of mobile push (GL-ADR-069,
// contracts/notification-push.md): which tokens are accepted, how many
// devices a user keeps, the retry schedule and the generic push text.
// Push text never carries message content, file names or amounts: it goes
// through Expo and Google servers.
package push

import (
	"regexp"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
)

// MaxActiveDevices is the per-user cap; registering one more deletes the
// least recently seen device.
const MaxActiveDevices = 10

// TakeoverAfter is how long a token must be unused by its owner before
// another account may register it. A token proves nothing about who holds the
// phone, so a token in active use is not moved (409); signing out on the phone
// removes it at once (DELETE /v1/push-devices/{id}).
const TakeoverAfter = 24 * time.Hour

// MaxAttempts is how many sends a delivery gets before it is FAILED.
const MaxAttempts = 5

// Platforms and locales accepted on registration.
const (
	PlatformAndroid = "android"
	PlatformIOS     = "ios"
	LocaleVI        = "vi"
	LocaleEN        = "en"
)

var tokenRe = regexp.MustCompile(`^(Exponent|Expo)PushToken\[[A-Za-z0-9_-]{10,180}\]$`)

// ValidToken reports whether s is an Expo push token.
func ValidToken(s string) bool { return len(s) <= 200 && tokenRe.MatchString(s) }

// ValidTicketID reports whether an Expo ticket id fits push_tickets
// (chk_push_tickets_ticket_id); others are not stored.
func ValidTicketID(s string) bool { return len(s) >= 1 && len(s) <= 100 }

// ValidPlatform reports whether p is a supported platform.
func ValidPlatform(p string) bool { return p == PlatformAndroid || p == PlatformIOS }

// NormalizeLocale maps anything but "vi" to "en".
func NormalizeLocale(l string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(l)), LocaleVI) {
		return LocaleVI
	}
	return LocaleEN
}

// CleanLabel trims a device label to 80 runes and drops control characters.
func CleanLabel(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if r < 0x20 || r == 0x7f {
			continue
		}
		if n == 80 {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// Backoff is the wait before attempt n+1 after n failed attempts (n >= 1):
// 30 s, 2 min, 10 min, 1 h.
func Backoff(attempt int) time.Duration {
	switch {
	case attempt <= 1:
		return 30 * time.Second
	case attempt == 2:
		return 2 * time.Minute
	case attempt == 3:
		return 10 * time.Minute
	default:
		return time.Hour
	}
}

// ReceiptDelay is how long Expo needs before a receipt is available.
const ReceiptDelay = 15 * time.Minute

// Title is the push title for every type.
const Title = "GLITCH"

var bodies = map[string]map[notification.Type]string{
	LocaleVI: {
		notification.Type("MENTION"):         "Bạn được nhắc đến trong một tin nhắn",
		notification.Type("REPLY"):           "Có người trả lời bạn",
		notification.Type("DIRECT_MESSAGE"):  "Bạn có tin nhắn riêng mới",
		notification.Type("INVITE"):          "Bạn có một lời mời mới",
		notification.Type("FRIEND_REQUEST"):  "Bạn có lời mời kết bạn mới",
		notification.Type("FRIEND_ACCEPTED"): "Lời mời kết bạn của bạn đã được chấp nhận",
		notification.Type("LIVE_STARTED"):    "Một người bạn theo dõi đang phát trực tiếp",
		notification.Type("PAYMENT"):         "Có cập nhật về thanh toán của bạn",
		notification.Type("MEETING_NOTES"):   "Ghi chú cuộc họp đã sẵn sàng",
	},
	LocaleEN: {
		notification.Type("MENTION"):         "You were mentioned in a message",
		notification.Type("REPLY"):           "Someone replied to you",
		notification.Type("DIRECT_MESSAGE"):  "You have a new direct message",
		notification.Type("INVITE"):          "You have a new invite",
		notification.Type("FRIEND_REQUEST"):  "You have a new friend request",
		notification.Type("FRIEND_ACCEPTED"): "Your friend request was accepted",
		notification.Type("LIVE_STARTED"):    "Someone you follow is live",
		notification.Type("PAYMENT"):         "There is an update on your payment",
		notification.Type("MEETING_NOTES"):   "Meeting notes are ready",
	},
}

var fallback = map[string]string{LocaleVI: "Bạn có thông báo mới", LocaleEN: "You have a new notification"}

// Body is the generic push text for a notification type, in the device's
// locale. It never includes names or content.
func Body(t notification.Type, locale string) string {
	l := NormalizeLocale(locale)
	if s, ok := bodies[l][t]; ok {
		return s
	}
	return fallback[l]
}
