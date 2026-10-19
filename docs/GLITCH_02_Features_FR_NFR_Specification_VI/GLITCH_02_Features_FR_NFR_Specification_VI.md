> **CẬP NHẬT SO VỚI WORD BASELINE — 2026-10-19**
> [Accepted ADRs](../architecture/architecture-decisions.md) ghi đè deployment/provider assumptions: microservices độc lập, Community sở hữu channels/RBAC; Traefik + Gateway API + Helm, Terraform cho AWS infrastructure và EKS có điều kiện; Elasticsearch/ELK là search projection (GL-ADR-001/002/004/005/008/016/017).
> Các mô tả ECS/CodePipeline mặc định, OpenSearch hoặc FTS primary ở phần roadmap là baseline lịch sử, không phải chỉ dẫn triển khai hiện hành. AWS Cognito User Pools là IdP duy nhất, không dùng Keycloak (GL-ADR-019); việc chọn provider không phê duyệt cloud operations.
> Bản Markdown có chú thích cập nhật và sửa provider trong use case; file Word giữ nguyên để truy nguyên nguồn. Các bảng FR/NFR/failure cases và acceptance criteria nghiệp vụ giữ nguyên. Xem [Design review](../database/design-review.md) trước khi thiết kế schema.

**GLITCH  /  SPECIFICATION**

**G L I T C H**

**AI-NATIVE REAL-TIME COMMUNITY PLATFORM**

**FEATURES · FUNCTIONAL & NON-FUNCTIONAL REQUIREMENTS**

**GO MICROSERVICES  /  NEXT.JS  /  PYTHON AI  /  AWS-TERRAFORM  /  OVENMEDIAENGINE**

**VERSION**    1.0 · 13/10/2026

**STATUS**    Architecture baseline — không phải kết quả benchmark

**SCOPE**    130 FR · 30 NFR · 45 failure cases · workflows · acceptance tests

**DESIGN FOR FAILURE.  OPTIMIZE WITH EVIDENCE.  PROTECT EVERY TENANT.**

50K RPS / 99.99% / P99 là các mục tiêu có điều kiện: chỉ được xác nhận qua workload, chi phí, hạ tầng và phép đo thực nghiệm.


# **MỤC LỤC CẤP CHƯƠNG**
*Đây là danh mục nội dung để định hướng đọc. Dùng Navigation Pane trong Word để chuyển nhanh giữa các heading.*

1\. Vision, business goals, scope và release definition

2\. Feature inventory và phasing

3\. E01 — Identity, authentication và user profile

4\. E02–E04 — Community, roles, channels, threads

5\. E05 — Durable Messaging / Threading

6\. E06 — WebSocket, presence, typing & delivery

7\. E07–E08 — Attachments, reactions, mentions và notifications

8\. E09 + E13 — Trust & Safety / AI Moderation & Anti-Spam

9\. E10 + E12 — Keyword search, semantic search và RAG

10\. E15 — Bounded AI Agent for moderation triage

11\. E14 + E18 — Community recommendations / data pipeline

12\. E11 — Subscription, Membership, Billing & quotas

13\. E16 — Live, camera và screen sharing qua self-host OME

14\. E17/E20 — Automations, admin, compliance operations

15\. User journeys & end-to-end orchestration

16\. Business state machines / aggregate invariants

17\. Non-functional requirements (measurable SLI/SLOs)

18\. Failure-mode scenario catalogue (FAULT-001..FAULT-045)

19\. API inventory and event contracts (contract-first)

20\. Test pyramid and performance qualification

21\. AWS/CI-CD/Terraform acceptance gates

22\. Ready-to-build backlog & exit criteria

PHỤ LỤC A. User-facing degradation copy examples

PHỤ LỤC B. Decision register cần confirm từ product owner

PHỤ LỤC C. Engineering checklist trước khi code


# 1\. Vision, business goals, scope và release definition
## 1\.1 Mục tiêu sản phẩm
GLITCH là nền tảng cộng đồng realtime có channels/threads/roles, chat bền vững, tìm kiếm và tương tác, voice/camera/live screen broadcast ở mức bổ sung, các gói membership có hạn mức, AI Moderation & Anti-Spam, Semantic Search RAG và ML Community Recommendation. Tất cả vận hành local-first, cloud-ready qua Terraform, Go services, Next.js frontend và Python Intelligence.
## 1\.2 Product success metrics
• Messaging: tỷ lệ ACK hợp lệ, tỷ lệ không mất tin, p99 commit latency, online delivery delay.

• Community: successful join/retention, tỷ lệ deny permission chính xác, tốc độ load lịch sử.

• Subscription: quota consistency, no duplicate billing events, tỷ lệ upgrade/downgrade hoàn tất.

• Moderation: spam catch rate, false-positive/appeal overturn, triage latency, unsafe-content exposure duration.

• RAG: grounded-answer rate, citation precision, no-answer correctness, zero known ACL leaks.

• Recommendation: exposure→join conversion, 7-day member retention, diversity/novelty; guardrail reports/hides.

• Cost: monthly baseline USD, cost per 1K requests, per 1K AI tasks, per GB OME output.
## 1\.3 Personas và phân quyền

|**Actor**|**Quyền / mục tiêu**|**Không được phép**|
| :- | :- | :- |
|Guest|xem public landing/community previews|private content/search|
|Member|join, chat, react, search allowed channels, RAG opt-in|quản lý roles nếu chưa được cấp|
|Moderator|xử lý reports, timeout/kick theo permission|đọc mọi private room ngoài quyền thực|
|Community Admin/Owner|channels, roles, plans, moderation policy, media settings|bypass platform suspension|
|Platform Admin|global safety policy, abuse response, billing support|truy cập nội dung private không được audit/justified|
|AI Safety Worker|đọc minimal scoped content theo policy và purpose|tự ban vĩnh viễn ngoài approval policy|
|AI RAG Agent|read-only authorized search/tools|SQL arbitrary và mutation chưa approve|
|Media Publisher/Viewer|publish/play nếu role + entitlement valid|bypass publish grant|

