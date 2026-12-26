# GLITCH — System Overview

> **Trạng thái:** Design baseline / tài liệu định hướng cho Cursor — **không xác nhận code hoặc AWS đã được triển khai**.  
> **Cập nhật:** 2026-10-23 · **Ngôn ngữ:** Tiếng Việt · **Version:** 1.1  
> **Đọc cùng:** [Service Boundaries](service-boundaries.md) · [Architecture Decisions](architecture-decisions.md) · [Next.js BFF](nextjs-bff.md) · [Requirements Index](../requirements/requirements-index.md) · [Database Overview](../database/database-overview.md)

## 1. Cách sử dụng tài liệu này

Đây là **bản đồ hệ thống ở mức high-level** để kỹ sư và Cursor hiểu GLITCH trước khi viết code. Các nguồn thiết kế nền tảng:

1. `GLITCH_01_System_Design_Architecture_Blueprint_VI.docx` (Markdown trong `docs/GLITCH_01_*/`) — product thesis, DDD, workflows, SLO, hệ thống phân tán.
2. `GLITCH_02_Features_FR_NFR_Specification_VI.docx` (Markdown trong `docs/GLITCH_02_*/`) — FR-001…FR-130, NFR-01…NFR-30, F-001…F-045.
3. `GLITCH_03_Entities_Enums_Relationships_Indexing_Master_VI.docx` (Markdown trong `docs/GLITCH_03_*/`) — **candidate** entity catalog, constraints, indexes và access patterns.
4. Những quyết định **cập nhật sau các tài liệu gốc** ghi trong [Architecture Decisions](architecture-decisions.md) có ưu tiên cao hơn cho các điểm xung đột cụ thể.

**Quan trọng với AI agent:** Đừng coi target architecture là tính năng đã tồn tại. Trước khi sửa code phải đọc thực tế `services/` (tạo khi có feature), `apps/web`, `deploy/local`, `infra/terraform` / `platform/kubernetes` khi đã tồn tại, migrations, CI và Git history. Layout chuẩn: GL-ADR-017. Không tự đổi tên folder hay tự tạo tất cả services.

## 2. Sản phẩm và phạm vi

GLITCH là **AI-native real-time community & collaboration platform** lấy cảm hứng từ trải nghiệm server/channel của Discord, **không sao chép Discord**. Năng lực chính:

- Danh tính OIDC, user profile, preferences, blocks/mutes, privacy và account lifecycle.
- Cộng đồng public/private; members, invites, roles, channel permissions và auditing.
- Durable messaging; channels, threads, reactions, mentions, uploads, history/reconnect.
- WebSocket fan-out, presence, typing, notification; client có thể backfill khi mất event.
- Plans, subscriptions và quota/entitlement **mô phỏng**, chưa xử lý thanh toán thật.
- Moderation (rule-based + AI hỗ trợ), case management, appeal, human approval.
- **Elasticsearch** cho search projection on-prem; permission-aware semantic retrieval/RAG có citations.
- ML community discovery/recommendation có event consent, evaluation và opt-out.
- Optional one-to-many live/screen broadcast bằng **self-host OvenMediaEngine (OME)**.
- OpenTelemetry/metrics/logging/incident tests để tích hợp với dự án **OBSERVA**.

**Ngoài phạm vi V1/baseline:** real card payments, tuyên bố E2EE trong khi server vẫn đọc content cho RAG/moderation, tự viết SFU/codec, yêu cầu full multiparty conferencing, triển khai AWS production ngay, bảo đảm 50K RPS nếu chưa benchmark.

## 3. Kiến trúc logic

```mermaid
flowchart TB
    Browser[Browser]
    BFF[Nextjs BFF apps/web]
    G[Traefik Edge / Gateway API]
    I[Identity API]
    C[Community and Access API]
    M[Messaging API]
    W[Realtime Gateway / WebSocket]
    S[Search API]
    D[Other domain APIs when built]
    Browser -->|"UI + session cookie"| BFF
    BFF -->|"aggregate parallel timeouts"| G
    Browser -. "direct when contracted / WS" .-> G
    G --> I
    G --> C
    G --> M
    G --> W
    G --> S
    G --> D
    M --> PG[(PostgreSQL Messaging)]
    C --> CPG[(PostgreSQL Community)]
    I --> IPG[(PostgreSQL Identity)]
    M --> OUT[Transactional outbox relay]
    OUT --> BUS[Durable event transport]
    BUS --> W
    BUS --> N[Notification / Moderation consumers]
    BUS --> IX[Search indexer]
    IX --> ES[(Elasticsearch projection)]
    S --> ES
    S -. permission recheck .-> C
    M -. authorization / entitlement .-> C
    AI[Python Intelligence async] --> ES
    OME[OvenMediaEngine media plane] -. API grants .-> D
```

Sơ đồ là **logical view**, không phải kê khai các Pods/containers đang chạy. `Realtime Gateway`, `Outbox Relay` và `Search Indexer` là **technical deployment boundaries**, không tự động là bounded contexts nghiệp vụ.

