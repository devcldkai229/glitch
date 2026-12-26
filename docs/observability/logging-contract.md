# Logging contract (GL-ADR-061)

Mọi process của GLITCH ghi log một dòng JSON cho mỗi sự kiện, ra stderr. Collector đọc các dòng này (`filelog/services`) và đẩy vào Loki. Xem ở Grafana, dashboard **GLITCH — Logs**.

## 1. Trường bắt buộc

| Trường | Kiểu | Ví dụ | Ghi chú |
|---|---|---|---|
| `time` | RFC 3339, có nano giây và múi giờ | `2026-12-02T19:32:53.03+07:00` | Collector dùng làm timestamp |
| `level` | `DEBUG` \| `INFO` \| `WARN` \| `ERROR` | `WARN` | Collector map sang `severity_text` |
| `msg` | chuỗi **hằng** | `payment: webhook signature rejected` | Có tiền tố `<package>:`. Không nhét id hay giá trị vào msg, vì như vậy không group được |
| `service` | tên deployable | `payment` | Thành nhãn Loki `service_name` |
| `unit` | process trong service | `api`, `outbox-relay`, `worker` | Thành nhãn Loki `service_instance_unit` |

## 2. Trường correlation (có khi log có context)

| Trường | Khi nào có | Nguồn |
|---|---|---|
| `trace_id`, `span_id` | Có span đang hoạt động (request HTTP hoặc gRPC, consumer event) | `traceHandler` đọc `trace.SpanContextFromContext(ctx)` |
| `request_id` | Mọi request vào và mọi hop sau đó | Header `X-Request-Id` hợp lệ, hoặc UUIDv7 tự sinh. Mang theo qua baggage `glitch.request_id` |
| `correlation_id` | Như trên; mặc định bằng request_id | Baggage `glitch.correlation_id`. Một luồng nghiệp vụ dài (saga) có thể giữ cùng một correlation id qua nhiều request |
| `causation_id` | Consumer của event | `ce_id` của CloudEvent đã gây ra việc này (`events.Extract`) |

**Quy tắc:** muốn có các trường này thì gọi `slog.InfoContext(ctx, …)`, `WarnContext` hoặc `ErrorContext`. Code cũ dạng printf dùng `obs.Logf(ctx, format, args…)`: msg giữ chuỗi đã format, trường `log_template` giữ format để gom nhóm, level WARN nếu format nói về lỗi. `slog.Info` không có ctx và `log.Printf` vẫn ra JSON, nhưng **không** có trace_id. Code mới phải dùng biến thể `Context`.

## 3. Trường theo ngữ cảnh

Chỉ dùng key snake_case. Giá trị là id ổn định, số đếm, mã lỗi hoặc tên trạng thái:

- **Được log:** `order_id`, `intent_id`, `saga`, `step`, `state`, `attempt`, `status`, `duration_ms`, `route`, `method`, `provider`, `reason`, `code`, `body_bytes`, `count`.
- **Không bao giờ log:** body, payload, token, refresh, password, secret, signature, checksum, cookie, authorization, api_key, card_number, cvc, webhook_url, credential, email, nội dung tin nhắn, prompt hay answer của AI.

## 4. Redaction: hai lớp

1. **Trong process** (`libs/go/platform/obs/redact.go`, mọi log Go đều đi qua):
   - **Theo key.** Tên khớp chính xác, `_suffix` hoặc `prefix_` của danh sách trên thì giá trị bị thay bằng `[REDACTED]`. Vẫn cho phép `token_use`, `tokens`, `token_count`, `body_bytes`.
   - **Theo giá trị.** JWT, `Bearer …`, `hooks.slack.com/services/…`, khoá AWS `AKIA…`/`ASIA…`, header `x-glitch-internal-key` và `x-api-key`, và dãy 13–19 chữ số hợp lệ Luhn (số thẻ) đều bị thay bằng `[REDACTED]`, kể cả khi nằm trong chuỗi lỗi.
2. **Trong Collector** (`filter/secrets`): bản ghi có thông điệp hoặc trường nào vẫn khớp JWT, Slack hook, bearer hoặc URL có mật khẩu bị **bỏ cả dòng**, không ship đi. Mỗi lần bỏ là một lần redaction ở lớp 1 có lỗi, nên có alert `SecretInLogs`.