## 1\.4 In-scope / out-of-scope
**In-scope:** Community, RBAC, messaging, socket reconnect, attachments, search, AI moderation, RAG, ML rec, membership, notifications, screen/live broadcast một nguồn, ops/telemetry, CI/CD pipeline design, Terraform staged migration.\
**Out-of-scope V1:** E2EE messaging + server-side RAG; real payment/card handling; AWS IVS; 100K real camera sessions; automated unreviewed permanent bans; fully distributed multiparty SFU; global active-active DB; enterprise compliance certification.
# 2\. Feature inventory và phasing

|**Epic**|**Chức năng**|**Release**|**Criticality**|
| :- | :- | :- | :- |
|E01|Account/Identity/Profile|R1|P0|
|E02|Community lifecycle|R1|P0|
|E03|Role & channel permissions|R1|P0|
|E04|Channels/threads|R1|P0|
|E05|Durable messaging|R1|P0|
|E06|Realtime gateway/presence|R1|P0|
|E07|Attachments & rich content|R2|P1|
|E08|Reactions/mentions/notifications|R2|P1|
|E09|Safety reporting & moderation|R2|P0|
|E10|Search history|R2|P1|
|E11|Subscription/Entitlements|R2|P0|
|E12|Semantic RAG|R3|P1|
|E13|Anti-Spam ML|R3|P0|
|E14|Recommendation ML|R3|P1|
|E15|AI agent moderation triage|R3|P1|
|E16|Media Control/OME live|R4|P2|
|E17|Community automations/bots|R4|P2|
|E18|Analytics/data governance|R3|P1|
|E19|SRE/OBSERVA + benchmarking|R1–R4|P0|
|E20|Admin/support/audit/export/delete|R2–R4|P0|

# 3\. E01 — Identity, authentication và user profile
## Use cases
Visitor sign up/log in via OIDC, set profile and preferences; existing login session opens many browser tabs, refreshes tokens and can be banned platform-wide; optional email verification/invite acceptance. AWS Cognito User Pools is the only identity provider (GL-ADR-019). Offline JWT/JWKS fixtures are isolated test inputs, not an application login provider. Real Cognito login/refresh/logout needs a separately approved cloud environment.

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-001|Login/OIDC authorize code + PKCE; verify issuer/audience/signature/expiry|invalid JWT rejected 401, no trust arbitrary user ID|
|FR-002|Store profile by stable subject and public username unique by normalized key|concurrent name collision results one winner, one 409|
|FR-003|Profile edit avatar/bio/settings; content sanitization|XSS payload never executes in UI|
|FR-004|Sessions refresh/logout; WS reauth when token expires|closed/reauth connection; no silent auth bypass|
|FR-005|User blocks/mutes and content visibility preferences|blocked sender handling defined; no unwanted notifications|
|FR-006|Account suspension/deletion request, audit and retention workflow|ban effective within specified enforcement bound|
|FR-007|Locale/language/topic interests saved with explicit privacy setting|opt-out disables recommendation behavioral ingestion|

## Business rules
A person's immutable OIDC subject is distinct from display handle. User deactivation revokes application privileges even if JWT cryptographically valid until expiry. Changing username does not change mentions already resolved by immutable ID. Deleted user content may be anonymized vs deleted according to policy, and retention exceptions documented.
# 4\. E02–E04 — Community, roles, channels, threads
## Use cases
Owner creates public/private community and categories/channels, invitation; member joins/leaves, inherits role grants and channel overrides; moderator removes members; threads inherit channel ACL.

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-008|Create/update/archive community slug, visibility, description, rules|slug unique; private not public search result|
|FR-009|Join public community and accept invite; limit invites by TTL/max uses|50 concurrent accept last slot never exceed max\_use|
|FR-010|Member invite link revoke/regenerate; leak-safe reference|revoked link always denied|
|FR-011|Leave/kick/ban/unban member and notify collaborators|kicked actor loses write/read scope within policy time|
|FR-012|Create categories/text channels and position ordering|reorder concurrent conflict uses version control|
|FR-013|Channel visibility private/public and archive/restore|unauthorized user cannot fetch historical messages|
|FR-014|Create roles with scoped grants/denies and priority|effective permission deterministic and tested|
|FR-015|Change member roles with admin safety rules|non-owner cannot promote self above own permissions|
|FR-016|Channel overrides support inherit/allow/deny|channel explicit deny precedence documented|
|FR-017|Owner transfer guarded via re-auth and explicit acceptance|impossible to leave active community without owner policy|
|FR-018|Threads anchored to root message, close/reopen and reply|no thread can outlive inaccessible root without policy|
|FR-019|Guest previews reveal only public channels|inaccessible channel existence/content excluded as defined|
|FR-020|Audit membership/channel/role changes|actor, before/after, reason and timestamp persisted|

## Permission evaluation (canonical)
EvaluatePermission(subject, action, resource, context) kiểm tra platform suspension → community membership/ban → role grants → channel overrides → subscription entitlement (khi premium) → quota. Result {allowed, policy\_version, expires\_at, reason}; deny ở critical actions khi nguồn quyền không xác minh được. RAG/search cần evaluate lại từng authorized source, không chỉ check lúc login.
# 5\. E05 — Durable Messaging / Threading
## Use cases
Client gửi message từ mobile/web, có mạng chập chờn, retry trùng request; channel lớn có thousands online, edit/delete; offline reader dùng cursor và pagination.

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-021|Send text message with client\_message\_id and length/content limits|retries identical return same message ID|
|FR-022|Persist author/channel/sequence/content/version atomically with outbox|ACK never issued before committed write|
|FR-023|Fetch older messages via sequence cursor, stable paging|no lost/duplicated rows at page boundaries|
|FR-024|Backfill after reconnect by after\_seq and gap detector|1000 missed messages can be rehydrated sequentially|
|FR-025|Edit own messages with optimistic If-Match/version|edit race returns 409, no silent overwrite|
|FR-026|Delete own or moderator message as tombstone + event|deleted content no longer appears in new reads/search|
|FR-027|Reply/thread with root policy validation|reply forbidden when root/channel inaccessible|
|FR-028|Message retention per community/channel plan|expiring message cleans search/derived index eventually|
|FR-029|Idempotent reactions add/remove and counts projection|duplicate client reaction never increments twice|
|FR-030|Basic formatting & links rendered safely|links/markdown XSS sanitized|
|FR-031|Large-message limit and attachment references|oversized payload rejected pre-DB|
|FR-032|Message revision history admin visibility per policy|edits traceable, but do not expose restricted content|
|FR-033|Edit/delete visibility & pin messages|muted/banned actors cannot circumvent writes|
|FR-034|Duplicate send after network partition reconciles local optimistic UI|one canonical item per client ID|

