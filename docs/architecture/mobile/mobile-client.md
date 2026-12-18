# GLITCH Mobile: thiết kế

> Trạng thái: **PARTIAL / UNVERIFIED**. Chưa chạy trên thiết bị thật.
> Quyết định: [GL-ADR-069](../architecture-decisions.md).
> Contract: [mobile-session.md](../../../contracts/mobile-session.md), [notification-push.md](../../../contracts/notification-push.md).

## 1. Phạm vi

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | App Expo trong `apps/mobile` (Expo Router, New Architecture, Hermes) | PARTIAL |
| 2 | Thư viện chung `libs/ts/client` (`@glitch/client`) | PARTIAL |
| 3 | Đăng nhập, community, kênh, chat realtime, DM, thông báo, push | PARTIAL |
| 4 | Voice, Catch-up, Hỏi AI, xem livestream, hiển thị vật phẩm tĩnh | PARTIAL |

Mở rộng theo yêu cầu owner (2026-12-18), đều PARTIAL / UNVERIFIED (chưa chạy trên máy thật):
- cosmetics động (sprite, scene layer) và quà SVGA (trình phát `svga` trong WebView);
- cửa hàng (chỉ tiêu Coin, không nạp trong app) và Studio trang bị; sticker;
- tạo và quản trị community (tab theo bit quyền);
- phát livestream dọc từ camera điện thoại (ghế sân khấu LiveKit, `start` với If-Match, `end`).

Ngoài phạm vi:
- iOS;
- nạp Coin hoặc mua bằng tiền thật trong app (chỉ ở web);
- Designer Studio;
- sửa vai trò mặc định @everyone, đổi icon/banner cộng đồng (làm ở web).

Bổ sung cùng ngày: phát live khi app ở nền (foreground service camera + micro trong `apps/mobile/modules/live-foreground`), bảng kiểm duyệt và mục tiêu quà, sửa quyền vai trò, override kênh, chuyển chủ sở hữu, âm thanh quà SVGA và quà video trong suốt. Tất cả PARTIAL / UNVERIFIED.

## 2. Luồng gọi

```text
App (Expo)
  │  X-Glitch-Mobile-Session: <JWE opaque>
  ▼
apps/web BFF ── middleware.ts: header → cookie phiên (chỉ cho request đó)
  │             route BFF có sẵn: /api/gw/*, /api/messaging/*, /api/bff/*, /api/realtime/ticket
  ▼
Service Go/Python (tự xác thực token và kiểm quyền như với web)
```

- **Phiên:**
  - là chính JWE phiên NextAuth do `prepareSession()` tạo;
  - app chỉ lưu và gửi lại; nội dung được mã hoá bằng `NEXTAUTH_SECRET`;
  - refresh token nằm trong JWE nên JS của app không đọc được.
- **Làm mới phiên:**
  - app gọi `POST /api/mobile/session/refresh` khi còn khoảng 6 phút trước `expires_at`, hoặc khi nhận 401;
  - mỗi lúc chỉ chạy một lần làm mới (single-flight);
  - Identity chấp nhận dùng lại một refresh token trong 30 giây, nên một lần gọi lại sau khi rớt mạng không làm mất phiên.
- **Realtime:**
  - app lấy ticket qua `/api/realtime/ticket` rồi mở WebSocket theo `ws_url`;
  - khi dev, đổi host của URL đó bằng cấu hình `EXPO_PUBLIC_WS_URL`;
  - socket đóng khi app chạy nền và mở lại khi app quay về foreground.

## 3. Push

1. Sau khi đăng nhập và người dùng cho phép, app lấy Expo push token rồi gọi `PUT /api/gw/notification/v1/push-devices`.
2. Notification ghi dòng inbox. Trong cùng transaction, Notification ghi `push_queue` nếu người nhận có thiết bị còn hoạt động.
3. `cmd/worker` lấy hàng đợi bằng `FOR UPDATE SKIP LOCKED` rồi gửi lên Expo Push API.
4. Nội dung push là văn bản chung theo loại thông báo, **không có nội dung tin**. `data` chỉ chứa `notification_id`.
5. Khi người dùng bấm vào push, app gọi `GET /v1/notifications/{id}/target` để mở đúng chỗ.
6. Receipt `DeviceNotRegistered` làm thiết bị bị tắt.

## 4. Mượt trên mobile

- FlashList v2 cho mọi danh sách dài, row được memo, key ổn định.
- Frame realtime được gom và áp vào cache một lần mỗi frame.
- Cache React Query lưu trong MMKV, nên mở app thấy nội dung cũ ngay rồi mới cập nhật.
- `expo-image` có cache đĩa; avatar dùng kích thước nhỏ.
- Reanimated chạy trên UI thread cho drawer, bàn phím và cử chỉ.
- Đo trên bản release. Mục tiêu: cuộn 60 fps ở kênh có trên 5.000 tin.

## 5. Chạy khi dev (Android qua USB)

| Cổng | Dịch vụ | Lệnh |
|---|---|---|
| 3000 | BFF Next.js | `adb reverse tcp:3000 tcp:3000` |
| 8082 | Metro (Identity đã dùng 8081) | `adb reverse tcp:8082 tcp:8082` |
| Traefik | WebSocket realtime | `adb reverse tcp:<cổng>` cùng `EXPO_PUBLIC_WS_URL` |

- **Voice** cần WebRTC UDP. Đặt node IP của LiveKit là IP LAN của PC và mở firewall. Việc này owner tự làm.
- **Google sign-in khi dev** cần điện thoại mở được Identity public URL. Nếu không được, dùng đăng nhập bằng mật khẩu.
