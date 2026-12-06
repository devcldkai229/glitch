# 01 · Xác thực và phân quyền: ai đang gọi, và được làm gì

> **Trạng thái:** IMPLEMENTED: GL-ADR-002, 010, 019, 021, 025, 026, 027.
> **Code:** `services/gateway-auth`, `services/identity` (auth, by-oidc), `services/community/internal/domain/role/effective.go`, `apps/web/src/lib/auth.ts`, `deploy/gateway/dynamic/*.yml`.
> **Quy tắc chi tiết:** `.claude/rules/security-auth.md`.

## 1. Bài toán

Mỗi request phải trả lời được hai câu hỏi khác nhau:

1. **Xác thực (authentication):** *ai* đang gọi? Có thật là người dùng X không, hay ai đó giả mạo?
2. **Phân quyền (authorization):** X *được làm gì*? Được đọc kênh này không? Được xoá tin của người khác không?

Nhập nhằng hai câu này là nguồn lỗi bảo mật phổ biến nhất: "đã đăng nhập" không có nghĩa là "được làm mọi thứ".

Ràng buộc của GLITCH:
- 13 service đều cần biết người gọi là ai, nhưng không service nào được tin một "user id" do client gửi lên.
- Quyền trong community rất mềm dẻo, kiểu Discord: vai trò, quyền theo kênh, kênh riêng tư, mute, ban có thời hạn.
- Quyền phải nhất quán: Messaging, Realtime, Search, Publishing phải ra cùng một kết luận cho cùng một câu hỏi.
- Thu hồi quyền phải có hiệu lực nhanh.
- Kênh riêng tư thì người ngoài thậm chí không biết là nó tồn tại.

## 2. Khái niệm

### 2.1 Nhà cấp token, access token, JWT

- **Identity là nhà cấp token (GL-ADR-065):** Identity tự lo đăng ký, xác minh email, đăng nhập (mật khẩu băm argon2id), quên mật khẩu và đăng nhập Google (code + PKCE). Cognito đã bỏ từ 2026-12-05.
- **Access token:** chuỗi Identity cấp sau khi đăng nhập (sống 15 phút), dạng **JWT**: ba phần base64 (header, claims, chữ ký). Claims gồm `sub` (id tài khoản), `iss` (ai phát hành), `token_use`, `client_id`, `exp` (hết hạn).
- **Chữ ký RS256:** Identity ký token bằng khoá *riêng* (nằm ngoài repo); service kiểm bằng khoá *công khai* tải từ **JWKS** (`/.well-known/jwks.json`) của Identity. Không cần hỏi Identity mỗi request.
- **Refresh token:** chuỗi ngẫu nhiên `glr_…`, chỉ lưu SHA-256, xoay vòng mỗi lần dùng; dùng lại token cũ thì thu hồi cả họ (phát hiện bị đánh cắp).
- **Access token khác ID token:** ID token để *client* biết thông tin người dùng; access token để *gọi API*. Dùng nhầm ID token làm khoá API là lỗi bảo mật kinh điển. GLITCH chỉ nhận `token_use = access`.
- **Refresh token:** dùng để xin access token mới khi token cũ hết hạn. Rất nhạy cảm: GLITCH **không bao giờ để nó tới JavaScript của trình duyệt**; nó nằm trong cookie HttpOnly của NextAuth.

### 2.2 ForwardAuth

Traefik (cổng vào) có tính năng **ForwardAuth**: trước khi chuyển request tới service, nó gửi header của request sang một service xác thực (`gateway-auth`). Trả 2xx thì cho qua (kèm header do `gateway-auth` thêm vào); trả 401 thì chặn ngay ở cổng.

### 2.3 RBAC, overwrite, bitset

- **RBAC (role-based access control):** quyền gán cho *vai trò* (Admin, Mod, @everyone), người dùng nhận quyền qua vai trò.
- **Overwrite theo kênh:** trên từng kênh, có thể cho phép hoặc cấm thêm quyền cho một vai trò, hoặc cho riêng một thành viên.
- **Bitset:** mỗi quyền là một bit (`VIEW_CHANNEL`, `SEND_MESSAGES`, `MANAGE_MESSAGES`, …, `START_LIVE` bit 23, `PUBLISH_GLINTS` bit 32). GLITCH dùng **128 bit** (`bit(128)` trong PostgreSQL, `[2]uint64` trong Go). "Gộp quyền" là phép OR, "trừ quyền bị cấm" là AND NOT: nhanh, gọn, và dễ thêm quyền mới mà không đổi schema.

### 2.4 Concealment (che giấu)

Không có quyền xem thì trả **404**, không trả 403. 403 nghĩa là "có, nhưng bạn không được xem", tức là đã lộ sự tồn tại của kênh riêng tư.

