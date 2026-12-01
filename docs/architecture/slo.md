# GLITCH — SLO, observability và hạ cấp (GL-ADR-049)

> Trạng thái: **IMPLEMENTED cho Commerce và Broadcast** (2026-12-01). Các service khác chưa gắn `obs` (PLANNED, xem mục 6).
> Stack local: `pnpm dev:up -- -WithObs` → Grafana http://localhost:3001 (dashboard *GLITCH — SLOs, RED and resilience*), Jaeger http://localhost:16686, Prometheus http://localhost:9090.

## 1. Tín hiệu mỗi service phát ra

| Tín hiệu | Cách làm | Ghi chú |
|---|---|---|
| Log | `slog` JSON ra stderr, có `service`, `unit`, kèm `trace_id`/`span_id` khi có span; `log.Printf` cũ cũng đi qua handler này | Không bao giờ log body, token, query string. `LOG_LEVEL`, `LOG_FORMAT=text` khi dev |
| Trace | OpenTelemetry; server span đặt tên theo **route pattern** (`POST /v1/broadcasts/{id}/gifts`); client nội bộ gửi `traceparent` | Bật khi có `OTEL_EXPORTER_OTLP_ENDPOINT`; lấy mẫu `OTEL_TRACES_SAMPLER_ARG` (mặc định 1 khi chạy local) |
| Metric | Prometheus trên cổng loopback riêng (`METRICS_ADDR`; mặc định Commerce 9094/9294, Broadcast 9093/9293). Traefik không bao giờ route tới cổng này | RED theo route (nhãn là pattern, không chứa id, nên số nhãn có giới hạn), breaker, outbound, outbox, đối soát sổ cái |

## 2. SLO

| Hành trình | SLI | Mục tiêu (30 ngày) | Luật |
|---|---|---|---|
| <a id="gift-send"></a>Gửi quà | tỷ lệ `POST /v1/broadcasts/{id}/gifts` **không** trả 5xx | **99,9 %** (error budget 0,1 % ≈ 43 phút/tháng) | `GiftSendErrorBudgetFastBurn` (14,4×, cửa sổ 1 h + 5 m, page); `…SlowBurn` (6×, 6 h + 30 m, ticket) |
| <a id="latency"></a>Gửi quà | p95 latency | < 300 ms | `KeyRouteSlow` |
| Bảng xếp hạng | p95 `GET /v1/leaderboards` | < 200 ms (đọc từ read model Redis) | `KeyRouteSlow` |
| Vào xem live | p95 `ticket` / `playback` | < 250 ms | `KeyRouteSlow` |
| <a id="outbox"></a>Overlay quà, bảng xếp hạng cập nhật | sự kiện outbox chờ lâu nhất | < 5 s | `OutboxLagging`, `OutboxDeadLetters` |
| <a id="ledger"></a>Tính đúng của tiền | tổng mọi bút toán = 0, cache ví = tổng bút toán của ví | **100 %** (không có error budget) | `LedgerImbalance` (page) |

Luật nằm ở `deploy/docker/observability/rules/slo.yml`; kiểm bằng `promtool check rules` (12 luật). Số liệu local chỉ dùng để chẩn đoán, không phải cam kết production.

## 3. Runbook ngắn

- **Gửi quà 5xx tăng:**
  - Xem panel *5xx ratio by route*, rồi panel *Circuit breakers*.
  - Breaker `broadcast` mở thì Broadcast Control đang lỗi (gift-policy). Commerce trả `unavailable` (503) ngay, không treo 3 s cho mỗi request.
  - Tìm trace trong Jaeger theo route `POST /v1/broadcasts/{id}/gifts`.
- **Outbox chậm hoặc có dead letter:**
  - `outbox_publish_failures_total` theo `event_type` cho biết loại sự kiện đang lỗi; thường do Redis live hoặc SNS.
  - Sửa nguyên nhân trước, rồi phát lại: `GET /internal/v1/outbox/dead-letters`, sau đó `POST /internal/v1/outbox/dead-letters/replay` (body `{"event_ids":[…]}`, hoặc rỗng để phát lại tất cả). Gọi kèm internal key của Commerce.
  - Sự kiện bị đẩy sang dead letter sau **10** lần thử, với backoff tối đa 1 phút.
- **Sổ cái lệch:**
  - Đây là lỗi nghiêm trọng. Dừng việc trả thưởng và refund, chạy lại đối soát (relay chạy mỗi 5 phút), đối chiếu `ledger_entries` của các ví lệch.
  - Không sửa số dư trực tiếp; chỉ ghi giao dịch `ADJUSTMENT` hai chiều.

## 4. <a id="degradation"></a>Ma trận hạ cấp

| Phụ thuộc hỏng | Hành vi | Trạng thái |
|---|---|---|
| Redis của read model bảng xếp hạng | Đọc thẳng Postgres (cache 30 s), không có "hạng của tôi" | IMPLEMENTED (GL-ADR-047) |
| Broadcast Control (khi Commerce gửi quà) | Breaker mở sau 5 lỗi liên tiếp → 503 ngay; đóng thử lại sau 10 s | IMPLEMENTED |
| Identity (resolve người dùng) | Breaker + cache 60 s cho user đã resolve | IMPLEMENTED (Commerce) |
| Cosmetics (đồng bộ catalog quà) | Breaker; catalog cũ vẫn dùng tiếp, lần đồng bộ sau thử lại | IMPLEMENTED |
| Redis live (relay) | Sự kiện ở lại outbox, retry có backoff, sau 10 lần thành dead letter | IMPLEMENTED |
| LocalStack S3 mất dữ liệu | `pnpm s3:restore` từ snapshot | IMPLEMENTED (tool) |
| Community authz (Messaging, Realtime) | Fail closed (đã có), chưa có breaker | PLANNED |

## 5. Quy ước khi thêm route hoặc service

- Bọc mux bằng `obs.HTTP("<service>", mux)` và gọi `obs.Setup` cùng `obs.ServeMetrics` trong mọi `cmd/*`.
- Client gọi service khác: `obs.Client(timeout)` + `obs.NewBreaker(service, target)`. Các câu trả lời hợp lệ (404, 403, lỗi validate) bọc bằng `obs.Benign` để không làm breaker mở.
- Package copy nguyên vẹn từ `services/commerce/internal/platform/obs`; `tools/check-cachex-sync.mjs` sẽ fail khi bản copy bị lệch.

## 6. Việc tiếp theo (PLANNED)

1. Gắn `obs` vào Identity, Community, Messaging, Realtime, Publishing, Media, Cosmetics, Subscription và Notification (copy package, mỗi service 3–4 dòng wiring).
2. BFF Next.js: tạo `traceparent` cho mỗi request gửi xuống service, để một trace đi từ trình duyệt tới DB.
3. Trace qua outbox: lưu `traceparent` khi ghi sự kiện và tiếp tục trace khi relay publish (SNS/SQS và Redis).
4. Instrument pgx và go-redis bằng span cho truy vấn.
5. Alertmanager và kênh nhận cảnh báo; SLO cho Messaging (gửi tin nhắn p99) và cho đăng nhập.
