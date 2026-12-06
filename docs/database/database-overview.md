# GLITCH — Database & Data Ownership Overview

> **Tài liệu nền:** `GLITCH_03_Entities_Enums_Relationships_Indexing_Master_VI.docx` (và bản Markdown trong `docs/GLITCH_03_*/`) (**candidate database design**).  
> **Đọc cùng:** [Service Boundaries](../architecture/service-boundaries.md) · [System Overview](../architecture/system-overview.md) · [Requirements](../requirements/requirements-index.md).  
> **Version:** 1.0 · 2026-10-19 · **Không phải SQL DDL/migrations đã áp dụng**.

## 1. Bắt đầu từ đâu?

Đọc [Design review — corrections, AP mapping và decision gates](design-review.md) trước khi chuyển candidate schema thành migration. Review phân biệt lỗi tài liệu đã sửa với GRACE, role deletion, revocation và private-history policy còn cần quyết định. Identity là nhà cấp token (GL-ADR-065): `identity.auth_accounts` lưu hash argon2id, refresh token và mã email chỉ lưu SHA-256; `(issuer, subject)` vẫn là identity key của profile.

Đừng đọc 98 entities tuần tự trước khi hiểu nghiệp vụ. Chọn một hành trình — **join community → permission → send message → fetch history** — rồi đọc theo thứ tự:

1. **Business invariant:** điều gì tuyệt đối không được sai, kể cả hai request đồng thời?
2. **Owner context:** ai được quyền ghi business fact?
3. **Entities/relationships:** PK, FKs cùng owner, logical refs xuyên owner.
4. **Write transaction:** row locks, unique/check constraints, optimistic version, idempotency/outbox.
5. **Access pattern:** client/API truy vấn bằng `WHERE`, `ORDER BY`, `LIMIT`, cursor gì?
6. **Indexes/partition/caching:** chỉ chọn sau khi xem SQL và `EXPLAIN (ANALYZE, BUFFERS)`.
7. **Security:** tenant-scoping, authz source, consistency sau ban/delete, PII retention.
8. **Evidence:** integration tests, concurrency/fault tests, explain plan, p99 và rollback.

Đây là **tài liệu định hướng**; muốn SQL chính xác, quay lại bảng attributes/type/enum/index trong file Data Design và kiểm chứng trên phiên bản PostgreSQL đã pin.

## 2. Các nguyên tắc bắt buộc

- **PostgreSQL = authoritative source of truth** cho durable business facts.
- Mỗi bounded context có **database ownership**, schema và credential/role riêng; **không** có cross-context JOIN/write/foreign key/cascade. Local có thể dùng chung 1 Postgres instance.
- IDs xuyên context là **logical references**: `messaging.messages.channel_id` KHÔNG FK sang `community.channels` ở DB của Messaging.
- **Elasticsearch** lưu projection để tìm kiếm; dữ liệu có thể trễ; index không tự chứng minh quyền truy cập.
- Redis dùng cache/presence/counters ephemeral nếu đúng contract; **không** dùng Redis lock/TTL làm thay thế ràng buộc tiền, quota, membership hay committed message.
- Timestamp dùng timezone-aware UTC semantics (`timestamptz`), business IDs ưu tiên UUID theo ADR/schema evaluation; money/quota không dùng float.
- `version`/optimistic locking cho mutable aggregates khi cần; retention/soft-delete/tombstone dựa trên state machine và pháp lý (chưa chốt chung cho mọi bảng).
- Enum, JSONB, partition, covering index là **lựa chọn có điều kiện**, không tự động tạo vì có trong design proposal.
- Events/outbox mang schema version và causal IDs để truy vết; không phát full PII vào generic event bus.

## 3. 98 business entities trong Data Design — theo 10 contexts

**Các tên sau được lấy từ Master Entity Dictionary của file nguồn.** Chưa xác nhận đã có tương ứng physical tables.

### 01 — Identity & User Profile (6 entities)