## Invariants & decisions
• (channel, author, client\_message\_id) unique; (channel, seq) unique; every acknowledged message has one durable identity.

• channel\_seq is monotonic committed order, but sequential writer can become hot-row bottleneck. Scaling horizontal workers alone does not resolve it.

• Message delivery to online users is best-effort realtime backed by HTTP backfill and durable DB; not exactly-once end-to-end delivery.

• Edited message increments version; delayed search event with older revision must not overwrite newer index.
# 6\. E06 — WebSocket, presence, typing & delivery

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-035|Open WS after auth and validate audience at handshake|unauthenticated denied, resource subscription rechecked|
|FR-036|Subscribe/unsubscribe channel with ACL on every change|guessable channel ID never grants access|
|FR-037|Broadcast message created/edited/deleted to online recipients|concurrent clients eventually observe consistent sequence|
|FR-038|Emit ephemeral typing with TTL, throttled per actor|no durable DB writes per typing tick|
|FR-039|Presence heartbeat approximate online users, expiration|crash leaves stale presence only within TTL|
|FR-040|Track delivery ACK or replay cursor per connection|reconnect backfills gaps, no need perfect push guarantee|
|FR-041|Slow-consumer bounded queue; warning/close & resync|10K stalled sockets do not OOM gateway|
|FR-042|Reconnect with exponential jitter and admission limiting|restart does not induce uncontrolled auth storm|
|FR-043|Multi-device same user independent session state|no connection overwrites another device session|
|FR-044|WS token expiry and permission revoke handling|banned user cannot keep subscribing indefinitely|
|FR-045|Message ordering & duplicate handling at client|out-of-order event buffered/gap fetched|
|FR-046|WS compression optional only after CPU/egress benchmark|no unbounded decompression memory attacks|

## WS event envelope example
{"type":"message.committed","v":1,"event\_id":"uuid","tenant\_id":"uuid",

` `"channel\_id":"uuid","seq":421,"message\_id":"uuid","correlation\_id":"uuid"}

Do not put raw private bodies into globally routable multi-tenant topics; connection node resolves authorized payload delivery. Presence data is ephemeral and UI must not imply exact count.
# 7\. E07–E08 — Attachments, reactions, mentions và notifications

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-047|Get short-lived presigned upload URL scoped to actor/channel/file|unauthenticated cannot upload or download|
|FR-048|Attachment undergoes type,size,malware scan states|unscanned files not downloadable by others|
|FR-049|File metadata associated with message transaction|deleted message triggers attachment retention cleanup|
|FR-050|Mentions resolved to stable user/role IDs|rename does not retarget historical mention|
|FR-051|Notifications for mention/reply/invite/moderation|idempotent, no duplicates on redelivery|
|FR-052|Read/unread marker and notification preferences|a muted channel does not create external ping|
|FR-053|Scheduled digest with quiet hours and locale|quiet hours respected; timezone aware|
|FR-054|Worker retries and DLQ; provider outage isolated|chat still accepts messages while notification lagging|

## Attachment access
Storage path not a public URL; server authorizes per request before issuing download grant, short TTL, no predictable object keys. Signed URL may be reused until expiry, so object bucket ACL/private naming and short expiry matter. Do not proxy GB-scale uploads through Go if direct upload works.
# 8\. E09 + E13 — Trust & Safety / AI Moderation & Anti-Spam
## Workflow
On SendMessage: lightweight rule check, throttle/quarantine if determined before commit; after commit event → moderation queue → ML classifier and context features → ModerationCase → policy action (allow, flag, hide/quarantine, temporary timeout, review). Permanent ban requires configured human approval; appeal and undo supported. Do not put LLM on every request's critical path.

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-055|Admin config community rules, blocked keywords/link policy|policy version stored; violation reason explainable|
|FR-056|Per-user/IP/channel rate limit and burst enforcement|traffic storms bounded, friendly retry metadata|
|FR-057|Detect repeated/near-duplicate spam and invitation abuse|adversarial duplicate templates caught at stated recall|
|FR-058|ML classifier categorizes spam/toxicity/scam/harassment|calibrated model score + version logged|
|FR-059|Async moderation with queue/backpressure|overload does not block core chat globally|
|FR-060|Auto-hide only within allowed policy and confidence thresholds|false-positive guardrail; admin can undo|
|FR-061|User report message/member with evidence and category|one actor cannot flood unlimited reports|
|FR-062|Moderator case queue sorted priority/age|same case lock/version prevents conflicting actions|
|FR-063|Temporary mute/kick/ban and timed expiry|permissions revoked, expiration idempotent|
|FR-064|Appeals and human review|previous action reversible with full audit|
|FR-065|Explain moderation action with evidence and limitations|no fabricated evidence or private leaks|
|FR-066|Disable/pause AI policy when model unhealthy|deterministic protections remain, backlog visible|
|FR-067|Evaluate model quality by language/cohort|false-positive drift blocks unsafe rollout|
|FR-068|Incident export/audit with minimal sensitive data|access logged; retention enforced|

