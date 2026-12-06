# GLITCH — SLO, observability và hạ cấp (GL-ADR-049/050/051)

> Trạng thái (2026-12-02):
> - **IMPLEMENTED:** log, trace và metric ở cả 13 Go deployable (`libs/go/platform/obs`) và ở BFF (`apps/web/src/instrumentation.ts`, `@vercel/otel`).
> - **IMPLEMENTED:** trace xuyên outbox cho Broadcast, Commerce và Payment.
> - **SLO và luật cảnh báo:** mới có cho hành trình Live, quà và nạp Coin.
> - **Từ GL-ADR-061 (2026-12-02):** hệ thống observability đầy đủ nằm ở [docs/observability/](../observability/README.md): logging contract, tracing, Alert Catalog theo 6 kênh Slack, SLO Catalog, runbooks và Definition of Done. Nhãn `severity: page|ticket` đã được thay bằng `priority` P0–P3 cùng `channel`; runbook đầy đủ nằm ở [runbooks.md](../observability/runbooks.md).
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
| <a id="message-send"></a>Gửi tin nhắn | tỷ lệ `POST /v1/channels/{cid}/messages` **không** trả 5xx; p99 latency | **99,9 %**; p99 < 500 ms | `MessageSendErrorBudgetFastBurn` (page), `…SlowBurn` (ticket), `MessageSendSlow` |
| <a id="login"></a>Đăng nhập | tỷ lệ `POST /auth/login` **không** trả 5xx (sai mật khẩu là 4xx, không tính); p95 latency | **99,5 %**; p95 < 1,5 s | `LoginErrorBudgetFastBurn` (page), `LoginSlow` |
| <a id="ledger"></a>Tính đúng của tiền | tổng mọi bút toán = 0, cache ví = tổng bút toán của ví | **100 %** (không có error budget) | `LedgerImbalance` (page) |

Luật nằm ở `deploy/docker/observability/rules/slo.yml`; kiểm bằng `tools/obs-verify.py` (promtool check, unit test, routing). Tỷ lệ lỗi bằng 0 (không phải rỗng) khi có lưu lượng mà không có 5xx. Số liệu local chỉ dùng để chẩn đoán, không phải cam kết production.

## 3. Runbook ngắn

- **Gửi quà 5xx tăng:**
  - Xem panel *5xx ratio by route*, rồi panel *Circuit breakers*.
  - Breaker `broadcast` mở thì Broadcast Control đang lỗi (gift-policy). Commerce trả `unavailable` (503) ngay, không treo 3 s cho mỗi request.
  - Tìm trace trong Jaeger theo route `POST /v1/broadcasts/{id}/gifts`.
- **Gửi tin nhắn 5xx hoặc chậm:**
  - Xem breaker `messaging → community` (Community authz) trên panel *Circuit breakers*. Breaker mở thì Community đang lỗi; Messaging trả 503 ngay theo thiết kế.
  - Nếu chỉ chậm: xem trace của route trong Jaeger. Phần lớn thời gian thường nằm ở transaction ghi seq, tin nhắn và outbox.
- **Đăng nhập 5xx:** Identity không truy cập được Postgres (tài khoản, refresh token) hoặc khoá ký; service khác không lấy được JWKS của Identity. Mọi service fail closed với 503. Không có cách vòng qua; kiểm Postgres và Identity.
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
| Mất object storage | S3 thật: bucket private có versioning (giữ bản cũ 30 ngày) | IMPLEMENTED (2026-12-04) |
| PayOS (Payment) | Timeout 5 s, retry GET, breaker; tạo link không rõ kết quả → reconciler; huỷ vẫn thành công local; refund retry có backoff | IMPLEMENTED (GL-ADR-058) |
| Payment Service (Commerce, Subscription) | Breaker + timeout 8 s; saga retry; đơn mồ côi được quét lại sau 2 phút | IMPLEMENTED (GL-ADR-058/059) |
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

## 6b. <a id="payment"></a>Thanh toán: Payment Service (GL-ADR-058/059/060)

Cảnh báo nằm ở `deploy/docker/observability/rules/payment.yml`, kênh `#alerts-payment` (chữ ký webhook thì vào `#alerts-security`); P0/P1 được sao thêm sang `#alert-critical` (GL-ADR-061). Các nhãn "page" và "ticket" bên dưới tương ứng với P1 và P2/P3. Mọi lệnh dưới đây gọi route nội bộ của Payment (`http://127.0.0.1:8096`) kèm `X-Glitch-Internal-Key` của Payment. Không sửa trạng thái trong DB bằng tay.

