# GLITCH — Sổ rủi ro kiến trúc

> **Cập nhật:** 2026-12-02. Rà lại mỗi khi thêm service, đổi luồng tiền hoặc đổi hạ tầng.
> - **Khả năng (K) / Ảnh hưởng (A):** 1 thấp – 3 cao. **Điểm** = K × A.
> - **Trạng thái:** OPEN (chưa xử lý), MITIGATED (đã giảm, còn rủi ro dư), CLOSED (đã xử lý, có test hoặc luật CI giữ lại), ACCEPTED (chấp nhận có lý do).

## 1. Đang mở hoặc đã giảm

| ID | Rủi ro | K | A | Điểm | Giảm thiểu hiện có | Việc tiếp theo | Trạng thái |
|---|---|---|---|---|---|---|---|
| R-01 | Một instance PostgreSQL cho mọi schema (local); hỏng thì toàn bộ dừng | 2 | 3 | 6 | Mỗi service một schema và một role, không cross-schema; snapshot S3 local | Tách cluster theo service khi lên cloud; backup PITR | ACCEPTED (local-first) |
| R-02 | LocalStack mất dữ liệu S3 khi restart (avatar, sticker, video) | 3 | 2 | 6 | `pnpm s3:restore` từ snapshot; `stickers:restore` | Persistence của LocalStack hoặc MinIO khi chủ dự án duyệt | MITIGATED |
| R-03 | Saga kẹt ở FAILED (bù trừ lỗi 20 lần) cần người xử lý | 1 | 3 | 3 | Metric `saga_transitions_total`; luật `SagaFailed` (page) và `SagaCompensationsHigh`; runbook ở [slo.md §6](slo.md#saga) | Trang admin xem và chạy lại saga | MITIGATED |
| R-04 | Callback Payment → Commerce thành dead letter sau 12 lần | 1 | 2 | 2 | Saga tự đọc Payment khi tới deadline; người mua quay lại cũng gọi confirm | API phát lại dead letter cho Payment (Commerce đã có) | MITIGATED |
| R-06 | Cảnh báo chưa tới được người trực: Alertmanager có (định tuyến page/ticket, inhibit), nhưng receiver chưa nối kênh nào ra ngoài | 2 | 2 | 4 | Alertmanager trong profile `obs` (http://localhost:9097), Grafana đọc được; Prometheus scrape cả 13 service | Nối receiver `page` vào một kênh (webhook, email, Slack) khi có môi trường thật | MITIGATED |
| R-07 | Egress (Chrome headless) tốn CPU; máy dev quá tải khi nhiều live | 2 | 2 | 4 | `LIVE_MAX_CONCURRENT`; harness load có bảo vệ tài nguyên | Đo trần trên máy mục tiêu | MITIGATED |
| R-08 | Số đo tải chỉ ở local, không đại diện production | 3 | 1 | 3 | Báo cáo ghi rõ giới hạn | Chạy tải trên môi trường giống production khi có | ACCEPTED |
| R-09 | Báo cáo DM chưa có người xử lý (không community nào sở hữu DM) | 2 | 2 | 4 | DM trả `NOT_REPORTABLE`; người dùng chặn được người kia | Nhóm kiểm duyệt nền tảng | OPEN |
| R-10 | Subscription vẫn tự gọi PayOS và giữ vault thẻ riêng (hai luồng thu tiền) | 2 | 2 | 4 | Cả hai đều là mock hoặc giả lập | Payment phase 2: chuyển Subscription sang intent | OPEN |
| R-11 | Tỉ giá USD → Coin cố định (25.000 đ) là chính sách giả lập | 1 | 1 | 1 | Giá chốt trên đơn; ghi trong ADR-057 | Chủ dự án quyết khi có tiền thật | ACCEPTED |
| R-12 | Trace dừng ở outbox của Community và Messaging: cột `traceparent` có sẵn nhưng chưa được ghi | 2 | 1 | 2 | Đã xong (2026-12-02): Identity, Notification, Subscription, Publishing, cùng Commerce, Broadcast, Payment trước đó. Consumer vẫn mở span mới | Messaging: 12 câu thuộc request (send pipeline, sửa/xoá, ghim, reaction, thread, read-state); làm riêng, có EXPLAIN và E2E vì nằm trên đường gửi tin. Community: 24 câu. Job nền giữ NULL | MITIGATED |
| R-13 | Projection Elasticsearch có thể trễ so với nguồn | 2 | 1 | 2 | Kiểm quyền lần cuối khi trả kết quả (hai lớp); backfill | Đo độ trễ indexer | MITIGATED |
| R-14 | Phụ thuộc Cognito thật: mất mạng thì không đăng nhập được | 1 | 3 | 3 | JWKS cache; fail closed 503 | Không có (chủ trương GL-ADR-019) | ACCEPTED |
| R-16 | Dữ liệu test E2E tồn tại trong DB dùng chung (ledger append-only không xoá được) | 3 | 1 | 3 | Mỗi kịch bản archive hoặc retire dữ liệu của nó và khôi phục loadout | DB riêng cho E2E (testcontainers) khi chạy CI | MITIGATED |

## 2. Đã đóng (có test hoặc luật giữ lại)

| ID | Rủi ro | Đóng bằng | Ngày |
|---|---|---|---|
| R-20 | Đã trả tiền nạp nhưng request chết, Coin không được cộng | Saga `topup.v1` cùng callback CloudEvent | 2026-12-02 |
| R-21 | Cosmetics không cấp được gói sau khi đã trừ Coin | Bù trừ của `packbuy.v1` (hoàn Coin) | 2026-12-02 |
| R-22 | Cổng metrics chiếm cổng gRPC (Identity, Community bị 503) | Đổi sang 9181/9182; luật 7 trong `arch-check.mjs` | 2026-12-02 |
| R-23 | Cache authz của batch trả lời cho Check, làm mất community/mute (moderator nhận 404, có thể bỏ qua mute) | Tách khoá cache; unit test hồi quy | 2026-12-02 |
| R-24 | Lệch contract API hoặc sự kiện so với code | `contracts-check.mjs` trong CI | 2026-12-02 |
| R-25 | Vi phạm ranh giới (import chéo, SQL sang schema khác) | `arch-check.mjs` trong CI | 2026-12-02 |
| R-26 | Outbox ghi `next_attempt_at` theo đồng hồ app, relay bỏ sót sự kiện | Dùng `now()` của DB | 2026-12-02 |
| R-28 | Community chậm hoặc chết làm mọi request của Messaging và Realtime treo tới timeout | Breaker `obs.NewBreaker` cho client authz, vẫn fail closed; unit test breaker mở thì không gọi RPC | 2026-12-02 |
| R-29 | `services:stop` để sót tiến trình cũ (cổng gRPC, metrics, live lane), nên lần chạy sau bind thiếu listener | `stop-all.ps1` quét thêm 24 cổng phụ, chỉ dừng nhị phân của repo, rồi kiểm lại: còn sót thì exit 1 và `run-all` không khởi động | 2026-12-02 |
| R-27 | Sự kiện lỗi được retry mãi | Dead letter sau 10 lần (Commerce) và 12 lần (Payment), có API phát lại | 2026-12-01 |