`user_profiles`, `user_preferences`, `user_topic_interests`, `user_blocks`, `user_sessions_audit`, `account_deletion_requests`.

- **Business invariants:** OIDC `(oidc_issuer, oidc_subject)` bất biến/unique; normalized public handle có quy tắc uniqueness/soft deletion; suspended user bị deny kể cả token chưa hết hạn.
- **Truy cập chính:** resolve OIDC identity; public profile; privacy settings; blocks/mutes; deletion workflow.
- **Indexes cần xét:** unique `(oidc_issuer, oidc_subject)`; partial unique normalized handle theo policy của active account. Chọn collation/casefold/Unicode policy trước khi tạo index.
- **Cẩn thận:** OIDC issuer/subject khác GLITCH user ID; không lưu IdP password. Nếu user có nhiều provider identities thì yêu cầu account linking ADR mới.

### 02 — Community & Access (12 entities)

`communities`, `community_memberships`, `community_roles`, `membership_role_grants`, `channel_categories`, `channels`, `channel_permission_overrides`, `community_invites`, `invite_redemptions`, `member_ban_records`, `ownership_transfers`, `access_policy_audit`.

- **Business invariants:** membership uniqueness theo community/user; invite TTL/revoke/max uses atomic; role escalation denied; explicit channel deny precedence; owner transfer được bảo vệ.
- **Truy cập chính:** resolve membership/role/permission khi đọc/gửi message; list channels; invite redemption; admin audit.
- **Risk:** check quyền trên client hoặc trong Search index không đủ; authority là Community, với policy version và bounded revocation lag cần đo.
- **Owner:** Community giữ Channel/RBAC, **không split `access-service` ban đầu**.

### 03 — Messaging (13 entities)

`channel_sequences`, `messages`, `message_revisions`, `message_idempotency_keys`, `threads`, `message_reactions`, `message_reaction_counts`, `message_mentions`, `message_attachments`, `uploaded_assets`, `message_pins`, `read_cursors`, `message_retention_jobs`.

- **Business invariants:** unique per-channel sequence; idempotent send; commit message+sequence+outbox trước ACK; edits có version; delete tombstone; replies/threads obey channel/root authorization.
- **Truy cập chính:** recent/older message page, reconnect backfill by `after_seq`, edit/reaction, mention read/unread.
- **Risk:** hot channel sequence row/locking; pagination by timestamp/offset dễ gây duplication/gaps trong concurrent writes; stale search events không resurrect deleted data.

### 04 — Subscription & Entitlement (12 entities)

`plans`, `plan_versions`, `plan_entitlements`, `subscriptions`, `subscription_transitions`, `entitlement_snapshots`, `usage_periods`, `usage_reservations`, `usage_events`, `invoices`, `invoice_lines`, `payment_simulator_events`.

- **Business invariants:** versioned plan; quota reservation/commit/release atomic; duplicate/out-of-order simulator events xử lý idempotent; expired plan policy được thực thi có hiệu lực.
- **Scope:** mô phỏng hóa đơn/payment, **không thanh toán thật, không card credentials**.
- **Open:** user-vs-community quota/entitlement ownership; expiry/grace và pricing/retention.

### 05 — Trust & Safety / AI Moderation (10 entities)

`community_safety_policies`, `moderation_reports`, `moderation_cases`, `moderation_case_reports`, `moderation_classifications`, `moderation_actions`, `moderation_appeals`, `spam_rate_counters`, `ai_agent_runs`, `ai_agent_tool_calls`.

- **Business invariants:** one enforcement action under concurrent case processing; appeal and human approval; no unapproved permanent AI ban; evidence access audit.
- **Risk:** PII/prompt injection/leakage; model classification is **advisory signal**, not authorization authority.

### 06 — Search & Knowledge / ELK / RAG (7 entities)

`search_projection_ledger`, `knowledge_sources`, `knowledge_chunks`, `rag_query_audit`, `rag_answer_citations`, `rag_feedback`, `search_index_definitions`.

