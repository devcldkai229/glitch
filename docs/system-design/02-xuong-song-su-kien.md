# 02 · Xương sống sự kiện: outbox, SNS/SQS, inbox

> **Trạng thái:** IMPLEMENTED: GL-ADR-009, 011, 050, 051, 052.
> **Code:** bảng `outbox_events` và `cmd/outbox-relay` ở mỗi service; `libs/go/platform/events`; `deploy/docker/localstack/init/01_bootstrap.sh`; `contracts/asyncapi/*.yaml`.

## 1. Bài toán

Khi một việc xảy ra ở service A, thường có nhiều service khác cần biết:

- tin nhắn mới → Realtime đẩy cho người đang xem, Notification báo người được nhắc tên, Search đưa vào chỉ mục, Discovery tính kênh đang sôi động;
- người dùng xoá tài khoản → mọi service xoá dữ liệu của người đó, rồi báo lại cho Identity;
- thanh toán thành công → service chủ giao hàng, Notification báo người trả.

Nếu A gọi thẳng B, C, D trong request:

- A chậm theo service chậm nhất, và A hỏng theo service hỏng;
- A phải biết mọi người nghe, nên thêm một người nghe là phải sửa A;
- và lỗi nguy hiểm nhất, **dual write:** A ghi DB xong, gọi B thì crash. DB nói "đã xảy ra", B không bao giờ biết. Hoặc ngược lại: A báo B trước rồi ghi DB thất bại, B tin một chuyện không có thật.

**Yêu cầu:** ghi DB và báo đi phải **cùng thành công hoặc cùng thất bại**; người nghe được thêm bớt mà không sửa người phát; một người nghe chết không ảnh hưởng ai khác.

## 2. Khái niệm

### 2.1 Transactional outbox

```
BEGIN
  UPDATE/INSERT dữ liệu nghiệp vụ
  INSERT INTO outbox_events (event_id, event_type, payload, trace_parent, next_attempt_at, …)
COMMIT
```

Sự kiện là **một dòng trong cùng DB**, ghi trong cùng transaction. Hai thứ cùng commit hoặc cùng rollback: hết dual write. Một tiến trình riêng (**relay**) đọc các dòng chưa gửi và gửi đi.

### 2.2 Pub/sub với SNS và SQS

- **SNS (topic):** "loa phát thanh". Người phát gửi một lần, SNS nhân bản tới mọi người đăng ký.
- **SQS (queue):** "hộp thư" của *một* người nghe. Giữ tin cho tới khi người nghe xử lý xong và xoá. Người nghe chết thì tin chờ trong hộp.
- **Fan-out:** một topic `glitch-local-domain-events` → nhiều queue (`glitch-local-notification`, `-search`, `-community-discovery`, `-identity`, …).
- **Filter policy:** mỗi queue khai báo loại sự kiện mình cần (theo attribute `event_type`). SNS chỉ gửi đúng loại đó, nên người nghe không phải tải rồi bỏ.
- **Visibility timeout (30 s):** đang xử lý thì tin bị "ẩn" với người nghe khác; xử lý không xong trong 30 s thì tin hiện lại để thử lần nữa.
- **DLQ (dead-letter queue):** tin thất bại 5 lần thì chuyển sang hàng đợi "thư chết" để người xem xét, không làm tắc hàng đợi chính.

Ở local, SNS/SQS là **LocalStack** (giả lập AWS trong Docker). Code không đổi khi lên AWS thật.

### 2.3 At-least-once và inbox

Relay có thể gửi một sự kiện rồi crash trước khi đánh dấu "đã gửi", nên sự kiện được gửi lại. SQS cũng có thể giao một tin hai lần. **Mọi người nghe phải chịu được sự kiện tới nhiều lần:**

- **Inbox:** `consumer_inbox(event_id PRIMARY KEY)`. Xử lý trong transaction: `INSERT inbox ON CONFLICT DO NOTHING`; đã có thì bỏ qua.
- **Idempotent tự nhiên:** đặt trạng thái thay vì cộng dồn; `UNIQUE` theo nguồn (vd Notification `UNIQUE (recipient, source_event_id, type)`).

### 2.4 CloudEvents và W3C traceparent