- <a id="payment-webhook-signature"></a>**PaymentWebhookSignatureFailures (page).** Có ≥ 5 webhook sai chữ ký trong 5 phút. Không webhook nào trong số đó được áp dụng.
  - Vừa đổi checksum key: kiểm `PAYOS_CHECKSUM_KEY` của Payment có khớp kênh merchant không.
  - Không đổi gì: có người đang gửi webhook "đã thanh toán" giả. Xem log `payment: webhook signature rejected` (có `client` và `reason`), chặn IP ở edge nếu cần. Tiền không bị ảnh hưởng: trạng thái chỉ đổi từ webhook đúng chữ ký hoặc khi hỏi lại PayOS.
- <a id="payment-amount-mismatch"></a>**PaymentWebhookAmountMismatch (page).** Một webhook đúng chữ ký nhưng số tiền khác intent: không được áp dụng (`payment.provider_events.outcome = AMOUNT_MISMATCH`). Đối chiếu với giao dịch phía PayOS. Reconciler vẫn hỏi trạng thái link; nếu PayOS báo PAID với số tiền khác thì cần người xử lý.
- <a id="payment-failures"></a>**PaymentFailureRateHigh (page).** Hơn 30 % payment mới bị FAILED trong 10 phút. Xem phân bố `failure_code` (`PROVIDER_UNAVAILABLE`, `LINK_NOT_CREATED`: PSP lỗi; `CARD_*`: phía người dùng).
- <a id="payment-provider-down"></a>**PaymentProviderUnavailable (page).** Breaker `payos` mở, hoặc hơn 50 % lời gọi lỗi hoặc timeout. Hệ thống tự hạ cấp:
  - tạo link timeout → intent PENDING `link_state UNKNOWN`, reconciler tự xử lý;
  - owner huỷ → huỷ local, intent vẫn được lên lịch đối soát;
  - PENDING quá hạn 30 phút → EXPIRED `PSP_UNREACHABLE`, vẫn được hỏi lại; tiền về muộn thì tự hoàn.
  
  Không cần thao tác; theo dõi `payment.provider_calls` để biết khi PSP trả lời lại.
- <a id="payment-reconcile"></a>**PaymentReconcileUnresolved (ticket).** Có intent chưa được PayOS xác nhận sau hạn + 30 phút. Reconciler hỏi tiếp tới 7 ngày. Nếu PayOS sống mà vẫn không xác nhận, đối chiếu tay với sao kê.
- <a id="payment-refund-failed"></a>**PaymentRefundFailed (page).** Một refund bỏ cuộc sau 12 lần: người dùng đang bị nợ tiền. Sửa nguyên nhân (PSP), rồi chạy `POST /internal/v1/refunds/{id}/retry` với body `{"operator_id":"<id của bạn>"}`. PayOS thật không có API refund công khai; khi đó hoàn bằng chuyển khoản và ghi lại bằng `POST /internal/v1/intents/{id}/refunds` (header `Idempotency-Key`, `reason: OPERATOR`).
- <a id="payment-late-success"></a>**PaymentLateSuccessUnrefunded (page) / PaymentLateSuccessRefunds (ticket).** Tiền về sau khi đơn đã đóng thì owner tự hoàn (saga `payrefund.v1`). Có khoản quá 1 giờ chưa hoàn nghĩa là owner không xử lý: xem log `arrived after the … closed`, rồi hoàn tay như trên (`reason: LATE_PAYMENT`). Ticket nhiều lần liên tiếp nghĩa là deadline 20 phút quá ngắn so với ngân hàng.
- **SagaStepStuck (page).** Một bước không được bù trừ (cộng Coin, áp invoice, đóng đơn) vẫn lỗi sau số lần cho phép. Bước này retry mãi (tối đa 5 phút một lần); xem `saga_steps` của instance và lỗi trong `last_error`.
- **Dead letter của Payment:** dùng `GET /internal/v1/outbox/dead-letters`, rồi `POST /internal/v1/outbox/dead-letters/replay` (body `{"event_ids":[…]}`). Có hai kênh: `callback` (owner) và `bus` (Notification).
- **Ai trả tiền cho cái gì:** `payment.intent_transitions` (lịch sử từng bước kèm nguồn: api, owner, webhook, reconcile, refund, operator), `payment.provider_calls` (mọi lời gọi PSP, đã làm sạch), `payment.provider_events` (inbox webhook).

## 7. Việc tiếp theo (PLANNED)

1. Span cho truy vấn pgx và go-redis.
2. Slack: 6 receiver theo kênh (GL-ADR-061). Mỗi receiver đọc webhook từ `observability/alertmanager/secrets/slack_<receiver>` (gitignored). Còn lại: mỗi kênh một webhook riêng (owner tạo), và on-call khi có môi trường thật.
3. Outbox của Community và Messaging chưa lưu `traceparent` (các service khác đã lưu từ 2026-12-02). Consumer vẫn mở span mới.
