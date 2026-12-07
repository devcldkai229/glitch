# GLITCH — Messaging Service API Plan (query-first, index-driven)

> **Status:** IMPLEMENTED (M1 + M2 + M3) · cập nhật 2026-11-18 · đề xuất gốc 2026-11-02
> **Scope:** `services/messaging` (:8083, edge `api.localhost/messaging`). Durable messages, history, threads, reactions, pins, attachments, read cursors.
> **Evidence:** `services/messaging/migrations/00002–00006` (DDL thật), GLITCH_03 §03 Messaging + §5/§6/§8, GLITCH_02 FR-018, FR-021…FR-034, FR-047…FR-049, NFR-03/04/06, F-001…F-003, F-017…F-020, GL-ADR-009/010.
> **Trạng thái code (VERIFIED 2026-11-18, branch `feat/messaging-m3-internal`):** toàn bộ catalog §3 #1–#28 IMPLEMENTED, cộng route internal tạo retention job. 10 migration. Binary: `cmd/api`, `cmd/outbox-relay` (Redis + SNS LocalStack), `cmd/asset-scanner` (stub scan + janitor purge), `cmd/retention-worker`. Chi tiết M3 ở §5.7. Phần còn mở: §6 (D-M1) và §8 (EXPLAIN ở quy mô 10M).
> **Phụ thuộc bắt buộc:** [event-backbone-plan.md](event-backbone-plan.md) §3 (Community internal authz) và §2 (relay).

---

## 0. Nguyên tắc riêng của Messaging

Áp dụng toàn bộ P1–P12 trong [community-api-plan.md](community-api-plan.md) §0, cộng thêm:

| # | Nguyên tắc | Lý do |
|---|---|---|
| M1 | **Mọi việc không cần lock làm trước BEGIN**: authz, validate, parse mention, dedup lookup | Row `channel_sequences` bị khoá từ lúc `UPDATE` tới lúc COMMIT. Lock càng ngắn thì channel càng chịu được nhiều người gửi |
| M2 | **Cấp seq càng muộn càng tốt trong tx**; ngay sau đó INSERT message và outbox, rồi COMMIT. Gửi các statement này bằng `pgx.Batch` | Thời gian giữ lock khoảng 1 RTT thay vì N RTT |
| M3 | **Không bao giờ để lỗ trong sequence**: nếu gặp conflict sau khi đã cấp seq thì ROLLBACK cả tx | Gap detector phía client dựa trên việc seq liên tục (F-019) |
| M4 | **History trả cả tombstone** (body = null), không lọc `status` | Nếu lọc đi message đã xoá thì client thấy lỗ ở đó và sẽ backfill mãi |
| M5 | **ACK chỉ gửi sau COMMIT**. Realtime fan-out chạy sau qua relay | GL-ADR-009, NFR-06 |
| M6 | `community_id` của message **lấy từ response authz**, không lấy từ client | Chặn IDOR và chống ghi sai tenant |

---

## 1. Index inventory (VERIFIED) và đánh giá

| Table | Index | Phục vụ | Giữ / Đổi |
|---|---|---|---|
| channel_sequences | `UNIQUE(channel_id)` | cấp seq | Giữ |
| messages | PK(id) | edit/delete/get | Giữ |
| | **`uq_messages_id UNIQUE(id)`** | — | **DROP: trùng hoàn toàn với PK**, mỗi INSERT phải ghi thêm 1 B-tree mà không đem lại gì (MX-1) |
| | `uq_messages_channel_seq (channel_id, channel_seq)` | history (đọc ngược), backfill (đọc xuôi), jump | Giữ. Đây là index chính của service |
| | `uq_messages_client_dedup (channel_id, author_user_id, client_message_id)` | idempotent send (F-001) | Giữ |
| | `idx_messages_author_created (author_user_id, created_at DESC)` | xoá nội dung khi user xoá tài khoản (ARCH-AP-19) | Giữ (cần cho deletion), nhưng ghi nhận là tốn thêm 1 ghi cho mỗi message |
| message_revisions | `UNIQUE(message_id, revision)` | lịch sử edit | Giữ |
| message_idempotency_keys | UNIQUE triple + `(expires_at)` | — | **Không dùng ở v1** (xem §5.1). Giữ bảng cho lúc partition `messages` |
| threads | `UNIQUE(root_message_id)`, `(channel_id, state, updated_at DESC)` | lấy thread theo root, list thread active | Giữ; keyset cần tie-break → đổi thành `(channel_id, state, updated_at DESC, id DESC)` (MX-5) |
| message_reactions | `UNIQUE(message_id, user_id, emoji_key)` | toggle reaction | Giữ |
| | `(message_id, emoji_key) WHERE active` | "ai đã react" | **Đổi** thành `(message_id, emoji_key, user_id) WHERE active`: phân trang keyset theo `user_id` bằng Index Only Scan, không phải Sort (MX-3) |
| message_reaction_counts | `UNIQUE(message_id, emoji_key)` | render reaction | Giữ |
| message_mentions | UNIQUE NULLS NOT DISTINCT | dedup mention | Giữ |
| uploaded_assets | `UNIQUE(bucket, key)`, `(owner, created_at DESC)` | finalize, quota upload | Giữ |
| | `(scan_state, created_at)` | scanner | **Đổi** thành partial `(created_at) WHERE scan_state='PENDING'`. Index hiện tại phủ cả hàng triệu row CLEAN không bao giờ query tới (MX-4) |
| | — | janitor xoá upload mồ côi | **Thêm** partial `(created_at) WHERE upload_state IN ('INITIATED','UPLOADED')` (MX-4) |
| message_attachments | `UNIQUE(message_id, asset_id)`, `(asset_id)` | render, xoá asset | Giữ |
| message_pins | `UNIQUE(channel_id, message_id)`, `(channel_id, pinned_at DESC)` | list pins | Giữ |
| read_cursors | `UNIQUE(user_id, channel_id)` | unread, đánh dấu đã đọc | Giữ |
| | **`(channel_id, last_read_seq)`** | read receipt (GLITCH không có tính năng này) | **DROP** (MX-2). Index có `last_read_seq` → **mọi** lần cập nhật cursor đều không thể là HOT update và phải ghi thêm 1 index. Đây là bảng ghi nhiều thứ 2 sau `messages` |
| retention_jobs | partial `(state, created_at)` | worker | Giữ |

