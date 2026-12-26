# GLITCH — Tài liệu kiến trúc (arc42 + C4)

> **Trạng thái:** đối chiếu với code ngày 2026-12-02 (nhánh `feat/community-redesign`).
> Code quyết định thứ gì đang tồn tại. Danh sách chi tiết từng service xem [current-repository-map.md](current-repository-map.md); quyết định xem [architecture-decisions.md](architecture-decisions.md); SLO xem [slo.md](slo.md); rủi ro xem [risk-register.md](risk-register.md).
> Nhãn: **IMPLEMENTED** (có code và test) · **PARTIAL** · **PLANNED**.

## 1. Giới thiệu và mục tiêu

GLITCH là nền tảng cộng đồng thời gian thực, có AI hỗ trợ (lấy cảm hứng từ Discord, không phải bản sao). Các nhóm tính năng chính:

| Nhóm | Gồm | Trạng thái |
|---|---|---|
| Cộng đồng | community, kênh text/voice/live, vai trò, quyền theo bit, moderation | IMPLEMENTED |
| Nhắn tin | tin nhắn theo kênh, thread, ghim, reaction, tệp đính kèm, DM 1-1, báo cáo tin nhắn | IMPLEMENTED |
| Glints | bài đăng ngắn kèm media (cá nhân, community, kênh), Flow, relay/remix | IMPLEMENTED |
| GLITCH Live | phát trực tiếp LL-HLS, chat live, moderation, bảng xếp hạng | IMPLEMENTED |
| Kinh tế ảo | ví Coin (credits giả lập), quà live, nạp Coin, mua gói cosmetic | IMPLEMENTED (không có tiền thật) |
| Cosmetics | trang trí hồ sơ, hiệu ứng xuất hiện, Designer Studio | IMPLEMENTED |
| AI | Search & Ask có trích dẫn, kiểm quyền hai lớp | IMPLEMENTED (phase A) |

**Mục tiêu chất lượng** (theo thứ tự ưu tiên):

1. **Đúng quyền:** không lộ nội dung riêng tư. Community là nơi quyết định quyền; mọi service fail closed khi không hỏi được.
2. **Đúng tiền:** sổ cái kép, bất biến, đối soát ra 0. Không bao giờ "đã trả tiền nhưng không nhận hàng".
3. **Bền và tự phục hồi:** outbox trước khi ACK, saga có lease, breaker, dead letter.
4. **Quan sát được:** trace, metric, log có cấu trúc ở mọi service, theo SLO.
5. **Tiến hoá được:** bounded context rõ ràng, có fitness function trong CI.

**Bên liên quan:** chủ dự án (product và kiến trúc), người dùng cuối, designer cosmetic, người kiểm duyệt community, các agent viết code (Claude, Cursor, Codex).

## 2. Ràng buộc

- **Local-first:** chạy toàn bộ bằng Docker Compose cùng tiến trình Go/Python trên máy dev (Windows). AWS thật chỉ dùng cho S3 (`infra/terraform/live/dev`, profile riêng); Cognito đã bỏ (GL-ADR-065), Identity tự cấp token.
- **Miễn phí:** không dùng API trả phí. AI chạy bằng Ollama local; PayOS là bản mock; thẻ là giả lập.
- **Ngôn ngữ:** Go 1.26 cho service, Python 3.12 cho AI, Next.js 16 / React 19 cho web và BFF.
- **Dữ liệu:** PostgreSQL 17, mỗi service một schema, migration goose forward-only, không AutoMigrate.
- **An toàn hạ tầng:** agent không chạy apply/destroy/mutation (GL-ADR-006).

## 3. Bối cảnh và phạm vi

### 3.1 C4 — System Context