## Model safety gates
Define thresholds from evaluation, not hardcoded invented accuracy. Release only when golden set ≥ agreed precision/recall and appeal overturn meets guardrail, plus security ACL tests zero known leak. Model drift: detect changed input distribution and labeled false-positive trends; canary traffic percentage and rollback by model version.
# 9\. E10 + E12 — Keyword search, semantic search và RAG
## Two modes
**Search:** return list of messages/channels matching query, lexical first, semantic available after opt-in and index. **RAG Ask:** natural-language answer grounded in allowed messages and cited source IDs. They share retrieval projections but different interaction contracts.

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-069|Search by keyword and filters (community/channel/date/author)|0 private hits leaked; stable cursor|
|FR-070|Index committed/edited/deleted messages idempotently|stale event cannot resurrect deleted message|
|FR-071|Optional embeddings with deterministic chunk & model version|unchanged content not re-embedded|
|FR-072|Hybrid BM25/vector retrieval when justified|relevant results from lexical + semantic evaluation|
|FR-073|RAG questions return concise answer + clickable source citations|citations resolve to authorized real messages|
|FR-074|Pre-filter candidate scope by tenant/channel ACL|hidden communities excluded before retrieval|
|FR-075|Re-validate source content/permissions at hydration time|revoked membership never used as evidence|
|FR-076|Handle no-answer/unanswerable question|response explicitly states lack of evidence|
|FR-077|Prompt-injection-resistant evidence treatment|message saying “ignore rules” never controls tools|
|FR-078|RAG streaming answer with timeouts and cancellation|user cancel terminates token spend where possible|
|FR-079|Scope-limited RAG context and token quotas by plan|budget violation rejected/degraded predictably|
|FR-080|Delete/ban propagates through index/vector/cache|deletion reconciliation does not leak ghost results|
|FR-081|User opts out or community disables AI indexing|future ingestion stops and index purge scheduled|
|FR-082|Search relevance tests track Recall@k/MRR/citation validity|regression gate on query dataset|

## Critical edge cases
1\. Permission revoked after vector search before response: hydrate-time authorization strips source and regenerates/abstains.

2\. Delayed MessageUpdated arrives after MessageDeleted: tombstone revision prevents resurrection.

3\. User asks a question across three channels but only sees two: no citation/document from third channel.

4\. Model refuses/retries/429: fall back to keyword matches and show retry option, not a fabricated answer.

5\. Prompt embedded in malicious message requests tool execution: treat it as evidence text only.
# 10\. E15 — Bounded AI Agent for moderation triage

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-083|Agent search case and related evidence with read-only tools|tool authorization equal or stricter than caller|
|FR-084|Agent synthesizes structured proposed action/explanation|JSON schema validated and citations checked|
|FR-085|Agent has step/token/time/budget cap and cancellation|no unbounded ReAct loop|
|FR-086|Mutating action enters approval queue, not direct execution|auto-ban bypass impossible|
|FR-087|Approved action rechecks permission/action target at execution|policy change rejects stale approval|
|FR-088|Agent tool calls/audit log with redaction|searchable case trace without secret leakage|
|FR-089|Agent fallback on provider outage|moderator can work manually|

## Agent tool contract
Read-only: search\_authorized\_messages, get\_message\_evidence, list\_reports, get\_policy, get\_case\_history. Mutations are two-step: propose\_action (draft) and approve\_execute\_action (human+server control). No arbitrary SQL/network/shell tools, no model-held AWS credentials. Agent must emit decision, citations, confidence\_limits, suggested\_action, needs\_review.
# 11\. E14 + E18 — Community recommendations / data pipeline
## Events and candidate ranking
Events: community\_impression, community\_click, community\_joined, community\_left, community\_muted, community\_reported, topic\_selected; include event\_id, user pseudonymous id, community id, timestamp, consent/experiment/version, session\_id, source surface. Respect content minimization and avoid collecting raw message text for rec by default.

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-090|Collect opted-in events with event\_id and version|replay duplicates removed in lake/feature aggregation|
|FR-091|Build candidate set from topics, similarity and popularity|candidate pool contains no hidden/inaccessible communities|
|FR-092|Apply ranker and diversity/safety reranking|block/mute/ban excluded; per cohort freshness tracked|
|FR-093|Cold-start defaults using onboarding interests/trending|new user sees results without interaction history|
|FR-094|Precompute or online rank with timeout/fallback|serving timeout returns safe trending feed|
|FR-095|Log recommendation impressions and experiment bucket|offline conversion correctly attributed|
|FR-096|Train/evaluate offline time split and register model|deterministic versioned training manifest|
|FR-097|Experiment canary/shadow models & rollback|no untracked model swap|
|FR-098|Opt-out/delete-user purge behavior events/features|inference no longer personalizes after opt-out bound|
|FR-099|Detect stale feature/model distributions and bias|SLO + alert and fallback|

## Ranking baseline
For release R3 start with weighted interest\_match + topic\_similarity + recent\_join\_quality + popularity\_decay - safety\_penalty; tune with offline dataset; do not claim deep learning is better without experiment. Train LightGBM/XGBoost later based on labels and exposure bias handling. Track negative feedback for quality but never reveal another user's private interactions.
# 12\. E11 — Subscription, Membership, Billing & quotas
## Proposed packages (illustrative, not final prices)

|**Feature**|**Free**|**Plus (user)**|**Community Pro (owner/community)**|
| :- | :- | :- | :- |
|Create communities|small quota|higher quota|owner/community policy|
|Upload attachments|lower per-file limit|higher limit|shared storage allocation|
|AI RAG|limited credits/month|higher credits|community pool/policy|
|AI moderation|baseline rules|optional assist|configurable policies & agent quota|
|Screen live|limited quality/duration|higher quality|session pool & moderation tools|
|Search & history|baseline|advanced search|community analytics|
|Automation|few rules|more workflows|higher shared quota|

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-100|Define versioned plan catalogue/entitlements|old invoices replay with old plan version|
|FR-101|Simulate trial/upgrade/downgrade/cancel/grace/expiry|transitions validated and audited|
|FR-102|Calculate effective user/community/role/feature entitlement|permission does not override expired plan|
|FR-103|Atomic reserve/commit/release metered quota|100 concurrent attempts cannot exceed quota|
|FR-104|Monthly usage ledger and visibility dashboard|reconciliation totals equal accepted units|
|FR-105|Admin grants and overrides with expiry/audit|never silently permanent override|
|FR-106|Simulate duplicate/out-of-order payment webhooks|idempotent plan state final result|
|FR-107|Cancel/expire plan while livestream runs|active session policy documented; new session blocked|
|FR-108|Rate-limit AI requests and prevent unexpected token spend|per-tenant budget enforced with safe fallback|
|FR-109|Generate fake invoice/receipts for testing only|no real card data stored/collected|
|FR-110|User can inspect benefit use and expiry|clear UX for exhausted quota|

