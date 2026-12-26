# Dashboard Registry (GL-ADR-061)

Mọi dashboard được provision từ file (`deploy/docker/observability/grafana/dashboards/*.json`) vào folder **GLITCH** của Grafana, http://localhost:3001. Sửa trên UI sẽ không được lưu lại; muốn sửa thì sửa file JSON.

| UID | Tiêu đề | Owner | Câu hỏi trả lời được | Dùng khi |
|---|---|---|---|---|
| `glitch-slo` | GLITCH — SLOs, RED and resilience | team-platform | SLO quà, sổ cái, outbox, breaker có ổn không? | Tổng quan hằng ngày |
| `glitch-services` | GLITCH — Service golden signals | owner của từng service | Service X có khoẻ không: traffic, lỗi theo route, latency (có exemplar → trace), gRPC, dependency, outbox, runtime, log WARN/ERROR | Mọi alert của kênh services (biến `service`) |
| `glitch-payments` | GLITCH — Payments and money flows | team-payments | Người trả tiền có nhận được thứ đã trả không? Có ai bị nợ tiền? PSP và webhook có ổn? | Mọi alert của kênh payment |
| `glitch-infra` | GLITCH — Infrastructure | team-platform | Postgres, Redis (cache và live), Traefik: USE | Mọi alert của kênh infrastructure |
| `glitch-media` | GLITCH — Media and live | team-media | SFU khoẻ không? Viewer có vào xem được không? | Mọi alert của kênh media |
| `glitch-logs` | GLITCH — Logs | team-platform | Service nào ghi nhiều, lỗi gì lặp lại, tiến trình nào sập, mọi dòng log của một request (theo `trace_id` hoặc `request_id`) | `ServiceCrashLogged`, `ErrorLogBurst`, `SecretInLogs`; lần theo một request |
| `glitch-observability` | GLITCH — Observability self-health | team-platform | Pipeline telemetry có đang nhìn thấy không: target, rule, Slack, queue của Collector, Loki, Jaeger, cardinality | Alert monitoring; trước khi tin một dashboard khác |

## Quy ước

- Mỗi dashboard theo thứ tự: hàng stat (trạng thái hiện tại, màu theo ngưỡng của alert) → các row (RED/USE) → alert list của kênh → log panel.
- Panel latency bật **exemplar**: chấm trên đồ thị mở trace trong Jaeger.
- Truy vấn nặng dùng recording rule (`service:*`, `sli:*`), không tính lại từ raw.
- Không hiện id hay dữ liệu cá nhân ở legend.
- Dashboard mới: thêm một dòng vào bảng này và đặt tag `glitch`, để nó có trong menu "Dashboards" của các dashboard khác. Mọi truy vấn phải chạy được: `tools/obs-verify.py --live` kiểm cú pháp của từng truy vấn.

## Correlation trong Grafana

- **Metric → trace:** exemplar (`exemplarTraceIdDestinations`, datasource `jaeger`).
- **Trace → log:** Jaeger `tracesToLogsV2` → Loki, lọc theo `trace_id`, ±5 phút.
- **Log → trace:** Loki derived field `trace_id` → Jaeger.
- **Alert → dashboard, log, trace, runbook:** annotation của alert ([alert-catalog.md](alert-catalog.md) §1).
