# Contract: push của Notification

> GL-ADR-069. Owner: `services/notification`. Client: `apps/mobile` qua BFF `/api/gw/notification/*`.

## API thiết bị (cần access token người dùng)

| Route | Body | Phản hồi |
|---|---|---|
| `PUT /v1/push-devices` | `{ "token": "ExponentPushToken[…]", "platform": "android", "device_label": "Pixel 7", "locale": "vi" }` | `200 { "id", "platform", "device_label", "locale", "created_at", "last_seen_at" }` |
| `DELETE /v1/push-devices/{id}` | | `204`, xoá thiết bị. Thiết bị không thuộc user nhận `404` |
| `GET /v1/push-devices` | | `200 { "items": [...] }` (không trả token) |

- **`PUT` là idempotent theo token.**
  - Token đã gắn với chính user này thì chỉ cập nhật `last_seen_at`, nhãn và ngôn ngữ.
  - Token đang gắn với user khác và người đó đã dùng trong 24 giờ qua thì trả `409 { "error": "token_in_use" }`. Token không chứng minh ai đang cầm máy, nên không cho tài khoản khác chiếm token còn đang dùng.
  - Token mà chủ cũ không dùng quá 24 giờ thì chuyển sang user hiện tại (máy đổi chủ mà không đăng xuất).
  - Vì vậy app **phải** gọi `DELETE /v1/push-devices/{id}` khi đăng xuất, để người đăng nhập sau trên cùng máy nhận push ngay.
  - Các lần `PUT` đồng thời của cùng một user được xếp hàng bằng advisory lock, nên không vượt giới hạn.
- **Giới hạn:**
  - tối đa 10 thiết bị mỗi user; thêm thiết bị thứ 11 thì thiết bị lâu không dùng nhất **bị xoá**, nên bảng không phình ra;
  - `token` dài tối đa 200 ký tự và phải khớp `^(Exponent|Expo)PushToken\[[A-Za-z0-9_-]+\]$`;
  - `platform` thuộc `android` hoặc `ios`;
  - `locale` thuộc `vi` hoặc `en`.
- **Actor** luôn là `sub` của token đã xác minh, không bao giờ lấy từ body.

## Hàng đợi và gửi

- **Không có bảng queue riêng.** Push dùng lại `notification.notification_deliveries` với transport `MOBILE_PUSH` (migration `00015`, `00016`).
  - Khi ghi dòng `notification.notifications`, cùng một câu lệnh (CTE trong `InsertSQL`) ghi một delivery `MOBILE_PUSH` trong **cùng transaction**, chỉ khi người nhận có ít nhất một thiết bị. Trùng thì `ON CONFLICT DO NOTHING` theo `uq_notification_deliveries_transport`.
  - Thiết bị nằm ở `notification.push_devices`; ticket chờ receipt ở `notification.push_tickets`.
- `cmd/worker --role=push` (cũng chạy trong `--role=all` khi đã bật):
  - lease tối đa 100 delivery `PENDING`/`RETRYING` đến hạn bằng `FOR UPDATE SKIP LOCKED`, poll mỗi 2 giây;
  - notification đã được đọc trước khi gửi thì bỏ qua (`skipped`);
  - gửi `POST {EXPO_PUSH_URL}/send`, tối đa 100 message mỗi request, một message cho mỗi thiết bị còn hoạt động;
  - khi lỗi tạm thời, thử lại với backoff (30 giây, 2 phút, 10 phút, 1 giờ); quá 5 lần thì `FAILED`;
  - lease 2 phút; worker ngừng gửi sau 90 giây để kịp ghi kết quả khi còn giữ lease. Kết quả được ghi kèm số attempt lúc claim (fencing), nên worker đã mất lease không ghi đè được kết quả của worker claim sau;
  - delivery đã dùng hết 5 attempt mà chưa có kết quả (ví dụ worker crash liên tục) bị chuyển `FAILED` với mã `ATTEMPTS`, không bao giờ gửi lại mãi.
- **Receipt:** mỗi phút worker lấy các ticket đã quá 15 phút và gọi `POST {EXPO_PUSH_URL}/getReceipts`. Lỗi `DeviceNotRegistered` xoá thiết bị.
- **Circuit breaker:** client Expo nằm sau breaker, timeout 10 giây. Khi Expo lỗi liên tục, delivery nằm lại hàng đợi.
- **Xoá tài khoản:** erasure xoá luôn `push_devices` của user (ticket đi theo `ON DELETE CASCADE`).

## Nội dung push (không có nội dung tin)

```json
{
  "to": "ExponentPushToken[…]",
  "title": "GLITCH",
  "body": "Bạn được nhắc đến trong một tin nhắn",
  "data": { "notification_id": "uuid", "type": "MENTION" },
  "channelId": "default",
  "priority": "high"
}
```

- `body` là một câu chung chọn theo `type` và `locale` của thiết bị (`internal/domain/push`). Không bao giờ có tên kênh, tên community, tên người gửi, nội dung tin, tên tệp hay số tiền: màn hình khoá có thể bị người khác nhìn thấy.
- App gọi `GET /v1/notifications/{id}/target` để biết cần mở đâu; route này kiểm quyền như inbox.

## Cấu hình

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `NOTIFICATION_PUSH_ENABLED` | `false` | Bật hoặc tắt dispatcher. Khi tắt, delivery vẫn được xếp hàng. `--role=push` khi đang tắt sẽ dừng ngay khi khởi động |
| `EXPO_PUSH_URL` | `https://exp.host/--/api/v2/push` | Gốc API của Expo. Chỉ nhận `https://exp.host/...`, để token thiết bị và access token không bị gửi tới host khác |
| `EXPO_PUSH_ACCESS_TOKEN` | trống | Token Expo tuỳ chọn (Enhanced Security), nằm ngoài repo. Placeholder bắt đầu bằng `<` bị bỏ qua |

## Quan sát

- **Metric** (notification-worker `:9285`, `unit=worker`):
  - `notification_push_sent_total{result}` với `result` thuộc `ok`, `retry`, `failed`, `skipped`, `device_gone`;
  - `notification_push_queue_pending`;
  - `notification_push_last_run_timestamp_seconds`.
- **Alert** (`deploy/docker/observability/rules/notification.yml`):
  - `NotificationPushFailing` (P3): hơn 20% lần gửi là `retry`/`failed` trong 15 phút, tối thiểu 10 lần;
  - `NotificationPushStalled` (P3): dispatcher không xong vòng nào trong 5 phút khi worker vẫn sống.
- Runbook: [`docs/observability/runbooks.md#notification-push`](../docs/observability/runbooks.md#notification-push).
