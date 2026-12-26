# GLITCH — Tài liệu System Design theo bài toán

> **Viết cho:** chủ dự án và người mới vào dự án, muốn hiểu *vì sao* hệ thống được thiết kế như vậy, chứ không chỉ *cái gì* đang chạy.
> **Cập nhật:** 2026-12-02. Nguồn sự thật vẫn là code; mọi khẳng định ở đây đã được đối chiếu với code tại thời điểm viết. Quyết định chính thức nằm trong [sổ ADR](../architecture/architecture-decisions.md).

## Cách đọc

Mỗi file là **một bài toán** mà một hệ thống cộng đồng thời gian thực phải giải. File nào cũng theo cùng khung:

1. **Bài toán:** người dùng cần gì, cái gì có thể hỏng, ràng buộc nào là bất khả xâm phạm.
2. **Khái niệm:** giải thích các thuật ngữ trước khi dùng chúng.
3. **Thiết kế:** các thành phần, luồng chạy, sơ đồ, bảng dữ liệu.
4. **Trade-off:** chọn gì, bỏ gì, *vì sao*, và *được gì / mất gì*.
5. **Khi có sự cố:** từng loại lỗi và hệ thống phản ứng ra sao.
6. **Trạng thái:** IMPLEMENTED (đã có code và test), PARTIAL (có một phần), PLANNED (chỉ là thiết kế).

