# GLITCH — Next.js BFF & client data loading

> Status: Living · 2026-10-23 · GL-ADR-026  
> Audience: Web + Cursor agents implementing Community / Messaging UI.  
> **Target pattern** — do not assume every route already aggregates; land BFF handlers with the feature that needs them.

## 1. Vai trò Next.js BFF (`apps/web`)

Next.js App Router trong `apps/web` **là** BFF của GLITCH (không có microservice tên `bff` riêng). Ngoài auth session (NextAuth / password-login / logout), BFF còn:

| Trách nhiệm | Ý nghĩa |
|-------------|---------|
| **Một request tổng hợp** | Client gọi 1 Route Handler / Server Component fetch; BFF fan-out sang nhiều domain |
| **Parallel calls** | `Promise.all` (hoặc tương đương) tới Identity / Community / Messaging khi không phụ thuộc nhau |
| **Response shaping** | Trả DTO tối ưu UI (bỏ field thừa, gộp sidebar + header), không leak raw multi-service envelopes |
| **Timeouts / partial failure** | Mỗi upstream có timeout bound; một service chậm/fail không được treo cả page nếu phần khác đã sẵn |
| **Secrets & tokens** | Giữ refresh token của Identity trong cookie HttpOnly; gắn Bearer access khi gọi Traefik/`api.localhost` từ server |

```mermaid
flowchart LR
  Client[NextjsClient]
  BFF[NextjsBFF]
  I[Identity]
  C[Community]
  M[Messaging]
  Client -->|"1 aggregated request"| BFF
  BFF -->|"parallel + timeouts"| I
  BFF -->|"parallel + timeouts"| C
  BFF -->|"parallel + timeouts"| M
  BFF -->|"shaped JSON / RSC stream"| Client
```

**Không** thay Community làm authority RBAC: BFF chỉ aggregate + shape; mọi lệnh nhạy cảm và ACL search/RAG vẫn recheck ở service owner (GL-ADR-010).

## 2. Tránh API waterfall — streaming + Suspense

App Router: Server Components + `loading.tsx` + `<Suspense>` để **không bắt user chờ toàn trang**.

### Ví dụ Community page

| Hiển thị sớm (shell) | Tải sau (độc lập) |
|----------------------|-------------------|
| Community name | Message history (infinite / cursor) |
| Channel sidebar | Heavy media / reactions summaries nếu chậm |
| Navigation | |

Streaming từng boundary Suspense: user thấy và tương tác phần sẵn sàng trước khi request chậm xong. Ưu tiên load **content cần thiết cho layout/navigation** trước history.

## 3. Parallel fetching — làm ngay khi độc lập

Nếu A không cần kết quả của B:

```ts
const [community, channels, me] = await Promise.all([
  fetchCommunity(id),
  fetchChannels(id),
  fetchMe(),
]);
```

Tuần tự chỉ khi thật sự phụ thuộc (ví dụ: cần `channelId` từ URL đã validate trước khi fetch messages). Waterfall giả tạo (await A rồi mới start B khi không cần) bị coi là regression UX.

## 4. TanStack Query — cache phía client

Dùng **TanStack Query** (đã có trong `apps/web`) cho dữ liệu client-interactive: invalidate theo mutation/event, không thay server ACL.

### Ví dụ chính sách ban đầu (TTL khởi điểm — chưa benchmark)

| Loại dữ liệu | Chiến lược đề xuất |
|--------------|-------------------|
| Community metadata | Cache 1–5 phút; invalidate khi update |
| Channel list | Cache 30–60 giây; invalidate theo event |
| User profile | Cache ngắn; invalidate khi sửa profile |
| Permissions | **Luôn verify ở backend**; UI cache không phải nguồn quyền |
| Message history | Infinite query + cursor pagination |
| Realtime messages | WebSocket updates + cache reconciliation |
| Presence | WebSocket/Redis; **không** poll mỗi giây |

> Những khoảng thời gian trên là giá trị khởi điểm để thử nghiệm, **không** phải TTL đã benchmark.

### Messaging BFF (IMPLEMENTED)

