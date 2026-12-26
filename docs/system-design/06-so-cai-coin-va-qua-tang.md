# 06 · Sổ cái Coin, quà tặng và bảng xếp hạng

> **Trạng thái:** IMPLEMENTED: GL-ADR-042, 043, 046, 047, 055, 057.
> **Code:** `services/commerce` (migrations 00001–00011, `internal/adapters/outbound/postgres/store.go`, `redisboard`).
> **Liên quan:** nạp Coin bằng tiền thật nằm ở [05 · Thanh toán và saga](05-thanh-toan-va-saga.md).

## 1. Bài toán

Coin là tiền ảo của GLITCH. Người dùng nhận Coin bằng ba cách: quà hằng ngày miễn phí, nạp tiền, phần thưởng bảng xếp hạng. Họ tiêu Coin để tặng quà trong livestream và mua gói trang trí.

Những gì phải đúng tuyệt đối:

- **Không ai có số dư âm.** Không ai tiêu được Coin mình không có.
- **Không bao giờ có Coin "tự sinh" hoặc "tự mất".** Mọi Coin đều đi từ đâu tới đâu, kiểm toán được.
- **Bấm "tặng" hai lần do mạng lag thì chỉ trừ một lần.**
- **100 người tặng cùng lúc** cho một host mà không ai vượt số dư, không deadlock.
- **Hoàn tác** (hoàn quà, hoàn gói) không xoá lịch sử.
- **Bảng xếp hạng** cập nhật trong vài giây với hàng nghìn lượt tặng, nhưng không thành nguồn sự thật.

Đây là bài toán **kế toán**. Ngành kế toán đã giải nó từ thế kỷ 15 bằng **bút toán kép**.

## 2. Khái niệm

### 2.1 Sổ cái kép (double-entry ledger)

Mỗi giao dịch gồm ít nhất hai **bút toán** (entry), và **tổng các bút toán của một giao dịch luôn bằng 0**:

```
Giao dịch "An tặng 50 Coin":
  ví An (SPENDABLE)        −50
  quỹ nền tảng GIFT_SINK   +50
  ───────────────────────── tổng = 0
```

Hệ quả:
- Coin không tự sinh: muốn cộng cho ai thì phải trừ ở một tài khoản khác. Quà hằng ngày trừ ở `GRANT_SOURCE` (tài khoản nền tảng được phép âm), nạp tiền trừ ở `TOPUP_SOURCE`.
- Tổng số dư của **mọi** tài khoản luôn bằng 0. Đây là phép kiểm đối soát đơn giản nhất.

### 2.2 Bất biến (immutable) và bút toán bù

- Bút toán **không bao giờ bị sửa hay xoá**. Trigger `trg_ledger_entries_immutable` chặn mọi `UPDATE`/`DELETE`.
- Muốn hoàn tác thì **ghi một giao dịch mới ngược lại** (`GIFT_REFUND`, `PACK_REFUND`), trỏ về giao dịch gốc (`reversal_of`).
- Lịch sử vì thế là "nhật ký chỉ ghi thêm" (append-only). Trả lời được câu "số dư lúc 3 giờ chiều qua là bao nhiêu".

### 2.3 Số dư được dẫn xuất, nhưng có cache

Về lý thuyết, số dư = tổng bút toán của tài khoản. Tính tổng mỗi lần đọc thì chậm, nên mỗi tài khoản có `balance_cache`, cập nhật **trong cùng transaction** với bút toán. Job đối soát (mỗi 5 phút) so `balance_cache` với tổng bút toán. Lệch thì cảnh báo; **không bao giờ sửa cache bằng tay**, chỉ ghi giao dịch `ADJUSTMENT`.

### 2.4 Deferred constraint trigger

