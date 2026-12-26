# GLITCH — Master Observability Design System (GL-ADR-061)

> Trạng thái: 2026-12-02, đọc từ code. Mỗi mục được đánh dấu **IMPLEMENTED**, **PARTIAL** hoặc **PLANNED**.
> Môi trường đang chạy: local (`env=local`). Chưa có production; mọi số liệu ở đây là để chẩn đoán, không phải cam kết.

Tài liệu này là điểm vào. Các tài liệu chi tiết:

| Tài liệu | Nội dung |
|---|---|
| [logging-contract.md](logging-contract.md) | Schema log JSON cho Go, Next.js, Python và worker; redaction |
| [tracing.md](tracing.md) | Trace end-to-end, propagation qua HTTP, gRPC, outbox, SNS/SQS; Request, Correlation, Event và Causation ID |
| [metrics.md](metrics.md) | Quy ước đặt tên, kiểm soát cardinality, RED/USE/Golden Signals, metric nghiệp vụ, exemplar |
| [business-observability.md](business-observability.md) | Thành công kỹ thuật khác thành công nghiệp vụ, theo từng domain |
| [security-audit.md](security-audit.md) | Audit trail bảo mật tách khỏi telemetry ứng dụng |
| [pipeline.md](pipeline.md) | Collector, sampling, retention, backpressure, persistent buffer, chi phí, self-monitoring, external watchdog |
| [performance.md](performance.md) | Đồng hồ bấm giờ SQL, kết quả đo, gộp lượt đọc, từ chối khi quá tải, giới hạn khi rất nhiều người cùng bấm |
| [slo-catalog.md](slo-catalog.md) | SLI/SLO theo hành trình người dùng, error budget, multi-window multi-burn-rate |
| [alert-catalog.md](alert-catalog.md) | Mọi alert theo 6 kênh Slack, P0–P3, routing, inhibition |
| [dashboards.md](dashboards.md) | Dashboard Registry |
| [runbooks.md](runbooks.md) | Runbook cho từng alert |
| [definition-of-done.md](definition-of-done.md) | Observability Definition of Done cho mọi coding agent |

## 1. Kiến trúc

```
 Ứng dụng           Go services (13 deployable, libs/go/platform/obs) · Next.js BFF (@vercel/otel) · Python AI (glitch_ai.telemetry) · LiveKit
     │
 Instrumentation    OTel SDK (trace) · slog JSON + redaction (log) · Prometheus client (metric + exemplar) · LiveKit /metrics
     │                         │                                   │
     ▼ OTLP :4318              ▼ stderr → tools/run-logs/*.err.log ▼ /metrics (pull)
 ┌──────────────── OTel Collector (glitch-otel-collector) ───────┐   Prometheus (scrape 15 s, rules 15 s)
 │ memory_limiter → filter/secrets → resource(env) → batch       │        │
 │ persistent queue (file_storage) · self metrics :8888          │        │ alerts
 └──────────┬───────────────────────────────┬────────────────────┘        ▼
            ▼ OTLP gRPC                     ▼ OTLP HTTP              Alertmanager ──► Slack (6 kênh)
         Jaeger (traces)                 Loki (logs)                     ▲
            └───────────── Grafana (dashboard, Explore, correlation) ────┘
                                                                  tools/obs-watchdog.py (ngoài stack) ──► #alert-critical
```

**Vì sao chọn như vậy:**

- **Một gateway telemetry duy nhất (Collector).** Service chỉ biết `127.0.0.1:4318`. Đổi backend (Jaeger sang Tempo, Loki sang Elastic) chỉ phải sửa một file YAML, không đụng tới 13 service. Đây là ý "không xây stack trùng lặp": Prometheus, Jaeger, Grafana và Alertmanager đã có từ GL-ADR-049, và GL-ADR-061 chỉ thêm Collector cùng Loki.
- **Jaeger, không thêm Tempo.** Jaeger đã chạy, Grafana đã nối (trace → log, exemplar → trace), tail sampling chạy ở Collector. Thêm Tempo ở local là dựng một kho trace song song, trái với DoD §2. Quyết định 2026-12-03: **không làm Tempo ở local**. Kho trace production (Tempo trên S3, Jaeger với Elasticsearch/Cassandra, hoặc dịch vụ managed) chọn cùng ADR triển khai production; khi đó chỉ đổi exporter của Collector, không đổi code service.
- **Loki thay cho Elastic để chứa log.** Elasticsearch trong repo là search engine của AI-2 (GL-ADR-029), không nên trộn log vận hành vào đó. Loki rẻ (chỉ index nhãn), và nhận OTLP trực tiếp.
- **Monitoring không bao giờ là phụ thuộc đồng bộ.** SDK export bất đồng bộ, queue của SDK đầy thì drop. Collector chết thì request vẫn chạy bình thường (xem [pipeline.md](pipeline.md) §4).

## 2. Kiểm kê hiện trạng (audit)

