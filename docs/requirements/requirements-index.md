# GLITCH — Requirements Traceability Index

> **Nguồn chuẩn:** `GLITCH_02_Features_FR_NFR_Specification_VI.docx` (và bản Markdown trong `docs/GLITCH_02_*/`), version 1.0 (2026-10-13).  
> **Trạng thái:** Index phục vụ tìm kiếm/triển khai; **không thay thế wording và acceptance criteria chi tiết trong tài liệu FR/NFR gốc**.  
> **Cập nhật:** 2026-10-19. Các owner target dưới đây được ánh xạ theo [Service Boundaries](../architecture/service-boundaries.md), không phải dữ kiện đã triển khai.

## 1. Quy tắc tra cứu cho Cursor

1. Đọc feature trong `FR-xxx` và acceptance criteria gốc trước khi code.
2. Xác định **business owner**, quyền truy cập, invariant, storage owner, API/event contract, negative cases, observability, tests và rollback.
3. Tra [Database Overview](../database/database-overview.md) để biết candidate entities, **không copy tất cả indexes mà thiếu access pattern**.
4. Nếu FR cần quyết định đang `Open`, ghi rõ assumption và hỏi trước khi chốt (xem [Architecture Decisions](../architecture/architecture-decisions.md)).
5. **Không viết “Done” khi chưa có code, kiểm thử, số đo và chứng cứ.** Các bảng dưới đây mô tả thiết kế, không phải progress tracker.

## 2. Functional Requirements — đủ 130 IDs theo nhóm gốc

**Provider amendment (GL-ADR-019):** FR-001/004 dùng AWS Cognito User Pools duy nhất, không dùng Keycloak. Offline JWT/JWKS fixtures chỉ kiểm chứng logic trong tests cô lập; login/refresh/logout thật cần Cognito environment được phê duyệt riêng. Đây là cập nhật provider/development strategy, không đổi acceptance criteria. Xem [Design review](../database/design-review.md) cho token contract và decision gates.

| Epic / Domain | FR IDs | Nội dung nguồn (tóm tắt có chủ đích) | Target owner / phase |
|---|---|---|---|
| E01 Identity / Profile | **FR-001–FR-007** (7) | OIDC/PKCE/JWT, stable profile/username, session refresh, blocks/mutes, suspension/deletion, preferences/consent | Identity · R1 |
| E02–E04 Community, Roles, Channels | **FR-008–FR-020** (13) | Community lifecycle, join/invites, bans, category/channel, roles/grants/overrides, owner transfer, thread policy, audit | Community · R1; Messaging owns durable thread state |
| E05 Durable Messaging | **FR-021–FR-034** (14) | Idempotent send, commit-before-ACK/outbox, cursor history, backfill, revisions, delete, threads, reactions, uploads, retention | Messaging · R1 core; some extensions R2 |
| E06 WebSocket & Presence | **FR-035–FR-046** (12) | Authenticated WS, ACL subscriptions, fan-out, typing/presence TTL, slow consumer, reconnect storm, multi-device, revocation | Realtime + Community policy · R1 |
| E07–E08 Attachments / Notification | **FR-047–FR-054** (8) | Presigned uploads/quarantine/scanning, mentions, notification/digest preferences, async retries/DLQ | Messaging asset owner + Notification · R2 |
| E09/E13 Trust & Safety/AI Moderation | **FR-055–FR-068** (14) | Rate/spam rules, ML classification, queue/backpressure, reports/cases/actions/appeals, audit, AI fail-safe | Moderation + Python Intelligence · R2/R3 |
| E10/E12 Search, Semantic RAG | **FR-069–FR-082** (14) | Keyword filters, idempotent indexing/tombstone, optional embeddings, hybrid retrieval, citations, source ACL, no-answer, opt-out | Search + Python Intelligence · R2/R3 |
| E15 Bounded AI Agent | **FR-083–FR-089** (7) | Read-only evidence/tools, budgets, human approval for mutations, policy recheck, audits, fallback | Moderation + Python Intelligence · R3 |
| E14/E18 Recommendation/Data | **FR-090–FR-099** (10) | Opt-in events, candidates/ranking, cold start, impression/feedback, model evaluation/canary/rollback, deletion | Analytics + Recommendation + Python · R3 |
| E11 Plans/Subscriptions | **FR-100–FR-110** (11) | Plans, entitlement state, reservations/quotas, simulated invoices/webhooks, expiry/admin overrides | Subscription · R2 |
| E16 Media/OvenMediaEngine | **FR-111–FR-121** (11) | Grants, admission, sessions, viewers/QoE, quotas, reconnect, no default recording, multiparty separate ADR | Media Control + OME · R4 |
| E17/E20 Automation/Admin | **FR-122–FR-130** (9) | Workflow automation, signed webhooks, support/audit/export/delete, AI consent, abuse controls, flags | Automation/Notification + owners · R2–R4 |