Trigger kiểm "tổng = 0" chạy `AFTER INSERT … DEFERRABLE INITIALLY DEFERRED`: nó chỉ kiểm **lúc COMMIT**, không phải sau từng dòng. Bút toán đầu (−50) tạm thời làm tổng lệch; tới lúc commit thì cả hai dòng đã có. Giao dịch nào lệch thì COMMIT thất bại và mọi thứ rollback.

### 2.5 Thứ tự khoá và deadlock

Deadlock xảy ra khi giao dịch A khoá X rồi chờ Y, trong khi B khoá Y rồi chờ X. Cách tránh kinh điển: mọi giao dịch khoá theo **cùng một thứ tự**. Commerce làm gọn hơn nữa: **mỗi giao dịch chỉ khoá đúng một tài khoản user**. Tài khoản nền tảng (GIFT_SINK, GRANT_SOURCE…) không bao giờ bị khoá; chúng được phép âm, và cập nhật `balance_cache` của chúng là phép cộng nguyên tử. Không có hai khoá thì không thể có deadlock.

## 3. Thiết kế

### 3.1 Bảng dữ liệu

| Bảng | Nội dung | Ràng buộc quan trọng |
|---|---|---|
| `wallet_accounts` | Tài khoản: `owner_type` USER hoặc PLATFORM, `purpose` (SPENDABLE, RECEIVED, GRANT_SOURCE, GIFT_SINK, …), `balance_cache` | `CHECK (owner_type = 'PLATFORM' OR balance_cache >= 0)`: user không bao giờ âm |
| `ledger_transactions` | Một giao dịch: `business_type`, `business_id`, `actor_id`, `idempotency_key`, `request_hash` | `UNIQUE (actor_id, idempotency_key)`, `UNIQUE (business_type, business_id)` |
| `ledger_entries` | Bút toán: tài khoản, `delta_units ≠ 0` | Bất biến (trigger); tổng theo giao dịch = 0 (trigger deferred) |
| `gift_sends` | Một lượt tặng: người tặng, người nhận, quà, số lượng, giá, trạng thái COMMITTED/REFUNDED | `total = unit_price × quantity`, không tự tặng, REFUNDED ⇔ có giao dịch hoàn |
| `topup_orders`, `pack_orders` | Đơn nạp, đơn mua gói (xem file 05) | `UNIQUE (user_id, idempotency_key)` |

Hai ràng buộc `UNIQUE` trên `ledger_transactions` là **hai lớp idempotency**:
- `(actor_id, idempotency_key)`: client gửi lại cùng key thì không tạo giao dịch thứ hai;
- `(business_type, business_id)`: *nghiệp vụ* chỉ được ghi sổ một lần, bất kể key. Ví dụ đơn nạp #X chỉ có một giao dịch TOP_UP, kể cả khi saga chạy bước "cộng Coin" ba lần.

### 3.2 Luồng tặng quà

```
Người xem ──POST /v1/broadcasts/{id}/gifts (Idempotency-Key)──► Commerce
   1. Kiểm key (8–128 ký tự), tính request_hash = hash(broadcast, gift, qty, voucher)
   2. Đã có giao dịch với (user, key)?
        cùng hash → trả biên lai cũ (200, Idempotent-Replayed: true)
        khác hash → 409 idempotency_conflict
   3. Hỏi Broadcast: live còn LIVE? host còn bật quà? người xem được xem?   ← NGOÀI transaction
   4. BEGIN
        khoá ví người tặng (SELECT … FOR UPDATE)          ← khoá duy nhất
        kiểm lại key dưới khoá (hai request song song cùng key)
        số dư < tổng → INSUFFICIENT
        INSERT ledger_transactions (GIFT_SEND)
        INSERT 2 bút toán: người tặng −tổng, GIFT_SINK +tổng
        cập nhật balance_cache của cả hai
        INSERT gift_sends
        INSERT outbox (gift.sent)
      COMMIT                                               ← trigger "tổng = 0" chạy ở đây
   5. Relay: gift.sent → Redis của live lane → hiệu ứng quà trên màn hình mọi người xem
```