Test: `TestLogRedaction` (`libs/go/platform/obs/telemetry_test.go`). Bản live: `tools/obs-verify.py --live` quét `tools/run-logs`. Cả đường ống (Collector → Loki → alert, che dữ liệu, truy vấn của dashboard): `tools/obs-verify.py --logs`, khoảng 90 giây trong container tạm.

### Khi tiến trình sập

Go panic, `fatal error` và Python traceback không đi qua logger JSON. Collector gom các dòng đó thành **một bản ghi**, đặt `crash="true"`, `severity_text="FATAL"`, lấy tên từ tên file (`moderation-worker.err.log` → `service_name="moderation-worker"`) và che dòng `DETAIL:` của Postgres vì nó chứa giá trị của hàng dữ liệu. Alert `ServiceCrashLogged` đọc nhãn này.

## 5. Mức log

| Mức | Dùng cho | Ví dụ |
|---|---|---|
| `DEBUG` | Mỗi request thành công (`msg=http`) | Tắt mặc định để giảm chi phí; bật bằng `LOG_LEVEL=debug` |
| `INFO` | Vòng đời process, chuyển trạng thái nghiệp vụ quan trọng | `saga: ended`, `listening on` |
| `WARN` | Request 5xx (`msg=http`), lỗi tạm thời có retry, bị từ chối vì bảo mật | `webhook signature rejected`, breaker đổi trạng thái |
| `ERROR` | Lỗi cần người xem (trên 30 dòng trong 10 phút thì có alert `ErrorLogBurst`) | Bù trừ thất bại, dead letter |
| `FATAL` | Do Collector đặt cho panic và traceback; code không tự ghi mức này | `panic: …` |

## 6. Theo ngôn ngữ

| Runtime | Trạng thái | Việc còn lại |
|---|---|---|
| Go (13 deployable) | **IMPLEMENTED** | 161 `log.Printf` có ctx đã thành `obs.Logf`; 175 lời gọi lúc khởi động (không có ctx) giữ nguyên |
| Worker Go (relay, worker, scanner) | **IMPLEMENTED** | Cùng handler; consumer có `causation_id` |
| Python (7 service AI, `glitch_ai.telemetry`) | **IMPLEMENTED** | Contract trên stderr; `bind_context` từ `traceparent`/`X-Request-Id` (middleware HTTP); trong span, `trace_id`/`span_id` là của span đang chạy, unit `api`/`indexer`/`chunker`; redaction key và giá trị; không log prompt/answer. Consumer SQS chưa gắn trace từng message (PLANNED) |
| BFF trang vận hành (`apps/ops`) | **IMPLEMENTED** | `src/server/log.ts` (`service=ops-bff`): upstream 5xx, không gọi được, hoặc từ chối token của console. Route đã bỏ id. Gửi OTLP khi có `OTEL_EXPORTER_OTLP_ENDPOINT`. Chưa có `trace_id` (BFF này chưa mở span) |
| Service chạy trong container (compose profile `apps`) | **PLANNED** | Collector mới đọc `tools/run-logs`; log container cần receiver `docker` hoặc `filelog` trên thư mục log của Docker |
| Next.js BFF | **IMPLEMENTED** | `src/lib/log.ts` (`service=web-bff`, `unit=bff`): stderr + OTLP/HTTP tới Collector (hàng đợi 1000, 2 s, drop khi đầy); redaction cookie/session/email/token |

## 7. Truy vấn mẫu (Loki)

```logql
{service_name="payment"} | severity_text=~"ERROR|WARN"
{service_name="payment"} |= "signature"
{service_name=~".+"} | trace_id="4bf92f3577b34da6a3ce929d0e0e4736"
{service_name="commerce", service_instance_unit="outbox-relay"} |= "credit_coins"
{service_name=~".+"} | crash="true"
```

Nhãn index chỉ có `service_name`, `service_instance_unit` và `deployment_environment`. `trace_id`, `request_id` và mọi trường khác là **structured metadata**, không phải nhãn, nên số stream giữ ở mức thấp.