| Hạng mục | Trạng thái | Bằng chứng |
|---|---|---|
| Log JSON có cấu trúc (Go) | **IMPLEMENTED** | `libs/go/platform/obs/obs.go`: slog JSON, `service`, `unit`, `trace_id`, `span_id`, `request_id`, `correlation_id`, `causation_id` |
| Redaction log (Go) | **IMPLEMENTED** | `obs/redact.go` lọc theo tên key và theo giá trị (JWT, bearer, Slack hook, AWS key, số thẻ hợp lệ Luhn). Test: `obs/telemetry_test.go` |
| Lưới redaction thứ hai | **IMPLEMENTED** | Collector `filter/secrets` bỏ cả bản ghi nếu vẫn khớp mẫu secret |
| Log `log.Printf` cũ mang trace_id | **IMPLEMENTED** (nơi có ctx) | 161 lời gọi trong hàm có `ctx` đã chuyển sang `obs.Logf(ctx, …)`: có trace_id, request_id, `log_template`. 175 lời gọi không có ctx (chủ yếu lúc khởi động trong `cmd/*`) vẫn ra JSON nhưng không có trace_id |
| Log lúc tiến trình sập, alert trên log | **IMPLEMENTED** | Collector gom panic/traceback thành một bản ghi; Loki ruler (`loki-rules/fake/logs.yml`); dashboard `glitch-logs`; test đầu-cuối `tools/obs-logs-test.py` |
| Log Next.js BFF | **IMPLEMENTED** | `apps/web/src/lib/log.ts`: JSON theo contract, có trace_id của span đang chạy, redaction; gửi OTLP tới Collector bằng hàng đợi giới hạn (không chặn request). Upstream timeout, unreachable và 5xx đều được log |
| Log Python (search) | **IMPLEMENTED** | `glitch_ai.telemetry`: contract đầy đủ trên stderr, `trace_id`/`request_id` lấy từ `traceparent`/`X-Request-Id` (middleware), redaction. Log trong span lấy `trace_id`/`span_id` của span đang chạy |
| Trace Python (search) | **IMPLEMENTED** | `glitch_ai.tracing` + `glitch_ai.asgi`: span HTTP, gRPC client, asyncpg, Elasticsearch, model (GenAI), consumer SQS, chunker; metric RED cùng tên với Go (`http_server_*{service="search"}`). Telemetry tự động của FastAPI tắt vì ghi `url.query` |
| Trace HTTP (Go) | **IMPLEMENTED** | `obs.HTTP`: span tên theo route pattern; `obs.Client` truyền `traceparent` |
| Trace gRPC | **IMPLEMENTED** | `obs/obsgrpc`: interceptor client và server, propagation qua metadata (traceparent cùng baggage). Test bufconn |
| Trace qua outbox, SNS/SQS | **IMPLEMENTED** | Mọi service ghi traceparent khi tạo event trên đường request; relay mở span producer từ đó. Community (21 câu) và Messaging (13 câu) xong ngày 2026-12-02 (R-12). Job nền giữ NULL |
| Trace BFF → service | **IMPLEMENTED** | `@vercel/otel` với `propagateContextUrls` chỉ cho host nội bộ |
| Trace realtime (WebSocket) | **PARTIAL** | Có span cho handshake HTTP. Từng frame thì không có span (chủ ý, vì cardinality và chi phí) |
| Request ID và Correlation ID | **IMPLEMENTED** | `obs/correlation.go`: header `X-Request-Id` (hoặc tự sinh UUIDv7), mang qua baggage tới mọi hop |
| Event ID và Causation ID | **IMPLEMENTED** | CloudEvents `ce_id`; `events.Extract` đặt `causation_id = ce_id` cho consumer |
| Metric RED (HTTP, gRPC) | **IMPLEMENTED** | `http_server_requests_total`, `http_server_request_duration_seconds`, `grpc_server_handled_total`, `grpc_server_handling_seconds`, `grpc_client_*` |
| Exemplar (metric → trace) | **IMPLEMENTED** | Histogram latency gắn `trace_id`; OpenMetrics; Prometheus `exemplar-storage`; Grafana `exemplarTraceIdDestinations` |
| Metric USE hạ tầng | **PARTIAL** | Có postgres-exporter, redis-exporter (2 instance), Traefik, LiveKit. Chưa có LocalStack, Elasticsearch, cAdvisor |
| Metric nghiệp vụ | **PARTIAL** | Payment, ledger, saga, outbox: IMPLEMENTED. Messaging, Community, Notification nghiệp vụ: PLANNED ([business-observability.md](business-observability.md)) |
| SLO và burn-rate | **PARTIAL** | Gửi quà, gửi tin, đăng nhập có multi-window. Các hành trình khác mới có định nghĩa ([slo-catalog.md](slo-catalog.md)) |
| Alert theo 6 kênh Slack | **IMPLEMENTED** | `alertmanager.yml`: 6 receiver cùng `watchdog`; P0/P1 có thêm bản sao tới critical; inhibition; resolved |
| Missing-data detection | **IMPLEMENTED** | `ServiceDown`, `InfraExporterDown`, `TelemetryBackendDown`, `TelemetryGap` |
| Self-monitoring | **IMPLEMENTED** | Scrape Prometheus, Alertmanager, Collector, Loki, Jaeger, Grafana; alert trong `observability.yml` |
| External watchdog | **IMPLEMENTED** | `tools/obs-watchdog.py` (dead man's switch). Đã chạy thử với Alertmanager tắt, rồi bật lại |
| Audit trail bảo mật | **PARTIAL** | Có bảng audit theo domain (`identity.user_sessions_audit`, `community.access_policy_audit`, `cosmetics.audit`, `search.rag_query_audit`, `payment.intent_transitions`). Chưa có kho audit tập trung bất biến ([security-audit.md](security-audit.md)) |
| Client WebRTC stats | **IMPLEMENTED** | `apps/web/src/lib/rtc/quality.ts` (getStats 10 s, gửi 30 s) → Media `POST /v1/voice/quality` → `webrtc_client_*` (nhãn context/kind/direction). Alert `ClientPacketLossHigh`, `ClientRTTHigh` |
| Tail sampling | **IMPLEMENTED** | Collector `tail_sampling`: luôn giữ trace lỗi, chậm > 500 ms, route tiền; trace thường theo `TRACE_SAMPLE_PERCENT` (100 local). Đã kiểm với 0 % |
| Pager và on-call | **PLANNED** | Chỉ có Slack; P0 lặp lại mỗi 15 phút thay cho escalation sang pager |

## 3. Nguyên tắc bất biến

1. **Không log secret.** Không JWT, không chữ ký thanh toán, không webhook URL, không body hay payload, không nội dung tin nhắn riêng. Lớp 1 là redaction trong process; lớp 2 là filter của Collector.
2. **Không nhãn có cardinality cao trong Prometheus.** Không user_id, channel_id, request_id, email hay raw path; route là pattern. Id đi vào log và trace (structured metadata của Loki), không đi vào nhãn.
3. **Monitoring không chặn request.** Export bất đồng bộ; đầy thì drop. Không request nào chờ telemetry.
4. **Telemetry không phải nguồn sự thật tài chính.** Bảng `payment_*`, `ledger_entries` và `saga_*` mới là sự thật. Metric chỉ báo "hãy đi xem".
5. **Thành công kỹ thuật khác thành công nghiệp vụ.** HTTP 200 trên checkout chưa có nghĩa là người dùng đã nhận Coin. Hai loại tín hiệu được đo riêng ([business-observability.md](business-observability.md)).
6. **Thiếu dữ liệu là một alert, không phải sự im lặng.**
7. **Mỗi alert hành động được:** có owner, priority, môi trường, impact, điều kiện quan sát được, dashboard, log, trace và runbook. `tools/obs-verify.py` kiểm điều này.

## 4. Correlation: từ Slack tới dòng log

```
Slack message ──► Dashboard (annotation dashboard) ──► panel latency có exemplar ──► Jaeger trace
      │                                                                              │
      ├──► Logs (annotation logs = LogQL) ──► Loki: trace_id (structured metadata) ──┘ derived field
      └──► Runbook (annotation runbook)
Jaeger span ──► "Logs for this span" (tracesToLogsV2 → Loki, lọc theo trace_id)
```

Cả ba datasource trong Grafana được nối hai chiều (`grafana/provisioning/datasources/datasources.yml`).

## 5. Kiểm chứng

`python tools/obs-verify.py [--live]` (cần PyYAML: `uv run --no-project --with pyyaml python tools/obs-verify.py`). Bảng lần chạy gần nhất nằm trong [definition-of-done.md](definition-of-done.md) §3.

| Kiểm | Cách làm |
|---|---|
| Cú pháp rule và config | `promtool check config`, `promtool check rules`, `amtool check-config` |
| Ngưỡng và nhãn của alert | `promtool test rules rules/tests/alerts_test.yml` (có case vượt ngưỡng và không vượt, cả thiếu dữ liệu) |
| Routing | `amtool config routes test`: 13 case, từ nhãn tới receiver mong đợi |
| Inhibition | Một Alertmanager tạm (webhook trỏ cổng đóng, không gửi Slack), post alert thử, đọc `inhibitedBy` |
| Contract của alert | Mỗi alert có đủ nhãn, annotation, anchor runbook, và có mặt trong catalog |
| Redaction | Go test `TestLogRedaction`, cùng quét secret trên `tools/run-logs` (live) |
| Propagation | Go test `obsgrpc_test.go` (cùng trace id hai phía), test correlation id; live: trace đa service trong Jaeger |
| Collector chết | Request không chậm đi: [pipeline.md](pipeline.md) §4 có số đo |
| Monitoring chết | `obs-watchdog.py` khi Alertmanager tắt: đã post lên Slack, rồi post RESOLVED |
| Overhead instrumentation | `go test -bench` của `obs.HTTP`: P90/P95/P99 trong [pipeline.md](pipeline.md) §5 |
