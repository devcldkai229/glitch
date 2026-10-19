> **SUPERSEDED SECTIONS — READ FIRST (2026-10-19)**
> This Word baseline remains historical. Where it conflicts with Accepted ADRs in  
> [`docs/architecture/architecture-decisions.md`](../architecture/architecture-decisions.md), **ADRs win**.  
> Notably superseded here: `glitch-core` packaging; **ECS Fargate / CodePipeline as default** (→ Traefik + Kubernetes/Helm + conditional EKS, GL-ADR-004/005);  
> OpenSearch / PG-FTS as default on-prem search (→ ELK Elasticsearch projection, GL-ADR-008);  
> repository paths that differ from GL-ADR-017 (`apps/`, `infra/terraform/`, `platform/kubernetes/`, `services/identity`).  
> Do not implement ECS-first or `glitch-core` from this document without a new ADR.
> Amendment 2026-10-19: AWS Cognito User Pools is the only IdP (GL-ADR-019); no Keycloak. The auth passages below are updated in Markdown; original Word remains historical. Offline test fixtures do not establish real Cognito login readiness.

**GLITCH  /  ARCHITECTURE**

**G L I T C H**

**AI-NATIVE REAL-TIME COMMUNITY PLATFORM**

**SYSTEM DESIGN & ARCHITECTURE BLUEPRINT**

**GO MICROSERVICES  /  NEXT.JS  /  PYTHON AI  /  AWS-TERRAFORM  /  OVENMEDIAENGINE**

**VERSION**    1.0 · 13/10/2026

**STATUS**    Architecture baseline — không phải kết quả benchmark

**SCOPE**    23 chương + ADR · DDD · 50K RPS/SLO · SQS · Cache · RAG/ML · Media · AWS

**DESIGN FOR FAILURE.  OPTIMIZE WITH EVIDENCE.  PROTECT EVERY TENANT.**

50K RPS / 99.99% / P99 là các mục tiêu có điều kiện: chỉ được xác nhận qua workload, chi phí, hạ tầng và phép đo thực nghiệm.


# **MỤC LỤC CẤP CHƯƠNG**
*Đây là danh mục nội dung để định hướng đọc. Dùng Navigation Pane trong Word để chuyển nhanh giữa các heading.*

1\. Product thesis, non-goals và nguyên tắc thiết kế

2\. Capacity model, SLO, availability và error budgets

3\. Domain discovery: Event Storming, Subdomains và Context Map

4\. Service decomposition và quyết định deployment

5\. Critical journey: nhắn tin chính xác và realtime fan-out

6\. Event backbone: transactional outbox, SQS, EventBridge

7\. Data storage, access patterns và database schema strategy

8\. Redis & caching engineering

9\. Search, RAG, Agents và dữ liệu riêng tư

10\. AI Moderation & Anti-Spam architecture

11\. ML Community Recommendation architecture

12\. Media plane: self-host OvenMediaEngine, không AWS IVS

13\. Subscription, entitlements, quota và billing correctness

14\. API, protocol và security contracts

15\. AWS migration map, Terraform và cost governance

16\. CI/CD, repository strategy, deployments và schema safety

17\. 99,99% Availability engineering & DR

18\. Performance engineering: bottlenecks và giải pháp

19\. Security, privacy & AI governance

20\. Observability and OBSERVA integration

21\. Classic microservices casebook: nguyên nhân → phương án → test

22\. ADR log: explicit decisions và counterfactuals

23\. Implementation order, Definition of Done và knowledge map

PHỤ LỤC A. Reference architecture & external documentation

PHỤ LỤC B. Open design questions cần khóa trước Phase 2


## HƯỚNG DẪN ĐỌC
• **Chương 1–6:** product constraints, quality attributes, DDD và service boundaries; đọc trước khi code.

• **Chương 7–15:** transaction/messaging, WebSocket, data, cache, search, AI/ML, media, AWS.

• **Chương 16–23:** availability, performance, bảo mật, CI/CD, Terraform, testing, troubleshooting và triển khai theo phase.

• **File 02:** toàn bộ user stories, FR/NFR, acceptance criteria, failure matrix và release scope. Hai file là một cặp, không dùng một file để thay thế file còn lại.
# 1\. Product thesis, non-goals và nguyên tắc thiết kế
## 1\.1 GLITCH là sản phẩm gì?
GLITCH cho phép người dùng tạo cộng đồng (community/server), phân cấp kênh, phân quyền, chat realtime, threads, reactions, notifications, search, subscription tiers, AI moderation, semantic RAG và ML community discovery. Một channel có thể phát live camera hoặc screen broadcast tự host bằng OvenMediaEngine. AI là năng lực tùy chọn, không phải dependency đồng bộ của mọi tin nhắn.
## 1\.2 Những điều KHÔNG cam kết ở V1
• Không sao chép toàn bộ Discord, không E2EE đồng thời với server-side RAG/moderation, không giám sát camera bằng AI mặc định.

• Không có thanh toán thật hoặc lưu số thẻ; local dùng invoice/payment simulator, sau này mới chọn provider và làm compliance.

• Không chạy production AWS ngay; thiết kế IaC từ đầu, triển khai từng module sau khi kiểm thử local.

• Không dùng 50K RPS như chỉ số duy nhất; media, WebSocket và model inference có capacity metrics riêng.

• Không tự viết SFU/codec; OvenMediaEngine là media engine cho live broadcast. Nhiều camera tương tác hai chiều là bài toán multiparty riêng, phải đánh giá bổ sung self-host SFU sau nếu cần.
## 1\.3 Triết lý bắt buộc (Engineering Constitution)
1\. **Business invariant trước microservice:** xác định tính đúng đắn, aggregate boundary và chủ sở hữu dữ liệu, rồi mới chọn tiến trình deploy.

2\. **Own your write model:** chỉ một bounded context là chủ sở hữu mỗi business fact. Context khác sử dụng API, event hoặc read projection; không JOIN trực tiếp qua DB của context khác.

3\. **Correctness first, optimize with proof:** transactional guardrails không được giao cho Redis, browser hoặc SQS. Giữ baseline đơn giản, dùng profile/load results mới tăng phức tạp.

4\. **Cost is a first-class NFR:** mỗi tính năng đo cost/request, cost/MAU, cost/GB transfer, cost/1K AI tasks; môi trường test có kill switch.

5\. **Design for failure, not perfection:** mọi remote call có timeout, budget retry, circuit breaker hoặc bulkhead nếu phù hợp; mỗi queue có DLQ và replay runbook.

6\. **Prefer boring technology:** PostgreSQL và Go trước; thêm Redis/OpenSearch/SQS chỉ khi access pattern và SLA biện minh được.

7\. **Eventual consistency must be visible:** trả về trạng thái pending/indexing, last\_updated và retry/reconcile; không nói các projection luôn tức thì.

8\. **No secret E2EE promise:** nếu server đọc nội dung cho search, safety và AI, phải công bố minh bạch; hạn chế retention, mã hóa khi truyền/lưu, ACL nghiêm ngặt.

9\. **AI never overrides authorization:** LLM là untrusted compute. Mọi tool call và nguồn truy xuất phải qua policy engine và audit.

10\. **Observability is product correctness:** thu SLI kỹ thuật và nghiệp vụ, synthetic canary, trace IDs, ground-truth fault injection cho OBSERVA.

11\. **Sustainable architecture:** nội bộ DDD/hexagonal rõ nhưng không nhân số deployables vô lý; thành phần split khi có ownership, scale hoặc fault isolation thực sự.

12\. **Honest claims:** chỉ công bố 99,99%, 50K và p99 cùng workload, region, thời gian, dataset, phương pháp đo và kết quả thực nghiệm.
# 2\. Capacity model, SLO, availability và error budgets
## 2\.1 Định nghĩa 50K RPS cho GLITCH
Đây là **target của tổng HTTP traffic trên read-heavy workload**: 35.000 req/s đọc lịch sử/channel/community; 10.000 req/s đọc metadata/discovery; 3.000 req/s gửi tin; 2.000 req/s sửa, reaction, membership, entitlement. Cấu phần chỉ là workload giả định để bắt đầu test, phải điều chỉnh theo kịch bản và dữ liệu thực. Không ngầm tuyên bố 50.000 write transactions/s hoặc 50.000 LLM calls/s. Thời gian thử: từng bước 1K → 5K → 10K → 25K → 50K, 10–15 phút ở mỗi mức đủ ổn định sau warm-up; kiểm tra trước capacity của load generators.

