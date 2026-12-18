# Contract: push của Notification

> GL-ADR-069. Owner: `services/notification`. Client: `apps/mobile` qua BFF `/api/gw/notification/*`.

## API thiết bị (cần access token người dùng)

| Route | Body | Phản hồi |
|---|---|---|
| `PUT /v1/push-devices` | `{ "token": "ExponentPushToken[…]", "platform": "android", "device_label": "Pixel 7", "locale": "vi" }` | `200 { "id", "platform", "device_label", "created_at" }` |
| `DELETE /v1/push-devices/{id}` | | `204`. Thiết bị không thuộc user nhận `404` |
| `GET /v1/push-devices` | | `200 { "items": [...] }` (không trả token) |

- **`PUT` là idempotent theo token.**
  - Token đã gắn với user khác thì chuyển sang user hiện tại: một máy chỉ thuộc người đang đăng nhập.
  - Token đã gắn với chính user này thì chỉ cập nhật `last_seen_at`, nhãn và ngôn ngữ, đồng thời bật lại nếu đã tắt.
- **Giới hạn:**
  - tối đa 10 thiết bị còn hoạt động mỗi user; thêm thiết bị mới thì thiết bị cũ nhất bị tắt;
  - `token` dài tối đa 200 ký tự và phải khớp `^(Exponent|Expo)PushToken\[[A-Za-z0-9_-]+\]$`;
  - `platform` thuộc `android` hoặc `ios`;
  - `locale` thuộc `vi` hoặc `en`.
- **Actor** luôn là `sub` của token đã xác minh, không bao giờ lấy từ body.

## Hàng đợi và gửi

- Khi ghi dòng `notification.notifications`, Notification ghi `notification.push_queue` trong **cùng transaction** cho mỗi người nhận có thiết bị còn hoạt động.
- `cmd/worker`:
  - lấy lô tối đa 100 dòng `pending` có `next_attempt_at <= now()` bằng `FOR UPDATE SKIP LOCKED`;
  - gửi `POST https://exp.host/--/api/v2/push/send`, tối đa 100 message mỗi request;
  - khi lỗi, thử lại với backoff (30 giây, 2 phút, 10 phút, 1 giờ), quá 5 lần thì chuyển `failed`.
- **Receipt:** sau khoảng 15 phút, gọi `POST /--/api/v2/push/getReceipts`. Lỗi `DeviceNotRegistered` làm thiết bị bị tắt (`disabled_at`).
- **Circuit breaker:** khi Expo lỗi liên tục, worker tạm dừng; hàng đợi giữ nguyên.

## Nội dung push (không có nội dung tin)

```json
{
  "to": "ExponentPushToken[…]",
  "title": "GLITCH",
  "body": "Tin nhắn mới trong #chung",
  "data": { "notification_id": "uuid", "type": "mention" },
  "channelId": "default",
  "priority": "high"
}
```

- `body` được chọn theo `type` và `locale` của thiết bị. Chỉ có thể chứa tên kênh hoặc community, không bao giờ có nội dung tin, tên tệp hay số tiền.
- App gọi `GET /v1/notifications/{id}/target` để biết cần mở đâu.

## Cấu hình

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `NOTIFICATION_PUSH_ENABLED` | `false` | Bật hoặc tắt worker gửi push. Khi tắt, queue vẫn được ghi |
| `EXPO_PUSH_URL` | `https://exp.host/--/api/v2/push` | Gốc API của Expo |
| `EXPO_PUSH_ACCESS_TOKEN` | trống | Token Expo tuỳ chọn (Enhanced Security), nằm ngoài repo |

## Quan sát

- **Metric:** `notification_push_sent_total{result}` với `result` thuộc `ok`, `error`, `retry`, `device_gone`; `notification_push_queue_pending`.
- **Alert:** `NotificationPushFailing` (P3) khi tỉ lệ lỗi trên 20% trong 15 phút. Runbook: `docs/observability/runbooks/notification-push.md`.
