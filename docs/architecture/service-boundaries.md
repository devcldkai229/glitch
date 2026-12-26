# GLITCH — Service Boundaries & Ownership Map

> **Trạng thái:** Target architecture, không phải inventory của code hiện có.  
> **Version:** 1.0 · 2026-10-19  
> **Tham chiếu:** `GLITCH_01` chương 3–7; `GLITCH_02` FR/flows; `GLITCH_03` danh mục 10 bounded contexts.  
> **Quyết định cập nhật:** KHÔNG triển khai `glitch-core` gộp; Community chứa Channels/RBAC ban đầu.

## 1. Phân biệt ranh giới nghiệp vụ với deployable

- **Bounded context:** ngữ nghĩa nghiệp vụ + invariants + quyền sở hữu dữ liệu.
- **Microservice:** đơn vị build/deploy/scale/failure isolation độc lập; **không đồng nghĩa một bảng hoặc một bounded context = một container**.
- **Worker/gateway/adapter:** có thể chạy tiến trình riêng nhưng không sở hữu thêm business fact.
- **Độc lập thật:** mỗi service có API/event contract, migrations và least-privilege DB credentials; deploy riêng không phải JOIN/cập nhật DB của service khác.

## 2. Canonical bounded contexts từ Data Architecture

| Context (nguồn 03) | Chủ sở hữu business facts / invariants | Database owner |
|---|---|---|
| 01 Identity & User Profile | Stable OIDC identity, user profile/preferences, account lifecycle | `identity` |
| 02 Community & Access | Communities, memberships, bans, invites, roles, channels, permission policy | `community` |
| 03 Messaging | Messages, channel sequencing, thread state, reactions, revisions, attachments/read cursors | `messaging` |
| 04 Subscription & Entitlement | Versioned plan, subscription, entitlement, reservation/quota, simulated invoices | `subscription` |
| 05 Trust & Safety | Reports, cases, classifications, enforcement actions, appeal/audit | `moderation` |
| 06 Search & Knowledge | Search projection ledger, RAG sources/chunks, evidence/citation audit | `search` |
| 07 Discovery & Recommendation | Discovery profiles, exclusions, impressions, feedback, recommendation serving state | `recommendation` |
| 08 Media Control | Media sessions, stream grants, quotas, node control | `media` |
| 09 Automation & Notification | Notifications/deliveries, webhook endpoints, automation rules/executions | `notification` / `automation` — một context, có thể hai deployables |
| 10 Analytics & ML Data Products | Consent-governed events, datasets/features, model releases/evaluation | `analytics` / Python intelligence workers |

`Realtime Gateway` **không** là business bounded context; connection/presence chỉ là transient delivery state. `Outbox Relay` và `Search Indexer` không sở hữu dữ liệu nghiệp vụ độc lập.

## 3. Mapping service và thứ tự thực hiện

**Tên thư mục sau là target**. Chỉ tạo thư mục và deployable khi có feature đủ khả năng kiểm thử.

| Target service | Runtime | Phạm vi và authoritative ownership | Bắt đầu |
|---|---|---|---|
| `services/identity` | Go | Profile, stable subject mapping, suspension projection; authentication do chính Identity đảm nhiệm: mật khẩu argon2id, mã email, Google, cấp access/refresh token và JWKS (GL-ADR-065), RBAC vẫn thuộc Community | R1 |
| `services/community` | Go | Communities, channel categories/channels, membership, invites, roles/RBAC, ban, owner transfer | R1 |
| `services/messaging` | Go | Durable send/history/threads/reactions, sequences, dedup, revisions, outbox | R1 |
| `services/realtime` | Go | WS connection/session delivery, presence, typing, fan-out, bounded buffers | R1 |
| `services/subscription` | Go | Plans, entitlement, quota reservation/meter, simulated billing | R2 |
| `services/moderation` | Go | Report → case → human/policy action/appeal; AI via optional Python adapter | R2 |
| `services/search` | **Python (GL-ADR-029, Accepted)** — IMPLEMENTED phase A | Keyword search API, indexing/projection, strict authorized retrieval, RAG Ask (AI-2), `/internal/v1/retrieve` cho QA/Catch-up | R2; semantic R3 |
| `services/qa` | Python (GL-ADR-029, Proposed) | Q&A Agent + Knowledge Cards (AI-3) | AI phase 1 |
| `services/catchup` | Python (GL-ADR-029, Proposed) | Catch-up digest + GLITCH Radio (AI-5) | AI phase 1 |
| `services/notification` | Go | Notifications, user preferences, attempts/quiet hours | R2 |
| `services/recommendation` | Go | Discovery eligibility/candidates/ranking API, feedback | R3 |
| `services/analytics` | Go | Consented event collector, dedup/export | R3 |
| `services/intelligence` | Python | Moderation inference, model evaluation/training (RAG chuyển sang `services/search` theo GL-ADR-029, Accepted) | R3 |
| `services/media` | Go | OME grants/admission/stream session state; media plane isolated | R4 |
| `services/automation` | Go | Rules/workflows/webhooks; own schema under Automation & Notification context | R4 |