|**Workload**|**Phép đo đúng**|**Target khởi điểm**|**Điều KHÔNG suy ra**|
| :- | :- | :- | :- |
|HTTP aggregate read-heavy|accepted RPS, p99 latency, errors|50K RPS peak exercise|50K DB queries/s|
|Message durable writes|committed messages/s, p99 ACK|lập baseline 1K–3K/s|fan-out không miễn phí|
|WebSocket|active conns, reconnect/s, egress|tăng đến 100K connections ở môi trường đủ lực|không phải 100K msg/s|
|Fan-out|deliveries/s, late deliveries, dropped|target theo histogram người nhận/channel|không bằng messages/s|
|Search & RAG|query/s, recall@k, ACL leakage|đo tách search QPS và LLM concurrency|không phải 50K LLM QPS|
|Media|concurrent viewers, Mbps, rebuffer|canary, 2–50 viewers giai đoạn đầu|không chứng minh 50K video viewers|

## 2\.2 SLO theo user journey, không một con số chung

|**SLI / phạm vi**|**Target kiến trúc**|**Đo tại đâu**|
| :- | :- | :- |
|Core Messaging API availability|99,99% / cửa sổ rolling 30 ngày, cho request hợp lệ|edge success và synthetic send+read|
|Read history p99|≤ 300 ms server-side tại cùng region, dưới workload đã công bố|edge spans + histogram|
|Send message ACK p99|≤ 500 ms đến DB commit, không chờ fan-out|API histogram|
|REST community/entitlement p99|≤ 350 ms read, ≤ 600 ms write|route-class histogram|
|Live WebSocket delivery|99% message dưới 1 s khi recipient online, theo cohort|delivery watermark/ACK|
|Durable messages|0 acknowledged-but-lost qua fault test|reconciliation + WAL/backup audits|
|Search|p99 ≤ 900 ms cho truy vấn có ACL; freshness p95 ≤ 15 s|synthetic + index lag|
|RAG|p95 time-to-first-token ≤ 3 s và full-answer p99 ≤ 15 s, giai đoạn có năng lực model phù hợp|AI telemetry|
|Moderation|pre-send rules p99 ≤ 60 ms; async triage p95 ≤ 10 s|queues + inference stats|
|AI recommendation|online ranking p99 ≤ 250 ms khi cache/warm; fallback bắt buộc|recommendation gateway|
|Media|separate QoE SLO: startup, stall, packet loss; không bao gồm 99,99% core API|Oven metrics + client telemetry|

**Toán học:** 99,99% tương đương ~4,32 phút downtime trong 30 ngày (30×24×60×0,0001), không phải 99,99% của từng thành phần cộng lại. Dependency chain serial tạo availability thấp hơn; thêm fallback, availability được nâng bằng bỏ dependency khỏi critical path. Availability SLO đo từ user perspective, planned maintenance không tự động được miễn trừ. 99,99% single-region không bảo đảm chống regional outage; công bố giới hạn failure domain.
## 2\.3 Error budgets và burn-rate
Error budget 30 ngày = 4,32 phút ở mức 99,99% nếu đánh giá availability theo thời gian; request-based SLI có budget số bad requests. Sử dụng multi-window burn-rate alert thay vì chỉ ping status; trigger freeze deploy khi tiêu hao budget quá nhanh. SLO cho paid API có thể khác Free/Media; không dùng trung bình ẩn lỗi của small tenants.
## 2\.4 Little's Law, queueing và bottleneck math
L ≈ λW: 50.000 req/s × 0,2 s ≈ 10.000 in-flight requests ở mức trung bình 200 ms. Tail p99 thường tăng mạnh khi utilization sát 100%; giữ headroom, connection pool budgets và backpressure. Mỗi API có tải DB riêng: một endpoint tạo 5 SQL queries ở 50K RPS sẽ đòi 250K SQL/s nếu không cache/batch — điều không thể giả định với RDS nhỏ. Chỉ định top SQL và target cache hit theo measurement.
# 3\. Domain discovery: Event Storming, Subdomains và Context Map
## 3\.1 Bounded contexts đề xuất
![Context map: upstream authority và event-driven downstream; dashed = asynchronous contracts.](Aspose.Words.12acc030-e686-46d9-9355-b08c9927d533.001.png)

*Context map: upstream authority và event-driven downstream; dashed = asynchronous contracts.*

|**Context**|**Vai trò**|**Aggregate / invariant sở hữu**|**Loại**|
| :- | :- | :- | :- |
|Identity & User Profile|account public profile, preferences|user profile, ban account status sync|Supporting; authentication delegation|
|Community & Access|server, channels, roles, membership, bans|Membership, Channel, RoleGrant; deny-before-mutation|**Core**|
|Messaging|durable message, thread, edits, reactions|Message, ChannelSequence, Thread; idempotent send|**Core**|
|Subscription & Entitlement|plans, subscriptions, quota, metering|Subscription, Entitlement, UsageReservation|Supporting, monetization|
|Trust & Safety|reports, moderation cases, policies, appeals|ModerationCase, EnforcementAction|Differentiating|
|Search & Knowledge|lexical/vector projections, retrieval, RAG evidence|SearchDocument/read projection, AnswerAudit|Differentiating|
|Discovery & Recommendation|community features, candidates, ranks|RecommendationModel, ExposureEvent|Differentiating|
|Media Control|room sessions, stream access, quota|MediaSession, StreamGrant|Supporting|
|Automation & Notification|notifications, workflow triggers, deliveries|Notification, WorkflowExecution|Supporting|
|Analytics/Data Products|event collection, feature sets, ML evaluation|DatasetVersion, ModelRelease (offline)|Supporting|

**Realtime Gateway** không nhất thiết là bounded context nghiệp vụ: đây là **technical deployment boundary** cho hàng loạt sockets, socket state, fan-out và backpressure. Tương tự Search Indexer và Outbox Relay là adapters/workers, không phải nơi sở hữu nghiệp vụ.
## 3\.2 Context map / contract rule
• Community & Access là **upstream authorization authority**; Messaging, Media, Search cần kiểm tra quyền tại command/retrieval. Tránh shared auth DB.

• Messaging phát các domain events (MessageCommitted, MessageEdited, MessageTombstoned) để Search/Safety/Notification/Recommendation consume qua async translation layer.

• Subscription & Entitlement trả policy snapshot + version; các feature-critical writes phải kiểm tra entitlement và quota source, không chỉ dựa vào cache.

• Identity sử dụng OIDC provider; business identity lưu subject, profile metadata, không lưu password thuộc Cognito.

• Search/AI dùng read projection có tenant\_id, channel ACL metadata, content revision; không biến index thành authoritative store.
## 3\.3 DDD patterns khi code
**Aggregate:** đơn vị giữ invariant bằng một transaction: Membership, RoleGrant, Message, Subscription, MediaSession. **Entity:** có identity + lifecycle. **Value Object:** ChannelId, PermissionBitset, Money, QuotaKey, MessageBody, UserId. **Domain Service:** phép tính policy vượt một entity. **Application Service:** orchestration/transaction/outbox. **Repository port:** truy xuất write model theo aggregate, không generic CRUD repository cho tất cả. **Anti-Corruption Layer:** mapping Cognito/SQS/OME/OpenSearch vào ngôn ngữ domain. **Domain Events:** facts đã xảy ra, immutable, past tense, schema versioned.

**Rule không chia service bằng bảng:** cùng business invariants có thể sở hữu nhiều bảng nhưng vẫn một context; ngược lại một DB cùng cluster không có nghĩa các contexts chia schema ownership.
# 4\. Service decomposition và quyết định deployment
## 4\.1 Baseline v1 local: năm deployables, nhiều bounded contexts

|**Deployable**|**Nội dung**|**Vì sao ngay từ đầu?**|
| :- | :- | :- |
|glitch-core (Go)|Identity profile, Community/Access, Subscription + shared APIs (code modules tách rời)|ưu tiên transaction nội bộ và tốc độ phát triển|
|glitch-messaging (Go)|messages/history/thread/reaction, authoritative sequencing, outbox|workload writes khác metadata; scale và isolation|
|glitch-realtime (Go)|WS sessions, fan-out, presence, delivery telemetry|số socket và egress scale riêng|
|glitch-worker (Go)|outbox relay, SQS adapter, notifications, search projection control|heavy async không nằm trên request path|
|glitch-intelligence (Python)|classification, embedding, RAG, ML ranking, eval jobs (separate execution pools)|thư viện Python/model runtime và failure isolation|