**Index coverage:** 7+13+14+12+8+14+14+7+10+11+11+9 = **130/130**. Phân loại theo **bảng FR gốc**, không tự thay đổi FR IDs.

### Các FR tạo thành critical journey đầu tiên

| Journey | FR phải đối chiếu | Acceptance test tối thiểu |
|---|---|---|
| Login & profile | FR-001, FR-002, FR-004, FR-006 | Invalid JWT→401, concurrent normalized handle uniqueness, revoked/suspended access denied |
| Community & RBAC | FR-008–FR-020 | 50 concurrent redemptions last invite use không vượt max; role escalation denied; private channel không lộ |
| Send durable message | FR-021–FR-026, FR-034 | 100× double send → one persisted; commit before ACK; same idempotency key+different body→409 |
| WebSocket & reconnect | FR-035–FR-045 | Unauthorized subscribe denied; slow consumer bounded; 1000 missed messages backfill đúng thứ tự |
| Search & private data | FR-069, FR-070, FR-074, FR-075, FR-080 | 0 unauthorized hits/citations; deleted content không resurrect khi nhận stale event |
| Quota correctness | FR-102, FR-103, FR-106 | Concurrent quota reserve không vượt balance; duplicate webhook 1 state transition |

## 3. Non-Functional Requirements — đủ 30 IDs

NFR là **mục tiêu và tiêu chí kiểm chứng**. Các con số bên dưới là design baseline từ tài liệu nguồn, **chưa xác nhận đạt được**.

| NFR | Định nghĩa / hướng kiểm tra |
|---|---|
| NFR-01 | Core Messaging API availability mục tiêu ≥99,99% rolling 30d, user-facing SLI |
| NFR-02 | 50K accepted aggregate HTTP RPS, read-heavy workload phải công bố |
| NFR-03 | Read history p99 ≤300ms trong test profile tương ứng |
| NFR-04 | Send message ACK p99 ≤500ms tới DB commit |
| NFR-05 | Community API p99 read/write theo route classes (baseline ≤350/600ms) |
| NFR-06 | Durable ACK message không được thất lạc qua các fault tests |
| NFR-07 | Live WS online delivery mục tiêu 99% dưới 1s trong test scope |
| NFR-08 | WebSocket connection target độc lập với HTTP RPS; memory/reconnect metrics |
| NFR-09 | Search p99/freshness được đo riêng (baseline p99 ≤900ms, indexing p95 ≤15s) |
| NFR-10 | RAG response time (TTFT, full answer), token budgets và fallback |
| NFR-11 | AI moderation latency/backlog/quality và fail-safe |
| NFR-12 | ML recommendation ranking latency và fallback |
| NFR-13 | Privacy/tenant isolation: không có known ACL leak trong test suite |
| NFR-14 | Media QoE riêng: startup, rebuffer, packet loss, bandwidth |
| NFR-15 | Reliability: fault isolation, rate limits/retries và expected degradations |
| NFR-16 | Secure delivery: auth/permissions, secret hygiene, TLS/security gates |
| NFR-17 | RTO/RPO: **chưa chốt** chính sách production/DR chi tiết |
| NFR-18 | Cost ceiling: báo cáo giá/giả định/budget trước cloud |
| NFR-19 | Observability: logs/metrics/traces, SLO và distributed trace correlation |
| NFR-20 | Recoverability: verified restore, reconciliation, DLQ replay runbooks |
| NFR-21 | Retention/privacy: document theo data class, consent và deletion |
| NFR-22 | Accessibility: keyboard navigation, semantics và feedback |
| NFR-23 | Compatibility: desktop/mobile browsers, media feature detection |
| NFR-24 | Evolvability: API/event versions, expand-contract migrations |
| NFR-25 | AI transparency: citations, labeled AI, appeals, budget visibility |
| NFR-26 | Noisy-neighbor: tenant fairness và kiểm tra P99 khi 1 tenant gây tải lớn |
| NFR-27 | Operational security: IAM least privilege, release provenance, audit |
| NFR-28 | Replication semantics: async at-least-once, idempotency, reconnect reconciliation |
| NFR-29 | Dataset scale: 10M/100M dataset plan, indexes/partition benchmark |
| NFR-30 | Cost report: compute, storage, egress, queue ops, AI tokens và các giả định |

**Benchmark profile nguồn:** read history 70%; metadata 20%; send 6%; membership/reaction/other writes 4%; warm/cold cache, Zipfian hot spots, ≥10M synthetic messages và ≥100K synthetic members trong kịch bản qualification. Các điều kiện và mục tiêu là giả thuyết, cần điều chỉnh theo ngân sách/tài nguyên thực.