### 2.5 BOLA / IDOR

Lỗ hổng "Broken Object Level Authorization": API nhận `/v1/invoices/{id}` mà không kiểm hoá đơn đó có phải của người gọi không, vậy là ai cũng đọc được hoá đơn người khác bằng cách đổi id. Quy tắc của GLITCH: **id trong path/body chỉ là mục tiêu; actor luôn lấy từ token đã xác minh, và use case phải kiểm actor được tác động lên mục tiêu.**

## 3. Thiết kế

### 3.1 Tầng xác thực

```
Trình duyệt ── cookie NextAuth (HttpOnly) ──► Next.js BFF
                                                │ đọc session phía server → access token
                                                │ gắn "Authorization: Bearer <access>"
                                                ▼
                                      Traefik ──ForwardAuth──► gateway-auth
                                         │                       kiểm: RS256, iss đúng (cấu hình, KHÔNG lấy
                                         │                       từ token), client_id, token_use=access, exp
                                         │◄── 2xx + X-Glitch-Subject/Issuer/Token-Use ──┘
                                         ▼
                                      Service ── TỰ KIỂM LẠI token (JWKS cache)
                                                 và từ chối nếu header của gateway không khớp claims
                                                 │
                                                 └─► Identity: (issuer, subject) → user_profiles.id
                                                     (gRPC by-oidc, có cache; trạng thái ACTIVE?)
```

**Tại sao service kiểm lại token khi gateway đã kiểm?** *Defense in depth* (phòng thủ nhiều lớp). Một cấu hình Traefik sai (route quên ForwardAuth, hoặc ai đó gọi thẳng cổng của service trong mạng nội bộ) không được phép biến header `X-Glitch-Subject` thành một "tấm vé thông hành". Header chỉ là gợi ý; token mới là bằng chứng.

**Đăng nhập (GL-ADR-025):** form đăng nhập của GLITCH → NextAuth Credentials → Identity `POST /auth/login` (argon2id, khoá tạm sau nhiều lần sai). Refresh token nằm trong cookie HttpOnly của NextAuth; session phía client chỉ thấy access token và cờ onboarding.

**JWKS không truy cập được:** trả **503** (fail closed), không phải 401 (401 nghĩa là "token sai"). Không có đường "bỏ qua xác minh".

**Gọi giữa các service:** dùng `X-Glitch-Internal-Key` riêng cho *từng nhóm người gọi*, so sánh constant-time. Key rỗng thì từ chối tất cả. Route `/internal/*` bị Traefik chặn ở edge.

### 3.2 Tầng phân quyền: Community là authority duy nhất

Community sở hữu community, kênh, vai trò, thành viên, ban, mute (GL-ADR-002/010). Service khác **hỏi**, không tự tính:

- `Check(user, channel, needs[])`: dùng khi gửi tin, sửa, xoá;
- `CheckBatch`: hỏi nhiều kênh một lần (vd lọc danh sách);
- `ReadableChannels`: danh sách kênh đọc được (Search dùng để lọc kết quả).

Đường nóng (mỗi tin nhắn, mỗi lần subscribe kênh realtime) đi qua **gRPC** (GL-ADR-027): HTTP/2, kết nối giữ sẵn, protobuf. Tiết kiệm đáng kể so với REST JSON tạo kết nối mới. REST `/internal/*` vẫn còn làm đường dự phòng.

### 3.3 Thuật toán tính quyền (`EvaluateEffective`)

```
1. Không phải thành viên ACTIVE, đang bị ban, hoặc community không ACTIVE  →  TỪ CHỐI
2. Là chủ community                                   →  mọi bit
   Ngược lại: allow = OR(allow của các vai trò), deny = OR(deny của các vai trò)
              bits  = allow AND NOT deny
              có ADMINISTRATOR                        →  mọi bit
3. Nếu hỏi về một kênh (kênh phải thuộc đúng community, chưa bị xoá):
     áp overwrite theo đúng thứ tự, mỗi tầng ghi đè tầng trước:
       a. overwrite của @everyone:          bits = bits AND NOT deny OR allow
       b. overwrite của các vai trò mình có (gộp lại)
       c. overwrite riêng cho thành viên này
4. Kênh PRIVATE: phải có VIEW_CHANNEL *và* VIEW_CHANNEL đó phải đến từ một overwrite
   (không được "lọt" vào kênh riêng chỉ nhờ quyền chung của community)
   Kênh PUBLIC/INHERIT: chỉ cần VIEW_CHANNEL
5. Các cổng phụ: mute (mất SEND), kênh thông báo, …
```

**Tại sao thứ tự @everyone → vai trò → thành viên?** Đi từ chung tới riêng: cấu hình riêng hơn thì ưu tiên hơn. Đây cũng là mô hình người dùng đã quen từ Discord, nên quản trị viên đoán đúng kết quả.

