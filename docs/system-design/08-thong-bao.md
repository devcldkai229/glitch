# 08 · Thông báo: đúng người, đúng một lần, không spam

> **Trạng thái:** IMPLEMENTED: notification-api-plan, GL-ADR-031, 040, 058.
> **Code:** `services/notification/internal/application/fanout`, `internal/domain/{notification,preference}`, `cmd/worker` (SQS consumer), web `src/lib/notification/live.ts`.

## 1. Bài toán

Cái chuông thông báo nghe đơn giản, nhưng sai một chút là người dùng bị làm phiền hoặc bị lộ thông tin:

- **Đúng người:** được nhắc `@tên`, được trả lời, được mời, bị kick, bạn gửi lời mời, bạn bắt đầu live, tiền đã nạp hoặc đã hoàn.
- **Không lộ:** người không xem được kênh riêng tư thì không nhận thông báo về tin trong kênh đó, kể cả khi bị nhắc tên. Người đã chặn mình không làm mình nhận thông báo.
- **Đúng một lần:** sự kiện tới hai lần (at-least-once) không tạo hai thông báo.
- **Không spam:** `@everyone` trong community 50.000 người không được tạo 50.000 dòng. Người đã tắt thông báo kênh thì không nhận.
- **Theo kịp thay đổi:** tin bị sửa thì đoạn trích trong thông báo đổi theo; tin bị xoá hoặc bị kiểm duyệt ẩn thì đoạn trích biến mất.
- **Không chặn ai:** Notification chậm hay chết không được làm chậm việc gửi tin.

## 2. Khái niệm

- **Fan-out on write (đẩy khi ghi):** lúc sự kiện xảy ra, tạo sẵn một dòng thông báo cho từng người nhận. Đọc chuông vì thế rất nhanh (một truy vấn theo người nhận). Ngược lại là **fan-out on read** (tính khi mở chuông), rẻ khi ghi nhưng chậm khi đọc. GLITCH chọn *on write* cho thông báo cá nhân (mention, reply), và **không tạo dòng** cho các thứ "phát cho cả nhóm" như `@everyone`: thứ đó thể hiện bằng huy hiệu chưa đọc của kênh.
- **Candidate → filter:** trước tiên liệt kê *ứng viên* (ai *có thể* nhận), rồi lọc qua ba lớp: quyền (ACL), chặn (block), cài đặt (preference).
- **Thông báo giao dịch:** báo về tiền và tài khoản (PAYMENT, SYSTEM). Không cài đặt nào tắt được, vì người dùng *cần* biết.

## 3. Thiết kế

### 3.1 Luồng

```
Messaging / Community / Identity / Broadcast / Payment
        │ outbox → SNS (domain-events)
        ▼
SQS glitch-local-notification  (filter: message.*, member.*, community.ownership_transferred,
                                identity.friend.*, identity.user.deletion_started,
                                broadcast.started, payment.succeeded|failed|refunded|refund_failed)
        ▼
Notification worker: Decode (poison → DLQ) → Handle theo event_type
        │
        ├─ message.created
        │     1. ứng viên: người được @nhắc + thành viên của vai trò được @nhắc (tối đa 500/vai trò)
        │                 + tác giả tin được trả lời + tác giả gốc của thread (REPLY)
        │                 − chính tác giả; @everyone: KHÔNG tạo dòng
        │     2. ACL: Community.CheckUsers(kênh, ứng viên, VIEW_CHANNEL)  ← ai không xem được thì bỏ
        │     3. Chặn: Identity blocks (người nhận đã chặn tác giả thì bỏ)
        │     4. Cài đặt: kênh > community > toàn cục; mute có hạn; "chỉ khi nhắc tên"
        │     5. INSERT … ON CONFLICT DO NOTHING (một dòng / người nhận / sự kiện / loại)
        ├─ message.edited  → cập nhật đoạn trích; không còn hiển thị (bị kiểm duyệt) → xoá đoạn trích
        ├─ message.deleted → thông báo của tin đó mất đoạn trích và không còn dẫn tới tin
        ├─ member.kicked / banned / joined / left, ownership → SYSTEM (bỏ qua cài đặt;
        │     KHÔNG ghi ai là moderator đã kick, để không lộ danh tính người kiểm duyệt)
        ├─ identity.friend.requested / accepted → FRIEND_REQUEST / FRIEND_ACCEPTED
        ├─ broadcast.started (live PUBLIC) → LIVE_STARTED cho bạn bè (danh sách phân trang, có hạn)
        ├─ payment.* → PAYMENT cho người trả tiền (giao dịch, bỏ qua cài đặt)
        └─ identity.user.deletion_started → xoá dữ liệu của người đó, báo lại Identity
        ▼
Dòng mới ──outbox notification.created──► Realtime (rt:user:{recipient}) ──► chuông nhảy số
```

