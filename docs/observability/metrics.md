# Metrics design system (GL-ADR-061)

## 1. Đặt tên

`<domain>_<thing>_<unit>` theo quy ước của Prometheus:

| Loại | Hậu tố | Ví dụ |
|---|---|---|
| Counter | `_total` | `payment_webhook_signature_failures_total`, `saga_transitions_total` |
| Histogram thời gian | `_seconds` | `http_server_request_duration_seconds`, `grpc_server_handling_seconds` |
| Gauge trạng thái | không có hậu tố, hoặc theo đơn vị | `payment_refunds_failed`, `saga_open_instances`, `outbox_oldest_pending_seconds` |
| Kích thước | `_bytes` | `redis_memory_used_bytes` |

- Đơn vị cơ sở: giây và byte, không dùng ms hay KB.
- Tỉ lệ được tính bằng PromQL, không xuất dưới dạng gauge.
- Recording rule đặt tên `level:metric:operation`, ví dụ `service:http_errors:ratio5m`, `sli:message_send:error_ratio:rate1h`, `glitch:service_owner`.

## 2. Cardinality: luật cứng

| Được làm nhãn | Không bao giờ làm nhãn |
|---|---|
| `service`, `unit`, `route` (**pattern**, ví dụ `/v1/channels/{cid}/messages`), `method`, `code` | `user_id`, `community_id`, `channel_id`, `message_id`, `order_id` |
| `target` (tên dependency), `outcome`, `state`, `step`, `saga` (hằng số trong code) | `request_id`, `trace_id` (đi vào exemplar) |
| `provider`, `reason` (enum hữu hạn) | email, IP, user agent, raw path, query string, thông điệp lỗi |

**Ngân sách:** mỗi metric dưới 1.000 series; toàn bộ Prometheus local dưới 150k series (alert `MetricsCardinalityHigh`). Route không khớp pattern nào được ghi là `unmatched`, không ghi raw path (`obs/http.go`).

**Kiểm khi review:** mỗi nhãn mới phải trả lời được "nhãn này có bao nhiêu giá trị, và nó có tăng theo số người dùng không?". Nếu có thì đưa nó vào log hoặc trace.

## 3. Mô hình tín hiệu

| Mô hình | Áp dụng cho | Metric |
|---|---|---|
| **RED** (Rate, Errors, Duration) | Mọi service request/response | `http_server_requests_total`, `http_server_request_duration_seconds`, `grpc_server_handled_total`, `grpc_server_handling_seconds`. Recording rule `service:http_requests:rate5m`, `service:http_errors:ratio5m`, `service:http_latency:p99_5m`, `service:grpc_errors:ratio5m` |
| **SQL** (`obs/pgwatch`) | Mọi câu SQL của mọi service Go, theo hàm repository | `db_query_duration_seconds{service,op}`, `db_slow_queries_total`, `db_errors_total{code}`, `db_pool_*`. Xem [performance.md](performance.md) |
| **Quá tải** (`obs.HTTP`) | Số request đang phục vụ và số bị từ chối | `http_server_inflight_requests`, `http_server_shed_total{kind}` |
| **USE** (Utilization, Saturation, Errors) | Tài nguyên | Postgres: `pg_stat_activity_count / pg_settings_max_connections`, deadlocks. Redis: `redis_memory_used_bytes / max`, evictions. Go: `go_goroutines`, heap, `process_cpu_seconds_total`. Collector: `otelcol_exporter_queue_size / capacity` |
| **Golden Signals** (latency, traffic, errors, saturation) | Dashboard [Service golden signals](dashboards.md) | RED cộng saturation của runtime |
| **Business** | Domain | [business-observability.md](business-observability.md) |

## 4. Exemplar: từ metric tới trace

`obs.Observe(histogram, ctx, value)` gắn `trace_id` của span đang được lấy mẫu vào bucket của histogram. Để có exemplar cần ba thứ:

1. Service phơi `/metrics` dạng OpenMetrics (`EnableOpenMetrics: true`).
2. Prometheus bật `--enable-feature=exemplar-storage`.
3. Grafana datasource Prometheus có `exemplarTraceIdDestinations → jaeger`.

Trên dashboard, các chấm trên panel latency mở thẳng trace tương ứng. Test: `TestLatencyExemplars`.

## 5. Ownership là dữ liệu

`glitch:service_owner{service, owner, tier}` (`rules/services.yml`) là registry owner nằm trong chính Prometheus. Alert chung (ServiceDown, ServiceErrorRateHigh, ServiceLatencyHigh) join vào registry để lấy owner và priority: tier 1 down là P1, tier 2 là P2. Service chưa có trong registry vẫn alert, với owner `team-platform`, để một entry bị quên không bao giờ làm tắt alert.

## 6. Thêm metric mới (checklist)

1. Đăng ký vào `obs.Registry`. Không dùng default registry, cũng không tạo registry riêng.
2. Tên và nhãn theo §1–§2; Help ghi rõ đơn vị và ý nghĩa.
3. Gauge trạng thái đọc từ DB thì refresh theo chu kỳ trong worker, không trong request (ví dụ `saga.ObserveOpen`, `postgres.ReadGauges`).
4. Nếu alert dựa vào gauge này, thêm nó vào `TelemetryGap` (`rules/observability.yml`), để gauge biến mất cũng là một alert.
5. Có panel trong dashboard của domain, và có dòng trong [alert-catalog.md](alert-catalog.md) nếu có alert.
