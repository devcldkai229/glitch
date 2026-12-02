# 03 · Gửi tin nhắn: không mất, không trùng, đúng thứ tự

> **Trạng thái:** IMPLEMENTED: GL-ADR-009, 027, 031.
> **Code:** `services/messaging/internal/application/sendmessage`, `internal/adapters/outbound/postgres/send_pipeline.go`, `internal/relay`; migrations 00002, 00003, 00009.

## 1. Bài toán

Gửi tin nhắn là thao tác nhiều nhất của hệ thống chat, và là thứ người dùng cảm nhận rõ nhất. Yêu cầu:

1. **Không mất:** server đã trả "OK" thì tin chắc chắn được lưu và sẽ tới mọi người trong kênh.
2. **Không trùng:** mạng chập, client gửi lại thì không hiện hai tin giống nhau.
3. **Đúng thứ tự:** mọi người trong kênh thấy tin theo cùng một thứ tự.
4. **Nhanh:** p99 ở mức vài chục ms phía server.
5. **Đúng quyền:** chỉ người có quyền `SEND_MESSAGES` (và `ATTACH_FILES`, `MENTION_EVERYONE` khi cần) mới gửi được. Kênh riêng tư thì người ngoài thấy 404, không phải 403, để không lộ kênh có tồn tại.
6. **Đồng bộ phía sau:** người đang mở kênh thấy tin ngay (WebSocket); người được nhắc tên nhận thông báo; tin được đưa vào tìm kiếm.

## 2. Khái niệm

### 2.1 Sequence theo kênh (`channel_seq`)

Mỗi kênh có một bộ đếm `last_seq`. Mỗi tin nhận số kế tiếp: 1, 2, 3, … Số này là **thứ tự chuẩn** của kênh:

- Client sắp tin theo `channel_seq`, không theo giờ. Giờ của các máy lệch nhau; hai tin cùng mili-giây thì không biết cái nào trước.
- Client biết mình **bị hụt** tin: đang có tin 41, nhận được tin 43, vậy thiếu 42. Khi đó client hỏi server "cho tôi các tin sau 41" (*backfill* với `after_seq`).
- `UNIQUE (channel_id, channel_seq)`: không bao giờ có hai tin cùng số.

Vì sao không dùng một sequence toàn cục của PostgreSQL? Sequence toàn cục không cho biết "thiếu tin nào trong kênh này". Bộ đếm theo kênh cũng không làm các kênh tranh nhau: mỗi kênh một dòng, khoá riêng.

### 2.2 Client message id (idempotency của tin nhắn)

Client sinh `client_message_id` (UUID) **trước khi gửi** và dùng cùng id khi gửi lại. Server có `UNIQUE (channel_id, author_user_id, client_message_id)`:

- gửi lại cùng id, cùng nội dung → trả về tin đã có (đánh dấu `replayed`);
- cùng id, nội dung khác → `IDEMPOTENCY_MISMATCH`: client có bug, không được lặng lẽ chấp nhận.

Nhờ đó UI có thể hiện tin ngay (*optimistic*: hiện mờ trước khi server xác nhận) rồi khớp lại bằng `client_message_id` khi server trả lời.

### 2.3 Pipeline mode và transaction ngầm

Bình thường một transaction gồm `BEGIN` → câu 1 → câu 2 → … → `COMMIT`. Mỗi câu là một vòng mạng app↔DB (round trip, RTT). Với 6 câu thì mất 8 RTT.

**Pipeline** (`pgx.Batch`) gửi **tất cả câu trong một lần**, kết thúc bằng một `Sync`. PostgreSQL chạy mọi câu trước `Sync` như **một transaction ngầm**: câu nào lỗi thì toàn bộ rollback. Kết quả: atomic như transaction nhưng chỉ tốn **1 RTT**.

### 2.4 `assert_true` trong SQL

Hàm `messaging.assert_true(điều_kiện, 'MÃ_LỖI')` ném lỗi khi điều kiện sai. Nhờ đó các kiểm tra như "tin được trả lời phải thuộc cùng kênh" hay "sticker phải còn hoạt động" chạy **bên trong** pipeline: lỗi là rollback cả lô, không cần một vòng đọc trước.

### 2.5 Durable trước, realtime sau

GL-ADR-009: **commit (tin + seq + outbox) trước khi trả lời**, còn việc đẩy qua WebSocket là *best-effort* (cố gắng hết sức, có thể rớt). Client rớt tin realtime thì backfill. Hệ thống không bao giờ tuyên bố "exactly-once end-to-end".

## 3. Thiết kế

### 3.1 Luồng

