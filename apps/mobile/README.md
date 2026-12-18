# GLITCH Mobile (`apps/mobile`)

> GL-ADR-069 (Proposed). React Native + Expo SDK 58 (RN 0.88, New Architecture, Hermes), Android trước. App là một client nữa của BFF `apps/web`: không gọi thẳng service Go, không giữ access/refresh token.

Trạng thái: **PARTIAL / UNVERIFIED**. Typecheck, lint, unit test và bundle JS (Metro → Hermes) đều chạy. App chưa chạy trên máy thật.

## Có gì

| Phần | Ở đâu | Ghi chú |
|---|---|---|
| Đăng nhập email/mật khẩu, Google (PKCE + trang xác nhận) | `app/login.tsx`, `src/lib/api.ts`, `src/lib/pkce.ts` | [contracts/mobile-session.md](../../contracts/mobile-session.md). Phiên JWE nằm trong SecureStore |
| Cộng đồng, kênh (theo category, unread, mention) | `app/(app)/(tabs)/index.tsx`, `app/(app)/community/[id].tsx` | BFF `/api/bff/shell`, `/api/community/workspaces/{id}`, read states |
| Chat kênh và DM | `src/components/chat-view.tsx`, `src/components/message-actions.tsx` | Gửi (optimistic), trả lời, reaction, sửa, xoá (có xác nhận), sao chép, ghim, báo cáo, typing, tải tin cũ. Menu thao tác là bottom sheet (Alert của Android chỉ hiện 3 nút) |
| Tệp đính kèm | `src/components/composer.tsx`, `src/components/attachments.tsx`, `src/lib/upload.ts` | Chọn ảnh/video (photo picker, không xin quyền bộ nhớ) hoặc tệp; upload thẳng lên S3 bằng URL ký sẵn; ảnh hiện trong tin, bấm để xem lớn; tệp khác mở bằng app của máy; tệp đang quét/bị chặn không tải |
| Thread, tin ghim | `app/(app)/thread/[id].tsx`, `app/(app)/pins/[channelId].tsx` | Mở hoặc tạo thread từ tin; trả lời trong thread; thread khoá/lưu trữ chỉ đọc. Danh sách ghim mở từ header kênh |
| Đăng ký, quên mật khẩu | `app/register.tsx`, `app/forgot.tsx` | Route công khai của Identity qua gateway BFF; mã xác nhận qua email; xong thì đăng nhập luôn |
| Onboarding, hồ sơ, cài đặt | `app/onboarding.tsx`, `app/(app)/settings/*` | Tên hiển thị, handle, avatar (critter DiceBear hoặc ảnh), sở thích; sửa hồ sơ; quyền riêng tư, AI, thông báo |
| Khám phá, tham gia | `app/(app)/explore/*` | Cộng đồng đang nổi và tìm kiếm (Community discovery), xem trước nội quy và kênh, tham gia theo chính sách hoặc bằng mã/link mời; rời cộng đồng từ menu |
| Bạn bè, hồ sơ người khác | `app/(app)/friends.tsx`, `app/(app)/user/[handle].tsx` | Lời mời, kết bạn bằng handle, nhắn tin, chặn; bấm avatar trong chat để mở hồ sơ |
| Tìm tin nhắn | `app/(app)/search/[communityId].tsx` | Search (lexical) trong một cộng đồng, có tô sáng |
| Cosmetics | `src/components/{decorated-avatar,sprite,scene-layers,profile-decor,fx-host}.tsx`, `src/lib/{cosmetics,fx}.ts` | Khung avatar, hào quang, nameplate, khung và hiệu ứng hồ sơ. Sprite chạy trên UI thread (Reanimated frame callback, không render lại React); scene layer (glow, ring, rays, beam, sparkles, gradient, vignette, sprite) vẽ bằng react-native-svg, hoạt ảnh CSS của Reanimated (pulse, spin, float, flicker, sweep, twinkle, chuyển động A→B). Chạy ở hồ sơ, thẻ người dùng, ô thoại; dòng chat chỉ hiện một khung tĩnh. Tôn trọng "giảm chuyển động" của hệ thống. Hiệu ứng kích hoạt: vào cộng đồng, tin nhắn đầu, vào thoại (banner ở đầu màn hình, burst trên avatar tin nhắn/ô thoại); cinematic và rung màn hình của web thành banner trên điện thoại |
| Realtime | `src/lib/realtime*.ts` | Cùng giao thức với web; đóng socket khi app vào nền |
| Thông báo + push | `app/(app)/(tabs)/notifications.tsx`, `src/lib/push.ts` | [contracts/notification-push.md](../../contracts/notification-push.md); nội dung push là câu chung |
| Voice | `app/(app)/voice/[channelId].tsx` | LiveKit (`@livekit/react-native`), chỉ âm thanh: tham gia qua BFF `/api/bff/voice/join/{id}`, tắt mic (gửi cả `/voice/state`), loa ngoài/loa trong, rời, trạng thái "đã rời" có nút vào lại, chỉ nghe khi không có quyền nói |
| Catch-up | `app/(app)/catchup/[communityId].tsx` | Stream `GET /api/bff/catchup-events` (SSE qua `expo/fetch`): số tin chưa đọc, từng kênh, rồi bản tóm tắt; mỗi ý mở kênh; đánh giá 👍/👎 |
| Hỏi AI | `app/(app)/ask/[communityId].tsx` | Stream `POST /api/bff/ask`; nguồn `[E#]` bấm được để mở kênh; nút Dừng huỷ stream |
| Xem live | `app/(app)/live/[broadcastId].tsx`, `src/lib/live.ts`, `src/components/live/*` | HLS qua `expo-video`; grant phát gửi làm mật khẩu Basic, gia hạn trước khi hết hạn 1 phút. Chat live qua live lane (vé Broadcast mỗi lần kết nối, đóng khi app xuống nền), thả tim, số người xem. Quà tặng: hiệu ứng sprite/SVGA (có tiếng)/video trong suốt đặt đúng chỗ designer chọn (video quá 12 MB, lỗi hoặc giảm chuyển động thì hiện poster), banner "ai tặng gì", nút ẩn hiệu ứng và nút tắt tiếng quà. Thanh mục tiêu quà trên video. Moderator nhấn giữ dòng chat để xoá, tắt chat, cấm chat, mời khỏi live. Bảng quà: số dư Coin, nhận Coin miễn phí mỗi ngày, chọn quà, số lượng, gửi với Idempotency-Key dùng lại khi mất phản hồi. **Chỉ tiêu Coin, không nạp tiền trong app** (nạp trên web) |
| SVGA | `src/components/svga-movie.tsx`, `src/third-party/svga-lib.ts` | Trình phát `svga` (bản trình duyệt, vendored bằng `node scripts/vendor-svga.mjs`, giấy phép ở `src/third-party/svga-LICENSE.txt`) chạy trong `react-native-webview` với trang cục bộ; byte của movie tải native kèm header phiên rồi đưa vào dưới dạng data URL, phiên không vào WebView. Âm thanh của movie (Cosmetics lưu riêng) cũng tải native rồi phát theo dòng thời gian của movie. Quà video WebM trong suốt phát trong cùng loại trang (Chromium của WebView vẽ được alpha) |
| Cửa hàng và Studio | `app/(app)/shop/*`, `app/(app)/studio.tsx`, `src/lib/shop.ts`, `src/components/shop-ui.tsx` | Gói (miễn phí hoặc giá Coin) và món lẻ; trang gói thử cả gói hoặc từng món trên chính hồ sơ của bạn; nhận và đeo, mua bằng Coin (xác nhận, Idempotency-Key dùng lại khi mất phản hồi, chờ saga tối đa 10 s) rồi đeo. Studio chỉ trang bị: chọn món đã có cho từng ô hoặc "Không", xem trước, lưu theo version của loadout. **Không nạp Coin trong app**; Designer Studio ở web |
| Sticker | `src/components/sticker.tsx`, `src/lib/stickers.ts` | Bảng chọn (gần đây, các gói, tìm kiếm), gửi `sticker_id` (hiện ngay, thay bằng tin từ server), hiển thị sticker trong tin nhắn (ảnh động, khung tĩnh khi giảm chuyển động) ở kênh và DM |
| Tạo và quản trị cộng đồng | `app/(app)/community/new.tsx`, `app/(app)/community/admin/[id].tsx`, `src/components/admin/*`, `src/lib/admin.ts` | Tạo (tên, địa chỉ tự sinh từ tên và kiểm tra còn trống khi gõ, mô tả, công khai/riêng tư, cách tham gia). Quản trị theo tab, mỗi tab chỉ hiện khi bit quyền cho phép (Community vẫn kiểm tra lại mọi lệnh): Chung (sửa theo version), Kênh (danh mục, kênh text/thoại/thông báo, đổi tên, chủ đề, lưu trữ với If-Match), Thành viên (vai trò, mời ra, cấm), Yêu cầu tham gia, Lời mời (tạo link, sao chép/chia sẻ, thu hồi), Cấm (bỏ cấm), Vai trò (tạo, sửa tên/màu/quyền được phép theo nhóm như web, chỉ bật được quyền mình có, lên/xuống, xoá). Quyền riêng của kênh (từng vai trò hoặc thành viên: chặn / theo vai trò / cho phép). Chuyển chủ sở hữu (`app/(app)/community/ownership/[id].tsx`: chủ đề xuất, người nhận chấp nhận, cần đăng nhập lại nếu phiên quá cũ; banner báo người được mời). Chưa có: sửa vai trò mặc định @everyone, đổi icon/banner (làm ở web) |
| Phát live | `app/(app)/live/studio.tsx`, `src/lib/live-host.ts` | Từ Hồ sơ (cá nhân), menu cộng đồng, hoặc kênh LIVE đang trống. Tạo phiên (tiêu đề, người xem theo nguồn như web, khám phá, nhận quà; chỉ video dọc), xin quyền camera + micro, lấy ghế sân khấu (token LiveKit) và phát camera 720p + micro, đổi camera trước/sau, tắt mic/camera, "Lên sóng" (`start` với If-Match số trần), chat + quà + thả tim hiện đè lên camera, host trả lời chat, "Kết thúc". Màn hình luôn sáng; nút Back khi đang live hỏi kết thúc. Khi đang lên sóng, foreground service (`modules/live-foreground`, Kotlin) giữ camera và micro khi chuyển sang app khác, kèm thông báo; vuốt tắt app thì dừng. Nút khiên mở bảng Mục tiêu (theo quà, tối đa 5 món, hoặc theo Coin) và Kiểm duyệt (chế độ chậm, bật/tắt quà, người kiểm duyệt, người bị hạn chế); nhấn giữ dòng chat để kiểm duyệt. Tiếng quà luôn tắt ở máy host để không lọt vào micro |
| Chưa làm | | Yêu thích sticker; iOS. Nạp Coin chỉ ở web (quyết định của owner) |

