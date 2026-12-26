# 05 · Thanh toán và saga: thu tiền không bao giờ "mất trắng"

> **Trạng thái:** IMPLEMENTED (2026-12-02): GL-ADR-053, 054, 058, 059, 060.
> **Code:** `services/payment`, `libs/go/platform/saga`, `services/commerce/internal/application/flares/{topup,packs}.go`, `services/subscription/internal/application/payments`.
> **Tham khảo:** bài Viblo "Từ số 0 đến hệ thống thanh toán", đã mở rộng thêm saga.

## 1. Bài toán

GLITCH thu tiền thật ở hai nơi:

- **Nạp Coin** (Commerce): người dùng trả 10.000 đ – vài trăm nghìn đ để nhận Coin dùng tặng quà.
- **Gói hội viên** (Subscription): trả hoá đơn tháng (PLUS 99.000 đ, COMMUNITY_PRO 399.000 đ), trả tay hoặc tự gia hạn bằng thẻ đã lưu.

Mỗi giao dịch cần hai việc xảy ra ở **hai service khác nhau**:

1. **Thu tiền** (Payment Service, qua cổng thanh toán PayOS hoặc thẻ).
2. **Giao hàng** (Commerce cộng Coin; Subscription kích hoạt gói).

Không có transaction nào bao trùm cả hai: chúng nằm ở hai schema PostgreSQL khác nhau, và ở giữa còn cổng thanh toán bên ngoài (PSP) mà ta không kiểm soát.

### Những gì có thể hỏng

| Tình huống | Hậu quả nếu thiết kế ngây thơ |
|---|---|
| Người dùng bấm "Thanh toán" 2 lần (hoặc mạng chập, trình duyệt gửi lại) | Trừ tiền 2 lần |
| PSP không trả lời (timeout) khi tạo link | Không biết link có được tạo không; coi là lỗi thì có thể bỏ sót link mà người dùng vẫn trả được |
| PSP sập đúng lúc ta muốn huỷ đơn | Kẹt ở trạng thái "đang chờ" mãi mãi |
| Người dùng trả tiền đúng lúc đơn hết hạn | Tiền vào, đơn đã đóng, không ai cộng Coin, không ai hoàn tiền: **mất trắng** |
| Webhook "đã thanh toán" tới 3 lần | Cộng Coin 3 lần |
| Kẻ xấu gửi webhook giả "đã thanh toán" | Cộng Coin không mất tiền |
| Webhook đúng chữ ký nhưng số tiền khác | Bán gói 99.000 đ với giá 1.000 đ |
| Service chết sau khi thu tiền, trước khi giao hàng | Đã thu, chưa giao |
| Hoá đơn được trả 2 lần (tự gia hạn đua với trả tay) | Thu 2 lần một hoá đơn |
| Hoàn tiền thất bại | Người dùng bị nợ tiền mà không ai biết |

### Ràng buộc bất khả xâm phạm

1. **Không bao giờ thu tiền hai lần cho cùng một ý định mua.**
2. **Không bao giờ thu mà không giao hàng hoặc hoàn tiền.** Mọi đồng tiền thu vào phải kết thúc ở một trong hai: "đã giao" hoặc "đã hoàn".
3. **Không tin bất kỳ thông tin nào từ trình duyệt** về trạng thái thanh toán. Chỉ tin PSP (qua chữ ký hoặc qua API của PSP).
4. **Không lưu số thẻ hay CVC.**

## 2. Khái niệm

### 2.1 PSP, payment link, webhook

- **PSP (Payment Service Provider):** bên trung gian xử lý tiền thật. GLITCH dùng **PayOS** (chuyển khoản qua VietQR / app ngân hàng). Ở local là `services/payment/cmd/payos-mock`, một bản giả nói đúng API của PayOS.
- **Payment link:** ta gọi PayOS "tạo link thanh toán cho đơn #X, số tiền Y"; PayOS trả về một URL. Người dùng mở URL đó, quét QR, chuyển khoản. Ta *không* thấy quá trình chuyển khoản.
- **Webhook:** khi người dùng trả xong, PayOS chủ động gọi vào server của ta (`POST /v1/webhooks/payos`) để báo. Webhook có **chữ ký** HMAC để ta biết nó thật sự từ PayOS.
- **Redirect:** PayOS cũng chuyển trình duyệt người dùng về trang của ta kèm tham số `?status=PAID`. **Không bao giờ tin tham số này**: ai cũng gõ được URL. Trang trả về chỉ dùng nó để biết cần hỏi server.