**Next.js BFF (GL-ADR-026):** aggregate + parallel upstream + shaping + timeouts; streaming/Suspense tránh waterfall UI; TanStack Query cache client-side. Chi tiết: [nextjs-bff.md](nextjs-bff.md).

### Ownership và critical path

- **Identity**: stable OIDC `(issuer, subject)` ↔ GLITCH user ID; không tự lưu mật khẩu của IdP.
- **Community & Access**: quyền đọc/gửi vào channel; ban, role, inheritance và overrides.
- **Messaging**: source of truth của tin nhắn; `channel_seq`, optimistic revision, idempotency, outbox.
- **Realtime**: websocket connections và best-effort fan-out, **không** quyết định tin nhắn đã được commit hay chưa.
- **Search/AI**: read projections và xử lý không đồng bộ; outage không được làm mất khả năng gửi/đọc chat cơ bản.
- **Subscription**: source of truth cho entitlements/quotas, kiểm tra tại thao tác tính phí/critical write.

## 4. Hành trình nghiệp vụ quan trọng

### 4.1 Login / identity

1. Client đăng nhập qua BFF bằng mật khẩu (Identity, argon2id) hoặc Google (code + PKCE do Identity chạy). Identity là nhà cấp token duy nhất (GL-ADR-065, thay phần Cognito của GL-ADR-019): access token RS256 15 phút, refresh token xoay vòng lưu dạng SHA-256. Khoá test chỉ nằm trong tests.
2. Backend xác minh JWT (signature, issuer, audience, expiry, algorithm/key policy); không tin `user_id` do client tùy ý gửi.
3. Identity ánh xạ `(issuer, subject)` đến `user_profiles.id` ổn định.
4. Tài khoản bị suspend vẫn không được truy cập chức năng bị cấm chỉ vì JWT chưa hết hạn.

### 4.2 Create community → join → authorize

1. Community tạo community và owner membership trong transaction giữ invariant.
2. Invitation phải kiểm soát TTL, max uses, revoke và race ở lần redeem cuối.
3. `EvaluatePermission(subject, action, resource, context)` xét account suspension, membership/ban, role grants, channel overrides, entitlement/quota theo chính sách đã chốt.
4. Private channel **deny** nếu không chứng minh được quyền; search/RAG cũng phải kiểm tra lại quyền khi trả content.

### 4.3 Send durable message → realtime delivery

1. Client gửi `client_message_id` ổn định; xác minh identity + quyền gửi và payload limits.
2. Messaging kiểm tra idempotency `(channel_id, author_id, client_message_id)`; cùng key khác payload → conflict, không viết đè.
3. Trong **một PostgreSQL transaction**, cấp `channel_seq` theo channel, lưu message và outbox event; chỉ ACK **sau DB commit**.
4. Outbox relay publish event; consumers chịu được at-least-once, duplicate, reorder, timeout.
5. Realtime Gateway fan-out; client phát hiện gap và backfill bằng cursor/`after_seq` từ Messaging. WebSocket push không phải nguồn bảo đảm durability.
6. Search indexer cập nhật projection theo revision, không cho stale event resurrect message đã tombstone.

**Bottleneck đã biết:** `channel_sequences` có thể trở thành hot row. Không tuyên bố throughput cụ thể trước khi đo lock waits và benchmark.

## 5. Công nghệ & môi trường vận hành

| Lớp | Local / on-prem (hướng triển khai) | Kubernetes lab | AWS khi được duyệt |
|---|---|---|---|
| Frontend | Next.js + TypeScript | Helm/K8s Deployment khi cần | EKS workload hoặc kiến trúc thay thế đã có ADR |
| Backend | Go microservices | Deployments/Services, HPA theo đo đạc | EKS là hướng học đã chọn, **không tự provision** |
| Edge | **Traefik** + Docker Compose | **Traefik + Gateway API + Helm** | Load balancer phù hợp + Traefik nếu có lý do |
| Persistence | PostgreSQL, per-context schema/credentials | Postgres local/test riêng | RDS khi đã duyệt chi phí và DR requirements |
| Ephemeral | Redis (presence/cache) | Redis workload riêng | Managed cache chỉ khi cần |
| Events | LocalStack SNS/SQS, Terraform `live/local` | Queue adapter có thử nghiệm failure modes | SQS/EventBridge khi được phê duyệt |
| Search | **ELK = Elasticsearch, Logstash, Kibana** | Tài nguyên/index lifecycle theo chi phí lab | Không tự thay bằng OpenSearch |
| Identity | Tự cấp token (GL-ADR-065), JWKS công khai; khoá ký ngoài repo | JWT RS256 | Không dùng IdP trả phí; không Keycloak, không Kratos |
| Object storage | Amazon S3 thật từ 2026-12-04 (`S3_MODE=aws`, 3 bucket + CloudFront, Terraform `live/dev`) | S3 | LocalStack không còn chạy S3 |
| AI/ML | Python workers, hạn mức tài nguyên | Inference/training separated | GPU/managed AI không bật mặc định |
| Media | OME riêng và optional | Separate media workload | Self-host theo bandwidth estimate |
| Observability | OpenTelemetry + Prometheus/Grafana + ELK logs | SLO/alerts/OBSERVA | Cloud metrics sau khi có ngân sách |