**Vì sao bước 3 nằm ngoài transaction?** Gọi mạng trong lúc giữ khoá ví thì mọi lượt tặng của người đó phải chờ theo độ trễ của Broadcast. Quy tắc chung của repo: **không bao giờ giữ transaction qua một lời gọi HTTP**. Đổi lại có một khe nhỏ: live có thể kết thúc giữa bước 3 và bước 4. Hệ quả chấp nhận được: quà tặng vào giây cuối của live vẫn được ghi.

**Vì sao kiểm key hai lần** (bước 2 không khoá, bước 4 có khoá)? Bước 2 là đường nhanh cho các lần thử lại thông thường. Bước 4 bắt trường hợp hai request cùng key tới song song: request thứ hai chờ khoá, rồi thấy giao dịch của request thứ nhất. Thêm một lớp nữa: nếu cả hai vẫn lọt, `UNIQUE` của DB từ chối request sau, và code chuyển sang trả biên lai cũ.

**Quà không vào ví host.** Commerce là *simulator* (GL-ADR-042): không trả tiền cho creator, không rút tiền. Coin tặng đi vào `GIFT_SINK` của nền tảng. Bảng xếp hạng đếm từ `gift_sends`, không từ ví host.

### 3.3 Đồng thời: 100 người cùng tặng

- Mỗi lượt tặng khoá **ví của chính người tặng**. 100 người tặng khác nhau nghĩa là 100 khoá khác nhau, chạy song song hoàn toàn.
- Một người bấm tặng 10 lần liên tiếp: các giao dịch xếp hàng trên khoá ví của họ. Lần nào làm số dư âm thì bị từ chối. Test integration "chi vượt số dư đồng thời" xác nhận đúng N lần thành công và số dư cuối ≥ 0.
- `GIFT_SINK` được cập nhật bởi mọi giao dịch nhưng không bao giờ bị `SELECT … FOR UPDATE`. `UPDATE … SET balance_cache = balance_cache + $x` vẫn lấy khoá dòng trong chốc lát; đây là điểm nóng duy nhất. Ở quy mô lớn có thể chia thành N tài khoản sink rồi cộng gộp (PLANNED nếu đo thấy cần).

### 3.4 Hoàn tác

- **Hoàn quà** (operator): `POST /internal/v1/gift-sends/{id}/refund` ghi giao dịch `GIFT_REFUND` ngược dấu, `gift_sends.state = REFUNDED`. Idempotent nhờ `UNIQUE(business_type, business_id)`.
- **Hoàn gói** (saga `packbuy.v1`): `PACK_REFUND` ngược với `PACK_PURCHASE`; Cosmetics thu hồi item trước (xem file 05).

### 3.5 Bảng xếp hạng: read model trên Redis

```
gift_sends (Postgres, nguồn sự thật)
      │ relay: sau mỗi gift.sent, đánh dấu bảng "cũ"
      ▼
Redis sorted set mỗi cửa sổ × phía:  board:{day|week|month|all}:{creators|supporters}
      │  ZINCRBY khi có quà; dựng lại toàn bộ từ gift_sends khi cần
      ▼
GET /v1/leaderboards  →  top N + "hạng của tôi"
      │
      └─ gợi ý (không mang dữ liệu) trên rt:live:board → socket /live/board → trang đang mở refetch
```

- **Sorted set** (ZSET) của Redis giữ phần tử sắp theo điểm: lấy top 100 và "hạng của user X" đều là O(log N). Đúng cấu trúc cho bảng xếp hạng.
- **Postgres vẫn là sự thật.** Redis mất dữ liệu thì dựng lại từ `gift_sends`. Redis không có thì đọc thẳng Postgres (cache 30 s, không có "hạng của tôi"): một ví dụ của hạ cấp có kiểm soát.
- **Cửa sổ thời gian theo lịch Việt Nam** (ngày, tuần, tháng). Mỗi phút relay đóng các cửa sổ đã qua, ghi top 3 một lần (`leaderboard_winners`) và trả thưởng Coin bằng giao dịch kép `LEADERBOARD_REWARD`.
- **Đẩy cập nhật (GL-ADR-055):** thay vì mỗi trang poll 5–60 s, relay phát một *gợi ý không dữ liệu* lên `rt:live:board`; live lane gộp còn 1 gợi ý mỗi giây; trang đang mở tự gọi lại BFF. Quà hiện trên bảng sau khoảng 2 s.

