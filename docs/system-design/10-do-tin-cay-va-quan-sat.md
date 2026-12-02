# 10 · Độ tin cậy và quan sát: biết hệ thống đang ổn, và biết ngay khi không ổn

> **Trạng thái:** IMPLEMENTED: GL-ADR-014, 049, 050, 051, 052, 060.
> **Code:** `libs/go/platform/obs`, `deploy/docker/observability/` (Prometheus, Alertmanager, Grafana, Jaeger, `rules/*.yml`), `tools/arch-check.mjs`, `tools/contracts-check.mjs`, `tools/stop-all.ps1`.
> **Runbook:** [slo.md](../architecture/slo.md). **Rủi ro:** [risk-register.md](../architecture/risk-register.md).

## 1. Bài toán

Với 13 service, một request "gửi quà" đi qua BFF → Commerce → Broadcast → PostgreSQL → outbox → Redis → live lane → trình duyệt. Khi người dùng nói "tặng quà bị lỗi", phải trả lời được:

- **Có thật đang lỗi không,** hay chỉ một người gặp? Bao nhiêu phần trăm?
- **Lỗi ở đâu** trong chuỗi?
- **Có đáng đánh thức ai lúc 3 giờ sáng không?**
- **Hệ thống có tự bảo vệ không,** hay một service chậm kéo sập mọi thứ (*cascading failure*)?

Và phòng bệnh hơn chữa: **ngăn lỗi kiến trúc lọt vào code** (import chéo service, hợp đồng API lệch với code).

## 2. Khái niệm

### 2.1 Ba trụ cột quan sát

| Trụ | Trả lời câu hỏi | Công cụ |
|---|---|---|
| **Metric** (số đo theo thời gian) | *Có* vấn đề không? Bao nhiêu? | Prometheus + Grafana |
| **Trace** (dấu vết một request qua nhiều service) | Vấn đề ở *đâu* trong chuỗi? | OpenTelemetry + Jaeger |
| **Log** (sự kiện chi tiết) | *Chuyện gì* đã xảy ra ở đúng chỗ đó? | `slog` JSON, có `trace_id` |

`trace_id` trong log là sợi chỉ nối ba trụ: từ một điểm bất thường trên đồ thị → trace của request lỗi → log của đúng span đó.

### 2.2 RED metrics

Với mỗi route: **R**ate (bao nhiêu request/giây), **E**rrors (bao nhiêu lỗi), **D**uration (mất bao lâu, theo histogram). Nhãn là *route pattern* (`POST /v1/broadcasts/{id}/gifts`), **không chứa id**. Nếu nhãn chứa id, mỗi id sinh một chuỗi số liệu mới (*cardinality explosion*) và Prometheus cạn bộ nhớ.

### 2.3 SLI, SLO, error budget, burn rate

- **SLI:** tỉ lệ request gửi quà *không* trả 5xx.
- **SLO:** mục tiêu 99,9 % trong 30 ngày.
- **Error budget:** 0,1 % thất bại được phép, khoảng 43 phút mỗi tháng. Budget còn thì được phép mạo hiểm (deploy, thử nghiệm); hết thì ưu tiên ổn định.
- **Burn rate:** tốc độ tiêu budget. Burn rate 1 = tiêu vừa hết trong 30 ngày. **14,4×** = tiêu 2 % budget trong 1 giờ (hết budget trong ~2 ngày): đáng page. **6×** trong 6 giờ: đáng tạo ticket.
- **Cảnh báo đa cửa sổ (multi-window):** cảnh báo nhanh cần *cả* cửa sổ 1 giờ *và* 5 phút đều vượt ngưỡng. Cửa sổ dài chống báo động vì một cú giật ngắn; cửa sổ ngắn giúp cảnh báo tự tắt nhanh khi đã khỏi. Đây là phương pháp trong sách SRE của Google.

**Vì sao cảnh báo theo SLO thay vì "CPU > 80 %"?** CPU cao không có nghĩa là người dùng gặp lỗi. Cảnh báo theo *trải nghiệm người dùng* (tỉ lệ lỗi, độ trễ) thì mỗi lần bị đánh thức đều có lý do.

