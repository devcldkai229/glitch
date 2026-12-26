# GLITCH — Architecture Decision Register (ADR Index)

> **Trạng thái:** Living decision register · **Cập nhật:** 2026-10-23 (GL-ADR-026).  
> Mục đích: khi Cursor gặp **mâu thuẫn giữa bản Word cũ và quyết định mới**, dùng bảng này để tìm đúng authority. `Accepted` là **chủ trương kiến trúc đã chọn**, không có nghĩa đã code/test/deploy.

## 0. Quy tắc xác định nguồn sự thật (precedence)

1. **Yêu cầu trực tiếp mới nhất của project owner** được ưu tiên, nhưng cần ghi lại thay đổi thành ADR/PR trước khi tạo breaking changes.
2. **Accepted ADR trong file này** ghi đè các mục **được nêu rõ là superseded** ở blueprint 2026-10-13; KHÔNG âm thầm sửa FR/invariants.
3. `GLITCH_02_Features_FR_NFR_Specification_VI.docx` (và bản Markdown trong `docs/GLITCH_02_*/`) là baseline **phạm vi nghiệp vụ và acceptance criteria**.
4. `GLITCH_03_Entities_Enums_Relationships_Indexing_Master_VI.docx` (và bản Markdown) là **schema design proposal/candidate**, KHÔNG phải physical DDL đã được phê duyệt.
5. `GLITCH_01_System_Design_Architecture_Blueprint_VI.docx` (và bản Markdown) là baseline nguyên lý và trade-offs.
6. **Code/repository thực tế** quyết định thứ gì **đã implement**; tài liệu chỉ quyết định target. Nếu xung đột không thể suy ra, yêu cầu xác nhận và mở ADR.

Mỗi ADR mới phải ghi: `ID`, `Status`, `Context`, `Decision`, `Alternatives`, `Consequences`, `Validation`, `Revisit trigger`, `Sources`, `Date`.

## 1. Decision Register