### Migration đề xuất `00007_api_access_paths.sql` (PROPOSED)

```sql
-- +goose Up
-- MX-1 redundant with PK — NOT applied: child FKs reference uq_messages_id
-- (see the comment in 00007). Kept until an FK retarget migration.

-- MX-2 read_cursors: không có access pattern; cho phép HOT update
DROP INDEX messaging.idx_read_cursors_channel_last_read;
ALTER TABLE messaging.read_cursors SET (fillfactor = 80);

-- MX-3 reactor list keyset, index-only
DROP INDEX messaging.idx_message_reactions_message_emoji_active;
CREATE INDEX idx_message_reactions_reactors
    ON messaging.message_reactions (message_id, emoji_key, user_id) WHERE active;

-- MX-4 scanner + janitor: chỉ index tập đang cần xử lý
DROP INDEX messaging.idx_uploaded_assets_scan_created;
CREATE INDEX idx_uploaded_assets_scan_pending
    ON messaging.uploaded_assets (created_at) WHERE scan_state = 'PENDING';
CREATE INDEX idx_uploaded_assets_unattached
    ON messaging.uploaded_assets (created_at) WHERE upload_state IN ('INITIATED', 'UPLOADED');

-- MX-5 thread list keyset tie-break
DROP INDEX messaging.idx_threads_channel_state_updated;
CREATE INDEX idx_threads_channel_state_updated
    ON messaging.threads (channel_id, state, updated_at DESC, id DESC);

-- MX-6 thread replies (DB-AP-08) — chỉ chứa row là reply trong thread, nhỏ
CREATE INDEX idx_messages_thread_replies
    ON messaging.messages (thread_root_message_id, channel_seq)
    WHERE thread_root_message_id IS NOT NULL;

-- Hot row: chừa chỗ trong page để UPDATE last_seq là HOT update
ALTER TABLE messaging.channel_sequences SET (fillfactor = 50);
ALTER TABLE messaging.message_reaction_counts SET (fillfactor = 70);
ALTER TABLE messaging.threads SET (fillfactor = 80);

-- Outbox (event-backbone §2.1, §2.4)
UPDATE messaging.outbox_events SET next_attempt_at = created_at WHERE next_attempt_at IS NULL;
ALTER TABLE messaging.outbox_events
    ALTER COLUMN next_attempt_at SET DEFAULT now(),
    ALTER COLUMN next_attempt_at SET NOT NULL;
CREATE INDEX idx_messaging_outbox_created_brin ON messaging.outbox_events USING brin (created_at);
-- +goose Down  (đảo ngược từng lệnh)
```

**Cố ý KHÔNG thêm:**

- Không thêm `INDEX(channel_id, channel_seq DESC) INCLUDE(...)`. Bản catalog có đề xuất, nhưng DR-10 đã kết luận UNIQUE là đủ; chỉ thêm khi EXPLAIN cho thấy heap fetch đáng kể.
- Không thêm partial index cho timeline chính (`WHERE thread_root_message_id IS NULL`); lý do ở §5.3.
- Không thêm index trên `message_mentions(mentioned_user_id)`: inbox mention thuộc về Notification.

**Lưu ý FK:** `fk_messages_reply_to` và `fk_messages_thread_root` trỏ về `messages(id)`. Khi chỉ dùng tombstone thì không sao. Nếu sau này retention **hard delete**, PostgreSQL sẽ phải quét toàn bảng để kiểm tra FK cho mỗi row bị xoá (GLITCH_03 §5.14). Lúc đó cần bỏ 2 FK này, hoặc thêm index cho `reply_to_message_id`. Quyết định cùng job retention.

---

## 2. API conventions

Giống Community (`{error,message}`, `If-Match`, `Idempotency-Key`, cursor opaque, 404 để che sự tồn tại của tài nguyên không có quyền), cộng thêm:

- Path luôn có `channel_id`, ví dụ `/v1/channels/{channelId}/messages/{messageId}`. Mọi query đều `WHERE id=$m AND channel_id=$c` để chặn IDOR chéo channel.
- **Cursor theo `channel_seq`** (số nguyên công khai, không cần mã hoá): `?before_seq=`, `?after_seq=`, `?around_seq=`.
- Giới hạn: body ≤ 4 000 ký tự, kiểm tra **trước khi** xuống DB (FR-031). Tối đa 10 attachment mỗi message, 20 emoji khác nhau mỗi message, 50 pin mỗi channel.
- Mọi response message dùng chung một DTO:
  `{id, channel_id, seq, author_id, kind, body|null, format, reply_to:{id,seq,author_id}|null, thread:{id,reply_count,last_reply_seq}|null, attachments:[…], reactions:[{emoji,count,me}], edited_at, deleted:bool, pinned:bool, created_at, version}`.
- Profile của tác giả **không** nằm trong DTO. BFF lấy bằng Identity `resolve-batch` (gom distinct author ids của cả trang, 1 call).

---

## 3. API catalog

Phase: **M1** = chat chạy end-to-end · **M2** = threads, pins, revisions, moderation · **M3** = retention, admin.
Perm = bit của Community (`bits.go`).