### 2.4 Các mẫu chịu lỗi

- **Timeout:** mọi lời gọi ra ngoài đều có thời hạn. Không có timeout thì một service treo làm cạn kết nối của mọi service gọi nó.
- **Circuit breaker:** đếm lỗi; quá ngưỡng thì "mở mạch" và từ chối ngay trong một khoảng thời gian, rồi thử lại vài request ("nửa mở"). Bảo vệ cả bên gọi (không treo) lẫn bên bị gọi (cho nó thở để hồi phục).
- **Graceful degradation (hạ cấp có kiểm soát):** phụ thuộc phụ hỏng thì tính năng phụ tắt, tính năng chính vẫn chạy. Ví dụ Redis của bảng xếp hạng chết thì đọc Postgres và bỏ "hạng của tôi".
- **Fitness function:** test tự động cho *kiến trúc* (không phải cho nghiệp vụ). Ví dụ "không service nào import `internal/` của service khác".

## 3. Thiết kế

### 3.1 Một thư viện cho mọi service (`libs/go/platform/obs`)

GL-ADR-050: thay cho việc mỗi service chép code quan sát của riêng mình (sửa một lỗi phải sửa 13 chỗ), mọi service Go dùng chung một module:

- `obs.Setup(service, unit)`: log JSON kèm `service`, `unit`, `trace_id`; xuất trace qua OTLP khi có `OTEL_EXPORTER_OTLP_ENDPOINT`.
- `obs.HTTP(service, mux)`: middleware ghi RED theo route pattern và mở server span.
- `obs.Client(timeout)`: HTTP client có timeout và tự gửi `traceparent`.
- `obs.NewBreaker(service, target)`: breaker mở khi **5 lỗi liên tiếp** hoặc **≥ 50 % của ≥ 20 request trong 30 s**, mở trong **10 s**. Metric `circuit_breaker_state`. Lỗi "hợp lệ" (404, 403, validate) bọc bằng `obs.Benign` để không làm mở mạch: service trả 404 là đang khoẻ.
- `obs.ServeMetrics(addr)`: Prometheus trên **cổng loopback riêng**, mỗi process một cổng (api :90xx, worker :92xx). Traefik không bao giờ route tới cổng này.

### 3.2 Trace xuyên outbox

Request → ghi DB + outbox (lưu `traceparent`) → relay mở span *producer* nối tiếp trace → SNS/SQS (attribute CloudEvents) → consumer tiếp tục. Trong Jaeger thấy một đường liền mạch, kể cả qua phần bất đồng bộ (GL-ADR-051). Messaging và Community chưa lưu `traceparent` (R-12).

### 3.3 Cảnh báo tới người

```
Prometheus (scrape 15 s, đánh giá luật 15 s)
   rules/slo.yml      SLI gửi quà / gửi tin / đăng nhập, burn rate, p99, outbox lag, sổ cái lệch, saga
   rules/payment.yml  webhook sai chữ ký, sai số tiền, PSP sập, hoàn tiền thất bại, saga kẹt …
        │ firing
        ▼
Alertmanager (:9097)
   gom theo (alertname, service)
   severity=page   → gửi ngay (10 s), lặp mỗi giờ
   severity=ticket → gom 5 phút, lặp mỗi 4 giờ
   inhibit: một page đang kêu thì im các ticket của cùng service (tránh "bão cảnh báo")
        │
        ▼
Slack (Incoming Webhook; URL trong file bí mật đã gitignore, đọc qua api_url_file)
```

- Template Slack chỉ dùng *label* và *annotation* (tên cảnh báo, service, tóm tắt, link runbook). **Không có dữ liệu request**: không có số tiền, id người dùng hay token.
- **Mỗi cảnh báo có runbook** (`slo.md`): ý nghĩa, cách kiểm, cách xử lý.
- Tỉ lệ lỗi dùng `(sum(…) or vector(0))` để ra **0** (không phải "không có dữ liệu") khi có lưu lượng mà không có lỗi. Nếu không, SLI rỗng và cảnh báo không bao giờ kêu.

### 3.4 Ma trận hạ cấp (trích)

