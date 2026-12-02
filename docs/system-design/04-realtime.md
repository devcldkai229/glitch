# 04 · Realtime: đẩy sự kiện tới hàng nghìn WebSocket

> **Trạng thái:** IMPLEMENTED: GL-ADR-009, 041, 045, 055.
> **Code:** `services/realtime/internal/hub` (chat, voice, presence), `internal/live` (live lane), `internal/domain/ticket`, `internal/adapters/inbound/ws`.

## 1. Bài toán

Người đang mở app phải thấy tin mới, người đang gõ, hiệu ứng, trạng thái phòng thoại **ngay lập tức** (dưới 1 giây), mà không phải F5. Kết nối phù hợp là **WebSocket**: một kết nối TCP mở lâu, hai chiều.

Cái khó:

- **Fan-out:** một tin trong kênh 5.000 người phải gửi 5.000 lần.
- **Client chậm:** điện thoại 3G không đọc kịp. Nếu server chờ nó, *mọi người khác* trong kênh bị chậm theo.
- **Nhiều máy chủ:** người A kết nối vào node 1, người B vào node 2. Tin của A phải tới B.
- **Quyền thay đổi giữa chừng:** người bị kick phải ngừng nhận tin của kênh, dù kết nối WebSocket vẫn mở.
- **Token hết hạn giữa chừng:** kết nối sống hàng giờ, nhưng access token chỉ sống 1 giờ.
- **Livestream:** 10.000 người xem bấm "thả tim" liên tục không được làm sập chat thường.

## 2. Khái niệm

- **WebSocket:** nâng cấp từ một request HTTP thành kênh hai chiều lâu dài. Server đẩy được bất cứ lúc nào.
- **Pub/sub với Redis:** node nào cần tin của kênh X thì `SUBSCRIBE rt:ch:X`; service phát tin `PUBLISH rt:ch:X`. Redis chuyển tới mọi node đang nghe. Không lưu lại: không ai nghe thì tin mất. Vì vậy đây là đường *best-effort*.
- **Back-pressure:** cơ chế báo "chậm lại" khi bên nhận không theo kịp. Ở đây là hàng đợi có giới hạn cho mỗi client.
- **Sharding trong bộ nhớ:** chia bảng "kênh → danh sách client" thành 64 mảnh, mỗi mảnh một khoá riêng. Nhiều kênh cập nhật cùng lúc mà không tranh một khoá.
- **Encode-once:** mã hoá JSON của một frame *một lần*, rồi gửi cùng mảng byte cho 5.000 client. Không mã hoá 5.000 lần.
- **Ticket một lần:** chuỗi ngẫu nhiên 256 bit, sống vài chục giây, dùng đúng một lần để mở WebSocket. Trình duyệt không gắn được header `Authorization` cho WebSocket; đặt access token lên URL thì token bị ghi vào log. Ticket giải quyết cả hai vấn đề.
- **Resync / backfill:** server báo client "bạn có thể đã hụt tin ở kênh X"; client gọi HTTP lấy các tin sau `after_seq`.

## 3. Thiết kế

### 3.1 Kết nối

```
1. Web (đã đăng nhập) ──POST /v1/tickets (Bearer access token, qua ForwardAuth)──► Realtime
                       ◄── ticket (256 bit, lưu dạng hash trong Redis, TTL ngắn) ──
2. Web ──WS /ws?ticket=… ──► Realtime: đổi ticket (xoá ngay khi dùng), biết user + hạn token
3. Client gửi "subscribe [kênh…]" ──► Realtime hỏi Community (gRPC, cache) user có quyền xem không
   → chỉ các kênh được phép mới vào registry
4. Gần hết hạn token: server yêu cầu ticket mới (reauth) trên cùng kết nối; không có thì đóng
```

Ticket được lưu dạng hash: Redis bị lộ cũng không dùng được ticket.

### 3.2 Hub: registry có shard và fan-out không chặn

```
                        Redis (rt:ch:*, rt:user:*, rt:comm:*)
                                   │ một kết nối SUBSCRIBE / node
                                   ▼
                          ┌── Hub (một node) ──────────────────────────────┐
                          │ shards[64]: map kênh → tập client (RWMutex)     │
                          │ users[64]:  map user → client (stream riêng)    │
                          │ comms[64]:  map community → client              │
                          │                                                 │
   frame tới rt:ch:X ───► │ 1. decode một lần, encode frame một lần         │
                          │ 2. RLock đúng shard của X                       │
                          │ 3. với mỗi client: thử đẩy vào hàng đợi (256)   │
                          │      đầy → bỏ frame, đếm drop, gửi "resync X"   │
                          │      quá 3 drop trong 30 s → đóng mã 4008       │
                          └─────────────────────────────────────────────────┘
                                   │ mỗi client một goroutine ghi riêng
                                   ▼
                               WebSocket
```

- **Không bao giờ chờ client chậm.** Đẩy vào hàng đợi là thao tác không chặn; đầy thì bỏ. Client chậm chịu hậu quả (phải backfill, hoặc bị ngắt), những người khác không bị ảnh hưởng.
- **Đếm tham chiếu subscription Redis:** client đầu tiên của kênh X trên node thì node mới `SUBSCRIBE rt:ch:X`; client cuối rời thì `UNSUBSCRIBE`. Một khoá riêng (`subMu`) giữ cho "unsubscribe cuối" và "subscribe đầu" của cùng kênh không tới Redis sai thứ tự. Đường fan-out không bao giờ lấy khoá này.
- **Ba loại stream:** kênh (`rt:ch`) cho tin trong kênh; user (`rt:user`) cho DM, con trỏ đã đọc, kết quả quét file của riêng một người; community (`rt:comm`) cho sự kiện cấp community.
- **Thu hồi quyền:** hub nghe sự kiện thành viên (`member.kicked`, `member.banned`, …) của community. Có sự kiện thì kiểm lại quyền của các client liên quan và gỡ subscription. Việc kiểm lại chạy qua một semaphore tối đa 64 worker, để một cơn bão sự kiện không làm nghẽn hub.
- **Presence (đang online):** khoá Redis có TTL 75 s, được làm mới khi kết nối còn sống. Node chết thì presence tự hết hạn, không cần dọn.