**Không tạo riêng `access-service` ban đầu.** Channel permission, grants, membership và owner transfer liên quan invariant giao dịch, nên Community là authority. Nếu split về sau, cần ADR + migration/event contracts + race/failure proof. **Không tách per-table microservice.**

## 4. Giao tiếp liên service

| Từ → Đến | Kiểu | Lý do / hợp đồng | Khi phụ thuộc lỗi |
|---|---|---|---|
| Client → Traefik → domain APIs | HTTPS | Edge routing, TLS, request limits | Gateway fail → client nhận lỗi chuẩn |
| Client → Traefik → Realtime | WSS | Authenticated WS, subscribe ACL | Fallback read/backfill qua HTTP |
| Messaging → Community | Sync authorization hoặc verified short-lived policy snapshot | Quyền gửi/read channel; fail closed với critical ops | Không giả định Redis cache = nguồn quyền |
| Messaging → Subscription | Sync/guarded entitlement-quota path khi tính phí | Prevent over-quota; không chỉ cache | Explicit denial/degrade according to policy |
| Messaging → Outbox → Event bus | Async integration fact | Event sau commit, at-least-once | Chat DB vẫn hoạt động; relay retry |
| Event bus → Realtime/Notification/Moderation/Search | Async | Fan-out, side effects, search projections | DLQ/replay/reconciliation; tránh làm chat chậm |
| Search/RAG → Community | Authz before returning source | Defense against private-content leakage | Deny/omit restricted results |
| Media Control → OME | Signed grant/admission | Không tự cho publish/play theo channel ID | Deny publish, media không kéo chat xuống |

**Contract rules:** integration event là fact đã xảy ra (`message.committed`), có `event_id`, `schema_version`, `aggregate_id/version`, tenant/community scope, `occurred_at`, `correlation_id`. Consumers phải idempotent và forward-compatible với additive fields; PII tối thiểu. Không coi SQS FIFO là exactly-once processing.

## 5. Databases & transaction boundaries

- Local **có thể chung một PostgreSQL instance**, nhưng owner có schema + role/credentials riêng, cấm cross-context SQL JOIN/write/FK cascade.
- Transaction chỉ bao phủ tables mà **một owner** kiểm soát. Cross-service side effects dùng outbox/inbox, eventual consistency, reconciliation hoặc saga có lý do.
- `identity.user_profiles.id`, `community.channels.id`, `messaging.messages.channel_id` là **logical references** xuyên context. Messaging không FK sang `community.channels`.
- Không serialize toàn bộ hệ thống qua một central `shared` business package hoặc global `core` database.
- Events/policies thay đổi: contract versioning, policy version, explicit revocation latency, idempotency.

## 6. Các invariants không được phá

### Community

- Role promotion không vượt quyền hiện có; explicit channel deny được ưu tiên theo permission policy.
- Concurrent invite redemption không vượt `max_uses`; revoked/expired invite không thể redeem.
- Active community không mất owner nếu chưa có quy trình owner transfer hợp lệ.
- Role/channel/membership mutation được audit actor, before/after, reason, timestamp.

### Messaging