### 3.1 Messages

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 1 | `POST /v1/channels/{cid}/messages` | Gửi message `{client_message_id, body, format, reply_to_id?, attachment_ids?}` | SEND_MESSAGES (+ATTACH_FILES, +MENTION_EVERYONE) | §5.1 | M1 |
| 2 | `GET /v1/channels/{cid}/messages?before_seq=&limit=50` | History mới nhất / cuộn lên | VIEW_CHANNEL + READ_HISTORY | §5.2, `uq_messages_channel_seq` đọc ngược | M1 |
| 3 | `GET /v1/channels/{cid}/messages?after_seq=&limit=200` | Backfill sau reconnect hoặc khi có gap (FR-024) | như #2 | §5.2, cùng index, đọc xuôi | M1 |
| 4 | `GET /v1/channels/{cid}/messages?around_seq=` | Nhảy tới reply, pin, kết quả search | như #2 | 2 range scan (25 trước, 25 sau) gộp bằng UNION ALL | M2 — IMPLEMENTED |
| 5 | `GET /v1/channels/{cid}/messages/{mid}` | Lấy 1 message (deep link) | như #2 | PK + channel_id | M1 |
| 6 | `PATCH /v1/channels/{cid}/messages/{mid}` | Sửa message của mình, `If-Match` (FR-025, F-017) | tác giả + SEND_MESSAGES (người đang bị mute không sửa được) | §5.4 | M1 |
| 7 | `DELETE /v1/channels/{cid}/messages/{mid}` | Tombstone; tác giả hoặc mod (FR-026) | tác giả / MANAGE_MESSAGES | §5.4 | M1 |
| 8 | `GET /v1/channels/{cid}/messages/{mid}/revisions` | Lịch sử sửa (FR-032) | MANAGE_MESSAGES | `UNIQUE(message_id, revision)` | M2 — IMPLEMENTED |

### 3.2 Reactions

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 9 | `PUT /v1/channels/{cid}/messages/{mid}/reactions/{emoji}/@me` | Thêm reaction, idempotent (FR-029) | ADD_REACTIONS | §5.5 | M1 |
| 10 | `DELETE …/reactions/{emoji}/@me` | Bỏ reaction | VIEW_CHANNEL | §5.5 | M1 |
| 11 | `GET …/reactions/{emoji}?cursor=` | Ai đã react | READ_HISTORY | MX-3, index-only theo `user_id` | M2 — IMPLEMENTED |
| 12 | `DELETE …/reactions/{emoji}` | Mod xoá toàn bộ reaction của 1 emoji | MANAGE_MESSAGES | MX-3 `idx_message_reactions_reactors` | M3 — IMPLEMENTED |

### 3.3 Threads (FR-018, FR-027)

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 13 | `POST /v1/channels/{cid}/messages/{mid}/thread` | Mở thread từ root `{name}` | CREATE_THREADS | `UNIQUE(root_message_id)`; ON CONFLICT trả về thread đã có | M2 — IMPLEMENTED |
| 14 | `GET /v1/channels/{cid}/threads?state=OPEN&cursor=` | List thread trong channel | READ_HISTORY | MX-5 | M2 — IMPLEMENTED |
| 15 | `GET /v1/threads/{tid}/messages?after_seq=&limit=50` | Reply trong thread | READ_HISTORY của channel cha | MX-6 | M2 — IMPLEMENTED |
| 16 | `POST /v1/threads/{tid}/messages` | Reply trong thread (idempotent) | SEND_IN_THREADS, thread đang `OPEN` | §5.1 + `UPDATE threads` (§5.3) | M2 — IMPLEMENTED |
| 17 | `PATCH /v1/threads/{tid}` | Đổi tên, lock, archive, reopen | người tạo / MANAGE_THREADS | PK + version | M2 — IMPLEMENTED |

### 3.4 Pins

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 18 | `PUT /v1/channels/{cid}/pins/{mid}` | Pin (tối đa 50) | MANAGE_MESSAGES | tx: `INSERT pins ON CONFLICT DO NOTHING` + `UPDATE messages SET pinned_at` | M2 — IMPLEMENTED |
| 19 | `DELETE /v1/channels/{cid}/pins/{mid}` | Unpin | MANAGE_MESSAGES | `UNIQUE(channel_id, message_id)` | M2 — IMPLEMENTED |
| 20 | `GET /v1/channels/{cid}/pins` | List pin (≤ 50, không phân trang) | READ_HISTORY | `idx_message_pins_channel_pinned` → PK messages, 1 batch | M2 — IMPLEMENTED |