- **CloudEvents 1.0:** chuẩn mô tả sự kiện (`id`, `source`, `type`, `time`, `subject`, `data`). GLITCH dùng **binary mode** trên SNS/SQS (metadata nằm trong *message attributes*, body giữ nguyên định dạng cũ) và **structured mode** khi gửi qua HTTP (cả sự kiện là một JSON, như callback của Payment).
- **W3C `traceparent`:** chuỗi `00-<trace-id>-<span-id>-01` dùng để nối các đoạn của một "dấu vết" (trace) đi qua nhiều service. Outbox lưu `traceparent` của request đã gây ra sự kiện; relay và người nghe **tiếp tục cùng trace đó**. Trong Jaeger, ta nhìn thấy một đường liền: request → ghi DB → relay → SNS → consumer.

## 3. Thiết kế

### 3.1 Luồng

```
Service A                                  LocalStack / AWS                          Consumer B
┌───────────────────────────┐
│ request ─► BEGIN           │
│   ghi nghiệp vụ            │
│   INSERT outbox_events     │
│ COMMIT                     │
│                            │
│ outbox-relay (vòng lặp):   │
│  SELECT … WHERE published_at IS NULL AND next_attempt_at <= now()
│   ORDER BY next_attempt_at LIMIT 50 FOR UPDATE SKIP LOCKED
│  publish ─────────────────────────► SNS topic ──(filter event_type)──► SQS queue B ──► B.Handle
│  thành công: published_at = now()            (RawMessageDelivery)        │ visibility 30 s     │ BEGIN
│  lỗi: attempts+1, next_attempt_at = now()+backoff                        │ 5 lần lỗi → DLQ     │  INSERT inbox ON CONFLICT
│  quá N lần: dead letter (giữ lại, phát lại bằng API)                     │                     │  xử lý
└────────────────────────────┘                                            │                     │ COMMIT → xoá tin SQS
```

### 3.2 Relay

- **`FOR UPDATE SKIP LOCKED`:** chạy hai relay cùng lúc (scale ngang, hoặc lúc deploy chồng nhau) không gửi trùng một lô và không chờ nhau.
- **Index một phần (partial index):** `(next_attempt_at) WHERE published_at IS NULL`. Index chỉ chứa dòng *chưa gửi*, nên luôn nhỏ, dù bảng có hàng triệu dòng đã gửi.
- **Backoff mũ có trần:** Messaging `min(5 phút, 1 s × 2^n)`; Commerce, Payment `min(1 phút, 500 ms × 2^n)`.
- **Dead letter:** Commerce sau 10 lần, Payment sau 12 lần: `failure_code = 'dead_letter'`, `next_attempt_at = 'infinity'`. Có API `GET /internal/v1/outbox/dead-letters` và `POST …/replay`, kèm metric và cảnh báo `outbox_dead_letters`.
- **Dùng giờ của DB:** `next_attempt_at` lấy `now()` của PostgreSQL, không lấy giờ của app. Một lỗi cũ (R-26): giờ app chạy nhanh hơn DB làm relay "không thấy" sự kiện tới hạn.
- **Dọn dẹp:** dòng đã gửi được xoá định kỳ (Commerce mỗi giờ), để bảng không phình.

### 3.3 Đường nào cho loại tin nào

| Đích | Công nghệ | Dùng cho | Đảm bảo |
|---|---|---|---|
| Người đang mở app | Redis pub/sub (`rt:ch:*`, `rt:user:*`, `rt:comm:*`, `rt:live:*`) | Tin mới, typing, hiệu ứng quà, gợi ý cập nhật | Best-effort; client tự backfill |
| Service khác, cần chắc chắn | SNS → SQS | Notification, Search, Discovery, xoá tài khoản | At-least-once, giữ 4 ngày, DLQ |
| Service chủ của một quy trình (callback) | HTTP POST CloudEvent có khoá nội bộ | Payment → Commerce / Subscription | At-least-once, retry, dead letter |

**Vì sao Payment gọi callback HTTP mà không dùng SNS cho owner?** Callback chỉ có *một* người nhận đã biết trước, và người nhận cần xác thực bằng khoá riêng. HTTP trực tiếp đơn giản và dễ truy vết hơn. Bản cho Notification vẫn đi SNS (kênh `bus`), vì đó là fan-out.