- **ACK only after commit**: message + sequence + outbox trong cùng transaction.
- `(channel_id, channel_seq)` unique; `(channel_id, author_id, client_message_id)` chống duplicate; idempotency same key/different payload phải conflict.
- Edit dùng version guard; delete/tombstone không bị stale event phục hồi.
- Cursor-based history không mất/trùng rows; retry/reconnect có dedup ở client.
- Fan-out failure **không** làm mất dữ liệu authoritative.

### Search / RAG / AI

- Search index chỉ là projection; index lag đo được; stale updates không overwrite newer revisions.
- Tenant/channel prefilter **và** final authorization before cited content (không tin AI model, index metadata hoặc stale ACL cache đơn lẻ).
- Agent không tự ban vĩnh viễn, chạy arbitrary SQL hay mutate tool ngoài approval policy.
- ML events tuân consent, opt-out, delete lineage và retention.

### Subscription / Media

- Quota reservation/commit/release atomic; duplicate payment simulator events không đổi trạng thái hai lần.
- OME session cần admission token, entitlement và TTL; recording default off trừ khi có consent ADR.

## 7. Nguyên tắc tổ chức Go code

```text
services/<service>/
  cmd/api/main.go
  internal/domain/<aggregate>/
  internal/application/<usecase>/
  internal/ports/                 # only if useful
  internal/adapters/inbound/
  internal/adapters/outbound/
  internal/bootstrap/
  migrations/
  tests/integration/
  Dockerfile
  go.mod
```

- One `go.mod` per Go service, dependency direction domain → (nothing infra); bootstrap wires adapters.
- Repository ports **theo aggregate/use case**, không generic CRUD framework.
- Go idioms, context/timeouts, bounded goroutines, typed errors, structured logging, trace propagation.
- Không tạo interfaces/Factory/Strategy/CQRS chỉ để trông “enterprise”; yêu cầu chứng minh lợi ích và test.
- Dùng Contracts/OpenAPI/AsyncAPI độc lập, generated clients chỉ ở layer adapter.

## 8. Repository layout (GL-ADR-017 Accepted)

Canonical paths:

```text
apps/web/                 # Next.js UI + BFF (auth session, aggregate reads — GL-ADR-026)
services/<name>/          # Go/Python deployables — create only with a testable feature
deploy/local/             # Docker Compose + Traefik
infra/terraform/          # AWS IaC (first real HCL creates this tree)
platform/kubernetes/      # Helm / Gateway API (first chart creates this tree)
contracts/                # OpenAPI / AsyncAPI when present
docs/
.github/
```

- `apps/web` is the BFF: see [nextjs-bff.md](nextjs-bff.md). It does **not** own Community RBAC or Messaging durability.
- Identity service path is `services/identity` (not `iam`).
- Present buildable scaffolds (health stub + unit/integration smoke only): `identity`, `community`, `messaging`, `realtime`, `notification`. These are **not** feature-complete services.
- Do **not** pre-create empty service folders without a buildable entrypoint and tests.
- Before adding files: verify the tree on disk, CI path filters, and owners; do not invent alternate roots without a new ADR.

## 9. Exit criteria cho một service mới

- Document owner context, invariants, dependency/failure map và contracts.
- Database schema/migrations và DB role riêng; no cross-owner writes.
- Authn/authz tests (cả negative cases), concurrency/idempotency integration tests.
- Health/readiness, OpenTelemetry metrics/traces/log redaction, graceful shutdown.
- Docker build + local Compose wiring; Helm chart chỉ khi dùng Kubernetes lab.
- CI path-aware test/build/scan; rollback/replay strategy; không tạo AWS resource ngoài approved scope.

## 10. Hạng mục cần khóa bằng ADR trước khi code sâu

- Historical read policy của private channel (trước/sau join), và search/RAG ACL lịch sử.
- Quy tắc version/expiry của permission snapshots và entitlement quotas.
- Giao thức sync của authorization (direct RPC vs signed/short-lived policy snapshot) với fail-closed bounds.
- Asset owner, upload quarantine/download scope và retention.
- Notification/Automation split boundary nếu cần 2 databases độc lập.
- Actual workload per hot channel, RTO/RPO và ngân sách AWS lab.

Xem [Architecture Decisions](architecture-decisions.md) để phân biệt **Accepted** vs **Proposed/Open**.