Đọc theo thứ tự dưới đây nếu muốn đi từ nền móng lên. Muốn tìm hiểu riêng một chủ đề thì mở thẳng file đó; khái niệm chung được giải thích ở [bảng khái niệm](#bảng-khái-niệm-chung) bên dưới.

## Danh sách bài toán

| # | Bài toán | Câu hỏi trung tâm |
|---|---|---|
| 01 | [Xác thực và phân quyền](01-xac-thuc-va-phan-quyen.md) | Ai đang gọi, và người đó được làm gì, khi có 13 service? |
| 02 | [Xương sống sự kiện](02-xuong-song-su-kien.md) | Làm sao để "ghi DB" và "báo cho service khác" không bao giờ lệch nhau? |
| 03 | [Gửi tin nhắn](03-gui-tin-nhan.md) | Làm sao tin nhắn không mất, không trùng, đúng thứ tự, trong ~1 vòng DB? |
| 04 | [Realtime](04-realtime.md) | Làm sao đẩy tin tới hàng nghìn kết nối WebSocket mà một client chậm không kéo cả hệ thống? |
| 05 | [Thanh toán và saga](05-thanh-toan-va-saga.md) | Làm sao thu tiền mà không bao giờ "trừ tiền nhưng không giao hàng", kể cả khi cổng thanh toán im lặng? |
| 06 | [Sổ cái Coin, quà tặng, bảng xếp hạng](06-so-cai-coin-va-qua-tang.md) | Làm sao giữ tiền ảo đúng tới từng đơn vị khi nhiều người tặng quà cùng lúc? |
| 07 | [Livestream](07-livestream.md) | Làm sao một người phát cho nhiều người xem, với chat và quà, mà không làm sập chat thường? |
| 08 | [Thông báo](08-thong-bao.md) | Làm sao báo đúng người, đúng một lần, không spam, và tôn trọng cài đặt của họ? |
| 09 | [Tìm kiếm và AI](09-tim-kiem-va-ai.md) | Làm sao cho tìm kiếm và hỏi đáp AI mà không làm lộ tin của kênh riêng tư? |
| 10 | [Độ tin cậy và quan sát](10-do-tin-cay-va-quan-sat.md) | Làm sao biết hệ thống đang ổn, và khi không ổn thì biết ngay, biết đúng chỗ? |

## Bức tranh tổng thể

```
Trình duyệt ──HTTPS──► Next.js (UI + BFF) ──► Traefik ──ForwardAuth──► gateway-auth (xác minh token)
     │                        │                    │
     │ WebSocket              │ HTTP/gRPC          ├─► Identity      (hồ sơ, bạn bè, follow, chặn)
     ▼                        ▼                    ├─► Community     (cộng đồng, kênh, vai trò, QUYỀN)
Realtime (chat, voice)   các service Go           ├─► Messaging     (tin nhắn, DM, thread, báo cáo)
Live lane (live chat)                              ├─► Notification  (chuông thông báo)
                                                   ├─► Subscription  (gói hội viên, hoá đơn)
                                                   ├─► Payment       (thu tiền, hoàn tiền, kho thẻ)
                                                   ├─► Commerce      (ví Coin, quà, xếp hạng)
                                                   ├─► Cosmetics     (trang trí hồ sơ, gói)
                                                   ├─► Publishing    (Glints: bài đăng, video)
                                                   ├─► Broadcast     (livestream)
                                                   ├─► Media Control (phòng thoại, LiveKit)
                                                   └─► Search (Python, Elasticsearch + AI)

Mỗi service: một schema PostgreSQL riêng ──outbox──► SNS ──► SQS (mỗi consumer một hàng đợi)
                                          └────────► Redis pub/sub ──► Realtime ──► WebSocket
```

Ba nguyên tắc xuyên suốt mọi bài toán:

1. **Mỗi service sở hữu dữ liệu của nó.** Không service nào đọc hay ghi schema của service khác; muốn dữ liệu thì gọi API hoặc nghe sự kiện (GL-ADR-007).
2. **Ghi trạng thái và phát sự kiện trong cùng một transaction** (transactional outbox), rồi giao sự kiện "ít nhất một lần". Mọi consumer vì thế phải idempotent (GL-ADR-009/011).
3. **Fail closed khi không chắc về quyền:** dịch vụ quyết định quyền không trả lời thì từ chối, không đoán (GL-ADR-010).

## Bảng khái niệm chung

Các khái niệm dưới đây xuất hiện ở nhiều file. Mỗi file vẫn giải thích lại khái niệm riêng của nó.

| Khái niệm | Giải thích ngắn | Ví dụ trong GLITCH |
|---|---|---|
| **Bounded context** | Một vùng nghiệp vụ có mô hình dữ liệu và luật riêng, do một service sở hữu. Ranh giới để không ai "sửa giùm" dữ liệu của người khác. | Community sở hữu vai trò và quyền; Messaging chỉ *hỏi* quyền, không tự tính. |
| **Microservice** | Một chương trình triển khai độc lập, sở hữu một bounded context. Đổi lại là phải giao tiếp qua mạng (chậm hơn, có thể lỗi). | 13 service Go + 1 service Python. |
| **BFF (Backend for Frontend)** | Lớp server nằm sát giao diện: gom nhiều API thành một, cắt bớt dữ liệu, đặt timeout. Không phải nơi quyết định quyền. | Route `/api/bff/*` và `/api/gw/*` trong Next.js. |
| **Idempotency (tính lũy đẳng)** | Làm một việc 1 lần hay 10 lần cho cùng kết quả. Cần vì mạng có thể làm một request bị gửi lại. | `Idempotency-Key` khi nạp Coin; `client_message_id` khi gửi tin. |
| **At-least-once / exactly-once** | "Ít nhất một lần": có thể giao trùng, không bao giờ mất. "Đúng một lần" end-to-end qua mạng gần như không đạt được; thay vào đó dùng *at-least-once + xử lý idempotent* = *hiệu quả đúng một lần*. | Relay outbox giao sự kiện ít nhất một lần; consumer chống trùng bằng inbox. |
| **Transactional outbox** | Ghi thay đổi nghiệp vụ *và* bản ghi sự kiện vào cùng transaction DB; một tiến trình khác (relay) đọc bảng outbox và gửi đi. Tránh trường hợp "DB đã ghi mà sự kiện không đi" hoặc ngược lại. | Mọi service có `outbox_events`. |
| **Inbox** | Bảng consumer ghi lại id sự kiện đã xử lý, để sự kiện tới lần hai thì bỏ qua. | `consumer_inbox` ở Notification, Community. |
| **Saga** | Một quy trình nghiệp vụ trải qua nhiều service, không thể nằm trong một transaction DB. Mỗi bước có "bước bù trừ" để hoàn tác nếu các bước sau thất bại. | Nạp Coin `topup.v1`, mua gói `packbuy.v1`, trả hoá đơn `invoicepay.v1`. |
| **Compensation (bù trừ)** | Hành động *nghiệp vụ* ngược lại, không phải rollback DB: đã thu tiền thì hoàn tiền, đã trừ Coin thì cộng lại bằng bút toán mới. | Huỷ intent, hoàn tiền, thu hồi item. |
| **State machine (máy trạng thái)** | Liệt kê trạng thái hợp lệ và các bước chuyển được phép. Mọi chuyển khác bị từ chối. Giúp dữ liệu không bao giờ "kẹt" ở trạng thái vô nghĩa. | Payment intent, broadcast, đơn hàng. |
| **Optimistic concurrency** | Mỗi dòng có cột `version`; cập nhật kèm `WHERE version = <cũ>`. Hai người sửa cùng lúc thì người sau thất bại và phải đọc lại, thay vì ghi đè nhau. | `If-Match` khi đổi gói, sửa kênh. |
| **Guarded update** | `UPDATE … WHERE state = 'PENDING'`: chỉ chuyển khi trạng thái hiện tại đúng như mong đợi; trả về "0 dòng" nếu ai đó đã chuyển trước. Đây là "khoá" rẻ nhất. | Chuyển intent, settle attempt. |
| **Row lock (`FOR UPDATE`)** | Khoá dòng trong transaction cho tới khi commit; transaction khác muốn khoá dòng đó phải chờ. Dùng khi cần đọc-rồi-ghi an toàn. | Khoá ví khi tặng quà, khoá subscription khi áp hoá đơn. |
| **`SKIP LOCKED`** | Khi nhiều worker cùng lấy việc từ một bảng, mỗi worker bỏ qua dòng đang bị worker khác khoá, nên không ai chờ ai và không ai làm trùng. | Relay outbox, saga, reconciler. |
| **Lease (thuê quyền)** | Quyền xử lý một việc trong thời gian giới hạn (vd 30 s). Worker chết thì lease hết hạn, worker khác nhận tiếp. | Saga instance, job quét file. |
| **Fence / generation** | Số đếm tăng mỗi lần "phiên" đổi; lệnh mang số cũ bị từ chối. Chống trường hợp tiến trình cũ (tưởng mình còn quyền) ghi đè tiến trình mới. | `generation` của broadcast, lease phòng thoại. |
| **Circuit breaker** | Đếm lỗi khi gọi một service; lỗi nhiều thì "mở mạch": từ chối ngay trong vài giây thay vì để mọi request treo tới timeout. | Commerce → Payment, Messaging → Community. |
| **Timeout budget** | Chuỗi gọi lồng nhau phải có timeout giảm dần từ ngoài vào trong, để lớp ngoài không bỏ cuộc trước khi lớp trong kịp trả lời. | BFF 15 s > service → Payment 8 s > Payment → PSP 5 s. |
| **Fail closed / fail open** | Khi không chắc: *fail closed* = từ chối (an toàn), *fail open* = cho qua (tiện). Quyền và tiền luôn fail closed. | Community authz không trả lời → 503. |
| **Projection / read model** | Bản sao dữ liệu được dựng lại từ sự kiện, tối ưu cho việc đọc. Không phải nguồn sự thật: hỏng thì dựng lại. | Elasticsearch, bảng xếp hạng trên Redis. |
| **Eventual consistency** | Các bản sao sẽ *dần* khớp với nguồn sự thật sau một khoảng trễ ngắn, thay vì khớp ngay lập tức. | Kết quả tìm kiếm trễ vài giây sau khi gửi tin. |
| **SLI / SLO / error budget** | SLI là chỉ số đo được (vd % request thành công); SLO là mục tiêu (vd 99,9 %); error budget là lượng lỗi được phép (0,1 %). Đốt budget nhanh thì báo động. | SLO gửi tin, đăng nhập, gửi quà. |
| **UUIDv7** | ID 128 bit có phần đầu là thời gian, nên ID tạo sau "lớn hơn" và index B-tree chèn vào cuối (nhanh hơn UUIDv4 ngẫu nhiên). Sinh trong Go, không cần hỏi DB. | Mọi khoá chính. |
| **Keyset pagination** | Phân trang bằng "lấy các dòng sau (time, id) cuối cùng" thay vì `OFFSET`. Không chậm dần khi trang sâu, không bỏ sót khi có dòng mới chèn vào. | Lịch sử tin nhắn, danh sách thông báo. |

## Thuật ngữ trạng thái

- **IMPLEMENTED:** có code, có test; chạy được trên stack local.
- **PARTIAL:** một phần đã làm, phần còn lại ghi rõ.
- **PLANNED:** mới là thiết kế hoặc ADR; chưa có code.
- **Local-first:** mọi thứ chạy trên máy dev (Docker Compose, LocalStack thay AWS). Các con số hiệu năng đo ở local không đại diện cho production (R-08).