Media control có thể nằm module trong core; OvenMediaEngine là workload kỹ thuật độc lập. Khi moderation, recommendation hoặc subscriptions có throughput/ownership đủ lớn mới split thành services; đối với Python nên tách workers riêng pool dù cùng repo/image. Không để một process Python duy nhất đồng thời giữ training, LLM và latency-critical inference.
## 4\.2 Target architecture AWS theo maturity
![Target logical architecture: transactional state, realtime, async intelligence và OME media tách biệt.](Aspose.Words.12acc030-e686-46d9-9355-b08c9927d533.002.png)

*Target logical architecture: transactional state, realtime, async intelligence và OME media tách biệt.*

• CloudFront + WAF → Next.js SSR deployment có cache đúng scope, ALB → Go REST (ECS Fargate) và WebSocket gateway (ALB + ECS, sticky **không bắt buộc nếu có reconnect và stateless room lookup**).

• PostgreSQL RDS Multi-AZ (hoặc Aurora PostgreSQL khi workload/benchmark biện minh), RDS Proxy/PgBouncer theo connection budget; ElastiCache Redis Multi-AZ chỉ khi thật sự cần HA cache/presence.

• EventBridge cho domain event routing nhiều consumer; SQS Standard cho independent work queues, FIFO khi phải bảo toàn ordering mỗi key. S3 cho attachments và raw analytics; OpenSearch Service khi lexical/vector scale cần.

• OME trên EC2/ECS EC2 vì media networking/ports; độc lập ECS Fargate REST. IaC Terraform quản lý network, IAM, tasks, queues, alarms, secret references.

• Python AI: local containers/CPU models trước; sau có thể ECS workers, Batch, SageMaker hoặc Bedrock tùy p99, GPU economics, model licensing. Không pre-commit SageMaker khi chưa có data/model readiness.
## 4\.3 Domain ownership và database-per-service một cách thực dụng
Local một Postgres instance, **schema-per-context + dedicated credentials**; migration ownership; SQL không truy cập schema khác. AWS ban đầu có thể vẫn một RDS instance chứa nhiều DB/schema; chấp nhận shared infrastructure failure domain và connection contention. Khi target 99,99% được triển khai thật, đánh giá tách data planes theo criticality, DB class, traffic; không tuyên bố schema-per-context = physical isolation.
# 5\. Critical journey: nhắn tin chính xác và realtime fan-out
## 5\.1 SendMessage — command path
1\. Client tạo client\_message\_id UUID/ULID, gửi kèm OIDC token, channel\_id, content, optional reply\_to. Không tin sender\_id từ body.

2\. Edge xác thực JWT (issuer, audience, signature, exp), ratelimit client/actor; Messaging gọi/check cached policy phiên bản còn hạn hiệu lực; nhạy cảm phải fail-closed.

3\. Application transaction: lock/advance channel\_sequence; insert message với (channel\_id, sequence) unique; unique (channel\_id, author\_id, client\_message\_id); insert outbox event cùng transaction; commit.

4\. Trả 201 cùng message\_id, channel\_sequence, persisted\_at; duplicate client ID trả resource ban đầu, không tạo message mới.

5\. Relay chuyển event đến fan-out adapter và durable async consumers; WS gateway push ordered cursor cho sockets. Offline clients fetch GET /channels/{id}/messages?after\_seq=....

**Bất biến:** persisted ACK nghĩa DB committed; không đồng nghĩa mọi recipient đã đọc. MessageCommitted ít nhất có thể được phát lại; consumers idempotent. Message strict sequence theo channel có thể làm một channel cực lớn thành serialized hotspot — đây là trade-off chủ ý của strict ordering. Không dùng created\_at hoặc random UUID làm order guarantee.
## 5\.2 Tính đúng đắn ở hot channel
Simple mode: UPDATE channel\_sequences SET next\_seq=next\_seq+1 ... RETURNING next\_seq trong một transaction. Khi channel hot vượt write budget: đo lock waits; cân nhắc **channel-owned sequencer workers** (consistent hashing + failover/fencing) hoặc ghi distributed ordered log per-channel shard; độ phức tạp tăng đáng kể, cần ADR mới và proofs. Không 'cứ tăng Kafka partitions' để bảo toàn strict per-channel order: một channel phải đi qua cùng partition/key nếu cần ordering.
## 5\.3 Client reconnect không mất/không trùng tin
Client giữ last\_contiguous\_seq, khi reconnect thực hiện backfill HTTP sau cursor và đăng ký WS từ watermark an toàn; hỗ trợ gap detection, pagination, tombstones. Server push có thể trùng hoặc sai arrival order, client dedup bằng (channel\_id, sequence) và buffer/gap fetch; nếu membership revoked giữa chừng thì deny backfill. Presence là ephemeral; không gộp vào message truth.
## 5\.4 Fan-out strategy & slow consumers
Khi số recipients nhỏ: push tới connection registry theo node. Khi channel nhiều thành viên, tránh n² DB reads: cùng một message event tra recipient active nodes rồi publish once per node, node gửi sockets cục bộ. Hạn chế queue mỗi socket theo số byte, drop nonessential typing/presence trước, đối với message authoritative yêu cầu client catch-up; đóng slow connection có close code rõ. Tách delivered/seen/read receipts, không tạo 1000 row DB đồng bộ trên mỗi push trừ khi sản phẩm thực sự cần.
# 6\. Event backbone: transactional outbox, SQS, EventBridge
## 6\.1 Khi nào dùng loại gì?

|**Cơ chế**|**Dùng để**|**Không dùng cho**|
| :- | :- | :- |
|Postgres ACID + outbox|message/permission/billing fact và publish intent atomic|fan-out hàng triệu socket trực tiếp|
|EventBridge|route event đến nhiều target dựa event type/version|bảo đảm global event ordering|
|SQS Standard + DLQ|indexing, moderation, notification, analytics jobs at-least-once|thứ tự strict theo channel|
|SQS FIFO|workflow cần per-group order, ví dụ subscription state transitions|hot channel global ordering ở throughput vô hạn|
|Redis Pub/Sub|ephemeral delivery acceleration, typing, presence|durable history/replay|
|Kafka/NATS JetStream (optional ADR)|heavy ordered streaming/replay khi SQS/EB không đủ|thêm chỉ vì buzzword|

## 6\.2 Outbox publish algorithm
Trong transaction business insert outbox\_event (event\_id, aggregate\_id, aggregate\_version, event\_type, payload, created\_at, published\_at, attempts) cùng write model. Relay đọc FOR UPDATE SKIP LOCKED batch, publish, cập nhật status. Nếu relay chết sau gửi nhưng trước mark sẽ gửi trùng — đây là bình thường. Consumers lưu processed\_events(consumer\_name,event\_id) unique trong **cùng transaction** với side effects nội bộ. EventBridge/SQS redelivery phải được coi là có thể xảy ra.
## 6\.3 Retry/visibility/DLQ
SQS worker có visibility timeout > p99 execution budget với extension cho job dài; delete chỉ sau commit thành công; bounded retry exponential backoff + jitter, poison messages vào DLQ sau maxReceiveCount. DLQ redrive có permission + audit; không auto replay vô hạn. FIFO dedup window chỉ hữu hạn; **không** xem nó là exactly-once business processing. EventBridge target cũng có retry policy và cần DLQ. Dùng event envelope version, traceparent, tenant context, causation/correlation ids. Không chứa raw private message content trong event public bus; chỉ IDs hoặc payload tối thiểu đã phân quyền.
## 6\.4 Causal consistency và sagas
Cross-context transactional flow (ví dụ downgrade subscription làm thay đổi media quota): trạng thái PENDING\_APPLY → ACTIVE và async enforcement policy với compensating action khi thất bại. Không dùng 2PC. Saga choreography dùng ít bước; orchestration cho chuỗi có rollback/timeout dài, state machine durable. Eventual consistency được thể hiện trong UI và reconciliation jobs.
# 7\. Data storage, access patterns và database schema strategy
## 7\.1 Câu hỏi thiết kế data trước khi chọn DB
Hỏi 7 thứ: write volume; primary reads; key cardinality; ordering; consistency; TTL/retention; recovery/RPO. PostgreSQL cho transactional domains vì ACID, unique constraints, indexes, JSONB khi cần; Redis là accelerator; S3 lưu file/data lake; OpenSearch là projection/search engine; vector retrieval trước dùng pgvector local, sau index service độc lập khi được chứng minh.
## 7\.2 Access Patterns Master (bản khởi đầu)