**Tại sao kênh riêng tư đòi VIEW_CHANNEL "từ overwrite"?** Nếu không, một vai trò có VIEW_CHANNEL ở cấp community (mặc định của @everyone) sẽ tự động thấy mọi kênh riêng tư. Kênh riêng tư phải được *mời đích danh*.

### 3.4 Cache, breaker và thu hồi quyền

- Bên gọi (Messaging, Realtime) cache **quyết định** trong thời gian ngắn theo (user, kênh, quyền cần), để không hỏi Community với mỗi tin. Đánh đổi: thu hồi quyền có hiệu lực sau tối đa vài giây (TTL của cache). Realtime còn nghe sự kiện `member.kicked/banned/left` để cắt subscription ngay.
- **Circuit breaker:** Community lỗi liên tiếp 5 lần thì mạch mở; bên gọi trả 503 ngay. Vẫn **fail closed**.
- Cache không bao giờ được coi là nguồn sự thật về quyền. Ghi chú này nằm trong quy tắc frontend: "UI cache never authority for permissions".

### 3.5 BFF không phải authority

Next.js BFF gom dữ liệu, đặt timeout, cắt DTO, nhưng **không quyết định quyền và không ghi dữ liệu thay service** (GL-ADR-026). Ẩn nút trên giao diện không phải là phân quyền; server luôn kiểm lại.

## 4. Trade-off

| Quyết định | Được gì | Mất gì |
|---|---|---|
| Identity tự cấp token thay vì Cognito hoặc Keycloak (GL-ADR-065) | Không tốn phí MAU, chạy hoàn toàn local, kiểm soát được mọi luồng | Tự chịu trách nhiệm bảo mật auth: argon2id, refresh xoay vòng, test âm, security review |
| Kiểm token hai lớp (gateway + service) | Một cấu hình sai không mở toang hệ thống | Mỗi service tốn thêm một lần kiểm chữ ký (rẻ nhờ JWKS cache) |
| Một authority quyền (Community) | Mọi service cùng kết luận; logic quyền ở một chỗ | Phụ thuộc mạng vào Community trên đường nóng, nên phải có gRPC, cache, breaker |
| gRPC cho đường nóng | Độ trễ và CPU thấp hơn REST | Thêm công cụ sinh code (`proto-gen`), hợp đồng protobuf |
| Bitset 128 bit | Phép tính quyền O(1); thêm quyền không đổi schema | Bit là "ngôn ngữ máy": phải giữ bảng tên bit cẩn thận |
| 404 thay 403 | Không lộ tài nguyên riêng tư | Người dùng có quyền một phần khó hiểu vì sao "không tìm thấy" |
| Cache quyết định ngắn hạn | Gửi tin nhanh | Thu hồi quyền trễ vài giây |

## 5. Phương án đã loại

- **`glitch-core` / `access-service` riêng cho quyền** (GL-ADR-001/002): tách quyền khỏi Community khi chưa có lý do về quy mô thì tốn một bước mạng mà không được gì. Có thể tách khi chứng minh được một bất biến độc lập.
- **Mỗi service tự tính quyền từ bản sao dữ liệu vai trò:** sai lệch giữa các bản sao làm hai service ra hai kết luận khác nhau. Loại.
- **Tin header của gateway:** một route quên ForwardAuth là đủ để giả bất kỳ ai. Loại.
- **Dùng session JWT của NextAuth làm khoá API:** session JWT là của web, không phải access token Identity đã ký; dùng nó cho API là mở cửa cho token tự chế. Loại.

## 6. Khi có sự cố

| Sự cố | Kết quả |
|---|---|
| Token hết hạn | 401 → web tự làm mới bằng refresh token (phía server) hoặc chuyển về `/login` |
| JWKS của Identity không tới được | 503 (fail closed) |
| Community chết | Breaker mở → 503 cho thao tác cần quyền; không bao giờ "cho qua" |
| Người dùng bị ban | Lần hỏi quyền kế tiếp (sau khi cache hết hạn) từ chối; Realtime cắt subscription ngay khi nhận sự kiện |
| Ai đó đổi id trong URL để đọc của người khác | Use case kiểm sở hữu → 404 |

## 7. Kiểm chứng

Quy tắc yêu cầu test âm cho mọi thay đổi về auth: token hết hạn, sai issuer, sai `client_id`, `token_use=id`, `alg=none`/HS256, header gateway không khớp, JWKS chết → 503, thao tác trên tài nguyên của người khác, tài khoản không ACTIVE. Thuật toán `EvaluateEffective` có unit test riêng ở Community, và được port sang Python trong WorldSeed để kiểm dữ liệu seed.
