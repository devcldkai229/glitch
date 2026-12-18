# Contract: phiên mobile (BFF `apps/web`)

> GL-ADR-069. Owner: `apps/web` (BFF). Client: `apps/mobile`.

## Header

`X-Glitch-Mobile-Session: <JWE>` là phiên NextAuth đã mã hoá, app coi như chuỗi opaque.
- Gửi kèm mọi request tới `/api/*`, trừ `POST /api/mobile/session` và `POST /api/mobile/session/exchange`.
- `middleware.ts` chuyển header thành cookie phiên cho request đó. Route BFF xử lý như request từ web.
- Request vừa có header vừa có cookie `next-auth.session-token*` nhận `400 invalid_input`.
- Gửi header tới `/api/auth/*` (các route của NextAuth) nhận `400 invalid_input`. Các route đó xoay refresh token rồi trả kết quả qua `Set-Cookie`, nên JWE app đang giữ sẽ không được cập nhật.
- App gọi `fetch` với `credentials: "omit"` để cookie jar của hệ điều hành không giữ cookie nào của BFF.
- Middleware chỉ chạy cho `/api/*` khi request có header này (matcher có điều kiện `has`).
- JWE quá 16 KB hoặc sai dạng nhận `401 unauthorized`.
- Route BFF trả `401` khi access token đã hết hạn hoặc sắp hết hạn. App làm mới phiên một lần rồi thử lại.

## Định dạng phản hồi phiên

```json
{
  "ok": true,
  "session": "<JWE>",
  "expires_at": 1766040000000,
  "user": { "id": "uuid", "handle": "string", "onboarding_completed": true }
}
```

- `expires_at` là hạn của access token, tính bằng ms epoch. App làm mới phiên trước hạn khoảng 6 phút.

## Route

| Route | Body | Thành công | Lỗi |
|---|---|---|---|
| `POST /api/mobile/session` | `{ "email", "password" }` | 200, phiên | `400 invalid_input`, `401 invalid_credentials`, `403 unconfirmed`, `429 rate_limited` (kèm `Retry-After`), `503 unavailable` |
| `POST /api/mobile/session/refresh` | trống, gửi header | 200, phiên mới | `401 signed_out` (refresh bị từ chối, phiên bị thu hồi hoặc JWE hỏng), `503 retry` (lỗi tạm thời, giữ phiên cũ) |
| `POST /api/mobile/session/logout` | trống, gửi header | `200 { ok: true }` | luôn 200 (best effort) |
| `GET /api/mobile/oauth/google/start?challenge=<43>` | | 303 sang Identity | 303 `glitch://auth?error=invalid_input\|rate_limited` |
| `GET /api/mobile/oauth/confirm` | | Trang xác nhận HTML | `410` khi lượt đăng nhập đã hết hạn |
| `POST /api/mobile/oauth/confirm` | form `action=confirm\|cancel`, cùng origin | 303 `glitch://auth?code=…` | 303 `glitch://auth?error=cancelled\|oauth_failed\|unavailable` |
| `POST /api/mobile/session/exchange` | `{ "code", "verifier" }` | 200, phiên | `400 invalid_input`, `401 oauth_failed`, `429`, `503` |

- `reason` luôn nằm trong trường `reason`, cùng với `ok: false`.
- Khi đăng nhập, thiết bị được đăng ký là một app session ở Identity với nhãn `GLITCH app on Android`. Thiết bị hiện trong danh sách phiên và đăng xuất từ xa được.
- `refresh` không giữ trạng thái riêng. Identity chấp nhận dùng lại một refresh token trong 30 giây, nên một lần gọi lại sau khi rớt mạng không làm mất phiên. App vẫn chỉ cho phép một lần làm mới tại một thời điểm.

## Google sign-in

1. App sinh `verifier` ngẫu nhiên (43–128 ký tự base64url), rồi mở `GET /api/mobile/oauth/google/start?challenge=base64url(SHA-256(verifier))` trong `WebBrowser.openAuthSessionAsync(url, "glitch://auth")`. Theo RFC 8252 §8.1, khi chính app thật khởi động luồng, app khác đăng ký trùng scheme dù chặn được mã cũng không đổi được mã đó.
2. BFF đặt cookie binding (như web) và cookie `glitch-oauth-client=m.<challenge>`, rồi chuyển sang Identity.
3. Identity quay về `/api/auth/oauth/complete`. Thấy cookie mobile, BFF tạo phiên, giữ tạm trong Redis 5 phút (cookie `glitch-oauth-pending`), rồi mở trang `/api/mobile/oauth/confirm`: "Đăng nhập app GLITCH trên thiết bị này với @handle?".
   - **Lý do có bước xác nhận** (review bảo mật 2026-12-18): kẻ tấn công có thể tự khởi động luồng bằng challenge của chính mình, gửi link cho nạn nhân, rồi dùng một app độc đăng ký trùng scheme `glitch` để nhận mã. PKCE không chặn được trường hợp này.
   - Người dùng xác nhận thì BFF tạo mã dùng một lần (60 giây, gắn với challenge) và chuyển về `glitch://auth?code=<43 ký tự>`.
   - Người dùng huỷ thì BFF kết thúc phiên Identity vừa tạo.
   - Khi lỗi, BFF chuyển về `glitch://auth?error=oauth_failed|unavailable|cancelled`.
   - **Bản production phải thay custom scheme** bằng Android App Link đã xác minh (redirect https, `/.well-known/assetlinks.json`, `autoVerify`).
4. App gọi `POST /api/mobile/session/exchange` với `code` và `verifier`. Mã bị xoá khi đọc (GETDEL), nên dùng lần thứ hai hoặc dùng sai verifier đều nhận `401 oauth_failed`, và mã đó mất luôn.

## Bảo mật

- Trình duyệt không gửi được header tuỳ chỉnh cross-site nếu không có CORS preflight, và BFF không mở CORS. Vì vậy header này không phải đường CSRF.
- App lưu JWE trong `expo-secure-store` và không bao giờ ghi nó vào log.
- **Sau khi đăng xuất**, một JWE bị chép ra ngoài thiết bị vẫn dùng được với route BFF cho tới khi access token bên trong hết hạn (tối đa khoảng 15 phút). Lý do là route BFF chỉ kiểm hạn token và không hỏi Identity về việc thu hồi. Web có cùng giới hạn này. Riêng route `refresh` thì kiểm tra thu hồi, nên JWE đó không gia hạn được.
- Body của các route ẩn danh giới hạn 4 KB.
- Giới hạn tốc độ: `rateLimitAnonymous` cho đăng nhập và exchange; bucket theo user cho các route còn lại (như web).