### 2.2 HMAC và so sánh constant-time

- **HMAC-SHA256(key, message):** "chữ ký" chỉ ai có `key` (checksum key của merchant, chỉ PayOS và ta biết) mới tạo được. Ta tính lại chữ ký từ dữ liệu nhận được; trùng thì dữ liệu thật và không bị sửa.
- **Constant-time compare:** so sánh chuỗi chữ ký trong thời gian không phụ thuộc vị trí ký tự sai đầu tiên. So sánh thường (`==`) dừng ở ký tự sai đầu tiên, kẻ tấn công có thể đo thời gian để đoán dần chữ ký. Code dùng `hmac.Equal`.

### 2.3 Payment intent

**Intent** = "một lần thử thu một số tiền cho một đơn của service chủ (owner)". Đây là khái niệm của Stripe, GLITCH dùng lại:

- Owner (Commerce, Subscription) tạo intent với `owner_ref` = id đơn của mình.
- `UNIQUE (owner, owner_ref)` nghĩa là mỗi đơn chỉ có đúng một intent; gọi tạo lần hai thì nhận lại intent cũ (**idempotent create**).
- Tách **đơn** (của owner, chứa nghiệp vụ: gói Coin nào, hoá đơn nào) khỏi **giao dịch** (của Payment, chứa tiền: số tiền, PSP, trạng thái). Đây đúng là gợi ý của bài Viblo: "Order và Payment Transaction phải tách riêng".

### 2.4 Idempotency key

Client sinh một chuỗi ngẫu nhiên (UUID) và gửi trong header `Idempotency-Key`. Server lưu `(user, key)` với `UNIQUE`:

- lần đầu: tạo đơn mới;
- lần sau, cùng key và cùng nội dung: trả lại **đúng đơn cũ** (không tạo mới);
- cùng key nhưng nội dung khác (gói khác, thẻ khác): **409**, vì đó là lỗi của client.

