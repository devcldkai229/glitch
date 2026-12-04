# Tracing và context propagation (GL-ADR-061)

## 1. Các loại id

| ID | Phạm vi | Sinh ở đâu | Mang qua |
|---|---|---|---|
| **Trace ID** | Một cây span, từ hop đầu tiên tới hop cuối | OTel SDK của process đầu tiên (BFF, hoặc service nếu gọi thẳng) | `traceparent` (W3C) trên HTTP, metadata gRPC, cột outbox `trace_parent`, thuộc tính SNS/SQS `traceparent` |
| **Span ID** | Một thao tác | SDK | như trên (parent span) |
| **Request ID** | Một request vào từ client | Header `X-Request-Id` hợp lệ (`^[A-Za-z0-9._:-]{8,64}$`), nếu không thì UUIDv7 | Baggage `glitch.request_id`; được trả lại client qua header `X-Request-Id` |
| **Correlation ID** | Một luồng nghiệp vụ, có thể gồm nhiều request (checkout → webhook → saga) | Mặc định bằng request id | Baggage `glitch.correlation_id` |
| **Event ID** | Một sự kiện | `ce_id` (UUIDv7) khi ghi outbox | Thuộc tính CloudEvents |
| **Causation ID** | Sự kiện đã gây ra việc đang làm | Consumer: `events.Extract` đặt bằng `ce_id` | Baggage `glitch.causation_id`, trường log `causation_id` |

**Vì sao cần cả request id lẫn trace id:** trace id có thể bị lấy mẫu bỏ đi (với sampling < 100 % thì không có trace). Request id thì luôn có trong log và trong header trả về, nên người dùng có thể đưa nó cho support, và log luôn tìm được theo nó.

## 2. Propagation theo transport

| Transport | Cơ chế | Trạng thái |
|---|---|---|
| Browser → BFF | BFF tạo span gốc (`@vercel/otel`) | **IMPLEMENTED** |
| BFF → Go service (HTTP) | `fetch` instrumentation gắn `traceparent` chỉ cho host nội bộ (`propagateContextUrls`); không gửi sang Google hay dịch vụ bên ngoài | **IMPLEMENTED** |
| Go → Go (HTTP) | `obs.Client(timeout)` = `otelhttp.NewTransport`, gắn traceparent và baggage | **IMPLEMENTED** |
| Go → Go (gRPC) | `obsgrpc.UnaryClient` / `UnaryServer`: inject và extract qua metadata (TraceContext + Baggage); span client và server; metric `grpc_*` | **IMPLEMENTED** (Community, Identity server; 5 client) |
| Outbox → relay → SNS/SQS hoặc Redis | `events.TraceParent(ctx)` / `traceOf(ctx)` ghi vào cột traceparent cùng transaction; relay mở span producer từ đó và mang traceparent (thuộc tính CloudEvents hoặc trường envelope); consumer gọi `events.Extract` | **IMPLEMENTED** (Community, Messaging từ 2026-12-02, R-12) |
| Saga (nhiều bước, nhiều lần tick) | Mỗi bước là một span con của tick worker. Correlation giữ bằng `saga_instances.id` trong log và thuộc tính span | **PARTIAL**: chưa nối trace của request khởi tạo với các tick sau (span link: PLANNED) |
| Webhook PSP → Payment | Span mới (PSP không gửi traceparent). Request id tự sinh; `intent_id` có trong log | **IMPLEMENTED** |
| Realtime WebSocket | Span cho handshake. Frame không có span; sự kiện fan-out mang `ce_id` | **PARTIAL** (chủ ý) |
| Python (search) → caller | `glitch_ai.asgi.ObservabilityMiddleware`: span SERVER tiếp `traceparent` của caller, tên theo route (`POST /v1/ask`), mở tới byte cuối của response (SSE của Ask được đo trọn). Không ghi query string, vì câu tìm kiếm là nội dung của người dùng. Telemetry tự động của FastAPI bị tắt (`FASTAPI_TELEMETRY_OFF`), vì span của nó ghi `url.query` | **IMPLEMENTED** (2026-12-03) |
| Python → Go (gRPC) | `GrpcAuthority.call`: span CLIENT, `traceparent` đi trong metadata, `UnaryServer` của Community/Identity tiếp trace | **IMPLEMENTED** |
| Python → Postgres, Elasticsearch, Ollama | asyncpg qua `opentelemetry-instrumentation-asyncpg` (chỉ SQL, không tham số); Elasticsearch client tự trace (body bị bỏ, mặc định `omit`); mỗi lượt gọi model một span `chat <model>` / `embeddings <model>` theo GenAI conventions (`gen_ai.usage.*`, `glitch.ai.task`, lane, retry, outcome), không có prompt hay câu trả lời | **IMPLEMENTED** |
| SNS/SQS → indexer | Messaging và Community gửi `ce_*` cùng `traceparent` của span producer trong message attributes (như Identity, Notification). Consumer SQS đọc attribute, dự phòng bằng trường `traceparent` trong envelope. Batch một message: span CONSUMER là con của producer; nhiều message: span link tới từng producer | **IMPLEMENTED** (unit test; E2E gửi tin cần `WS_PASSWORD`) |
| Chunker (job nền) | Mỗi kênh được xử lý là một span CONSUMER; lần poll rỗng không tạo trace | **IMPLEMENTED** |

