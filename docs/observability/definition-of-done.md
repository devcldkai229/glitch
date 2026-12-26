# Observability Definition of Done (mọi coding agent: Claude, Cursor, Codex)

Áp dụng cho mọi thay đổi thêm hoặc đổi một route, use case, worker, event, dependency hay luồng tiền. Đây là phần bổ sung cho Definition of Done trong `AGENTS.md`.

## 1. Checklist

**Logging** ([logging-contract.md](logging-contract.md))
- [ ] Log mới dùng `slog.*Context(ctx, …)`; `msg` là chuỗi hằng có tiền tố package; trường là id hoặc enum, không phải nội dung.
- [ ] Không log body, payload, token, chữ ký, secret, email, nội dung tin nhắn hay prompt. Key mới mang tên nhạy cảm (`*_token`, `*_secret`, …) sẽ tự bị redact, nhưng đừng dựa vào điều đó.

**Tracing** ([tracing.md](tracing.md))
- [ ] Route mới nằm sau `obs.HTTP` (Python: `glitch_ai.asgi.ObservabilityMiddleware` và `FastAPI(telemetry=FASTAPI_TELEMETRY_OFF)`). Client HTTP mới dùng `obs.Client`; client gRPC mới dùng `obsgrpc.UnaryClient`; server gRPC dùng `obsgrpc.UnaryServer`.
- [ ] Event mới ghi `events.TraceParent(ctx)` vào outbox, và consumer gọi `events.Extract`.

**Metrics** ([metrics.md](metrics.md))
- [ ] Nhãn mới có cardinality hữu hạn (không id, không raw path). Metric đăng ký vào `obs.Registry`.
- [ ] Luồng nghiệp vụ mới có tín hiệu **thành công nghiệp vụ**, không chỉ HTTP 2xx ([business-observability.md](business-observability.md)).

**Alerting** ([alert-catalog.md](alert-catalog.md))
- [ ] Hỏng hóc mới mà người dùng nhìn thấy được có alert, kèm đủ contract: `priority`, `severity`, `channel`, `owner`, `summary`, `impact`, `dashboard`, `logs`, `traces`, `runbook`.
- [ ] Có runbook (anchor trong [runbooks.md](runbooks.md)) và có dòng trong catalog.
- [ ] Có test promtool trong `rules/tests/alerts_test.yml`: một case vượt ngưỡng, một case không vượt, và case thiếu dữ liệu nếu alert dựa vào gauge.
- [ ] Gauge nghiệp vụ mới được thêm vào `TelemetryGap`.
- [ ] Service mới có trong `prometheus.yml`, trong registry `glitch:service_owner` (`rules/services.yml`) và trong regex của `ServiceDown`.

**Dashboard** ([dashboards.md](dashboards.md))
- [ ] Có panel cho metric mới ở dashboard của domain.

**Kiểm chứng**
- [ ] Chạy `uv run --no-project --with pyyaml python tools/obs-verify.py` (thêm `--live` nếu stack đang chạy). Báo số check PASS, FAIL và SKIP.
- [ ] Không tạo alert giả bằng metric không tồn tại. Thứ gì chưa đo được thì ghi PLANNED trong catalog.

## 2. Những điều không bao giờ làm

- Gửi secret, token hay nội dung riêng tư lên Slack, Loki hay Jaeger.
- Làm request chờ telemetry (export đồng bộ, hoặc gọi Prometheus/Loki trong request path).
- Dùng metric hay log làm nguồn sự thật cho tiền.
- Tắt hay nới một alert mà không ghi lý do trong catalog, hoặc silence không kèm comment và thời hạn.
- Dựng thêm một stack monitoring song song.

## 3. Lần kiểm gần nhất (2026-12-02, branch `feat/observability`)

| Kiểm | Kết quả |
|---|---|
| `promtool check config` / `check rules` | PASS: 7 file, 95 rule |
| `promtool test rules` | PASS (10 nhóm case, gồm thiếu dữ liệu và không vượt ngưỡng). Đã thử sửa sai một kỳ vọng, và test bắt được |
| `amtool check-config` / `routes test` | PASS: 13 case, nhãn tới receiver |
| Inhibition (Alertmanager tạm) | PASS: 4/4 alert bị inhibit đúng; `CircuitOpen` không có `family` thì không bị inhibit |
| Contract của alert | xem lần chạy của `tools/obs-verify.py` trong báo cáo |
| Go: redaction, correlation, exemplar, gRPC propagation | PASS (`libs/go/platform/obs/...`) |
| Collector tắt | Latency của request không đổi ([pipeline.md](pipeline.md) §4) |
| Jaeger tắt | Queue bền vững giữ dữ liệu rồi xả khi Jaeger bật lại |
| Alertmanager tắt | Watchdog ngoài post P0 lên Slack, rồi RESOLVED |
| Overhead | p50 +6 µs, p95 +14 µs, p99 +98 µs mỗi request ([pipeline.md](pipeline.md) §5) |
| Rule lỗi theo đợt | `CollectorDroppingTelemetry` dùng regex `__name__` + `rate()` gây trùng labelset khi receiver từ chối cả span lẫn log: đã sửa bằng tên metric tường minh, có test promtool tái hiện; `obs-verify --live` giờ kiểm bộ đếm lỗi qua hai chu kỳ (18/18 PASS) |
| Tail sampling | Với 0 %: trace lỗi và `POST /v1/topups` được giữ, trace thường bị bỏ |
| Log BFF qua OTLP | Bản ghi do `otlpBody` tạo vào Loki với `service_name=web-bff` và `trace_id` |
| Outbox trace (R-12) | Integration test Community và Messaging: traceparent được ghi trong request có span, NULL khi không có |
| Trace Python (2026-12-03) | Unit test (`glitch_ai/tests/unit/test_tracing.py`): span SERVER tiếp caller và đặt tên theo route, không ghi query, 5xx thành lỗi, SSE đo tới byte cuối, gRPC gắn `traceparent`, consumer SQS (cha hoặc link), sampler chỉ cho điểm vào làm gốc, span model. Live: `GET /v1/search` có `traceparent` → Jaeger có span `search` là con của caller, không có chữ nào của query; `/health/ready` không tạo trace |
| **Chưa kiểm** | Trace Python có token thật (gRPC tới Community, Ollama) và trace gửi tin → SQS → indexer: cần `WS_PASSWORD`; Nhận tin Slack ở từng kênh riêng (cả 6 file đang dùng cùng một webhook); `POST /v1/voice/quality` từ trình duyệt thật với phiên đăng nhập (unit test và typecheck có, E2E cần `WS_PASSWORD`); Tempo/Elastic (không dùng) |