|**ID**|**Consumer & query**|**Owner/source**|**Physical access path**|**Consistency cần**|
| :- | :- | :- | :- | :- |
|AP-01|GetCommunity(id)|Community|community(pk); cache aside|eventual cho metadata public|
|AP-02|ListMyCommunities(user,cursor)|Access|memberships(user\_id,community\_id) composite index|membership hiện hành|
|AP-03|CanUserSend(user,channel)|Access|membership/overrides/ban + policy version|**strong/fail closed**|
|AP-04|ListChannels(community)|Community|(community\_id,sort\_key,id)|bounded staleness|
|AP-05|FetchMessages(channel,before\_seq,limit)|Messaging|partition/channel + (channel\_id,seq DESC)|durable ordering|
|AP-06|Backfill(channel,after\_seq)|Messaging|(channel\_id,seq ASC) range|durable|
|AP-07|GetReplies(root,cursor)|Messaging|(root\_message\_id,created\_seq)|durable|
|AP-08|SendMessage(client\_id)|Messaging|unique (channel,author,client\_msg\_id)|**strong idempotency**|
|AP-09|ActiveUsers(channel)|Realtime|Redis presence ZSET/TTL approximated|eventual/ephemeral|
|AP-10|PendingNotifications(user)|Notification|(recipient\_id,status,created\_at DESC)|eventual|
|AP-11|Search(query,user,scope)|Search|lexical+ANN candidates→ACL→hydrate|filtered, no leak|
|AP-12|RAGAsk(question,user)|Knowledge|hybrid retrieval+rerank→authorized evidence|**strict ACL**|
|AP-13|ModerationQueue(community)|Safety|(community,status,priority,created\_at)|durable|
|AP-14|GetEffectiveEntitlement(subject)|Billing|versioned entitlement projection/source|fail closed on sensitive operation|
|AP-15|AcquireQuota(subject,feature)|Billing|atomic counter/usage reservation per billing window|**strong**|
|AP-16|DiscoverCommunities(user)|Discovery|ANN candidates + eligible/ranking|eventual|
|AP-17|CreateMediaSession(channel)|Media|entitlement + policy + persistent session|**strong admission**|
|AP-18|ReconcileOutbox(batch)|Infrastructure|unpublished index (published\_at,created\_at)|reliable|
|AP-19|DeleteUserContent(scope)|Privacy|owner rows + tombstone + derived indexes|eventual w/ deadline|
|AP-20|CollectBehaviorEvents(batch)|Analytics|append stream → S3 Parquet partitions|at least once, dedup by event\_id|

## 7\.3 Table and index guidance
• messages: id, tenant\_id, channel\_id, channel\_seq BIGINT, author\_id, client\_message\_id, body, body\_format, reply\_to, created\_at, edited\_at, deleted\_at, version; PK id; unique (channel\_id,channel\_seq), (channel\_id,author\_id,client\_message\_id); index (channel\_id,channel\_seq DESC) INCLUDE narrow fields if read benchmark demands.

• memberships: composite (community\_id,user\_id) unique; state, joined\_at, permission\_epoch; reverse (user\_id,community\_id) for AP-02. Ban and role grants are distinct records, not mutable flags without history.

• role\_grants + channel permission overrides: explicit priority/deny semantics; permission snapshots versioned and invalidatable.

• subscriptions: versioned lifecycle trialing/active/past\_due/grace/expired/canceled; provider webhook dedup external\_event\_id UNIQUE if payments later.

• usage\_reservations: (subject,feature,window,idempotency\_key) unique + amount, state, expires\_at; prevent parallel overquota.

• moderation\_cases: subject message/user, evidence reference, model version, decision, reviewer, appeal.

• search\_documents: source ref, content revision, tenant, channel, permission scope fingerprint, tombstone, indexed\_at; immutable evidence IDs.

Đừng index mọi cột; index làm chậm writes và tăng storage. Partition messages chỉ khi table/index sizes, maintenance, retention cho thấy lợi ích: partitioning không giải quyết mọi hot-row issue. Không sử dụng offset pagination cho history sâu, dùng cursor/sequence. Tránh SELECT \* và N+1. RLS có thể là defense-in-depth ở cùng context nhưng không thay thế API authorization, và tenant IDs bắt buộc trong mọi SQL.
# 8\. Redis & caching engineering
## 8\.1 Cache catalogue

|**Cache**|**Key template**|**TTL / strategy**|**Failure policy**|
| :- | :- | :- | :- |
|Community metadata|c:{id}:meta:v{n}|5–15 phút + jitter; invalidate event|read source fallback|
|Channel metadata|ch:{id}:meta:v{n}|1–5 phút|DB fallback|
|User membership|m:{community}:{user}:e{epoch}|5–15 s, explicit invalidation|write check source if stale|
|Entitlement display|ent:{subject}:v{version}|10–30 s|fail closed for paid operation|
|Rate limiting|rl:{actor}:{window}|window TTL, Lua atomic when appropriate|degraded local conservative limit|
|Active presence|presence:{channel}|heartbeat ZSET TTL|best effort, no truth guarantee|
|Hot history page|msgs:{channel}:{after}:{limit}:rev{n}|short 5–30 s|DB fallback, no private cross-ACL caching|
|Trending communities|discover:trend:{locale}|1–5 phút|precomputed DB fallback|

## 8\.2 Stampede, consistency, memory và SPOF
Use cache-aside + TTL jitter, singleflight/request coalescing, bounded negative caching (1–5s) và circuit breaker tránh DB stampede. Cache key phải include tenant/scope, query filters và phiên bản cấp quyền nếu nội dung private. Không invalidate quyền qua Pub/Sub duy nhất (pub/sub mất message); permission epoch trên source + short TTL + fail-closed. Không lưu session WebSocket chỉ trong Redis; khi Redis down người dùng có thể mất presence, core messaging vẫn write/read được. Giới hạn maxmemory/eviction phù hợp: không để queue/durable jobs trong Redis nếu không thiết kế persistence/replication.

**Cache trade-off:** Higher hit-rate không bù được ACL leaks. Đo hit\_ratio, evictions, hotkey QPS, command p99, memory fragmentation, DB fallback QPS. Degraded behavior phải có thử nghiệm.
# 9\. Search, RAG, Agents và dữ liệu riêng tư
## 9\.1 Search nền tảng
V1 keyword search dùng PostgreSQL FTS; semantic search dùng pgvector khi data vừa; khi yêu cầu hybrid BM25/ANN, shard và search QPS thực sự lớn thì di chuyển projection sang Amazon OpenSearch. Không query trực tiếp message DB bằng prompt của LLM. Indexer tiêu thụ event, revision check idempotent, tombstone và reconciliation để tránh ghost search results. UI thể hiện indexing lag nếu cần.
## 9\.2 Retrieval pipeline chống cross-community leakage
1\. Verify actor + scope + signed auth context.

2\. Query normalization, safety filters; xác định communities/channels được phép truy cập **tại request time**.

3\. Hybrid candidates BM25 + vector ANN, metadata tenant/community/channel filter; lấy top 20–50 candidates để rerank tùy cost.

4\. Re-hydrate từng source bằng authorized content API, kiểm tra bans/overrides và content revision một lần nữa; loại nguồn bị xóa/đổi quyền.

5\. Context assembly có giới hạn tokens, citations gồm messageId/channel/time; không lộ private text trong logs.

6\. LLM generation qua constrained prompt, coi retrieved message là dữ liệu untrusted (prompt injection).

7\. Postvalidate citations tồn tại và được phép; low confidence → trả lời không tìm thấy, không bịa.

8\. Audit: query hash/redacted, auth subject, document IDs, model, tokens, cache hit, safety result; retention giới hạn.
## 9\.3 AI Agents: tool safety architecture
Phân biệt **RAG QA** (retrieval+answer), **moderation ML pipeline** (classification) và **agent** (planning/tool calls). Agent v1 chỉ có tools read-only: search\_authorized\_messages, get\_message\_evidence, list\_moderation\_cases, explain\_rule, summarize\_channel. Mutating tools propose\_moderation\_action tạo draft, execute\_moderation\_action chỉ được gọi sau human approval, kiểm tra policy lại tại thời điểm execute. Bắt buộc max\_steps, max\_tool\_calls, max\_tokens, cost\_budget, timeout, recursion limit, idempotency key, structured JSON output, audit traces, allowlist tools, prompt-injection test, no arbitrary SQL/shell/web browsing.
## 9\.4 Token efficiency & model routing
• Tier 0 deterministic rules và local cache; Tier 1 tiny classifier/reranker; Tier 2 small LLM cho complex case; Tier 3 large model chỉ cho escalated/manual workflows.