```
Client                Messaging (Go)                                   PostgreSQL           Community (gRPC)
  │ POST /v1/channels/{cid}/messages {client_message_id, body, …}        │                      │
  │──────────────────►│ 1. validate (độ dài, định dạng, sticker XOR file) │                      │
  │                   │ 2. resolve user (Cognito subject → user_id; cache) │                      │
  │                   │ 3. tính quyền cần: SEND_MESSAGES [+ SEND_IN_THREADS│                      │
  │                   │    + MENTION_EVERYONE + ATTACH_FILES]              │                      │
  │                   │──────────────── Check(user, channel, need) ───────────────────────────────►│
  │                   │◄──────────────── allowed / scoped / DM info ───────────────────────────────│
  │                   │    không được phép → 404 (không lộ kênh)            │                      │
  │                   │ 4. tra client_message_id đã có? → trả tin cũ        │                      │
  │                   │ 5. PIPELINE (1 RTT, 1 transaction ngầm):           │                      │
  │                   │    a. upsert channel_sequences → last_seq+1         │                      │
  │                   │       + assert reply/sticker hợp lệ                 │                      │
  │                   │       + INSERT messages (channel_seq = last_seq)    │                      │
  │                   │    b. INSERT mentions (một câu, unnest mảng)        │                      │
  │                   │    c. gắn attachment đã quét an toàn                │                      │
  │                   │    d. cập nhật thread / DM / sticker gần đây        │                      │
  │                   │    e. INSERT outbox (message.created + mentions)    │─────────────────────►│
  │◄──────────────────│ 6. 201 + tin (seq)                                  │                      │
                       ▼
          outbox-relay (SKIP LOCKED) ──► Redis rt:ch:{cid} ──► Realtime ──► WebSocket người đang mở kênh
                                     └─► SNS ──► SQS ──► Notification (nhắc tên), Search (index), Discovery
```

### 3.2 Vì sao cấp seq bằng `INSERT … ON CONFLICT DO UPDATE`

```sql
INSERT INTO channel_sequences (…, channel_id, last_seq) VALUES (…, $cid, 1)
ON CONFLICT (channel_id) DO UPDATE SET last_seq = channel_sequences.last_seq + 1
RETURNING last_seq
```

- Kênh mới (chưa có dòng) → tạo dòng với `last_seq = 1`. Kênh đã có → tăng 1. Một câu cho cả hai trường hợp.
- Câu này **khoá dòng của kênh** cho tới hết transaction ngầm. Hai người gửi cùng lúc vào một kênh thì xếp hàng; ai commit trước lấy số nhỏ hơn. Đây là cái giá phải trả để có thứ tự tuyệt đối trong kênh.
- Khoá chỉ giữ trong lúc PostgreSQL *thực thi* lô câu, **không bao giờ qua một vòng mạng của client** (nhờ pipeline). Đó là lý do một kênh bận vẫn chịu được nhiều tin mỗi giây.
- Có lỗi ở bất kỳ câu nào sau (trùng client id, reply không hợp lệ) thì số vừa cấp cũng rollback. **Không có lỗ hổng** trong dãy seq.

### 3.3 Kiểm quyền: hỏi Community, đừng tự tính

Community là authority về quyền (GL-ADR-010). Messaging gọi `Check` qua **gRPC** (GL-ADR-027: HTTP/2, kết nối giữ sẵn, protobuf) vì đây là đường nóng: mỗi tin một lần hỏi.

- **Cache quyết định ngắn hạn** theo (user, kênh, quyền cần), có tách khoá giữa `Check` đơn và `check-batch`. Một bug cũ (R-23) dùng chung khoá làm mất thông tin mute; đã sửa và có test hồi quy.
- **Circuit breaker:** Community chậm hoặc chết thì sau 5 lỗi breaker mở; Messaging trả 503 ngay thay vì để mọi request treo tới timeout (R-28). **Vẫn fail closed:** không bao giờ "cho gửi vì không hỏi được".
- **DM (tin riêng 1-1):** Messaging tự cấp quyền (GL-ADR-031). Community trả về thông tin cuộc trò chuyện; người lạ nhắn được, trừ khi bị chặn hoặc người nhận tắt nhận DM.

### 3.4 Kiểm dedup hai lần

- **Bước 4 (đọc trước):** đường nhanh cho lần gửi lại thông thường; không tốn một lần cấp seq.
- **Trong pipeline (`UNIQUE`):** bắt hai request cùng `client_message_id` tới cùng lúc. Request sau vi phạm unique, cả lô rollback (kể cả seq), và code chuyển lỗi thành "đã có", trả về tin của request trước.

### 3.5 Giao tin đi

Relay của Messaging claim outbox bằng `FOR UPDATE SKIP LOCKED`, rồi:

- publish lên **Redis pub/sub** `rt:ch:{channel}` cho Realtime (DM thì gửi vào stream riêng `rt:user:{id}` của hai người, không bao giờ vào kênh công khai);
- publish **một bản bền** lên **SNS** cho các consumer cần chắc chắn nhận (Notification, Search, Discovery);
- lỗi thì backoff `min(5 phút, 1 s × 2^attempts)`.