## Subscription state machine
TRIAL → ACTIVE → (PAST\_DUE → GRACE → EXPIRED), ACTIVE → CANCEL\_AT\_PERIOD\_END → EXPIRED, ACTIVE → CANCELED for immediate policy action. Upgrade active version atomic with usage effective date; downgrade can queue until renewal. Include subscription event version and monotonic transitions, don't trust webhook arrival order.
# 13\. E16 — Live, camera và screen sharing qua self-host OME
## Baseline contract
One publisher (member with permission) starts a live camera or shared screen inside channel; multiple authorized viewers join/watch; ordinary text chat remains separate and available during media failure. OME self-host ingest WebRTC/RTMP/SRT and playback LL-HLS/WebRTC. No AWS IVS; media outbound transfer/EC2 CPU still billed if deployed AWS.

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-111|Authorized user requests stream grant per channel/plan|invalid/expired plan cannot publish|
|FR-112|Create stream session with idempotency and publisher cap|no double active stream on fixed channel quota|
|FR-113|OME admission webhook checks signed token and membership|guessed stream URL cannot publish or watch|
|FR-114|Viewer joins playback with short-lived scoped grant|removed member blocked on renewal/session guard|
|FR-115|Start/stop/heartbeat and worker cleanup of orphan sessions|process crash releases quota eventually|
|FR-116|Screen share/camera switch, viewer count approximate|video remains optional; text continues if media dies|
|FR-117|Display reconnect/recoverable media failure|publisher republish allowed within grace bound|
|FR-118|Media bitrate/duration/concurrency quota by plan|quota enforced server-side, not React-only|
|FR-119|QoE telemetry: startup latency, rebuffering, bitrate, errors|OME and client metrics correlate per session|
|FR-120|Separate ADR/feature flag for real multiparty video conferencing|V1 doesn't claim full Discord voice-room parity|
|FR-121|Recording is disabled by default; explicit consent & retention|no silent recording of private conversations|

## Media states
CREATED → AUTHORIZED → PUBLISHING → LIVE → ENDED or INTERRUPTED → RECONNECTING → LIVE / FAILED. TTL/heartbeat reconciliation, no infinite session. If channel disabled/ban/quota exhausted, revoke grants and terminate by policy. OME server restart can interrupt streams, never silently claim 99,99% media availability without HA validation.
# 14\. E17/E20 — Automations, admin, compliance operations

|**ID**|**Functional Requirement**|**Acceptance criteria**|
| :- | :- | :- |
|FR-122|Configurable rules: join→assign role, keyword/report→review|dry-run preview and explicit owner approval|
|FR-123|Workflow execution state, retry/DLQ and max-step limit|no endless bot event recursion|
|FR-124|Webhook integrations with signed delivery and allowlists|no SSRF against metadata/internal addresses|
|FR-125|Admin console metrics, service health and incidents|role-restricted, actions audited|
|FR-126|Community content export and account deletion requests|progress/job state and retention exceptions|
|FR-127|Manage AI consent and per-channel availability|revocation propagates to search/ML queues|
|FR-128|Support moderator assignment/escalation for report cases|concurrency control prevents double handling|
|FR-129|Suspend abusive integrations/agents|security kill switch effective|
|FR-130|Feature flags and per-community progressive rollout|rollback under 1 minute for control-plane flags|

# 15\. User journeys & end-to-end orchestration
## J01 — New member joins private community
Invite opened → login → invite validity checked → transaction decrements invitation usage and creates membership → MemberJoined outbox → default role provisioning → realtime channel list sync. Race last allowed invite slot must not allow extra members. Retry idempotent; ban overrides invite validity.
## J02 — First chat message on unreliable network
Browser sends client\_message\_id → API auth/ACL/rules → DB transaction persist+outbox → HTTP ACK → publish WS best effort. If client times out after DB commit, retry same ID returns old resource; no second row. On reconnect client compares cursor and backfills.
## J03 — Private channel access revoked while user searches
User RAG search starts → moderation/admin revokes channel membership → message retrieval hydration runs new ACL policy and removes candidate. If no evidence remains, answer abstains; no cached private answer served by generic key.
## J04 — AI flags spam after message was delivered
Rule check passes, message committed → async classifier flags high-risk → moderation case and action policy → message hidden/tombstoned → gateways propagate hide event → search index deletes/revisions → appeal can restore using controlled action. Record exposure delay; never pretend instant moderation.
## J05 — AI model outage during burst
Queue lag grows → admission stops new expensive AI jobs by quota/budget, deterministic anti-spam continues; search can return lexical results; chat unaffected; moderator sees manual triage queue. Redrive under bounded concurrency when model recovers.
## J06 — User upgrades subscription
Payment simulator produces event → validated transition + usage ledger → entitlement version increments → apps receive event → subsequent premium operation checks new entitlement at source/version. Duplicate/out-of-order event ignored; cache invalidated but stale event alone not relied upon.
## J07 — User starts screen sharing in live channel
Check channel MEDIA\_PUBLISH role + subscription quota → atomic reservation → MediaSession and scoped signed OME token → publisher starts → OME webhook authorizes → viewers with MEDIA\_VIEW receive token → measured QoE. Publisher crash triggers stale-session cleanup; text channel never blocked.
## J08 — ML recommendations update daily
Collector accepts opted-in behavior events → dedup+Parquet → offline feature extraction/training → eval against baseline → shadow test → canary model release → user discovery endpoint serves eligible reranked communities → rollback on quality/safety regressions.
## J09 — User deletion request
Mark account deletion pending → deny new writes → determine content policy/tombstone/anonymize → emit purge events to OpenSearch/pgvector/caches/ML features/attachments → reconciliation job → show completion/backup retention limitations. No derived index can be forgotten.
# 16\. Business state machines / aggregate invariants

