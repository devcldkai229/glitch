# Telemetry pipeline: Collector, sampling, retention, backpressure, chi phí (GL-ADR-061)

## 1. Thành phần (local, profile `obs`)

| Thành phần | Image | Giới hạn bộ nhớ | Vai trò |
|---|---|---|---|
| `glitch-otel-collector` | otel/opentelemetry-collector-contrib 0.111.0 | 200m (memory_limiter 150 MiB) | Gateway duy nhất: OTLP 4317/4318, đọc file log, redaction lớp 2, queue bền vững |
| `glitch-loki` | grafana/loki 3.2.1 | 256m | Log; ingest OTLP; 48 h |
| `glitch-jaeger` | Jaeger all-in-one | (đã có) | Trace |
| `glitch-prometheus` | prom/prometheus 2.55.1 | (đã có) | Metric và rule; `exemplar-storage` |
| `glitch-alertmanager` | prom/alertmanager 0.27.0 | 64m | Định tuyến về 6 kênh Slack |
| `glitch-postgres-exporter`, `glitch-redis-exporter` | | 64m, 48m | USE của hạ tầng |
| `tools/obs-watchdog.py` | Python stdlib, ngoài Docker | | Dead man's switch |

Cấu hình: `deploy/docker/observability/{otel-collector.yaml, loki.yaml, loki-rules/, prometheus.yml, rules/, alertmanager/}`. Loki tự chạy các rule trong `loki-rules/` và gửi tới cùng Alertmanager; chỉ đặt rule ở đó khi không metric nào thấy được vấn đề.

## 2. Đường đi

- **Trace:** SDK (batch, bất đồng bộ) → OTLP HTTP `127.0.0.1:4318` → Collector (`memory_limiter`, `resource`, `batch`) → `otlp/jaeger` (queue bền vững).
- **Log:** stderr JSON → `tools/run-logs/<svc>.err.log` (hoặc `.err.<HHMMSS>.log` khi file cũ còn bị khoá trên Windows) → `filelog/services` (dòng JSON: `json_parser`, `trace_parser`, map `service` → `service.name`; dòng khác: gom thành một bản ghi `crash`) → `filter/secrets` → `transform/crash` → `otlphttp/loki` (queue bền vững).
- **Metric:** Prometheus pull mỗi 15 s. Không đi qua Collector, vì pull mô hình đơn giản hơn và Prometheus đã tự biết target chết (`up == 0`).

## 3. Sampling, retention, chi phí

| | local | production (PLANNED) |
|---|---|---|
| Trace sampling | Head 100 %; tail sampling ở Collector với `TRACE_SAMPLE_PERCENT=100` (lỗi, > 500 ms, route tiền luôn giữ) | `TRACE_SAMPLE_PERCENT=10`; nhiều Collector thì thêm loadbalancing theo trace id |
| Log | INFO trở lên; request thành công ở DEBUG (tắt) | Như local; DEBUG bật theo service khi điều tra |
| Retention log | 48 h (Loki compactor) | 14 ngày nóng, 90 ngày lạnh (S3) |
| Retention trace | Jaeger in-memory (mất khi restart) | 7 ngày |
| Retention metric | Prometheus mặc định 15 ngày | 30 ngày cho raw; recording rule SLO giữ lâu hơn |
| Cardinality | < 150k series (`MetricsCardinalityHigh`) | Ngân sách theo service |

**Đòn bẩy chi phí theo thứ tự hiệu quả:**
1. Không log request thành công.
2. Nhãn Loki chỉ 3 cái.
3. Route là pattern.
4. Tail sampling.
5. Recording rule thay cho query nặng trên dashboard.

## 4. Backpressure và chịu lỗi: monitoring không chặn request

| Lỗi | Hành vi | Đã kiểm (2026-12-02) |
|---|---|---|
| Collector chết | SDK export lỗi, retry rồi drop theo queue nội bộ. Request **không** chậm đi | Messaging, 600 request mỗi pha: Collector bật p50 0,19 ms / p99 0,46 ms; tắt 3 s p50 0,10 / p99 0,43; tắt 25 s p50 0,11 / p99 0,36; bật lại p50 0,12 / p99 0,39. Không có khác biệt |
| Jaeger hoặc Loki chết | Exporter của Collector đẩy vào queue bền vững (`file_storage`, volume `otelcol_queue`), retry tới 10 phút | Tắt Jaeger rồi gửi 400 request: queue lên 2 batch; bật Jaeger lại thì queue về 0 |
| Collector quá tải bộ nhớ | `memory_limiter` từ chối dữ liệu (`otelcol_receiver_refused_*`), không OOM | Có alert `CollectorDroppingTelemetry` |
| Queue đầy | Dữ liệu mới bị drop, không đẩy ngược về service | Có alert `CollectorQueueFilling` ở 70 % |
| Prometheus hoặc Alertmanager chết | Không ai báo được, trừ watchdog ngoài | `obs-watchdog.py`: tắt Alertmanager thì post P0 lên `#alert-critical`; bật lại thì post RESOLVED |
| Slack lỗi | `AlertNotificationsFailing` (P1). Nếu kênh critical cũng hỏng, watchdog thấy `alertmanager_notifications_failed_total` tăng | |

## 5. Overhead của instrumentation

`BenchmarkOverhead` (`libs/go/platform/obs/overhead_test.go`) chạy cùng một handler hai cách: để trần, và qua `obs.HTTP`. Bản instrumented có span server (lấy mẫu 100 %, batch exporter), metric RED, exemplar, correlation id và log redaction ở mức INFO. Môi trường: Linux container `golang` (Go 1.25), 4 CPU, i9-14900HX, 200.000 request × 3 lần:

| | p50 | p90 | p95 | p99 | trung bình | alloc |
|---|---|---|---|---|---|---|
| bare | 1,1–1,2 µs | 1,8–2,3 µs | 2,5–3,3 µs | 11–14 µs | 1,8–2,0 µs | 16 |
| instrumented | 7,5–7,6 µs | 11,6–12,4 µs | 17,0–17,6 µs | 110–112 µs | 11,0–11,6 µs | 85 |
| **thêm vào** | **≈ 6 µs** | **≈ 10 µs** | **≈ 14 µs** | **≈ 98 µs** | **≈ 9,5 µs** | **+69** |

**Đọc kết quả:** một request thật của GLITCH tốn từ 1 tới 50 ms (Postgres, gọi gRPC). Vậy overhead ở p50 dưới 1 %. Đuôi p99 (≈ 0,1 ms) do GC và lúc batch exporter flush, vẫn dưới 1 % của SLO 500 ms. Trên Windows, đồng hồ quá thô để đo từng request; benchmark khi đó lấy trung bình theo lô 20 request, nên chỉ dùng số đo trên Linux làm tham chiếu.

Lệnh:

```bash
cd libs/go/platform && go test ./obs -run '^$' -bench Overhead -benchtime 200000x -count 3
```

## 6. Self-monitoring

- Prometheus scrape chính nó, Alertmanager, Collector (`:8888`), Loki, Jaeger (`:14269`) và Grafana. Alert nằm trong `rules/observability.yml`.
- Dashboard [Observability self-health](dashboards.md).
- **Watchdog** luôn firing và đi vào receiver rỗng. Watchdog ngoài kiểm nó còn được làm mới (≤ 5 phút).
- **Chạy watchdog theo lịch** (owner tự chạy một lần):

  ```
  schtasks /Create /SC MINUTE /MO 1 /TN GLITCH-obs-watchdog /TR "python <repo>\tools\obs-watchdog.py --once"
  ```