```mermaid
C4Context
  title GLITCH — System Context
  Person(user, "Thành viên", "Chat, xem live, tặng quà, đăng Glint")
  Person(host, "Host / Designer", "Phát live, thiết kế cosmetic")
  Person(mod, "Người kiểm duyệt", "Xử lý báo cáo, ban, timeout")
  System(glitch, "GLITCH", "Nền tảng cộng đồng thời gian thực")
  System_Ext(google, "Google", "Đăng nhập Google (OIDC code + PKCE), tuỳ chọn")
  System_Ext(payos, "PayOS (mock)", "Cổng thanh toán, local mock")
  System_Ext(ollama, "Ollama", "LLM và embedding chạy local")
  Rel(user, glitch, "HTTPS, WebSocket, LL-HLS")
  Rel(host, glitch, "WebRTC (LiveKit), HTTPS")
  Rel(mod, glitch, "HTTPS")
  Rel(glitch, google, "OAuth code + PKCE, id_token")
  Rel(glitch, payos, "Payment link, trạng thái")
  Rel(glitch, ollama, "Chat, embedding")
```

### 3.2 Giao diện bên ngoài

| Đối tác | Giao thức | Ai gọi | Ghi chú |
|---|---|---|---|
| Identity (nhà cấp token, GL-ADR-065) | JWKS `/.well-known/jwks.json` | gateway-auth, mọi service (xác minh token) | Chỉ access token, RS256, kiểm issuer và client_id |
| Google | OIDC code + PKCE | Identity | Kiểm chữ ký, `aud`, `azp`, `nonce`, `email_verified`, `hd` tuỳ chọn |
| PayOS | HTTPS | Payment Service | Mock local `services/payment/cmd/payos-mock` (có giả lập lỗi); webhook chỉ vào Payment; Commerce và Subscription đều thu qua Payment (GL-ADR-058/059) |
| Ollama | HTTP | services/search (`libs/py/glitch_ai`) | Có breaker và fallback; đồng ý dùng AI mặc định tắt |
| Trình duyệt | HTTPS, WS, LL-HLS, WebRTC | — | Qua Traefik (`*.localhost`) và Next.js BFF |

## 4. Chiến lược giải pháp

| Vấn đề | Cách giải | ADR |
|---|---|---|
| Nhiều miền nghiệp vụ, nhiều nhịp phát triển | Microservice theo bounded context, monorepo, mỗi service một `go.mod` | 001, 003 |
| Quyền phức tạp (role, override, ban, mute) | Community là authority duy nhất; service khác hỏi qua gRPC/HTTP và cache ngắn | 002, 010 |
| Ghi nhất quán cùng sự kiện | Transactional outbox → SNS/SQS hoặc Redis; consumer có inbox | 009, 011, 051 |
| Giao dịch nhiều service | Saga orchestration bền vững (lease, bù trừ) | 054 |
| Tiền | Sổ cái kép bất biến, khoá theo thứ tự, đối soát | 042, 043, 057 |
| Realtime quy mô lớn | Hub WS 64 shard và live lane riêng, gộp frame | 041, 045, 055 |
| Video | LiveKit (stage) → Egress → MediaMTX LL-HLS → edge cache | 040 |
| Đọc nhiều | Read model Redis (bảng xếp hạng), cache Redis Cluster, ES projection | 047, 029 |
| Kiểm soát kiến trúc | OpenAPI/AsyncAPI và fitness function trong CI | 052 |

## 5. Góc nhìn khối (Building blocks)

### 5.1 C4 — Container