## 4. Failure catalogue — 45 cases, theo phạm vi

**Không thay thế các expected behaviors chi tiết trong nguồn**. Đây là index để chọn test khi làm PR.

| Nhóm | Cases | Tiêu chuẩn kiểm tra |
|---|---|---|
| Durable messaging/outbox | F-001–F-008 | double send, commit/ACK loss, DB fail, outbox crash, duplicate/poison events, delay, hot channels |
| WS / cache / authorization | F-009–F-016 | reconnect storm, slow sockets, Redis down, stampede, stale ACL ban, escalation, last invite, reorder |
| Message/history/files/search | F-017–F-025 | edit race, tombstone, seq gaps, incomplete/malicious upload, deletion propagation, ACL-safe retrieval, prompt injection, no-answer |
| AI / moderation / recommendation | F-026–F-035 | LLM 429, ML false positives, backpressure, case races, agent tool limits, unauthorized mutation, stale/unsafe rec, event dedup, model rollback |
| Subscription / Media | F-036–F-041 | duplicate billing, quota race, mid-live expiry, OME unauthorized publish/crash, QoE bandwidth |
| Cloud / deployment / noisy neighbor / OBSERVA | F-042–F-045 | writer failover, regression rollback, tenant isolation, telemetry outage should not break chat |

**Lưu ý naming:** nguồn dùng case IDs `F-001…F-045` trong bảng, dù tiêu đề chương viết `FAULT-001..FAULT-045`. Dùng **F-xxx** làm canonical tests, alias FAULT nếu cần.

## 5. Release roadmap lấy từ nguồn, có update platform

| Release | Phạm vi thật sự | Exit criteria kiểm chứng |
|---|---|---|
| **R1** Core community and messaging | Repo CI, OIDC, Community/RBAC, Messaging transaction/outbox, Realtime/backfill, OTel | journeys J01/J02, F-001–004/F-009/F-013, local evidence ~1K RPS exercise; không claim 50K |
| **R2** Safety, entitlements, search | Moderation case/appeals, simulator subscription/quota, attachments, notifications, keyword Elasticsearch projection | F-006/F-015/F-022/F-036/F-037 + ACL/scan checks |
| **R3** Intelligence platform | consented analytics, ML moderation, ACL-aware RAG, recommendation evaluation | golden datasets, no forbidden citations, AI failure isolation, cost/token metrics |
| **R4** Media/scale/ops | OME one-to-many, QoE, performance, faults, Kubernetes/Helm lab, optionally AWS after approval | F-039–F-045, cost/observability/rollback evidence |

**Platform amendment:** blueprint/FR-NFR AWS stage ban đầu ghi ECS/CodePipeline; định hướng đã chốt sau đó là **Traefik + Kubernetes/Helm và EKS tùy chọn**. Điều này sửa **deployment strategy**, không tự thay đổi FR acceptance criteria.

## 6. Requirement-to-code traceability template

Dùng trong PR description, issue hoặc `docs/requirements/` cho mỗi feature:

```yaml
requirement_ids: [FR-021, FR-022, NFR-04, NFR-06]
owner_context: messaging
files_changed: []              # điền đúng sau khi implement
api_or_event_contracts: []
aggregate_invariants: []
authorization_policy: ''
storage_and_access_pattern: ''
concurrency_and_retry_policy: ''
privacy_classification: ''
tests:
  unit: []
  integration: []
  contract: []
  faults: [F-001, F-002, F-003, F-004]
metrics_and_slo_evidence: []
rollback_or_reconciliation: ''
status: not_started            # not_started | in_progress | verified
```

### Checklist Definition of Done

- [ ] Requirement ID + acceptance criteria gốc đối chiếu và không bị đổi nghĩa.
- [ ] AuthN/AuthZ/tenant context/denial tests; payload validation.
- [ ] DB invariant và migration review; idempotency/retry/failure cases.
- [ ] Unit + integration + contract + smoke tests có kết quả, không chỉ kế hoạch.
- [ ] Observability: logs/metrics/traces + không lộ dữ liệu nhạy cảm.
- [ ] Documentation/API/events versioned và backward-compatibility đánh giá.
- [ ] Có rollout/rollback/reconciliation và đánh giá cost nếu dùng AWS.
- [ ] Không đánh dấu passed với benchmark/SLO chưa thực đo.

## 7. Open requirements không được tự giả định

Historical channel access policy; entitlement scope; AI/moderation consent and default thresholds; recording/transcription policy; single-source live vs multiparty calls; retention/legal obligations; 50K workload mix và test cost cap; formal single-region vs multi-region SLO. Xem [Decision Register](../architecture/architecture-decisions.md).