## Mượt thế nào

- **Danh sách:** FlashList v2, key ổn định, `getItemType`, hàng tin nhắn `memo`. `maintainVisibleContentPosition` giữ vị trí khi tải tin cũ, và chỉ tự cuộn xuống khi người đọc đang ở gần cuối.
- **Lịch sử kênh:** mỗi kênh là một danh sách đã merge (`history-merge.ts`, tối đa 600 tin trong bộ nhớ).
  - Tin mới chỉ lấy phần `after_seq`.
  - Tin bị sửa, xoá hay có reaction chỉ lấy lại đúng tin đó.
  - Không bao giờ refetch cả kênh.
- **Realtime:** frame được gom lại (yên 120 ms, rồi áp một lần trong `requestAnimationFrame`). 20 tin tới cùng lúc chỉ tốn một lần catch-up.
- **Render:** zustand selector theo kênh cho typing; ô soạn tin giữ state riêng nên gõ phím không render lại danh sách; object `profiles` giữ nguyên khi không có gì đổi.
- **Mở app:** cache TanStack Query lưu vào MMKV nên nội dung lần trước hiện ngay, rồi làm mới phía sau. Splash giữ tới khi font và phiên đã đọc xong.
- **Cần đo trên máy thật** bằng bản release (perf monitor của RN DevTools). Mục tiêu: 60 fps khi cuộn `#chung`.