- **Business invariants:** index projection has tenant/channel ACL metadata + `content_revision`; events apply idempotently; final ACL recheck on every source/citation; tombstone dominates stale updates.
- **Stack:** on-prem = **Elasticsearch + Logstash + Kibana (ELK)**; Elasticsearch search indices và logging data streams phải có privileges/retention khác nhau.
- **Risk:** no private hit leakage; no citation of deleted/inaccessible source; no arbitrary SQL tool calls.

### 07 — Discovery & Recommendation (9 entities)

`community_discovery_profiles`, `community_topics`, `community_topic_assignments`, `user_recommendation_preferences`, `user_community_exclusions`, `recommendation_requests`, `recommendation_impressions`, `recommendation_feedback`, `candidate_cache_manifest`.

- **Business invariants:** opt-out/exclusions/private community eligibility honored before ranking; exposure→join metrics unbiased.
- **Risk:** model/stale candidate never overrides current community privacy/safety rules.

### 08 — Media Control (OME) (6 entities)

`media_channels`, `media_sessions`, `media_stream_grants`, `media_nodes`, `media_usage_intervals`, `media_recording_artifacts`.

- **Business invariants:** signed publish/play grant, TTL/entitlement and quota, isolation from core chat.
- **Scope:** one-to-many OME broadcast. Recording **disabled by default**; multiparty interactive conferencing cần SFU decision khác.

### 09 — Automation & Notification (7 entities)

`notification_preferences`, `notifications`, `notification_deliveries`, `webhook_endpoints`, `automation_rules`, `automation_executions`, `webhook_deliveries`.

- **Business invariants:** dedup delivery attempts, signed webhooks, retry/backoff/DLQ, preferences/quiet hours, no accidental retry storms.
- **Deployment:** có thể tách notification/automation workers theo workload, nhưng cùng **domain ownership map** phải được mô tả rõ nếu split database.

### 10 — Analytics & ML Data Products (16 entities)

`collector_event_registry`, `behavior_events`, `collector_dedup_registry`, `event_export_batches`, `datasets`, `dataset_versions`, `feature_definitions`, `user_feature_snapshots`, `community_feature_snapshots`, `user_community_feature_snapshots`, `training_jobs`, `model_registry`, `model_releases`, `offline_evaluations`, `model_prediction_logs`, `consent_change_events`.

- **Business invariants:** consent/opt-out enforced on collection and training; event dedup; time-split evaluation, lineage/erasure, versioned model releases.
- **Risk:** recommendation feedback loops; stale feature models; PII in training datasets; logs/exports retention.

**Kiểm đếm:** 6 + 12 + 13 + 12 + 10 + 7 + 9 + 6 + 7 + 16 = **98 entities** được đề xuất trong tài liệu nguồn.

## 4. Infrastructure tables — mỗi write-owning schema tự sở hữu

File Data Design có `outbox_events`, `consumer_inbox` và `schema_migrations` (**không phải một central shared cross-domain transaction schema**).

| Table | Vai trò | Rule |
|---|---|---|
| `outbox_events` | Persist integration facts cùng business write trong 1 transaction | Relay at-least-once; publish/retry/lock/retention rõ |
| `consumer_inbox` | Dedup `(consumer_id, event_id)` hoặc key được định nghĩa tương đương | Dedupe và side effect transactional khi DB owner cho phép |
| `schema_migrations` | Theo dõi migrations theo service owner | Quyền apply riêng; version, backup, expand/contract |

**Không** dựa vào queue ACK để bảo đảm đúng một lần ở business layer. Consumer có thể crash sau side effect nhưng trước queue ACK; handler phải idempotent.

## 5. Critical SQL/transaction contracts

### 5.1 Durable SendMessage (FR-021, FR-022, FR-034; F-001…F-004)

```text
Validate JWT + Community authorization + entitlement if required
  -> validate client_message_id and normalized body/payload fingerprint
  -> BEGIN
       find existing idempotency record; same key/different request -> conflict
       allocate channel sequence using transactionally protected row
       INSERT message
       INSERT idempotency registry / unique keys
       INSERT outbox event for MessageCommitted
     COMMIT
  -> successful HTTP ACK with message_id + channel_seq
  -> outbox relay -> realtime/search/notifications consumers
```