### 3.4 Envelope

Body trên SNS/SQS:

```json
{ "event_id": "uuidv7", "event_type": "message.created", "schema_version": 1,
  "community_id": "…", "channel_id": "…", "occurred_at": "2026-12-02T10:00:00Z",
  "payload": { … } }
```

Kèm attributes: `event_type` (để lọc), `ce_id`, `ce_source`, `ce_type`, `ce_time` (CloudEvents), `traceparent`.

- `schema_version`: người nghe từ chối phiên bản lớn hơn phiên bản mình hiểu (đánh dấu poison, để vào DLQ) thay vì hiểu sai.
- **Payload chỉ chứa thứ người nghe cần.** Ví dụ `message.created` mang `mentions.user_ids` để Notification không phải gọi lại Messaging; nhưng DM chỉ gửi vào stream riêng, và Search bỏ qua DM (GL-ADR-031).

### 3.5 Hợp đồng sự kiện là code được kiểm

`contracts/asyncapi/<service>.yaml` liệt kê mọi loại sự kiện. `tools/contracts-check.mjs` (chạy trong CI) kiểm mọi loại được khai báo đều có code thật sự phát ra. Khai báo một sự kiện không còn tồn tại thì CI đỏ (GL-ADR-052).

### 3.6 Saga cũng dựa trên outbox

Saga (file 05) không thay thế outbox; nó dùng outbox. Payment đổi trạng thái → outbox → callback → `Signal` saga. Saga chờ thì không giữ transaction nào; sự kiện tới thì đánh thức nó.

## 4. Trade-off

| Quyết định | Được gì | Mất gì |
|---|---|---|
| Outbox thay vì gọi trực tiếp | Không dual write; người phát không phụ thuộc người nghe | Độ trễ thêm (chu kỳ relay 250 ms – 1 s); thêm bảng và tiến trình |
| SNS/SQS thay vì Kafka (GL-ADR-011) | Có sẵn trên AWS, không vận hành cluster; DLQ, filter có sẵn | Không replay toàn bộ lịch sử; thứ tự không đảm bảo giữa các tin |
| At-least-once + inbox | Đơn giản, đúng | Mọi consumer phải viết inbox hoặc idempotent |
| Redis pub/sub cho realtime | ~ms, rẻ | Mất tin khi không ai nghe; phải có backfill |
| Mỗi consumer một queue | Consumer chậm không ảnh hưởng consumer khác | Nhiều queue phải tạo và theo dõi |
| Trace đi qua outbox | Thấy trọn hành trình của một sự kiện | Cột `trace_parent` mọi outbox; Messaging/Community chưa ghi (R-12) |

**Về thứ tự:** SNS/SQS chuẩn không giữ thứ tự. Người nghe không được giả định thứ tự; họ dựa vào `occurred_at`, version, revision hoặc seq mang trong payload (vd `message.edited` mang `content_revision`). Thứ tự tuyệt đối chỉ tồn tại *trong một kênh* (seq), không phải trên bus.

## 5. Khi có sự cố

| Sự cố | Kết quả |
|---|---|
| Relay chết | Sự kiện nằm trong outbox; relay sống lại thì gửi tiếp |
| SNS/LocalStack chết | Relay lỗi → backoff → dead letter nếu quá lâu; phát lại bằng API |
| Consumer chết | Tin chờ trong SQS tối đa 4 ngày |
| Consumer lỗi một tin cụ thể | 5 lần → DLQ của queue đó; các tin khác vẫn chạy |
| Tin trùng | Inbox bỏ qua |
| LocalStack restart | Queue và filter tạo lại bằng script bootstrap (idempotent). Restart xoá luôn dữ liệu S3 (R-02) |

## 6. Còn mở

- **R-12:** Messaging và Community chưa ghi `traceparent` vào outbox (các service khác đã có).
- **Thứ tự trên bus:** nếu sau này cần thứ tự theo khoá (vd theo user), dùng SQS FIFO với `MessageGroupId`, hoặc Kafka (cần ADR mới).