Hai đường có tính chất khác nhau, và đó là chủ ý:

| | Redis pub/sub | SNS → SQS |
|---|---|---|
| Ai nghe | Realtime (người đang mở app) | Notification, Search, Discovery |
| Bền | Không: ai không nghe lúc đó thì mất | Có: SQS giữ tới 4 ngày, có DLQ |
| Độ trễ | ~ms | ~100 ms – vài giây |
| Bù khi mất | Client backfill theo `after_seq` | SQS giao lại; consumer dedup bằng inbox |

### 3.6 Sửa, xoá, thread, đã đọc

- **Sửa:** tăng `content_revision`, lưu bản cũ vào `message_revisions` (`UNIQUE (message_id, revision)`), outbox `message.edited`.
- **Xoá:** xoá mềm (status), outbox `message.deleted`. Có job retention và job xoá dữ liệu người dùng (account erasure).
- **Thread:** tin trả lời trong thread vẫn mang `channel_seq` của kênh cha; bộ đếm và tin cuối của thread cập nhật trong cùng pipeline.
- **Đã đọc:** `read_cursors.last_read_seq` theo (user, kênh) là seq cuối đã đọc. "Có tin chưa đọc" là phép so `channel_sequences.last_seq > last_read_seq`, không cần đếm dòng tin nhắn.

## 4. Trade-off

| Quyết định | Được gì | Mất gì |
|---|---|---|
| Seq theo kênh bằng khoá dòng | Thứ tự tuyệt đối, phát hiện hụt tin, không lỗ hổng | Một kênh cực bận bị giới hạn bởi tốc độ xếp hàng trên một dòng |
| Pipeline 1 RTT thay cho BEGIN…COMMIT | Nhanh gấp ~8 lần về số vòng mạng; khoá ngắn | SQL phức tạp hơn (CTE, `assert_true`), khó debug hơn |
| `client_message_id` do client sinh | Gửi lại an toàn; UI hiện tin ngay | Client phải giữ id qua các lần thử |
| Commit trước, realtime best-effort | Không bao giờ mất tin đã báo OK | Realtime có thể rớt; client phải backfill |
| Hỏi Community mỗi lần gửi (có cache ngắn) | Quyền luôn từ một nguồn; thu hồi quyền có hiệu lực nhanh | Phụ thuộc mạng vào Community; cần breaker và cache |
| 404 thay vì 403 cho kênh không có quyền | Không lộ kênh riêng tư | Debug khó hơn một chút |
| Redis cho realtime, SNS cho durable | Mỗi đường tối ưu cho việc của nó | Hai đường phải vận hành và theo dõi |

## 5. Phương án đã loại

- **Thứ tự theo `created_at`:** giờ các máy lệch nhau, không phát hiện được hụt tin. Loại.
- **Kafka làm log tin nhắn** (thứ tự theo partition): thêm một cluster nặng; GL-ADR-011 chọn SNS/SQS, Kafka chỉ khi cần replay hoặc log có partition.
- **Đẩy realtime trực tiếp từ request** (không qua outbox): request trả OK rồi crash trước khi publish thì tin không bao giờ được đẩy, và người được nhắc tên không bao giờ được báo. Loại.
- **Exactly-once qua WebSocket:** không làm được qua mạng không ổn định. Thay bằng seq + backfill.

## 6. Khi có sự cố

| Sự cố | Kết quả |
|---|---|
| Client mất mạng sau khi server commit | Client gửi lại cùng `client_message_id` → nhận tin cũ, không trùng |
| Hai thiết bị gửi cùng id cùng lúc | Một thắng; cái còn lại nhận tin của cái thắng |
| Community chết | Breaker mở → 503 ngay; tin không được gửi (fail closed) |
| Redis chết | Tin vẫn được lưu; realtime ngừng; client backfill khi kết nối lại |
| SNS chết | Outbox giữ sự kiện, retry; thông báo và tìm kiếm trễ, không mất |
| Relay chết | Sự kiện nằm trong outbox; relay khác (hoặc chính nó khi lên lại) giao tiếp |

## 7. Đo đạc

SLO gửi tin (`slo.yml`): tỉ lệ lỗi của `POST /v1/channels/{cid}/messages` với cảnh báo đốt error budget nhanh/chậm, và p99 độ trễ (`MessageSendSlow`). Chi tiết ở [10 · Độ tin cậy và quan sát](10-do-tin-cay-va-quan-sat.md).

## 8. Còn mở

- Trace chưa nối xuyên outbox ở Messaging (R-12): span của consumer là span mới. Cần sửa 12 câu SQL trên đường gửi tin, làm cẩn thận với EXPLAIN và E2E.