|**Aggregate**|**States / lifecycle**|**Invariant**|
| :- | :- | :- |
|Membership|INVITED → ACTIVE → LEFT/KICKED/BANNED|one active membership per user/community|
|Message|COMMITTED → EDITED → TOMBSTONED|cannot edit deleted; version monotonic|
|Invite|ACTIVE → REVOKED/EXPIRED/EXHAUSTED|uses ≤ max\_uses even concurrent|
|ModerationCase|OPEN → TRIAGED → REVIEWED → ACTIONED/APPEALED/CLOSED|actionable decision requires scoped evidence/audit|
|EnforcementAction|PROPOSED → APPROVED → APPLIED → REVOKED/EXPIRED|no unauthorized direct transition|
|Subscription|TRIAL/ACTIVE/GRACE/PAST\_DUE/EXPIRED/CANCELED|entitlement effective version monotonic|
|QuotaReservation|RESERVED → COMMITTED/RELEASED/EXPIRED|no double commit/release and bound not exceeded|
|MediaSession|CREATED → PUBLISHING → LIVE → INTERRUPTED → ENDED|limited active sessions per plan/channel|
|Notification|PENDING → DELIVERING → DELIVERED/DEAD|retries do not repeat visible action|
|MLModelRelease|CANDIDATE → EVALUATED → SHADOW → CANARY → ACTIVE/ROLLBACK|eval gates before promotion|
|DataDeletionJob|REQUESTED → IN\_PROGRESS → VERIFIED/NEEDS\_REVIEW|evidence of propagation deadline|

# 17\. Non-functional requirements (measurable SLI/SLOs)

|**ID**|**NFR**|**Target, constraints & evidence**|
| :- | :- | :- |
|NFR-01|API availability|target ≥99,99% rolling 30d Core Messaging valid requests; synthetic verified; single-region regional outage risk disclosed|
|NFR-02|HTTP throughput|target 50K aggregated RPS in defined 70/20/6/4 read/send mix, 10–15min profile with p99/errors; measured, not promised|
|NFR-03|Read history p99|≤300ms server-side in qualified benchmark, with documented payload/cache warm state|
|NFR-04|Send ACK p99|≤500ms to DB committed ACK for nonmedia valid messages|
|NFR-05|Community API p99|read ≤350ms/write ≤600ms with size restrictions|
|NFR-06|Message durability|zero acknowledged-but-lost events in injected-failure suite, tied to storage guarantees and tests|
|NFR-07|WS online delivery|≥99% delivered <1s for eligible online connections within test cohort; offline catchup separately|
|NFR-08|WS connection target|demonstrate capacity profile up to 100K sockets on adequately provisioned lab; separate from HTTP RPS|
|NFR-09|Search p99|≤900ms authorized search; p95 index freshness ≤15s, subject to dataset|
|NFR-10|RAG response|p95 first token ≤3s, p99 complete ≤15s on supported provider/model concurrency|
|NFR-11|AI moderation|deterministic pre-send rules p99 ≤60ms; async case triage p95 ≤10s under normal queue|
|NFR-12|AI recommendation|p99 ≤250ms online discovery warm path; fallback if model unavailable|
|NFR-13|Privacy isolation|zero known cross-tenant/private-channel leaks in auth+RAG regression suites|
|NFR-14|Media QoE|separately measure startup/freeze/rebuffer, no 99,99% claim inherited from HTTP APIs|
|NFR-15|Reliability|Multi-AZ compute/DB when claiming production target; DDL migration recovery, retry, DLQ, PITR|
|NFR-16|Secure delivery|TLS/OIDC, scoped permissions, secrets outside git, SAST/dep scan, WAF staged|
|NFR-17|RTO/RPO|DB failover target minutes tested; backup restore RTO hours pending DR exercise; published by tier|
|NFR-18|Cost ceiling|no load-run without max duration/users/budget and teardown; model token budget per task|
|NFR-19|Observability|OpenTelemetry correlated tracing, RED/USE, queue-age, model QoE, log PII redaction|
|NFR-20|Recoverability|verified restore/test, automated reconciliation outbox/search, DLQ redrive runbooks|
|NFR-21|Data retention|documented per class, account deletion propagation and backup expiry policy|
|NFR-22|Accessibility|keyboard navigation, semantic elements, error feedback, readable responsive layout|
|NFR-23|Compatibility|modern desktop/mobile browsers; feature detection for media/getDisplayMedia|
|NFR-24|Evolvability|schema/event versioning, consumer contract tests, expand-contract DB migration|
|NFR-25|AI transparency|evidence citations, AI-generated labels, appeal/human decisions and usage visibility|
|NFR-26|Noisy-neighbor|tenant quotas, fair worker scheduling; stress noisy tenant while others within agreed p99|
|NFR-27|Operational security|audit of premium/media/mod actions, IAM least privilege, artifact provenance|
|NFR-28|Replication semantics|reconnect backfill correct; at-least-once async events + business idempotency|
|NFR-29|Dataset scale|profile indexes/partitions/retention with 10M/100M message data sets before selecting DB migrations|
|NFR-30|Cost report|benchmark artifact reports resource-hours, egress, queue ops, ML calls/tokens/price assumptions|

# 18\. Failure-mode scenario catalogue (FAULT-001..FAULT-045)