**Implementation note:** thứ tự SQL/unique reservation/locking phải được thiết kế tránh deadlock và hai concurrent requests cùng key. Trường hợp duplicate detected có thể cần retry transaction để **trả cùng canonical message**. Đừng sao chép pseudocode thành production SQL mà không có concurrency tests.

**Hard guarantees ở database:**

- Unique `(channel_id, channel_seq)`.
- Unique `(channel_id, author_user_id, client_message_id)` hoặc durable dedup registry tương đương, theo actual field names của migration.
- Commit success là ranh giới của ACK; outbox event cùng transaction.
- Distinguish `committed but HTTP response dropped` vs `not committed`; client retry phải reconcile canonical ID.

### 5.2 Keyset history/backfill (FR-023/FR-024)

Ví dụ query **minh họa**, cần điều chỉnh actual schema/visibility predicates:

```sql
SELECT id, channel_id, channel_seq, author_user_id, body_text, status, created_at
FROM messaging.messages
WHERE channel_id = $1
  AND channel_seq < $2
ORDER BY channel_seq DESC
LIMIT $3;
```

Index **candidate**: B-tree `(channel_id, channel_seq DESC)` cho `WHERE channel_id` + `ORDER BY seq DESC`. PostgreSQL có thể scan B-tree theo chiều ngược tùy index/operation; đừng tạo index trùng mà không đo. `LIMIT` cần bound, query phải đi qua authorization trước và lọc tombstones/visibility theo policy.

`after_seq > cursor` dùng ở reconnect theo thứ tự tăng và dedup client. Sequence được cam kết ở DB; WebSocket arrival order không thay thế thứ tự canonical.

### 5.3 Concurrent invite redemption (FR-009/FR-010, F-015)

- Unique invite/token hash; expire/revocation policy.
- Guard `uses < max_uses` bằng atomic conditional update / row lock trong transaction.
- Bảo đảm membership create/dedup + consume invite nhất quán, xử lý retries.
- Test 50 concurrent last-slot requests và đếm invariant sau commit.

### 5.4 ACL and delete propagation (FR-069/FR-070/FR-074/FR-075/FR-080)

- Community là authority; Search prefilter theo tenant/allowed channels **và** final authorization on retrieved/cited source.
- Search indexer áp dụng sequence/content revision/version guard để tránh out-of-order events làm hồi sinh dữ liệu bị tombstone.
- Deletion/ban event phải có audit, replay/reconciliation và measurable revocation/index lag.

## 6. Indexing: query-first, benchmark-led

**Không tạo hết “candidate indexes” từ Data Design ngay.** Đối với mỗi index mới, lập record:

| Kiểm tra | Câu hỏi |
|---|---|
| Access pattern | Endpoint nào? `WHERE`, `JOIN`, `ORDER BY`, `LIMIT` nào? |
| Key order | Leftmost prefix, equality vs range, ASC/DESC, selectivity? |
| Uniqueness | Invariant buộc DB phải enforce unique/check/foreign key cùng owner? |
| Workload | Read QPS, write QPS, rows/tenant, hot channels, retention? |
| Storage/write cost | Index bytes, WAL, HOT update impact, vacuum/bloat? |
| Evidence | EXPLAIN (ANALYZE, BUFFERS), p50/p95/p99, planner/statistics? |
| Redundancy | Existing PK/unique index đã cover prefix không? |
| Production migration | Concurrent create limitations, lock duration, backfill, rollback? |

Ví dụ index unique cho `user_profiles(oidc_issuer, oidc_subject)` chủ yếu bảo vệ identity invariant, không chỉ “tối ưu query”. Partial unique index cho normalized handle phụ thuộc chính sách tái sử dụng handle sau deletion; cần policy trước. **Không tuyên bố truy vấn luôn dưới 1ms** chỉ nhờ index — latency phải đo với workload thực.

