# Security audit trail, tách khỏi telemetry (GL-ADR-061)

## 1. Vì sao phải tách

| | Telemetry ứng dụng (log, trace, metric) | Audit trail bảo mật |
|---|---|---|
| Mục đích | Chẩn đoán, vận hành | Trách nhiệm giải trình: ai làm gì, lúc nào, với cái gì |
| Retention | Ngắn (Loki 48 h ở local), có thể lấy mẫu, có thể drop khi quá tải | Dài, **không bao giờ** lấy mẫu hay drop |
| Ghi | Bất đồng bộ, best-effort | **Cùng transaction** với thay đổi; thay đổi không thành thì audit cũng không thành |
| Sửa | Có thể xoá, đổi pipeline | Append-only |
| Ai đọc | Kỹ sư | Security, compliance, operator có quyền |

Vì vậy audit **không** đi qua `slog`/Loki. Một dòng log bị filter vì nghi chứa secret, hoặc bị drop vì queue của Collector đầy, không được làm mất bằng chứng.

## 2. Hiện trạng (PARTIAL)

| Bảng | Owner | Ghi lại |
|---|---|---|
| `identity.user_sessions_audit` | Identity | Đăng nhập, phiên làm việc (chỉ lưu `session_hash` 32 byte, không bao giờ lưu token) |
| `community.access_policy_audit` | Community | Đổi chính sách truy cập, ban, chuyển quyền |
| `cosmetics.audit` | Cosmetics | Thao tác designer và publish |
| `payment.intent_transitions` | Payment | Mọi chuyển trạng thái thanh toán kèm nguồn (api, webhook, reconcile, refund, operator) và lý do |
| `payment.provider_calls`, `payment.provider_events` | Payment | Lời gọi PSP đã làm sạch, inbox webhook |
| `search.rag_query_audit` | Search | Câu hỏi AI (đã hash), nguồn được trích |
| `lens.audit_events` | Lens | Bật, tắt và đổi cài đặt Lens trong kênh; thêm, gỡ, thu hồi, purge nguồn; yêu cầu đồng bộ. Ghi cả người làm (USER) lẫn hệ thống (SYSTEM). Trigger chặn mọi UPDATE, mọi DELETE với dòng chưa quá 30 ngày (migration 00007) và TRUNCATE (00008); janitor xoá dòng quá 30 ngày mỗi giờ. Service chạy bằng `lens_app` (chỉ SELECT/INSERT/UPDATE/DELETE, không sở hữu bảng); chỉ owner `lens_migrate` tắt được trigger. Không lưu tiêu đề, đường dẫn, URL đầy đủ hay câu hỏi. Quản lý kênh xem qua `GET /v1/channels/{id}/lens/audit` (2026-12-10) |

Mỗi bảng nằm trong schema của owner (GL-ADR-007), ghi cùng transaction, append-only. Số đếm theo hành động nằm ở metric (ví dụ `lens_audit_events_total{action, actor_type}`); chi tiết chỉ nằm trong bảng.

## 3. Tín hiệu bảo mật trong telemetry (chỉ số đếm)

Telemetry chỉ mang **số đếm** để alert. Chi tiết về ai làm gì nằm trong bảng audit, hoặc trong log WARN không có body:

- `payment_webhook_signature_failures_total{provider,reason}` → `PaymentWebhookSignatureFailures`
- `grpc_server_handled_total{code="Unauthenticated"}` → `InternalAuthRejected`
- `http_server_requests_total{code=~"401|403"}` → `AuthRejectionsSpike`
- 4xx trên `POST /auth/login` → `LoginFailuresSpike`
- 429 → `RateLimitedSpike`

## 4. PLANNED

1. Một luồng audit tập trung: mỗi owner phát event `audit.*` qua outbox (cùng transaction) vào kho bất biến, ví dụ S3 Object Lock (WORM) hoặc một schema `audit` chỉ cho phép INSERT. Không dùng Loki.
2. Chuẩn hoá schema audit: `actor_id`, `actor_type` (user, operator, service), `action`, `target_type`, `target_id`, `outcome`, `reason`, `request_id`, `at`. Không lưu nội dung riêng tư.
3. Alert trên audit: operator refund vượt ngưỡng, thay đổi quyền hàng loạt.
4. Retention theo chính sách sản phẩm (Open ADR). Cần owner quyết cho từng bảng trước khi làm. Đã quyết: `lens.audit_events` giữ 30 ngày (owner, 2026-12-10). Luật nằm trong trigger của database, không chỉ trong janitor, nên không ai xoá được dòng còn hạn; số dòng đã xoá ở `lens_audit_events_expired_total`.
5. Elasticsearch **không** làm kho audit chính. Kho audit phải ghi cùng transaction với thay đổi và không sửa được; Elasticsearch là projection bất đồng bộ, xoá được. Nếu sau này cần tìm audit xuyên service, ES chỉ có thể là bản chiếu đọc-chỉ của luồng `audit.*` ở mục 1, nguồn sự thật vẫn là bảng.