### 3.5 Read state & unread

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 21 | `PUT /v1/channels/{cid}/read` `{seq}` | Đánh dấu đã đọc tới seq (client debounce ≥ 1s) | VIEW_CHANNEL | §5.6, chỉ ghi khi cursor tiến lên | M1 |
| 22 | `POST /v1/read-states/query` `{channel_ids:[≤500]}` | Badge unread cho sidebar / workspace | (channel ids lấy từ tree #33 đã được Community lọc quyền) | §5.6, 2 query trong 1 batch | M1 |

### 3.6 Attachments (FR-047…FR-049)

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 23 | `POST /v1/channels/{cid}/uploads` `{filename, content_type, size}` | Tạo asset `INITIATED` + presigned PUT (5 phút, ràng buộc `Content-Length` và `Content-Type`) | ATTACH_FILES | INSERT `uploaded_assets`; quota `(owner, created_at DESC)` | M1 |
| 24 | `POST /v1/uploads/{assetId}/complete` | HEAD object, khớp size/type → `UPLOADED`, đưa vào hàng chờ scan | chủ sở hữu asset | PK + version | M1 |
| 25 | `GET /v1/attachments/{assetId}/url` | Presigned GET (5 phút). Chỉ cấp khi `scan_state='CLEAN'`; riêng uploader được xem cả lúc `PENDING` | READ_HISTORY của channel chứa message | `idx_message_attachments_asset_id` → message → authz | M1 |

### 3.7 Internal (không qua public router)

Tất cả nằm sau `X-Glitch-Internal-Key` (`MESSAGING_INTERNAL_API_KEY`; chưa cấu hình → 503). Traefik chặn `/messaging/internal/*` bằng router `messaging-internal-block` (403).

| # | Route | Consumer | Mục đích |
|---|---|---|---|
| 26 | `POST /internal/v1/channels/last-seq` `{channel_ids:[≤500]}` | BFF Home (Community Activity) | Channel nào có hoạt động mới (`channel_sequences.updated_at_source`). IMPLEMENTED |
| 27 | `POST /internal/v1/messages/batch-get` `{ids:[≤100]}` | Notification (click-through), Search | DTO message theo thứ tự request, kèm `moderation_state` chưa che; Messaging không tự kiểm ACL, caller phải recheck. IMPLEMENTED |
| 28 | `POST /internal/v1/users/{uid}/content-deletion` `{cursor?, limit≤500}` | Identity deletion workflow | Tombstone message của user theo batch keyset trên `idx_messages_author_created`, trả `{tombstoned, done, next_cursor}`. IMPLEMENTED |
| 29 | `POST /internal/v1/channels/{cid}/retention-jobs` `{community_id, cutoff_at}` | Community (chính sách retention), công cụ vận hành | Tạo hoặc siết job retention của channel; `cmd/retention-worker` xử lý. IMPLEMENTED (bổ sung ở M3) |
| 30 | `POST /internal/v1/bot-messages` `{channel_id, reply_to_id, client_message_id, body≤4000}` | QA (AI-3, chế độ PUBLIC_REPLY) | GLITCH Assistant trả lời công khai: `kind=BOT`, `body_format=MARKDOWN`, author `message.AssistantUserID` (`01930000-0000-7000-8000-00000000a551`, không phải user Identity). Community lấy từ message được reply (phải ACTIVE, VISIBLE, thuộc community channel; DM không bao giờ nhận). Idempotent theo `client_message_id`: 201 tạo mới, 200 replay, 409 nếu body khác. Chỉ nhận `X-Glitch-Internal-Key` = `MESSAGING_BOT_KEY` (khác key đọc). IMPLEMENTED |
| 31 | `DELETE /internal/v1/channels/{cid}/bot-messages/{mid}` | QA (rút câu trả lời khi bị report hoặc nguồn bị xoá) | Tombstone message của assistant; message của người khác trả 404. `MESSAGING_BOT_KEY`. IMPLEMENTED |
| 32 | `POST /internal/v1/users/{uid}/read-states` `{channel_ids:[≤500]}` | Catch-up (unread ranges, cả bản tin sáng không có token của user) | Mỗi channel một dòng `{channel_id, last_seq, last_read_seq, last_activity_at}` (0 khi chưa có). Caller đã lọc channel qua Community `ReadableChannels`. Read key. IMPLEMENTED |
| 33 | `POST /internal/v1/channels/{cid}/attachments` `{after_seq, limit≤200}` | Lens (AI-9, GL-ADR-066) | File đính kèm của các message ACTIVE và VISIBLE trong channel, theo seq: `{items: [{asset_id, message_id, seq, filename, content_type, size, scan_state, created_at}], next_after_seq}`. `limit` đếm số message có file. Chỉ nhận `MESSAGING_LENS_KEY`. IMPLEMENTED |
| 34 | `POST /internal/v1/channels/{cid}/assets/{aid}/download-url` | Lens | Presigned GET 5 phút (`attachment`, không inline) với `{url, expires_at, content_type, filename, size}`. Điều kiện: asset gắn vào message của đúng channel `cid`; message ACTIVE và VISIBLE; upload chưa bị purge; scan `CLEAN`. Scan còn `PENDING` thì trả `409 SCAN_PENDING`; mọi trường hợp khác trả `404`, để không dò được asset của channel khác. `MESSAGING_LENS_KEY`. IMPLEMENTED |

Các dòng trả về của internal `messages/range` có thêm `pinned: bool` (2026-12-07), để Catch-up ưu tiên tin được pin.

---

## 4. Domain events (outbox)

`message.created` (payload: DTO đầy đủ + `kind` (USER|BOT) + `mentions:{user_ids, role_ids, everyone}` + `reply_to_author_id` + `thread_id`), `message.edited`, `message.deleted`, `reaction.changed {message_id, emoji, count, actor_id, op}`, `thread.created`, `thread.updated {reply_count, last_reply_seq}`, `message.pinned|unpinned`, `read_cursor.advanced` (chỉ đi `rt:user`, không qua SNS).

Payload của realtime **mang luôn DTO đầy đủ**. Client không phải gọi lại HTTP cho mỗi event, nhờ vậy tránh được thundering herd khi một channel có hàng nghìn người online.

---

## 5. Hot paths — query chi tiết

### 5.1 SendMessage (FR-021/022, F-001…F-003, NFR-04)

**Trước BEGIN** (không giữ lock nào):

1. Validate body và kích thước; parse mention theo cú pháp `<@uid>`, `<@&rid>`, `@everyone`.
2. Gọi authz: Community #57, có cache 5s, yêu cầu `SEND_MESSAGES` (+ `ATTACH_FILES` / `MENTION_EVERYONE` nếu dùng). Kết quả trả kèm `community_id`, `channel_type`, `slowmode_seconds`, `muted_until`.
3. Kiểm tra slowmode và rate limit trên Redis bằng `SET NX EX`. Redis lỗi thì cho qua (fail-open) và ghi log, vì đây là chống spam chứ không phải kiểm soát bảo mật.
4. Kiểm tra dedup nhanh bằng 1 lần dò `uq_messages_client_dedup`:
   ```sql
   SELECT id, channel_seq, body_text FROM messaging.messages
    WHERE channel_id=$1 AND author_user_id=$2 AND client_message_id=$3;
   ```
   Nếu tìm thấy và body giống nhau thì trả **200 với message cũ**. Nếu body khác thì trả `409 IDEMPOTENCY_MISMATCH`.

**Transaction** — gửi bằng 1 `pgx.Batch`. Lần đầu message được gửi vào channel, row sequence được tạo luôn trong lúc cấp seq:

```sql
BEGIN;
-- (a) cấp seq; tạo row channel_sequences nếu chưa có → không phụ thuộc event channel.created
INSERT INTO messaging.channel_sequences (id, channel_id, community_id, last_seq, updated_at_source)
VALUES ($seq_row_id, $cid, $community_id, 1, now())
ON CONFLICT (channel_id) DO UPDATE
   SET last_seq = messaging.channel_sequences.last_seq + 1,
       updated_at_source = now()
RETURNING last_seq;

-- (b) message (unique dedup là lưới an toàn khi 2 request trùng chạy song song)
INSERT INTO messaging.messages (id, community_id, channel_id, channel_seq, author_user_id,
       client_message_id, body_text, body_format, reply_to_message_id, thread_root_message_id,
       kind, attachments_count)
VALUES (…);

-- (c) có attachment: chỉ asset của chính author, đã UPLOADED, cùng community, chưa gắn vào message nào
UPDATE messaging.uploaded_assets SET upload_state='FINALIZED', version=version+1
 WHERE id = ANY($asset_ids) AND owner_user_id=$uid AND community_id=$community_id
   AND upload_state='UPLOADED'
RETURNING id;                    -- số row trả về ≠ len($asset_ids) → ROLLBACK, 422
INSERT INTO messaging.message_attachments (…) SELECT … FROM unnest($ids, $positions);

-- (d) mentions (chỉ khi có), multi-row INSERT
-- (e) outbox + notify
INSERT INTO messaging.outbox_events (…) VALUES (…);
SELECT pg_notify('messaging_outbox', '');
COMMIT;
```

- Nếu (b) vi phạm `uq_messages_client_dedup` (2 request trùng chạy song song): **ROLLBACK toàn bộ**. Seq vừa cấp cũng rollback theo nên không tạo lỗ. Sau đó đọc lại message đã có và trả 200 (F-001).
- Không dùng `message_idempotency_keys` ở v1. Unique trên `messages` đã đủ khi bảng chưa partition (GLITCH_03 §5.8). Chỉ dùng tới registry này khi partition theo thời gian.
- Lock trên row `channel_sequences` chỉ giữ trong khoảng (a) → COMMIT, gần như 1 RTT khi dùng pipeline. **Hot channel (F-008):** đo `pg_stat_activity.wait_event = 'transactionid'`. Sequencer trong bộ nhớ dùng `epoch` fencing là ADR riêng, chỉ làm khi có số đo.

### 5.2 History / backfill (FR-023/024, NFR-03)

```sql
-- RTT 1: trang message (đọc ngược trên uq_messages_channel_seq, dừng sau LIMIT)
SELECT id, channel_seq, author_user_id, kind, status, body_text, body_format,
       reply_to_message_id, thread_root_message_id, attachments_count,
       pinned_at, edited_at, created_at, version
  FROM messaging.messages
 WHERE channel_id = $1 AND channel_seq < $2
   AND thread_root_message_id IS NULL            -- §5.3
 ORDER BY channel_seq DESC
 LIMIT 50;

-- RTT 2: 1 pgx.Batch, chỉ gửi các query thật sự cần (dựa vào cột của RTT 1)
SELECT message_id, emoji_key, count FROM messaging.message_reaction_counts
 WHERE message_id = ANY($ids) AND count > 0;                                   -- UNIQUE prefix
SELECT message_id, emoji_key FROM messaging.message_reactions
 WHERE message_id = ANY($ids) AND user_id = $me AND active;                    -- UNIQUE prefix
SELECT a.message_id, a.position, u.id, u.content_type, u.size_bytes, u.width_px, u.height_px,
       u.original_filename, u.scan_state
  FROM messaging.message_attachments a JOIN messaging.uploaded_assets u ON u.id = a.asset_id
 WHERE a.message_id = ANY($ids_with_attachments);                              -- bỏ qua nếu rỗng
SELECT root_message_id, id, reply_count, last_reply_seq, state FROM messaging.threads
 WHERE root_message_id = ANY($ids);                                            -- UNIQUE
SELECT id, channel_seq, author_user_id, left(body_text, 120) FROM messaging.messages
 WHERE id = ANY($reply_to_ids);                                                -- PK, preview của reply
```

- Tombstone: trả `deleted:true, body:null`; giữ nguyên seq (M4).
- Body của message bị `moderation_state <> 'VISIBLE'` chỉ trả cho tác giả hoặc mod.
- `after_seq` (backfill): dùng `channel_seq > $2 ORDER BY channel_seq ASC LIMIT 200` và **không lọc thread replies**, vì gap detector đếm mọi seq của channel. Nếu `last_seq - after_seq > 1000` thì trả `{reset:true}` để client tải lại trang mới nhất thay vì backfill hàng nghìn row.
- Gate **P01** (xem history từ lúc tạo hay từ lúc join): đề xuất xem toàn bộ history nếu có READ_HISTORY. Nếu owner chọn "từ lúc join" thì authz phải trả thêm `history_floor_seq` và query thêm `AND channel_seq >= $floor` (cùng index, không tốn thêm gì).

### 5.3 Threads dùng chung sequence của channel

- Reply trong thread vẫn lấy `channel_seq` của channel cha. Như vậy chỉ có 1 bộ cấp seq, 1 subscription realtime, và gap detection vẫn đúng.
- Timeline chính lọc `thread_root_message_id IS NULL` **trên chính unique index**, không cần partial index riêng. Nếu thread replies chiếm dưới khoảng 20% tổng message, LIMIT 50 chỉ đọc khoảng 55–65 entry. **Đo tỉ lệ này**; nếu vượt 30% thì mới thêm partial timeline index.
- Reply thread: `WHERE thread_root_message_id=$root AND channel_seq > $cursor ORDER BY channel_seq LIMIT 50` dùng MX-6. Index này nhỏ vì chỉ chứa reply.
- Ngay sau INSERT reply, chạy `UPDATE threads SET reply_count=reply_count+1, last_reply_seq=$seq, updated_at=now() WHERE root_message_id=$root AND state='OPEN' RETURNING id` trong **cùng tx**. Nếu trả về 0 row (thread đã khoá) thì ROLLBACK và trả 409.

### 5.3b M2 as built (IMPLEMENTED)

- **Send = 1 RTT.** Toàn bộ send nằm trong một `pgx.Batch`, không có `BEGIN`; PostgreSQL chạy pipeline đến Sync như một implicit transaction:
  1. Cấp seq và insert message trong cùng một CTE, kèm kiểm `reply_to` thuộc cùng channel.
  2. Mentions: 1 statement `unnest`.
  3. Attachments.
  4. Bộ đếm thread, kèm outbox `thread.updated`.
  5. Outbox `message.created` (seq gộp vào payload phía server), rồi `pg_notify`.
- **Hàm `messaging.assert_true`** (migration `00009`) raise `GL001` khi invariant sai: `ATTACHMENT_INVALID`, `THREAD_CLOSED`, `REPLY_INVALID`. Lỗi này abort cả batch, nên seq, message, outbox đều rollback và không tạo lỗ (M3).
- **Edit và delete** mỗi thao tác là 1 batch (CTE `FOR UPDATE`, rồi đọc lại theo PK): revision, xoá body, gỡ pin, outbox, tất cả trong 1 RTT.
- **Pin:** `pg_advisory_xact_lock` theo channel trong cùng batch, nên giới hạn 50 pin là **chính xác** (60 request pin song song thì đúng 50 thành công). `pinned_at` không làm tăng `version` để edit của tác giả không bị 409. Update là HOT.
- **`reply_to`:** phải là message cùng channel; Enrich chỉ hiện preview khi cùng channel. Trước đây preview 120 ký tự có thể lộ sang channel khác.
- **Đổi state thread:** người tạo được đổi tên và archive thread của mình. Lock, reopen bằng PATCH, hoặc sửa thread của người khác cần `MANAGE_THREADS`.
- **Reply vào thread ARCHIVED thì thread tự mở lại** (kiểu Discord). Ai có `SEND_IN_THREADS` cũng làm được.
  - Thao tác này atomic trong send batch: `state=OPEN`, `archived_at=NULL`.
  - `thread.updated` có thêm `reopened:true`.
  - Thread LOCKED vẫn trả 409 `THREAD_CLOSED` và rollback cả seq.
- **#11 ai đã react:** gồm một gate theo PK và Index Only Scan trên MX-3 (`message_id, emoji_key, user_id) WHERE active`), phân trang keyset theo `user_id`, cursor opaque.
  - Key được chuẩn hoá giống add/remove, nên `❤️` và `❤` là một.
  - Response chỉ có `user_ids`; profile do BFF gộp.
- **EXPLAIN** (ANALYZE, BUFFERS) với `enable_seqscan=off`, seed 20k message trong 1 channel (20% là reply), 50 channel × 400 message, 3k thread, 60 pin. Không query nào có Seq Scan hay Sort node.

| Query | Index | Buffers | Thời gian |
|---|---|---|---|
| around | `uq_messages_channel_seq` | 9 | 0.06 ms |
| thread list | MX-5 | 3–4 | 0.03–0.05 ms |
| thread replies | MX-6 | 14 | 0.05 ms |
| revisions | Index Scan Backward | 3 | 0.02 ms |
| pins list | — | 147 | 0.12 ms |
| send | — | 20 | 0.28 ms |
| pin | — | 24 | 0.39 ms |

### 5.4 Edit / Delete (F-017, F-018)

```sql
BEGIN;
UPDATE messaging.messages
   SET body_text=$new, content_revision=content_revision+1, edited_at=now(),
       version=version+1, updated_at=now()
 WHERE id=$mid AND channel_id=$cid AND author_user_id=$uid
   AND status='ACTIVE' AND version=$if_match
RETURNING content_revision, version;          -- 0 row → 409 (hoặc 404 nếu không tồn tại)
INSERT INTO messaging.message_revisions (id, message_id, revision, editor_user_id, previous_body, new_body, edited_at) …;
-- mentions mới → INSERT ON CONFLICT DO NOTHING; outbox message.edited {content_revision}
COMMIT;
```

- Delete: set `status='DELETED', body_text=NULL, deleted_at, delete_reason`. Đồng thời **xoá body trong revisions** (`UPDATE message_revisions SET previous_body=NULL, new_body=NULL WHERE message_id=$1`), vì nội dung đã xoá không được tồn tại ở bảng khác. Unpin luôn nếu message đang được pin.
- Consumer (Search, Realtime) dùng `content_revision` làm external version. Event đến trễ có revision cũ hơn thì không thể làm message sống lại (F-018).

### 5.5 Reactions (FR-029)

```sql
BEGIN;
INSERT INTO messaging.message_reactions (id, message_id, user_id, emoji_key, active, reacted_at)
VALUES ($id, $mid, $uid, $emoji, true, now())
ON CONFLICT (message_id, user_id, emoji_key) DO UPDATE
   SET active=true, reacted_at=now(), removed_at=NULL, version=message_reactions.version+1
 WHERE NOT message_reactions.active
RETURNING id;                                  -- 0 row → đã react rồi → COMMIT, 204, không đếm lại
INSERT INTO messaging.message_reaction_counts (id, message_id, emoji_key, count)
VALUES ($cid, $mid, $emoji, 1)
ON CONFLICT (message_id, emoji_key) DO UPDATE SET count = message_reaction_counts.count + 1
RETURNING count;
-- outbox reaction.changed (chỉ Redis)
COMMIT;
```

- Giới hạn 20 emoji khác nhau mỗi message: dò `UNIQUE(message_id, emoji_key)` trước khi thêm emoji mới.
- Message viral: tất cả cùng cập nhật 1 row `count`. Chấp nhận vì việc này chỉ xảy ra trong 1 transaction ngắn. Nếu đo thấy contention thì chuyển sang ghi delta và gộp mỗi giây.

### 5.6 Read state & unread (FR-052)

```sql
-- #21: chỉ ghi khi cursor tiến lên; không đổi cột nào có index → HOT update
INSERT INTO messaging.read_cursors (id, user_id, channel_id, last_read_seq, read_at)
VALUES ($id, $uid, $cid, $seq, now())
ON CONFLICT (user_id, channel_id) DO UPDATE
   SET last_read_seq = EXCLUDED.last_read_seq, read_at = now(),
       device_sync_version = read_cursors.device_sync_version + 1, updated_at = now()
 WHERE read_cursors.last_read_seq < EXCLUDED.last_read_seq
RETURNING device_sync_version;                 -- 0 row → no-op, không publish

-- #22: 1 batch, 2 range lookup trên index unique
SELECT channel_id, last_seq, updated_at_source FROM messaging.channel_sequences WHERE channel_id = ANY($ids);
SELECT channel_id, last_read_seq FROM messaging.read_cursors WHERE user_id = $uid AND channel_id = ANY($ids);
```

- `unread = last_seq − last_read_seq`, hiển thị dạng "99+". Đây là số **xấp xỉ** vì có tính cả thread reply và message đã xoá. Chấp nhận như vậy để tránh phải COUNT trên `messages`.
- **Badge mention** (số đỏ) lấy từ Notification, không tính ở Messaging.
- `read_cursor.advanced` publish lên `rt:user:{uid}` để các thiết bị khác của user tắt badge (FR-043).

---

### 5.7 M3 as built (IMPLEMENTED 2026-11-18)

- **Tombstone = 2 statement trong 1 transaction** cho mọi đường xoá (#7 user/mod, #28 account deletion, retention):
  1. Khoá `FOR NO KEY UPDATE`, để FK check của reply/reaction/pin (chỉ cần `KEY SHARE`) không bị chặn. Statement này xoá body, đưa asset sang `PURGE_PENDING`, phát mỗi message một event `message.deleted` (payload thống nhất: `community_id`, `reason`), gọi `pg_notify`. Event id do app sinh (UUIDv7) và được ghép theo ordinality.
  2. `TombstoneCleanupSQL` chạy với snapshot mới: xoá body trong `message_revisions`, gỡ pin, xoá `body` khỏi các event outbox chưa publish. Phải tách statement vì revision hoặc pin do transaction song song commit trong lúc statement 1 chờ khoá sẽ không nằm trong snapshot của statement 1 (READ COMMITTED). Có integration test cho race edit↔delete.
  - Thứ tự khoá luôn theo `(channel_id, channel_seq)`, nên #28 và retention không deadlock nhau. 40P01/40001 được retry cả transaction (tối đa 3 lần).
- **#28 content deletion:** batch keyset `(created_at, id) DESC` trên `idx_messages_author_created`, xoá luôn `read_cursors` của user. Gọi lại sau khi mất response là idempotent: không tombstone thêm, không phát event. Reaction giữ `user_id`, vì không chứa nội dung và Identity hiển thị tài khoản là "đã xoá"; thêm index `(user_id)` cho mỗi reaction chỉ phục vụ một thao tác hiếm, nên không làm.
- **Retention:** `message_retention_jobs` có lease (`lease_owner`, `lease_until`), mỗi channel tối đa một job mở (`uq_message_retention_jobs_open_channel`). Mỗi window là một statement trên `uq_messages_channel_seq`, khoá theo seq, dừng tại message đầu tiên có `created_at >= cutoff`, và kiểm tra lại `status` trên dòng đã khoá nên không tombstone lại message đã bị xoá. Nếu đồng hồ giữa các instance lệch, job dừng sớm và giữ lại nhiều hơn.
  - **Policy mới nhất thắng:** enqueue lại sẽ thay cutoff, nên nới policy (7 → 90 ngày) là dừng xoá ngay.
  - Job mới bắt đầu từ cursor của job DONE gần nhất (`idx_message_retention_jobs_done_channel`), không quét lại từ seq 0.
  - Guard tenant nằm ngay trong SQL: không tạo hoặc sửa job nếu `channel_sequences.community_id` hay job đang mở thuộc community khác, tức là không ghi gì rồi mới trả 404.
  - `MinAge` là 1 giờ.
- **D-M5 đã chốt:** retention **tombstone**, không hard delete, nên các FK tự tham chiếu `fk_messages_reply_to`/`fk_messages_thread_root` vẫn hợp lệ và không cần quét toàn bảng.
- **Purge object S3:** `cmd/asset-scanner` chạy thêm janitor. Nó claim asset `PURGE_PENDING` có `purge_after` đã đến hạn (`idx_uploaded_assets_purge_pending`), đẩy `purge_after` lên làm lease, gọi `DeleteObject` ngoài transaction (idempotent), rồi đánh dấu `PURGED`. `purge_after` dùng đồng hồ DB.
- **#12:** một statement (reaction → count, cùng thứ tự lock với add/remove). Count bị trừ đúng số reaction đã gỡ, không đặt cứng về 0, nên một add commit trong lúc clear chờ khoá vẫn giữ được +1 (có test race). Event `reaction.changed {op:"clear"}` mang count thật. Clear lần hai là no-op.
- **Key internal tách theo caller:** `MESSAGING_INTERNAL_API_KEY` chỉ cho đọc (#26/#27, dùng bởi BFF và Notification). `MESSAGING_CONTENT_DELETION_KEY` chỉ cho #28 (Identity). `MESSAGING_RETENTION_KEY` chỉ cho retention (Community). Key phải ≥ 32 ký tự, không được là placeholder, và ba key phải khác nhau, nếu không service fail-fast khi khởi động. Nhờ vậy BFF bị lộ key cũng không xoá được nội dung.
- **Moderation (§5.2):** DTO có `moderation_state` và `redacted`. Cùng quy tắc được áp cho file đính kèm (#25 trả 404 cho người không phải tác giả/mod) và cho event (`message.edited` không mang body khi message không VISIBLE). Message không `VISIBLE` bị che body và attachment với người không phải tác giả. `MANAGE_MESSAGES` chỉ được hỏi khi trang thật sự có message như vậy (1 lần gọi Community có cache cho mỗi channel); Community lỗi thì che (fail closed). Preview `reply_to` của message không `VISIBLE` luôn rỗng.
- **SNS (event-backbone §2.5):** `cmd/outbox-relay` publish `message.*`, `thread.*` lên topic LocalStack khi có `SNS_TOPIC_ARN`, kèm attribute `event_type`, `community_id`. Client chỉ chấp nhận đúng các host LocalStack, từ chối `amazonaws.com` và mọi host khác. Redis được publish trước nên LocalStack chết không làm chậm realtime; lỗi ở bên nào cũng khiến event được retry. Consumer khử trùng theo `event_id`, client khử trùng theo seq.
- **Migration:** 00010 chạy với `lock_timeout = 5s`, thêm CHECK ở dạng `NOT VALID`; 00011 VALIDATE trong transaction riêng (`SHARE UPDATE EXCLUSIVE`).
- **Test:** race edit↔delete (revision), pin↔delete, retention↔user delete (giữ `reason`), clear↔add (count), body bị che trong event, outbox scrub, cô lập key, F-002 (mất response rồi retry), F-003 (`pg_terminate_backend` khi send đang chờ lock seq → không ACK, không row, không event, không lỗ seq), #28 nhiều batch + idempotent, retention dừng ở cutoff + reclaim lease hết hạn + mất lease, #12, janitor, EXPLAIN của 4 statement mới (không Seq Scan trên `messages`).

## 6. Quyết định cần owner chốt

| ID | Câu hỏi | Đề xuất |
|---|---|---|
| D-M1 | P01: history từ lúc tạo channel hay từ lúc join | **Đang áp dụng đề xuất** (toàn bộ history với READ_HISTORY). Vẫn là câu hỏi mở của owner: nếu chọn "từ lúc join" thì Community #57 trả `history_floor_seq` và query thêm `AND channel_seq >= $floor` |
| D-M2 | Thread reply dùng chung `channel_seq` | **Đã làm** (§5.3b) |
| D-M3 | Chưa có virus scanner, trong khi asset `PENDING` thì không ai tải được | **Đã làm stub** (`cmd/asset-scanner`, không phải AV). ClamAV vẫn là ADR riêng |
| D-M4 | `channels.message_count/last_message_id` bên Community | **Đã làm**: không cập nhật theo từng message; Home lấy từ #26 |
| D-M5 | Hard delete khi retention xử lý FK tự tham chiếu | **Đã chốt: tombstone** (§5.7). Object đính kèm bị purge khỏi storage |

## 7. Thứ tự build

0. **P0 của event-backbone**: Community internal #57/#59, relay, Redis.
1. Migration `00007`, auth middleware (copy từ Community: `auth/verify.go` + `identityclient`), authz client có cache.
2. #1 send, #2/#3 history/backfill, #5 get → chat cơ bản có thể chạy (kèm relay để realtime có dữ liệu).
3. #21/#22 read state → sidebar unread.
4. #6/#7 edit/delete, #9/#10 reactions.
5. #23–#25 attachments + scanner stub.
6. M2: threads, pins, revisions, around.

## 8. Definition of done

- **Concurrency:**
  - F-001: 100 request gửi song song với cùng `client_message_id` → chỉ có 1 row, và mọi ACK trả cùng id/seq.
  - 50 người gửi đồng thời vào 1 channel → seq liên tục, không lỗ.
  - F-017: 2 lần edit song song → 1 thành công, 1 nhận 409.
  - React và bỏ react song song → `count` khớp với số row `active`.
- **Failure:**
  - F-002: drop response sau khi commit → client retry nhận lại đúng message cũ.
  - F-003: kill DB trước commit → không có ACK, không có event ma.
- **Trạng thái (2026-11-18):** concurrency và F-001/F-002/F-003/F-017 có integration test. EXPLAIN mới chạy trên seed 20k–100k row (§5.3b, §5.7), **chưa** chạy ở quy mô 10M; p99 NFR-03/04 chưa đo.
- **EXPLAIN (ANALYZE, BUFFERS):** seed 10M message, 1 channel 1M message, 20% là thread reply. Các query §5.1–§5.6 **không được có Seq Scan hay Sort node**. Ghi lại `shared hit/read` và p95 vào PR. NFR-03: p99 history ≤ 300ms; NFR-04: p99 send ≤ 500ms.
- Cập nhật `current-repository-map.md` theo từng nhóm route.