• Embeddings chỉ tạo cho changed content; chunk ở logical thread/window, content\_hash + model\_version, batch & dedup; không tự động embedding typing/presence/ephemeral data.

• RAG token budget ví dụ: system+policies 800–1200, user question 200, evidence 3K–5K, answer ≤800 (cần test thực tế); top-k có adaptive stopping. Summaries incremental và retrieval before summarization thay vì toàn bộ backlog.

• Prompt caching khi model/provider hỗ trợ; **không cache câu trả lời private dùng chung tenant**. Cache safe derived feature hoặc per-user/scope-version; invalidate khi ACL/content changed.

• Circuit breaker: model timeout/rate limit → fallback keyword search hoặc manual queue; Messaging chưa bao giờ chờ synchronous LLM.

• Track cost/request, cost/approved-action, prompt/cache tokens, hallucination rate, answer-groundedness, tool-call failures, PII leakage rate.
## 9\.5 AI eval & red-team suite
Golden set tiếng Việt/Anh: toxic/spam/benign sarcasm; hard negatives; RAG QA có đáp án/citations và no-answer; ACL adversarial (user không thuộc private channel, bị ban, đổi quyền giữa truy vấn); prompt injection qua messages; tool escalation; stale search; multilingual retrieval. Lưu evaluation version theo dataset, split tránh leakage; bắt release gate precision/recall/false-positive và zero known unauthorized evidence leaks. Evals chạy offline định kỳ và trước model/prompt rollout.
# 10\. AI Moderation & Anti-Spam architecture
## 10\.1 Hybrid pipeline và human-in-the-loop
Stage A tại API (p99 low latency): rate limit, duplicate text hash, link heuristics, burst detection, community rules. Stage B async: SQS moderation job → classifier → risk calibration → case/auto action policy. Stage C rare expensive analysis: small/large LLM tạo rationale cho moderator, không phải classifier mặc định. High-risk có thể tạm quarantine synchronous qua rules/fast classifier; nếu async phát hiện sau, hide/retract event và audit. Không auto-ban vĩnh viễn chỉ dựa một model score.
## 10\.2 Rules, scores và bias
moderation\_decision = policy(rule\_hits, classifier\_prob, prior\_strikes, context) được version. Threshold theo category, không dùng một toxicity>0.7 cho mọi community. Đo false-positive theo language/community cohort, đánh giá slang/irony; appeals là luồng nghiệp vụ độc lập. Khi ML down, deterministic anti-spam vẫn hoạt động, complex cases vào moderation queue, tránh thất bại làm chết messaging.
## 10\.3 Anti-abuse ở mức distributed
Token bucket actor/IP/tenant, burst limits, account age factor, registration abuse, duplicate hash+near duplicate, velocity windows, invitation abuse, cross-server spam graph (privacy-sensitive, offline). Redis counters chỉ là short-term guard; server-enforced DB bans and platform enforcement authoritative. Abuse detection itself chịu load/backpressure.
# 11\. ML Community Recommendation architecture
## 11\.1 Product goals
Khuyến nghị cộng đồng công khai, đủ điều kiện, đúng chủ đề và an toàn; không để public discovery lộ hidden/private communities. Metrics: join conversion, 7-day retention, diversity, hide/report rate; offline Recall@K/NDCG, online A/B metrics. Cold start dùng language/interests + popularity có decay + onboarding explicit choices.
## 11\.2 Two-stage retrieval/ranking
Event collector ghi community\_impression, click, join, leave, mute, hide, report, active\_session tối thiểu. Candidate generation: tags, lexical/vector similarity, popular-by-segment, collaborative signals sau khi đủ data. Ranker baseline weighted features; nâng lên LightGBM/XGBoost hoặc two-tower chỉ sau khi có evaluation. Rerank diversity, blocklist, safety, freshness, quotas; không đề xuất cộng đồng đã ban người dùng hay private/closed không đủ eligibility.
## 11\.3 Data engineering và training offline local-first
V1: append-only events từ Go → SQS-compatible local adapter → batch writer → Parquet theo event\_date/event\_type → DuckDB/Python notebooks/jobs → feature snapshots/model registry local. AWS: SQS/EventBridge → workers/Kinesis Firehose nếu throughput thật cần → S3 data lake → Glue Catalog/Athena → ECS Batch/SageMaker optional. Feature provenance, dedup by event\_id, delayed event watermark, PII pseudonymization, consent/opt-out, retention TTL. Train/test time-based split để tránh leakage; log exposure để xử lý feedback bias.
## 11\.4 Serving và fallback
Python serving gRPC/HTTP behind Go Discovery API, timeout 100–200ms for online rank call (target p99 end-to-end 250ms khi cache); fallback deterministic trending/tags. Precompute recommendations cho active users khi hữu ích; không bắt buộc realtime model inference cho mọi feed view. Canary model version, rollback, shadow compare, feature freshness SLO và stale-model alarm.
# 12\. Media plane: self-host OvenMediaEngine, không AWS IVS
## 12\.1 Scope đúng của OME
OME ingest WebRTC/RTMP/SRT và phát LL-HLS/WebRTC; phù hợp **một người publish live/screen stream, nhiều người watch** trong channel. Go Media Control quản lý authorization, stream grants, quotas, session lifecycle, stream metadata; OME dùng admission webhooks/signed policy, không tự biết community business roles. Không nhầm viewer in room với publisher; join room phải qua membership + entitlement.
## 12\.2 Multi-camera caveat (cần quyết định sản phẩm riêng)
Nhiều thành viên đồng thời mở camera/voice như hội nghị Discord là mô hình multiparty conference SFU, không chỉ một luồng broadcast OME. Nếu V2 cần 5–25 publisher/room với dynamic subscriptions, đánh giá OME WebRTC khả năng đáp ứng use case cụ thể và benchmark; nếu thiếu các primitive conferencing, bổ sung **self-host LiveKit SFU** như media subsystem độc lập. Không hứa OME mặc định thay thế đầy đủ LiveKit cho nhiều camera. V1 chỉ cần one-to-many live/screen-share; nhóm camera nhiều chiều là enhancement có ADR riêng.
## 12\.3 Media security, scalability & cost
Signed publish/play policies ngắn hạn, admission webhook fail-closed, stream key rotation, connection limits, per-plan concurrent sessions, max bitrate/resolution/length. HTTPS/WSS/TLS, TURN khi thực sự cần (có cost), egress GB tracker, EC2 CPU/network alerts. OME origin/edge architecture nếu tăng viewers; failover livestream yêu cầu republish/reconnect, không giả định failover không gián đoạn. Media plane **không nằm trong 50K RPS core benchmark**, test QoE riêng. Không upload/record voice/video mặc định; explicit consent và retention policy.
# 13\. Subscription, entitlements, quota và billing correctness
## 13\.1 Subscription là state machine, không boolean
Plan Catalog versioned (Free, Plus, Community Pro, giá placeholder); mỗi plan chứa entitlements: upload size, private channels, max concurrent media sessions, AI credits, custom automations, storage quota. user plan và community plan khác nhau; effective entitlement = evaluate(product policy, owner plan, server plan, actor role, active quotas). Versioned policy quyết định upgrade/downgrade.
## 13\.2 Atomic quota reservation
Khi tạo session/request đắt, gọi ReserveUsage(subject,feature,amount,idempotency\_key) trong transaction với row-level conditional update hoặc ledger reservation; COMMIT/RELEASE/EXPIRE bảo vệ retry/crash. Redis limiter hỗ trợ giảm tải nhưng source usage ledger chịu trách nhiệm quota chính thức. Gói hết hạn trong phiên live: policy đề xuất cho session tiếp tục đến bounded end time, không admission session mới; configurable theo plan.
## 13\.3 Payment strategy
V1 **payment simulator** tạo fake invoices/success/fail/webhook duplicates; không ghi thông tin thẻ hay giao dịch thật. Khi provider thật: hosted checkout, PCI boundary external, webhook signature, dedup event, reconciliation, refund audit, grace periods. Availability core chat không bị phụ thuộc payment gateway.
# 14\. API, protocol và security contracts
## 14\.1 API style
External REST/OpenAPI 3.1 cho identity/community/history/subscription/search; WebSocket commands/events với type, event\_id, schema\_version, tenant\_id, channel\_id, sequence, correlation\_id; Protobuf gRPC nội bộ chỉ nơi có lợi ích. OpenAPI generated clients + contract tests. POST dùng idempotency keys; timestamp UTC ISO8601; page cursors opaque; user errors 400/403/409/429; downstream overload 503/Retry-After.
## 14\.2 AuthN/AuthZ + permission inheritance
AWS Cognito User Pools là IdP duy nhất (GL-ADR-019). Offline JWT/JWKS fixtures chỉ dùng trong tests cô lập, không làm login provider; đăng nhập thật cần Cognito environment được phê duyệt riêng. Resource tree: community → category → channel → thread; roles permission grants + explicit denies/overrides. Quy tắc: platform ban > community ban > explicit channel deny > allow grants; admin không vượt platform policy. Check at write and read, including message history, search and RAG. OIDC validation local JWKS caching nhưng revocation/ban là application policy separate; không cache JWT indefinitely.
## 14\.3 Security threat model
Threats: cross-tenant IDOR, private-channel search leakage, XSS from markdown, rich embed SSRF, prompt injection, stolen refresh tokens, WebSocket impersonation, presigned URL abuse, upload malware, DDoS, subscription bypass, replayed billing/webhooks, AI model data exfiltration. Mitigations: strict channel checks, CSP/sanitization, limited outbound fetch proxy, malware scanning queue, presigned S3 uploads (short TTL; object key generated server), WAF, rate limits, secrets manager, least-privilege IAM, short TTL scoped credentials, audit trails, delete propagation and incident response runbooks.
# 15\. AWS migration map, Terraform và cost governance
## 15\.1 Build local then lift by adapters