**Vì sao gợi ý không mang dữ liệu?** Socket `/live/board` không cần vé, ai mở trang cũng nghe được. Nếu nó mang dữ liệu thì phải kiểm quyền trên socket. Gợi ý rỗng thì dữ liệu thật vẫn đi qua BFF có xác thực, và mỗi node xử lý tới 10.000 socket rẻ tiền.

## 4. Trade-off

| Quyết định | Được gì | Mất gì |
|---|---|---|
| Bút toán kép thay vì một cột `balance` | Không Coin tự sinh hay mất; đối soát bằng phép cộng; lịch sử đầy đủ | Mỗi giao dịch ghi ≥ 2 dòng; schema phức tạp hơn |
| Bất biến bằng trigger | Không ai (kể cả bug, kể cả người chạy SQL tay) sửa được lịch sử | Sửa sai cũng phải ghi giao dịch bù, không "UPDATE cho nhanh" được |
| Kiểm "tổng = 0" trong DB, không chỉ trong code | Bug ở code mới cũng không làm lệch sổ | Trigger chạy mỗi lần commit (chi phí nhỏ) |
| Một khoá user mỗi giao dịch | Không deadlock; song song tối đa giữa các user | Tài khoản nền tảng không khoá được, nên phải được phép âm |
| `balance_cache` + đối soát | Đọc số dư O(1) | Có thể lệch nếu có bug, nên phải đối soát |
| Kiểm Broadcast ngoài transaction | Khoá ví ngắn | Khe nhỏ: quà ở giây cuối của live vẫn được ghi |
| Bảng xếp hạng trên Redis | Top N và hạng O(log N), cập nhật gần real-time | Thêm một thành phần, phải dựng lại được |
| Gợi ý push không dữ liệu | Socket rẻ, không lộ dữ liệu | Mỗi gợi ý kéo theo một request HTTP |

## 5. Khi có sự cố

| Sự cố | Hệ thống làm gì |
|---|---|
| Hai request cùng key song song | Request sau chờ khoá ví, thấy giao dịch của request đầu, trả biên lai cũ |
| Code có bug ghi một bút toán lẻ | COMMIT thất bại (trigger), không có gì được ghi |
| Ai đó `UPDATE ledger_entries` | Trigger từ chối |
| `balance_cache` lệch tổng bút toán | Đối soát 5 phút ghi metric và log `MISMATCH`; dừng trả thưởng, điều tra; sửa bằng `ADJUSTMENT` |
| Redis (read model) chết | Đọc Postgres, cache 30 s, tắt "hạng của tôi" |
| Broadcast không trả lời khi tặng quà | Breaker mở sau 5 lỗi → 503 ngay ("thử lại"), không ghi gì |
| Relay không publish được `gift.sent` | Sự kiện ở lại outbox, retry, sau 10 lần thành dead letter; phát lại bằng API |

## 6. Giới hạn hiện tại

- Không có tiền thật trong ví. Không rút tiền, không trả cho creator (GL-ADR-042/043). Tỉ giá cố định 380 đ/Coin là chính sách giả lập (R-11).
- `GIFT_SINK` là điểm nóng duy nhất khi tải rất cao; chưa đo ở quy mô production (R-08).
- Bảng xếp hạng "mọi thời đại" dựng lại bằng một phép gộp toàn bảng; cần bảng rollup khi dữ liệu lớn.