### Partitioning / sharding

**Chưa chốt chiến lược partition.** Partitioned unique constraints, routing, retention, global uniqueness, connection budgets và hot channels có trade-offs. Chỉ chọn sau khi có data distribution + benchmark. `channel_sequences` hot row là bottleneck cần đo, không “fix” bằng cách thêm worker.

## 7. Tenant isolation và security

- Mọi API đi qua JWT + Community policy + resource scope; **không tin IDs do client gửi**.
- Dùng per-service DB role, minimal privileges; migrations dùng role tách với app runtime.
- Query phải luôn scope tenant/community/channel được phép (kể cả nested resources và admin tools).
- PostgreSQL RLS có thể là **defense in depth** khi đáp ứng mô hình connection pooling, session context và policy tests; không coi RLS tự thay thế business authorization.
- `search_projection_ledger`, Elasticsearch data và RAG citations phải giảm tối đa bản sao PII, có TTL/retention và erasure path.
- PostgreSQL backups, WAL/PITR và restore drills là bắt buộc trước production; Elasticsearch index phải rebuildable theo chính sách; tránh backup duy nhất nằm trong cluster đang chạy.

## 8. Migration ownership và release safety

```text
services/identity/migrations/
services/community/migrations/
services/messaging/migrations/
services/subscription/migrations/
... (chỉ tạo khi service tồn tại)
```

- Tách migration pipeline per owner; app credentials không có `CREATE/ALTER` privileges tùy tiện.
- Mở rộng → migrate/backfill → deploy code tương thích → contract, ưu tiên backward-compatible schema.
- Migration có nguy cơ lock/scan rất lâu cần rehearsal trên dữ liệu representative; không xóa cột trước khi tất cả consumers hết đọc.
- Rollback **schema/data không đồng nghĩa rollback Docker image**. Trước destructive migrations phải có backup, recovery và kế hoạch phù hợp.
- Không `DROP`/truncate/delete live data hay chạy migrations production tự động nếu chưa được duyệt.

## 9. Mapping đến code & tests

| Change | Owner | Checks bắt buộc |
|---|---|---|
| `community_memberships`, roles, channels | Community | uniqueness, last invite race, permission inheritance/escalation, tenant boundary |
| `messages`, `channel_sequences` | Messaging | double send 100x, commit-before-ACK, hot row, cursor backfill, edit version |
| outbox/inbox | Từng owning service | duplicate/poison event, publish crash, replay idempotency |
| search projections/RAG | Search | deleted/revoked hit leakage, citations authorization, lag, stale index |
| quota ledger | Subscription | atomic reserve, duplicate simulator webhook, expiry race |
| analytics dataset | Analytics/Intelligence | consent, deletion, event dedup, offline evaluation leakage |

**Release gate:** physical schema introspection (`pg_catalog`), migration round trip/rehearsal, `EXPLAIN` evidence, lock wait/WAL/IO budget, security/privacy tests và backup restore proof.

## 10. Những điểm cần xác nhận trước khi tạo migration thực tế

1. Private channel historical visibility/ACL; actor versus resource authorization consistency.
2. Multi-provider identity linking vs unique `(issuer,subject)` per account.
3. Exact nullable fields, enums, retention, status transitions theo acceptance criteria; candidate tables chưa đủ làm physical DDL.
4. Attachment quarantine owner, malware scanning, object key validation/download policy.
5. `channel_seq` lock pattern và throughput target per hot channel.
6. Subscription quota ownership (user/community), atomic ledger details.
7. Tenant data residency, erasure/legal hold, AI consent, recording policy.
8. Index/partition design after representative query benchmark.

**Agent instruction:** Đừng tự generate toàn bộ 98 tables, 94 enums hay hàng trăm indexes chỉ để “implement Database Design”. Bắt đầu từ R1: Identity → Community & Access → Messaging. Mỗi PR gắn FR/acceptance, SQL explain, concurrency tests và rõ ai được quyền thay đổi schema.