## Chạy trên điện thoại Android (owner)

1. Chạy stack local và web như thường lệ (`deploy/docker`, `pnpm services:run`, web ở `:3000`).
2. Bật USB debugging, cắm máy, rồi:
   ```powershell
   adb reverse tcp:3000 tcp:3000   # BFF
   adb reverse tcp:8082 tcp:8082   # Metro (8081 là Identity)
   ```
   Realtime WebSocket đi tới `wsUrl` mà ticket trả về. Nếu đó là `localhost:<port>` thì thêm `adb reverse` cho port đó.
   Xem live cũng vậy: URL HLS mà Broadcast trả về là `localhost:<port>` thì thêm `adb reverse` cho port đó. Chat live dùng `LIVE_WS_URL` của Broadcast: điện thoại phải mở được địa chỉ đó (ví dụ `ws://<IP LAN>/live/ws` qua Traefik, hoặc `adb reverse` nếu là localhost).
   Voice cần WebRTC qua UDP nên `adb reverse` không đủ: điện thoại và PC phải cùng mạng Wi-Fi, LiveKit phải quảng bá IP LAN của PC (không phải `127.0.0.1`), và Windows Firewall phải mở port UDP của LiveKit. Wi-Fi có "client isolation" sẽ chặn voice.
3. Lần đầu build bản dev (cần Android SDK và JDK 17; lần đầu mất 10–20 phút, Gradle dùng nhiều RAM):
   ```powershell
   cd apps/mobile
   pnpm android          # expo run:android --port 8082
   ```
   Các lần sau chỉ cần `pnpm start` rồi mở app GLITCH trên máy.
4. Dùng Wi-Fi thay cho USB: tạo `apps/mobile/.env` từ `.env.example`, đặt `EXPO_PUBLIC_BFF_URL=http://<IP LAN của PC>:3000`.

### Push (miễn phí)

- Cần một tài khoản Expo (miễn phí) và một project Firebase (miễn phí) cho FCM.
- `pnpm dlx eas-cli init` sẽ ghi `extra.eas.projectId` vào `app.json`. Thiếu id này thì app vẫn chạy, chỉ báo "Bản build này chưa hỗ trợ" ở mục push.
- Tải `google-services.json` từ Firebase vào `apps/mobile/` (đã gitignore), rồi thêm `"googleServicesFile": "./google-services.json"` vào `android` trong `app.json`.
- Upload khoá FCM v1 lên Expo (`eas credentials`).
- Bật worker: `NOTIFICATION_PUSH_ENABLED=true`, chạy migration Notification 00015–00016, rồi chạy `notification-worker --role=push` (hoặc `all`).

## Kiểm tra

```bash
pnpm exec nx run mobile:lint
pnpm exec nx run mobile:typecheck
pnpm exec nx run mobile:test-unit
pnpm exec nx run mobile:export   # bundle JS Android (không cần Android SDK)
```