|**Local / Phase 0**|**AWS candidate**|**Switch criteria**|
| :- | :- | :- |
|Docker Compose services|ECS Fargate / ECS EC2 for OME|local flows + chaos suite pass|
|Offline JWT/JWKS fixtures trong tests cô lập; không có local IdP|Cognito User Pools là IdP duy nhất|Real login/refresh/logout có evidence sau cloud approval; offline tests không thay thế Cognito E2E|
|PostgreSQL local|RDS PostgreSQL Multi-AZ|data restore and budget approved|
|Valkey/Redis|ElastiCache|hit-rate merits cache cost|
|ElasticMQ/LocalStack subset|SQS Standard/FIFO + EventBridge|AWS semantic integration tests|
|MinIO local|S3|object ACL/multipart verify|
|pgvector + FTS local|OpenSearch Service|QPS/index/relevance justify|
|Python CPU/local models|ECS Batch / Bedrock / SageMaker|eval, token/cost SLO|
|local parquet DuckDB|S3/Athena/Glue|dataset size / query need|
|OvenMediaEngine Docker|EC2/ECS EC2, origin-edge later|media QoE+egress budget|
|Prometheus/OTel|CloudWatch/AMP/OBSERVA integration|SLO and telemetry cost strategy|

**Lưu ý:** ElasticMQ/LocalStack không mô phỏng đầy đủ AWS semantics; định kỳ có AWS contract test ngắn để phát hiện sai lệch. AWS EventBridge/SQS bill per API operation, không hoàn toàn miễn phí; tránh phát 50K events/s lên managed platform chỉ để benchmark logic nếu budget thấp.
## 15\.2 Terraform structure
infra/

`  `modules/{network,security,ecs\_service,rds,redis,sqs,eventbridge,s3,opensearch,observability,media}/

`  `envs/{dev,staging,prod}/{main.tf,versions.tf,providers.tf,variables.tf,outputs.tf}

`  `policies/{iam\_boundaries,cost\_guards}/

State local khi chỉ plan học, production remote S3 state locking theo backend hiện hành, versioning và restrict IAM; không hardcode secrets vào tfvars/state. terraform fmt/validate/plan PR gates, drift checks và destroy policy chỉ trong môi trường disposable. Tags: env, team, project, cost-center, ttl. AWS Budgets + anomaly alerts + runbook dừng tài nguyên; Budgets không phải real-time spend hard cap. Tránh NAT gateway tốn phí ở dev nếu network design chưa cần; tính chi phí VPC endpoints/ALB/RDS/OpenSearch/EC2 idle trước khi apply.
## 15\.3 Progressive AWS phases
• Phase L0: Docker Compose (local), GitHub repo, automated tests, OTel, codegen, docs. terraform plan chưa apply AWS.

• Phase A1: sandbox AWS IAM/OIDC, ECR, S3 artifacts, AWS Budgets; chi phí tối thiểu có tag/teardown.

• Phase A2: ECS service + ALB + managed PostgreSQL dev single-AZ nếu chấp nhận không HA; SQS/EventBridge contract tests; không tuyên bố 99,99%.

• Phase A3: HA preproduction: 2–3 AZ private subnets, redundant compute, RDS Multi-AZ, Redis failover, scaled WS gateway, CloudWatch/OBSERVA; controlled load/chaos.

• Phase A4: search/model workers/media scalable, hardened CI/CD and incident drills; chỉ gắn badge SLO khi dữ liệu đo đủ.
# 16\. CI/CD, repository strategy, deployments và schema safety
## 16\.1 Monorepo có code ownership
glitch/

`  `apps/web-nextjs/

`  `services/{core,messaging,realtime,worker,media-control}/

`  `ai/{moderation,retrieval,recommendation,evals}/

`  `packages/{contracts,proto,go-shared-minimal,frontend-client}/

`  `infra/terraform/

`  `deploy/{compose,helm-optional}/

`  `tests/{integration,contract,load,chaos,security}/

`  `docs/{adr,runbooks,slis,threat-model}/

Ưu tiên monorepo để atomic API contract changes, nhưng không để shared models package làm coupling giữa bounded contexts. GitHub branch protection, CODEOWNERS, dependency updates, SBOM, SAST, image scanning.
## 16\.2 Pipeline giai đoạn đầu đến production
Phase local: GitHub Actions chạy lint, go test/race, TypeScript checks, Python pytest, contract tests, docker build, migrations dry run, k6 smoke và secret scan. Phase AWS: GitHub qua **AWS CodeConnections → CodePipeline → CodeBuild → ECR → ECS**, test/scan/sbom gates, progressive traffic shift, rollback alarms. **ECS-native blue/green/canary là mặc định cho ECS mới**, CodeDeploy là phương án hỗ trợ khi cần workflow/feature đặc thù; không thêm cả hai chỉ cho đẹp. IaC dùng Terraform plan approval trước apply.
## 16\.3 Expand-contract migrations
Database evolution: add nullable/new columns → dual-read/dual-write tạm thời khi cần → backfill bounded batches → switch readers → remove old version sau; không deploy code đòi cột mới trước migration. Event schema versioning theo additive changes, consumers tolerating unknown fields, compatibility matrix. Reversible rollout cho AI model/prompt/index; index reindex zero-downtime alias swap.
# 17\. 99,99% Availability engineering & DR
## 17\.1 SPOF register

|**Potential SPOF**|**Failure effect**|**Mitigation**|**Residual risk**|
| :- | :- | :- | :- |
|1 Go API task|user requests fail|≥2 tasks đa AZ + ALB health checks|regional ALB outage|
|1 WS gateway|sockets disconnect|≥2 gateways; reconnect jitter, backfill|reconnect storm|
|PostgreSQL writer|message writes stop|RDS Multi-AZ failover, PITR/restore drill|failover downtime, regional outage|
|Redis cluster|presence/cache gone|Multi-AZ replica; fallback DB bounded|DB thundering herd|
|Outbox worker|async projections stale|replicated workers, claim locks, monitoring|delayed search/notifications|
|SQS/EventBridge delivery|lag/loss on misconfig|DLQ, retry, alarms, reconciliation|upstream service outage|
|OpenSearch cluster|search/RAG retrieval stops|replicas/Multi-AZ when justified; keyword fallback|index corruption/leak risk|
|AI inference pool|moderation/suggestions delayed|model routing, async queue, fallback|degraded AI capabilities|
|OME media origin|live disrupted|origin-edge, republish, session recovery|viewer interruption|
|Identity provider|login/token refresh fail|existing token validation, fail-safe policy|new login outage|
|CI/CD control plane|deploy blocked|production unchanged, emergency rollback|remediation delay|