**Ghi chú:** Kiến trúc gốc từng đề xuất `glitch-core` và AWS ECS. Quyết định cập nhật là tách Identity/Community/Messaging/Subscription deployables và dùng **Kubernetes/Helm/EKS có điều kiện**. Không chạy đồng thời ECS và EKS cho cùng một baseline chỉ vì tài liệu cũ nhắc ECS.

## 6. Quality attributes: mục tiêu, KHÔNG phải kết quả

| Hạng mục | Target thiết kế trong tài liệu nguồn | Điều kiện để được công bố đạt |
|---|---|---|
| HTTP traffic | Peak **50K aggregate RPS read-heavy** (mix giả định 70/20/6/4) | Có dataset, load generators, accepted RPS, errors, p99, cost report |
| Messaging API availability | **99,99% / rolling 30 ngày**, single-region assumption cần chốt | SLI từ user perspective, synthetic, fault drills |
| History p99 | ≤ 300ms | Ghi rõ region, cache state và workload |
| Send ACK p99 | ≤ 500ms tới DB commit, không chờ fan-out | Đo P99 theo cohort và DB health |
| Online WS delivery | 99% dưới 1s | Delivery watermark/ACK, connection/fan-out workload riêng |
| WS scale | Hướng thử nghiệm lên đến 100K active connections | Đo memory, egress, reconnect storms, không đồng nghĩa 100K msgs/s |
| Search/RAG/AI/media | SLO riêng theo NFR | Không cộng chung vào 50K HTTP load test |

**Nguyên tắc:** correctness → resilience → security → đo đạc → tối ưu. Không phức tạp hóa bằng Kafka, partitioning, GPU, Multi-AZ hay 14 deployables chỉ để trình diễn.

## 7. Security, privacy và resilience tối thiểu

- Mọi request: input bounds, authn/authz, tenant/community/channel isolation; 401/403/404 semantics nhất quán.
- Không log credentials, JWT, private content hoặc PII không cần thiết; redact logs/traces.
- RAG/model không được quyền quyết định permission, chạy SQL tự do hoặc thực hiện moderation nghiêm trọng không có policy/approval.
- Remote calls: `context` deadline, timeouts, retry budget/jitter; `DLQ`, idempotency, replay và audit.
- WebSocket: authenticated subscribe/reauth/revocation, bounded per-client queues, graceful drain/reconnect.
- Deploy: secret scanning, SBOM/dependency scanning, OIDC CI credentials, immutable artifacts và rollback.
- Data: backup/restore exercise; search indexes rebuildable; không coi Redis là authoritative store.

## 8. Trình tự hiện thực hóa (vertical slices)

1. **Repository/CI**: xác định tree thực tế, docs/ADRs, contracts, Go tests và không có cloud apply.
2. **Local platform**: Traefik + PostgreSQL + Redis + LocalStack SNS/SQS/S3; health/metrics. Auth chạy hoàn toàn local: Identity cấp token, gateway-auth xác minh bằng JWKS của Identity.
3. **R1**: Identity → Community/RBAC/Channels → Messaging transaction/outbox → Realtime reconnect.
4. **R2**: Moderation thủ công, subscription simulator, attachment, notification, keyword search.
5. **R3**: consented analytics, async AI moderation, ACL-aware RAG, recommendation.
6. **R4**: optional OME one-to-many + lab Kubernetes/Helm/HA/chaos/OBSERVA; AWS **chỉ khi phê duyệt**.

### Definition of Ready cho mỗi feature

Phải có: FR IDs, owner context, invariant, permission check, API/event contract, schema/access patterns, concurrency failure, migration, tests, metrics, privacy classification và rollback.

## 9. AWS cost-control — bắt buộc với mọi agent

**Không tự chạy** `terraform apply`, `terraform destroy`, `helm upgrade --install` trên cluster AWS, `kubectl` thay đổi AWS cluster, cloud integration tests tạo tài nguyên, API AWS tạo tài nguyên hoặc kích hoạt dịch vụ trả phí. `terraform test` có thể thực sự tạo resource nếu dùng `run { command = apply }` với real provider — phải phân loại trước.

Nếu user yêu cầu thay đổi cloud: cung cấp **account/region/environment → resource diff → ước tính one-off & monthly cost (bao gồm NAT, ALB, EKS control plane, node hours, RDS, logs, egress) → IAM/security review → plan → approval rõ ràng**. AWS Budgets cảnh báo, **không phải hard spending cap**. Khi chưa duyệt: chỉ viết HCL, `fmt`, `validate`, static scans và tests không tạo cloud resources.

## 10. Quy tắc cho Cursor

Trước mỗi PR: (1) đọc tài liệu liên quan, (2) kiểm tra code thật, (3) xác định invariant/FR owner, (4) đưa plan nhỏ, (5) code và tests, (6) report lệnh đã chạy vs chưa chạy. Khi tài liệu xung đột dùng [Architecture Decisions](architecture-decisions.md); khi thiếu quyết định sản phẩm hỏi thay vì tự giả định.
