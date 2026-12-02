# GLITCH — SLO, observability và hạ cấp (GL-ADR-049/050/051)

> Trạng thái (2026-12-02):
> - **IMPLEMENTED:** log, trace và metric ở cả 13 Go deployable (`libs/go/platform/obs`) và ở BFF (`apps/web/src/instrumentation.ts`, `@vercel/otel`).
> - **IMPLEMENTED:** trace xuyên outbox cho Broadcast, Commerce và Payment.
> - **SLO và luật cảnh báo:** mới có cho hành trình Live, quà và nạp Coin.
> Stack local: `pnpm dev:up -- -WithObs` → Grafana http://localhost:3001 (dashboard *GLITCH — SLOs, RED and resilience*), Jaeger http://localhost:16686, Prometheus http://localhost:9090, Alertmanager http://localhost:9097.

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
| Community authz (Messaging, Realtime) | Fail closed; breaker mở sau 5 lỗi liên tiếp → 503 ngay (Messaging), từ chối subscribe ngay (Realtime) | IMPLEMENTED (2026-12-02) |

## 5. Quy ước khi thêm route hoặc service

- Bọc mux bằng `obs.HTTP("<service>", mux)`, và gọi `obs.Setup` cùng `obs.ServeMetrics` trong mọi `cmd/*`. Package nằm ở `libs/go/platform/obs` (GL-ADR-050), không copy vào service.
- Client gọi service khác: dùng `obs.Client(timeout)` cùng `obs.NewBreaker(service, target)`. Các câu trả lời hợp lệ (404, 403, lỗi validate) bọc bằng `obs.Benign` để không làm breaker mở.
- Sự kiện outbox:
  - Lưu `events.TraceParent(ctx)` vào cột `trace_parent`.
  - Relay publish bằng attribute CloudEvents (GL-ADR-051).
  - Consumer gọi `events.Extract`.
- Giao dịch nhiều service dùng `libs/go/platform/saga` (GL-ADR-054). Mỗi bước phải idempotent, và bước nào có tác dụng phụ phải khai `Compensate`.

## 6. <a id="saga"></a>Saga: nạp Coin (GL-ADR-053/054) và mua gói (GL-ADR-057)

| Tín hiệu | Ý nghĩa | Xử lý |
|---|---|---|
| `saga_transitions_total{saga="topup.v1",outcome="RETRY"}` tăng | Payment hoặc ledger lỗi tạm thời | Xem breaker `payment` và trace của bước |
| Saga `COMPENSATED` | Đơn không được trả, hoặc đã trả nhưng không cộng được Coin và đã hoàn tiền | Đọc `commerce.saga_steps` của đơn đó |
| Saga `FAILED` | Bù trừ lỗi quá 20 lần: **cần người xử lý** | Xem intent ở Payment; hoàn tiền tay nếu cần, không sửa số dư trực tiếp |
| `SagaFailed` (page) / `SagaCompensationsHigh` (ticket) | Saga kết thúc FAILED / hơn 20 % saga bị bù trừ trong 15 phút | Đọc `saga_steps` của các instance đó; với `packbuy.v1`, so `commerce.pack_orders` với `cosmetics.grants` (grant_key `order:{id}:…`) |
| Dead letter ở `payment.outbox_events` | Callback tới Commerce lỗi 12 lần | Commerce vẫn tự đọc Payment khi người mua quay lại, và saga vẫn tự kiểm khi tới deadline |

## 7. Việc tiếp theo (PLANNED)

1. Span cho truy vấn pgx và go-redis.
2. Nối receiver `page` / `ticket` của Alertmanager (`deploy/docker/observability/alertmanager/alertmanager.yml`) vào một kênh thật. Alertmanager đã chạy trong profile `obs` (http://localhost:9097). SLO cho gửi tin nhắn (Messaging p99) và đăng nhập.
3. Outbox của Identity, Community, Messaging, Notification, Subscription và Publishing chưa lưu `trace_parent`. Consumer vẫn mở span mới.