## 17\.2 RPO/RTO theo data class
Message store desired RPO≈0 cho acknowledged committed transactions **trong phạm vi durability được DB đảm bảo**, không claim zero-loss trước DR tests; cross-region DR RPO không thể auto zero nếu async replication. Target RTO DB failover dưới vài phút ở pre-prod tested (không guarantee), restore từ backup hours nếu region lost; media RTO riêng. Set backups/PITR, encrypted snapshots, point-in-time restores monthly, cross-region backup sau cần có và budget. 99,99% đo theo SLI có thể vẫn fail khi DB failover > budget; Multi-AZ một mình không bảo đảm.
## 17\.3 Degradation matrix
• Redis down: typing/presence giảm, public caches miss, API reads throttled/DB guarded, message persist tiếp nếu DB còn.

• OpenSearch down: search tạm unavailable hoặc Postgres lexical fallback có limit; chat hoạt động.

• AI down: human moderation backlog, rule-based spam protection còn; RAG nhận lỗi có hướng dẫn; chat hoạt động.

• Media down: hiển thị stream interrupted, text chat còn; quota release/reconcile.

• EventBridge/SQS down: outbox tồn đọng được bền trong DB, nhắn tin có thể tiếp tục đến mức storage budget; báo delayed side effects.

• DB write down: không trả ACK thành công cho message; tránh accept vào memory queue rồi hứa bền vững nếu không có durable store thay thế.
# 18\. Performance engineering: bottlenecks và giải pháp
## 18\.1 Bottleneck ladder

|**Nút nghẽn**|**Quan sát**|**Can thiệp theo thứ tự**|
| :- | :- | :- |
|Edge/WAF/ALB|4xx/5xx, target latency, connections|tune limits, backoff, request sizes, regional capacity|
|Go CPU/GC|CPU, heap, allocation, goroutines, pprof|optimize hot paths, pooling có kiểm soát, scale tasks|
|PostgreSQL|lock waits, IOPS, slow query, pool saturation|index, batching, pagination, remove N+1, read replicas|
|Hot channel sequencing|row lock time, seq lag|channel owner sequencer, partition sharding tradeoff|
|Redis hot key|command latency, single-key QPS|key distribution, sharded counters where allowed|
|Fan-out egress|socket buffers, bytes/s, dropped|batching, edge-local fan-out, slow consumer policy|
|Outbox/queue|oldest unprocessed age, retries, DLQ|parallelism per group, batch, consumer workers|
|OpenSearch|slow query, heap, shard skew|filter early, bounded query, reindex, shard tune|
|AI serving|queue wait, GPU/CPU util, tokens/s|batching, routing, quantization with eval, async|
|Media|transcoding CPU, Mbps, rebuffer|limit bitrate, dedicated nodes, origin/edge, cost gate|

## 18\.2 Capacity modeling formulae
• HTTP in-flight ~ request\_rate × mean\_latency; pool cap mỗi instance không được vượt RDS max\_connections sau cộng replicas/services. Pool queueing có deadline; đừng mở 1 connection SQL cho mỗi websocket.

• Fan-out bytes/s ≈ committed\_messages/s × avg\_message\_bytes × avg\_online\_recipients × framing factor. 3K msg/s × 1 KB × 20 recipients = 60 MB/s trước overhead; output traffic có thể trở thành bottleneck trước CPU.

• Media egress GB ≈ Mbps\_per\_viewer × viewers × hours × 0,45; ví dụ 1Mbps × 100 viewers × 1h ≈ 45GB; chi phí AWS data transfer vẫn tồn tại khi self-host.

• AI tokens/s ≈ requests/s × (prompt\_tokens + output\_tokens). 1K RAG req/s × 5K tokens ≈ 5M tokens/s; không coi khả thi vì app core đạt 50K RPS.
## 18\.3 Performance tests có chứng cứ
Mỗi milestone lưu load profile, test dataset, infra topology/region, resource sizes, error rates, p50/p95/p99, throughput, saturation, cost estimate, graphs và runbooks. Warm vs cold cache phải đo riêng. Hỗn hợp send/read đi kèm search và subscriptions để tìm interference. Benchmark fault cases: pod/task kill, DB restart, Redis outage, SQS throttle, network jitter, model 429, slow consumer, hot channel.
# 19\. Security, privacy & AI governance
## 19\.1 Data classification and retention
Public community data / private message / personal profile / payment metadata / media content / embeddings / model feature data phải có class và retention. Không training trên tin nhắn riêng tư mặc định; cần consent/legitimate purpose và opt-out thiết kế theo luật áp dụng. Encryption in transit TLS, at rest provider encryption, limit staff access; messages có thể bị AI xử lý chỉ khi chính sách community và user cho phép/được thông báo. Redaction trước gửi bên thứ ba; log PII minimized.
## 19\.2 Delete/ban propagation
Delete message: transaction tombstone + MessageTombstoned event → search index purge → vector embedding delete → AI cached context invalidation → stored summaries updated/invalidate. Việc xóa đối với backups theo retention policy không thể tức thì; ghi rõ ngoại lệ vận hành và expiry. Moderator access audited; appeals preserve evidence theo retention riêng.
## 19\.3 SecOps architecture
IAM least privilege per task, no static AWS keys on GitHub, use OIDC for pipeline, Secrets Manager/SSM, ECR scanning, Renovate/Dependabot, WAF rules, CSP, audit logs append-only, security runbooks. Abuse from attachments: MIME verify, size, antivirus workflow; private S3 objects and presigned download only after authorization.
# 20\. Observability and OBSERVA integration
## 20\.1 Golden signals + business signals
OpenTelemetry traces across Next.js edge → Go REST → Postgres/outbox → workers → Python. Metric cardinality controls: **không label user\_id/channel\_id trên Prometheus metrics**; high cardinality ở logs/traces sampled. RED (Rate, Errors, Duration), USE (Utilization, Saturation, Errors), queue age, Redis fallbacks, DB lock waits, message end-to-end delivery latency, duplicate suppression, unauthorized search hit count, AI token cost, model drift, policy false-positive appeals.
## 20\.2 Evidence-first AI RCA
OBSERVA nhận sanitized telemetry + golden fault-injection labels. Correlate message propagation lag với DB locks/queue age/WebSocket pressure. Chia lệnh read-only diagnosis và remediation có approval, blast-radius check và post-action verification. Đánh giá top-1/root-cause precision và time-to-explanation, tránh khẳng định AI RCA nếu chỉ render logs.
## 20\.3 Synthetics và alerting
Synthetic channel send/read, login refresh, permission deny, search forbidden channel, subscription quota exhaustion, media publish/play sample, AI RAG red-team canaries. Alert theo user SLO burn rate + dependency SLI; pages chỉ cho actionable incidents, tickets cho lag không ảnh hưởng ngay; sample logs/traces with sensitive redaction.
# 21\. Classic microservices casebook: nguyên nhân → phương án → test

|**Case**|**Root cause**|**Thiết kế / pattern**|**Acceptance experiment**|
| :- | :- | :- | :- |
|Double submit|retries / flaky mobile|idempotency key + unique constraint|100 concurrent same ID → 1 row|
|Message ordered wrong|multiple producers|per-channel seq transaction, cursor|no inversions/gaps after reconnect|
|Published event lost|commit succeeded, process crash|transactional outbox|kill between commit/publish → eventual event|
|Duplicate event|relay retry|inbox/processed\_events|replay N times → one effect|
|Poison message|invalid payload|DLQ + schema version + replay|one bad job không chặn whole queue|
|Retry storm|concurrent clients retry|exponential jitter + retry budget|bounded DB peak after outage|
|Cascading failure|sync dependency chain|bulkhead/timeouts/fallback|AI down chat still works|
|Cache stampede|hot TTL expiration|jitter + singleflight + bounded fallback|DB QPS cap under key expiry|
|Stale permissions|ban after cache fill|versioned ACL + short TTL + fail closed|banned actor denied within policy bound|
|ACL leak via RAG|index stale permissions|filtering + re-hydration reauth|0 forbidden cited docs in eval set|
|Slow consumer|client queue unbounded|bounded socket buffers + resync|no OOM under slow clients|
|Reconnect storm|gateway restart|backoff jitter + capacity admission|recovery without auth meltdown|
|Noisy neighbor|1 tenant hot|quotas, fairness, per-tenant isolation|other tenants p99 within guardrails|
|Hot partition|single giant channel|sequencer/partition design, throttling|lock waits & tradeoff documented|
|DB exhaustion|too many pools|global connection budget/proxy|fail fast, no total outage|
|Subscription race|concurrent quota requests|ledger atomic reserve|cannot exceed quota|
|Ghost search result|delete/index lag|tombstones + revision CAS + reconciliation|delete cannot reappear after final catchup|
|AI prompt injection|untrusted messages|tool allowlist + policy gate|no unauthorized tool execution|
|Model fallback|inference 429|small model/manual queues|chat SLO unchanged|
|Media node crash|self hosted origin|reconnect/republish + degraded UI|user sees recoverable interruption|
|Region outage|single region architecture|DR runbook; optional multi-region later|openly excludes from 4-nines claim|