```mermaid
C4Container
  title GLITCH — Containers (local)
  Person(user, "Người dùng")
  System_Boundary(g, "GLITCH") {
    Container(web, "Web + BFF", "Next.js 16", "UI, phiên NextAuth, gom và định hình dữ liệu")
    Container(traefik, "Traefik", "Edge", "Route, ForwardAuth")
    Container(gwauth, "gateway-auth", "Go", "Xác minh access token ở edge")
    Container(identity, "Identity", "Go :8081", "Hồ sơ, follow, block, map (issuer, subject)")
    Container(community, "Community", "Go :8082", "Community, kênh, role, quyền, Discovery")
    Container(messaging, "Messaging", "Go :8083", "Tin nhắn, thread, DM, báo cáo")
    Container(realtime, "Realtime hub", "Go :8084", "WebSocket chat, presence, typing")
    Container(lane, "Live lane", "Go :8095", "Chat live, reaction, quà, tín hiệu bảng xếp hạng")
    Container(notification, "Notification", "Go :8085", "Thông báo trong app")
    Container(subscription, "Subscription", "Go :8086", "Gói, hoá đơn, quota")
    Container(media, "Media Control", "Go :8087", "Phòng voice LiveKit, lease")
    Container(cosmetics, "Cosmetics", "Go :8091", "Catalog, inventory, loadout, Designer")
    Container(publishing, "Publishing", "Go :8092", "Glints, media pipeline")
    Container(broadcast, "Broadcast Control", "Go :8093", "Máy trạng thái live, ticket, grant")
    Container(commerce, "Commerce", "Go :8094", "Ví Coin, quà, bảng xếp hạng, saga")
    Container(payment, "Payment", "Go :8096", "Payment intent, thẻ giả lập, PayOS")
    Container(search, "Search & Ask", "Python :8090", "BM25 + kNN, RAG có trích dẫn")
    ContainerDb(pg, "PostgreSQL 17", "Một schema mỗi service")
    ContainerDb(redis, "Redis / Redis Cluster / redis-live", "Pub/sub, cache, read model")
    ContainerQueue(sns, "LocalStack SNS/SQS/S3", "Sự kiện, file")
    Container(es, "Elasticsearch", "Projection tìm kiếm")
    Container(video, "LiveKit + Egress + MediaMTX + HLS edge", "Media plane")
  }
  Rel(user, web, "HTTPS")
  Rel(user, realtime, "WSS (ticket)")
  Rel(user, lane, "WSS (ticket / board)")
  Rel(user, video, "WebRTC, LL-HLS")
  Rel(web, traefik, "HTTP + Bearer")
  Rel(traefik, gwauth, "ForwardAuth")
  Rel(messaging, community, "gRPC authz")
  Rel(commerce, payment, "intent / refund")
  Rel(payment, commerce, "CloudEvent callback")
  Rel(commerce, cosmetics, "offer / grant")
  Rel(commerce, broadcast, "gift policy")
  Rel(broadcast, video, "Egress, origin auth")
  Rel(commerce, lane, "Redis pub/sub frames")
  Rel(identity, sns, "outbox → SNS")
  Rel(search, es, "index / query")
```

### 5.2 Trách nhiệm và dữ liệu

| Container | Sở hữu (schema) | Không làm |
|---|---|---|
| Identity | `identity`: hồ sơ, follow, block | Không quyết định quyền community |
| Community | `community`: membership, role, kênh, ban, Discovery | Không đọc nội dung tin nhắn |
| Messaging | `messaging`: tin nhắn, reaction, ghim, báo cáo | Không tự quyết quyền (hỏi Community) |
| Commerce | `commerce`: ví, sổ cái, quà, đơn nạp, đơn gói, saga | Không thu tiền thật (giao cho Payment) |
| Payment | `payment`: intent, outbox callback | Không biết Coin hay gói |
| Cosmetics | `cosmetics`: item, gói, grant, inventory | Không giữ tiền |
| Realtime / lane | Không có DB (Redis) | Không phải nguồn sự thật |
| BFF | Không có | Không là authority cho quyền hay ghi |

Quy tắc ranh giới được CI kiểm (`tools/arch-check.mjs`): không import `internal/` của service khác, không SQL sang schema khác, `domain` không phụ thuộc hạ tầng, mỗi cổng loopback chỉ một binary bind.

### 5.3 C4 — Component: Commerce