### 3.2 Chống trùng

- Khoá `UNIQUE (recipient_user_id, source_event_id, notification_type)`: sự kiện tới lần hai thì `ON CONFLICT DO NOTHING`, không có dòng mới.
- **Chỉ dòng thật sự được chèn** mới sinh sự kiện `notification.created` để đẩy realtime. Không có chuông nhảy số hai lần.

### 3.3 Cài đặt (preference)

Ba cấp: toàn cục, community, kênh. **Cấp cụ thể nhất thắng** (kênh > community > toàn cục). Mỗi cấp có:
- `DeliverInApp`: có hiện trong chuông không;
- `MentionsOnly`: chỉ báo khi bị nhắc tên, không báo khi có người trả lời;
- `MuteUntil`: tắt tới một thời điểm. Mute ở *bất kỳ* cấp nào còn hiệu lực đều tính.

SYSTEM và PAYMENT bỏ qua cài đặt.

### 3.4 Các loại đặc biệt

- **DM:** không tạo dòng chuông cho từng tin (GL-ADR-031). DM hiện bằng huy hiệu chưa đọc riêng; một chuông mỗi tin riêng là spam.
- **LIVE_STARTED:** chỉ cho live PUBLIC, gửi cho bạn bè đã chấp nhận (danh sách lấy theo trang từ Identity), bỏ người đã chặn host, có `expires_at` (live kết thúc thì thông báo vô nghĩa). Sự kiện quá cũ thì không báo ai.
- **PAYMENT:** đoạn trích là một JSON nhỏ (mục đích, số tiền, lý do hoàn). Web dịch thành câu tiếng Việt hoặc tiếng Anh. Tiền về muộn thì không báo "thành công" (chỉ báo "đã hoàn"); thẻ bị từ chối thì không báo (đã thấy ngay trên màn hình).

### 3.5 Web

- Server lưu *mã* (`title = "payment.refunded"`, `"member.kicked"`). Web dịch thành câu theo ngôn ngữ người dùng (`notif.*` trong i18n). Đổi câu chữ không cần migration, và một thông báo hiển thị đúng ngôn ngữ cho cả người dùng tiếng Anh lẫn tiếng Việt.
- Bấm vào thông báo thì web hỏi `GET /v1/notifications/{id}/target`. Notification hỏi lại Community xem người dùng *bây giờ* còn `VIEW_CHANNEL` và `READ_HISTORY` không, rồi mới trả về vị trí tin. Mất quyền thì web báo "không còn khả dụng". Thông báo cũ không thành cửa sau vào kênh mình đã bị đuổi.

## 4. Trade-off

| Quyết định | Được gì | Mất gì |
|---|---|---|
| Fan-out on write cho mention/reply | Mở chuông nhanh, phân trang keyset | Ghi nhiều dòng khi nhắc vai trò lớn (giới hạn 500/vai trò) |
| `@everyone` không tạo dòng | Không có bão ghi 50.000 dòng | Người dùng không thấy `@everyone` trong chuông, chỉ thấy ở huy hiệu kênh |
| Kiểm ACL lúc tạo (Community.CheckUsers) | Không lộ tin của kênh riêng tư | Một lần gọi Community cho mỗi tin có nhắc tên |
| Consumer bất đồng bộ qua SQS | Gửi tin không bao giờ chờ Notification | Thông báo trễ ~1 s |
| Lưu mã, dịch ở client | Đa ngôn ngữ, đổi câu chữ không migration | Client phải biết mọi mã |
| PAYMENT/SYSTEM bỏ qua cài đặt | Người dùng luôn biết chuyện về tiền và tài khoản | Không tắt được (chủ ý) |

## 5. Khi có sự cố

| Sự cố | Kết quả |
|---|---|
| Sự kiện trùng | Unique bỏ qua |
| Community chết khi kiểm ACL | Lỗi → tin SQS được giao lại sau visibility timeout; 5 lần thì vào DLQ. **Không bao giờ báo khi chưa kiểm được quyền** |
| Payload hỏng hoặc thiếu id | Poison → DLQ |
| Notification chết | Sự kiện chờ trong SQS tối đa 4 ngày |
| Tin bị xoá sau khi đã báo | Đoạn trích bị xoá; bấm vào không còn dẫn tới tin |

## 6. Giới hạn

- Chưa có email hay push trên điện thoại; chỉ có chuông trong app.
- Danh sách thành viên của một vai trò bị giới hạn 500 khi mở rộng; vai trò lớn hơn thì cắt bớt (truncated).