### 3.3 Live lane: tách riêng cho livestream

Livestream có đặc tính khác hẳn chat (GL-ADR-041):

| | Chat thường (hub) | Live lane |
|---|---|---|
| Số người một "phòng" | vài chục – vài nghìn | tới hàng chục nghìn |
| Tần suất sự kiện | thấp | rất cao (tim, quà, chat dồn dập) |
| Cần chính xác từng sự kiện? | có (tin nhắn) | tim thì không; **quà thì có** |
| Lưu lịch sử | vĩnh viễn (Messaging) | chat 12 giờ |

Nên live lane là **cùng binary Realtime chạy `--mode=live`** (cổng :8095) với **Redis riêng** (`redis-live`): một cơn bão ở live không ảnh hưởng chat và voice.

- **Vé xem:** Broadcast Control cấp vé (JWT ký bằng secret chung) cho thành viên hoặc khách xem live PUBLIC. Vé mang vai trò sân khấu (host, cohost, moderator) và chế độ slow mode.
- **Chat:** tối đa 300 ký tự, mặc định 1 tin/giây/người; slow mode do host đặt. Lịch sử là danh sách Redis có giới hạn và một tin ghim (GL-ADR-045). Tin trả lời trích dẫn từ bản sao của chính lane.
- **Reaction gộp theo bucket 250 ms:** 10.000 tim mỗi giây thành 4 frame mỗi giây ("+2.517 tim"), thay vì 10.000 frame.
- **Quà không bao giờ bị gộp hay lấy mẫu:** mỗi quà là một giao dịch tiền ảo có biên lai; frame quà luôn được gửi riêng, chống trùng theo `gift_send_id`.
- **Đếm người xem gần đúng theo node, có TTL:** không giữ danh sách ai đang xem (không có roster). Đó là điều cố ý: danh sách 10.000 người tốn bộ nhớ và là dữ liệu riêng tư.
- **Bảng xếp hạng:** socket `/live/board` (không cần vé, có allowlist origin, tối đa 10.000 kết nối mỗi node) nhận gợi ý không dữ liệu, gộp còn 1 lần/giây (GL-ADR-055).

## 4. Trade-off

| Quyết định | Được gì | Mất gì |
|---|---|---|
| Best-effort + backfill thay vì đảm bảo giao | Hub đơn giản, nhanh; client chậm không kéo ai | Client phải biết backfill theo `after_seq` |
| Bỏ frame khi hàng đợi đầy | Không có client nào làm nghẽn hub | Client chậm thấy giật, phải đồng bộ lại |
| Ngắt client quá 3 drop/30 s | Bảo vệ bộ nhớ node | Mạng kém thì bị ngắt nhiều hơn (client tự kết nối lại) |
| 64 shard | Ít tranh khoá | Code phức tạp hơn một map + một mutex |
| Redis pub/sub làm xương sống giữa các node | Đơn giản, độ trễ ms | Redis là điểm lỗi chung; không lưu tin |
| Ticket một lần thay vì token trên URL | Token không vào log; ticket bị lộ cũng vô dụng ngay sau đó | Thêm một request trước khi mở socket |
| Live lane tách process và Redis | Cô lập sự cố, scale riêng | Thêm một process và một Redis để vận hành |
| Gộp reaction 250 ms | Băng thông giảm hàng nghìn lần | Hoạt ảnh trễ tối đa 250 ms |
| Không có roster người xem | Rẻ, riêng tư | Không hiển thị được "ai đang xem" |

## 5. Phương án đã loại

- **Server-Sent Events (SSE):** một chiều; chat cần client gửi (typing, subscribe, chat live).
- **Polling:** độ trễ cao, tốn tài nguyên khi đông người.
- **Gửi đồng bộ, chờ từng client:** một client 3G làm chậm cả kênh. Loại.
- **Một Redis chung cho live và chat:** cơn bão tim ở live làm chậm tin nhắn thường. Loại.
- **NATS / Kafka cho fan-out:** chưa cần ở quy mô hiện tại; Redis đã có sẵn.

## 6. Khi có sự cố

| Sự cố | Kết quả |
|---|---|
| Client mạng yếu | Bị bỏ frame → nhận "resync" → backfill; quá ngưỡng thì bị ngắt và tự kết nối lại |
| Redis chết | Realtime ngừng đẩy; dữ liệu không mất (đã nằm trong Postgres); client backfill khi Redis sống lại |
| Một node Realtime chết | Client kết nối lại vào node khác (xin ticket mới); presence hết hạn sau 75 s |
| Community chết khi subscribe | Từ chối subscribe ngay (breaker), fail closed |
| Người bị kick | Sự kiện thành viên → kiểm lại → gỡ subscription |
| Bão reaction ở live | Gộp bucket; chat thường không bị ảnh hưởng (Redis khác) |

## 7. Giới hạn

- Các con số (10.000 socket/node, 100K WS mục tiêu của GL-ADR-015) là **mục tiêu**, chưa có kiểm thử tải đại diện production (R-08).
- Đếm người xem là gần đúng theo node.