```mermaid
C4Component
  title Commerce — components
  Container_Boundary(c, "Commerce") {
    Component(http, "HTTP adapter", "net/http", "Ví, quà, nạp, đơn gói, bảng xếp hạng")
    Component(app, "flares.Service", "application", "Use case: Send, Topup, BuyPack, Engagement")
    Component(orch, "saga.Orchestrator", "libs/go/platform/saga", "topup.v1, packbuy.v1")
    Component(store, "postgres.Store", "pgx", "Sổ cái kép, khoá, outbox")
    Component(board, "redisboard", "go-redis", "Read model bảng xếp hạng")
    Component(clients, "internalapi", "HTTP + breaker", "Identity, Broadcast, Cosmetics, Payment")
    Component(relay, "outbox-relay", "cmd", "Phát frame, đóng kỳ, Tick saga, tín hiệu bảng")
  }
  Rel(http, app, "gọi")
  Rel(app, store, "transaction")
  Rel(app, orch, "Start / Signal")
  Rel(orch, store, "saga_instances")
  Rel(app, clients, "gọi đồng bộ")
  Rel(relay, store, "đọc outbox")
  Rel(relay, orch, "Tick")
```

## 6. Góc nhìn runtime

### 6.1 Gửi tin nhắn

```mermaid
sequenceDiagram
  participant B as Trình duyệt
  participant W as BFF
  participant M as Messaging
  participant C as Community (gRPC)
  participant R as Relay
  participant H as Realtime hub
  B->>W: POST /api/messaging/channels/{id}/messages
  W->>M: + Bearer (server-side)
  M->>C: Check(VIEW_CHANNEL, SEND_MESSAGES) (cache 5 s)
  M->>M: 1 transaction: seq + message + outbox
  M-->>B: 201 (sau khi commit)
  R->>H: Redis rt:ch:{id} (traceparent)
  H-->>B: ev message.created
```

### 6.2 Nạp Coin (saga `topup.v1`)

```mermaid
sequenceDiagram
  participant U as Người mua
  participant C as Commerce
  participant P as Payment
  participant O as Orchestrator
  U->>C: POST /v1/topups (Idempotency-Key)
  C->>C: đơn PENDING
  C->>P: CreateIntent(owner_ref=đơn)
  C->>O: Start: attach_intent → await_payment
  P-->>C: CloudEvent payment.succeeded
  C->>O: Signal → credit_coins (sổ cái)
  Note over O: Quá 20 phút không trả → huỷ intent, đóng đơn.<br/>Không cộng được Coin → refund intent.
```

### 6.3 Mua gói cosmetic (saga `packbuy.v1`)

```mermaid
sequenceDiagram
  participant U as Người mua
  participant C as Commerce
  participant S as Cosmetics
  U->>C: POST /v1/pack-orders {pack}
  C->>S: GET offer (giá Coin, đã sở hữu?)
  C->>C: đơn PENDING (giá chốt)
  C->>C: debit_coins (khoá ví, kiểm số dư)
  C->>S: POST grants (order_id, idempotent)
  alt Cosmetics từ chối
    C->>C: hoàn Coin (giao dịch đảo chiều)
  else thành công
    C->>C: complete
  end
  C-->>U: COMPLETED / REFUNDED / FAILED
```

### 6.4 Đẩy bảng xếp hạng

Quà được gửi → outbox `gift.sent` → relay đánh dấu bảng cũ → publish `rt:live:board` → mỗi node lane gộp tín hiệu, tối đa một lần mỗi giây → trang đang mở refetch qua BFF. Frame không mang dữ liệu (GL-ADR-055).

## 7. Góc nhìn triển khai

| Môi trường | Cách chạy | Ghi chú |
|---|---|---|
| Local (hiện tại) | `pnpm dev:up`: Compose (Postgres, Redis, Redis Cluster 6 node, redis-live, LocalStack, Traefik, ES, LiveKit, Egress, MediaMTX, HLS edge) và các tiến trình Go/Python trên host | `-WithObs` thêm Jaeger, Prometheus, Grafana |
| AWS dev | S3 (Terraform `live/dev`); Cognito đã xoá 2026-12-05 | Apply do chủ dự án chạy |
| Kubernetes | PLANNED (GL-ADR-004/005) | Chưa có chart |