| Phụ thuộc hỏng | Hành vi |
|---|---|
| Community (quyền) | Fail closed; breaker mở → 503 ngay |
| Broadcast (khi tặng quà) | Breaker → 503 "thử lại" |
| PayOS | Timeout 5 s, retry GET, breaker; đối soát; huỷ local; hoàn tiền tiền muộn (file 05) |
| Payment Service | Breaker + timeout 8 s; saga retry; quét đơn mồ côi |
| Redis (bảng xếp hạng) | Đọc Postgres, cache 30 s |
| Redis (realtime) | Ngừng đẩy; client backfill |
| SNS/SQS | Outbox giữ, retry, dead letter + phát lại |
| Cosmetics (catalog quà) | Dùng catalog cũ |

Bản đầy đủ: [slo.md §4](../architecture/slo.md#degradation).

### 3.5 Fitness functions trong CI

- `tools/arch-check.mjs`:
  - không import `internal/` của service khác;
  - không SQL chạm schema của service khác;
  - phân tầng `domain ← application ← adapters`;
  - **cổng metrics không trùng cổng nào khác** (luật 7, sinh ra sau sự cố R-22: cổng metrics chiếm cổng gRPC làm Identity và Community trả 503).
- `tools/contracts-check.mjs`: route public trong code phải khớp OpenAPI; sự kiện khai báo trong AsyncAPI phải có code phát ra.

**Vì sao làm thành test thay vì quy ước?** Quy ước bị quên; test thì CI đỏ. Mỗi sự cố kiến trúc đã xảy ra được biến thành một luật để không lặp lại.

### 3.6 Vận hành local an toàn

- `stop-all.ps1` quét cả cổng phụ (metrics, gRPC, live lane), **chỉ dừng nhị phân của repo** (không giết tiến trình khác trên máy), rồi kiểm lại: còn sót thì exit 1 và `run-all` không khởi động (R-29).
- Compose profile `obs` (Jaeger, Prometheus, Grafana, Alertmanager) bật khi cần, vì máy dev có hạn.

## 4. Trade-off

| Quyết định | Được gì | Mất gì |
|---|---|---|
| Cảnh báo theo SLO và burn rate | Ít báo động giả; mỗi lần page đều có ý nghĩa | Phải định nghĩa SLI cho từng hành trình |
| Hai mức page / ticket + inhibit | Không bị đánh thức vì việc chờ được tới sáng | Phải phân loại từng cảnh báo cẩn thận |
| Breaker ở mọi lời gọi nội bộ quan trọng | Không cascading failure | Thêm 503 "sớm" khi dependency chập chờn |
| Thư viện obs dùng chung | Một chỗ sửa; mọi service giống nhau | Thay đổi thư viện kéo theo CI của mọi service |
| Nhãn theo route pattern | Số chuỗi metric có giới hạn | Không lọc metric theo một id cụ thể (dùng trace hoặc log) |
| Slack qua file bí mật | URL không vào repo | Phải tự đặt file trên mỗi máy hoặc môi trường |
| Fitness function | Lỗi kiến trúc bị chặn ở CI | Luật phải được bảo trì khi kiến trúc đổi |

## 5. Ví dụ đọc một sự cố

Slack: `[FIRING:1] PaymentProviderUnavailable · payment (page)`.

1. Grafana, panel breaker: `circuit_breaker_state{target="payos"} = 2` (mở).
2. `payment.provider_calls`: các lần gọi gần đây đều `TIMEOUT`.
3. Không cần làm gì để bảo vệ tiền: intent tự đối soát, huỷ local, tiền muộn tự hoàn (file 05).
4. Theo dõi `PaymentReconcileUnresolved` (ticket) cho tới khi PayOS trả lời lại; cảnh báo tự chuyển `RESOLVED` trên Slack.

## 6. Giới hạn

- Mọi thứ chạy local; Prometheus và Alertmanager chưa HA; chưa có lịch trực (on-call).
- Chưa có span cho truy vấn pgx và go-redis.
- Mục tiêu hiệu năng (GL-ADR-015: 50K RPS, 100K WS, 99,99 %) là *mục tiêu*, chưa có bằng chứng tải đại diện (R-08).
