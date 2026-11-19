# GLITCH — Notification Service API Plan

> **Status:** N1+N2 IMPLEMENTED · 2026-11-19 (N3 email/web push BLOCKED on D-N4) · defaults D-N1…D-N3/D-N5 applied as proposed, owner review still required
> **Scope:** `services/notification` (:8085, edge `api.localhost/notification`): inbox in-app, preferences, mention badge, delivery worker. Webhooks/automation (bảng 4–7 của context 09) **ngoài scope v1**.
> **Evidence:** `services/notification/migrations/00002–00004` (DDL thật), GLITCH_03 §09 (notification_preferences, notifications, notification_deliveries), GLITCH_02 FR-005, FR-011, FR-051…FR-054, F-005/F-006/F-007; `identity/migrations/00003` (`uq_user_blocks (blocker_user_id, blocked_user_id)`).
> **Trạng thái code (VERIFIED `963cdfd`):** PARTIAL. Có schema, domain (notification, preference) và models. HTTP mới có `/health`. Không có SQS consumer. `cmd/outbox-relay/` đang rỗng.
> **Phụ thuộc:** event-backbone §2 (relay Messaging/Community → SNS → `glitch-local-notification`), §3 (Community #62/#63/#64), §5 (Redis `rt:user`).

---

## 0. Nguyên tắc

| # | Nguyên tắc | Lý do |
|---|---|---|
| N1 | **Idempotent bằng unique constraint tự nhiên** `(recipient_user_id, source_event_id, notification_type)` + `ON CONFLICT DO NOTHING`. Không cần `consumer_inbox` cho luồng này | Ít hơn 1 lần ghi cho mỗi event; F-005 vẫn đúng |
| N2 | **Không bao giờ chặn chat.** Notification chậm hay chết thì Messaging vẫn ACK (FR-054, F-007) | Decouple hoàn toàn qua SNS/SQS |
| N3 | **Không fan-out vô hạn**: `@everyone` không tạo row cho từng người; `@role` có trần 500 người | 1 lần `@everyone` trong community 50K người = 50K INSERT, tức là tự DDoS chính mình |
| N4 | **Push in-app là best-effort** qua Redis `rt:user`. Inbox trong PostgreSQL mới là nguồn sự thật | Bỏ trạng thái `DELIVERED` cho in-app, tránh 1 lần UPDATE cho mỗi notification |
| N5 | **Kiểm tra lại ACL khi click** (GLITCH_03: "Revalidate ACL at click"). Inbox chỉ lưu preview ngắn | Bị kick khỏi channel thì không được mở message qua notification cũ |

---

## 1. Index inventory (VERIFIED) và đánh giá

| Table | Index | Đánh giá |
|---|---|---|
| notification_preferences | `UNIQUE NULLS NOT DISTINCT (user_id, scope_type, community_id, channel_id)` | Giữ. Phục vụ resolve preference (prefix `user_id`) và upsert |
| notifications | `UNIQUE (recipient_user_id, source_event_id, notification_type)` | Giữ (N1) |
| | `(recipient_user_id, state, created_at DESC)` | **Đổi.** Inbox "tất cả" cần sắp theo `created_at` qua mọi state, nhưng `state` lại nằm giữa index. PG 17 không có skip scan, nên phải gộp nhiều range rồi Sort. Thay bằng NX-1 và NX-2 |
| notification_deliveries | `UNIQUE (notification_id, transport)` | Giữ |
| | `(state, next_attempt_at)` | **Đổi** thành partial `(next_attempt_at) WHERE state IN ('PENDING','RETRYING')`. Row DELIVERED/FAILED không bao giờ được worker query lại (NX-3) |

### Migration đề xuất `00005_api_access_paths.sql` (PROPOSED)

```sql
-- +goose Up
DROP INDEX notification.idx_notifications_recipient_state_created;

-- NX-1 inbox "tất cả", keyset (created_at, id)
CREATE INDEX idx_notifications_inbox
    ON notification.notifications (recipient_user_id, created_at DESC, id DESC);

-- NX-2 unread: badge count, list unread, mark-read theo channel; nhỏ vì unread bị chặn bởi retention
CREATE INDEX idx_notifications_unread
    ON notification.notifications (recipient_user_id, created_at DESC, id DESC)
    INCLUDE (community_id, channel_id, notification_type)
    WHERE read_at IS NULL AND state <> 'CANCELLED';

-- NX-3 delivery worker claim
DROP INDEX notification.idx_notification_deliveries_state_next_attempt;
CREATE INDEX idx_notification_deliveries_due
    ON notification.notification_deliveries (next_attempt_at)
    WHERE state IN ('PENDING', 'RETRYING');

-- NX-4 retention sweep (append-only, created_at tương quan với thứ tự ghi → BRIN vài page)
CREATE INDEX idx_notifications_created_brin
    ON notification.notifications USING brin (created_at);

-- Outbox theo event-backbone §2.1/§2.4
-- +goose Down …
```

`INCLUDE (community_id, channel_id, notification_type)` trong NX-2 cho phép đếm badge theo channel/community bằng **Index Only Scan**: không đọc heap, và vì unread hiếm khi bị UPDATE nên visibility map thường sạch. **Phải xác nhận lại bằng EXPLAIN.**

---

## 2. API catalog

Phase: **N1** = inbox + mention badge · **N2** = preferences đầy đủ, quiet hours · **N3** = email digest, web push.

### 2.1 Inbox (public, Bearer)

| # | Method & path | Mục đích | Query / index | Phase |
|---|---|---|---|---|
| 1 | `GET /v1/notifications?filter=all\|unread&cursor=&limit=30` | Inbox | NX-1 / NX-2, keyset `(created_at, id)` | N1 |
| 2 | `GET /v1/notifications/unread-count` | Badge tổng (hiển thị tối đa "99+") | NX-2: `SELECT count(*) FROM (… LIMIT 100) t`, không bao giờ đếm quá 100 | N1 |
| 3 | `POST /v1/notifications/badges` `{community_ids?:[…]}` | Badge mention theo community và channel (sidebar) | §4.3, NX-2 index-only | N1 |
| 4 | `POST /v1/notifications/{id}/read` | Đánh dấu 1 notification là đã đọc | PK + `recipient_user_id=$me` | N1 |
| 5 | `POST /v1/notifications/read` `{before?, community_id?, channel_id?}` | Đọc hết, hoặc đọc hết theo community/channel (gọi khi user mở channel) | §4.4, NX-2 | N1 |
| 6 | `DELETE /v1/notifications/{id}` | Ẩn (`state='CANCELLED'`) | PK | N2 |
| 7 | `GET /v1/notifications/{id}/target` | Click-through: recheck ACL rồi trả `{channel_id, seq}` để FE nhảy tới đúng message, hoặc 404 | PK → Community #57 (READ_HISTORY) | N1 |

### 2.2 Preferences (FR-052/053)

| # | Method & path | Mục đích | Query / index | Phase |
|---|---|---|---|---|
| 8 | `GET /v1/notification-preferences?community_id=` | Global + các override của community (và channel trong community) | prefix `user_id` của unique, vài row | N1 |
| 9 | `PUT /v1/notification-preferences/{GLOBAL\|COMMUNITY\|CHANNEL}` `{community_id?, channel_id?, mute_until?, mentions_only, deliver_in_app, deliver_email, quiet_hours?, digest_mode}` | Upsert 1 scope, `If-Match` | `INSERT … ON CONFLICT ON CONSTRAINT uq_notification_preferences_scope DO UPDATE … WHERE version=$v` | N1 |
| 10 | `DELETE /v1/notification-preferences/{scope}?community_id=&channel_id=` | Xoá override, quay về kế thừa | unique | N1 |

### 2.3 Internal / worker

| # | Thành phần | Mục đích | Phase |
|---|---|---|---|
| 11 | `cmd/consumer` (SQS long-poll `glitch-local-notification`) | Chuyển domain event thành notification (§4.1) | N1 |
| 12 | `cmd/delivery-worker` | EMAIL / WEB_PUSH (NX-3) | N3 |
| 13 | `cmd/janitor` | Retention 90 ngày (NX-4), huỷ notification hết hạn | N2 |

Gộp 11–13 vào **1 binary `cmd/worker`** với flag, để không tăng số deployable khi chưa cần.

---

## 3. Bảng event → notification (v1)

| Event (SNS filter) | Người nhận | Type | Điều kiện |
|---|---|---|---|
| `message.created` + mention USER | `mentions.user_ids` | MENTION | ≠ tác giả; có VIEW_CHANNEL (#64); không block tác giả; preference cho phép |
| `message.created` + mention ROLE | Thành viên role, ≤ 500 (#63) | MENTION | Như trên. Role lớn hơn 500 người thì **không tạo row**, chỉ có highlight trong client |
| `message.created` + `@everyone` | — | — | **Không tạo row** (N3). Client highlight message có `mentions.everyone=true`; unread lấy từ Messaging |
| `message.created` có `reply_to_author_id` | Tác giả của message được reply | REPLY | ≠ tác giả; các điều kiện như trên |
| `thread.created` / reply trong thread | Người tạo root message (v1) | REPLY | Như trên. "Theo dõi thread" là N2 |
| `community.ownership_transfer_requested` | `to_user_id` | SYSTEM | Luôn gửi |
| `member.kicked` / `member.banned` | Người bị tác động | SYSTEM | Luôn gửi; không lộ thông tin moderator nếu policy không cho |
| join request được duyệt | Người xin vào | SYSTEM | Luôn gửi |
| `entitlement.changed` (sắp hết hạn / GRACE) | Owner hoặc user | SYSTEM | N2 |

---

## 4. Hot paths

### 4.1 Consumer (FR-051, F-005, F-006)

```
SQS ReceiveMessage (long poll 20s, max 10)
for each message:
  parse envelope; schema_version không hỗ trợ / payload hỏng → để SQS redrive, sau maxReceiveCount thì vào DLQ (F-006)
  recipients = rules(event)                                   -- §3
  filter (gom thành batch, chạy song song, timeout 2s mỗi call):
    Community  POST /internal/v1/authz/check-users {channel_id, user_ids, need:VIEW_CHANNEL}   -- #64
    Identity   POST /internal/users/blocks/check  {actor_id, user_ids}                         -- mới
    prefs      1 query (§4.2)
  BEGIN
    INSERT INTO notification.notifications (…)
    SELECT … FROM unnest($ids, $recipients, …)
    ON CONFLICT (recipient_user_id, source_event_id, notification_type) DO NOTHING
    RETURNING id, recipient_user_id;
  COMMIT
  for each inserted → Redis PUBLISH rt:user:{uid} {op:"ev", type:"notification.created", payload}
  DeleteMessage
```

- Redelivery (F-005): `ON CONFLICT DO NOTHING` không trả row nào, nên không có notification trùng và cũng **không push lại**.
- Community hoặc Identity lỗi: không xoá SQS message để SQS tự retry; khi quá ngưỡng thì vào DLQ. **Không bỏ qua bước lọc rồi vẫn gửi**, vì như vậy là fail-open về quyền riêng tư.
- Lý do bắt buộc lọc ACL: nếu không, một người bị kick vẫn có thể nhận preview nội dung private qua mention.

**Route mới cần thêm ở service khác:**

| Service | Route | Index phục vụ |
|---|---|---|
| Community #64 | `POST /internal/v1/authz/check-users {channel_id, user_ids[≤500], need}` | `UNIQUE(community_id,user_id)` với `user_id = ANY` + grants `membership_id = ANY` + overrides của channel (1 batch) |
| Identity | `POST /internal/users/blocks/check {actor_id, user_ids}` → các user đã block actor | `uq_user_blocks (blocker_user_id, blocked_user_id)`: `WHERE blocker_user_id = ANY($ids) AND blocked_user_id=$actor`, N lần dò index, **không cần index mới** |

### 4.2 Resolve preference (deterministic precedence: CHANNEL > COMMUNITY > GLOBAL)

```sql
SELECT user_id, scope_type, mute_until, mentions_only, deliver_in_app, deliver_email, quiet_hours, digest_mode
  FROM notification.notification_preferences
 WHERE user_id = ANY($recipients)
   AND (scope_type = 'GLOBAL'
        OR (scope_type = 'COMMUNITY' AND community_id = $cid)
        OR (scope_type = 'CHANNEL'   AND channel_id   = $chid));
```

Query dùng prefix `user_id` của unique index. Mỗi user có tối đa 3 row liên quan. Gộp trong Go: lấy scope cụ thể nhất có giá trị. Nếu không có row nào thì dùng mặc định trong code: in-app bật, email tắt. **Không tạo row mặc định cho mỗi user mới.**

Quy tắc: nếu `mute_until > now()` ở bất kỳ scope nào áp dụng được thì **không tạo row**. Riêng SYSTEM vẫn luôn tạo (FR-052: "muted channel không tạo external ping"). `mentions_only` chỉ có tác dụng với notification về hoạt động channel.

### 4.3 Badge theo community/channel (#3)

```sql
SELECT community_id, channel_id, count(*) AS n
  FROM notification.notifications
 WHERE recipient_user_id = $me AND read_at IS NULL AND state <> 'CANCELLED'
   AND notification_type IN ('MENTION', 'REPLY')
   AND ($community_ids IS NULL OR community_id = ANY($community_ids))
 GROUP BY community_id, channel_id;
```
Plan đo được (100k row, 3.3k unread): Bitmap Index Scan trên NX-2 rồi Bitmap Heap Scan; Index Only Scan chỉ khi visibility map đã sạch sau VACUUM, đi qua toàn bộ unread của 1 user. Tập này nhỏ (unread bị giới hạn bởi retention và việc user đọc). BFF ghép kết quả này với unread count bên Messaging để ra sidebar hoàn chỉnh.

### 4.4 Mark read

```sql
UPDATE notification.notifications
   SET read_at = now(), state = 'READ', version = version + 1, updated_at = now()
 WHERE recipient_user_id = $me AND read_at IS NULL AND state <> 'CANCELLED'
   AND ($channel_id IS NULL OR channel_id = $channel_id)
   AND ($before IS NULL OR created_at <= $before);
```

- Dùng NX-2. Sau UPDATE, row tự rơi ra khỏi partial index, nên index tự co lại.
- FE gọi `#5 {channel_id}` khi user mở channel, debounce cùng lúc với `PUT /read` của Messaging.
- Publish `rt:user:{uid} notification.read` để đồng bộ giữa các thiết bị.

---

## 5. Quyết định cần owner chốt

| ID | Câu hỏi | Đề xuất |
|---|---|---|
| D-N1 | Fan-out `@everyone` / role lớn | Không tạo row; trần 500 cho role (N3) |
| D-N2 | Trạng thái `DELIVERED` cho in-app | Không ghi; chỉ dùng `read_at` (N4). Enum giữ nguyên để dùng cho email/push sau này |
| D-N3 | Retention | 90 ngày; unread quá 30 ngày thì tự đánh dấu đã đọc |
| D-N4 | Email (FR-053 digest) | N3, sau khi có job/scheduler. Dùng Resend như Identity (`resendmail`) |
| D-N5 | Gộp consumer, delivery và janitor vào 1 binary | `cmd/worker --role=…` |

## 6. Thứ tự build

1. Migration `00005`. Auth middleware (copy từ Community). API #1, #2, #4, #5, #7 với dữ liệu seed, để FE ghép được ngay.
2. Consumer #11 cho MENTION USER và REPLY. Cần thêm Community #64 và Identity blocks/check.
3. Preferences #8–#10, badge #3, push `rt:user`.
4. @role, SYSTEM events, janitor.

## 7. Definition of done

- **F-005:** đẩy cùng 1 SQS message 3 lần → chỉ 1 row, chỉ 1 lần push.
- **F-006:** payload hỏng → vào DLQ sau `maxReceiveCount`, không chặn các message sau.
- **F-007:** tắt Notification → Messaging vẫn gửi và ACK bình thường. Bật lại → consumer xử lý hết backlog.
- **FR-005:** user B đã block A → A mention B thì B không nhận gì.
- **FR-052:** channel bị mute → không có row MENTION/REPLY nào được tạo.
- **ACL:** user bị kick khỏi channel private → không nhận mention mới, và `#7` với notification cũ trả 404.
- **EXPLAIN** #1/#2/#3/#5 trên seed 1 user có 10K notification, 300 unread: chỉ dùng NX-1/NX-2, không có Sort node.

## 8. Implementation notes (2026-11-19)

- **Out-of-order events:** `notification.message_states(message_id, revision, preview, deleted)` keeps the latest state of a message for 30 days. An edit applies only with a higher `content_revision`; a delete is final; `message.created` arriving after either uses that state (deleted → no rows). Changing a preview also removes `body_preview` from the rows' `notification.created` outbox payloads.
- **Kick/ban:** the member's message notifications of that community are cancelled and their previews cleared before the SYSTEM row is written (N5 also applies to the inbox list, not only to #7).
- **Retention:** ids are UUIDv7 generated at insert, so retention and auto-read walk the primary key and `idx_notifications_unread_id` in time order (no BRIN on a table with UPDATEs and heap reuse). `expires_at` is not written; `created_at` is the only retention clock.
- **Community 404** on #64/#63 means "nobody allowed" (definite), other failures are retried (fail closed).
- **Not done:** a `notification.updated` push when an edit/delete changes previews (clients refetch the list); NX-3 waits for the delivery worker (N3).