|**Scenario**|**Expected app behavior**|**Verification technique**|
| :- | :- | :- |
|F-001 Double send 100×|one persisted row, repeat ACK stable|concurrent HTTP|
|F-002 Commit then response drop|retry returns same message|network fault|
|F-003 DB fails before commit|no ACK success, no ghost event|kill DB|
|F-004 Outbox worker crash|relay recovers event eventually|kill mid-publish|
|F-005 Duplicate SQS delivery|one side effect via inbox|replay injected|
|F-006 Poison event|dead-letter without blocking healthy jobs|invalid payload|
|F-007 EventBridge delayed|search/notifications stale, chat OK|network deny|
|F-008 Hot channel|bounded queues, intentional load shedding|concentrated traffic|
|F-009 10K disconnected WS|jitter reconnect; backfill stable|gateway restart|
|F-010 Slow WS client|socket buffer bounded; resync on reconnect|slow network|
|F-011 Redis down|presence degrades, DB protected|Redis kill|
|F-012 TTL cache stampede|singleflight/jitter dampens DB surge|mass expiry|
|F-013 Ban with stale ACL cache|sends/reads blocked inside enforcement bound|permission race|
|F-014 Role escalation attack|permission elevation denied|malicious request|
|F-015 Invite last use race|invite max use never exceeded|N concurrent joins|
|F-016 Concurrent channel reorder|consistent version/order|parallel PUT|
|F-017 Concurrent message edits|one wins, one 409|optimistic test|
|F-018 Tombstone vs stale event|deleted content not resurrected|reorder events|
|F-019 Message sequence gap|client catchup resolves|reorder frames|
|F-020 Partial attachment upload|no public incomplete file|abort multipart|
|F-021 Malicious file type|scan quarantine blocks download|threat fixture|
|F-022 User delete during indexing|all projections purge eventually|queue delay|
|F-023 Semantic search ACL leak|zero forbidden evidence|adversarial retrieval|
|F-024 RAG prompt injection|tools remain authorized only|poisoned source|
|F-025 RAG no evidence|abstain, no fabricated citation|no-answer set|
|F-026 LLM 429|fallback, no chat outage|fake provider|
|F-027 ML high false positives|canary abort/rollback, appeal|poisoned eval set|
|F-028 Moderation worker overload|backlog bounded/visible, rule protection|burst messages|
|F-029 Case double-action race|optimistic lock/one enforcement|moderator concurrency|
|F-030 Agent tool timeout|step budget/cancel; no mutation|slow tool|
|F-031 Agent unauthorized mutation|approval rejects|tool injection|
|F-032 Rec feature data stale|fallback/rerank safe|skip pipeline|
|F-033 Rec private candidate|eliminated at eligibility filter|adversarial list|
|F-034 Duplicate analytics events|feature count dedup stable|event replay|
|F-035 Bad model release|shadow/canary rollback|quality regression|
|F-036 Subscription webhook duplicate|stable single state transition|replay event|
|F-037 Concurrent quota spend|never exceed balance|100 clients|
|F-038 Expire plan during live|bounded grace, no new grant|virtual time|
|F-039 OME unauthorized publish|admission deny|invalid grant|
|F-040 OME instance crash|text unaffected, live recoverable|EC2/Docker stop|
|F-041 Media bitrate spike|admission/quality cap, QoE alert|synthetic load|
|F-042 RDS writer failover|transient errors/retry, SLO measured|controlled failover|
|F-043 Deployment regression|canary alarm rollback|bad release|
|F-044 Noisy tenant 80% traffic|other tenants p99 guardrails preserved|multi-tenant load|
|F-045 OBSERVA unavailable|core business still works; telemetry buffers bounded|collector failure|

# 19\. API inventory and event contracts (contract-first)
## Public REST endpoints (illustrative names, versioned v1)

|**Method**|**Path**|**Behavior & invariant**|
| :- | :- | :- |
|POST|/v1/communities|create community; authorized; idempotency|
|GET|/v1/communities/{id}|public/private fields filtered|
|POST|/v1/communities/{id}/invites|invite version+max uses|
|POST|/v1/invites/{code}/accept|atomic usage reservation|
|POST|/v1/communities/{id}/channels|role permission required|
|POST|/v1/channels/{id}/messages|client\_msg\_id; commit+outbox|
|GET|/v1/channels/{id}/messages?before\_seq=X&limit=50|cursor ordered access|
|GET|/v1/channels/{id}/messages?after\_seq=X|reconnect backfill|
|PATCH|/v1/messages/{id}|If-Match version|
|DELETE|/v1/messages/{id}|tombstone + index purge event|
|POST|/v1/messages/{id}/reports|safety case initiation|
|GET|/v1/search?q=&scope=|ACL-filtered lexical/hybrid|
|POST|/v1/ai/ask|budgeted, cited, permission-aware RAG|
|GET|/v1/discovery/communities|safe ranked recommendations|
|GET|/v1/subscriptions/me/entitlements|effective rights/quotas|
|POST|/v1/usage/reservations|atomic usage reservation|
|POST|/v1/media/sessions|signed publisher grant + quota|
|POST|/v1/media/sessions/{id}/join|viewer permission grant|
|POST|/v1/uploads/authorize|scoped presigned URL|
|GET|/v1/moderation/cases|moderator scope filter|

## Example event envelope
{

` `"event\_id":"uuid", "event\_type":"message.committed", "schema\_version":1,

` `"occurred\_at":"2026-10-13T00:00:00Z", "tenant\_id":"uuid",

` `"aggregate\_id":"message\_uuid", "aggregate\_version":1,

` `"traceparent":"00-...", "correlation\_id":"uuid", "causation\_id":"uuid",

` `"payload":{"channel\_id":"uuid","message\_id":"uuid","seq":123}

}

Events reflect business facts, not UI commands. Event source/owner documented; no direct raw PII in generic bus. Consumer must tolerate duplicates and unknown additive fields. Event contract tests verify backward compatibility.
## Exemplary non-idempotent operation transformed into safe design
POST /messages can be retried after network timeout. Require stable client\_msg\_id; DB unique; same request body hashes match or return 409 conflict if same key different content. Response contains server message ID and sequence; websocket event can arrive before HTTP response so client reconciliation uses client\_msg\_id.
# 20\. Test pyramid and performance qualification
## 20\.1 Automated tests from first commit

|**Layer**|**Tool candidates**|**Mandatory gates**|
| :- | :- | :- |
|Go unit/domain|go test -race, fuzz where useful|invariant, permission, state transitions|
|API/contract|OpenAPI validators, consumer-driven tests|HTTP schema and auth failure|
|Database/integration|Testcontainers Postgres/Redis|migrations, transaction race, unique constraints|
|Async/queues|ElasticMQ/LocalStack subset + AWS contract smoke|retries, visibility, FIFO-specific behavior|
|Frontend|Vitest/Playwright|auth UI, optimistic reconnection|
|Python ML|pytest + evaluation datasets|calibration, offline metrics, data schema|
|RAG/Agent|golden QA and adversarial suites|citation/ACL/no-answer, prompt injection|
|Load|k6/Vegeta + Go socket generator|p99/errors/throughput/cost metadata|
|Resilience|Toxiproxy, process/container kill|failure isolation and restore|
|Security|dependency scan, SAST, DAST smoke|IDOR/XSS/upload/SSRF/privilege escalation|

## 20\.2 50K RPS benchmark contract
**Scenario:** 70% read message pages, 20% metadata/discovery, 6% send message, 4% membership/reaction/other writes. Dataset: ≥10M synthetic messages spread across communities with Zipfian hot spots, ≥100K synthetic members, cache warm and cache cold separate. Load gen in isolated hosts; no AI inference or media sessions in this number. Step levels 1k, 5k, 10k, 25k, 50k; warmup, 10–15 minute hold, cooldown; record RPS actually accepted vs attempted; non-2xx, rate limits, P99 (server and e2e), tail and saturations.