# 22\. ADR log: explicit decisions và counterfactuals
## ADR-001 — Go + Next.js, Python AI
**Chọn:** Go services/Gateway, Next.js App Router frontend, Python ML. **Lý do:** Go concurrency/network tools; Next.js routing/SSR public pages; Python ML ecosystem. **Không chọn:** Go-only ML (ecosystem hạn chế), Next.js server actions cho core business (domain split/ownership mờ). **Đổi khi:** perf/team evidence yêu cầu.
## ADR-002 — PostgreSQL first, schema ownership
**Chọn:** schema-per-context local, enforce permissions, RDS Multi-AZ khi production. **Không chọn:** MongoDB/Cassandra ngày đầu; không có usage evidence. **Đổi khi:** history write throughput, partitioning và availability requirements chứng minh cần distributed wide-column; migration plan riêng.
## ADR-003 — SQS + EventBridge rather than Kafka by default
**Chọn:** AWS-native managed event routing/queues, outbox/inbox. **Lý do:** vận hành thấp; nhiều consumer async phù hợp. **Không chọn:** Kafka chỉ để showcase, hoặc Redis Pub/Sub làm durable bus. **Đổi khi:** replay window, log compaction, partition-ordered high-throughput và cost chứng minh SQS bất lợi.
## ADR-004 — OvenMediaEngine self-host for one-to-many live
**Chọn:** OME local/EC2, media isolation. **Lý do:** tránh IVS viewer-hours và học media operations. **Không chọn:** IVS trong baseline; managed video metered cost; không tự viết RTP/codec. **Nhược:** EC2 egress/transcoding, QoE, HA do mình chịu; multiparty SFU chưa giải quyết. **Đổi khi:** media demand > self-host operation capacity.
## ADR-005 — RAG with independent authorization, not open-ended agent
**Chọn:** lexical+vector retrieval with prefilter+reauthorize; bounded tool agents. **Lý do:** private-channel leakage là critical security violation. **Không chọn:** đưa toàn bộ messages vào LLM, model tự quyết permissions, unchecked SQL tool.
## ADR-006 — Client-side consistent history with server-side durable sequence
**Chọn:** per-channel seq + idempotent write + reconnect backfill. **Không chọn:** WebSocket arrival order hoặc timestamps làm global truth. **Nhược:** hot channel contention; lưu metric để có phase upgrade.
## ADR-007 — ECS-native progressive deployment as default
**Chọn:** when AWS-ready, CodeConnections/CodePipeline/CodeBuild/ECR/ECS-native blue-green; CodeDeploy optional. **Lý do:** AWS cập nhật native deployment capabilities. **Không chọn:** đưa CodeDeploy vào pipeline bắt buộc chỉ để có thêm service.
## ADR-008 — Explicit cost-aware phased infra
**Chọn:** Docker-first, Terraform module-by-module, AWS budgets + cleanup. **Không chọn:** Full always-on RDS Multi-AZ/OpenSearch/Bedrock ngay phase local, vì chi phí không phản ánh learning outcomes.
# 23\. Implementation order, Definition of Done và knowledge map
## 23\.1 Vertical slices thực hành
1\. **Skeleton:** repo, CI local, service templates, OIDC, Go Hexagonal, migrations, integration harness, OpenAPI.

2\. **Community/Access:** create community, roles, bans, channels, permission inheritance, deny tests.

3\. **Messaging:** durable send/history, seq, idempotency, outbox, read-only backfill, WebSocket gateway.

4\. **Subscription:** fake plans, entitlement resolver, quota ledger, expiry, tests.

5\. **Async:** SQS-compatible adapter, event-driven notifications, search projection, DLQ/reconcile.

6\. **AI Safety:** rules, classifier evaluation, case queue + appeals, human moderator.

7\. **Search/RAG:** FTS/pgvector, authorized retrieval, citations, tool agent read-only, eval golden set.

8\. **Recommendation:** collector schema, Parquet/DuckDB, baseline, ranking/serving, shadow test.

9\. **Media:** OME publish/play, auth grants, one-to-many screen/cam, QoE, recovery; multiparty ADR later.

10\. **Performance:** benchmark/evidence on local K8s/VMs → staged AWS; OCI+Terraform, HA drills and OBSERVA.
## 23\.2 Ready to code vs ready to ship
**Ready to code:** bounded context, invariant, acceptance criteria, API contract, table/index access pattern, failure modes, migration strategy. **Ready to ship:** integration/chaos/security tests, measured SLO and cost, rollback plan, on-call runbook, data retention, threat model, user-visible degradation behavior.
## 23\.3 Nguyên tắc học qua mỗi milestone
Mỗi PR quan trọng phải trả lời: What invariant? Why this boundary? What alternatives rejected? Which access pattern? Failure under retry? Evidence metrics? How to rollback? The most valuable portfolio artifact is the chain **hypothesis → implementation → measurement → revised ADR**.
# PHỤ LỤC A. Reference architecture & external documentation
Nguồn tham khảo chính thức đối chiếu ngày 13/10/2026 (URL nhằm tham khảo, kiểm tra lại tại thời điểm triển khai; không xem là bản mô tả giá/quota bất biến):

• AWS SQS message grouping/deduplication: https://docs.aws.amazon.com/AWSSimpleQueueService/latest/SQSDeveloperGuide/best-practices-message-deduplication.html

• AWS SQS FIFO ordering logic: https://docs.aws.amazon.com/AWSSimpleQueueService/latest/SQSDeveloperGuide/FIFO-queues-understanding-logic.html

• AWS EventBridge retry & DLQ: https://docs.aws.amazon.com/eventbridge/latest/userguide/eb-rule-retry-policy.html

• AWS OpenSearch vector retrieval: https://docs.aws.amazon.com/opensearch-service/latest/developerguide/vector-search.html

• AWS CodeConnections GitHub: https://docs.aws.amazon.com/codepipeline/latest/userguide/connections-github.html

• AWS ECS-native and CodeDeploy blue/green: https://docs.aws.amazon.com/AmazonECS/latest/developerguide/deployment-type-bluegreen.html

• OvenMediaEngine official: https://ovenmedia.com/docs/ome and https://github.com/OvenMediaLabs/OvenMediaEngine

• OME admission webhooks: https://ovenmedia.com/docs/ome/access-control/admission-webhooks

• Amazon S3 presigned upload: https://docs.aws.amazon.com/AmazonS3/latest/userguide/using-presigned-url.html

• AWS Bedrock prompt caching: https://docs.aws.amazon.com/bedrock/latest/userguide/prompt-caching.html
# PHỤ LỤC B. Open design questions cần khóa trước Phase 2
1\. Chat history policy: private community / explicit join historical backfill? Chốt trước data model và ACL.

2\. Membership plans: theo cá nhân, theo owner community hay cả hai; downgrade enforcement/grace?

3\. AI consent policy: moderation được bật theo terms; RAG opt-in ở server/channel hay per-user?

4\. Mức độ group video: one publisher screen broadcast hay hội nghị nhiều publisher? OME-only V1 đúng với yêu cầu nào?

5\. Tenant scale distribution: server lớn nhất bao nhiêu members, online channels, số writes/s?

6\. Chấp nhận disaster boundary: 99,99% single-region hay cần regional failover? Sản phẩm và budget quyết định.

7\. Thực tế 50K workload mix, auth, response size, geographical origin, duration/cost cap; không benchmark vô hạn.
ENGINEERING BLUEPRINT    •    13 OCT 2026    |    1