**Route:** `app/api/messaging/[...path]/route.ts`. Đây là proxy **có allowlist**, rule nằm trong `lib/messaging/bff-routes.ts` và có test `node --test`.
- Segment UUID được kiểm bằng regex. Key reaction được encode lại; segment `..` hoặc có `/` không match.
- Query param ngoài danh sách cho phép bị loại.
- Body tối đa 64 KiB.
- Chỉ forward `If-Match`, `Idempotency-Key`, `Content-Type`.
- Token lấy từ session phía server. Route ngoài allowlist → 404, chưa đăng nhập → 401.

**Profile:** response có user (message, pin, reactor, revision, thread) được gom id rồi gọi Identity `resolve-batch` **đúng 1 lần**, gộp thành `profiles`.
- Hai bước này buộc phải tuần tự: message → profile.
- Identity lỗi thì trả `profiles: {}`, UI vẫn hiện được.

**Client** (`lib/messaging/live-client.ts`, `hooks/messaging/use-live-messaging.ts`):
- Không còn poll khi đang có kết nối: mỗi tab mở 1 WebSocket Realtime (`providers/realtime-provider.tsx`, `lib/realtime/connection.ts`), lấy ticket qua `POST /api/realtime/ticket`. Event (`message.*`, `reaction.changed`, `message.pinned`, `notification.*`, `member.*`…) đánh dấu query liên quan là stale. Các đánh dấu được gộp trong 250ms nên mỗi đợt event chỉ refetch 1 lần, còn channel im lặng thì không phát sinh request nào. Chỉ khi socket mất kết nối mới có poll dự phòng 30s, và chỉ khi tab đang hiển thị.
- Lệnh ghi đi qua `stores/live-messaging.ts`: optimistic → BFF → reconcile hoặc rollback. Lỗi được map ở một chỗ duy nhất (`lib/messaging/errors.ts`).
- Gặp 401 thì chuyển về `/login`.

## 5. Ranh giới với edge Traefik

- Browser → Next BFF (same-origin `/api/...` hoặc RSC) cho session + aggregate UI reads.
- Browser → Traefik/`api.localhost` trực tiếp chỉ khi contract cho phép (ví dụ public register) hoặc client đã có access token từ session và gọi domain API có chủ đích.
- Realtime: WebSocket tới Realtime gateway; BFF không fan-out từng message qua HTTP polling.

## 6. Checklist khi thêm màn hình domain

1. Liệt kê upstream (Identity / Community / Messaging / …) và dependency graph.
2. Aggregate ở BFF hoặc RSC parallel nếu ≥2 call độc lập.
3. Chia Suspense: shell vs history vs secondary.
4. Gắn TanStack Query key + invalidate policy theo bảng §4 (hoặc ADR cập nhật TTL sau benchmark).
5. Permissions: không tin cache UI; backend recheck.
6. Timeout + partial error UX (skeleton / retry) — không blank cả page.

## 7. Liên quan

- ADR: [GL-ADR-026](architecture-decisions.md) trong decision register  
- Auth BFF hiện có: [contracts/auth-login.md](../../contracts/auth-login.md)  
- Boundaries: [service-boundaries.md](service-boundaries.md)  
- Overview: [system-overview.md](system-overview.md)

## 8. BFF gateway và aggregate (IMPLEMENTED 2026-11-19)

- **Trình duyệt không còn giữ access token.** `GET /api/auth/session` loại `accessToken`/`idToken` khỏi bản trả cho trình duyệt. BFF đọc token phía server qua `getServerSession`.
- **Gateway** `/api/gw/{identity|community|subscription|notification}/...` (`lib/bff/gateway-routes.ts`, có test):
  - Gắn token từ session phía server; không bao giờ forward `Authorization` hay cookie mà trình duyệt gửi lên.
  - Chặn mọi segment `internal`, path traversal, `auth/login`/`refresh`, và ký tự lạ.
  - axios phía trình duyệt (`lib/axios.ts`) gọi qua gateway này.
- **Aggregate**: mỗi upstream có timeout riêng; phần nào lỗi thì trả `null` kèm `errors{}`, không trả 500 cho cả trang.
  - `GET /api/bff/shell`: me + communities kèm badge mention + unread + plan, gói trong 1 request cho khung app.
  - `GET /api/bff/profile`: thay 6 request từ trình duyệt.
  - `GET /api/bff/billing`.
  - `POST /api/realtime/ticket`.
- **Middleware**: đã bỏ bypass fixture; mọi trang `/app/*` đều cần session.
