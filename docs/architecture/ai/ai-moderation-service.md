# AI Moderation (AI-1): kiểm duyệt tin nhắn văn bản

> **Trạng thái:** code xong 2026-12-26, GL-ADR-070 **Proposed**. Đã kiểm bằng unit test, Postgres thật và mô hình thật; **chưa chạy cùng cả hệ thống**. Ảnh, OCR và alt-text: PLANNED.
> Hợp đồng: [contracts/moderation-api.md](../../../contracts/moderation-api.md). Vận hành: [runbooks](../../observability/runbooks.md#moderation-worker).

## 1. Nguyên tắc

| Nguyên tắc | Cách làm |
|---|---|
| Không chặn việc gửi tin | Chấm sau khi tin đã gửi, qua event. Kiểm duyệt chết thì chat vẫn chạy |
| Không ai bị chấm nếu cộng đồng chưa bật | Mặc định `OFF`. Phần AI còn cần cộng đồng đồng ý AI và kênh không tắt AI |
| Người quyết định cuối cùng là người | Không tự cấm, không tự xoá. Tin bị ẩn nằm trong hàng chờ; tác giả khiếu nại được |
| Một mô hình không đủ để ẩn | Cần danh sách của chính cộng đồng, hoặc hai mô hình cùng đồng ý |
| Tin nhắn riêng là riêng | Không bao giờ được chấm |
| Nội dung không rời máy | Chỉ dùng mô hình chạy bằng Ollama trên máy |
| Không giữ nội dung | Bảng `findings` chỉ có id, loại và điểm; giữ 90 ngày |

## 2. Luồng

```
Messaging ──outbox──► SNS ──► SQS glitch-local-moderation ──► moderation-worker
                                                                 │ 1. Rule: từ cấm, link cấm, link giả mạo, tag hàng loạt, lặp tin
                                                                 │ 2. Classifier: bge-m3 → softmax 5 nhãn (vài ms)
                                                                 │ 3. Mô hình chấm: chỉ ca nghi ngờ, và trước khi ẩn
                                                                 ▼
                        Messaging  POST /internal/v1/…/moderation {FLAG | HIDE}
                          một transaction: báo cáo + (ẩn tin) + outbox message.moderated
                                                                 │
                 ┌───────────────────────────┬───────────────────┴─────────┐
                 ▼                           ▼                             ▼
        Hàng chờ của kiểm duyệt viên   Client nạp lại tin            Search bỏ tin khỏi kết quả
                 │ đồng ý / bác
                 └──► message.report_resolved ──► findings.outcome (đo chất lượng)
```

| Tầng | Kết quả | Quyết định |
|---|---|---|
| Rule trong danh sách của cộng đồng | chắc chắn | `AUTO_HIDE` → ẩn; `FLAG` → đánh dấu |
| Rule chung (link giả mạo, tag hàng loạt, lặp tin) | nghi ngờ | đánh dấu |
| Classifier < 0,5 | bình thường | bỏ qua |
| Classifier 0,5–0,95 | nghi ngờ | hỏi mô hình chấm; đồng ý thì đánh dấu |
| Classifier ≥ 0,95 | khá chắc | `FLAG` → đánh dấu ngay; `AUTO_HIDE` → hỏi mô hình chấm, đồng ý mới ẩn, không thì đánh dấu |
| Mô hình chấm không trả lời | — | đánh dấu nếu classifier ≥ 0,8; không bao giờ ẩn |

Người có quyền `MANAGE_MESSAGES` không bị chấm vì chính họ xử lý hàng chờ.

## 3. Sở hữu dữ liệu

- **Moderation** (`moderation` schema): `community_settings`, `findings`.
- **Messaging**: tin nhắn, `moderation_state`, báo cáo (`source = AI`), khiếu nại. Moderation không ghi thẳng vào đây; nó gọi một route có key riêng.
- **Community**: quyền, sự đồng ý AI, danh sách kênh (đọc qua gRPC).

**Tranh chấp.** Mỗi lần gọi mang `content_revision`. Tin đã được sửa sau khi chấm thì Messaging trả `stale` và không làm gì; bản sửa có event riêng. Giao lại một event không tạo báo cáo thứ hai.

## 4. Chất lượng đo được (2026-12-26)

Nhãn do mô hình 7B viết và chấm, hoặc do agent viết tay. **Chưa có người duyệt nhãn**, nên đọc các số này như mức sàn để so các phiên bản, không phải cam kết.

| Phép đo | Kết quả |
|---|---|
| Classifier, 1.229 câu test | đúng nhãn 93,6 % |
| Classifier ở ngưỡng 0,95 | 99,7 % số câu bị bắt là vi phạm thật; bắt được 76 % vi phạm |
| 1.255 câu chat thường ngày, ngưỡng 0,95 | 0 báo nhầm |
| Mô hình chấm trên 160 ca nghi ngờ | gỡ 82 % báo nhầm, giữ 70 % vi phạm; trung vị 0,19 s |
| Cả dây chuyền, `AUTO_HIDE`, 69 câu khó viết tay chưa từng thấy | câu bình thường: 0/44 bị ẩn, 9 bị đánh dấu. Vi phạm: 17/25 ẩn, 6 đánh dấu, 2 lọt |

Chạy lại: `services/moderation/eval/train_classifier.py`, `evaluate_judge.py`. Kết quả lưu ở `report.json`, `judge-report.json`.

## 5. Giới hạn

- Bốn loại: spam, xúc phạm, quấy rối, đe doạ. **Không có** thù ghét và nội dung tình dục, vì chưa có dữ liệu kiểm; giao diện nói rõ điều này.
- Câu nói đùa giữa bạn bè vẫn có thể bị đánh dấu (9/44 câu khó). Vì vậy nên bắt đầu bằng `FLAG`.
- Mỗi tin được chấm một mình, không có ngữ cảnh cuộc trò chuyện.
- Tin gửi trong lúc mô hình chết chỉ qua rule và không được chấm lại.
- Trang vận hành chưa có công tắc riêng cho kiểm duyệt; tắt bằng `MODERATION_ENABLED` / `MODERATION_AI_ENABLED`.