Câu hỏi khó: **khi nào client đổi key?** Xem [§3.7](#37-phía-client-nút-khoá-và-vòng-đời-key).

### 2.5 Saga orchestration và choreography

Khi một nghiệp vụ trải qua nhiều service, có hai kiểu điều phối:

- **Choreography (vũ đạo):** mỗi service nghe sự kiện và tự quyết bước tiếp. Không ai nắm toàn cảnh. Dễ bắt đầu, nhưng khó trả lời "đơn #X đang ở đâu?" và khó bù trừ.
- **Orchestration (nhạc trưởng):** một bộ điều phối (orchestrator) giữ trạng thái của quy trình, gọi từng bước, và khi có bước thất bại thì gọi các bước bù trừ theo thứ tự ngược. GLITCH chọn cách này.

### 2.6 Bù trừ khác rollback

Rollback DB xoá như chưa từng xảy ra. Bù trừ thì **thêm** một hành động ngược lại: đã thu tiền thì *hoàn tiền* (một giao dịch mới), đã trừ Coin thì *cộng lại bằng bút toán mới*. Lịch sử vẫn còn nguyên, kiểm toán được.

## 3. Thiết kế

### 3.1 Các thành phần

```
                      ┌──────────────────────── Payment Service (:8096, schema payment) ───────────────────────┐
 Commerce ──HTTP──►   │ API nội bộ:  tạo/đọc/huỷ intent, hoàn tiền, kho thẻ, dead letter                       │
 Subscription ──────► │ API public:  POST /v1/webhooks/payos  (chỉ route này qua Traefik)                      │
                      │                                                                                        │
                      │ cmd/outbox-relay (worker):                                                             │
                      │   • giao sự kiện: callback HTTP tới owner + SNS (Notification)   mỗi 250 ms            │
                      │   • inbox webhook: áp dụng webhook đã lưu                       mỗi 1 s                │
                      │   • hoàn tiền: gọi PSP, retry có backoff                         mỗi 5 s                │
                      │   • reconciler: hỏi PSP về intent chưa rõ                         mỗi 10 s              │
                      │   • gauge cho cảnh báo                                             mỗi 30 s             │
                      └────────────────────────────────────────────────────────────────────────────────────────┘
                                         │  ▲ webhook ký HMAC
                                         ▼  │
                                      PayOS (PSP)
```

Bảng dữ liệu của `payment`:

| Bảng | Vai trò |
|---|---|
| `payment_intents` | Giao dịch: owner, owner_ref, số tiền, phương thức, **trạng thái**, `link_state`, lịch đối soát, cờ `late_success` |
| `intent_transitions` | Lịch sử chỉ-thêm (append-only): mọi lần đổi trạng thái kèm *nguồn* (api, owner, webhook, reconcile, refund, operator). Dùng khi tranh chấp. |
| `refunds` | Mỗi lần hoàn tiền là một bản ghi có trạng thái riêng |
| `provider_events` | Inbox webhook: mỗi webhook đúng chữ ký lưu một lần |
| `provider_calls` | Log mọi lời gọi PSP (op, mã HTTP, độ trễ, kết quả), đã làm sạch: không số thẻ, không chữ ký, không key |
| `payment_methods` | Kho thẻ đã lưu (chỉ brand, 4 số cuối, hạn, tên, fingerprint) |
| `outbox_events` | Sự kiện chờ gửi, mỗi dòng có `channel` = `callback` hoặc `bus` |

### 3.2 Máy trạng thái của intent

```
                 ┌──────────── SUCCEEDED ───────► REFUNDED
                 │                ▲  ▲
   PENDING ──────┼──► FAILED      │  │ (chỉ khi PSP xác nhận đã thu: "late success")
                 ├──► CANCELLED ──┘  │
                 └──► EXPIRED ───────┘
```

- Bảng chuyển nằm cố định trong domain (`payment.CanMove`), CHECK trong DB, và mọi cập nhật là **guarded update** `WHERE id = $1 AND state = $from`.
- **"Provider truth wins":** CANCELLED/EXPIRED vẫn có thể sang SUCCEEDED. Lý do: ta có thể đóng intent ở phía mình (vì hết hạn, vì PSP không trả lời), trong khi ngoài đời người dùng *đã* chuyển khoản. Sự thật ở phía PSP thắng. Khi đó intent được gắn cờ `late = true`.
- **Không có SUCCEEDED → PENDING**, đúng như bài Viblo nhấn mạnh.
- FAILED không thể sang SUCCEEDED: FAILED chỉ xảy ra khi chắc chắn không có link nào để trả (thẻ bị từ chối, PSP từ chối tạo link, link chưa từng được tạo).

> **Tại sao không thêm trạng thái REFUND_PENDING cho intent?** Hoàn tiền có vòng đời riêng (thử lại, thất bại, operator thử lại), nên nó là một bảng riêng (`refunds`) với máy trạng thái riêng `PENDING → SUCCEEDED | FAILED`. Intent chỉ sang REFUNDED khi refund SUCCEEDED, trong cùng một transaction. Tách như vậy giữ máy trạng thái của intent nhỏ, dễ chứng minh đúng.

### 3.3 Luồng chính: nạp Coin bằng PayOS

```
Trình duyệt      BFF          Commerce                   Payment                      PayOS
    │ bấm Nạp     │              │                          │                            │
    │──POST /topups (Idempotency-Key: K)──►│               │                            │
    │             │──────────────►│ 1. tạo đơn PENDING      │                            │
    │             │              │    UNIQUE(user, K)        │                            │
    │             │              │──2. tạo intent (owner_ref = đơn)──►│                   │
    │             │              │                          │ 3. INSERT intent PENDING    │
    │             │              │                          │──4. tạo link (orderCode)───►│
    │             │              │                          │◄────────── checkoutUrl ─────│
    │             │              │◄──── intent PENDING + URL ─│                           │
    │             │              │ 5. Start saga topup.v1:  │                            │
    │             │              │    attach_intent → await_payment (Wait 20 phút)       │
    │◄──────────── đơn PENDING + checkout_url ─────────────│                            │
    │ mở URL, quét QR, chuyển khoản ─────────────────────────────────────────────────────►│
    │                                                       │◄──── webhook "PAID" (ký) ──│
    │                                                       │ 6. kiểm chữ ký → lưu inbox  │
    │                                                       │    → trả 200 ngay           │
    │                                                       │ 7. worker: khoá intent,     │
    │                                                       │    kiểm số tiền, PENDING →  │
    │                                                       │    SUCCEEDED + outbox       │
    │              │◄──── 8. callback CloudEvent payment.succeeded ──│                    │
    │              │ 9. Signal saga → await_payment Done → credit_coins: bút toán TOP_UP │
    │◄── trang trả về hỏi /confirm (Commerce hỏi Payment, Payment hỏi PayOS) ──          │
```

Điểm quan trọng:

- **Bước 4 nằm ngoài mọi transaction.** Không bao giờ giữ transaction DB trong lúc gọi mạng: PSP chậm 5 s thì DB bị khoá 5 s.
- **`orderCode` là hàm tất định của intent id.** Gọi lại "tạo link" với cùng intent luôn gửi cùng `orderCode`, nên PayOS từ chối tạo trùng (mã 231). Đây là cách biến một API "tạo" của bên ngoài thành idempotent.
- **Bước 6–7 tách đôi** theo bài Viblo: xác minh, lưu, trả 200 ngay; xử lý nặng làm sau. PSP chờ lâu sẽ timeout và gửi lại, nên trả lời nhanh giảm webhook trùng.
- **Hai đường cùng dẫn tới SUCCEEDED:** webhook (đẩy) và hỏi lại PSP (kéo: `/confirm`, saga, reconciler). Đường nào tới trước cũng được; guarded update đảm bảo chỉ một lần chuyển.

### 3.4 Thẻ (giả lập)

Thẻ được kiểm tra tại chỗ (Luhn, hạn, CVC, tên) và "trừ" ngay trên mạng thẻ giả lập theo bảng thẻ test: …0002 bị từ chối, …9995 không đủ tiền, còn lại thành công. Intent tạo ra đã ở trạng thái cuối (SUCCEEDED hoặc FAILED), nên saga chạy hết ngay trong request: người dùng thấy Coin ngay khi bấm.

Kho thẻ (`payment_methods`) chỉ lưu brand, 4 số cuối, hạn, tên in hoa và **fingerprint** = HMAC(key bí mật, số thẻ). Fingerprint cho phép nhận ra "cùng một thẻ" (để không lưu trùng) mà không lưu được số thẻ. Thêm lại cùng một thẻ thì trả về thẻ cũ: thao tác "thêm thẻ" vì thế cũng idempotent.

### 3.5 Saga engine (`libs/go/platform/saga`)

**Mô hình:** một saga là danh sách bước; mỗi bước có `Do` và có thể có `Compensate`. `Do` trả về một trong bốn kết quả:

| Kết quả | Ý nghĩa | Engine làm gì |
|---|---|---|
| `Done()` | Xong bước | Sang bước kế |
| `Wait(deadline)` | Chờ sự kiện bên ngoài | Lưu, nhả lease; `Signal` từ callback đánh thức; hết hạn thì chạy lại `Do` một lần, vẫn Wait thì coi như thất bại |
| `Retry(err)` | Lỗi tạm thời | Chờ backoff có jitter (1 s, 2 s, 4 s … tối đa 5 phút ±20 %), thử lại; quá `MaxAttempts` thì thất bại |
| `Fail(err)` | Lỗi vĩnh viễn | Bắt đầu bù trừ |

**Bền vững (durable):** trạng thái nằm trong bảng `saga_instances` / `saga_steps` của service chủ. Process chết giữa chừng thì `Tick` (mỗi 2 s) của process khác nhận tiếp.

**Lease thay cho transaction dài:**
- Một instance được *claim* bằng `UPDATE … WHERE id IN (SELECT … FOR UPDATE SKIP LOCKED)`, kèm `lease_owner` và `lease_until` (30 s).
- Bước chạy *ngoài* transaction. Kết quả chỉ được ghi nếu lease vẫn của mình.
- Hệ quả: **mỗi bước có thể chạy hơn một lần** (at-least-once), nên mọi bước phải idempotent. Ví dụ: cộng Coin dùng key `topup:<đơn>`, `UNIQUE(business_type, business_id)` trong sổ cái.

**Hai cải tiến từ GL-ADR-058:**
1. **Bước thất bại được bù trừ trước tiên.** Phiên bản đầu chỉ bù trừ các bước *đã xong*. Nhưng bước `await_payment` có thể thất bại vì deadline *trong khi* tiền đã về ngay lúc đó. Bước đó cần bù trừ của chính nó (hoàn tiền). Từ nay, mọi `Compensate` phải chịu được cả trường hợp `Do` của nó chưa có tác dụng gì.
2. **`RetryForever`** cho các bước *không được phép* bù trừ: cộng Coin (khách đã trả tiền), áp hoá đơn, đóng đơn. Hết `MaxAttempts` thì không bù trừ mà báo `STUCK` (cảnh báo page) và thử tiếp mỗi tối đa 5 phút.

### 3.6 Các saga

**`topup.v1` (Commerce, nạp Coin):**

| Bước | Do | Compensate |
|---|---|---|
| `attach_intent` | Gắn intent vào đơn | Đưa intent về trạng thái cuối (`unwind`), rồi đóng đơn: hoàn rồi thì REFUNDED, huỷ thì CANCELLED, hết hạn thì EXPIRED, còn lại FAILED |
| `await_payment` | Hỏi lại Payment; SUCCEEDED → Done; PENDING → Wait 20 phút; khác → Fail | `unwind`: intent PENDING thì huỷ (Payment hỏi PSP trước; đã PAID thì trả về SUCCEEDED); SUCCEEDED thì hoàn tiền (key `topup:<đơn>`) |
| `credit_coins` (RetryForever) | Ghi bút toán TOP_UP (idempotent theo đơn) | Không có: không bao giờ "hoàn tác" việc giao hàng cho người đã trả tiền |

**`packbuy.v1` (Commerce, mua gói cosmetic bằng Coin):** trừ Coin → Cosmetics cấp item → hoàn tất.
- Cấp item lỗi quá số lần thì bù trừ *chính bước cấp* trước: **thu hồi** item (vì có thể đã cấp mà mất câu trả lời), rồi mới hoàn Coin.
- Bước "hoàn tất" là RetryForever: không bao giờ hoàn Coin cho người đã nhận item.

**`invoicepay.v1` (Subscription, trả hoá đơn):** `create_intent` → `await_payment` → `apply_invoice`.
- `apply_invoice` chạy trong **một transaction**: khoá subscription, khoá invoice, nếu invoice vẫn mở thì ghi sự kiện thanh toán một lần, áp chu kỳ mới, đánh dấu attempt SUCCEEDED.
- Invoice đã được trả bởi attempt khác thì bước này Fail, và bù trừ hoàn tiền với lý do `DUPLICATE_PAYMENT`. Nhờ vậy **một hoá đơn chỉ được trả một lần**, kể cả khi tự gia hạn đua với trả tay.

**`payrefund.v1` (Commerce và Subscription, hoàn tiền về muộn):** chạy khi tiền về *sau* khi saga chính đã kết thúc mà đơn chưa được giao.
- `request_refund` (key `late:<intent>`, RetryForever) → `close_order` (đánh dấu REFUNDED, RetryForever).
- ID của saga tính tất định từ intent id, nên tiền về muộn được báo 10 lần cũng chỉ có một saga hoàn tiền.

> **Quy tắc vàng: đơn đã đóng không bao giờ mở lại; tiền về muộn thì hoàn.**
> Phương án "mở lại đơn và giao hàng" thân thiện hơn với nạp Coin, nhưng với hoá đơn có thể dẫn tới trả hai lần, và làm máy trạng thái của đơn khó lý giải (một đơn EXPIRED bỗng PAID). Chọn một quy tắc duy nhất, dễ kiểm chứng, cho mọi owner.

### 3.7 Phía client: nút khoá và vòng đời key

Server chống trả hai lần, nhưng client vẫn phải làm đúng phần mình:

1. **Khoá click đồng bộ** (`createClickLock`): React chỉ disable nút *sau* lần render kế tiếp, nên hai click trong cùng một "tick" vẫn lọt. Một biến khoá thường (không phải state) chặn ngay click thứ hai.
2. **Nút `loading`:** disabled, `aria-busy`, hiện spinner; dialog không đóng được khi đang chờ.
3. **Key theo "ý định mua", lưu trong `sessionStorage`:**
   - cùng ý định (cùng gói, cùng phương thức, cùng thẻ) thì cùng key, **kể cả khi người dùng đóng dialog rồi mở lại**;
   - lỗi không rõ kết quả (mất mạng, timeout, 5xx, 429) thì **giữ key**: lần thử lại sẽ nhận lại kết quả của lần đầu thay vì trả lần hai;
   - kết quả cuối (thành công, thẻ bị từ chối, 4xx nghiệp vụ) thì **bỏ key**: lần sau là một giao dịch mới, ví dụ thử thẻ khác.
4. **PSP chậm:** server trả 202 / PENDING không có link; client poll trong khoảng 20 s rồi nói rõ "đang kiểm tra, bạn sẽ không bị trừ tiền hai lần".
5. **BFF chờ 15 s** cho các route tiền, lâu hơn cả chuỗi bên dưới (service → Payment 8 s → PSP 5 s). Nếu BFF bỏ cuộc trước, người dùng thấy "lỗi" cho một giao dịch thật ra đã thành công.

## 4. Khi PSP không phản hồi

Đây là phần mà bài Viblo chỉ nhắc qua ("timeout 5–10 s, cron đối soát"). GLITCH xử lý từng trường hợp:

### 4.1 Tạo link mà không có câu trả lời

```
Payment ──tạo link──► PayOS        (timeout 5 s, hoặc lỗi mạng, hoặc 5xx)
```

Ta **không biết** link có được tạo hay không. Hai lựa chọn sai:

- Coi là thất bại: nếu link thật sự đã được tạo và người dùng bằng cách nào đó trả được, ta không biết tới khoản tiền đó.
- Thử lại ngay: có thể tạo trùng (PayOS chặn được nhờ `orderCode`, nhưng ta vẫn không có URL).

**Thiết kế:**
- Intent giữ PENDING với `link_state = UNKNOWN`; Payment trả 202 cho owner; owner trả về đơn PENDING không có link; client hiện "đang xử lý".
- Sau 30 giây, **reconciler** hỏi PayOS theo `orderCode`:
  - *không tìm thấy* → link chưa từng tồn tại → FAILED `LINK_NOT_CREATED` (chắc chắn không có tiền);
  - *có link, đang PENDING* → người dùng chưa từng nhận URL → **huỷ link ở PayOS**, intent CANCELLED `LINK_UNKNOWN`;
  - *có link, PAID* (gần như không thể, nhưng vẫn xử lý) → SUCCEEDED.
- Owner nhận sự kiện, saga đóng đơn.

Chỉ hai trường hợp được coi là **thất bại chắc chắn** ngay lập tức: breaker đang mở (không có lời gọi nào được gửi), hoặc PayOS trả lời từ chối rõ ràng.

### 4.2 PSP sập khi owner muốn huỷ

Saga tới deadline và muốn huỷ intent, nhưng PayOS không trả lời.

**Thiết kế:** `Cancel` **luôn thành công ở local**.
- Hỏi PSP trước: nếu đã PAID thì trả về SUCCEEDED (owner hoàn tiền).
- Không hỏi được thì vẫn chuyển CANCELLED, nhưng giữ `next_reconcile_at`: intent "đã đóng ở phía ta, chưa được PSP xác nhận".
- Reconciler tiếp tục hỏi với backoff (30 s, 1, 2, 4 … tối đa 10 phút) tới 7 ngày. Nếu PSP rốt cuộc báo PAID → CANCELLED → SUCCEEDED (`late`) → owner hoàn tiền.

**Tại sao không để saga chờ PSP sống lại?** Vì như vậy đơn của người dùng treo vô thời hạn, saga bù trừ thất bại 20 lần rồi thành FAILED (cần người xử lý). Huỷ local + lưới an toàn "tiền về muộn thì hoàn" cho kết quả đúng mà không cần người.

### 4.3 Intent PENDING quá hạn khi PSP sập

Link sống 15 phút. Quá hạn + 30 phút mà PSP vẫn không trả lời thì intent sang EXPIRED `PSP_UNREACHABLE` và **vẫn được hỏi lại**. Gauge `payment_reconcile_unresolved` đếm các intent này; cảnh báo `PaymentReconcileUnresolved` (ticket).

### 4.4 Ngân sách timeout lồng nhau

| Chặng | Timeout | Vì sao |
|---|---|---|
| Payment → PayOS | 5 s, GET retry 2 lần (150 ms, 300 ms ±20 %), breaker | Bài Viblo đề xuất 5–10 s; 5 s để còn chỗ cho các lớp ngoài |
| Commerce/Subscription → Payment | 8 s + breaker | > 5 s của PSP + thời gian DB |
| BFF → service | 15 s cho route tiền (8 s cho route khác) | > 8 s, để không báo lỗi cho giao dịch đã thành công |
| Client | poll ~20 s khi PENDING | Không treo UI |

**Tại sao chỉ retry GET?** GET (đọc trạng thái) an toàn để lặp. POST tạo link *không* tự retry: timeout ở đây được xử lý bằng đối soát (§4.1). Retry mù quáng một thao tác có tác dụng phụ là nguồn gốc của "trừ tiền hai lần".

## 5. Webhook

```
PayOS ──POST /payment/v1/webhooks/payos──► Traefik ──(chỉ path này, rate limit theo IP)──► Payment
                                                                                            │
          body > 64 KiB  ───────────────────────────────────────────────────────────► 413  │
          chữ ký sai / thiếu / body hỏng ───────► 401 + metric + log (không ghi body)       │
          chữ ký đúng ──► INSERT provider_events ON CONFLICT DO NOTHING ──► 200 ngay        │
                                                                                            ▼
                                   worker (mỗi 1 s): claim SKIP LOCKED → tìm intent theo orderCode
                                       ├─ không có intent         → UNKNOWN_ORDER
                                       ├─ "chưa trả"              → NOT_PAID
                                       ├─ số tiền khác intent     → AMOUNT_MISMATCH (cảnh báo page, KHÔNG áp dụng)
                                       ├─ đã SUCCEEDED / REFUNDED  → DUPLICATE
                                       └─ còn lại                 → guarded move → SUCCEEDED → outbox → owner
```

- **Dedup hai tầng:** inbox `UNIQUE(provider, provider_event_id)` (id = mã tham chiếu ngân hàng), rồi guarded update của intent.
- **Lưu không được** (DB lỗi) thì trả 503: PayOS sẽ gửi lại. Không bao giờ trả 200 cho thứ chưa được lưu.
- **Route public duy nhất:** mọi `/payment/*` khác bị Traefik chặn 403 ở edge, nên không ai từ ngoài chạm được API nội bộ.
- **Cảnh báo:** ≥ 5 webhook sai chữ ký trong 5 phút → `PaymentWebhookSignatureFailures` (page) → Slack. Hai nguyên nhân thường gặp: key bị đổi sai sau khi xoay vòng, hoặc có người đang giả webhook.

## 6. Hoàn tiền

- **Ai yêu cầu:** saga (bù trừ), saga tiền về muộn, hoặc operator qua API nội bộ. Owner chốt: người dùng *không* tự yêu cầu hoàn.
- **Idempotent hai lớp:**
  - `UNIQUE(intent_id, idempotency_key)`: cùng key thì trả về cùng refund;
  - `UNIQUE (intent_id) WHERE state IN ('PENDING','SUCCEEDED')`: mỗi intent chỉ có **một refund đang sống**, gọi với key khác cũng nhận lại refund đó. Chỉ hoàn toàn bộ, nên không bao giờ hoàn vượt số đã thu.
- **Thử ngay rồi thử lại:** yêu cầu hoàn gọi PSP ngay (thẻ giả lập hoàn tức thì). Lỗi thì worker thử lại (5 s, 10 s … tối đa 5 phút). Sau 12 lần thì FAILED, phát `payment.refund_failed`, cảnh báo page, và operator chạy `POST /internal/v1/refunds/{id}/retry`.
- **Giới hạn thật:** PayOS không có API hoàn tiền công khai. Ở local, refund PayOS đi qua mock. Với tiền thật, refund FAILED/OPERATOR là chuyển khoản tay và ghi lại qua API (R-17, DRIFT-26).

## 7. Payment báo cho Notification

Mỗi lần chuyển trạng thái, outbox ghi **hai dòng**:
- `channel = callback`: CloudEvent HTTP tới owner (khoá nội bộ của owner);
- `channel = bus`: SNS `glitch-local-domain-events`. Queue của Notification lọc `payment.succeeded|failed|refunded|refund_failed`.

**Tại sao hai dòng thay vì một dòng có hai cờ?** Hai kênh lỗi độc lập: SNS sập không được làm callback cho owner chậm lại, và ngược lại. Mỗi dòng có lịch retry và dead letter riêng.

Notification tạo thông báo `PAYMENT` cho `payer_id`. Đây là thông báo *giao dịch*: không cài đặt nào tắt được. Hai trường hợp được bỏ qua: tiền về muộn (người dùng sẽ nhận thông báo "đã hoàn"), và thẻ bị từ chối (đã báo ngay trên màn hình).

## 8. Trade-off tổng hợp

| Quyết định | Được gì | Mất gì | Vì sao chấp nhận |
|---|---|---|---|
| Tách Payment Service khỏi Commerce/Subscription | Một nơi duy nhất lo idempotency, PSP, hoàn tiền, đối soát; hai owner dùng chung | Thêm một chặng mạng (độ trễ, một điểm lỗi) | Trước đó hai owner cùng tự gọi PayOS: lỗi phải sửa hai lần (R-10). Chặng thêm có breaker và timeout |
| Saga orchestration thay cho choreography | Thấy rõ đơn đang ở bước nào; bù trừ theo thứ tự chắc chắn | Viết saga dài hơn; orchestrator là code phải test | Tiền cần truy vết được; sự cố tiền phải trả lời được "đơn #X đang ở đâu" |
| Tự viết saga engine (~350 dòng) thay vì Temporal/Step Functions | Không thêm hạ tầng; state nằm trong DB của service | Thiếu UI, versioning workflow, replay | Local-first; Temporal là thêm một cluster; Step Functions cần AWS thật (GL-ADR-006) |
| At-least-once + idempotent thay vì "exactly-once" | Đúng và đơn giản | Mọi bước, mọi consumer phải idempotent | Exactly-once qua mạng là ảo tưởng; at-least-once + dedup là cách mọi hệ thanh toán làm |
| Timeout khi tạo link ≠ thất bại | Không bao giờ "bỏ quên" một link | Thêm trạng thái `UNKNOWN` và reconciler | Bỏ quên một link là bỏ quên tiền |
| Huỷ luôn thành công ở local | Đơn không bao giờ treo vì PSP | Phải có lưới an toàn "tiền về muộn" | Kết hợp hai cơ chế cho kết quả đúng mà không cần người can thiệp |
| Đơn đóng không mở lại, tiền muộn thì hoàn | Một quy tắc cho mọi owner, không trả hai lần | Người nạp Coin phải nạp lại (thay vì tự nhận Coin) | An toàn quan trọng hơn tiện; các trường hợp này hiếm (deadline 20 phút > link 15 phút) |
| Webhook: lưu rồi xử lý sau | Trả 200 nhanh, ít webhook trùng; xử lý lại được khi lỗi | Trễ ~1 s | Đúng khuyến nghị của bài viết và của mọi PSP |
| Hoàn tiền là bản ghi riêng | Retry, audit, operator retry, cảnh báo | Thêm bảng, thêm worker | Hoàn tiền thất bại là người dùng đang bị nợ: phải nhìn thấy được |
| Kho thẻ ở Payment | Dữ liệu thẻ ở một chỗ (phạm vi PCI nhỏ) | Subscription phải gọi Payment để liệt kê thẻ | Với PSP thật, tokenize thẻ ở client là bước tiếp theo |
| Client giữ key trong sessionStorage | Đóng dialog vẫn không trả hai lần | Key sống theo tab | `localStorage` thì sống quá lâu; bộ nhớ component thì mất khi đóng dialog |

## 9. Phương án đã cân nhắc và loại

- **2PC (two-phase commit) giữa Payment và Commerce:** cần một coordinator, khoá dữ liệu ở cả hai DB trong lúc chờ, và PSP không tham gia được 2PC. Loại.
- **Choreography thuần sự kiện:** không có nơi nào biết đơn đang ở đâu; bù trừ phải tự suy ra từ chuỗi sự kiện. Loại.
- **Temporal:** công cụ tuyệt vời, nhưng thêm một cluster (server, DB, worker) cho một dự án local-first. Có thể cân nhắc lại khi có nhiều saga dài và cần UI vận hành.
- **Redis cho idempotency key (bài Viblo gợi ý "DB hoặc Redis"):** Redis có thể mất dữ liệu khi restart, và không nằm cùng transaction với đơn. Dùng `UNIQUE` trong PostgreSQL thì key và đơn được ghi nguyên tử.
- **Chỉ dựa vào webhook:** webhook có thể không tới (PSP lỗi, mạng). Luôn có đường kéo (reconciler, `/confirm`) làm dự phòng.

## 10. Kiểm chứng

- **Unit:** máy trạng thái, bảng thẻ test, saga engine (bước lỗi được bù trừ, RetryForever không bù trừ).
- **Integration (Postgres thật qua testcontainers):**
  - Payment: timeout PSP khi tạo, huỷ khi PSP sập rồi tiền về muộn, PSP sập quá hạn, hoàn tiền (idempotent, bỏ cuộc, operator retry), inbox webhook (trùng, sai số tiền, đơn lạ), kênh bus, kho thẻ.
  - Commerce: lỗi deadline (test hồi quy), tiền muộn, đơn mồ côi, grant mất câu trả lời.
  - Subscription: trả trùng hoá đơn, tiền muộn, trả đúng deadline, AutoCharge đồng thời, attempt mồ côi.
- **E2E trên stack thật** (`tools/e2e/scenarios/e2e_payment_resilience.py`):
  - webhook giả → 401 → cảnh báo → Slack: đã chạy, 6/6;
  - các kịch bản cần đăng nhập (đồng thời, PSP treo, PSP sập, webhook trùng, sai số tiền, thẻ bị từ chối): cần `WS_PASSWORD`.

## 11. Vận hành

Runbook từng cảnh báo: [slo.md §6b](../architecture/slo.md#payment). Ba bảng trả lời mọi câu hỏi "chuyện gì đã xảy ra với khoản tiền này":
- `intent_transitions`: ai đổi trạng thái, khi nào, vì sao;
- `provider_calls`: ta đã hỏi PSP gì và PSP trả lời gì;
- `provider_events`: PSP đã báo gì.
