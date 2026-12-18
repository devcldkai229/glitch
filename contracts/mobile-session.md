# Contract: phiên mobile (BFF `apps/web`)

> GL-ADR-069. Owner: `apps/web` (BFF). Client: `apps/mobile`.

## Header

`X-Glitch-Mobile-Session: <JWE>` là phiên NextAuth đã mã hoá, app coi như chuỗi opaque.
- Gửi kèm mọi request tới `/api/*`, trừ `POST /api/mobile/session` và `POST /api/mobile/session/exchange`.
- `middleware.ts` chuyển header thành cookie phiên cho request đó. Route BFF xử lý như request từ web.
- Request vừa có header vừa có cookie `next-auth.session-token*` nhận `400 invalid_input`.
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
| `GET /api/mobile/oauth/google/start` | | 303 sang Identity | 303 `glitch://auth?error=rate_limited` |
| `POST /api/mobile/session/exchange` | `{ "code" }` | 200, phiên | `400 invalid_input`, `401 oauth_failed`, `429`, `503` |

- `reason` luôn nằm trong trường `reason`, cùng với `ok: false`.
- Khi đăng nhập, thiết bị được đăng ký là một app session ở Identity với nhãn `GLITCH app on Android`. Thiết bị hiện trong danh sách phiên và đăng xuất từ xa được.
- `refresh` giữ kết quả 60 giây theo `sha256(JWE cũ)`, nên gọi lại cùng JWE sẽ nhận cùng phiên mới.

## Google sign-in

1. App mở `GET /api/mobile/oauth/google/start` trong `WebBrowser.openAuthSessionAsync(url, "glitch://auth")`.
2. BFF đặt cookie binding (như web) và cookie `glitch-oauth-client=mobile`, rồi chuyển sang Identity.
3. Identity quay về `/api/auth/oauth/complete`. Thấy cookie mobile, BFF tạo phiên, lưu vào Redis theo một mã dùng một lần (60 giây), rồi chuyển về `glitch://auth?code=<43 ký tự>`. Khi lỗi, BFF chuyển về `glitch://auth?error=oauth_failed|unavailable`.
4. App gọi `POST /api/mobile/session/exchange`. Mã bị xoá khi đọc (GETDEL), nên dùng lần thứ hai nhận `401 oauth_failed`.

## Bảo mật

- Trình duyệt không gửi được header tuỳ chỉnh cross-site nếu không có CORS preflight, và BFF không mở CORS. Vì vậy header này không phải đường CSRF.
- App lưu JWE trong `expo-secure-store` và không bao giờ ghi nó vào log.
- Giới hạn tốc độ: `rateLimitAnonymous` cho đăng nhập và exchange; bucket theo user cho các route còn lại (như web).