## 3. Span: tên và thuộc tính

- **Server span** đặt tên theo **route pattern** (`POST /v1/broadcasts/{id}/gifts`), không theo raw path. Thuộc tính: `http.route`, `glitch.request_id`.
- **gRPC span** đặt tên theo full method (`glitch.community.v1.AuthzService/Check`). Thuộc tính: `rpc.system=grpc`, `rpc.grpc.status_code`.
- **Không** đưa vào span: body, token, email, nội dung tin nhắn, query string, prompt, câu trả lời của model.
- **Trace chỉ bắt đầu ở điểm vào** (Python, `NoOrphanClients`): span SERVER, CONSUMER hoặc PRODUCER mới được làm gốc. Span CLIENT/INTERNAL không có cha (query poll của worker, ping Elasticsearch của health check) không tạo trace.
- **Được** đưa vào span: id nghiệp vụ (`order_id`, `intent_id`), vì Jaeger không phải Prometheus nên cardinality ở đây không thành vấn đề.

## 4. Sampling

| Môi trường | Chiến lược | Ghi chú |
|---|---|---|
| local | `ParentBased(TraceIDRatioBased(1.0))` (`OTEL_TRACES_SAMPLER_ARG`, mặc định 1) | Mọi trace |
| Collector (IMPLEMENTED) | **Tail sampling**: luôn giữ trace có lỗi, trace > 500 ms, trace chạm route tiền; trace thường giữ `TRACE_SAMPLE_PERCENT` % | Một Collector nên chưa cần loadbalancing theo trace id; khi chạy nhiều Collector phải thêm tầng `loadbalancingexporter` |

`ParentBased` bảo đảm cả chuỗi hop cùng quyết định: nếu hop đầu không lấy mẫu thì không hop nào lấy mẫu, nên không có trace bị cụt giữa đường.

## 5. Cách dùng trong code

```go
// HTTP server: wrap the mux once in cmd/api/main.go.
handler := obs.HTTP("payment", mux)

// HTTP client to another service.
c := obs.Client(8 * time.Second)

// gRPC client and server.
grpc.NewClient(addr, grpc.WithChainUnaryInterceptor(obsgrpc.UnaryClient("messaging", addr)))
grpc.NewServer(grpc.ChainUnaryInterceptor(obsgrpc.UnaryServer("community"), AuthInterceptor(key)))

// Outbox write (same transaction as the state change).
row.TraceParent = events.TraceParent(ctx)

// Consumer.
ctx = events.Extract(ctx, attrs) // trace parent + causation_id = ce_id

// Log with correlation.
slog.InfoContext(ctx, "saga: step done", "saga", name, "step", step)
```

Test: `obs/obsgrpc/obsgrpc_test.go` kiểm cùng trace id ở client và server, baggage được mang theo, đúng một span mỗi phía. `obs/telemetry_test.go` kiểm request id và correlation id (giữ id hợp lệ, sinh mới khi không hợp lệ, trả lại header).