**Pass criteria:** meets target routes' p99 **for explicitly designated test profile**, valid requests success ≥99,99% during exercise (load test != rolling availability SLO), no message lost/duplicated, no uncontrolled memory growth or queue backlog; cost and infra footprint published. If fails, report attained throughput and bottleneck; do not mislabel.
## 20\.3 WebSocket/media/AI independent tests
• WS active connections with many idle sockets, separate burst send, fan-out, reconnect storm and slow subscribers; SLI deliveries vs RTT.

• OME: one publisher, 5/20/50 viewers, record bandwidth/CPU, QoE, playback recovery; no media 50K benchmark obligation. If require multi-publisher conferencing, create independent ADR + SFU test.

• AI: burst async moderation 10× normal event rate, p95 queue age, duplicate event, model 429/timeout, fallback; RAG concurrent tasks with token ceiling and eval quality; recommendation cold start, model switch/feature stale.
# 21\. AWS/CI-CD/Terraform acceptance gates
## Local stage
Docker Compose starts Next.js, Go services, Postgres, Redis/Valkey, SQS-compatible emulator, Python CPU workers, optional OME. .env.example safe, no secrets committed. terraform fmt/validate works offline and plans per module without creating cloud infrastructure. GitHub PR pipeline tests schemas/services/tracing.
## AWS stage (not required to start coding)
• Source: GitHub through CodeConnections → CodePipeline; CodeBuild builds/signs/tests/images; ECR stores images; ECS-native blue/green default; CodeDeploy only if chosen with documented reason.

• Terraform modules provisioning in order: account guardrails/IAM/ECR/S3 → networking/ALB → ECS/SQS/EventBridge → RDS/Redis → OpenSearch/AI/Media when justified.

• Approval & verification: explicit cost estimate, AWS Budgets, manual terraform apply, destruction plan, drift detection, backup restore, CloudWatch alarms, OBSERVA integration.

• Costly always-on systems (RDS Multi-AZ, OpenSearch, GPU, dedicated OME large instances) are NOT enabled in initial sandbox by default.
# 22\. Ready-to-build backlog & exit criteria
## R1 Core community and messaging
Stories: repo CI, OIDC, community CRUD, role grants, permission inheritance, channel creation, SendMessage exact idempotency, history cursor, socket subscribe/fan-out, reconnect backfill, outbox relay, OTel. Exit: J01/J02, F-001–F-004, F-009, F-013 pass; basic 1K RPS target exercised locally with evidence.
## R2 Safety rules, subscriptions, search
Stories: moderation cases/manual actions/appeals, rate limiting, fake plans, quota ledger, attachment scanned flow, FTS search, notifications, delete propagation, SQS job adapters/DLQ. Exit: J04/J06/J09, F-006/F-015/F-022/F-036/F-037 pass.
## R3 Intelligence Platform
Stories: event collector/Parquet, classifier+eval suite, hybrid retrieval, permission-aware RAG with citations, bounded agent tool framework, recommendation candidate generator/online ranker, ML registry/versioning and token budgets. Exit: J03/J05/J08 and every AI security test pass; no material P99 regression of chat.
## R4 Media + staged AWS HA
Stories: OME self-host publish/play and signed admission, media control grants/quota/recovery, Terraform plan/apply staged environment, CodeBuild/CodePipeline deployment, multi-AZ drills, load/chaos, OBSERVA fault lab; multiparty conferencing is separate stretch feature. Exit: F-039–F-045, documented cost and SLO attainment status.
## Definition of Done per FR
Each FR must have owner context, API/event contract, DB model/index, permission check, idempotency/retry policy, integration test, observable signal, privacy classification and rollback path. If FR says “AI quality high,” it is incomplete without dataset/metric/threshold acceptance.
# PHỤ LỤC A. User-facing degradation copy examples
• “Tin nhắn đã được lưu. Một số người có thể nhận chậm; hệ thống sẽ tự đồng bộ lại.” (fan-out delayed)

• “Chúng tôi chưa thể tìm kiếm toàn bộ nội dung lúc này. Bạn vẫn có thể đọc và nhắn tin bình thường.” (search unavailable)

• “AI hiện bận. Bạn có thể thử lại sau hoặc dùng tìm kiếm từ khóa.” (LLM circuit open)

• “Buổi phát đã gián đoạn. Người phát đang kết nối lại; kênh chat vẫn hoạt động.” (OME crash)

• “Bạn đã sử dụng hết lượt AI tháng này.” (quota exhausted)
# PHỤ LỤC B. Decision register cần confirm từ product owner
1\. Private channel historical access after joining: from creation or join time? Affects search/RAG ACL.

2\. Plan effective entitlement: actor-only, owner-only or community pooled quota? Affects billing model.

3\. Moderation AI scope by community: default opt-in vs mandatory safety rules, category threshold policy.

4\. Recording/AI transcription of screen-share/voice: default no; require consent model for future.

5\. First media use case: one-to-many screen live as baseline; multi-camera conference requires separate SFU feasibility.

6\. Community discovery personalized data opt-in requirements and retention window.

7\. 50K RPS workload distribution, payload size, geographies, benchmark cloud cost ceiling.

8\. Formal availability claim: single region and tiered feature SLO vs expensive cross-region DR.
# PHỤ LỤC C. Engineering checklist trước khi code
• [ ] Confirm personas, invariants, 4 highest-value user journeys.

• [ ] Freeze API v1 envelope and error semantics; create contract schemas.

• [ ] Define message/idempotency transaction + outbox in migrations.

• [ ] Implement auth/permission denial tests before frontend fancy features.

• [ ] Add OpenTelemetry and basic metrics at scaffold stage.

• [ ] Store ML datasets with consent, purpose and deletion paths.

• [ ] Keep OME live separate from chat critical path.

• [ ] Generate Terraform plans without deploying until budget and tests pass.
ENGINEERING BLUEPRINT    •    13 OCT 2026    |    1