| ID | Status | Quyết định | Tác động |
|---|---|---|---|
| GL-ADR-001 | **Accepted — updated** | Go microservices tách Identity, Community, Messaging, Subscription; **không tạo `glitch-core`** | Supersedes `GLITCH_01` ADR/deployment baseline gộp 5 deployables ở phạm vi service composition |
| GL-ADR-002 | **Accepted** | Channel/Community RBAC, membership, roles, invites nằm **trong Community** giai đoạn đầu | Không split `access-service` nếu chưa chứng minh independent invariant/scale |
| GL-ADR-003 | **Accepted** | Monorepo; per-Go-service `go.mod`, independent CI/deployment | Không gộp business domain vào global shared module |
| GL-ADR-004 | **Accepted** | Local-first: Docker Compose + **Traefik**; Kubernetes lab: **Traefik + Gateway API + Helm** | Thay lựa chọn NGINX/Traefik trước đó bằng Traefik |
| GL-ADR-005 | **Accepted — updated** | Terraform cho AWS infrastructure; Kubernetes/Helm/GitOps cho K8s workloads; EKS là hướng lab/cloud **có điều kiện** | ECS-native deployment ở blueprint gốc không phải default của architecture mới; không triển khai hai platform mặc định |
| GL-ADR-006 | **Accepted** | **Không tự ý AWS apply/destroy hoặc hoạt động có thể tạo phí**, ở bất cứ environment nào | Explicit per-operation approval sau risk+cost review; IAM kỹ thuật là lớp bảo vệ thứ hai |
| GL-ADR-007 | **Accepted** | PostgreSQL source of truth, schema/credential ownership theo bounded context | Local có thể chung cluster, cấm cross-service joins/writes/FKs |
| GL-ADR-008 | **Accepted — override nguồn gốc** | On-prem search dùng **ELK (Elasticsearch/Logstash/Kibana)**, ES là projection | Không tự thay thành OpenSearch; pg FTS optional fallback, không mặc định primary |
| GL-ADR-009 | **Accepted** | Durable messaging: transaction commit+outbox before ACK, per-channel sequence, idempotent send | WS delivery best-effort + cursor/backfill; không tuyên bố exactly-once e2e |
| GL-ADR-010 | **Accepted** | Community là upstream authorization authority; Search/RAG final ACL recheck | AI/ES/cache không cấp quyền đọc private content |
| GL-ADR-011 | **Accepted** | Event-driven side effects qua outbox/inbox, local emulator rồi AWS SQS/EventBridge nếu duyệt | Kafka không phải default; có ADR nếu cần replay/partition log |
| GL-ADR-012 | **Accepted** | OME self-host một nguồn phát/nhiều viewers, media plane tách chat | Không Amazon IVS baseline; multiparty SFU là scope riêng |
| GL-ADR-013 | **Accepted** | AI moderation, permission-aware RAG, ML recommendation là 3 AI capabilities chính | AI được async/capped/fallback; agent actions có approval |
| GL-ADR-014 | **Accepted** | Observability từ đầu: OTel, metrics/logging/tracing, user-journey SLIs, OBSERVA integration | Không biến OBSERVA thành sync dependency của core messaging |
| GL-ADR-015 | **Accepted** | 50K HTTP RPS, 100K WS, 99.99% và p99 là **targets** chứ không phải đã đạt | Claims cần evidence từ representative load/fault tests |
| GL-ADR-016 | **Accepted** | Build/CI ngay; cloud CD chỉ khi vertical slice deployable + approval và budget | Không “push main = AWS apply” tự động |
| GL-ADR-017 | **Accepted** | Layout monorepo: `apps/`, `services/`, `deploy/local/`, `infra/terraform/`, `platform/kubernetes/`, `contracts/`, `docs/` | Closes P08; service folder = `services/identity` (không `iam`); không tạo thư mục rỗng |
| GL-ADR-018 | **Accepted** | Go toolchain: Go 1.24+, stdlib `net/http`, pgx/goose/UUIDv7 deferred until first DB feature; Cognito per ADR-019 | Scaffold services must match; CI uses `go-version-file` |
| GL-ADR-019 | **Superseded by GL-ADR-065** (provider) | AWS Cognito User Pools là identity provider duy nhất; không dùng Keycloak | Thay baseline Keycloak local → Cognito tương lai; không cấp phép tạo AWS resources hoặc chạy cloud integration tests |
| GL-ADR-020 | **Accepted** | Persistence: goose SQL = schema source of truth; GORM mapping/CRUD only (no AutoMigrate); pgx for hot-path native SQL; enums as `text + CHECK` | Closes deferred DB choices in ADR-018 for first entity PR |
| GL-ADR-021 | **Accepted** | Edge: Traefik file provider under `deploy/gateway/` + ForwardAuth JWT via `services/gateway-auth`; Community remains RBAC authority | Local fixture JWKS/JWT only for Compose/tests — not Cognito E2E |
| GL-ADR-022 | **Accepted — updated** | `live/dev` owns real AWS; isolated `live/local` owns disposable LocalStack SNS/SQS/S3 and contains no Cognito | Emulator state/resources never share ownership with AWS Cognito |
| GL-ADR-023 | **Superseded by GL-ADR-065** (pool deleted 2026-12-05) | `live/dev`: Cognito-first (`enable_cognito=true`); messaging/storage modules gated off by default; Google Hosted UI + email/password SRP | Apply needs explicit per-plan approval |
| GL-ADR-024 | **Accepted** | Onboarding Identity-owned: PATCH/me, interests, complete; DiceBear vs LocalStack `glitch-local-assets`; NextAuth Cognito PKCE after verify | No AWS S3; no Terraform apply in onboarding slice |
| GL-ADR-025 | **Accepted** | First-party Login UI + Identity `POST /auth/login` (`USER_PASSWORD_AUTH`) via NextAuth Credentials BFF; refresh never to browser | Cognito App Client flag PLAN_ONLY until apply approved |
| GL-ADR-028 | **Accepted** (2026-11-19, owner decision) | Payments: **PayOS** payment links (VietQR / bank app) are the real channel; prices are VND (PLUS 99.000 ₫, COMMUNITY_PRO 399.000 ₫/month). Cards are a **simulated vault**: validated locally (Luhn, expiry, CVC shape), only brand/last4/expiry/holder + an HMAC fingerprint are stored (never the number or CVC), and charges follow test-card rules (…0002 declined, …9995 insufficient funds). Every outcome goes through the one `Store.PaymentEvent` path with event_key = attempt id (applied once). PayOS webhooks are public and trusted only after the checksum signature verifies; the return page also polls the link so local dev works without a public webhook URL. `cmd/payos-mock` (loopback only) speaks the PayOS API for development | No card processor and no PCI scope: real card acquiring needs its own ADR (tokenisation by a PSP, never raw PANs here). Renewals charge the default saved card (worker). Real PayOS keys go only in local `.env` / a secret store |
| GL-ADR-027 | **Accepted** (2026-11-19) | Synchronous internal calls on per-request hot paths use gRPC (protobuf, HTTP/2, persistent connections): Community authz #57/#58/#64/#65 and Identity by-oidc + blocks/check. Contracts in `contracts/proto`, code generated per module by `tools/proto-gen.mjs` (buf + pinned plugins, committed). Auth = per-caller internal key in metadata `x-glitch-internal-key` (constant-time), empty server key refuses all; deadlines propagated; clients prefer gRPC when `*_GRPC_ADDR` is set and fall back to REST | REST `/internal/*` stays (fallback, tooling, BFF). Events stay on SNS/SQS (GL-ADR-011). Plaintext inside the service network like internal REST; TLS/mTLS is a deployment decision before any shared environment |
| GL-ADR-029 | **Accepted** (2026-11-22) | AI phase 1 = 3 Python services riêng: `services/search` (AI-2 Search & Ask), `services/qa` (AI-3 Q&A Agent), `services/catchup` (AI-5 Catch-up & Radio); mỗi service sở hữu schema/index riêng, dùng chung thư viện `libs/py/glitch_ai` (không phải service). Stack: FastAPI, asyncpg, goose SQL migrations, grpcio (contracts/proto), OTel GenAI. Thiết kế: [ai/](ai/) | Thay hàng `services/search` (Go) và `services/intelligence` (Python gộp) trong service-boundaries khi Accepted; RAG là pipeline tất định (không tool calling) |
| GL-ADR-030 | **Accepted** (2026-11-22) | Model access qua 3 port theo năng lực (`ChatModel`, `EmbeddingModel`, `SpeechSynthesizer`) với adapter **Ollama (mặc định dev)**, **AWS Bedrock**, **Meta Llama API** (chỉ chat — không có embedding), **Piper** (TTS local; Polly chưa có tiếng Việt) và Fake (test); định tuyến theo task profile + fallback chain + budget guard | Provider trả phí bị khoá bởi `AI_ALLOW_PAID_PROVIDERS=false` tới khi owner duyệt (GL-ADR-006); đổi embedding model = index mới + reindex |
| GL-ADR-031 | **Accepted** (2026-11-27) | Bạn bè do **Identity** sở hữu (`identity.friendships`, một dòng cho mỗi cặp không thứ tự); tin nhắn riêng **1-1** do **Messaging** sở hữu (`messaging.direct_conversations`, id = `channel_id` của tin; `messages.community_id` NULL). Người lạ nhắn được (trừ khi bị chặn hoặc `allow_dm=false`); không có nhóm chat riêng; DM không vào Search/AI | Messaging tự cấp quyền DM (không hỏi Community); consumer Search/AI phải bỏ qua tin có `community_id` NULL |
| GL-ADR-032 | **Accepted** (2026-11-27) | Kênh **Đàm thoại** (`channel_type=VOICE`) trong community, voice Phase 1: deployable mới **Media Control** (Go, :8087, schema `media`) giữ lease có fence, phiên phòng, roster; **LiveKit self-hosted** làm SFU; Traefik ForwardAuth trước `/rtc`; roster qua `rt:ch:{channel}` (`voice.state`) | Community thêm bit 25–30 và `channels.user_limit`; Realtime không đổi; camera/share màn hình để Phase 2 (bit `STREAM` đã có) |
| GL-ADR-033 | **Accepted** (2026-11-28) | Home & Discover "Living Social Universe": **module Discovery trong Community** (không thêm deployable). Hoạt động công khai đếm qua queue SQS riêng vào bucket theo giờ + HyperLogLog ẩn danh theo ngày; scorer 10 phút tính trending/rising/gem; Messaging `POST /v1/feed/channels`, Media occupancy/live; BFF `/api/bff/{home,discover}` ghép từng phần, chịu lỗi từng phần | `communities.primary_language`; Discover chỉ hiện tiêu đề thread của kênh khách xem được (không NSFW); không bao giờ quét tin khi mở trang |
| GL-ADR-034 | **Accepted** (2026-11-28) | Trang trí hồ sơ: deployable mới **Cosmetics** (Go, :8091, schema `cosmetics`) sở hữu catalog (revision bất biến), grant/inventory, loadout GLOBAL có version, Decorated set áp dụng nguyên khối, projection loadout công khai, và hai trigger hiệu ứng (xuất hiện trong community, tin nhắn đầu tiên trong kênh) qua Redis claim + Realtime. Artwork: sprite sheet PVFX Foundry CC0, nhập có kiểm checksum | Commerce/thanh toán chưa làm: giai đoạn ra mắt mọi vật phẩm là quà miễn phí (`LAUNCH_GIFT`); trigger không chặn gửi tin hay presence |
| GL-ADR-035 | **Accepted** (2026-11-28) | Designer Studio trong **Cosmetics** (không thêm deployable): role `designer` do Cosmetics sở hữu (`cosmetics.designers`, cấp bằng `pnpm cosmetics:designer`), thư viện asset (sprite sheet trên LocalStack S3 bucket `glitch-local-assets`, metadata + manifest khung trong Postgres), hiệu ứng/bộ sưu tập/gói do designer tạo với vị trí tuỳ chỉnh (`anchor` + `offset`) và giá niêm yết trên gói; phát hành nguyên khối | Mua bán chưa mở: gói có giá hiện “Sắp mở bán”, không claim được; asset trên LocalStack mất khi restart LocalStack (chủ dự án chọn S3) |
| GL-ADR-036 | **Accepted** (2026-11-28) | Hiệu ứng xuất hiện cao cấp và xuất hiện khi vào kênh thoại: render spec thêm `shake` (soft/strong) và `cinematic`, chỉ cho hiệu ứng xuất hiện LEGENDARY; `POST /v1/effects/voice-join` phát hiệu ứng xuất hiện khi Media xác nhận người dùng đang ở phòng thoại đó (route nội bộ mới `GET /internal/v1/voice/users/{id}`); mọi gói phải có hiệu ứng xuất hiện | Rung tắt được theo người xem và không bao giờ rung khi giảm chuyển động; không nháy sáng |
| GL-ADR-037 | **Accepted** (2026-11-28) | Scene layers cho Designer Studio: render spec thêm `scene` (≤16 lớp whitelist: sprite, glow, vignette, gradient, rays, sparkles, beam, ring; vị trí −1..2, kích thước, xoay, độ đậm, blend, hoạt cảnh, chuyển động A→B); item có thể chỉ gồm cảnh; độ lệch sprite chính ±1,5; lớp của khung hồ sơ vẽ được ngoài thẻ; studio kéo-thả có tay nắm A/B, xoá/hoàn tác | Chỉ dữ liệu whitelist (không URL/CSS/script); avatar, bảng tên, thẻ, khung thẻ nhận cảnh; xuất hiện và tin nhắn đầu tiên vẫn một sprite |
| GL-ADR-038 | **Accepted** (2026-11-29) | Publishing service (Go, :8092, schema `publishing`) sở hữu Glints: origin PERSONAL/COMMUNITY/CHANNEL bất biến, audience theo origin, media pipeline (quarantine → scan → transcode → READY), pin/feature, reactions, bookmarks, poll, comments; Community thêm bit 32 PUBLISH_GLINTS, 33 MANAGE_GLINTS | Comments thuộc Publishing (thread Messaging gắn channel); category là phép gộp, không phải origin; pin không mở rộng quyền xem |
| GL-ADR-039 | **Accepted** (2026-11-29) | Follow một chiều trong Identity (`user_follows`): tài khoản PRIVATE phải duyệt; block thắng (xoá cả hai chiều, mọi đọc lọc block); bộ đếm bằng trigger; internal `follows/check`, `following` | Không suy ra bạn bè từ follow; Following feed chỉ dùng edge ACCEPTED |
| GL-ADR-040 | **Accepted** (2026-11-29) | Broadcast Control (Go, :8093, schema `broadcast`) + đường video: stage = Media `BROADCAST_STAGE` (≤ 8), LiveKit Egress RoomComposite → RTMP → MediaMTX → LL-HLS (`hls.localhost`), LIVE chỉ sau manifest phát được đầu tiên, playback grant ngắn hạn qua callback auth của MediaMTX | Không đưa người xem vào phòng SFU; generation + fence cho encoder; local không giả lập CDN |
| GL-ADR-041 | **Accepted** (2026-11-29) | Live lane: cùng binary Realtime chạy `--mode=live` (:8095) với Redis riêng `redis-live`; chat có rate limit/slow mode, reaction và hiệu ứng quà gộp theo bucket 250 ms, số người xem gần đúng | Tách tài nguyên khỏi chat/voice; không có roster người xem; quà tài chính không bao giờ bị lấy mẫu |
| GL-ADR-042 | **Accepted** (2026-11-29) | Commerce (Go, :8094, schema `commerce`): Flares là **simulator** credits trên sổ cái kép bất biến (tổng delta = 0 kiểm khi COMMIT, entry không sửa/xoá, số dư user ≥ 0), gửi quà idempotent, hoàn bằng bút toán bù, trần chi tiêu, đối soát | Không tiền thật, không nạp, không rút, không trả creator; tiền thật cần review pháp lý riêng |
| GL-ADR-043 | **Accepted** (2026-12-01) | Nạp Coin (tên hiển thị của `FLARE_CREDIT`): gói cố định 380 đ/Coin; thẻ tín dụng **giả lập** (Luhn, CVC, tên, MM/YY; cộng ngay, chỉ lưu brand + 4 số cuối) hoặc PayOS (local = mock loopback; Commerce tự hỏi trạng thái, không tin URL trả về); nạp đầu +20% và 1 lượt tặng miễn phí quà chào mừng; quà chỉ có trên live dọc | Sửa một phần GL-ADR-042 ("không nạp"): vẫn không có tiền thật, không rút, không trả creator |
| GL-ADR-044 | **Accepted** (2026-12-01) | GLITCH Live phase 1: Live Discovery (BFF aggregate `discover`, ranking baseline on the web, categories on the topic taxonomy), live `topic_key`, discovery thumbnails grabbed by the Broadcast watcher (ffmpeg through the grant-checked origin, one row per live), adaptive watch page | No new service; one muted LL-HLS preview per page, never a WebRTC seat; ML ranking later behind the same seam |
| GL-ADR-045 | **Accepted** (2026-12-01) | GLITCH Live phase 2: Live Chat — the lane keeps the recent history (capped Redis list) and one pinned message, quotes replies from its own copy, stamps the author's stage role from the ticket; the stage pins | No viewer roster (GL-ADR-041 stands): "chatting now" is built from chat; no chat persistence beyond 12 h |
| GL-ADR-046 | **Accepted** (2026-12-01) | Live engagement in Commerce: one gift goal per live (host only, progress = committed gift Coins since it started), top supporters per live, daily / weekly leaderboards (Vietnam calendar) of creators and supporters, all from `gift_sends`; goal changes reach the lane as a frame | No stored counters yet: aggregate queries on covering indexes + 30 s cache; rollups when volume needs them |
| GL-ADR-047 | **Accepted** (2026-12-01) | Leaderboards made whole: day / week / month / all time, a Redis sorted-set read model rebuilt from `gift_sends` (Postgres stays the truth), the caller's place and place changes, closed windows' top 3 recorded once with Coin rewards (double-entry `LEADERBOARD_REWARD`), Hall of Fame and titles | Read model capped at 10 000 places; all-time rebuild is a full aggregate (rollup table when volume needs it); the standalone page refreshes every 5 s rather than over a socket |
| GL-ADR-048 | **Accepted** (2026-12-01) | Live moderation completed: hosts appoint moderators (role MODERATOR in Broadcast, in the lane ticket, applied to open sockets at once); host, co-hosts and moderators delete messages in the lane (deleted ids kept beside the history, never replayed or quoted); a panel API lists active chat bans, timeouts and removals with lift; timeouts reach the muted viewer live | Message deletion is a lane action without a Broadcast audit row (the lane is a delivery boundary, chat is ephemeral 12 h history) |
| GL-ADR-049 | **Accepted** (2026-12-01) | Observability and resilience baseline: shared `internal/platform/obs` (slog JSON logs with trace ids, OpenTelemetry traces over OTLP, Prometheus RED metrics on a loopback port, traced HTTP clients, circuit breakers), outbox dead letters with replay, SLOs with burn-rate alerts, local Jaeger + Prometheus + Grafana (compose profile `obs`) | Rolled out to Commerce and Broadcast first; other services, BFF trace start, outbox trace propagation and DB spans are next (docs/architecture/slo.md §6) |
| GL-ADR-050 | **Accepted** (2026-12-02) | Shared Go module `libs/go/platform` (`obs`, `events`, `saga`): technical infrastructure only, no domain; services use it through a local `replace`; Nx project `go-platform` is an implicit dependency of every Go service | Replaces the `internal/platform/obs` copies of GL-ADR-049; one fix, CI re-runs every service |
| GL-ADR-051 | **Accepted** (2026-12-02) | Outbox events are CloudEvents 1.0 (binary mode on SNS/SQS attributes, structured mode over HTTP) carrying the `traceparent` stored on the outbox row; relays and consumers continue the trace | One trace from the request through outbox, SNS/SQS and the consumer |
| GL-ADR-052 | **Accepted** (2026-12-02) | Contracts are checked code: OpenAPI for public routes, AsyncAPI for events; `tools/contracts-check.mjs` and the `tools/arch-check.mjs` fitness functions run in CI | Contract drift or a boundary violation fails CI |
| GL-ADR-053 | **Accepted** (2026-12-02) | Payment Service (Go, :8096, schema `payment`) is the only place money is collected: payment intents idempotent on `(owner, owner_ref)`, simulated card, PayOS; outcomes reach the owner through outbox → CloudEvent callback | Commerce no longer holds a PayOS client or card checks; Subscription moves in phase 2 |
| GL-ADR-054 | **Accepted** (2026-12-02) | Durable saga orchestration (`libs/go/platform/saga`): state in the owner's schema, leases with `FOR UPDATE SKIP LOCKED`, steps Done/Wait/Retry/Fail, reverse compensation; first saga is the Coin top-up `topup.v1` | No "paid but never credited" order is left behind |
| GL-ADR-055 | **Accepted** (2026-12-02) | Leaderboard push: Commerce's relay publishes a data-free hint on `rt:live:board` (redis-live) after it marks the boards stale; the live lane's `GET /live/board` socket (no ticket, origin allowlist, ≤ 10 000 per node) coalesces hints to one per second; open leaderboard pages refetch through the BFF | Gifts show on open leaderboards in ~2 s instead of 5–60 s of polling |
| GL-ADR-056 | **Accepted** (2026-12-02) | Message reports in Messaging (`messaging.message_reports`, migration 00019): members report others' messages in community channels once each (8 reasons, OTHER needs a note, 20/h); the moderation queue of a community shows only channels where Community grants the caller MANAGE_MESSAGES, grouped per message; one decision (dismiss, or the normal moderator delete) closes every open report of the message; reporters are never exposed | Replaces the "Reporting is coming soon" menu item; web report dialog + Settings → Moderation queue |
| GL-ADR-057 | **Accepted** (2026-12-02) | Cosmetic packs bought with Coins: Cosmetics owns the pack and its list price (Coin price = VND / 380, USD at 25,000 đ, rounded up) and grants by order (`source_type ORDER`, idempotent); Commerce owns the order (`pack_orders`, migration 00010) and runs saga `packbuy.v1`: debit buyer → `SALES_SINK` (compensate: reversing PACK_REFUND), grant through Cosmetics' internal API, complete | Replaces "Coming soon" on priced packs in the Shop and Studio |
| GL-ADR-058 | **Accepted** (2026-12-02) | Payment reliability: a provider call that may have happened is never taken as failed (link `UNKNOWN` → reconciler asks PayOS by the deterministic order code); owner cancel always succeeds locally and stays scheduled; "provider truth wins" (CANCELLED/EXPIRED → SUCCEEDED, `late`) and the owner refunds late money (sagas `payrefund.v1`); refunds are records (`payment.refunds`, idempotent per key, one live per intent, retried, FAILED → `payment.refund_failed`); signed webhook inbox (`payment.provider_events`, 200 at once, worker applies, amount checked); history (`intent_transitions`), PSP call log (`provider_calls`); events on two outbox channels (owner callback, event bus → Notification `PAYMENT`); the saga engine compensates the failing step and has `RetryForever` steps | No "charged but neither credited nor refunded" path; a slow or absent PSP degrades, never double-charges |
| GL-ADR-059 | **Accepted** (2026-12-02) | Subscription pays invoices through the Payment Service (phase 2 of 053): saga `invoicepay.v1` (create_intent → await_payment → apply_invoice, one transaction under the subscription and invoice locks; an invoice already paid refunds the newcomer); the card vault moves to Payment (`payment.payment_methods`); Subscription authorises and proxies, holds no card data and no PayOS client; Payment calls back with `SUBSCRIPTION_PAYMENT_EVENTS_KEY` | One place collects money; an invoice is paid at most once (R-10 closed) |
| GL-ADR-060 | **Accepted** (2026-12-02) | Alerts reach people: Alertmanager routes `page` (at once, hourly) and `ticket` (grouped 5 min, every 4 h) to Slack; the Incoming Webhook URL is read from an untracked file (`api_url_file`), never committed; payment rules in `rules/payment.yml` (forged webhooks ≥ 5 / 5 min, amount mismatch, failure spike, PSP down, unresolved reconciliation, FAILED refunds, unrefunded late money, STUCK saga steps) | R-06 closed for local; on-call rotation still needs a real environment |
| GL-ADR-061 | **Accepted** (2026-12-02) | Observability system: one OTel Collector gateway (persistent queues, memory limiter, second redaction net) in front of Jaeger and a new Loki (logs); logging contract with in-process redaction and request/correlation/causation ids carried as baggage; gRPC interceptors; exemplars; business-flow saga gauges; alert contract (priority P0–P3, channel, owner, impact, dashboard, logs, traces, runbook) routed to six Slack receivers with P0/P1 copied to #alert-critical, inhibition, missing-data alerts, an always-firing Watchdog and an external watchdog; verification suite `tools/obs-verify.py` | Supersedes the page/ticket routing of 060; Tempo, Elastic logs, Python spans, a central audit store and paging stay PLANNED |
| GL-ADR-062 | **Accepted** (2026-12-03) | AI-10 Interpreter is its own Python service (`services/interpreter`, owner decision 2026-12-03: one service per AI use case, AI-11 Voice Memory separate). Message translation into the reader's profile language (vi/en), authorized by Messaging with the reader's own token; live voice captions + per-listener translation with all-participant consent (any decline/withdraw ends, a newcomer pauses with a new capture epoch), hidden subscribe-only LiveKit capture minted by Media, local faster-whisper + Ollama only, transient captions (Redis Streams, no transcript stored), read aloud in the browser | Stages E/F of the AI-10 design (livestream HLS captions, server TTS) stay PLANNED |
| GL-ADR-063 | **Accepted** (2026-12-03) | AI providers are routed per use case. In the dev phase every LLM use case calls the **Meta Model API** first (`api.meta.ai/v1`, `muse-spark-1.3`, reasoning effort and budget per profile, strict JSON schema) with local Ollama as the fallback; speech-to-text is Meta `muse-voice-transcribe-1.0` first, local faster-whisper second (breaker-guarded). Paid providers run only with `AI_ALLOW_PAID_PROVIDERS=true` and `META_API_KEY` (one key per service, in its untracked `.env`). Embeddings stay local (`bge-m3`: Meta has none); read-aloud stays in the browser (Meta has no TTS). Consent copy discloses the external processor (Interpreter policy v2) | Amends GL-ADR-062 ("local only") and GL-ADR-030 for chat/STT; at deploy each use case moves to Bedrock AgentCore or a local model, decided per use case |
| GL-ADR-064 | **Accepted** (2026-12-03) | AI-11 Voice Memory is its own Python service (`services/voice-memory`, api 8098 / metrics 9198, worker 9298, schema `voice_memory`): consented meeting notes for voice channels. All-participant consent (purpose `MEETING_NOTES`, separate from AI-10 captions), fenced worker lease, transcript stored 30 days; 5-minute windows where the model proposes candidates with segment evidence, evidence is checked in code and a deterministic reducer decides (supersede keeps history, silence is never agreement); final report READY/PARTIAL with coverage and gaps; presence-scoped reading until a manager publishes to the channel; private Ask/Catch-up with cited answers (optional chat knowledge through Search with the reader's ACL); confirm/reject with expected version; outbox events (ids only) → Notification `MEETING_NOTES`; async purge on delete | Lens (AI-9) is only a seam through Search; a channel running AI-10 and AI-11 transcribes twice (V1); `report.published` notifies nobody yet: channel-wide fanout, like `@everyone`, waits for Notification phase N3 |
| GL-ADR-065 | **Accepted** (2026-12-05) | AWS Cognito is retired: Identity (Go) is the token issuer. Accounts in `identity.auth_accounts` (argon2id, email codes, lockout), RS256 access tokens (15 min, `token_use=access`, `client_id`, `auth_time`) published at `/.well-known/jwks.json`, opaque rotated refresh tokens (SHA-256 stored, reuse revokes the family), Google sign-in in Go (code + PKCE + nonce, one-time login code bound to the browser by the BFF). Services verify with `AUTH_ISSUER`/`AUTH_CLIENT_ID`/`JWKS_URL`; accounts migrated from Cognito keep their sub as account id, so stable user ids do not change | Supersedes the provider parts of GL-ADR-019/021/023 (Cognito); the 49.5K demo accounts created on Cognito Lite were billed as MAU. Removing the pool is owner-run (two Terraform applies) |
| GL-ADR-066 | **Accepted** (2026-12-07, by the owner) | AI-9 Lens as its own Python service (`services/lens`, api 8100 / metrics 9195, worker 9295, schema `lens`; port corrected 2026-12-07, 8095 is the live lane). Opt-in per channel (`MANAGE_CHANNELS`). Sources: attachments of that channel, GitHub repos connected **to that channel** by a user with a valid sharing right on GitHub, and public URLs. Search stays the only retrieval index (`glitch-lens-chunks`). Private data runs on local models only unless the channel grants cloud separately. Each AI workload has a hard budget | Built on the owner's answers to Q1–Q8 (2026-12-07); phases A–D. No new bucket; the parse role holds no GitHub credentials. Detail: §3.48 |
| GL-ADR-067 | **Accepted** (2026-12-10, owner) | Lens retrieval becomes hybrid: Lens chunks carry a `bge-m3` dense vector (local Ollama, the model Search already uses for messages) in a model-named field added in place (`emb_bge_m3_1024`, addendum), embedded by the Search lens indexer with a backfill loop; an ask fuses BM25 and kNN with RRF (k=60) and falls back to BM25 when embeddings are down (`search_lens_retrieval_total{mode}`). A reranker is a separate later step, only if the eval shows a gain | IMPLEMENTED 2026-12-10. `lens-eval-v1` hit@5: 0.76 → 1.00 (cross-language 0.33 → 1.00). Kill switch `LENS_HYBRID=off`. No paid API, no AWS: cost is local GPU time and Elasticsearch disk. Detail: §3.49 |
| GL-ADR-068 | **Proposed** (2026-12-10) | Platform Operations Center: staff identity is a separate realm inside Identity (own tables, issuer `…/ops`, signing key, internal-only JWKS; no Cognito, owner decision D1), mandatory MFA (TOTP, then WebAuthn), server-side ops sessions and 5-minute ops tokens (`token_use=ops_access`, `aud=glitch-ops`), introspection for every write; platform RBAC with 8 roles from `contracts/ops/permissions.yaml` (PLATFORM_ADMIN governs access, holds no domain rights); each service owns its `/ops/v1` routes and enforces them; operator audit in the owner's schema, same transaction, 365 days; four-eyes approvals for T3; case-scoped break-glass; no impersonation, SQL or infrastructure access; `apps/ops` as a separate Next.js deployable. Detail: [ops/ops-center-master-design.md](ops/ops-center-master-design.md) |
| GL-ADR-069 | **Proposed** (2026-12-18) | GLITCH Mobile (`apps/mobile`, React Native + Expo, Android first) is another client of the `apps/web` BFF: it carries the same encrypted NextAuth session (JWE) in Keychain/Keystore and sends it as `X-Glitch-Mobile-Session`; Next middleware turns it into the session cookie, so every BFF route works unchanged and the app never reads a refresh token. `/api/mobile/session*` routes sign in, refresh, exchange a one-time Google code and sign out. Push: Notification keeps devices and a push queue written in the inbox transaction; a worker sends through Expo Push with generic text, never message content. Shared TypeScript in `libs/ts/client`. Animated SVGA effects deferred. Detail: [mobile/mobile-client.md](mobile/mobile-client.md) |
| GL-ADR-070 | **Proposed** (2026-12-26) | AI Moderation (AI-1, text): new deployable `services/moderation` (Python, :8101, schema `moderation`) judges channel messages **after** they are sent, in three steps: the community's own lists and flood limits, a bge-m3 classifier, a local model for doubtful cases. Off by default per community; `FLAG` or `AUTO_HIDE`; hiding needs the community's own list or two models agreeing. Messaging stays the owner of the report queue, the hidden state and appeals. Never direct messages, never a ban, never a paid or remote model. Detail: [ai/ai-moderation-service.md](ai/ai-moderation-service.md) |
| GL-ADR-026 | **Accepted** | Next.js `apps/web` is the BFF: aggregate + parallel upstream calls + shaping + timeouts; Suspense streaming; TanStack Query client cache | No separate `bff` service; UI cache never authority for permissions |

### Clarification — Status `Accepted`

`Accepted` chỉ có nghĩa **đã chọn để làm**, không bảo đảm khả thi ở mức tải mục tiêu. Khi benchmark/failure test bác bỏ giả thuyết, mở ADR sửa đổi; lưu lại kết quả và trade-offs.

## 2. Các quyết định quan trọng đã thay đổi so với file Word gốc

### 2.1 Từ `glitch-core` sang microservices độc lập (GL-ADR-001)

- **Context:** Blueprint cũ đề xuất `glitch-core` chứa Identity + Community/Access + Subscription để giảm overhead ở v1.
- **Decision mới:** Identity, Community và Subscription tách theo ownership/deployable; Messaging, Realtime giữ riêng. Community vẫn xử lý channel/RBAC để bảo vệ local transaction invariants.
- **Trade-off:** thêm service networking/CI/operations/distributed failure. Tránh overengineering bằng vertical slices và không tạo 13 service skeleton một lần.
- **Validation:** auth/permission contract tests, per-service migrations, independent builds/deploys và fault injection.

### 2.2 Kubernetes/Helm/Traefik (GL-ADR-004/005)

- **Local Compose:** Traefik routes theo Docker labels/file provider, tùy cấu hình thực tế.
- **Kubernetes lab:** kind/k3d → Helm chart(s) → Traefik Controller + Gateway API (`Gateway`, `HTTPRoute`) → workload Services/Pods.
- **AWS (nếu duyệt):** Terraform tạo AWS network, IAM, EKS, ECR, RDS v.v.; Helm/Argo CD sở hữu Kubernetes application releases. Không để Terraform `helm_release` và Argo CD đồng thời quản cùng object.
- **Trade-off:** EKS có recurring control-plane, compute, data transfer, log, NAT/ALB costs; phải trình bày forecast trước. AWS LB và Traefik cùng tồn tại chỉ khi có lý do networking/routing rõ ràng.
- **Validation:** `helm lint/template`, Gateway/HTTPRoute tests, kind/k3d smoke, policy checks, không yêu cầu AWS để hoàn thành lab.

### 2.3 AWS approval = hành vi có thể kiểm chứng (GL-ADR-006)

**Default mode: `LOCAL_ONLY / PLAN_ONLY`.** Không suy ra “user đã đồng ý chi AWS” từ việc họ yêu cầu tạo Terraform, Helm chart hay GitHub Actions.

Trước một thay đổi AWS, agent phải có **approval artifact** với:

| Thành phần | Phải nêu rõ |
|---|---|
| Scope | AWS account, region, environment, stack/state root |
| Resource change | `create`, `update`, `replace`, `delete`, phụ thuộc ngầm |
| Cost | initial, recurring monthly, burst/network/data-egress, teardown costs; assumptions và nguồn giá phải cập nhật |
| Security | IAM trust/least privilege, SG/network exposure, KMS/secrets/state access |
| State & rollback | reviewed plan artifact, locks, backup, restore/rollback limitations |
| Gate | chủ dự án phê duyệt **chính thao tác đó** trước apply; destructive actions có xác nhận riêng |

- `terraform plan` **không tự tạo resources**, nhưng có thể cần cloud access, refresh state và gây hoạt động API; không xem `plan` là bằng chứng chi phí hay an toàn tuyệt đối.
- `terraform test` với real-provider `command = apply` **có thể tạo AWS resources**. `helm test`/K8s tests cũng có thể tạo workload trên cluster có phí. Phân loại trước.
- `AWS Budgets` / alerts **không** giới hạn chi tiêu tuyệt đối. Phải dùng IAM, account governance, restrictions và monitoring.
- Không để workflow `push main` ngầm `terraform apply`, `eksctl create`, `helm install` lên EKS.
- **Không có ngoại lệ dev:** dev AWS cũng tính phí.

## 3. Proposed / Open Decisions — CHƯA được tự ý chốt

| ID | Status | Câu hỏi chưa có quyết định cuối | Tác động |
|---|---|---|---|
| GL-ADR-P01 | **Open** | Người mới join private channel xem history từ lúc join hay từ khi tạo? | Historical ACL, RAG, indexing |
| GL-ADR-P02 | **Open** | Subscription/entitlement theo user, owner hay shared community pool? | Quota ledger, billing invariants |
| GL-ADR-P03 | **Open** (đề xuất cho kiểm duyệt: GL-ADR-070) | AI moderation bắt buộc mức safety nào, opt-in nào? RAG consent theo user/channel/server? | Legal/privacy model |
| GL-ADR-P04 | **Open** | OME một publisher có đáp ứng UX cần có? Có cần interactive multi-party SFU? | Media topology/cost |
| GL-ADR-P05 | **Open** | Max tenants/members, hot-channel writes/s, location/payload/traffic mix? | Capacity, sharding decisions |
| GL-ADR-P06 | **Open** | Single-region availability/DR hay cross-region? RTO/RPO nào chấp nhận? | Chi phí RDS/backup/network |
| GL-ADR-P07 | **Open** | AI/recording retention, user deletion/legal hold, data locality và consent? | DB schema & pipeline |
| GL-ADR-P08 | **Closed → GL-ADR-017** | Layout: `apps/`, `infra/terraform/`, `platform/kubernetes/`, `services/identity` | Đã chốt 2026-10-19 |
| GL-ADR-P09 | **Open** | K8s operator ownership: Helm CLI trước, Argo CD sau hay Argo CD từ giai đoạn lab? | Tránh double ownership |
| GL-ADR-P10 | **Open** | SQS emulator và event consumer delivery choice; policy snapshot TTL/revocation upper bound | Integrations, consistency, security |

Các câu hỏi gốc lấy từ *Open Design Questions* (Architecture) và *Decision Register* (FR/NFR). P08–P10 là **câu hỏi kỹ thuật bổ sung do kiến trúc cập nhật**; chưa được xác nhận là product requirements.

## 3.1 GL-ADR-017 — Repository layout (Accepted)

- **Status:** Accepted
- **Date:** 2026-10-19
- **Context:** Repo từng có `app/`, `infrastructure/`, `services/iam` trống, trong khi docs/skills/AWS rule dùng `apps/`, `infra/terraform/`, `platform/kubernetes/`, `services/identity`. P08 mở.
- **Decision:** Chuẩn hóa theo target documented:
  - `apps/web` — Next.js frontend
  - `services/<name>` — deployable độc lập; Identity = `services/identity`
  - `deploy/local` — Compose + Traefik local
  - `infra/terraform` — AWS IaC (tạo khi có HCL thật)
  - `platform/kubernetes` — Helm / Gateway API (tạo khi có chart thật)
  - `contracts/` — OpenAPI/AsyncAPI khi có
  - Không giữ thư mục service rỗng; không tạo `infra/` / `platform/` trước file đầu tiên
- **Alternatives considered:** Giữ `app/` + `infrastructure/` + `services/iam` (lệch rules/skills); mixed rename chỉ Identity (vẫn lệch CI/docs).
- **Consequences:** Một lần `git mv` + cập nhật docs/CI; agent và humans dùng cùng path.
- **Validation:** README + rules + CI paths trỏ `apps/web`; không còn `app/web`, `infrastructure/`, `services/iam` trong tree.
- **Revisit trigger:** Monorepo split hoặc package manager workspace root thay đổi.
- **Sources:** Owner decision 2026-10-19; closes P08.
- **Supersedes:** Informal layout notes in service-boundaries §8 prior snapshot.

## 3.2 GL-ADR-018 — Go toolchain baseline (Accepted)

- **Status:** Accepted
- **Date:** 2026-10-19
- **Context:** Scaffold Go services cần pin toolchain trước khi thêm domain code và migrations.
- **Decision (Candidate A):**

  | Concern | Choice | Notes |
  |---|---|---|
  | Go | `go 1.24+` in each service `go.mod` | Core entity services currently pin `go 1.25` (testcontainers); CI/`go-version-file`; local toolchain may be newer |
  | Router | stdlib `net/http` ServeMux | No chi until middleware needs justify |
  | DB driver | `jackc/pgx/v5` when first DB feature | Not in scaffold |
  | SQL | Hand-written in repositories | sqlc optional later |
  | Migrations | goose when first migration | Not in scaffold |
  | IDs | UUIDv7 preferred when introducing IDs | Not in scaffold |
  | Postgres image | `postgres:16` (pin digest in Compose) | Compose not in this change |
  | Authentication | AWS Cognito User Pools (GL-ADR-019) | Offline JWT fixtures only in tests |
  | Traefik | v3 pin in Compose later | Compose labels / file provider |

- **Alternatives considered:** go-chi (deferred); Keycloak local image (rejected by ADR-019).
- **Consequences:** All new Go services start with stdlib HTTP and independent `go.mod`; add pgx/goose only with a real schema PR.
- **Validation:** `services/*/go.mod` declare `go 1.24`; CI matrix builds and tests scaffolds.
- **Revisit trigger:** Security CVE, upstream EOL, or measured productivity/perf evidence.
- **Sources:** Owner-approved scaffold plan; GL-ADR-001/003/007/019.
- **Supersedes:** Proposed status of this ADR.

## 3.3 GL-ADR-019 — AWS Cognito là identity provider duy nhất (Accepted)

- **Status:** Accepted — lựa chọn provider, chưa phải bằng chứng đã tích hợp.
- **Date:** 2026-10-19
- **Context:** Owner xác nhận chỉ dùng AWS Cognito, không dùng Keycloak. Các hướng dẫn trước đây về Keycloak local và migration sang Cognito không còn phù hợp.
- **Decision:** AWS Cognito User Pools cung cấp authentication qua OIDC Authorization Code + PKCE. Identity sở hữu profile và ánh xạ `(issuer, subject)` sang GLITCH user ID; Community tiếp tục sở hữu channels/membership/RBAC. Không dùng Cognito groups thay thế Community policy.
- **Local-first:** ứng dụng và dữ liệu phát triển local; JWT/JWKS fixtures chỉ phục vụ unit/contract tests cô lập, không phải IdP thay thế hoặc đường đăng nhập ứng dụng. Runtime không được tin test issuer/keys. Đăng nhập thật cần network và Cognito environment được phê duyệt riêng; khi chưa có thì ghi integration chưa kiểm chứng, không bật auth bypass.
- **Alternatives considered:** Keycloak local rồi chuyển Cognito (owner loại bỏ); tạo local IdP/emulator mới (thêm công nghệ và không chứng minh Cognito semantics).
- **Consequences:** giảm việc duy trì hai provider; login/refresh thật phụ thuộc AWS và network ngay cả khi app chạy local. Cần review chi phí, user data, callback/logout URLs và secret handling trước kết nối. Không ngầm tạo User Pool, App Client, domain, test users hoặc kích hoạt dịch vụ trả phí.
- **Validation:** docs/rules/skills thống nhất provider; offline tests về signature/claims/key rotation được tách khỏi Cognito E2E. E2E login/refresh/logout chỉ được công bố đạt sau kiểm thử thật có approval. Xem [Design review](../database/design-review.md) cho token contract và các quyết định còn mở.
- **Revisit trigger:** owner thay đổi yêu cầu provider, hoặc evidence về chi phí/availability yêu cầu ADR mới.
- **Sources:** yêu cầu trực tiếp của owner ngày 2026-10-19: “không dùng keycloak ... chỉ dùng aws cognito”; FR-001/004/006.
- **Supersedes:** các hướng dẫn Keycloak local/Cognito optional trong README, system overview, Word-derived Markdown 01–04 và Cursor guidance; dòng Keycloak image của ADR-018. Các phần khác của ADR-018 vẫn **Proposed**; AWS approval gate GL-ADR-006 giữ nguyên.
- **Rollback / migration:** chưa có provider integration hay dữ liệu IdP đã triển khai được xác nhận trong repository. Không có migration runtime trong thay đổi tài liệu này; đổi provider về sau cần ADR và kế hoạch identity mapping riêng.

## 3.4 GL-ADR-020 — Persistence stack (goose + GORM + pgx)

- **Status:** Accepted
- **Date:** 2026-10-19
- **Context:** First physical schema for Identity, Community, Messaging, Subscription, Notification. ADR-018 deferred pgx/goose/UUIDv7 until first DB feature; entity mapping and high-throughput native queries need an explicit split of responsibilities.
- **Decision:**
  - **goose** embedded SQL migrations under `services/<name>/migrations/` are the **only** schema authority. Version table lives in the owning schema (`<schema>.goose_db_version`).
  - **GORM** maps structs ↔ rows for CRUD and simple queries. **AutoMigrate is forbidden** in runtime and tests that claim production schema parity.
  - **pgx/v5** (`pgxpool`) is the connection pool; GORM uses `stdlib.OpenDBFromPool`. Hot paths (sequence allocation, outbox `FOR UPDATE SKIP LOCKED`, keyset history, guarded counters) use parameterized SQL via pgx.
  - Enums are stored as **`text` + `CHECK`**, not PostgreSQL `CREATE TYPE ... AS ENUM`, so value additions stay expand/contract-friendly and GORM maps to Go string types.
  - Business IDs are **UUIDv7 generated in the application** (`google/uuid` NewV7); PostgreSQL 16 has no built-in `uuidv7()`.
  - Domain packages stay free of GORM tags; adapters own `models/` + mappers.
- **Alternatives considered:** GORM AutoMigrate as schema source (rejected: cannot express partial unique, `NULLS NOT DISTINCT`, composite tenant FKs, or expand/contract safely); sqlc-only (deferred: optional later for typed query codegen); native PG ENUM (rejected: painful ALTER under deploy).
- **Consequences:** Each service carries goose + GORM + pgx deps; dual API surface must stay consistent with migrations; repository code must not invent columns outside goose.
- **Validation:** Integration tests run goose up/down/up against PostgreSQL 16 (testcontainers when Docker available); constraint tests assert catalogue invariants; GORM CRUD round-trip for one aggregate per schema.
- **Revisit trigger:** Measured need for sqlc; PostgreSQL version upgrade enabling native uuidv7; evidence that GORM overhead blocks messaging write SLO.
- **Sources:** Owner-approved entity plan 2026-10-19; GL-ADR-007/009/018; GLITCH_03 catalogue; glitch-database-design skill.
- **Supersedes:** ADR-018 deferred rows for “DB driver / SQL / Migrations / IDs” as applied to the five core write services.

## 3.5 GL-ADR-021 — Traefik edge + ForwardAuth JWT

- **Status:** Accepted
- **Date:** 2026-10-20
- **Context:** Local Compose needed a single HTTP/WS edge for six Go APIs with Cognito-compatible access-token verification before RBAC. Traefik cannot natively validate Cognito JWTs; Docker labels alone would scatter routing ownership.
- **Decision:**
  - All Traefik static/dynamic config lives under **`deploy/gateway/`** (file provider owns routes). Compose mounts that directory; do not put path rules under `deploy/docker/traefik/`.
  - **`services/gateway-auth`** implements ForwardAuth: verify Bearer JWT (JWKS, issuer, `client_id`/`token_use`, expiry, RS256 allowlist). Success sets `X-Glitch-Subject`, `X-Glitch-Issuer`, `X-Glitch-Token-Use` for upstream. Failure is `401`. No production auth bypass.
  - Host `api.localhost` with PathPrefix per service (`/identity`, …) and stripPrefix; public `…/health` without ForwardAuth; WebSocket handshake on `/realtime/ws` uses the same auth middleware.
  - **Community remains the RBAC / ACL authority.** Edge auth establishes actor identity only.
  - **`AUTH_MODE=fixture`** embeds offline JWKS/JWT for local Compose and unit tests — aligned with GL-ADR-019 local-first fixtures, **not** Cognito E2E or a substitute IdP.
- **Alternatives considered:** Traefik JWT middleware plugins (ecosystem/version risk); per-service JWT verify without edge (duplication, inconsistent 401); Keycloak/local IdP (rejected by ADR-019).
- **Consequences:** One more deployable (`gateway-auth`); upstreams must not trust client `user_id`; Cognito `jwks` mode still needs approved AWS/network before claiming E2E.
- **Validation:** `go test` on gateway-auth (valid/expired/`alg=none`/wrong issuer/audience); Compose smoke: public health `200`, protected path without Bearer `401`, fixture Bearer accepted by ForwardAuth.
- **Revisit trigger:** Move to Kubernetes Gateway API / Traefik CRDs; split auth into shared library; evidence that ForwardAuth latency breaks SLO.
- **Sources:** Owner-approved Traefik gateway plan; GL-ADR-004/019; security-standards (actor from verified context).
- **Supersedes:** Informal “labels-only Traefik” notes in early `deploy/docker` docs for API path ownership.

## 3.6 GL-ADR-022 — Separate real AWS and LocalStack ownership

- **Status:** Accepted — updated 2026-10-22
- **Date:** 2026-10-22
- **Context:** Cognito now exists in real AWS, while local development needs inspectable SNS/SQS/S3 resources without enabling their real-AWS feature flags or emulating identity.
- **Decision:**
  - `infra/terraform/live/dev` is the sole **real AWS** root. Its provider uses `profile` + `allowed_account_ids`; it has no LocalStack endpoints. Cognito was removed (GL-ADR-065); real SNS/SQS/S3 flags stay off by default.
  - `infra/terraform/live/local` is an isolated LocalStack root. It reuses the `messaging` and `storage` modules to create SNS/SQS/DLQs/subscriptions and S3 buckets at `localhost:4566`.
  - `live/local` contains no Cognito module, variable or endpoint. LocalStack Compose enables only `sns,sqs,s3`; authentication continues against the real Cognito issuer/JWKS.
  - Real and emulated resources use separate provider configurations and state files. A single Terraform state must never mix both environments.
  - `live/dev` uses the local backend under `%USERPROFILE%\.glitch\tfstate\dev\` (path via `tf-dev.ps1`). `live/local` keeps disposable, Git-ignored state in its own root.
  - Compose init does not create resources imperatively; Terraform is the idempotent owner for local resources.
- **Alternatives considered:** Route selected modules from the `live/dev` state to LocalStack (rejected because it mixes real and disposable ownership); shell `awslocal create-*` bootstrap (rejected because it duplicates module definitions); Cognito on LocalStack Community (unsupported and explicitly excluded).
- **Consequences:** Local resources can be recreated without AWS cost and inspected through Commander. Developers must run `terraform apply` in `live/local` after resetting the LocalStack volume. Real SNS/SQS/S3 still require their own approved `live/dev` plan.
- **Validation:** CI runs `fmt`/`validate` for both roots, asserts `live/dev` has no LocalStack provider settings and asserts `live/local` has no Cognito references. Local smoke lists one topic, eight queues, subscriptions and two buckets.
- **Revisit trigger:** Shared remote state; staging/prod roots.
- **Sources:** Owner Cognito-first plan 2026-10-20; owner LocalStack SNS/SQS/S3 decision 2026-10-22; GL-ADR-005/006/011/019/023.
- **Supersedes:** The 2026-10-20 statement that `live/local` was removed. It does not change Cognito ownership or authorize real AWS messaging/storage resources.

## 3.7 GL-ADR-023 — Cognito-first in `live/dev` (+ Google Hosted UI)

- **Status:** Superseded by GL-ADR-065 on 2026-12-05: the pool was deleted and `modules/cognito` removed. Kept for history.
- **Date:** 2026-10-20
- **Context:** Need real Cognito User Pools (Lite) with email/password and Google federation before enabling other AWS services.
- **Decision:**
  - Cognito lives in `live/dev` (not a separate cognito-only root). Module: Lite tier, `deletion_protection=ACTIVE`, `prevent_destroy` on pool/client/domain/Google IdP.
  - Auth: email/password via `ALLOW_USER_SRP_AUTH` + refresh; Google IdP via Hosted UI prefix domain; App Client OAuth Code+PKCE (`openid email profile`); `supported_identity_providers = ["COGNITO","Google"]` when Google enabled.
  - Google OAuth client secret is stored in Terraform state when IdP is enabled — never commit real `terraform.tfvars`.
  - Wrapper: `tf-dev.ps1` (blocks destroy/import/state/`-auto-approve`/`-replace`/`-target`; apply needs saved plan + typed account ID); `backup-dev-state.ps1`.
  - gateway-auth `AUTH_MODE=jwks` verifies **access** tokens only (`token_use=access`, `client_id`), HTTPS Cognito issuer/JWKS; JWKS infra outage → ForwardAuth **503** (bad token stays **401**).
  - Identity re-verifies the same access token (defense in depth on host-published ports), maps `(iss, sub)` → `user_profiles`, exposes `GET /me` (lazy sync) and `POST /me/sync`.
  - Public `POST /identity/auth/register|verify-email|resend-verification` proxy Cognito SignUp/ConfirmSignUp/ResendConfirmationCode (no password stored in Identity). NextAuth Cognito OIDC (Hosted UI PKCE) establishes the session after verify; onboarding APIs are Identity-owned (GL-ADR-024).
  - Apply/destroy never from Compose or CI; each plan needs explicit approval (GL-ADR-006). Messaging/storage require flag flip + separate approval.
- **Alternatives considered:** LocalStack Pro Cognito; Credentials stub forever; separate `aws-cognito-dev` root (superseded by consolidation).
- **Consequences:** Small Cognito MAU cost after apply; Hosted UI URL in outputs for a future NextAuth PR; Google secret in state.
- **Validation:** Static `fmt`/`validate` `live/dev`; wrapper refusal tests; gateway-auth + identity unit tests; smoke `GET /identity/me` with Cognito access Bearer.
- **Revisit trigger:** Essentials/Plus tier; remote state; enable messaging/storage in AWS.
- **Sources:** Owner live/dev Cognito-first plan 2026-10-20; GL-ADR-006/019/021/022.
- **Supersedes:** Dedicated `live/aws-cognito-dev` root and LocalStack messaging ownership split.

## 3.8 GL-ADR-024 — Onboarding + LocalStack avatars (Identity-owned)

- **Status:** Accepted
- **Date:** 2026-10-22
- **Context:** Frontend Register/Verify/Onboarding UI existed as preview; Identity had Cognito SignUp/Confirm and lazy `GET /me` but no profile PATCH, interests, or avatar upload.
- **Decision:**
  - After ConfirmSignUp, user signs in via NextAuth Cognito Hosted UI (Authorization Code + PKCE, public client). No USER_PASSWORD_AUTH; no invented sessions.
  - Identity owns onboarding: `PATCH /me`, `GET /onboarding/topics`, `GET|PUT /me/interests` (EXPLICIT only), `POST /me/onboarding/complete`, avatar upload-intent/complete/access.
  - DiceBear: `avatar_kind=DICEBEAR` + style/seed. Uploads: LocalStack bucket `glitch-local-assets` only; dual endpoint (process vs browser); refuse `amazonaws.com`.
  - Topic catalog seeded in Identity (`topic_catalog`, 49 keys aligned with web). No SQS for avatar. No Terraform apply in this slice.
- **Alternatives considered:** Credentials password grant; Media service for avatars; Community-owned topics (deferred).
- **Consequences:** LocalStack must be up for custom avatar upload; Hosted UI required for session after email verify.
- **Validation:** Identity unit tests with mock pool/S3 config reject; web typecheck/build; manual Cognito + LocalStack smoke outside CI.
- **Revisit trigger:** Dedicated media service; `/app` dashboard destination.
- **Sources:** `prompt.md` integration brief; GL-ADR-019/022/023.

## 3.9 GL-ADR-025 — Custom UI password login via Identity + NextAuth BFF

- **Status:** Accepted
- **Date:** 2026-10-23
- **Context:** Product wants GLITCH Login UI (email/password), not Cognito Hosted UI for the default path. App Client previously had `USER_PASSWORD_AUTH` off; Hosted UI PKCE alone could not fill the form.
- **Decision:**
  - Identity exposes public `POST /auth/login` → Cognito `InitiateAuth` + `USER_PASSWORD_AUTH`; returns tokens for **BFF only**.
  - Web: NextAuth **Credentials** provider; `authorize` calls Identity server-side; JWT cookie holds access/refresh; session exposes `accessToken` / onboarding flags only (no refresh to client).
  - Terraform `enable_user_password_auth=true` documented in `terraform.tfvars.example` as **PLAN_ONLY / BLOCKED_FOR_APPLY** until explicit owner approval (GL-ADR-006). No apply from this ADR alone.
  - Hosted UI / `signIn("cognito")` remains for federation (Google). Forgot/confirm password stay Cognito proxies.
- **Alternatives considered:** Browser axios to `/auth/login` (rejected — refresh in JS); Amplify SRP in browser; enable only Hosted UI.
- **Consequences:** Password crosses Next.js BFF → Identity → Cognito over TLS; App Client must enable password auth in AWS before smoke works.
- **Validation:** Identity unit tests with mock pool; web typecheck/build; no live Cognito user in CI.
- **Revisit trigger:** Move to SRP-only; confidential client; remove public `/auth/login` once private BFF network path exists.
- **Sources:** Owner request custom UI + backend login; GL-ADR-019/023/024; `contracts/auth-login.md`.
- **Amends:** GL-ADR-024 “No USER_PASSWORD_AUTH / Hosted UI required for session after verify” for the email/password path.

## 3.10 GL-ADR-026 — Next.js BFF aggregation, streaming, TanStack Query

- **Status:** Accepted
- **Date:** 2026-10-23
- **Context:** Auth already uses Next.js as BFF. Community/Messaging UI risks API waterfalls if the browser fans out serially to Identity + Community + Messaging. Need a documented pattern before those screens land.
- **Decision:**
  - `apps/web` **is** the GLITCH BFF (no dedicated `bff` microservice). Responsibilities beyond auth: **one aggregated client request**, **parallel** server calls to Identity / Community / Messaging (when independent), **response shaping**, **per-upstream timeouts** and partial-failure UX.
  - Prefer App Router **Server Components + `loading.tsx` + `<Suspense>`** so shells (community name, channel sidebar, nav) stream early; slow data (message history) loads in a later boundary — users are not blocked on the full page.
  - Independent fetches must start in parallel (`Promise.all` or equivalent); invented waterfalls are regressions.
  - **TanStack Query** caches client-interactive reads with starting TTLs in [`nextjs-bff.md`](nextjs-bff.md) (not benchmarked). **Permissions are never authoritative from UI cache** — backend rechecks (GL-ADR-010).
  - Realtime messages/presence: WebSocket + cache reconciliation; no 1s HTTP polling for presence.
- **Alternatives considered:** Browser-only multi-fetch; GraphQL gateway service; separate Node BFF deployable.
- **Consequences:** More Route Handlers / RSC data loaders in `apps/web`; must not move domain writes or ACL into the BFF as source of truth.
- **Validation:** Doc + future feature PRs cite this ADR; add contract tests when first community aggregate route lands.
- **Revisit trigger:** Dedicated BFF deployable; measured TTLs replace starter values; BFF becomes write authority (forbidden without new ADR).
- **Sources:** Owner guidance 2026-10-23; `docs/architecture/nextjs-bff.md`.
- **Extends:** GL-ADR-025 auth BFF role.

## 3.11 GL-ADR-029 — AI phase 1: ba service Python riêng + thư viện chung (Accepted)
- **Status:** Accepted · **Date:** 2026-11-22 (owner duyệt khi yêu cầu triển khai AI-2)
- **Owner decisions (2026-11-22):** Ollama chạy native trên máy dev (`http://127.0.0.1:11434`, không nằm trong Compose); AI consent theo community **mặc định tắt**, owner/admin bật trong cài đặt (giải quyết GL-ADR-P03 cho AI-2/3/5 ở mức community + opt-out theo channel); ACL lịch sử theo đúng bit `READ_HISTORY` mà Community trả về (GL-ADR-P01 vẫn do Community quyết, search không tự diễn giải).
- **Context:** Owner chọn 3 use case AI đầu tiên (AI-2, AI-3, AI-5 trong [ai-usecases.md](ai-usecases.md)) và yêu cầu mỗi use case là một service riêng, không gộp. Service-boundaries cũ dự kiến `services/search` (Go) + `services/intelligence` (Python gộp).
- **Decision:** `services/search` (Python, owner index ES `glitch-messages*`/`glitch-chunks*` + schema `search`, nguồn retrieval duy nhất qua `/internal/v1/retrieve`), `services/qa` (schema `qa`, index `glitch-qa-cards*`), `services/catchup` (schema `catchup`, audio S3). Chung `libs/py/glitch_ai` (providers, guardrails, budget, telemetry, gRPC clients) — thư viện, không có state/endpoint.
- **Alternatives considered:** Một `services/intelligence` gộp (owner từ chối); search bằng Go + AI Python riêng (2 ngôn ngữ cho cùng pipeline retrieval, tăng độ phức tạp).
- **Consequences:** +3 deployable; cần Python toolchain trong CI (uv, ruff, pytest), plugin python cho `tools/proto-gen.mjs`; queue `glitch-local-qa` cần Terraform apply LocalStack (approval).
- **Validation:** thiết kế + DoD trong [ai/ai-search-ask-service.md](ai/ai-search-ask-service.md), [ai/ai-qa-agent-service.md](ai/ai-qa-agent-service.md), [ai/ai-catchup-service.md](ai/ai-catchup-service.md).
- **Sources:** GL-ADR-001/003/008/010/013/020/027; FR-069…082; owner 2026-11-22.

## 3.12 GL-ADR-030 — Model provider abstraction (Accepted)
- **Status:** Accepted · **Date:** 2026-11-22 (phase A chỉ làm adapter Ollama + Fake; Bedrock/Meta/Piper chờ owner duyệt chi phí)
- **Context:** Owner muốn dùng AWS Bedrock hoặc Ollama local (Ollama trước) và Meta API, đủ 3 interface.
- **Decision:** Ports theo năng lực trong [ai/ai-platform-foundation.md](ai/ai-platform-foundation.md) §3; adapter Ollama/Bedrock/Meta/Piper/Fake; `ProviderRegistry` theo task profile (YAML) bọc timeout, retry, circuit breaker, budget, telemetry. Use case không gọi SDK provider trực tiếp.
- **Consequences:** Meta không thể làm embedding provider (fail-fast khi cấu hình); tiếng Việt TTS dùng Piper; Bedrock tốn phí → khoá mặc định.
- **Validation:** contract test chung cho mọi adapter (cùng bộ test, adapter thật chạy thủ công); Fake trong CI.
- **Revisit trigger:** provider bổ sung embedding/TTS tiếng Việt; chi phí/latency đo được.

## 3.13 GL-ADR-031 — Bạn bè và tin nhắn riêng 1-1 (Accepted)
- **Status:** Accepted · **Date:** 2026-11-27 (schema, API, realtime và UI đã làm; xem repo map)
- **Context:** Owner muốn kết bạn và nhắn riêng. Đã chốt: người lạ nhắn được; chỉ DM 1-1, không nhóm chat riêng; DM không đưa vào tìm kiếm và AI.
- **Decision:**
  - Identity sở hữu `identity.friendships` (00009): `(user_low_id < user_high_id)` UNIQUE, `status PENDING|ACCEPTED`; từ chối/huỷ/huỷ kết bạn = xoá dòng (kèm outbox event). Mặc định `allow_dm` cho tài khoản mới đổi thành `true`.
  - Messaging sở hữu `messaging.direct_conversations` (00014): cặp có thứ tự, UNIQUE, trạng thái từng phía (ẩn, tắt tiếng) nằm trên dòng. Tin DM dùng chung `messages`: `community_id` NULL, `direct_conversation_id = channel_id`, không có thread (`chk_messages_scope`). Sequence, read cursor, idempotency, reaction, pin, sticker dùng lại nguyên.
  - Quyền DM: người gửi là một trong hai phía, không bị chặn (hai chiều), người nhận `allow_dm`; Messaging hỏi Identity, không hỏi Community. Fail closed khi Identity không trả lời.
  - Notification thêm loại `DIRECT_MESSAGE`, `FRIEND_REQUEST`, `FRIEND_ACCEPTED` (00007).
- **Alternatives considered:** "community ẩn" cho mỗi cặp (giả DM bằng kênh, trái `promptui1.md` và làm bẩn quyền Community); bảng tin nhắn riêng cho DM (nhân đôi pipeline gửi, cursor, reaction); bảng thành viên hội thoại (cần cho nhóm chat, thừa với 1-1); giữ dòng DECLINED (phải xử lý gửi lại, không cần cho sản phẩm).
- **Consequences:** Mọi chỗ đọc `community_id` của tin phải chấp nhận NULL; Search/AI consumer bỏ qua tin DM; retention theo community không áp dụng cho DM. Model GORM đã đổi `community_id` sang con trỏ, domain dùng `uuid.Nil` nghĩa là "không có community".
- **Implementation notes (2026-11-27):**
  - `allow_dm=false` nghĩa là "chỉ bạn bè nhắn được": bạn bè vẫn nhắn. Người chặn nhận lý do `BLOCKING`; người bị chặn và tài khoản không ACTIVE cùng nhận `UNAVAILABLE`, để không lộ ai chặn ai.
  - Gửi lời mời theo đúng tên người dùng được phép với mọi chế độ hiển thị hồ sơ; phản hồi không chứa hồ sơ.
  - Chỉ tạo DM mới khi quy tắc cho phép. DM đã có vẫn mở được để đọc lịch sử, còn ô soạn tin thì bị khoá kèm lý do.
  - Realtime: relay tra participant theo lô (một truy vấn `= ANY` cho mỗi batch) rồi gửi vào `rt:user` của hai người, không dùng `rt:ch`. Realtime gateway không cần thay đổi.
  - Tin DM không tạo thông báo trong chuông; badge chưa đọc của DM (`GET /v1/dms/unread`) thay cho thông báo.
  - DM có đủ: đính kèm (không có gói của community, nên chỉ giới hạn theo `MaxBytes` và quota upload mỗi giờ; tệp DM chỉ gắn được vào chính DM đó), ghim (cả hai người đều ghim được, không cần `MANAGE_MESSAGES`), thread (Messaging 00016–00017 thay `chk_messages_scope` và thêm `threads.direct_conversation_id`), "đang nhập" (`POST /v1/channels/{id}/typing`, gửi tạm thời vào `rt:user` của người kia; DM không có subscription kênh trên Realtime).
  - Không ai có quyền kiểm duyệt trong DM: không xoá tin của người kia, không khoá thread.
  - Hồ sơ `PRIVATE`: chủ hồ sơ và bạn bè xem đầy đủ. Người khác thấy bản khoá (ảnh đại diện, tên, handle, `restricted: true`), không có bio và không có community chung.
- **Validation:** integration schema test (ràng buộc, cột nullable, constraint đã validate); khi làm API: test âm (người thứ ba đọc DM, người bị chặn gửi, `allow_dm=false`, token thiếu, tài khoản không ACTIVE).
- **Revisit trigger:** cần nhóm chat riêng (thêm bảng thành viên), cần "hộp thư chờ" cho người lạ, hoặc cần đưa DM vào tìm kiếm cá nhân.

## 3.14 GL-ADR-032 — Kênh Đàm thoại: Media Control + LiveKit (voice Phase 1) (Accepted)
- **Status:** Accepted · **Date:** 2026-11-27. Code, test và E2E hai tài khoản (micro giả của Chromium) đã chạy đạt 22/22 ngày 2026-11-28.
- **Context:** Owner muốn kênh Đàm thoại (icon loa) như Discord: bấm vào là nói chuyện realtime liên tục, thấy ai đang ở trong phòng ngay dưới tên kênh, cuộc gọi không rớt khi chuyển trang. Camera và chia sẻ màn hình sau này cũng chạy trong loại kênh này. Thiết kế nguồn: `docs/GLITCH_Realtime_Media_Master_Design_Rev3.md`.
- **Decision:**
  - **Community:**
    - Thêm `VOICE` vào `chk_channels_channel_type` (00009 NOT VALID, 00010 VALIDATE).
    - `channels.user_limit smallint` (NULL = 25, CHECK 1..25), do người có `MANAGE_CHANNELS` của community đặt.
    - Bit 25 `CONNECT_VOICE`, 26 `SPEAK`, 27 `MUTE_MEMBERS`, 28 `DEAFEN_MEMBERS`, 29 `MOVE_MEMBERS`, 30 `STREAM`.
    - @everyone mặc định có CONNECT_VOICE và SPEAK; role mặc định đã có được bổ sung trong 00009.
    - Bit voice bị bỏ ở kênh không phải VOICE, ở kênh ARCHIVED và khi thành viên bị timeout.
    - Kênh VOICE vẫn có chat text theo ACL kênh như cũ.
  - **Media Control** (`services/media`, deployable mới):
    - Bảng `media_sessions`, `media_user_leases`, `media_participants`, `media_moderation_actions`, `media_webhook_inbox`.
    - **Lease theo user có fence:** mỗi lần join tăng fence. Một user chỉ có một kết nối thoại; join kênh khác thì kết nối cũ bị REVOKED và LiveKit `RemoveParticipant`.
    - **Join:** một transaction, khoá lease rồi tới session, đếm chỗ theo `user_limit`. Sau commit mới gọi LiveKit và ký token (TTL 2 phút, chỉ micro, `canPublishData=false`).
    - **Identity LiveKit** `u:{userId}:f:{fence}`. ForwardAuth `/internal/rtc/admit` kiểm token rồi kiểm lease/participant trên PG; lỗi thì từ chối (fail closed).
    - **Webhook LiveKit** có chữ ký, chống trùng bằng inbox.
    - **Reconciler 10s:** CONNECTING quá 30s, mất quyền thì REVOKED, phòng rỗng quá 60s thì đóng; mở lại dùng generation mới.
    - Roster được gửi qua Redis `rt:ch:{channel}` với `event_type=voice.state`, payload có `fence` để client bỏ qua sự kiện muộn của kết nối cũ.
  - **LiveKit:** self-hosted trong Compose (`livekit/livekit-server:v1.8.4`, UDP mux 7882, TCP 7881, signaling 7880 chỉ bind loopback). Secret do `pnpm services:env` sinh vào `.env` (gitignored).
  - **Web:**
    - `Room` sống ở module scope (`lib/voice/controller.ts`), provider gắn trong `AppProviders` ngoài `AppShell`, nên chuyển trang không cắt cuộc gọi.
    - livekit-client chỉ được tải khi join lần đầu.
    - Nhận diện giọng nói hoặc nhấn để nói (phím mặc định V, chỉ khi tab có focus, tự nhả khi mất focus); tắt mic/tắt nghe, chọn thiết bị, khử ồn/vọng.
    - Moderator: tắt mic, tắt nghe, ngắt kết nối.
    - BFF `/api/bff/voice/{join,rosters}` gắn thêm hồ sơ; các route khác qua gateway `media`.
- **Alternatives considered:**
  - Đặt voice trong Realtime: trộn đường dữ liệu WebSocket với điều phối SFU, và Realtime vốn không giữ trạng thái.
  - Dùng LiveKit Cloud: trả phí và dữ liệu ra ngoài, trái quy tắc local-first.
  - Mesh WebRTC P2P: không mở rộng được quá ~4 người.
  - Không dùng lease (chỉ dựa vào LiveKit identity): không chặn được hai tab hay kết nối lại bằng token cũ.
- **Consequences:**
  - Thêm một deployable, một schema và một container hạ tầng.
  - Thu hồi quyền có độ trễ tối đa ~15s ở Phase 1, vì reconciler chạy theo chu kỳ; ForwardAuth chặn kết nối lại ngay.
  - Media không nhận sự kiện SQS ở Phase 1; consumer để thu hồi tức thì là việc Phase 2.
- **Validation:**
  - `services/media`: integration test với testcontainers (30 người tranh 2 chỗ → đúng 2, idempotency, chuyển phòng làm admit cũ bị từ chối, webhook trùng, moderation, reconciler, generation mới).
  - Community: unit test quyền voice.
  - Web: unit test reducer roster/prefs.
  - E2E Playwright (hai tài khoản, fake media, 2026-11-28) đạt 22/22:
    - tạo kênh VOICE; phòng đầy (409); admin tăng giới hạn và có hiệu lực ngay;
    - âm thanh hai chiều (~24 KB/2,5s mỗi phía); tắt mic thì 0 byte; nhấn để nói (thả phím ~0, giữ phím ~20 KB/2s);
    - chuyển trang vẫn giữ cùng PeerConnection; kiểm duyệt viên ngắt kết nối có hiệu lực sau ~300 ms.
  - Đo trên máy local (`next dev`):
    - API join ~125–195 ms khi phòng đã mở, ~500 ms khi phải tạo phòng mới;
    - sự kiện roster tới client khác 2–40 ms sau khi API trả về;
    - từ lúc bấm đến khi kết nối RTC ~2,0 s, trong đó ~1,1 s là ICE/DTLS.
  - Next `Permissions-Policy` đổi `microphone=()` thành `microphone=(self)`; nếu không đổi thì trình duyệt chặn micro.
  - Giới hạn người bị cache 5s ở Media: khi gặp ROOM_FULL thì đọc lại giới hạn một lần. Trần ở SFU luôn là 25, Media mới là nơi đếm chỗ.
- **Phase 2 — camera và chia sẻ màn hình (2026-11-28, owner chốt):**
  - Hai quyền riêng: bit 30 `STREAM` = camera/phát trực tiếp, bit 31 `SHARE_SCREEN` = chia sẻ màn hình (kèm âm thanh). Mặc định mọi thành viên có cả hai (Community 00011 OR vào role mặc định); admin tắt được theo role hoặc theo kênh.
  - **Publish slot** (Media 00002 `media_publish_slots`, PK `(participant_id, source)`) là quyền gửi một nguồn video trong phòng:
    - `POST /v1/voice/publish|unpublish {source}`;
    - trần mỗi phòng 8 camera / 2 màn hình (`MEDIA_MAX_CAMERA`/`MEDIA_MAX_SCREEN`), đếm dưới khoá session;
    - sau đó Media cập nhật `canPublishSources` ở LiveKit, nên SFU từ chối mọi nguồn chưa được cấp (không chỉ chặn ở UI);
    - token join vẫn chỉ có micro.
  - Slot được giải phóng khi: người dùng dừng, webhook `track_unpublished` (nút "Stop sharing" của OS), kiểm duyệt viên `stop-camera`/`stop-screen` (cần `MUTE_MEMBERS`, có audit), rời phòng/bị thu hồi (xoá trong cùng transaction), hoặc reconciler thấy slot quá 30s mà không có track.
  - Web:
    - client tự quản lý subscription (`autoSubscribe:false`): micro và camera của mọi người, còn màn hình chỉ khi bấm **Xem**, nên không tải và không phát tiếng stream chưa xem;
    - chế độ focus, fullscreen, PiP, nhãn chất lượng thực nhận;
    - cửa sổ nổi trong app khi rời trang kênh;
    - camera 720p simulcast (180/360/720), màn hình 1080p15 (chữ) hoặc 720p30 (chuyển động).
  - Gia cố voice:
    - join không còn kẹt trạng thái (`try/finally`); tự thử lại một lần khi 502/503/504 (cùng idempotency key); timeout kết nối 15s kèm lỗi `RTC_UNREACHABLE` và nút Thử lại;
    - loa đã lưu mà không còn thì quay về mặc định;
    - phân loại lỗi micro/camera (`denied`/`busy`/`none`/`insecure`) kèm "Thử lại micro";
    - sau khi bỏ server-deafen thì subscribe lại;
    - tab Chẩn đoán (secure context, quyền, kiểu ICE, RTT, mất gói, bitrate).
  - Môi trường: Redis cache cluster mất kết nối khi Docker đổi IP container; `pnpm infra:redis-heal` (`CLUSTER MEET`, idempotent) sửa lại. Join API giảm từ ~500 ms xuống ~110 ms sau khi sửa.
  - Kiểm chứng:
    - Media integration: 12 người tranh 8 slot camera → đúng 8; cap màn hình 2; idempotent; 403; webhook; moderation + audit; reconciler; leave xoá slot.
    - E2E Playwright hai tài khoản, fake media, 33/33 (hai lần liên tiếp):
      - âm thanh có tín hiệu thật (RMS); deafen → 0 byte, undeafen → nghe lại;
      - camera hiển thị (`videoWidth>0`);
      - màn hình: chưa Xem thì chỉ 1 track video, Xem thì 2 track (~180 KB/2,5s);
      - mini-player trên trang khác; stop-camera; LIVE biến mất khi dừng chia sẻ.
    - Thiết bị thật trên hai máy: chưa chạy.
  - Giới hạn: mic/camera trên IP LAN qua HTTP bị trình duyệt chặn (chỉ localhost/HTTPS); dựng HTTPS cho LAN chưa làm. Bắt tay ICE local qua cổng Docker trên Windows mất ~2–3s.
- **Bổ sung 2026-11-28 (theo phản hồi owner):**
  - Sóng âm và vòng sóng lan tỏa quanh avatar người đang nói (WebAudio analyser trên trình duyệt, một vòng rAF ~30 fps, ghi thẳng vào DOM); icon loa của kênh chuyển xanh khi có người nói. Âm báo chỉ còn khi chính mình vào hoặc rời phòng.
  - Bộ đếm thời gian cuộc gọi: Media 00004 `media_sessions.active_since`, đặt khi mở phòng và khi có người vào một phòng đang trống; đi kèm mỗi participant và sự kiện (`room_active_since`).
  - F5 khi đang gọi: tab tự vào lại phòng (`sessionStorage`, trong 30s), không vào lại sau khi đã chủ động ngắt hoặc bị ngắt. Lần bấm hoặc gõ phím đầu tiên mở khoá âm thanh mà trình duyệt chặn sau khi tải lại.
  - Kiểm tra micro (thanh mức âm, nghe lại giọng mình) và sóng của chính mình trên thanh cuộc gọi. Sidebar community kéo giãn được 200–440 px và được nhớ.
- **Revisit trigger:** gọi trong DM, reaction/VFX trên video, nhiều vùng/nhiều node LiveKit, chất lượng video theo gói Subscription, hoặc cần thu hồi quyền tức thì.

## 3.15 GL-ADR-033 — Home & Discover: module Discovery trong Community (Accepted)
- **Status:** Accepted · **Date:** 2026-11-28 (owner chốt 5 câu hỏi trong plan).
- **Context:** Home và Discover cũ chỉ là lưới community mới nhất, không có dữ liệu xếp hạng, ảnh upload không hiển thị, không có ngôn ngữ, không liệt kê được phòng thoại đang mở. Owner muốn một "thế giới đang sống" dùng **dữ liệu thật** (không số giả, không placeholder), tôn trọng ACL/chặn/consent, không quét tin nhắn khi mở trang, và chịu lỗi từng phần.
- **Decision:**
  - **Discovery là module trong Community** (`internal/{domain,application}/discovery`, adapter `postgres/discovery_repo.go`), chạy trong `cmd/worker` hiện có. Không thêm deployable.
  - **Ingest:** queue mới `glitch-local-community-discovery` (bootstrap LocalStack + Terraform `live/local`), filter `message.created|deleted|author_purged`, `thread.created|updated`, `member.joined|left`. Idempotent qua `community.consumer_inbox` (`consumer_name=discovery`). Bỏ DM. Không lưu nội dung tin.
  - **Dữ liệu (00012–00014):**
    - `communities.primary_language` (`^[a-z]{2,3}$`, NOT VALID → VALIDATE; danh sách cho phép trong `domain/community/language.go`, `mul` = đa ngôn ngữ); PATCH cần `MANAGE_COMMUNITY`.
    - GIN trên `settings->'topic_keys'` (thay cho bảng `community_topics` trong plan: không phải ghi song song).
    - `discovery_activity_hourly` (giữ 35 ngày), `discovery_authors_daily` (HLL p=8, 256 byte, giữ 15 ngày), `discovery_scores`, `discovery_topic_hourly`, `discovery_threads` (chỉ kênh khách xem được, không NSFW, chỉ tiêu đề + số trả lời; thread không tên bị bỏ; giữ 30 ngày).
  - **Đếm người khác nhau bằng HyperLogLog trong Postgres** (FNV-1a 64 + splitmix64, salt cố định), không lưu danh sách user. Bản Python trong WorldSeed khớp từng bit (test ghim).
  - **Scorer** mỗi 10 phút dưới `pg_try_advisory_lock`: `a = msg + 2·reply + 3·thread + 1.5·attachment`; trending = Σ72h a·2^(−tuổi/12h)·min(1, authors24h/3); rising = (joins7d + 0.5·authors7d)/(members − joins7d + 10) · (act7d+5)/(actPrev7d+5) khi authors7d ≥ 3 và act7d ≥ 20; gem = authors7d/(members+5)·ln(1+act7d) với members ≤ trung vị, không thuộc top 20 trending. Rollup theo 49 topic; purge mỗi ngày.
  - **Endpoint Community:** `GET /v1/discovery/{communities,pulse,discussions,languages}`, `POST /v1/discovery/channels`, `GET /v1/me/home-index`, `GET /v1/communities/{id}/assets/{icon|banner}` (stream S3, ETag; community riêng tư chỉ thành viên), internal `POST /internal/v1/channels/guest-visible`. Số `authors_7d` dưới 3 trả `null`, không trả 0.
  - **Messaging:** `POST /v1/feed/channels` (≤300 kênh, VIEW_CHANNEL + READ_HISTORY qua Community #58): latest/media (ảnh CLEAN có kích thước)/threads, mỗi loại là LATERAL theo kênh; index `idx_messages_channel_media` (00018, `CREATE INDEX CONCURRENTLY`, migration NO TRANSACTION đầu tiên của repo).
  - **Media:** `POST /v1/voice/occupancy` (lọc VIEW_CHANNEL) và `GET /v1/voice/live` (phòng công khai khách xem được, cache 15s). Chỉ trả số, không trả danh tính.
  - **BFF:** `/api/bff/home` (pha 1: interests, home-index, bạn bè, chặn; pha 2 song song: read-states, feed, occupancy → rosters, presence, discovery), `/api/bff/discover`, `/api/bff/discover/topics/[key]`, `/api/community-assets/[id]/[kind]`. Mỗi phần có timeout riêng; phần lỗi chỉ ẩn mục của nó (`degraded`); mục rỗng không xuất hiện. Lọc tác giả bị chặn.
  - **Web:** Home mới, Discover hub (Radar, Featured, For You, Live now/Drop In, Pulse, thảo luận, Rising, Hidden gems, Around the world, Collections, Topic worlds, Newest), thư mục có lọc topic/ngôn ngữ/sort, Topic World. Ảnh: banner thật → ảnh topic có giấy phép (crop theo id) → gradient theo nhóm; ảnh lỗi tự lùi một bậc. Font tiêu đề Be Vietnam Pro (Syne không có dấu tiếng Việt, chỉ còn cho wordmark). `useMotionBudget` giảm chuyển động khi reduced-motion, khi đang gọi hoặc tab ẩn.
  - **Intent** (Radar/Drop In) chỉ là ánh xạ sang nhóm topic, ghi rõ trên UI; không suy đoán hành vi.
- **Alternatives considered:**
  - Service Recommendation riêng: thêm deployable và một bản sao dữ liệu community; ADR mới không đáng ở giai đoạn local-first.
  - Đếm khi mở trang bằng truy vấn trên `messaging.messages`: quét tin, chậm và vượt ranh giới schema.
  - Redis HLL theo giờ (plan ban đầu): mất khi Redis bị dọn, không backfill được; HLL trong Postgres bền và dễ backfill.
  - Bảng `community_topics`: phải ghi song song với `settings.topic_keys`; GIN trên JSONB đủ cho 49 topic.
- **Consequences:**
  - Thêm một queue và một consumer trong worker Community; tạo queue cần restart LocalStack (mất file S3 local → `pnpm stickers:restore`; ảnh community có fallback).
  - HLL là thống kê ẩn danh: không xoá được riêng một user khi xoá tài khoản; sketch tự hết hạn sau 15 ngày.
  - Dữ liệu seed cũ hơn 7 ngày làm trending/rising trống: đúng hành vi, mục bị ẩn.
  - `allow_behavior_tracking` chưa dùng: chỉ xếp hạng theo tín hiệu rõ ràng (interests, membership, ngôn ngữ). Không gợi ý người.
- **Validation:**
  - Go unit: HLL (sai số, merge, khớp bản Python), công thức điểm, intent. Media integration `TestOccupancyAndLive`.
  - Web unit: `lib/discovery/{shape,home-shape,discover-shape}.test.ts` (mục rỗng bị bỏ, lỗi từng phần, lọc người bị chặn, phòng cần tên kênh, collection ≥ 3).
  - Backfill local (WorldSeed `discovery-backfill`, 14 ngày): 805 bucket giờ, 177 sketch, 168 thread công khai.
  - BFF local (warm): `/api/bff/home` ~70–120 ms, `/api/bff/discover` ~80 ms, Topic World ~80 ms; cold 0,3–2 s (biên dịch dev).
  - Ảnh trước/sau ở 1440/1024/390: `docs/screenshots/home-discover/{before,after}/`.
- **Rollback / migration:** đặt `DISCOVERY_DISABLED=1` cho worker để dừng ingest và scorer; các bảng discovery độc lập, BFF tự ẩn mục khi endpoint lỗi.
- **Revisit trigger:** cần gợi ý người, dùng hành vi duyệt trang để xếp hạng, hoặc lưu lượng đủ lớn để tách Discovery thành service riêng.

## 3.16 GL-ADR-034 — Cosmetics: trang trí hồ sơ và hiệu ứng xuất hiện (Accepted)
- **Status:** Accepted · **Date:** 2026-11-28 (owner yêu cầu: "tạo service mới… decorate profile như Discord, tự chọn hướng, tự triển khai"). Thiết kế đích: `docs/GLITCH_Store_Cosmetics_Master_Design.md`.
- **Context:** Owner muốn người dùng thể hiện cá tính ngay trong chat, member list và profile: khung avatar, bảng tên, hiệu ứng hồ sơ, hiệu ứng xuất hiện và tin nhắn đầu tiên, cùng các bộ phối sẵn. Owner cung cấp gói PVFX Foundry 1.2 (253 hiệu ứng pixel art, CC0 cho `effects/**/sprite-sheet.png` và manifest).
- **Decision:**
  - **Deployable mới `services/cosmetics`** (Go, :8091 vì :8088 là dashboard Traefik, schema `cosmetics`, role `cosmetics_migrate`/`cosmetics_app`). Không FK/JOIN sang schema khác; `user_id` là id Identity theo hợp đồng.
  - **Dữ liệu (00001):**
    - Catalog: `collections`, `items`, `item_revisions` (bất biến), `item_slots`, `decorated_sets`, `decorated_set_slots`.
    - Quyền sở hữu: `grants` (`grant_key` duy nhất, nguồn `LAUNCH_GIFT|ADMIN|ORDER`), `inventory` suy ra trong cùng transaction.
    - Trang bị: `loadouts` (một GLOBAL mỗi user, `version`), `equipped_slots` ghim `(item_id, item_revision)`.
    - `audit`.
  - **Slot:** `avatar.frame`, `avatar.aura`, `nameplate.base`, `profile.frame`, `profile.effect`, `community.entrance`, `message.first`. Mỗi slot một item, đúng kind; item REVOKED không bao giờ hiển thị.
  - **Catalog ra mắt:** 9 bộ sưu tập × 7 slot = 63 vật phẩm + 9 Decorated set, nhúng trong `internal/catalog/catalog.json` và sync khi khởi động (advisory lock; render spec đổi thì tạo revision mới, slot đang dùng giữ revision cũ).
  - **Render spec** chỉ là whitelist: asset key `pvfx/<family>/<effect>[@variant]`, tối đa 2 màu hex, scale/opacity có biên. Không URL, CSS hay script. Server kiểm, web kiểm lại.
  - **Asset:** `tools/cosmetics-import.mjs` đọc catalog, kiểm SHA-256 với `CHECKSUMS.sha256` của gói, chặn path thoát khỏi gói, chỉ chép `lit/grid/sprite-sheet.png` và tạo `sheet.json` gọn vào `apps/web/public/cosmetics/pvfx` (62 sheet, 2,5 MB, kèm LICENSE/NOTICE). Không chép `recipe.json` hay tooling.
  - **API** (`/v1`, qua gateway BFF `/api/gw/cosmetics`): `GET catalog` (ETag), `GET me/inventory`, `POST me/claims` (item hoặc set, idempotent), `GET|PUT me/loadout` (`expected_version`, 409 khi lệch), `POST me/loadout/apply-set` (đủ quyền mới áp, không thì 409 `NOT_OWNED` kèm danh sách), `POST loadouts/batch` (≤100 user, projection công khai), `POST effects/entrance`, `POST effects/first-message`.
  - **Hiệu ứng realtime:**
    - Xuất hiện: client gọi khi mở workspace. Server kiểm thành viên ACTIVE (Community internal community-check), item đang trang bị, Redis `SET NX fx:enter:{user}:{community}` 5 phút, rồi `PUBLISH rt:comm:{community}` sự kiện `cosmetic.trigger`. Realtime chỉ giao cho socket đã được ủy quyền theo dõi community đó.
    - Tin nhắn đầu tiên: client gọi sau khi gửi xong. Server đọc tin qua Messaging internal #27 (đúng tác giả, đúng kênh, chưa xoá, ≤ 2 phút), kênh phải là kênh community ACTIVE (DM không bao giờ), claim `fx:first:{user}:{channel}` 1 giờ + cooldown `fx:firstcd:{user}:{community}` 30s, rồi `PUBLISH rt:ch:{channel}`. Cơ hội bị từ chối là mất luôn, không phát bù.
    - Redis lỗi thì không phát (fail closed). Trigger có `expires_at` 8s; client bỏ sự kiện cũ, trùng hoặc khi tab ẩn.
  - **Thương mại:** chưa có Commerce. Giai đoạn ra mắt mọi vật phẩm là quà miễn phí, ghi rõ trên UI. Không giá giả, không tiền ảo, không loot box.
  - **Web:**
    - `/app/shop`: bộ sưu tập nổi bật, lọc theo loại, xem trước trên avatar của chính mình, nhận và dùng cả bộ.
    - `/app/profile/decorate` (Studio): tự phối theo slot có draft, áp bộ GLITCH, xem trước profile/member list/chat, phát thử hiệu ứng, tuỳ chọn người xem.
    - Decoration hiển thị ở avatar trong chat, member list (bảng tên) và popover hồ sơ (khung + hiệu ứng).
    - Sprite vẽ bằng canvas, scale nguyên cho pixel art, một vòng rAF dùng chung, tạm dừng ngoài viewport; đứng yên khi giảm chuyển động, đang gọi hoặc tab ẩn. Chat và member list chỉ chuyển động khi rê chuột.
- **Alternatives considered:**
  - Thêm vào Identity: trộn quyền sở hữu vật phẩm với hồ sơ, Identity nằm trên đường xác thực nóng.
  - Làm luôn Commerce + Asset pipeline + Effects worker như thiết kế đích: quá lớn cho một lượt; Effects nằm trong Cosmetics cho tới khi tải đủ lớn.
  - Lưu asset trên S3/LocalStack: mỗi lần restart LocalStack mất file. Sprite CC0 nhỏ, ổn định nên đóng gói tĩnh; DB chỉ lưu asset key.
  - Phát hiệu ứng từ consumer SQS `message.created`: SQS Standard có thể đảo thứ tự và cần queue mới (phải restart LocalStack). Cách gọi sau khi gửi, server kiểm lại tin đã commit, cho cùng bảo đảm mà không chạm hot path của Messaging.
- **Consequences:**
  - Thêm một deployable, một schema, một route Traefik, một cổng (8091).
  - "Online epoch" được xấp xỉ bằng cửa sổ 1 giờ cho mỗi kênh. Presence epoch thật là việc sau.
  - Tuỳ chọn người xem ("hiện trang trí của người khác", "phát hiệu ứng") lưu trên trình duyệt, chưa lưu ở Identity.
  - Community chưa có policy bật/tắt hiệu ứng. Cooldown cứng phía server là giới hạn hiện tại.
- **Validation:**
  - Go unit: catalog nhúng hợp lệ và từ chối tài liệu sai; whitelist render spec; plan loadout toàn bộ hoặc không gì; luật entrance (thành viên, cooldown, không item) và first-message (tin người khác, tin cũ, tin đã xoá, DM, kênh lưu trữ, chỉ một lần).
  - Integration (testcontainers): sync idempotent + revision mới; trang bị khi chưa sở hữu bị từ chối; set thiếu không đổi gì; claim set idempotent; version cũ → conflict; projection batch; 3 lượt sửa song song chỉ một thắng.
  - Web unit: `lib/cosmetics/sprite-math.test.ts`.
  - E2E hai tài khoản trên dev server :3000 (2026-11-28): 12/12 đạt. Gồm: catalog 9/63/9; claim + apply set; version cũ → 409; trang bị khi chưa sở hữu → 409 `NOT_OWNED`; sai slot → 400; dùng bộ nổi bật từ UI cửa hàng; Studio vẽ sprite; batch loadout; B thấy hiệu ứng xuất hiện của A (2,7s sau khi A mở trang); B thấy hiệu ứng tin nhắn đầu tiên trên tin của A (0,56s sau khi gửi); tin thứ hai không phát lại; decoration hiển thị trong chat và member list. Phía server kiểm thêm bằng `SUBSCRIBE` Redis: lần hai `not_eligible`/`cooldown`, người ngoài community 403.
- **Rollback:** dừng process `cosmetics`; web tự ẩn decoration khi API lỗi (loadout trả lỗi thì coi như không trang trí). Bảng độc lập, không ảnh hưởng service khác.
- **Revisit trigger:** bán vật phẩm có giá (Commerce + thanh toán), override theo community, presence epoch thật, policy hiệu ứng theo community, Admin Cosmetic Studio.

## 3.17 GL-ADR-035 — Designer Studio: role designer, thư viện asset, gói có giá (Accepted)
- **Status:** Accepted · **Date:** 2026-11-28. Owner yêu cầu: trang cho role Designer để import thư mục asset, tự tạo gói hiệu ứng, căn vị trí hiệu ứng trên profile, tạo bộ theo chủ đề và nhập giá, để người dùng sau này mua cả gói rồi áp dụng.
- **Owner chốt (2026-11-28):**
  - Role do Cosmetics tự quản lý, cấp bằng CLI local (không dùng Cognito group).
  - Phát hành lên Shop ngay, không qua duyệt.
  - Chỉ niêm yết giá; việc mua làm sau.
  - Asset lưu trên LocalStack S3.
- **Decision:**
  - **Không thêm deployable.** Designer Studio là một phần của Cosmetics vì cùng sở hữu catalog. Use case nằm trong `internal/application/designer`, quy tắc thuần trong `internal/domain/cosmetics/designer.go`.
  - **Role:** bảng `cosmetics.designers (user_id, granted_by, revoked_at)`. Mọi route `/v1/designer/*` resolve actor từ access token, rồi kiểm grant còn hiệu lực; không có thì 403 `NOT_DESIGNER`. Web chỉ ẩn mục điều hướng, không phải lớp phân quyền. Cấp và thu hồi bằng `pnpm cosmetics:designer grant|revoke|list <handle>`: tool đọc `identity.user_profiles` (chỉ đọc, để đổi handle sang id) và ghi qua `psql` trong container `glitch-postgres` local.
  - **Thư viện asset (migration 00002):**
    - Bảng `assets` có `png_sha256`, `content_hash` UNIQUE (PNG + manifest), `object_key` `cosmetics/assets/<sha256>.png`, kích thước, số khung, `sheet` jsonb `{w,h,pivot,loop,frames:[[x,y,ms]]}`, `license` (CC0 | CC-BY | OWN | LICENSED, hai loại sau bắt buộc ghi công), `state`.
    - Upload qua route BFF nhị phân `/api/cosmetics/designer/assets` (multipart, ≤ 4 MB). Cosmetics kiểm magic bytes PNG, `png.DecodeConfig` (≤ 4096 px), khung nằm trong ảnh, 1–512 khung, 16–5000 ms. Bytes được đưa lên S3 trước, rồi mới ghi row; không có transaction nào bao quanh lệnh gọi S3.
    - Import lại cùng sheet trả về asset cũ (idempotent).
  - **Import thư mục (web, `lib/cosmetics/import-parse.ts`):**
    - Định dạng nhận: PVFX Foundry (`manifest.json` + `sprite-sheet.png`; mặc định chỉ lit/grid; không bao giờ đọc `recipe.json`), GLITCH `sheet.json` + `sheet.png`, sprite sheet xuất từ Aseprite, chuỗi PNG đánh số (ghép lưới bằng canvas), PNG đơn.
    - Có thể chọn thư mục hoặc kéo thả, thấy tiến độ, dừng giữa chừng; upload song song 3 sheet.
  - **Import file ZIP (bổ sung 2026-11-28):**
    - `lib/cosmetics/zip.ts` chỉ đọc central directory, rồi giải nén từng file khi cần bằng `DecompressionStream("deflate-raw")` có sẵn trong trình duyệt. Không thêm thư viện.
    - Chặn: ZIP64, file mã hoá, phương thức nén ngoài stored/deflate, đường dẫn thoát khỏi archive (zip-slip), `__MACOSX`. Giới hạn 20.000 file và 16 MB mỗi file; dừng ngay khi dữ liệu giải nén vượt kích thước khai báo (zip bomb).
    - Sau khi đọc, giao diện hiện toàn bộ hiệu ứng tìm thấy, gom theo nhóm, có ô chọn cho từng nhóm và từng hiệu ứng.
    - Nhận nhiều cặp `<tên>.json` + `<tên>.png` trong một thư mục (Aseprite, hoặc manifest dạng dải/lưới `frames`/`frame_width`/`frame_height`/`frame_duration_ms` như Fantasy Spell Effects). Dải rộng hơn 4096 px được xếp lại thành lưới bằng canvas. Ảnh preview tổng hợp bị bỏ qua.
    - Upload tự thử lại khi gặp 429/503 (theo `Retry-After`).
    - Kiểm chứng: gói Fantasy Spell Effects (CC0, 20 MB zip) nhận đủ 241 hiệu ứng / 15 nhóm trong 0,2 s; import 0 lỗi (gói có 2 file trùng nội dung nên thư viện gộp thành 240 asset). Test unit `zip.test.ts`, `import-parse.test.ts`.
  - **Trình thiết kế bộ (bổ sung 2026-11-28, tab mặc định):**
    - Designer kéo hoạt hoạ từ thư viện (asset đã tải lên hoặc có sẵn của GLITCH) thả lên một profile mẫu dựng bằng chính các renderer thật: thẻ hồ sơ, avatar, bảng tên, tin nhắn chat, banner xuất hiện.
    - Vùng thả tự gắn vào thành phần tương ứng:
      - avatar → khung avatar (đổi được sang hào quang);
      - nền thẻ → hiệu ứng hồ sơ; mép thẻ (16 px) → khung hồ sơ;
      - tên → bảng tên; tin nhắn → tin nhắn đầu tiên; banner → hiệu ứng xuất hiện.
    - Điểm thả thành `offset` theo đúng cách mỗi bề mặt hiển thị. Chọn lớp rồi kéo trên profile (hoặc dùng thanh trượt điểm neo, lệch, kích thước, độ đậm, màu, hiệu ứng cao cấp) để chỉnh tay.
    - Bàn phím và màn hình cảm ứng: chọn hoạt hoạ rồi bấm vào vị trí trên profile.
    - "Lưu gói" lưu cả bộ trong một thao tác: tạo bộ sưu tập (nếu chọn mới), tạo/sửa từng item (item đã phát hành giữ ô; dời sang ô khác thì tạo item mới; item GLITCH dùng nguyên thì tham chiếu), rồi tạo/sửa gói với giá.
    - Mở lại gói đã có để sửa. Tab "Hiệu ứng lẻ" vẫn giữ cho chỉnh từng item.
  - **Upload có ngân sách riêng:** `designerUpload` 30 dồn một lúc, 5/s, tách khỏi ngân sách chung của người dùng. Trình duyệt giãn nhịp khoảng 4 upload/s, 2 luồng, tối đa 10 lần thử lại theo `Retry-After`. Import lại 241 sheet: 0 lỗi. "Nhập thư mục" và "Nhập file" bỏ qua ZIP; ZIP chỉ đi qua nút "Nhập file .zip" hoặc kéo thả.
  - **Kiểm chứng:** E2E trình thiết kế bộ 10/10:
    - thả vào avatar, nền thẻ, tên, tin nhắn, banner (5 lớp); vị trí thả được lưu; kéo chỉnh tay trên avatar;
    - lưu thành một gói 5 lớp, giá 499 USD; tạo gói mới thì sân khấu trống; mở lại gói khôi phục 5 lớp.
  - **Phục vụ asset:**
    - Route: `GET /v1/assets/{id}/sheet.json|sheet.png`, qua BFF `/api/cosmetics/assets/{id}/{file}`. Asset key mới `asset/<uuid>` nằm trong whitelist render spec, cùng với `pvfx/...`.
    - Ai được xem: designer; người dùng khác chỉ khi một revision của item PUBLISHED/RETIRED dùng asset đó (index trên `render_spec->>'asset'`). Asset nháp trả 404.
    - Cache: `private, immutable`, có ETag.
  - **Render spec mở rộng (tương thích ngược, vẫn schema version 1):** thêm `anchor` (center | top | bottom | left | right) và `offset` [x, y] trong khoảng −0.5..0.5 (tỉ lệ theo hộp chứa). Server kiểm whitelist; renderer web (`placement`, `anchorTranslate`) áp dụng cho avatar, profile, hiệu ứng xuất hiện và tin nhắn đầu tiên. Nameplate và khung hồ sơ có bố cục cố định.
  - **Hiệu ứng / bộ sưu tập / gói:**
    - Tái dùng các bảng của GL-ADR-034, thêm `origin` (CATALOG | DESIGNER) và `created_by`. Slug của designer luôn bắt đầu bằng `dz-`; catalog sync không bao giờ chạm tới các dòng này.
    - Item nháp sửa trực tiếp revision 1. Item đã phát hành sinh revision mới khi đổi hình, nên người đang dùng vẫn giữ revision cũ. Item đã phát hành không đổi được ô.
    - Gói (`decorated_sets`) cần 2–7 ô, đúng loại cho từng ô, có `price_minor` + `currency` (USD | VND, NULL hoặc 0 là miễn phí).
    - Optimistic `version` trên mọi lần sửa (409 `VERSION_CONFLICT`).
  - **Phát hành** (`POST /v1/designer/collections/{slug}/publish`): một transaction khoá bộ sưu tập, kiểm có ít nhất một gói, mọi gói ≥ 2 ô, mọi asset dùng tới còn READY; sau đó chuyển item nháp (của bộ sưu tập hoặc nằm trong gói), các gói và bộ sưu tập sang PUBLISHED; ghi audit; xoá cache catalog.
  - **Ngừng bán** (`retire`): bộ sưu tập, gói và item rời Shop; người đã sở hữu vẫn giữ grant và loadout.
  - **Bán:**
    - Catalog trả `price` và `acquire` cho gói (`PRICE` | `LAUNCH_GIFT`) và item (`PACK_ONLY` cho item của designer).
    - Claim một gói có giá, hoặc một item lẻ của designer, trả 409 `NOT_FOR_SALE`. Gói miễn phí vẫn claim cả gói được.
    - Shop hiện giá thật và nhãn “Sắp mở bán”. Không có tiền ảo, không giả thanh toán.
  - **Cache catalog:** in-process, TTL 60 s; instance phát hành xoá cache ngay.
  - **Web:**
    - `/app/designer`, ba tab: Thư viện asset, Hiệu ứng, Bộ sưu tập & gói.
    - Trình sửa hiệu ứng có khung xem trước kéo-thả để căn vị trí, chỉnh điểm neo, độ lệch, kích thước, độ đậm và màu.
    - Trình sửa gói có ô nhập giá và xem trước cả gói trên thẻ hồ sơ.
    - Rail hiện mục “Designer Studio” cho designer; người khác vào trang thấy trạng thái khoá.
- **Alternatives considered:**
  - Cognito group `designer`: đúng chuẩn IdP, nhưng phải sửa Cognito thật (Terraform `live/dev`) để cấp một role chỉ Cosmetics dùng. Owner chọn để Cosmetics tự quản lý.
  - Lưu bytes asset trong Postgres: bền hơn ở local, nhưng owner chọn S3 cho khớp mô hình object storage.
  - Hàng đợi duyệt (admin review): owner chọn phát hành ngay. Audit và retire là đường lùi.
  - Làm Commerce ngay: lớn và cần chốt chính sách giá, thuế, hoàn tiền; owner chọn “chỉ niêm yết giá”.
- **Consequences:**
  - LocalStack Community không persist S3: sau khi restart LocalStack, sheet đã upload mất bytes (row vẫn còn; sprite không hiện; Cosmetics trả 404). Designer import lại cùng thư mục là khôi phục, vì key là hash nội dung và import idempotent.
  - Mọi designer thấy và sửa được toàn bộ nội dung của designer (một nhóm chung); `created_by` và audit ghi người làm.
  - Chưa có xoá asset, xoá nháp hay khôi phục revision cũ.
- **Validation:**
  - Go unit: whitelist render spec mới; manifest sheet; license và ghi công; giá; luật gói; designer bắt buộc; import kiểm PNG; asset nháp ẩn với người khác; claim gói có giá hoặc item lẻ bị từ chối, gói miễn phí vẫn claim được.
  - Integration (testcontainers):
    - role; import idempotent; tìm kiếm thư viện; asset lạ bị từ chối;
    - gói 1 ô bị từ chối; phát hành không có gói bị từ chối; `version` cũ trả conflict;
    - phát hành → catalog có giá; claim gói có giá bị từ chối;
    - sửa item đã phát hành tạo revision 2; item đã phát hành không đổi được ô; retire.
  - Web unit: `import-parse.test.ts` (PVFX lit/grid, biến thể, chọn thẳng thư mục family, GLITCH, Aseprite, chuỗi PNG, layout packed bị từ chối, lưới), `sprite-math.test.ts` (asset key `asset/`, placement).
  - E2E Playwright (designer `ly_kim_hanh` + người mua `pham_an`, 2026-11-28) đạt 22/22:
    - người thường bị 403 ở API Designer;
    - import thư mục PVFX `holy` qua UI (14 sheet, import lại: 14 đã có, 0 lỗi);
    - kéo để căn vị trí (offset lưu −0.36);
    - tạo bộ sưu tập, gói $4.99, phát hành;
    - người mua thấy giá và “Sắp mở bán”; claim trả 409; sheet đã phát hành tải được, sheet nháp trả 404;
    - người thường vào `/app/designer` thấy trang khoá.
  - E2E cosmetics cũ (GL-ADR-034) vẫn đạt 12/12.
- **Rollback:** tắt route bằng cách bỏ `S3_ENDPOINT` (upload tắt) hoặc thu hồi role; retire bộ sưu tập. Migration 00002 chỉ thêm bảng, cột và index.
- **Revisit trigger:** Commerce (mua gói, hoàn tiền), hàng đợi duyệt, xoá asset hoặc nháp, persist S3 hay object storage thật, quyền theo từng designer.

## 3.18 GL-ADR-036 — Hiệu ứng xuất hiện cao cấp và xuất hiện khi vào kênh thoại (Accepted)
- **Status:** Accepted · **Date:** 2026-11-28. Owner yêu cầu: một số bộ hiệu ứng đắt tiền được rung màn hình và có màn xuất hiện đẹp; bộ hiệu ứng nào khi vào kênh thoại cũng phải có hiệu ứng xuất hiện.
- **Decision:**
  - **Render spec (schema version 1, thêm trường, tương thích ngược):**
    - Thêm `shake` (`soft` | `strong`) và `cinematic` (bool).
    - Quy tắc `ValidatePremium`: chỉ item ô `community.entrance` có độ hiếm `LEGENDARY` mới được dùng hai trường này. Server kiểm ở catalog nhúng và ở Designer Studio; trường hợp khác trả 400.
    - Catalog ra mắt: Phoenix Rise và Thunderstrike (`strong`); Heavens Open, Shadow Step và Beam Down (`soft`). Cả năm đều có `cinematic`.
    - Sync tạo revision mới cho các item này. Người đang trang bị giữ revision cũ cho tới khi áp lại bộ (nguyên tắc ghim revision của GL-ADR-034).
  - **Màn xuất hiện (web `components/cosmetics/cinematic.tsx`):**
    - Lớp toàn màn hình 3,4 s, `pointer-events: none` nên không chặn thao tác.
    - Nền tối theo màu chủ đề, tia sáng xoay chậm, sprite lớn quanh avatar, thẻ tên trượt vào.
    - Một lần mờ dần, không nhấp nháy (an toàn cho người nhạy cảm ánh sáng).
    - Khi bật giảm chuyển động: khung tĩnh, không xoay.
  - **Rung màn hình:**
    - Dùng Web Animations trên `document.body`, tự trở về vị trí cũ, biên độ giảm dần: `soft` 4 px / 450 ms, `strong` 9 px / 700 ms.
    - Không rung khi bật `prefers-reduced-motion`, hoặc khi người xem tắt "Cho phép rung màn hình" (tuỳ chọn mới, lưu trên trình duyệt).
  - **Xuất hiện khi vào kênh thoại** (`POST /v1/effects/voice-join {channel_id}`):
    - Server kiểm: người gọi có trang bị hiệu ứng xuất hiện (không có thì `no_item`). Media xác nhận người gọi đang có admission CONNECTING/CONNECTED ở đúng kênh đó (sai kênh hoặc chưa vào thì `not_eligible`). Kênh phải là kênh community (cuộc gọi DM không bao giờ phát). Claim Redis `fx:voice:{user}:{channel}` 2 phút.
    - Sau đó `PUBLISH rt:comm:{community}` một `cosmetic.trigger` `kind=voice_join`, `channel_id` nằm trong payload. Media không trả lời được thì fail closed (503).
    - Web gọi API này sau khi LiveKit kết nối xong, mỗi kênh một lần trong một phiên tab. Người xem community thấy banner, hoặc màn xuất hiện nếu item có `cinematic`, ghi "vừa vào kênh thoại #kênh", cộng burst trên tile của người đó ở voice stage (`data-voice-user`).
  - **Hợp đồng nội bộ mới của Media:**
    - `GET /internal/v1/voice/users/{id}` → `{connected, channel_id, state}`.
    - Bảo vệ bằng `X-Glitch-Internal-Key` (`MEDIA_INTERNAL_API_KEY`, so sánh thời gian hằng); thiếu cấu hình trả 503.
    - Traefik đã chặn `/media/internal` từ edge.
    - Cosmetics gọi với timeout 3 s.
  - **Gói:** mọi gói (Designer Studio) phải có hiệu ứng xuất hiện, để bộ nào cũng có hiệu ứng khi vào kênh thoại. Catalog ra mắt đã đủ 7 ô.
  - **Xem thử:**
    - Studio và hộp xem trước ở Shop phát màn xuất hiện thật của item cao cấp, chỉ ở máy người xem (`previewTrigger`), không gửi lên server.
    - Designer Studio có mục "Hiệu ứng xuất hiện cao cấp" (rung, màn toàn màn hình, xem thử). Mục này chỉ mở khi ô là hiệu ứng xuất hiện và độ hiếm là Huyền thoại.
- **Alternatives considered:**
  - Phát voice-join từ webhook LiveKit (`participant_joined`) phía Media: chính xác hơn, nhưng Media sẽ phải biết loadout cosmetics, hoặc phải có thêm một event mới cho Cosmetics tiêu thụ. Cách client gọi sau khi kết nối, server kiểm admission qua Media, cho cùng bảo đảm mà ít phụ thuộc hơn.
  - Gắn “cao cấp” theo giá gói thay vì độ hiếm: giá thay đổi theo gói, trong khi một item nằm được ở nhiều gói. Độ hiếm là thuộc tính của chính item.
- **Consequences:** thêm một route nội bộ ở Media và một key nội bộ (`pnpm services:env` sinh và ghi cho Media lẫn Cosmetics). Người đã trang bị bộ trước khi có tính năng này phải áp lại bộ mới thấy màn xuất hiện.
- **Validation:**
  - Go unit:
    - rule premium (LEGENDARY entrance được; EPIC hoặc ô khác bị từ chối; `shake` lạ bị từ chối); gói thiếu hiệu ứng xuất hiện bị từ chối;
    - voice-join: phát một lần, lần sau cooldown; kênh khác `not_eligible`; chưa vào phòng `not_eligible`; DM không phát; Media lỗi → `ErrUnavailable`; không có item → `no_item`;
    - route nội bộ Media: thiếu key hoặc sai key trả 401, chưa cấu hình trả 503, đang ở phòng hoặc không.
  - Integration: gói thiếu hiệu ứng xuất hiện bị từ chối; gói có hiệu ứng xuất hiện premium thì phát hành được.
  - E2E Playwright (2026-11-28):
    - premium + voice 16/16: chưa vào phòng `not_eligible`; vào phòng (Media) rồi `played`; người xem thấy màn xuất hiện sau 0,84 s, có tên kênh; trang người xem rung đúng 1 lần; lần hai cooldown; tự biến mất; xem thử trong Studio chỉ ở máy mình; designer API trả 400 cho premium sai chỗ;
    - vào kênh thoại qua UI (mic giả, LiveKit thật): client tự gọi một lần, người xem thấy màn xuất hiện;
    - Designer 23/23, cosmetics 12/12.
- **Rollback:** bỏ `MEDIA_INTERNAL_URL/KEY` ở Cosmetics (voice-join tắt). Bỏ `shake`/`cinematic` khỏi catalog thì sync tạo revision thường.
- **Revisit trigger:** hiệu ứng theo webhook LiveKit, policy hiệu ứng theo community, giới hạn số màn xuất hiện mỗi phút trong phòng đông người.

## 3.19 GL-ADR-037 — Scene layers: studio thiết kế profile nhiều lớp (Accepted)
- **Status:** Accepted · **Date:** 2026-11-28.
- **Context:** Owner yêu cầu:
  - xoá hiệu ứng thêm nhầm;
  - bỏ khoá vị trí (bảng tên, tin nhắn đầu tiên không kéo xa được);
  - thêm hình và ánh sáng (đánh sáng, góc tối, hiệu ứng ánh sáng);
  - chuyển động từ điểm A sang B;
  - hiệu ứng ngoài khung profile và màu bảng tên đẹp như Discord (ví dụ Gói Nhật Thực, Gói Cerberus).
- **Decision:**
  - **Render spec (thêm trường, schema version 1):** `scene: SceneLayer[]` (tối đa 16 lớp).
    - Mỗi lớp có `type` (sprite | glow | vignette | gradient | rays | sparkles | beam | ring), `x`/`y` là tâm lớp theo tỉ lệ khung chứa, trong khoảng −1..2 (đặt được ra ngoài khung).
    - Thuộc tính có biên: `w`/`h` 0..3, `scale` 0..6, `rotate`/`angle` ±360, `opacity`/`softness` 0..1, `speed` 0..5, `count` ≤ 80, ≤ 3 màu hex.
    - Enum: `blend` (normal, screen, lighten, multiply, overlay, soft-light, color-dodge), `anim` (none, pulse, spin, float, flicker, sweep, twinkle), `z` (front | back), `flip`.
    - `motion` {from, to, duration_ms 200..20000, delay_ms ≤ 10000, easing, repeat loop | pingpong | once}.
    - Chỉ lớp sprite mang asset, và asset phải nằm trong whitelist key. Không URL, CSS hay script.
  - Một spec vẽ sprite chính, cảnh, hoặc cả hai. `asset` rỗng được phép nếu có cảnh.
  - Độ lệch sprite chính nới từ ±0,5 lên **±1,5**.
  - **Store:** kiểm READY cho mọi asset trong cảnh (khi lưu và khi phát hành). Quyền xem asset đã phát hành gồm cả asset chỉ nằm trong cảnh (`render_spec -> 'scene' @> [{"asset": …}]`).
  - **Bộ vẽ web (`components/cosmetics/scene.tsx`):** dùng CSS/SVG và sprite canvas, đơn vị `cqw`/`cqh` theo khung chứa. Keyframes `glitch-fx-*` tắt khi bật `prefers-reduced-motion`. Chuyển động A→B dùng Web Animations. Mọi thứ đứng yên khi motion budget ở mức tối thiểu.
  - **Vị trí của cảnh:**

    | Bề mặt | Phạm vi | Ghi chú |
    |---|---|---|
    | Avatar (khung, hào quang) | Quanh avatar | Không cắt, nên tràn được ra ngoài |
    | Bảng tên | Trong dải | Gradient đậm hơn khi có màu |
    | Hiệu ứng hồ sơ | Trong thẻ | Lớp `back` nằm sau nội dung |
    | Khung hồ sơ | Quanh và **ngoài** thẻ | Không cắt |

    Xuất hiện và tin nhắn đầu tiên giữ một sprite.
  - **Studio (tab Thiết kế bộ):**
    - Cột trái có ba tab: Hoạt hoạ, Ánh sáng & hình (7 preset kéo-thả), Màu bảng tên (12 bảng phối gradient, kèm vệt sáng tuỳ chọn).
    - Thả vào avatar (lần 3 trở đi thành lớp thêm), bảng tên (luôn là lớp tự do), thẻ (sprite chính, rồi lớp thêm), mép hoặc **ngoài thẻ** (lớp của khung hồ sơ), tin nhắn hoặc banner (sprite chính).
    - Chọn lớp bằng cách bấm gần nó. Kéo tay nắm A, hoặc B khi có chuyển động; đường A→B vẽ nét đứt.
    - Danh sách lớp lồng nhau. Đưa lên/xuống, nhân bản, gỡ lớp (nút hoặc phím Delete/Backspace), hoàn tác/làm lại (Ctrl+Z / Ctrl+Y, 50 bước), Esc bỏ chọn.
- **Alternatives considered:**
  - Thêm slot mới (ví dụ `profile.banner`): đụng CHECK của bảng, loadout và Shop. Cảnh trên các slot sẵn có cho cùng sức biểu đạt.
  - Cho CSS hoặc SVG tự do: rủi ro XSS, CSS injection, tracking pixel. Primitive whitelist đủ đẹp và an toàn.
  - Vẽ cảnh bằng WebGL: nặng, khó giữ ngân sách chuyển động.
- **Consequences:**
  - Item cũ không đổi (không có `scene`).
  - Bề mặt chứa cảnh có thể nặng hơn: giới hạn 16 lớp mỗi item, tối đa 80 hạt lấp lánh; cảnh tạm dừng theo motion budget.
  - Hiệu ứng ngoài thẻ có thể bị cắt nếu chỗ hiển thị có `overflow: hidden`.
- **Validation:**
  - Go unit: lớp hợp lệ; loại lạ, asset ở lớp không phải sprite, URL, vị trí ngoài −1..2, blend chèn CSS, màu sai, quá 80 hạt, thời lượng chuyển động sai đều bị từ chối; quá 16 lớp bị từ chối; spec rỗng bị từ chối; độ lệch ±1,5 được chấp nhận.
  - Integration: bảng tên chỉ có cảnh; asset chỉ dùng trong cảnh hiện được sau khi phát hành.
  - E2E studio 11/11: lớp thêm trên avatar; lớp tự do trên bảng tên kéo quá mép (x = 1,02); quầng sáng trong thẻ và tia sáng ngoài thẻ (x = −0,08); bảng màu; chuyển động A→B kéo bằng tay nắm; Delete rồi Ctrl+Z; tin nhắn đầu tiên lệch tới 1,5; lưu một gói 7 thành phần, 269.000 VND.
  - Hồi quy: trình thiết kế bộ 10/10, Designer 23/23, hiệu ứng cao cấp 16/16, cosmetics 12/12.

## 3.20 GL-ADR-038 — Publishing: Glints (Accepted)
- **Status:** Accepted · **Date:** 2026-11-29.
- **Context:** `docs/GLITCH_GLINT_Live_Master_Design.md` thêm nội dung cá nhân, community và channel (Glints), Glint Flow, pin/feature, Relay/Collab/Trails, Signals. Khảo sát repo: chưa có publishing, rendition hay transcode; thread của Messaging gắn cứng với channel nên không chứa được bình luận của Glint cá nhân.
- **Decision:**
  - Deployable mới **Publishing** (Go, cổng 8092, schema `publishing`, role `publishing_migrate`/`publishing_app`). Một authority cho Glint, media pipeline, placements, reactions, bookmarks, poll và **comments** (không dual-write với Messaging).
  - Origin bất biến sau publish: `PERSONAL` (không community/channel), `COMMUNITY` (community), `CHANNEL` (community + channel), CHECK trong DB. Audience theo origin: PERSONAL `ONLY_ME | FOLLOWERS | FRIENDS | PUBLIC`; COMMUNITY `MEMBERS | PUBLIC`; CHANNEL chỉ `CHANNEL` (kế thừa ACL hiện hành, không thể rộng hơn).
  - Category không phải origin: danh sách category gộp các channel mà viewer đọc được (Community trả danh sách) rồi merge keyset.
  - Server tự resolve ancestry và quyền: client không gửi origin, community hay author. Quyền: Community bit 32 `PUBLISH_GLINTS` (mặc định bật cho @everyone, migration 00015; bị gỡ khi community ARCHIVED hoặc thành viên bị timeout), bit 33 `MANAGE_GLINTS` (pin/feature/gỡ, cấp theo role); Live dùng lại bit 23 `START_LIVE`.
  - Pin/feature là `glint_placements` (một placement ACTIVE cho mỗi (surface, glint), trần 10 qua dòng `placement_surfaces` khoá theo surface), hiển thị nhãn "Từ #channel" và **không** mở rộng quyền xem: viewer không đọc được nguồn thì không thấy cả tiêu đề, tác giả lẫn số đếm.
  - Media: upload presign vào `glitch-local-uploads` (quarantine), worker `cmd/transcoder` (container có ffmpeg) chạy job `SCAN` → `TRANSCODE` có lease + fence, rendition 360p/720p H.264/AAC + poster vào `glitch-local-assets`; chỉ rendition READY mới publish được.
  - Lifecycle: DRAFT → PROCESSING → (REVIEW_PENDING) → PUBLISHED → ARCHIVED/REMOVED/EXPIRED/DELETED; FAILED_PROCESSING retry được.
  - Hàng tổng hợp WorldSeed đánh dấu `synthetic = true`.
- **Alternatives considered:** đặt Glint trong Community (Community phình to, Glint cá nhân không thuộc community nào); bình luận qua thread Messaging (thread gắn channel, phải bịa channel cho Glint cá nhân); một service "Content + Streaming + Wallet" (design §5 cấm).
- **Consequences:** thêm một deployable và một schema; BFF gọi Publishing qua `/api/gw/publishing/v1/*`; Discovery ingest `glint.*` (M3). Chi tiết route và event trong `contracts/` khi M2 xong.
- **Validation:** integration: CHECK scope/audience, placement unique + trần 10, comment depth ≤ 1 và reply cùng Glint, một phiếu poll mỗi người, list channel dùng partial index. M2 thêm test ACL không lộ.

## 3.21 GL-ADR-039 — Follow một chiều trong Identity (Accepted)
- **Status:** Accepted · **Date:** 2026-11-29.
- **Context:** audience FOLLOWERS và Following feed cần social graph một chiều; Identity đã sở hữu friendships và blocks (GL-ADR-031).
- **Decision:**
  - `identity.user_follows` (PK follower/followee, CHECK khác nhau, `PENDING | ACCEPTED`). Tài khoản `PRIVATE` phải duyệt (PENDING), PUBLIC/UNLISTED được follow ngay.
  - Bỏ follow, từ chối, gỡ follower: xoá dòng.
  - **Block thắng:** follow mới bị từ chối (một lỗi `follow_unavailable` cho cả hai chiều để không lộ ai chặn ai), block xoá cả hai chiều trong transaction của block, mọi đọc (list, relation, check) lọc block còn hiệu lực. Xoá tài khoản xoá các edge của user.
  - Bộ đếm `user_follow_stats` do trigger duy trì (chỉ ACCEPTED), lấy dòng theo thứ tự user_id nên follow chéo đồng thời không deadlock.
  - Routes: `GET/POST /me/follows`, `GET/DELETE /me/follows/{id}`, `GET /me/follow-stats`, `POST /me/followers/{id}/accept`, `DELETE /me/followers/{id}`; internal `POST /internal/users/follows/check` (≤ 500 id), `GET /internal/users/{id}/following` (keyset, ≤ 1000/trang).
  - Outbox: `identity.follow.created | requested | accepted | removed`.
- **Consequences:** Notification có thể báo follow (chưa nối); Publishing dùng `follows/check` cho audience FOLLOWERS.
- **Validation:** integration `TestFollows` (follow public/idempotent, private duyệt, sai bên duyệt → 404, list hai phía, keyset, gỡ follower/unfollow, block xoá edge + chặn follow + check ẩn cả dòng ghi lén, 20 cặp follow chéo đồng thời đếm đúng).

## 3.22 GL-ADR-040 — Broadcast Control và đường video Live (Accepted)
- **Status:** Accepted · **Date:** 2026-11-29.
- **Context:** LiveKit (GL-ADR-032) là SFU tương tác, một phòng ở một node; không thể đưa cả khán giả vào một phòng. Design §7 yêu cầu tách stage (≤ 8) khỏi phân phối một-nhiều.
- **Decision:**
  - Deployable mới **Broadcast Control** (Go, cổng 8093, schema `broadcast`): máy trạng thái DRAFT → STARTING → LIVE ↔ RECONNECTING → ENDING → ENDED (FAILED/CANCELLED), một broadcast hoạt động mỗi host (partial unique), `generation` tăng mỗi lần encoder khởi động lại, outputs unique theo (broadcast, generation, profile, provider), roles host/cohost/moderator, consent ghi hình, audit moderation.
  - Stage = Media session `BROADCAST_STAGE` (Media migration 00005, tối đa 8 người phát) dùng lại lease/fence của Media; người xem không bao giờ nhận token publish.
  - Đường video local: LiveKit Egress (RoomComposite, Chrome headless) → RTMP → **MediaMTX** → LL-HLS (HLS thường vẫn đọc được) qua Traefik `hls.localhost`. Egress và LiveKit trao đổi qua Redis `redis-live` db 1. Cả hai container nằm sau profile `live`.
  - MediaMTX gọi `POST /internal/v1/origin/auth` của Broadcast Control cho **mọi** publish/read: publish phải là encoder của generation hiện tại, read phải có playback grant ngắn hạn. Broadcast Control chết thì từ chối (fail closed).
  - Chỉ công bố LIVE sau khi manifest đầu tiên phát được; stage khoẻ không có nghĩa là broadcast phát được.
- **Alternatives considered:** OvenMediaEngine (nặng hơn cho local, license edition cần rà); AWS MediaLive/MediaPackage (tốn tiền, không local-first); đưa khán giả vào phòng LiveKit (không scale).
- **Consequences:** Egress tốn CPU (mỗi composite ≈ 2 core); trên Docker Desktop đi qua mạng `glitch`. Không có CDN local nên số đo chỉ cho môi trường local. Replay mặc định tắt.
- **Validation:** integration: CHECK scope/audience, một broadcast hoạt động mỗi host, stream key unique, output unique theo generation. M5 thêm test máy trạng thái, fence và E2E host → HLS.
- **Ghi chú triển khai (M5, 2026-11-30):** LiveKit local chỉ quảng bá ICE `127.0.0.1` (`--node-ip`), nên container Egress chạy `network_mode: service:livekit` (cùng netns, `ws_url ws://127.0.0.1:7880`) và LiveKit bật TURN nhúng (UDP 3478, relay 30000–30020). Reconciler của Media bỏ qua ghế stage (id là broadcast, không phải channel) và participant `EG_*` của Egress. Playback grant/ticket là JWT HS256 dùng chung `LIVE_GRANT_SECRET` giữa Broadcast và live lane.
- **Sửa đổi độ trễ (owner yêu cầu 2026-11-30): người xem nhỏ đi WebRTC.** Quyết định gốc "người xem không vào phòng SFU" được nới: khi số người xem (đếm gần đúng của live lane) < `LIVE_WEBRTC_MAX_VIEWERS` (mặc định 100, 0 = tắt), `/playback` trả thêm `webrtc{url, token}` — token LiveKit **ẩn, chỉ subscribe** cho phòng stage (Media `POST /internal/v1/stage/{id}/watch`, identity `vw:<broadcast>:<user>:<nonce>`); RTC edge chỉ admit khi stage của broadcast đó đang mở; reconciler bỏ qua; phòng stage cap = 8 ghế + 100 viewer + 4. Player thử WebRTC trước, không có video trong 8 s hoặc bị ngắt thì rơi về LL-HLS. Đường LL-HLS cũng được rút ngắn: Egress key frame 1 s, hls.js theo PART-HOLD-BACK. Đo bằng đồng hồ camera giả: 9,9 s → 2,3 s (LL-HLS) → < 0,2 s (WebRTC). Đánh đổi: tối đa 100 người xem tải lên SFU của stage (CPU/băng thông LiveKit), quá ngưỡng là HLS; chặn/ban giữa chừng không đá viewer WebRTC đang kết nối cho tới khi token hết hạn (2 phút) hoặc stage đóng.

## 3.23 GL-ADR-041 — Live lane của Realtime (Accepted)
- **Status:** Accepted · **Date:** 2026-11-29.
- **Context:** chat, reaction và hiệu ứng quà của Live có thể bùng nổ; không được làm chậm chat thường, ticket hay điều khiển voice.
- **Decision:**
  - Cùng binary Realtime, chạy `--mode=live` trên cổng 8095 với Redis riêng `redis-live` (db 0, khoá `rt:live:{broadcast}`).
  - Ticket xem cấp theo broadcast; chat có rate limit, slow mode, cấm/timeout từ Broadcast Control.
  - Reaction và hiệu ứng quà gộp theo bucket 250 ms (lấy mẫu hạt hiệu ứng, số đếm vẫn đúng gần đúng); sự kiện tài chính (biên lai quà) không bao giờ bị lấy mẫu hay bỏ.
  - Số người xem gần đúng: heartbeat từng node có TTL, gộp định kỳ; không có dòng Postgres cho mỗi heartbeat, không có roster người xem.
- **Consequences:** thêm một tiến trình; scale ngang độc lập với chat. Triển khai ở M5.
- **Ghi chú triển khai (M5, 2026-11-30):** thay vì cờ `--mode=live`, live lane là command riêng `services/realtime/cmd/live` trong cùng module (dùng chung code, binary riêng, `tools/services.ps1` chạy như worker của realtime); ticket do Broadcast Control ký, lane chỉ verify; moderation (cấm/timeout/slow mode) và `ended` đến qua Redis `redis-live` (Broadcast publish), lane không gọi ngược Broadcast trên đường nóng.
- **Bổ sung (2026-11-30):** Broadcast có `cmd/outbox-relay` → SNS (`broadcast.started/ended`); Notification báo bạn bè (`LIVE_STARTED`, chỉ broadcast PUBLIC, bỏ qua block/tắt in-app/sự kiện cũ hơn 15 phút) qua Identity `GET /internal/users/{id}/friends`. Lượt chia sẻ đếm theo (người chia sẻ, kênh) trong `broadcast_shares`. Trang xem: nút mời bạn bè, nút quà mở khay trên player, toàn màn hình giữ chat realtime bên phải.
- **Validation:** k6 WS live chat (M7), test gộp bucket và rate limit.

## 3.24 GL-ADR-042 — Commerce: Flares simulator (Accepted)
- **Status:** Accepted · **Date:** 2026-11-29.
- **Context:** design §8 thêm quà tặng có ví và sổ cái. Owner chọn credits giả lập. Store/Cosmetics trước đây loại trừ tiền ảo, nên đây là mở rộng phạm vi rõ ràng.
- **Decision:**
  - Deployable mới **Commerce** (Go, cổng 8094, schema `commerce`), độc lập với video và cosmetics.
  - **Chỉ simulator:** đơn vị `FLARE_CREDIT` (số nguyên), cấp miễn phí theo ngày (trần mỗi ngày), không mua, không rút, không quy đổi, không trả creator.
  - Sổ cái kép: `ledger_transactions` (unique theo nghiệp vụ và theo (actor, idempotency key)) + `ledger_entries` bất biến (trigger từ chối UPDATE/DELETE); tổng delta mỗi đơn vị = 0 kiểm bằng constraint trigger hoãn tới COMMIT; số dư USER ≥ 0 (CHECK trên cache cập nhật cùng transaction); tài khoản PLATFORM (nguồn cấp, nơi nhận quà) cố định.
  - Gửi quà: khoá tài khoản theo thứ tự cố định, kiểm số dư, ghi entries + `gift_sends` + outbox trong một transaction, rồi mới ACK; cùng key + cùng request trả lại biên lai cũ, khác request → conflict; không gọi mạng trong transaction.
  - Hoàn tiền bằng bút toán bù (`reversal_of`, tối đa một lần). Host tắt được quà; người xem ẩn được hiệu ứng.
  - Không quà ngẫu nhiên trả phí, không tự tặng, không xếp hạng theo chi tiêu mặc định.
  - **Hiệu ứng quà là file hiệu ứng của Cosmetics** (owner chốt 2026-11-29). Cosmetics sở hữu file và cách render: sprite sheet hoặc PVFX trong thư viện `cosmetics.assets` (S3, manifest khung hình, license, hash) cùng `render_spec` có phiên bản. Cosmetics thêm một item kind `GIFT_EFFECT`, tạo bằng Designer Studio hoặc import PVFX như các cosmetic khác.
    - `gift_definitions` của Commerce chỉ ghim `(effect_item_id, effect_revision)`. Nó không chứa URL, file hay script.
    - Overlay lấy render spec công khai của đúng revision đó từ Cosmetics rồi dùng chung renderer với cosmetic.
    - M6 thêm migration bù: thay `asset_key`/`animation_profile` bằng cặp ghim này. Migration theo hướng tiến, không sửa migration đã chạy.
    - Một item `GIFT_EFFECT` không bao giờ được bán hoặc trang bị như cosmetic. Giá và quyền gửi do Commerce quyết.
- **Consequences:** tiền thật, payout, thuế, tuổi, AML cần review pháp lý riêng trước khi bật (ngoài phạm vi). Overlay đi qua live lane, dedup theo `gift_send_id`. Retire hoặc revoke một hiệu ứng ở Cosmetics sẽ ẩn overlay. Biên lai và sổ cái vẫn giữ nguyên.
- **Validation:** integration `TestLedgerInvariants` (giao dịch lệch bị từ chối khi COMMIT, entry không sửa/xoá được, số dư user âm bị chặn, trùng key/nghiệp vụ bị chặn, một reversal, không tự tặng, tổng = đơn giá × số lượng). M6 thêm test gửi đồng thời vượt số dư và retry trùng.
- **Ghi chú triển khai (M6, 2026-11-30):** tài khoản PLATFORM không giữ `balance_cache` (số dư = tổng entries) để mỗi lần gửi chỉ khoá đúng một hàng tài khoản người gửi, không có hot row toàn hệ thống; nhận quà ngày dùng key `daily:<ngày UTC>` trên `UNIQUE (actor, key)`; gửi quà kiểm replay trước khi hỏi Broadcast (retry sau khi buổi phát kết thúc vẫn trả biên lai cũ). Hiệu ứng là item Cosmetics `GIFT_EFFECT` (migration Cosmetics 00003, Commerce 00002 bỏ `asset_key`/`animation_profile`); Commerce đồng bộ catalog mỗi 10 phút qua internal API của Cosmetics. Outbox relay riêng (`cmd/outbox-relay`, 250 ms) đẩy frame `gift` lên `redis-live`; lane khử trùng theo `gift_send_id`. Validation: `TestFlaresLedger` (20 nhận quà đồng thời → 1, 25 gửi đồng thời trên 100 credit → đúng 10, 10 retry đồng thời → trừ 1 lần, refund đồng thời → 1, đối soát 0 lệch, relay 1 frame/lần gửi), `TestGiftEffects`, `TestLiveLane` (gift frame một lần), E2E Flares 23/23.
- **Mở rộng (owner yêu cầu 2026-11-30): quà do Designer tạo.** Role designer của Cosmetics tạo hiệu ứng quà (item `GIFT_EFFECT` origin `DESIGNER`) và đặt giá bằng Flares credit trong `cosmetics.gift_effect_listings` (Cosmetics 00004). Listing là lời chào bán; Commerce vẫn là authority của sổ cái. Commerce đồng bộ mỗi phút: hiệu ứng designer đã PUBLISHED thành quà `sku = slug` với giá của designer, đổi giá thì tăng `price_revision`, quà không còn được bán thì RETIRED (gửi → 404). Biên lai cũ giữ giá và revision đã ghim. Validation: `TestDesignerGiftEffects`, `TestFlaresLedger` (thêm/retire quà designer), E2E designer→Live 18/18.
- **Bổ sung SVGA (owner yêu cầu 2026-11-30):** Designer tải movie SVGA 2.x (≤ 16 MB) làm hiệu ứng quà (`cosmetics.animation_assets`, migration 00005, key `svga/<uuid>`, chỉ dùng cho GIFT_EFFECT). Server kiểm cấu trúc (giới hạn inflate 64 MB, protobuf có kiểm biên, PNG) và bỏ audio nhúng vì player web `svga` 2.1.1 (MIT) chỉ vẽ frame. File chỉ lộ cho người không phải designer khi đã có item phát hành dùng nó. Kiểm bằng `white_pegasus_entry.svga` (750×1624, 10 fps, 8 s) trên live thật.

## 3.25 GL-ADR-043 — Nạp Coin, quà nạp đầu và quà chỉ trên live dọc (Accepted)
- **Status:** Accepted · **Date:** 2026-12-01 · sửa một phần GL-ADR-042.
- **Context:** owner yêu cầu (2026-12-01) màn nạp xu kiểu ứng dụng live phổ biến: đơn vị gọi là **Coin**; nạp bằng PayOS hoặc thẻ tín dụng; thẻ chỉ cần số thẻ, mã bảo mật, tên, hạn `MM/YY` và được cộng Coin ngay; lần nạp đầu thưởng 20% và một lượt tặng miễn phí quà "Khỉ Nhà Giàu". Tặng quà chỉ có trên live dọc.
- **Decision:**
  - Đơn vị sổ cái giữ nguyên `FLARE_CREDIT`; chỉ đổi tên hiển thị thành Coin (en/vi).
  - Gói cố định trong code Commerce (`domain/coins`), 380 đ/Coin; client không gửi giá.
  - **Thẻ là giả lập**: kiểm Luhn, CVC 3–4 số, tên, hạn còn hiệu lực tới hết tháng; không gọi mạng thẻ; chỉ lưu brand + 4 số cuối (CHECK trong DB); số thẻ và CVC không bao giờ được lưu hoặc ghi log.
  - **PayOS**: tạo đơn (PENDING) → tạo link ngoài transaction → lưu checkout URL; trang trả về gọi `confirm`, Commerce hỏi PayOS rồi settle idempotent. Local dùng mock loopback của Subscription.
  - Settle trong một transaction: khoá đơn rồi khoá tài khoản; giao dịch `TOP_UP` từ tài khoản PLATFORM mới `TOPUP_SOURCE`; nạp đầu (quyết dưới khoá: chưa có đơn PAID) cộng thêm thưởng từ tài khoản cấp và tạo `gift_vouchers` (1 lượt, unique theo đơn nguồn). Cấu hình ưu đãi ở `commerce.topup_offer`.
  - Gửi bằng voucher: số lượng 1, tài khoản cấp trả cho nơi nhận quà, ví người gửi không đổi; `gift_sends.voucher_id` ghi lại.
  - Broadcast: `GiftsAllowed(orientation)`; live ngang luôn tắt quà (tạo, moderation, gift-policy).
  - Banner huyền thoại do designer thiết kế nằm trong render spec Cosmetics (`banner{asset, box, text, font}`), chỉ cho quà LEGENDARY; frame `legendary` mang `effect` đã ghim để mọi người xem vẽ đúng bố cục.
- **Consequences:** vẫn không có tiền thật, không rút, không quy đổi, không trả creator. Bật PayOS thật hoặc thẻ thật cần review pháp lý/PCI riêng và ADR mới; khi đó đường thẻ giả lập phải bị gỡ.
- **Validation:** unit `TestCoinRules`, `TestGiftsVerticalOnly`, `TestGiftBanner`; integration `TestCoinTopups` (thưởng và voucher chỉ ở lần nạp đầu, voucher dùng một lần, replay cùng key, thẻ sai/hết hạn bị từ chối, PayOS chỉ settle sau khi PayOS báo PAID, một lần, chỉ người mua thấy; chưa có test nạp đầu đồng thời); E2E coin 33/33 (thẻ +1400+280 và voucher, gửi miễn phí, PayOS qua mock, banner thiết kế, live ngang không có quà).

## 3.26 GL-ADR-044 — GLITCH Live giai đoạn 1: Live Discovery, thumbnail, trang xem thích nghi (Accepted)
- **Status:** Accepted · **Date:** 2026-12-01.
- **Context:** owner yêu cầu redesign toàn diện GLITCH Live (Discovery, Watching, Creator Studio, chat, quà, tương tác). Owner chốt: làm theo giai đoạn, giai đoạn 1 trước; thumbnail là snapshot tự động.
- **Audit (2026-12-01):**
  - IMPLEMENTED: vòng đời broadcast, dọc/ngang, camera hoặc chia sẻ màn hình, cohost ≤ 8, chat lane (chat, reaction gộp, đếm người xem, slow mode), moderation (timeout/ban chat, ban xem, tắt quà), share, quà/Coin/banner.
  - PARTIAL trước giai đoạn này: `topic_key` có cột nhưng API không nhận/trả; Discovery của Community không ingest `broadcast.*`.
  - PLANNED: pinned message, poll, Q&A, viewer list, top supporters/leaderboard, live goals, gift combo, raid, highlight/Magic Moments (cần recording), chọn chất lượng, lịch live (Upcoming).
- **Decision:**
  - Broadcast nhận `topic_key` (khoá taxonomy `category[.topic]`, kiểm định dạng) và trả `topic_key`, `thumbnail_at`, `cohosts` (chỉ là số đếm).
  - **Thumbnail:** watcher của Broadcast giành quyền chụp (`broadcast.broadcast_thumbnails.claimed_at`, cũ hơn 30 s mới giành lại được, nên nhiều replica không chụp trùng). Ffmpeg lấy 1 khung từ HLS qua đúng grant mà probe dùng, ra JPEG 480 px ≤ 200 KiB, lưu một dòng mỗi live (xoá theo broadcast). `GET /v1/broadcasts/{id}/thumbnail` dùng chung quy tắc với việc xem (ai xem được mới thấy), có ETag. BFF `/api/live/thumbnail/{id}` stream byte. Không có ffmpeg thì tắt thumbnail và thẻ dùng ảnh chủ đề.
  - **Discovery:** BFF `GET /api/bff/live/discover` gọi song song: danh sách live (Broadcast đã lọc quyền), sở thích và following (Identity). Phần cá nhân hoá lỗi thì vẫn trả trang không cá nhân hoá. Xếp hạng baseline ở web (`lib/live/discovery.ts`: người xem, sở thích, follow, độ mới); `rank` là điểm thay bằng ML sau này.
  - **Media:** cả trang Discovery chỉ có tối đa 1 preview tắt tiếng, LL-HLS, `capLevelToPlayerSize`, không bao giờ lấy ghế WebRTC. Preview chỉ chạy khi hiện trên màn hình, tab đang mở, không reduced motion, không data saver.
  - **Trang xem:** sidebar thu gọn được, khung theo đúng tỉ lệ video (dọc 9:16 cover, ngang/màn hình 16:9 contain, không crop), nền ambient, thông tin streamer (avatar + decoration, nameplate, follow, chủ đề, cộng đồng, người xem, thời lượng), theater, PiP, live trước/sau, trạng thái reconnecting/offline. Tab Live của Glints mở Discovery thay vì vào thẳng một live.
- **Consequences:** ảnh thumbnail nằm trong Postgres vì nhỏ và số live đồng thời bị giới hạn (`LIVE_MAX_CONCURRENT`). Ở quy mô lớn chuyển sang S3 + CDN, giữ nguyên endpoint. Ffmpeg chạy trong process API: tuần tự, mỗi live tối đa 1 lần/30 s, timeout 12 s.
- **Giai đoạn sau (PLANNED, mỗi giai đoạn có ADR/addendum riêng):**
  - 2: Live Chat (badge/decoration/nameplate trong chat, thẻ quà có artwork, pinned message, reply/mention, viewer list, auto-scroll thông minh, danh sách ảo hoá).
  - 3: Gift Experience (danh mục, combo, yêu thích, lịch phát hiệu ứng, âm lượng quà, tắt cinematic).
  - 4: Engagement (top supporters từ read model Commerce, goals, polls, Q&A, raid, highlight cần recording).
  - 5: Creator Studio (stream health, thống kê, ảnh bìa).
- **Validation:** unit `TestDiscoveryThumbnailsAndTopics`, integration `TestThumbnailsStore`, web `discovery.test.ts`, E2E 27/27 trên live thật (dọc + cohost, ngang chia sẻ màn hình, Discovery, xem, Glints, mobile).

## 3.27 GL-ADR-045 — GLITCH Live giai đoạn 2: Live Chat (Accepted)
- **Status:** Accepted · **Date:** 2026-12-01.
- **Context:** chat live trước đây chỉ là pub/sub. Người vào sau không thấy gì, không có trả lời, ghim, badge, nhắc tên, và quà chỉ là một dòng chữ vàng.
- **Decision:**
  - Chat chỉ sống trong lane, nên quá khứ gần của nó cũng ở lane. Mỗi broadcast có một list Redis có giới hạn (100 frame, 12 h) trên `redis-live`, dùng chung cho mọi node; `LPUSH + LTRIM + EXPIRE + PUBLISH` chạy trong một pipeline. `hello` gửi 50 tin gần nhất và tin đang ghim.
  - Trả lời: client gửi `reply_to`; lane tra trong history và tự trích (≤ 80 ký tự). Client không gửi được nội dung trích dẫn, nên không ai giả được lời người khác.
  - Ghim: ticket do Broadcast cấp thêm `role` (HOST/COHOST, giá trị khác bị bỏ). Chỉ stage mới ghim/bỏ ghim được; nội dung ghim lấy từ history của lane. Mỗi broadcast giữ 1 khoá ghim (12 h).
  - Badge Host/Co-host là `role` của người gửi, lane đóng dấu từ ticket.
  - Web: avatar có decoration, nameplate, badge; @mention (gợi ý từ người đang chat, tô sáng, dòng nhắc tới mình nổi bật); bảng emoji; thẻ quà có artwork theo tier (LEGENDARY viền vàng); "Đang trò chuyện" dựng từ chat; tự cuộn chỉ khi đang ở đáy, nếu không thì hiện nút "N tin nhắn mới"; giữ tối đa 200 dòng với `content-visibility: auto`.
- **Không làm (giữ quyết định cũ / PLANNED):** danh sách mọi người xem (GL-ADR-041 không có roster; muốn có cần sửa ADR đó); sticker trong live (sticker hiện thuộc community); báo cáo tin nhắn (chưa có API báo cáo); vai trò moderator riêng (moderation vẫn là host qua Broadcast).
- **Validation:** integration `TestLiveChatHistoryRepliesPins` (2 node, Redis thật: role giả bị bỏ, trích dẫn từ bản của lane, chỉ stage ghim được, người vào muộn ở node khác nhận history + ghim, bỏ ghim), web `chat.test.ts`, E2E 13/13 trên live thật.

## 3.28 GL-ADR-046 — Live engagement: goal, top tặng quà, bảng xếp hạng (Accepted)
- **Status:** Accepted · **Date:** 2026-12-01.
- **Context:** owner yêu cầu top tặng quà của phiên live, goal của phiên, và bảng xếp hạng live theo ngày/tuần dựa trên coin quà tặng.
- **Decision:**
  - Đặt ở **Commerce**, vì Commerce sở hữu sổ cái và `gift_sends`. Không có service mới, không đọc schema khác. Quyền xem và quyền host hỏi Broadcast qua internal gift-policy đã có (`may_watch`, `host_user_id`, `live`).
  - **Goal:** bảng `commerce.live_goals`, mỗi broadcast chỉ có một goal ACTIVE (partial unique). Chỉ host đặt hoặc kết thúc (người khác nhận 404), chỉ khi đang live. Tiến độ không lưu: tổng `total_units` của các gift COMMITTED từ `started_at`, đọc qua `idx_gift_sends_broadcast`. Đổi goal ghi outbox `live.goal_changed`; relay bắn `{"type":"goal"}` (không kèm số) lên lane, client tự refetch.
  - **Top tặng quà:** GROUP BY sender trên gift của broadcast, top 10.
  - **Bảng xếp hạng:** creator theo coin nhận, người ủng hộ theo coin tặng; ngày tính từ 00:00 giờ Việt Nam, tuần từ thứ Hai. Index một phần có INCLUDE `idx_gift_sends_committed_created`, quét chỉ trên index. Cache trong process 30 s mỗi cửa sổ.
  - Quà bị hoàn không bao giờ được tính. Quà voucher (miễn phí) được tính theo giá của quà.
  - BFF gateway cho Commerce thêm PUT/DELETE (cho goal). Commerce vẫn quyết định ai được làm.
- **Consequences:** ở quy mô lớn, truy vấn gộp trên cửa sổ tuần sẽ chậm dần. Khi đó chuyển sang bảng rollup do một consumer outbox idempotent cập nhật (không làm trong transaction gửi quà để tránh hot row của host nổi tiếng), giữ nguyên API.
- **Addendum (owner, 2026-12-01): goal theo quà.** Host đặt goal bằng các món quà cụ thể và số lượng mỗi món (tối đa 5 món, mỗi món 1 lần), bằng Coin, hoặc cả hai. Goal chỉ đạt khi mọi phần đều đạt. Migration 00006 cho `target_coins` được NULL và thêm `commerce.live_goal_items` (PK `(goal_id, gift_id)`, `target_qty`, `position`). Quà phải đang ACTIVE lúc đặt. Tiến độ mỗi món là tổng `quantity` của gift COMMITTED từ khi goal bắt đầu. Web: studio có hai chế độ "Theo quà"/"Theo Coin" với bộ chọn quà; thanh goal hiện hình mỗi món kèm n/mục tiêu và dấu ✓, đặt dưới vùng banner huyền thoại để hai thứ không đè nhau.
- **Validation:** integration `TestLiveEngagement` (Postgres thật: chỉ host đặt goal, tiến độ chỉ tính từ lúc đặt, hoàn tiền bị loại, người không được xem nhận 404, một goal ACTIVE, cửa sổ ngày/tuần theo giờ VN, 3 frame goal), E2E 14/14 trên live thật.

## 4. Cách thêm/sửa ADR

Mỗi thay đổi quan trọng, tạo PR chứa:

```markdown
## GL-ADR-XXX — <Title>
- Status: Proposed | Accepted | Superseded | Rejected
- Date: YYYY-MM-DD
- Context: <business invariant, data, NFR, dependencies>
- Decision: <đúng một quyết định chính>
- Alternatives considered: <option, reason rejected>
- Consequences: <cost, complexity, failure modes>
- Validation: <tests, metrics, plan, benchmark>
- Rollback / migration: <safe transition>
- Sources: <FR/NFR/entity/related ADR>
- Supersedes: <ID if any>
```

**Agent instruction:** Nếu nhiệm vụ đòi quyết định thuộc `Open`, đưa 2–3 phương án kèm trade-offs và hỏi user trước khi implement hành vi khó đảo ngược. Không coi quyết định của model là ADR được approve.


## 3.29 GL-ADR-047 — Bảng xếp hạng đầy đủ: read model Redis, Bảng vàng, phần thưởng (Accepted)

**Bối cảnh.** GL-ADR-046 chỉ có bảng ngày/tuần, truy vấn trực tiếp Postgres và cache 30 s trong process. Người xem không biết hạng của mình, không có lịch sử, không có phần thưởng.

**Quyết định.**
- **Kỳ:** ngày, tuần (từ thứ Hai), tháng theo giờ Việt Nam, và mọi thời điểm (từ `Epoch` 2025-01-01).
- **Read model:** mỗi kỳ và mỗi phía là một Redis ZSET `cm:lb:{SIDE:fromUnix}` (giữ tối đa 10 000 hạng), kèm HASH số quà, cờ đã dựng và cờ còn mới (TTL 60 s cho kỳ đang mở, 7 ngày cho kỳ đã đóng).
  - Relay của Commerce xoá cờ "còn mới" của các kỳ bị ảnh hưởng khi có `gift.sent` / `gift.refunded`. `gift.refunded` nay mang `sent_at` của lượt tặng gốc.
  - Lần đọc tiếp theo dựng lại bảng từ Postgres dưới khoá `SET NX PX 3000`, nên tối đa một lần dựng mỗi 3 s cho mỗi bảng trên mọi replica. Người khác vẫn được phục vụ dữ liệu cũ trong lúc đó.
  - Redis lỗi thì hạ cấp: đọc thẳng Postgres (cache 30 s), không có "hạng của tôi".
- **API:** `GET /v1/leaderboards` trả thêm `me {rank, coins, gifts, to_next, beyond}` và `prev_rank` từng dòng (hạng ở kỳ trước). Thêm `GET /v1/leaderboards/hall` (top 3 các kỳ đã đóng, kèm mức thưởng) và `GET /v1/leaderboards/titles?user_ids=` (danh hiệu gần nhất, tối đa 50 người).
- **Đóng kỳ:** `cmd/outbox-relay` chạy `CloseDue` mỗi phút, nhìn lại 3 kỳ mỗi loại. Mỗi kỳ và mỗi phía được đóng trong **một transaction**:
  - chèn `leaderboard_closures` (PK là chốt idempotent);
  - lấy top 3 từ `gift_sends`;
  - trả thưởng bằng bút toán kép từ `GrantSource` (`LEADERBOARD_REWARD`, unique theo `business_id` = id người thắng), khoá ví theo thứ tự id;
  - ghi `leaderboard_winners`.
- **Phần thưởng** (`flares.Rewards`, cho cả nhà sáng tạo và người ủng hộ): tuần 300/200/100 Coin, tháng 1000/600/300 Coin, ngày không thưởng. Đây là credits giả lập, không phải tiền thật.

**Hệ quả.**
- Bảng luôn đúng theo Postgres. Redis mất dữ liệu chỉ tốn một truy vấn dựng lại.
- Lần chạy đầu tiên đóng bù 3 kỳ gần nhất mỗi loại và trả thưởng cho các kỳ đó.
- Trang bảng xếp hạng tự làm mới mỗi 5 s, nên quà mới hiện sau khoảng 3–8 s. Đẩy qua socket cần một topic công khai trong hub realtime, ghi trong mục việc tiếp theo.
- Tổng hợp all-time quét toàn bộ `gift_sends` đã COMMITTED qua index covering. Khi khối lượng lớn sẽ cần bảng rollup.


## 3.30 GL-ADR-048 — Moderation live đầy đủ (Accepted)

**Quyết định.**
- **Moderator:** host chỉ định bằng `POST /v1/broadcasts/{id}/moderators {user_id, active}` (tối đa 20; host không tự chỉ định mình).
  - Vai trò lưu ở `broadcast_roles` (`MODERATOR`, ACTIVE hoặc REMOVED). Ticket mang `role: MODERATOR`.
  - Broadcast phát frame `moderation/MODERATOR` lên lane; lane đổi vai trò của các socket đang mở ngay lập tức (không ghi đè HOST hay COHOST).
  - Moderator được ban, timeout, mời ra và gỡ các hạn chế đó (`Moderate` đã cho phép từ trước), ghim và xoá tin.
- **Bảng kiểm duyệt:** `GET /v1/broadcasts/{id}/moderation`, chỉ host và moderator gọi được, người khác nhận 404. Trả về `{slow_mode_seconds, gifts_enabled, gifts_allowed, moderators[], restricted[{user_id, kind CHAT|WATCH, action, until?, by, at}]}`. Hạn chế được tính từ hành động mới nhất của mỗi người theo từng loại (DISTINCT ON); timeout đã hết hạn thì bị loại.
- **Xoá tin:** frame client `{"type":"delete","id"}` (host, cohost, moderator). Lane:
  - thêm id vào `rt:live-del:{id}` (SET, TTL bằng lịch sử);
  - phát `{"type":"deleted","id","by"}` cho mọi người;
  - bỏ ghim nếu tin đó đang được ghim;
  - không phát lại tin đó trong lịch sử, không cho trích dẫn hay ghim nó nữa.
- **Web:**
  - Menu trên từng dòng chat: xoá, khoá chat 1 phút/10 phút/1 giờ, tắt chat, mời ra, đặt hoặc gỡ moderator (chỉ host). Menu có cả trên trang xem live cho moderator.
  - Người bị timeout hoặc ban thấy ngay trạng thái và giờ hết hạn, rồi tự chat lại được khi hết.
  - Bảng Moderation trong studio: chế độ chậm, danh sách moderator, danh sách hạn chế kèm nút "Gỡ".

**Hệ quả.** Việc xoá tin không có dòng audit trong Broadcast. Nếu cần audit, lane sẽ gửi sự kiện tới Broadcast; đây là đề xuất, chưa làm.


## 3.31 GL-ADR-049 — Nền observability và resilience (Accepted)

**Bối cảnh.** Trước ADR này không service nào có trace, metric hay log có cấu trúc. Lỗi phụ thuộc làm mỗi request treo tới hết timeout. Sự kiện outbox lỗi được retry mãi.

**Quyết định.**
- **Package `internal/platform/obs`** (nguồn ở Commerce, các service khác copy và CI kiểm lệch):
  - `Setup`: slog JSON có `trace_id`; OTLP/HTTP trace khi có `OTEL_EXPORTER_OTLP_ENDPOINT`, lấy mẫu ParentBased.
  - `HTTP`: server span và metric RED theo route pattern.
  - `ServeMetrics`: `/metrics` trên loopback, không route qua Traefik.
  - `Client`: truyền `traceparent`.
  - `Breaker` (gobreaker): mở sau 5 lỗi liên tiếp, hoặc ≥ 50 % của ≥ 20 lời gọi trong 30 s; mở 10 s; `Benign` cho các câu trả lời hợp lệ.
- **Outbox Commerce:** sau 10 lần gửi lỗi, sự kiện thành `dead_letter` (`next_attempt_at = infinity`). Có metric `outbox_dead_letters` và `outbox_oldest_pending_seconds`, API nội bộ để liệt kê và phát lại.
- **SLO và luật:** `docs/architecture/slo.md` và `deploy/docker/observability/rules/slo.yml`. Profile compose `obs` (Jaeger, Prometheus 2 ngày, Grafana; đều giới hạn RAM); `pnpm dev:up -- -WithObs`.

**Hệ quả.**
- Commerce và Broadcast đã có log, trace và metric. Lỗi Broadcast làm gửi quà fail nhanh thay vì treo.
- Mỗi service mới phải gắn `obs` theo §5 của `slo.md`.
- Phần còn lại ghi ở §6: các service khác, BFF, trace qua outbox, span DB.


## 3.32 GL-ADR-050 — Module Go dùng chung cho hạ tầng kỹ thuật (Accepted)

- **Ngày:** 2026-12-02
- **Bối cảnh:** GL-ADR-049 đặt `obs` trong `services/commerce/internal/platform/obs` và cho các service khác copy, kèm script kiểm lệch. Khi 13 deployable cần cùng logging, trace, metric, CloudEvents và saga, cách copy tạo ra 13 bản phải sửa cùng lúc. GL-ADR-003 cấm gộp *domain* vào module chung, nhưng không cấm hạ tầng kỹ thuật.
- **Quyết định:**
  - Tạo module `github.com/devcldkai229/glitch/libs/go/platform` (go 1.25) gồm ba package:
    - `obs`: log slog JSON có `trace_id`; trace OTLP khi có `OTEL_EXPORTER_OTLP_ENDPOINT`; metric RED theo route pattern; `/metrics` trên loopback; `Client` truyền `traceparent`; `NewBreaker` cùng `Benign`.
    - `events`: CloudEvents và trace qua outbox (GL-ADR-051).
    - `saga`: orchestrator (GL-ADR-054).
  - Mỗi service khai `require … v0.0.0` và `replace => ../../libs/go/platform`.
  - Dockerfile build từ gốc repo, dùng `.dockerignore` ở gốc.
  - Nx project `go-platform` có các target lint/vet/test-unit và nằm trong `implicitDependencies` của mọi Go service: đổi module thì CI chạy lại mọi service.
- **Quy tắc:** module không import service nào và không chứa kiểu nghiệp vụ. `tools/arch-check.mjs` kiểm cả hai điều này.
- **Phương án đã cân nhắc:**
  - Tiếp tục copy: các bản lệch dần.
  - Publish module có version: thừa trong một monorepo.
  - `go.work`: build của từng service sẽ phụ thuộc trạng thái workspace.
- **Hệ quả:**
  - Mọi service cùng lên mức tối thiểu của module (otel v1.38, prometheus v1.23, pgx v5.7).
  - Đổi API của module là breaking change cho cả repo, nên giữ API nhỏ.
- **Kiểm chứng:**
  - `nx run go-platform:test-unit`.
  - Build Docker của Commerce và Payment từ gốc repo.
  - 13/13 service dùng `obs`.
- **Thay thế:** phần "copy package" của GL-ADR-049.

## 3.33 GL-ADR-051 — CloudEvents và trace xuyên outbox (Accepted)

- **Ngày:** 2026-12-02
- **Bối cảnh:** sự kiện chỉ mang attribute `event_type` tự đặt. Trace dừng ở transaction ghi outbox, nên không thấy được đường đi request → relay → consumer.
- **Quyết định:**
  - Khi ghi outbox, service lưu `traceparent` của span hiện tại vào cột `trace_parent` (các migration `*_outbox_trace`).
  - Relay publish theo **CloudEvents 1.0 binary mode**, tổng cộng ≤ 10 attribute (giới hạn của SNS/SQS):
    - `ce_specversion`;
    - `ce_id` (bằng id outbox);
    - `ce_source` (`glitch/<service>`);
    - `ce_type`, `ce_time`;
    - `traceparent`;
    - `event_type` cũ.
  - Consumer gọi `events.Extract` để mở span con.
  - Callback HTTP (Payment gọi service chủ) dùng **structured mode** (`application/cloudevents+json`).
  - Hành động hoàn tất sau một bước bất đồng bộ (Broadcast chuyển LIVE sau watcher) lưu `start_trace_parent`, để `broadcast.started` nối vào trace của người bấm Go live.
- **Phương án đã cân nhắc:**
  - EventBridge schema registry: cần AWS thật.
  - Envelope tự chế: không theo chuẩn.
- **Hệ quả:**
  - Filter policy cũ vẫn chạy vì `event_type` được giữ.
  - Consumer chưa đọc `ce_*` vẫn hoạt động.
- **Kiểm chứng:**
  - `events_test.go`.
  - Trace thật trên Jaeger: web-bff → commerce → broadcast, và broadcast `/start` → relay → notification consumer.

## 3.34 GL-ADR-052 — Contract và fitness function trong CI (Accepted)

- **Ngày:** 2026-12-02
- **Quyết định:**
  - `contracts/openapi/<service>.yaml` ghi các route public (`/v1/*`). `tools/contracts-check.mjs` so với các pattern `"METHOD /v1/..."` trong code và báo:
    - route chưa có trong tài liệu;
    - route trong tài liệu đã không còn trong code.
  - `contracts/asyncapi/<service>.yaml` ghi `x-event-type`. Mỗi loại sự kiện phải có trong code của chính service đó.
  - `tools/arch-check.mjs` kiểm:
    - bounded context: không import `internal/` của service khác;
    - `domain` không import GORM, HTTP, AWS hay pgx;
    - layering theo baseline 140 import cũ (`tools/arch-baseline.json`); baseline chỉ được giảm, không được tăng;
    - không SQL nào chạm schema của service khác;
    - wiring chỉ nằm trong `cmd/`;
    - `libs/go/platform` không phụ thuộc service nào.
  - Cả hai script chạy trong CI, không cần dependency và chạy được trên Linux.
- **Phương án đã cân nhắc:** sinh code từ OpenAPI (oapi-codegen) chặt hơn, nhưng phải viết lại các handler đang có. Có thể áp dụng dần cho từng service khi service đó thay đổi.
- **Hệ quả:**
  - Hiện mới có:
    - OpenAPI cho Commerce và Broadcast;
    - AsyncAPI cho Broadcast, Commerce và Payment.
  - Các service khác bổ sung khi sửa route.
  - Script đọc YAML theo dòng (thụt lề 2 dấu cách), không phải parser đầy đủ.
- **Kiểm chứng:**
  - `node tools/contracts-check.mjs` cho ra: broadcast 17 route, commerce 15 route, broadcast 2 sự kiện, commerce 3 sự kiện, payment 5 sự kiện.
  - `node tools/arch-check.mjs` sạch.

## 3.35 GL-ADR-053 — Payment Service (Accepted)

- **Ngày:** 2026-12-02
- **Bối cảnh:** Commerce (Coin) và Subscription (gói) đều tự gọi PayOS và tự kiểm thẻ. Có hai nơi thu tiền thì cả hai nơi phải tự lo idempotency, hết hạn và hoàn tiền với nhà cung cấp.
- **Quyết định:** tạo `services/payment` (:8096, schema `payment`). Service chỉ có route internal và không đi qua Traefik.
  - **Payment intent:**
    - idempotent theo `(owner, owner_ref)`;
    - trạng thái: PENDING → SUCCEEDED, FAILED, CANCELLED hoặc EXPIRED; từ SUCCEEDED có thể sang REFUNDED.
  - **Phương thức:**
    - Thẻ giả lập: kiểm Luhn, CVC, tên, MM/YY; chỉ lưu hãng thẻ và 4 số cuối.
    - PayOS (mock ở local). `GET …?refresh=1` hỏi lại PayOS.
  - **API:**
    - `POST /internal/v1/intents`;
    - `GET /internal/v1/intents/{id}`;
    - `POST …/cancel`;
    - `POST …/refund`.

    Mọi route xác thực bằng `X-Glitch-Internal-Key`.
  - **Báo cho service chủ:**
    - Mỗi lần đổi trạng thái được ghi outbox trong cùng transaction.
    - Relay POST một CloudEvent structured tới callback của owner, kèm key và `traceparent`, có backoff.
    - Sau 12 lần lỗi, sự kiện thành dead letter.
    - Một job quét chuyển intent PENDING quá hạn sang EXPIRED.
  - **Sự kiện:** `payment.succeeded`, `payment.failed`, `payment.cancelled`, `payment.expired`, `payment.refunded` (`contracts/asyncapi/payment.yaml`).
- **Phạm vi phase 1:** chỉ nạp Coin của Commerce. Subscription vẫn dùng PayOS và kho thẻ riêng của nó (GL-ADR-028) cho tới phase 2.
- **Phương án đã cân nhắc:**
  - Mỗi service tự thu tiền: logic bị trùng lặp.
  - Thu tiền trong Commerce: Subscription sẽ phải phụ thuộc domain Coin.
- **Hệ quả:**
  - Thêm một deployable và một bước gọi mạng. Client trong Commerce có breaker và timeout 8 s.
  - Không có tiền thật. Dùng PayOS thật cần duyệt riêng.
- **Kiểm chứng:**
  - Unit và integration test của Payment.
  - Integration test của Commerce dùng Payment giả.
  - E2E `tools/e2e/scenarios/e2e_payment_saga.py` đạt 15/15.

## 3.36 GL-ADR-054 — Saga orchestration bền vững (Accepted)

- **Ngày:** 2026-12-02
- **Bối cảnh:** nạp Coin là một giao dịch phân tán: thu tiền ở Payment và cộng Coin ở Commerce. Nếu request chết giữa hai bước, người dùng đã trả tiền nhưng không nhận được Coin. Không dùng được 2PC giữa các schema độc lập.
- **Quyết định:** dùng orchestration (không dùng choreography), trong package `libs/go/platform/saga`.
  - **Trạng thái** nằm ở `<schema>.saga_instances` và `saga_steps` của service chủ (DDL `saga.Schema`, đặt trong migration của service).
  - **Bước:**
    - `Do` trả về một trong bốn kết quả:
      - `Done`;
      - `Wait(deadline)`;
      - `Retry(err)`: backoff có jitter, `MaxAttempts` mặc định 8;
      - `Fail`.
    - Khi `Fail` hoặc quá hạn, các `Compensate` chạy theo thứ tự ngược và saga thành COMPENSATED.
    - Nếu bù trừ lỗi quá 20 lần, saga thành FAILED và cần người xử lý.
  - **Lease:**
    - Mỗi instance được claim bằng `FOR UPDATE SKIP LOCKED`, lease 30 s. Một tiến trình chết thì tiến trình khác tiếp tục khi lease hết hạn.
    - Instance đang `Wait` sẽ nhả lease, để `Signal` claim được ngay.
  - **Kích hoạt:**
    - Request gọi `Start`, chạy đồng bộ tới bước chờ đầu tiên.
    - `Signal` từ callback.
    - `Tick` mỗi 2 s trong `cmd/outbox-relay`: retry, xử lý deadline, phục hồi sau crash.
  - **Metric:** `saga_transitions_total{service,saga,step,phase,outcome}`.
- **Saga `topup.v1` (Commerce):**
  1. `attach_intent`: tạo intent ở Payment và gắn vào đơn. Bù trừ: huỷ intent còn PENDING và đóng đơn.
  2. `await_payment`: chờ tối đa 20 phút, mỗi lần chạy thì đọc lại Payment. Bù trừ: hoàn tiền nếu intent đã SUCCEEDED.
  3. `credit_coins`: ghi bút toán ledger, idempotent theo đơn, `MaxAttempts` 20.

  Callback `POST /internal/v1/payment-events` khởi động saga nếu saga chưa có (request gốc chết sau khi tạo intent), nếu không thì signal saga đó.
- **Phương án đã cân nhắc:**
  - Choreography thuần sự kiện: khó thấy trạng thái tổng và khó bù trừ.
  - Temporal hoặc Step Functions: thêm hạ tầng nặng, hoặc cần AWS thật.
- **Hệ quả:**
  - Mọi bước phải idempotent, vì bước có thể chạy lại sau crash.
  - Orchestrator và các bước phải dùng chung một đồng hồ (`o.Now = svc.Now`); test đã bắt được lỗi lệch đồng hồ.
  - Saga thứ hai đã lên kế hoạch: mua gói cosmetic bằng Coin.
- **Kiểm chứng:**
  - `saga_test.go` chạy trên Postgres thật: các bước, retry, wait/signal, deadline, bù trừ, lease.
  - Integration test nạp Coin:
    - thẻ;
    - PayOS;
    - sự kiện đến hai lần nhưng chỉ cộng một lần;
    - quá hạn thì bù trừ và huỷ intent.
  - E2E 15/15.

## 3.37 GL-ADR-055 — Đẩy cập nhật bảng xếp hạng qua socket (Accepted)

- **Ngày:** 2026-12-02
- **Bối cảnh:** GL-ADR-047 làm trang bảng xếp hạng tự poll mỗi 5 s (widget ở Discovery thì 60 s). Cách này tốn request khi không có gì thay đổi, và người xem vẫn thấy quà trễ.
- **Quyết định:** dùng mẫu "tín hiệu, không kèm dữ liệu".
  - Relay của Commerce, sau khi đánh dấu các bảng bị ảnh hưởng là cũ (`gift.sent`, `gift.refunded`) hoặc sau khi đóng kỳ, publish `{"type":"board"}` lên `rt:live:board` trên redis-live.
  - Live lane (`cmd/live`) mở `GET /live/board`:
    - mỗi node subscribe một lần, gộp tín hiệu thành tối đa một tín hiệu mỗi giây;
    - socket chỉ một chiều: client gửi frame nào thì socket bị đóng;
    - tối đa 10 000 socket mỗi node, quá thì trả 503;
    - chỉ nhận origin trong `WS_ALLOWED_ORIGINS`.
  - Socket không cần ticket vì frame không chứa hạng, id hay số Coin. Dữ liệu vẫn đọc qua API có xác thực của Commerce (BFF).
  - Web (`src/lib/live/board-socket.ts`): mỗi trang dùng chung một socket khi có bảng xếp hạng đang hiển thị, reconnect theo backoff có jitter (tối đa 30 s). Mỗi tín hiệu làm mới query `leaderboard` và `leaderboard-hall`. Khi socket mở, timer giãn ra 60 s và chỉ còn vai trò dự phòng.
- **Phương án đã cân nhắc:**
  - Topic công khai trong hub realtime chính: hub đánh khoá theo UUID và kiểm quyền Community cho mỗi lần sub, còn Commerce lại không dùng Redis của hub.
  - Đẩy luôn dữ liệu bảng qua socket: mỗi người xem có "hạng của tôi" riêng, nên dữ liệu không dùng chung được và dễ lộ thông tin.
- **Hệ quả:**
  - Một đợt tặng quà dồn dập chỉ làm mỗi trang refetch tối đa một lần mỗi giây. Lần dựng lại read model vẫn bị khoá 3 s như GL-ADR-047.
  - Lane hỏng thì trang tự quay về poll.
- **Kiểm chứng:**
  - Integration `TestLiveBoard`: hai node; 20 tín hiệu gộp lại thành 1; frame không có dữ liệu.
  - E2E `tools/e2e/scenarios/e2e_board_push.py` đạt 7/7: tín hiệu tới khoảng 2 s sau khi tặng quà, trang refetch nhờ tín hiệu chứ không phải nhờ timer.

## 3.38 GL-ADR-056 — Báo cáo tin nhắn và hàng đợi kiểm duyệt (Accepted)

- **Ngày:** 2026-12-02
- **Bối cảnh:** menu tin nhắn có mục "Báo cáo" bị khoá với dòng "sắp ra mắt". Người kiểm duyệt không có chỗ nào để nhận báo cáo từ thành viên.
- **Quyết định:**
  - **Chủ sở hữu:** Messaging, vì tin nhắn là aggregate của Messaging.
    - Bảng `messaging.message_reports` (migration 00019), FK tới `messages` trong cùng schema.
    - `community_id` được copy từ tin nhắn, nên hàng đợi không phải hỏi schema khác.
    - Ràng buộc: UNIQUE `(message_id, reporter_id)`; lý do kiểu `text + CHECK` (SPAM, HARASSMENT, HATE, SEXUAL, VIOLENCE, SELF_HARM, MISINFORMATION, OTHER); ghi chú ≤ 500 ký tự; trạng thái OPEN, DISMISSED hoặc ACTIONED; `resolved_at` có khi và chỉ khi trạng thái khác OPEN.
  - **Người báo cáo:**
    - Phải đọc được kênh (VIEW_CHANNEL, READ_HISTORY).
    - Không báo cáo được tin của chính mình (422 `OWN_MESSAGE`).
    - Không báo cáo được DM hay tin đã xoá (422 `NOT_REPORTABLE`).
    - Lý do OTHER bắt buộc có ghi chú.
    - Tối đa 20 báo cáo mỗi giờ.
    - Báo cáo lại cùng tin trả 200 kèm `already_reported`; báo cáo đầu tiên được giữ nguyên.
  - **Người kiểm duyệt:** là người được Community cấp MANAGE_MESSAGES trên kênh của tin nhắn. Community vẫn là nơi quyết định quyền (GL-ADR-002/010).
    - `GET /v1/communities/{id}/reports?state=OPEN|ACTIONED|DISMISSED`:
      - lấy các kênh có báo cáo, gọi CheckBatch và chỉ giữ kênh người gọi kiểm duyệt;
      - gộp theo tin nhắn: báo cáo mới nhất, số báo cáo và các lý do;
      - kèm tin nhắn đã enrich; keyset theo `(created_at, id)`.
      - Ai không kiểm duyệt kênh nào thì nhận danh sách rỗng.
    - `POST /v1/reports/{id}/resolve {action: DISMISS | DELETE_MESSAGE}`:
      - người không có quyền nhận 404;
      - DELETE_MESSAGE chạy đúng luồng xoá của moderator (tombstone, outbox `message.deleted`);
      - một quyết định đóng mọi báo cáo OPEN của tin nhắn đó.
    - Danh tính người báo cáo không bao giờ được trả về.
  - **Web:**
    - Menu tin nhắn mở hộp thoại báo cáo: 8 lý do, ghi chú, đoạn trích tin nhắn.
    - Settings → Moderation được thiết kế lại: phần đầu trang, thẻ "Tin nhắn bị báo cáo" có ba tab, xoá xác nhận bằng hai lần bấm, trạng thái hiện inline. Thẻ "Xử lý thành viên" bỏ dòng chữ kỹ thuật cũ.
    - Mục Moderation hiện cho cả người chỉ có MANAGE_MESSAGES.
- **Lỗi tìm ra khi kiểm thử thật** (sửa cùng đợt):
  - Client authz của Messaging dùng chung cache cho `CheckBatch` và `Check`. Kết quả batch chỉ có `allowed`, không có community, trạng thái kênh, slow mode hay mute. Vì vậy một `Check` chạy sau batch có thể:
    - trả 404 cho kênh mà người gọi đang kiểm duyệt (pin và resolve của chủ community đều lỗi);
    - về lý thuyết bỏ qua trạng thái bị mute.

    Cách sửa: tách khoá cache (`b|…`), kèm unit test hồi quy.
  - Cổng metrics của Identity (9081) và Community (9082) trùng với cổng gRPC của chính chúng (lỗi từ commit observability 5c76cd7). gRPC không bind được, nên Community và Subscription trả 503 khi resolve người dùng. Metrics chuyển sang 9181 và 9182, và `tools/arch-check.mjs` thêm luật 7: mỗi cổng loopback mặc định chỉ được một binary bind.
- **Phương án đã cân nhắc:**
  - Đặt báo cáo trong Community: Community sẽ phải đọc nội dung tin nhắn.
  - Tạo service Moderation riêng: chưa đủ lý do để thêm một deployable (AGENTS.md).
- **Hệ quả:**
  - Chưa có thông báo realtime cho người kiểm duyệt; hàng đợi tự làm mới mỗi 30 s.
  - Báo cáo DM chưa có người xử lý (cần một nhóm kiểm duyệt của nền tảng).
- **Kiểm chứng:**
  - Integration `TestMessageReports` (Postgres thật): các ca phủ định gồm tin của mình, người ngoài, kênh không đọc được, kênh khác, tài khoản không active, DM, lý do sai; phạm vi kiểm duyệt theo kênh; một quyết định đóng mọi báo cáo; xoá với tư cách moderator.
  - Unit `TestAuthzClientOverGRPC` (cache).
  - E2E `tools/e2e/scenarios/e2e_message_report.py` đạt 16/16, hai tài khoản.

## 3.39 GL-ADR-057 — Mua gói cosmetic bằng Coin (Accepted)

- **Ngày:** 2026-12-02
- **Bối cảnh:** gói có giá do designer tạo (GL-ADR-035) chỉ hiện chữ "Sắp mở bán". Ví Coin (GL-ADR-042/043) và saga (GL-ADR-054) đều đã có sẵn.
- **Quyết định:**
  - **Giá:** Cosmetics giữ giá niêm yết (VND hoặc USD). Giá Coin tính theo `Price.Coins()`: VND chia cho 380 (giá một Coin, GL-ADR-043); USD quy đổi theo tỉ giá cố định 25.000 đ; luôn làm tròn lên. Catalog trả thêm `price_coins`. Đây là credits giả lập, không phải tiền thật.
  - **API nội bộ của Cosmetics** (internal key):
    - `GET /internal/v1/packs/{slug}/offer?user_id=`: giá, trạng thái, số món, số món người dùng đã có.
    - `POST /internal/v1/packs/{slug}/grants {user_id, order_id}`:
      - cấp mọi món với `source_type ORDER` và `grant_key order:{order}:{item}`, nên idempotent; inventory được cập nhật trong cùng transaction;
      - gói đã retire hay chưa có giá thì trả 409, trừ khi đơn đó đã được cấp trước đó.
  - **Commerce:**
    - `commerce.pack_orders` (migration 00010): UNIQUE `(user_id, idempotency_key)`; giá chốt lúc đặt; trạng thái PENDING, PAID, COMPLETED, REFUNDED hoặc FAILED; ràng buộc giữa trạng thái và các giao dịch sổ cái liên quan.
    - Thêm tài khoản platform `SALES_SINK` và hai loại giao dịch `PACK_PURCHASE`, `PACK_REFUND`.
    - `POST /v1/pack-orders {pack}` (bắt buộc `Idempotency-Key`) và `GET /v1/pack-orders/{id}`.
    - Từ chối trước khi trừ tiền: `already_owned`, `not_for_sale`, 404 cho gói không tồn tại.
  - **Saga `packbuy.v1`:**
    1. `debit_coins`: khoá đơn rồi khoá ví người mua; số dư được kiểm khi đang giữ khoá. Thiếu Coin thì đơn FAILED với mã `INSUFFICIENT_COINS` và không có gì phải hoàn. Bù trừ: hoàn Coin bằng một giao dịch đảo chiều mới.
    2. `grant_items`: Cosmetics cấp vật phẩm. Lỗi tạm thời thì retry (tối đa 12 lần, relay chạy tiếp). Cosmetics từ chối thì Fail, dẫn tới hoàn Coin; đơn thành REFUNDED với mã `GRANT_FAILED`.
    3. `complete`.
  - **Web:**
    - Thẻ gói hiện giá Coin. Hộp thoại gói và Studio có nút "Mua".
    - Hộp thoại xác nhận hiện giá, số dư trước và sau khi mua. Thiếu Coin thì mở hộp thoại nạp Coin.
    - Mỗi lần mua dùng một key, được giữ lại khi retry. Mua xong thì mặc gói ngay.
- **Phương án đã cân nhắc:**
  - Cosmetics tự trừ Coin: Cosmetics sẽ phải ghi vào sổ cái của Commerce.
  - Choreography qua sự kiện: khó hoàn tiền khi không cấp được vật phẩm.
- **Hệ quả:**
  - Tỉ giá USD là chính sách giả lập. Đổi tỉ giá thì giá Coin của gói USD đổi theo, nhưng đơn đã đặt vẫn giữ giá cũ.
  - Chưa có thu nhập cho designer: Coin nằm ở `SALES_SINK`.
- **Kiểm chứng:**
  - Commerce `TestPackPurchases` (Postgres thật):
    - mua và retry cùng key;
    - key dùng cho gói khác;
    - thiếu Coin;
    - 4 lượt mua đồng thời, đúng 1 lượt thành công;
    - Cosmetics từ chối thì hoàn Coin (saga COMPENSATED, có giao dịch đảo chiều);
    - Cosmetics chậm thì Tick xử lý tiếp;
    - các trường hợp từ chối;
    - đối soát sổ cái ra 0.
  - Cosmetics: `TestDesignerStudioFlow` (offer, grant idempotent, retire) và unit `TestPackCoinPrice`.
  - E2E `tools/e2e/scenarios/e2e_pack_buy.py` đạt 17/17: designer phát hành gói 49.000 đ (129 Coin), người mua mua qua giao diện, bị trừ Coin một lần, nhận đủ 3 món và mặc gói; mua lại thì nhận 409; gói đã retire thì nhận 409; loadout của người mua được khôi phục sau test.

## 3.40 GL-ADR-058 — Thanh toán chịu lỗi: đối soát, hoàn tiền, webhook (Accepted)

- **Ngày:** 2026-12-02
- **Bối cảnh:**
  - Rà code cho thấy một lỗi làm mất tiền người dùng. Ở `topup.v1`, nếu người mua trả tiền đúng lúc saga tới deadline, bù trừ chỉ huỷ intent rồi đóng đơn FAILED: tiền đã thu nhưng không cộng Coin, cũng không hoàn.
  - Tiền về sau khi saga đã kết thúc bị bỏ qua.
  - PayOS sập thì intent quá hạn không bao giờ được đóng.
  - Payment chưa có webhook, chưa có log gọi PSP, chưa có bản ghi hoàn tiền.
  - Owner yêu cầu thiết kế theo bài "Từ số 0 đến hệ thống thanh toán" (Viblo), kết hợp saga.
- **Quyết định:**
  - **Không coi "không trả lời" là thất bại.** PSP timeout 5 s, GET retry 2 lần, có breaker. Tạo link mà không có câu trả lời thì intent vẫn PENDING với `link_state = UNKNOWN`; trả 202 cho owner. Reconciler hỏi PayOS theo `orderCode` (tính từ intent id):
    - link không tồn tại → FAILED `LINK_NOT_CREATED`;
    - link có tồn tại → huỷ link ở PayOS, intent CANCELLED `LINK_UNKNOWN`.
  - **Huỷ luôn thành công ở local.** Cancel hỏi PayOS trước; đã PAID thì trả về SUCCEEDED để owner hoàn tiền. PayOS không trả lời thì huỷ local, và intent vẫn nằm trong lịch đối soát.
  - **Provider truth wins.** CANCELLED/EXPIRED có thể sang SUCCEEDED (cờ `late`) khi PayOS xác nhận đã thu. Đơn đã đóng thì không mở lại: owner tự hoàn bằng saga `payrefund.v1`, key `late:<intent>`.
  - **PSP sập lâu:** quá hạn + 30 phút thì intent PENDING thành EXPIRED `PSP_UNREACHABLE` và vẫn được hỏi lại tới 7 ngày.
  - **Hoàn tiền là bản ghi riêng.** `payment.refunds` idempotent theo `(intent, key)`, mỗi intent chỉ có một refund đang sống, retry có backoff. Sau 12 lần thì FAILED, phát `payment.refund_failed` kèm cảnh báo page; operator retry qua API nội bộ. Ở local, refund là giả lập: thẻ giả lập, và mock PayOS (PayOS thật không có API refund công khai).
  - **Webhook theo bài viết.** Route public duy nhất của Payment là `POST /v1/webhooks/payos` (Traefik chỉ mở đúng path này):
    - xác minh HMAC so sánh constant-time; sai thì 401, tăng metric và ghi log, không ghi body;
    - đúng thì lưu vào inbox `payment.provider_events` (dedup theo `(provider, event id)`) và trả 200 ngay;
    - worker áp dụng sau: khoá intent, chuyển trạng thái có điều kiện, kiểm số tiền (lệch thì không áp dụng và cảnh báo);
    - redirect của người mua không bao giờ đổi trạng thái.
  - **Dấu vết:** `intent_transitions` lưu mọi lần chuyển trạng thái cùng nguồn; `provider_calls` lưu mọi lời gọi PSP, đã làm sạch.
  - **Hai kênh outbox:** callback cho owner, và bus (SNS) cho Notification. Notification tạo thông báo `PAYMENT` cho người trả tiền.
  - **Saga engine:**
    - bước lỗi được bù trừ trước, kể cả khi lỗi vì deadline;
    - `RetryForever` cho các bước không được bù trừ (cộng Coin, áp invoice, đóng đơn), báo `STUCK`;
    - có job quét đơn mồ côi;
    - `packbuy.v1` thu hồi grant (Cosmetics `POST /internal/v1/orders/{id}/revoke`) trước khi hoàn Coin.
  - **Client:**
    - một idempotency key cho mỗi ý định mua, lưu ở `sessionStorage`;
    - lỗi mạng, timeout hoặc 5xx thì giữ key; câu trả lời cuối thì bỏ key;
    - nút thanh toán khoá đồng bộ và hiện loading;
    - BFF chờ 15 s cho các route thanh toán.
- **Phương án đã cân nhắc:**
  - Coi timeout là FAILED: có thể thu tiền mà đơn đã đóng, không có ai hoàn.
  - Mở lại đơn khi tiền về muộn: trạng thái đơn khó lý giải, và với invoice thì có thể thu hai lần.
- **Hệ quả:**
  - Payment thêm 4 bảng (migration 00002). Worker có thêm reconciler, refund worker và inbox worker.
  - Mỗi lần chuyển trạng thái ghi hai dòng outbox khi bus bật.
- **Kiểm chứng:**
  - Integration test của Payment:
    - PSP timeout khi tạo;
    - huỷ khi PSP sập rồi tiền về muộn;
    - PSP sập quá hạn;
    - hoàn tiền: idempotent, bỏ cuộc, operator retry;
    - inbox webhook: trùng, sai số tiền, đơn lạ;
    - kênh bus;
    - kho thẻ.
  - Commerce: lỗi deadline (test hồi quy), tiền về muộn, đơn mồ côi, grant bị mất câu trả lời.
  - Unit test của saga engine.
  - E2E `tools/e2e/scenarios/e2e_payment_resilience.py`.

## 3.41 GL-ADR-059 — Subscription thu tiền qua Payment Service (Accepted)

- **Ngày:** 2026-12-02
- **Bối cảnh:**
  - Subscription vẫn tự gọi PayOS và giữ kho thẻ riêng (R-10).
  - `apply()` có thể đánh dấu attempt SUCCEEDED trong khi invoice không còn mở, tức là tiền đã thu mà không được áp vào đâu.
  - Event và settle nằm ở hai transaction khác nhau.
  - AutoCharge không claim, nên hai worker có thể cùng trừ tiền.
- **Quyết định:**
  - Mỗi payment attempt là một đơn, chạy saga `invoicepay.v1`:
    1. `create_intent` (owner `subscription`, `owner_ref` = attempt id);
    2. `await_payment` (20 phút);
    3. `apply_invoice`: một transaction, khoá subscription rồi invoice, ghi event một lần, attempt thành SUCCEEDED. Invoice không còn ISSUED thì Fail và bù trừ hoàn tiền (`DUPLICATE_PAYMENT`). Mỗi invoice chỉ được trả một lần.
  - Kho thẻ chuyển sang Payment (`payment.payment_methods`, migration 00003). Thêm lại cùng một thẻ thì trả về thẻ cũ. Subscription kiểm quyền (người dùng, hoặc quản trị community) rồi gọi API nội bộ; không giữ số thẻ và không giữ client PayOS.
  - Checkout từ chối cùng `Idempotency-Key` nhưng khác provider hoặc khác thẻ (409). PSP chậm thì trả 202 và client poll.
  - Renewal: key = hash(invoice, số thứ tự lần thử), nên nhiều worker cùng chạy chỉ tạo một attempt. Có job quét attempt mồ côi.
  - Payment gọi callback `POST /internal/v1/payment-events` bằng key riêng `SUBSCRIPTION_PAYMENT_EVENTS_KEY`.
  - Gỡ webhook, adapter PayOS, mock và domain thẻ khỏi Subscription. Bảng `subscription.payment_methods` cũ giữ lại theo nguyên tắc forward-only, đã đánh dấu deprecated.
- **Hệ quả:** thẻ test đã lưu trước đây ở Subscription phải thêm lại. Worker của Subscription mở metrics ở `:9286`.
- **Kiểm chứng:** integration test của Subscription:
  - thẻ: duyệt, từ chối, key bị dùng lại;
  - PayOS + thẻ trả trùng một invoice → hoàn khoản sau;
  - tiền về muộn sau khi hết hạn → hoàn;
  - trả đúng lúc deadline → hoàn;
  - AutoCharge đồng thời → một attempt;
  - attempt mồ côi được xử lý.

## 3.42 GL-ADR-060 — Cảnh báo gửi tới người (Slack) (Accepted)

- **Ngày:** 2026-12-02
- **Bối cảnh:** Alertmanager đã định tuyến page/ticket nhưng chưa có receiver (R-06). Owner yêu cầu cảnh báo khi webhook xác minh chữ ký thất bại liên tục, gửi về Slack.
- **Quyết định:**
  - Receiver `page` và `ticket` dùng `slack_configs` với `api_url_file: /etc/alertmanager/secrets/slack_webhook_url`. File này đã gitignore; mẫu nằm ở `slack_webhook_url.example`.
  - Template chỉ dùng label và annotation (không có dữ liệu request).
  - `page` gửi ngay và lặp mỗi giờ; `ticket` gom 5 phút và lặp mỗi 4 giờ.
  - Luật thanh toán nằm ở `rules/payment.yml` (xem [slo.md §6b](slo.md#payment)).
- **Hệ quả:**
  - URL Slack là bí mật, không bao giờ nằm trong repo. Thiếu file thì việc gửi thất bại (`alertmanager_notifications_failed_total`) nhưng UI vẫn hiển thị cảnh báo.
  - Chưa có lịch trực; cần khi có môi trường thật.
- **Kiểm chứng:** E2E gửi 6 webhook sai chữ ký. Cảnh báo firing trong Alertmanager, và Alertmanager gửi Slack thành công (`alertmanager_notifications_total{integration="slack"}` tăng, failed = 0).

## 3.43 GL-ADR-061 — Hệ thống observability: Collector, log, alert theo kênh (Accepted)

- **Ngày:** 2026-12-02
- **Bối cảnh:**
  - Đã có Prometheus, Jaeger, Grafana và Alertmanager (GL-ADR-049/060), nhưng log chỉ nằm trong file.
  - Chưa có correlation id xuyên service, chưa có trace gRPC, và alert chỉ có hai mức page/ticket.
  - Owner yêu cầu: hệ thống observability chuẩn, 6 kênh Slack, Alert Catalog, SLO Catalog, runbook, self-monitoring, và Definition of Done cho agent.
- **Quyết định:**
  - **Pipeline:**
    - Một OTel Collector (contrib 0.111.0) là gateway duy nhất: OTLP 4317/4318, đọc file log của service, `memory_limiter`, `filter/secrets`, queue `file_storage` bền vững.
    - Trace đi tới Jaeger; log đi tới Loki 3 (OTLP; nhãn chỉ gồm `service_name`, `service_instance_unit`, `deployment_environment`).
    - Metric vẫn để Prometheus pull.
    - Không dựng stack thứ hai.
  - **Log:**
    - Contract JSON (`docs/observability/logging-contract.md`).
    - `obs.NewRedactingHandler` lọc theo key và theo giá trị (JWT, bearer, Slack hook, AWS key, số thẻ Luhn).
    - `request_id`, `correlation_id` và `causation_id` đi theo baggage W3C.
  - **Trace:** `obsgrpc` cho gRPC; exemplar trên histogram latency.
  - **Metric nghiệp vụ:** `saga_open_instances`, `saga_open_oldest_seconds`, `saga_failed_instances`, `outbox_oldest_pending_seconds{service="payment"}`, `payment_webhook_oldest_pending_seconds`.
  - **Alert:**
    - Mọi alert có contract: `priority`, `severity`, `channel`, `owner`, `env`, `summary`, `impact`, `dashboard`, `logs`, `traces`, `runbook`.
    - Registry owner nằm trong Prometheus (`glitch:service_owner`).
    - Định tuyến tới 6 receiver Slack; P0/P1 được sao thêm sang `#alert-critical`.
    - Có 5 luật inhibition, alert thiếu dữ liệu (`TelemetryGap`), `Watchdog` luôn firing và `tools/obs-watchdog.py` ngoài stack.
    - Mỗi receiver đọc webhook từ file riêng (`secrets/slack_<receiver>`), đã gitignore.
- **Hệ quả:**
  - GL-ADR-060 (page/ticket) bị thay bằng priority và channel.
  - Monitoring không chặn request; đã đo khi Collector tắt.
  - Overhead p50 khoảng 6 µs, p99 khoảng 98 µs mỗi request.
  - Bổ sung cùng ngày: log JSON cho BFF và Python, `obs.Logf`, trace outbox cho Community và Messaging (R-12), tail sampling, client WebRTC stats.
  - 2026-12-03: span Python (search: HTTP, gRPC, asyncpg, Elasticsearch, model, SQS, chunker); Messaging và Community gửi `ce_*` + `traceparent` lên SNS. Tempo bị loại ở local (Jaeger đủ; Tempo sẽ là stack song song), kho trace production chọn cùng ADR triển khai.
  - Còn PLANNED: audit store tập trung (cần chốt retention), pager/on-call.
- **Kiểm chứng:** `tools/obs-verify.py --live` (promtool, amtool routing, inhibition trên Alertmanager tạm, contract, live), cộng các Go test của `obs`. Xem `docs/observability/definition-of-done.md` §3.

## 3.44 GL-ADR-062 — Interpreter (AI-10): dịch tin nhắn và phụ đề voice trực tiếp (Accepted)

- **Ngày:** 2026-12-03
- **Bối cảnh:**
  - Thiết kế AI-10 (`docs/architecture/ai/GLITCH_AI-10_Interpreter_Master_Design.md`) cần một chủ sở hữu.
  - Owner quyết định 2026-12-03: tách AI-10 và AI-11 thành hai service riêng, không gom các use case AI vào một service.
  - Người đọc bấm "Dịch" để dịch sang ngôn ngữ trong hồ sơ, và có thể bấm để nghe đọc to.
- **Quyết định:**
  - **Service** `services/interpreter`: Python 3.12 trên `glitch_ai`. Có hai unit: `interpreter-api` (8097, metric 9197) và `interpreter-worker` (metric 9297). Schema `interpreter`, migration goose.
  - **Dịch tin nhắn** (`POST /v1/translate`):
    - Interpreter đọc tin nhắn từ Messaging bằng chính token của người đọc, nên Messaging vẫn là authority về quyền đọc (kênh community và DM).
    - Kênh community: tôn trọng `ai_enabled` và opt-out theo kênh (Community `Check` + `ListChannels`).
    - Đích là `locale` hồ sơ (Identity `GET /me`). V1 chỉ hỗ trợ vi↔en; locale khác trả `language_unsupported`.
    - Cache Redis 24 giờ theo `(message, version, đích, model, prompt)`. Sửa tin nhắn đổi version, nên không bao giờ phục vụ bản dịch cũ.
    - Model `ollama:qwen2.5:latest`, chạy local, không có provider trả phí.
    - Prompt few-shot. Lần 2 dùng khung khác.
    - Bộ kiểm xác định từ chối bản dịch "đáng ngờ": ngắn bất thường (đã làm theo lệnh trong tin nhắn), y hệt nguồn, hoặc lẫn chữ viết khác. Người dùng thấy "chưa dịch được", không bao giờ thấy bản sai.
    - Cờ chất lượng: `NUMBER_MISMATCH`, `MENTION_MISMATCH`, `LINK_MISMATCH`, `LENGTH_RATIO`.
  - **Đọc to:** dùng `speechSynthesis` của trình duyệt. Không gửi audio đi đâu, không có TTS server.
  - **Phụ đề voice:**
    - Consent của mọi người đang trong phòng:
      - Yêu cầu bật = người yêu cầu đã đồng ý.
      - Một người từ chối hoặc rút lại thì phiên kết thúc.
      - Người mới vào chưa quyết định thì phiên chuyển sang `PAUSED_CONSENT` với `capture_epoch` mới. Âm thanh trong khoảng đó không được xử lý.
      - Chờ consent quá 10 phút thì `EXPIRED`.
      - Community tắt AI thì `POLICY_DISABLED`.
    - Control plane trên Postgres:
      - CAS theo `version`.
      - Lease worker có fence (`FOR UPDATE SKIP LOCKED`, 15 giây).
      - Biên nhận consent append-only.
    - Capture:
      - Media phát token LiveKit ẩn, chỉ subscribe (`ai:interpreter:<session>`, `POST /internal/v1/voice/channels/{id}/ai-capture`). Webhook của Media bỏ qua danh tính AI.
      - Worker nối SFU qua loopback và chỉ subscribe micro của người `GRANTED`.
      - VAD năng lượng, faster-whisper `small` int8 trên CPU, lọc hallucination.
    - Phụ đề tạm thời:
      - Redis Streams `interp:cap:{sid}:orig|{lang}`, MAXLEN 500, TTL 10 phút. Xoá khi phiên kết thúc.
      - SSE cho từng người nghe. Mỗi 15 giây kiểm lại phòng và consent; replay tối đa 30 giây và không sớm hơn lúc người đó đồng ý.
    - Không lưu bản chép lời. AI-11 sẽ có consent riêng.
- **Hệ quả:**
  - Thêm một deployable; GPU dùng chung với các job local khác (WorldSeed), nên dịch chậm hơn khi GPU bận.
  - Chất lượng của qwen2.5 7B: có lúc lẫn chữ Trung hoặc Hàn và có lúc làm theo lệnh trong tin nhắn. Bộ kiểm chặn các trường hợp này, nên một phần nhỏ tin nhắn sẽ hiện "chưa dịch được".
  - Còn PLANNED: giai đoạn E/F của AI-10 (phụ đề cho livestream HLS, TTS server), ngôn ngữ ngoài vi/en, partial captions.
- **Kiểm chứng:**
  - Unit test domain, VAD và bộ kiểm.
  - Luồng consent và lease trên Postgres + Redis thật: 19/19.
  - Capture LiveKit thật với hai người nói, một người không đồng ý: 2 câu, 0 rò rỉ.
  - Pipeline WAV → VAD → Whisper → dịch.
  - Eval nhỏ 10 câu: 9 dịch đúng, 1 bị chặn, 0 sai được hiển thị.
  - `tools/obs-verify.py`.

## 3.45 GL-ADR-063 — Định tuyến provider AI theo use case; Meta Model API ở giai đoạn dev (Accepted)

- **Ngày:** 2026-12-03
- **Bối cảnh:**
  - Owner có credit miễn phí của Meta Model API và quyết định mọi use case AI dùng key Meta trong giai đoạn dev.
  - Khi deploy, từng use case chuyển sang Bedrock AgentCore hoặc model local, tuỳ use case.
  - Đã kiểm trực tiếp (2026-12-03):
    - `api.meta.ai/v1` tương thích OpenAI; model chat `muse-spark-1.3` là model suy luận, và `reasoning_tokens` bị tính vào `max_completion_tokens`;
    - STT `POST /v1/asr/transcribe` có tiếng Việt;
    - Meta không có embedding và không có TTS.
- **Quyết định:**
  - **Adapter:** `glitch_ai.providers.meta` gồm `MetaChat` và `MetaTranscriber`.
    - Profile khai `reasoning_effort` và `reasoning_budget`.
    - Schema JSON được chuẩn hoá về strict: mọi object đóng, mọi trường đều required.
    - Ánh xạ lỗi: 429 → rate limited; 5xx và output bị cắt cụt → retryable; 401/403 → không retry.
    - Không bao giờ log prompt, nội dung hay key.
  - **Chuỗi provider theo profile:** `meta:muse-spark-1.3` trước, rồi `ollama:<model>`. STT: Meta trước, faster-whisper local sau (có breaker). Whisper chỉ được nạp khi cần.
  - **Chặn mặc định:**
    - Provider trả phí chỉ chạy khi có `AI_ALLOW_PAID_PROVIDERS=true` và `META_API_KEY`.
    - Mỗi service có key riêng trong `.env` của mình (gitignored); `.env.example` để trống.
  - **Phần vẫn chạy local:** embedding (`ollama:bge-m3`, GL-ADR-030) và đọc to (`speechSynthesis` của trình duyệt).
  - **Đồng ý:** nội dung rời khỏi máy, nên copy consent ghi rõ "xử lý bởi Meta Model API, không dùng để huấn luyện". Interpreter tăng `policy_version` lên 2.
- **Hệ quả:**
  - Sửa đổi phần "chỉ local" của GL-ADR-062.
  - Nội dung tin nhắn, âm thanh và bản chép lời được gửi sang Meta. Phòng có policy chỉ-local chưa có cơ chế loại trừ (PLANNED, chờ policy).
  - Model suy luận tốn token cho phần suy luận, nên theo dõi `ai_tokens_total` theo provider.
  - Key nằm trong file `.env` cục bộ. Key đã lộ ra ngoài thì phải đổi.
- **Kiểm chứng:**
  - Unit test adapter với `httpx.MockTransport`: 429, `content=null`, fallback.
  - Gọi thật Meta: dịch, STT, và replay cuộc họp của AI-11.

## 3.46 GL-ADR-064 — Voice Memory (AI-11): ghi chú cuộc họp có đồng ý và có dẫn chứng (Accepted)

- **Ngày:** 2026-12-03
- **Bối cảnh:**
  - Thiết kế AI-11 (`docs/architecture/ai/GLITCH_AI-11_Voice_Memory_Master_Design.md`).
  - Owner quyết định: mỗi use case AI là một service riêng, làm đủ 6 stage A–F.
- **Quyết định:**
  - **Service** `services/voice-memory`: Python 3.12 trên `glitch_ai`.
    - `voice-memory-api` cổng 8098, metric 9198; `voice-memory-worker` metric 9298.
    - Schema `voice_memory`, migration goose.
    - Hợp đồng: `contracts/voice-memory-api.md`.
  - **Quyền:**
    - Community là authority; dùng bit có sẵn, không thêm bit mới.
    - Bắt đầu: đang ở trong kênh thoại (Media), có `VIEW_CHANNEL` + `CONNECT_VOICE`, và AI đang bật.
    - Đọc khi chưa công bố: người đã đồng ý, chỉ trong khoảng họ có mặt. Phần tóm tắt toàn cuộc họp chỉ hiện khi khoảng có mặt phủ cả cuộc họp (cho lệch 60 s).
    - Sau khi công bố: `VIEW_CHANNEL` + `READ_HISTORY`, kiểm lại ở mỗi lần đọc.
    - Dừng, công bố, xoá: người yêu cầu hoặc `MANAGE_CHANNELS`.
    - Phiên không được đọc trả 404.
  - **Đồng ý:**
    - Mọi người trong phòng phải đồng ý, purpose `MEETING_NOTES`, tách khỏi consent phụ đề của AI-10.
    - Biên nhận append-only.
    - Người mới vào thì tạm dừng với `capture_epoch` mới.
  - **Capture:**
    - Dùng runtime speech chung (`glitch_ai.speech`), danh tính capture `ai:voice-memory:<sid>` do Media cấp (purpose `voice-memory`).
    - Segment final được commit trước; gap được ghi theo lý do.
    - Giữ 30 ngày; tối đa 8 giờ.
  - **Bộ nhớ có cấu trúc:**
    - Cửa sổ 5 phút, chờ segment đến muộn 20 s.
    - Model đề xuất candidate kèm `segment_ids`. Code kiểm bằng chứng (tồn tại, đúng revision, trong cửa sổ).
    - Reducer tất định quyết định vòng đời: thay thế (supersede) giữ lại lịch sử; im lặng không phải là đồng thuận; người nhận và hạn chót có thể null.
    - Nhãn người nói `S1..Sn` theo thứ tự có mặt đầu tiên, chuyển thành tên hiển thị lúc đọc.
  - **Báo cáo cuối:**
    - Tóm tắt có trích dẫn được kiểm bằng `glitch_ai.guard.citations`, kèm chương, độ phủ và gap.
    - Kết quả `READY`, hoặc `PARTIAL` khi mất lời hay có cửa sổ lỗi.
  - **Hỏi đáp:**
    - Ask và Catch-up riêng cho người hỏi, bắt buộc trích dẫn; không có bằng chứng hợp lệ thì từ chối trả lời.
    - Tuỳ chọn lấy thêm tin nhắn từ Search bằng ACL của chính người hỏi (điểm nối cho Lens AI-9).
  - **Xác nhận:** confirm/reject theo expected version, ghi lại ai và lúc nào.
  - **Sự kiện** (outbox → SNS, chỉ id, không có nội dung):
    - `report.ready` và `action_item.confirmed` → Notification `MEETING_NOTES`;
    - `report.published` chưa tạo thông báo: Notification chưa fanout cho cả kênh (giống `@everyone`, chờ giai đoạn N3).
  - **Xoá:** purge bất đồng bộ theo fence.
  - **Vận hành:**
    - Kill switch `VOICE_MEMORY_CAPTURE_ENABLED`.
    - Alert `rules/voice-memory.yml` và runbook.
- **Hệ quả:**
  - Thêm một deployable.
  - Kênh bật cả AI-10 lẫn AI-11 thì STT chạy hai lần (giới hạn V1).
  - Lens AI-9 chưa có service nên kiến thức liên kết chỉ đi qua Search.
  - Còn PLANNED:
    - task domain (action item chỉ dừng ở xác nhận và thông báo);
    - TTS server;
    - load benchmark nhiều phòng trên LiveKit.
- **Kiểm chứng:**
  - Unit test domain, reducer và speaker label.
  - Replay thật qua Meta một cuộc họp 12,7 phút (MongoDB → PostgreSQL, hành động có người nhận và hạn chót).
  - Harness quyền: người ngoài bị 404 trước khi công bố; người vào muộn chỉ thấy phần mình có mặt.
  - `tools/obs-verify.py`.

## 3.47 GL-ADR-065 — Identity tự cấp token; bỏ AWS Cognito (Accepted)

- **Ngày:** 2026-12-05
- **Bối cảnh:**
  - Ngày 3/12/2026, 49.501 tài khoản demo WorldSeed được tạo trên Cognito (tier Lite) và bị tính MAU: khoảng $217 cho một tháng.
  - Owner quyết định bỏ Cognito và không dùng IdP bên ngoài nào (Kratos, Keycloak); toàn bộ viết bằng Go trong Identity.
- **Quyết định:**
  - **Tài khoản** (`identity.auth_accounts`):
    - email chuẩn hoá, UNIQUE;
    - mật khẩu argon2id m=19 MiB, t=2, p=1; tối đa 4 phép hash cùng lúc;
    - verify giả khi email không tồn tại, để thời gian phản hồi không lộ email;
    - khoá 15 phút sau 10 lần sai.
    Liên kết Google nằm ở bảng `auth_external_identities`.
  - **Mã email:**
    - 6 chữ số; chỉ lưu SHA-256, tách miền theo email và mục đích;
    - hiệu lực 15 phút, tối đa 5 lần thử, gửi lại cách nhau ít nhất 60 s;
    - gửi qua SMTP (Mailpit khi dev) hoặc Resend.
  - **Access token:**
    - RS256, sống 15 phút;
    - claim: `iss`, `sub` (= id tài khoản = `user_profiles.oidc_subject`), `token_use=access`, `client_id`, `auth_time`, `jti`;
    - header: `kid`, `typ=at+jwt`;
    - khoá riêng nằm ngoài repo, tạo bằng `cmd/auth-keygen`; khi xoay khoá, khoá cũ được giữ trong `AUTH_PREVIOUS_KEY_FILES`.
  - **Refresh token:**
    - chuỗi ngẫu nhiên; chỉ lưu SHA-256; sống 30 ngày;
    - xoay vòng mỗi lần dùng;
    - dùng lại một token đã xoay sau 30 s thì thu hồi cả family;
    - đặt lại mật khẩu thì thu hồi mọi family của tài khoản.
  - **Google:**
    - authorization code + PKCE S256 + nonce; state lưu trong Redis, lấy ra bằng GETDEL;
    - mã đăng nhập dùng một lần, sống 60 s, gắn với trình duyệt: BFF đặt một cookie HttpOnly ngẫu nhiên; Identity chỉ thấy SHA-256 của cookie lúc bắt đầu, và giá trị thô lúc đổi mã;
    - khi Google nhận một tài khoản chưa xác minh email: xoá mật khẩu và thu hồi session (chống chiếm trước).
  - **Các service khác:**
    - logic verify giữ nguyên, chỉ đổi env sang `AUTH_ISSUER`/`AUTH_CLIENT_ID`/`JWKS_URL`;
    - cấu hình được kiểm bằng `libs/go/platform/authcfg`: issuer phải https; JWKS phải https, hoặc http nhưng chỉ với host local.
  - **Di trú** (`cmd/migrate-accounts`):
    - Cognito sub cũ được giữ làm id tài khoản; profile chỉ đổi `oidc_issuer`;
    - chạy trong một transaction, chỉ với DB local;
    - tài khoản thật không mang theo được mật khẩu, vì Cognito không cho xuất hash.
- **Hệ quả:**
  - Thay thế phần nhà cung cấp danh tính của GL-ADR-019/021/023. Community vẫn là authority phân quyền; Identity vẫn ánh xạ `(issuer, subject)`.
  - GLITCH giờ tự chịu rủi ro của việc lưu mật khẩu. Vì vậy bắt buộc có negative test, có alert `RefreshTokenReuse` và `AuthEmailSendFailing`, và phải review bảo mật trước khi bàn giao.
  - Mọi token Cognito cũ hết hiệu lực; mỗi người dùng phải đăng nhập lại một lần.
  - Còn PLANNED:
    - MFA và passkey;
    - đổi mật khẩu ngay trong app;
    - gỡ pool Cognito trên AWS (owner chạy theo runbook `docs/security/auth-cutover-runbook.md`).
- **Kiểm chứng:**
  - Unit test ký và verify token: hết hạn, sai issuer hoặc client, id token, HS256, `none`, `kid` lạ.
  - Unit test OAuth: gắn trình duyệt, dùng lại mã hoặc state, sai `aud`/`iss`/`nonce`.
  - Integration test (testcontainers):
    - luồng đăng ký → refresh → dùng lại token → đăng xuất;
    - khoá tài khoản;
    - liên kết Google;
    - di trú tài khoản.

## 3.48 GL-ADR-066 — Lens (AI-9): OCR, tài liệu và GitHub kết nối theo channel (Accepted)

- **Ngày:** 2026-12-07. **Trạng thái:** Accepted, owner chấp thuận ngày 2026-12-07.
- **Bối cảnh:**
  - Thiết kế AI-9 (`docs/architecture/ai/GLITCH_AI-09_Lens_Connected_Knowledge_Master_Design.md`); kế hoạch và audit: [ai/ai-lens-service.md](ai/ai-lens-service.md).
  - Owner duyệt phase A → D và trả lời Q1–Q8 ngày 2026-12-07.
- **Quyết định đề xuất:**
  - **Service** `services/lens`: Python 3.12 trên `glitch_ai`, theo quy tắc mỗi use case một service.
    - `lens-api` chạy cổng 8100 (đính chính 2026-12-07: 8095 đã thuộc live lane, GL-ADR-041), metric 9195. `lens-worker` có metric 9295 và các role `parse`, `sync`, `outbox`, `janitor`.
    - Schema `lens`, migration goose. Hợp đồng: `contracts/lens-api.md`, `contracts/events-lens.md`.
  - **Bật Lens theo channel:**
    - Mặc định tắt.
    - Người có `MANAGE_CHANNELS` trên channel bật Lens qua một màn hình đồng ý có phiên bản (`consent_version`).
    - Điều kiện: AI của community đang bật và channel không opt-out AI.
  - **GitHub (Q1, Q2):**
    - Dùng GitHub App với quyền `Contents: read` và `Metadata: read`. Mỗi binding gắn với đúng **một** channel.
    - Người kết nối phải có `MANAGE_CHANNELS` trên channel đó **và** quyền chia sẻ hợp lệ trên GitHub. Lens kiểm quyền GitHub bằng user authorization (code + PKCE) ngay lúc kết nối:
      - repo private: cần quyền `admin` hoặc `maintain`;
      - repo public: quyền đọc là đủ.
    - Repo private chỉ gắn được vào channel private hoặc restricted, tức channel không có trong kết quả của Community `POST /internal/v1/channels/guest-visible`.
    - Token người dùng chỉ dùng một lần. Installation token sống 1 giờ và chỉ nằm trong bộ nhớ. Khoá App nằm ngoài repo (`LENS_GITHUB_APP_KEY_FILE`).
  - **Thu hồi (Q3):**
    - Khi gỡ binding, tắt Lens hoặc tắt AI: ngừng phục vụ ngay, vì mọi truy vấn đều kiểm lại trạng thái. Artifact, chunk và index Search bị purge trong 5 phút.
    - Khi GitHub trả 401 hoặc 404: binding chuyển `REVOKED`, rồi bị purge như trên.
  - **Provider theo độ nhạy dữ liệu (Q4):**
    - Dữ liệu public dùng được Meta API theo GL-ADR-063. Dữ liệu public gồm: repo public, URL công khai, file trong channel guest-visible.
    - Dữ liệu private mặc định chỉ chạy model local (profile `*.local`).
    - Dùng cloud cho dữ liệu private cần cấp phép riêng `cloud_for_private` trên channel, có đồng ý riêng.
  - **OCR (Q5):** RapidOCR + ONNX Runtime, cài bằng pip, chạy trong process và offline.
  - **Sync (Q6):**
    - Local: poll mỗi 10 phút, dùng ETag và compare.
    - Môi trường có URL công khai: thêm webhook, vẫn reconcile định kỳ.
  - **Ngân sách (Q8):**
    - Mỗi workload có hard limit riêng trong `glitch_ai.guard.budget`, khoá `ai:budget:{workload}:{scope}:{period}`:
      - `lens.ask`: token mỗi community mỗi tháng;
      - `lens.ocr`: trang mỗi community mỗi ngày;
      - `lens.parse`: file mỗi community mỗi ngày;
      - `lens.sync`: request GitHub mỗi installation mỗi giờ.
    - Vượt hạn mức thì từ chối (`429 budget_exceeded`) hoặc hoãn job. Không bao giờ tự nới.
  - **Retrieval:** Search là index duy nhất. Lens phát `lens.artifact.ready` và `lens.source.removed`; Search giữ `glitch-lens-chunks`, lọc theo `ReadableChannels` lúc truy vấn.
  - **File đính kèm:** Messaging thêm route internal presign GET cho một asset `CLEAN` của một channel, với key riêng `MESSAGING_LENS_KEY`. Lens không đọc bucket trực tiếp và không tạo bucket mới.
  - **Tách lớp:**
    - Role `parse` không giữ credential GitHub.
    - Giới hạn: 25 MB mỗi file, 300 trang, 100k ô, giải nén tối đa 100 MB, có timeout.
- **Hệ quả:**
  - Search có thêm một nguồn tài liệu.
  - Messaging có thêm một route internal và một key.
  - Chi phí AWS chỉ gồm lượt S3 GET và data transfer khi tải file đính kèm (kế hoạch §6).
  - Deep Audit (E) và Voice Memory (F) chưa làm.

## 3.49 GL-ADR-067 — Hybrid retrieval cho Lens (BM25 + vector, RRF) (Accepted)

- **Ngày:** 2026-12-10. **Trạng thái:** **Accepted** (owner, 2026-12-10). Đã triển khai cùng ngày; cách triển khai khác đề xuất ở một điểm (index), xem phụ lục cuối mục.
- **Bối cảnh:**
  - Lens (GL-ADR-066) hiện chỉ tìm bằng BM25 trên `glitch-lens-chunks`.
  - Bộ eval `services/lens/evals/lens-eval-v1.json` (scale review Q1) đo được hit@5 như sau (2026-12-10):

    | Loại câu hỏi | hit@5 |
    |---|---|
    | Tổng | 0.76 |
    | Từ khoá trùng (`lexical`) | 0.83 |
    | Diễn đạt khác (`paraphrase`) | 0.71 |
    | Hỏi tiếng Việt trên tài liệu tiếng Anh (`cross-language`) | **0.33** |

    Cộng đồng GLITCH hỏi bằng tiếng Việt, còn repo và spec thường viết bằng tiếng Anh, nên điểm yếu cuối là điểm yếu chính.
  - Search đã có sẵn đường hybrid cho tin nhắn:
    - BM25 song song với kNN trên `glitch-chunks-*`;
    - `bge-m3` chạy local qua Ollama, vì GL-ADR-063 giữ embedding ở local;
    - hợp nhất bằng RRF k=60 (`search.domain.fusion.rrf`);
    - cache embedding của câu hỏi trong Redis;
    - tự quay về BM25 khi model không chạy.
- **Quyết định đề xuất:**
  - **Index mới** `glitch-lens-chunks-v2`:
    - mapping v1 cộng thêm `embedding: dense_vector` (1024 chiều, `bge-m3`, cosine);
    - tên index vật lý mang tên model và số chiều, giống `chunks_index_name`, nên vector của hai model không bao giờ lẫn vào nhau;
    - alias `glitch-lens-chunks` chuyển sang v2 sau khi backfill xong; v1 giữ lại tới khi kiểm xong rồi mới xoá.
  - **Search lens indexer** embed chunk lúc index:
    - dùng cùng `ResilientEmbedding` và ngân sách đồng thời (`embed_concurrency`) với chunker tin nhắn;
    - embed lỗi thì vẫn index chunk không có vector (BM25 vẫn chạy) và đánh dấu để embed lại sau;
    - Lens không đổi: sự kiện vẫn chỉ mang id.
  - **Lúc hỏi:**
    - `_lens_hits` chạy BM25 (top 40) song song với kNN (k=40, `num_candidates` 200), cả hai cùng bộ lọc channel, sensitivity và `excluded_source_ids` (S2);
    - hợp nhất bằng RRF k=60;
    - embedding của câu hỏi dùng chung cache với Ask tin nhắn;
    - model chết thì chỉ dùng BM25 và tăng metric `search_lens_retrieval_total{mode="lexical_fallback"}`.
  - **Rerank (cross-encoder) không nằm trong ADR này.** Chỉ đề xuất riêng nếu eval sau bước hybrid vẫn còn thiếu.
  - **Điều kiện để ship** (đo bằng `lens-eval-v1` qua `search.evals.lens_retrieval`, cùng testcontainer):
    - hit@5 `cross-language` tăng rõ (mục tiêu ≥ 0.67);
    - không nhóm nào thấp hơn mức sàn trong `test_lens_eval_baseline.py`;
    - mức sàn được nâng lên đúng bằng số đo mới.
- **Phương án đã cân nhắc:**
  - Giữ BM25 và thêm analyzer hoặc từ đồng nghĩa: không giải quyết được câu hỏi khác ngôn ngữ với tài liệu.
  - Dịch câu hỏi bằng LLM trước khi tìm: thêm một lần gọi model mỗi câu hỏi (độ trễ, và tốn tiền nếu dùng Meta), lại phụ thuộc chất lượng bản dịch.
  - Index vector riêng ngoài Elasticsearch: thêm một hệ thống phải vận hành, trái với "Search là index duy nhất" của GL-ADR-066.
- **Chi phí (công khai đầy đủ):**
  - **Tiền: 0 ở local.** Không có API trả phí, vì embedding chạy bằng `bge-m3` local theo GL-ADR-063. Không có tài nguyên AWS nào.
  - **Tính toán:**
    - mỗi chunk embed một lần lúc index (và mỗi lần nội dung đổi);
    - mỗi câu hỏi embed một lần, có cache;
    - GPU dùng chung với chunker tin nhắn và các AI khác, nên backfill nên chạy giờ thấp điểm.
    - Thông lượng embed trên máy dev chưa đo. Đó là việc đầu tiên khi triển khai, ghi vào báo cáo eval.
  - **Đĩa (ước lượng, chưa đo):**
    - vector float32 1024 chiều là khoảng 4 KB mỗi chunk, cộng đồ thị HNSW; tính khoảng 5 KB mỗi chunk;
    - 100k chunk thì khoảng 0,5 GB.
  - **Khi deploy:** chi phí phụ thuộc nơi chạy embedding (GPU tự quản hay dịch vụ managed). Chọn lúc deploy theo GL-ADR-063 và phải ước tính trước khi owner duyệt.
- **Hệ quả:**
  - Search có thêm một index phiên bản v2 và một bước embed trong lens indexer.
  - Độ trễ câu hỏi tăng thêm một lần embed (cache trúng thì gần như 0) và một truy vấn kNN chạy song song.
  - Rủi ro: vector cũ còn lại sau khi purge. Không xảy ra vì purge xoá theo document; vector nằm trong cùng document với chunk.
- **Kiểm chứng:**
  - chạy eval trước và sau với cùng testcontainer;
  - integration test lens indexer có embedder giả;
  - test fallback khi model chết;
  - test purge xoá cả vector.
- **Rollback:** đổi alias về v1. Lens không đổi gì.
- **Nguồn:** GL-ADR-030 (Search), GL-ADR-063 (embedding local), GL-ADR-066 (Lens), scale review S2/Q1.
- **Phụ lục triển khai (2026-12-10):**
  - **Index: trường vector đặt tên theo model, thêm tại chỗ; không dùng v2 + đổi alias.**
    - `glitch-lens-chunks-v1` giữ nguyên. `put_mapping` thêm `emb_bge_m3_1024` (`dense_vector` 1024 chiều, cosine, `int8_hnsw`), được làm bởi `search-cli es-init` và lúc lens indexer khởi động. Thao tác idempotent.
    - Lý do: alias swap cần dừng ghi hoặc ghi kép trong lúc backfill, nếu không sẽ mất các sự kiện `lens.*` đến giữa chừng (thêm chunk, purge). Thêm trường tại chỗ thì không mất lần ghi nào, purge vẫn xoá cả document lẫn vector.
    - Quy tắc "hai model không bao giờ lẫn vector" vẫn giữ: tên trường chứa tên model và số chiều (`lens_vector_field`). Đổi model tạo trường mới và backfill lại, trường cũ bỏ đi khi reindex.
  - **Chunk thiếu vector:**
    - Embedder lỗi lúc index thì chunk vẫn vào index để BM25 dùng ngay (`search_lens_vectors_total{outcome="deferred"}`).
    - Vòng backfill trong tiến trình `search-lens-indexer` embed từng lô 64 chunk thiếu vector. Lô đầy thì chạy tiếp, lô rỗng hoặc lỗi thì nghỉ 60 s.
    - Update từng phần không bao giờ tạo lại document đã bị purge (lỗi 404 được bỏ qua).
    - Số chunk thiếu vector nằm ở gauge `search_lens_vectors_missing`.
  - **Lúc hỏi:** `LensRetriever` (`search.application.lens_retrieval`):
    - BM25 top 40 song song với kNN (k 40, `num_candidates` 200), cả hai cùng bộ lọc community, channel, sensitivity, `source_ids` và `excluded_source_ids`;
    - kNN lọc ngay trong lúc duyệt HNSW;
    - hợp nhất bằng RRF theo id chunk, cắt còn `k`;
    - embedding câu hỏi dùng chung cache Redis với Ask tin nhắn (`Retriever.embed_query`);
    - kNN lỗi hoặc không có embedding thì dùng BM25, metric `mode="lexical_fallback"`.
  - **Kill switch:** `LENS_HYBRID=off` thì không ghi và không truy vấn vector. Đây là đường rollback, thay cho "đổi alias về v1".
  - **Kết quả eval** (`lens-eval-v1`, Elasticsearch 8.17 testcontainer, `bge-m3` qua Ollama local, 2026-12-10):

    | Loại câu hỏi | BM25 | Hybrid |
    |---|---|---|
    | Tổng | 0.76 | **1.00** |
    | `lexical` | 0.83 | 1.00 |
    | `paraphrase` | 0.71 | 1.00 |
    | `cross-language` | 0.33 | **1.00** |

    - Đạt điều kiện ship. Mức sàn của hybrid nằm trong `test_lens_eval_hybrid.py` (test tự bỏ qua khi không có Ollama); mức sàn BM25 vẫn kiểm trong `test_lens_eval_baseline.py`.
    - Bộ eval chỉ có 27 câu hỏi và 20 chunk, nên 1.00 không có nghĩa là hoàn hảo trên dữ liệu thật. Muốn kết luận về chất lượng thì phải mở rộng bộ eval.
  - **Chưa đo:** thông lượng embed khi backfill khối lượng lớn, dung lượng đĩa thật mỗi chunk.

## 3.50 GL-ADR-068 — Platform Operations Center: staff, RBAC nền tảng, audit và phê duyệt (Proposed)

- **Ngày:** 2026-12-10. **Trạng thái:** **Proposed**. Owner đã chốt trước hai điểm: danh tính staff nằm trong Identity (D1), và đợt đầu làm Phase 0–3. Thiết kế đầy đủ: [ops/ops-center-master-design.md](ops/ops-center-master-design.md).
- **Bối cảnh (đối chiếu repo ngày 2026-12-10):**
  - RBAC chỉ có trong từng community (Community: role, bit allow/deny, override theo kênh). Cấp nền tảng chưa có vai trò nào. Ngoại lệ duy nhất là `cosmetics.designers`.
  - Operator của Payment và Commerce gọi route `/internal` bằng internal key dùng chung, còn `operator_id` do bên gọi tự khai (DRIFT-33).
  - `SUSPENDED` có trong enum nhưng không thao tác nào đặt được và chưa được thực thi đầy đủ (DRIFT-35).
  - Identity chưa có MFA. Cognito đã bị gỡ (GL-ADR-065).
- **Quyết định đề xuất:**
  - **Danh tính staff là một realm riêng trong Identity:**
    - bảng `identity.staff_*`, `ops_sessions`, `ops_approvals`, `ops_audit`;
    - issuer `https://auth.glitch.local/ops` và khoá ký riêng (`AUTH_OPS_SIGNING_KEY_FILE`, nằm ngoài repo);
    - JWKS ops chỉ mở nội bộ;
    - endpoint đăng nhập staff chỉ ops BFF gọi được (internal key riêng `OPS_BFF_KEY`).
    - Không dùng Cognito hay IdP trả phí.
  - **MFA bắt buộc cho staff:** TOTP và recovery code ngay từ Phase 1, WebAuthn ở Phase 4. Thao tác T2 và T3 cần step-up trong 5 phút.
  - **Phiên và token:**
    - phiên ops lưu phía server: rảnh 30 phút thì hết, tối đa 10 giờ;
    - token ops sống 5 phút: `token_use=ops_access`, `aud=glitch-ops`, `client_id=glitch-ops`, `sid`, `roles`, `perm_ver`, `amr`, `auth_time`.
    - Token người dùng và token ops không thay thế nhau được.
    - Mọi thao tác ghi đều introspect phiên và quyền hiện tại tại Identity (cache tối đa 10 giây; Identity không trả lời thì từ chối).
  - **RBAC nền tảng:**
    - 8 vai trò: SUPPORT, TRUST_SAFETY, BILLING_OPS, COMMERCE_OPS, AI_OPS, PLATFORM_OPS, SECURITY_AUDITOR, PLATFORM_ADMIN;
    - quyền dạng `domain.resource.action` có mức T0–T3;
    - nguồn duy nhất là `contracts/ops/permissions.yaml` (có `policy_version`).
    - PLATFORM_ADMIN quản trị quyền nhưng không có quyền nghiệp vụ. Không tự gán, không tự duyệt.
    - `identity-cli staff bootstrap` chỉ tạo được admin khi đang có dưới 2 admin.
  - **Mỗi service mở `/ops/v1/*` của riêng nó và tự kiểm quyền** qua `libs/go/platform/opsauth` (và `glitch_ai.opsauth`). Không có backend admin trung tâm. Edge công khai chặn `/*/ops`.
  - **Audit hành động operator:**
    - nằm trong schema của owner, ghi cùng transaction, append-only (trigger chặn UPDATE, DELETE và TRUNCATE);
    - giữ 365 ngày;
    - các trường: actor đã xác minh, phiên, mã lý do, đích, case, phê duyệt, `request_id`, `policy_version`, kết quả.
    - Lần bị từ chối cũng được ghi.
  - **Phê duyệt bốn mắt cho T3** do Identity giữ (dữ liệu quản trị, không phải dữ liệu nghiệp vụ). Phê duyệt gắn với action, đích và `params_hash`, dùng một lần, có hạn. Service chủ miền tự thực thi thao tác.
  - **Break-glass:** gắn với một case, phạm vi hẹp, tối đa 4 giờ, cần người duyệt độc lập. Mỗi lần đọc đều được audit.
  - **Không có trong console:** mạo danh người dùng, SQL tuỳ ý, shell, Terraform hay AWS, secret, log thô.
  - **`apps/ops`** là một deployable Next.js mới: BFF riêng, origin riêng, cookie phiên opaque. Dùng chung token và primitive qua `libs/ts/ui`.
- **Phương án đã cân nhắc:**
  - User pool Cognito cho staff: tốn tiền theo MAU, đảo một phần GL-ADR-065, thêm Terraform `live/dev`, mà vẫn phải tự làm phiên ops và kho vai trò. Bị loại theo quyết định D1.
  - Một vai trò admin toàn quyền: trái nguyên tắc quyền nhỏ nhất và tách nhiệm vụ.
  - Backend admin trung tâm gọi thẳng DB các service: trái GL-ADR-007 (mỗi service sở hữu schema của mình).
  - Mạo danh người dùng để hỗ trợ: rủi ro cao, khó audit. Thay bằng thao tác có tên và trang 360.
- **Chi phí:** 0 ở local. Không có tài nguyên AWS hay dịch vụ trả phí nào. Lúc deploy, `apps/ops` là thêm một deployable; chi phí ước tính lúc đó và owner duyệt trước.
- **Hệ quả:**
  - Identity có thêm realm staff và một khoá ký thứ hai.
  - Mỗi service có thao tác vận hành sẽ có thêm route `/ops/v1` và bảng `ops_audit`.
  - Route `/internal` cho operator của Payment và Commerce trả `410 use_ops_api`.
  - Thêm một app Next.js.
- **Kiểm chứng:**
  - test âm cho token ops (theo `.claude/rules/security-auth.md`);
  - test tự gán quyền và tự duyệt;
  - test phê duyệt sai tham số, đã dùng hoặc hết hạn;
  - integration test cho audit cùng transaction và trigger append-only;
  - E2E: đăng nhập staff có TOTP, retry refund, manual-settle có người duyệt, đình chỉ tài khoản làm socket đóng.
- **Rollback:** tắt các route `/ops` bằng cấu hình (service không nạp `opsauth` thì route `/ops` trả 503). Route `/internal` của operator đã bị gỡ thì không mở lại; sửa lỗi bằng commit mới.
- **Nguồn:** định hướng của owner (2026-12-10), GL-ADR-007, GL-ADR-056, GL-ADR-061, GL-ADR-065, `docs/observability/security-audit.md`.

## 3.51 GL-ADR-069 — GLITCH Mobile: client của BFF, phiên mã hoá và push không nội dung (Proposed)

- **Ngày:** 2026-12-18. **Trạng thái:** **Proposed**. Owner đã chốt:
  - React Native và Expo, Android trước;
  - app mobile dùng phiên BFF;
  - push qua Expo, không chứa nội dung tin;
  - làm cả 4 bước.
  - Thiết kế: [mobile/mobile-client.md](mobile/mobile-client.md).
- **Bối cảnh:**
  - Từ đợt review 2026-12-06, các route login, refresh, logout và OAuth exchange của Identity chỉ BFF gọi được (internal key, bị chặn ở edge).
  - Web giữ token trong cookie NextAuth đã mã hoá. Mọi route `/api/gw`, `/api/messaging`, `/api/bff/*` đọc phiên qua `getServerSession`.
  - Notification có inbox và outbox `notification.created` nhưng chưa có push.
- **Quyết định đề xuất:**
  - **`apps/mobile`** là deployable mới: Expo SDK, Expo Router, New Architecture, Hermes, TypeScript strict.
  - **App mobile là một client nữa của BFF `apps/web`** (mở rộng GL-ADR-026). Không có BFF mobile riêng.
  - **Phiên mobile:**
    - là chính JWE phiên NextAuth (mã hoá bằng `NEXTAUTH_SECRET`), lưu trong `expo-secure-store` (Keychain/Keystore);
    - app coi nó là chuỗi opaque: không đọc được access token hay refresh token bên trong.
    - App gửi phiên qua header `X-Glitch-Mobile-Session`. `middleware.ts` chuyển header thành cookie phiên cho request đó, nên route BFF không cần sửa.
    - Request vừa có header vừa có cookie phiên thì bị từ chối.
  - **Route `/api/mobile/session*`:**
    - đăng nhập bằng mật khẩu; đăng ký thiết bị là một app session ở Identity, nên thiết bị hiện trong danh sách và đăng xuất từ xa được;
    - làm mới token (cùng logic xoay vòng với callback `jwt`);
    - đổi mã Google dùng một lần (Redis, 60 giây) lấy phiên;
    - đăng xuất (thu hồi ở Identity).
    - Giới hạn tốc độ giống đăng nhập web.
  - **Push:**
    - Notification lưu `push_devices` (Expo token) và `push_queue`; queue được ghi cùng transaction với dòng inbox.
    - `cmd/worker` gửi qua Expo Push API, đọc receipt và tắt token chết.
    - Nội dung push chỉ là văn bản chung theo loại và ngôn ngữ (ví dụ "Tin nhắn mới trong #kênh"). **Không bao giờ có nội dung tin nhắn**, vì push đi qua máy chủ Expo và Google.
  - **Thư viện chung `libs/ts/client`** (`@glitch/client`): kiểu dữ liệu, mapper, routing realtime, i18n. Web giữ shim re-export ở đường dẫn cũ.
  - **Ngoài phạm vi (bản đầu):** hiệu ứng SVGA động, phát livestream từ điện thoại, iOS.
  - **Mở rộng 2026-12-18 (owner yêu cầu):** quà SVGA, cửa hàng chỉ tiêu Coin và Studio trang bị, quản trị community, phát live dọc từ điện thoại (quyền CAMERA được bật trong `app.json`). Vẫn ngoài phạm vi: iOS, nạp Coin trong app, Designer Studio, phát live khi app ở nền.
- **Phương án đã cân nhắc:**
  - App giữ access token và refresh token của Identity, gọi thẳng Traefik: phải mở lại login và refresh ở edge (ngược với review 2026-12-06), làm lộ refresh token cho JS của app, và mất phần BFF làm giàu dữ liệu.
  - BFF mobile riêng: thêm một deployable lặp lại logic của `apps/web`.
  - Flutter: không chia sẻ được TypeScript với web.
  - Push có trích nội dung: nội dung riêng tư đi qua bên thứ ba. Owner chọn không gửi nội dung.
- **Chi phí:**
  - Expo Push và Firebase Cloud Messaging miễn phí.
  - Tài khoản Expo và project Firebase miễn phí, do owner tạo.
  - Không có tài nguyên AWS mới. iOS (Apple Developer, 99 USD/năm) chưa làm.
- **Hệ quả:**
  - `apps/web` có thêm route `/api/mobile/*`, và middleware chạy cho `/api/*`.
  - Notification có thêm migration `00015`, API `/v1/push-devices`, dispatcher, metric, alert và runbook.
  - Monorepo có thêm `libs/ts/client`.
- **Kiểm chứng:**
  - test âm: JWE giả, hỏng hoặc hết hạn; gửi cả header lẫn cookie; mã Google đã dùng; refresh bị thu hồi; đăng ký hoặc xoá thiết bị của người khác;
  - integration test cho queue cùng transaction và SKIP LOCKED;
  - E2E trên điện thoại Android thật do owner chạy.
- **Rollback:**
  - gỡ route `/api/mobile/*` và nhánh header trong middleware, khi đó web không đổi;
  - tắt push bằng `NOTIFICATION_PUSH_ENABLED=false`.
  - Migration chỉ tiến (forward-only), bảng không dùng thì để nguyên.

## 3.52 GL-ADR-070 — AI Moderation cho tin nhắn văn bản (Proposed)

- **Ngày:** 2026-12-26. **Trạng thái:** **Proposed**, chờ owner duyệt. Code đã có, mặc định tắt ở mọi cộng đồng. Thiết kế: [ai/ai-moderation-service.md](ai/ai-moderation-service.md). Hợp đồng: [contracts/moderation-api.md](../../contracts/moderation-api.md).
- **Bối cảnh:** GL-ADR-056 đã có báo cáo và hàng chờ kiểm duyệt trong Messaging, nhưng chỉ người dùng tự báo cáo. FR-055…068 đòi hỏi phát hiện tự động, có kháng cáo, và rule vẫn chạy khi AI chết.
- **Quyết định đề xuất:**
  - Deployable mới `services/moderation` sở hữu cài đặt của cộng đồng và nhật ký phát hiện. Messaging vẫn sở hữu tin nhắn, trạng thái ẩn, hàng chờ và khiếu nại; Moderation chỉ gọi một route nội bộ có key riêng.
  - Chấm **sau khi gửi**, qua event. Không bao giờ chặn hay làm chậm việc gửi tin.
  - Trả lời GL-ADR-P03 theo hướng thận trọng: mặc định `OFF`; chủ cộng đồng tự bật; phần AI cần thêm sự đồng ý AI của cộng đồng và tôn trọng kênh đã tắt AI; tin nhắn riêng không bao giờ được chấm.
  - Tự ẩn cần danh sách của chính cộng đồng, **hoặc** classifier ≥ 0,95 **và** mô hình thứ hai đồng ý. Chỉ một mô hình thì chỉ đánh dấu.
  - Không tự cấm, không tự xoá. Người có quyền kiểm duyệt không bị chấm. Tác giả của tin bị ẩn khiếu nại được.
  - Chỉ dùng mô hình chạy trên máy (Ollama).
- **Phương án đã cân nhắc:**
  - Đặt trong Messaging: Go service phải mang mô hình và SQS consumer Python; lỗi mô hình nằm chung tiến trình với đường gửi tin.
  - Chấm trước khi gửi: mỗi tin chậm thêm một lần gọi mô hình, và mô hình chết thì không ai gửi được (bị cấm bởi GLITCH_02 §8).
  - Một mô hình tự quyết việc ẩn: trên 44 câu bình thường nhưng dễ nhầm, classifier một mình vẫn ẩn nhầm 2 câu; thêm mô hình thứ hai thì 0 câu.
- **Chi phí:** 0 đồng dịch vụ. Dùng chung GPU với Search và Q&A.
- **Hệ quả:** thêm schema, role, queue filter, key nội bộ `MESSAGING_MODERATION_KEY`, metric, alert, runbook. Messaging có thêm migration `00022` và hai event `message.moderated`, `message.report_resolved`; Search xoá tin bị ẩn khỏi kết quả ngay.
- **Rollback:** `MODERATION_ENABLED=false` (worker nhận event rồi bỏ qua) hoặc dừng service. Tin đã ẩn được hiện lại từ hàng chờ báo cáo.