Scale ngang đã thử ở local: Broadcast 2 replica (:8093/:8193) và live lane 2 node sau Traefik. Mọi trạng thái chia sẻ nằm trong Postgres hoặc Redis, không nằm trong process.

## 8. Khái niệm xuyên suốt

| Khái niệm | Cách làm | Tham chiếu |
|---|---|---|
| Xác thực | Access token RS256 do Identity cấp, mỗi service tự xác minh lại; refresh token xoay vòng; ticket WS dùng một lần | GL-ADR-065/025 |
| Phân quyền | Bit quyền 128 bit, Community đánh giá, cache có TTL; người không được xem nhận 404 | GL-ADR-002/010 |
| Idempotency | `Idempotency-Key` và unique key ở DB; sự kiện có inbox; saga theo id | GL-ADR-009 |
| Outbox | Ghi cùng transaction; relay có lease, backoff, dead letter; CloudEvents và trace | GL-ADR-049/051 |
| Saga | Orchestrator trong schema của service chủ; bước idempotent; bù trừ ngược | GL-ADR-054 |
| Resilience | Breaker cho client nội bộ, timeout, fail closed, hạ cấp có kiểm soát | [slo.md §4](slo.md#degradation) |
| Observability | slog JSON + trace_id, OTel, RED theo route, `/metrics` loopback | GL-ADR-049/050 |
| Đa ngôn ngữ | en/vi, kiểm parity trong test | `apps/web/src/i18n` |
| Bảo mật dữ liệu | Không log token, body hay email; chỉ lưu brand và 4 số cuối của thẻ | `docs/security` |

## 9. Quyết định kiến trúc

Xem [architecture-decisions.md](architecture-decisions.md). Các ADR gần nhất:
- 050: module dùng chung;
- 051: CloudEvents;
- 052: contract và fitness function;
- 053: Payment Service;
- 054: saga;
- 055: đẩy bảng xếp hạng;
- 056: báo cáo tin nhắn;
- 057: mua gói bằng Coin.

## 10. Yêu cầu chất lượng

SLO, luật cảnh báo và runbook ở [slo.md](slo.md). Một số kịch bản chất lượng tiêu biểu:

| Kịch bản | Phản ứng mong đợi | Kiểm chứng |
|---|---|---|
| Broadcast Control chết khi đang gửi quà | Commerce trả 503 trong vài ms (breaker), không treo | Unit test breaker, E2E |
| Request nạp Coin chết sau khi đã trả tiền | Callback của Payment khởi động saga, Coin vẫn được cộng | Integration `topup_test` |
| Cosmetics từ chối cấp gói đã thu Coin | Hoàn Coin bằng giao dịch đảo chiều, saga COMPENSATED | Integration `TestPackPurchases` |
| 4 lượt mua đồng thời vượt số dư | Đúng 1 lượt thành công, số dư ≥ 0 | Integration |
| Người chưa có quyền xem đọc báo cáo hoặc live của kênh | 404 | Integration và E2E |
| Redis của read model mất | Đọc thẳng Postgres, không có "hạng của tôi" | GL-ADR-047 |

## 11. Rủi ro và nợ kỹ thuật

Xem [risk-register.md](risk-register.md).

## 12. Thuật ngữ

| Thuật ngữ | Nghĩa |
|---|---|
| Coin / Flares | Credits giả lập trong ví (đơn vị sổ cái `FLARE_CREDIT`) |
| Glint | Bài đăng ngắn có media |
| Live lane | Phần WebSocket của Realtime dành cho GLITCH Live |
| Outbox / inbox | Bảng sự kiện ghi cùng transaction / bảng chống xử lý trùng ở consumer |
| Saga | Giao dịch nhiều bước giữa các service, có bù trừ |
| Pack | Gói cosmetic gồm nhiều item, có thể có giá |
