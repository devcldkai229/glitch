# GLITCH — Architecture Decision Register (ADR Index)

> **Trạng thái:** Living decision register · **Cập nhật:** 2026-10-20 (GL-ADR-022).  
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
| GL-ADR-019 | **Accepted** | AWS Cognito User Pools là identity provider duy nhất; không dùng Keycloak | Thay baseline Keycloak local → Cognito tương lai; không cấp phép tạo AWS resources hoặc chạy cloud integration tests |
| GL-ADR-020 | **Accepted** | Persistence: goose SQL = schema source of truth; GORM mapping/CRUD only (no AutoMigrate); pgx for hot-path native SQL; enums as `text + CHECK` | Closes deferred DB choices in ADR-018 for first entity PR |
| GL-ADR-021 | **Accepted** | Edge: Traefik file provider under `deploy/gateway/` + ForwardAuth JWT via `services/gateway-auth`; Community remains RBAC authority | Local fixture JWKS/JWT only for Compose/tests — not Cognito E2E |
| GL-ADR-022 | **Accepted** | Terraform `live/local` owns LocalStack Cognito/SNS/SQS/S3; Cognito+S3 `prevent_destroy`; fail-closed LocalStack-only provider | No real AWS; apply/destroy still need per-op approval |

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
| GL-ADR-P03 | **Open** | AI moderation bắt buộc mức safety nào, opt-in nào? RAG consent theo user/channel/server? | Legal/privacy model |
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

## 3.6 GL-ADR-022 — Terraform LocalStack isolation + lifecycle protection

- **Status:** Accepted
- **Date:** 2026-10-20
- **Context:** Local Compose runs LocalStack (`sqs,sns,s3,cognito-idp`). Bootstrap shell previously created overlapping resources. Need Terraform ownership with zero silent fallback to real AWS, and Cognito/S3 must survive accidental `terraform destroy`.
- **Decision:**
  - First Terraform HCL lives under `infra/terraform/` with modules `cognito`, `messaging`, `storage` and executable root **`live/local` only**.
  - Provider uses dummy `test`/`test` credentials, `skip_credentials_validation` / `skip_metadata_api_check` / `skip_requesting_account_id`, and **all** relevant `endpoints` forced to LocalStack (`http://localhost:4566` or `127.0.0.1`).
  - Backend is **`local` only** for this root; no S3/remote state.
  - Preflight scripts (`scripts/preflight.ps1` / `.sh`) must pass before plan/apply/destroy workflows; fail closed on real profiles/credentials or unreachable LocalStack.
  - **`lifecycle.prevent_destroy = true`** on Cognito User Pool, App Client, and S3 buckets. Messaging queues remain disposable.
  - Compose init script does **not** create AWS-emulated resources; Terraform owns them.
  - Community LocalStack Cognito remains partial — `AUTH_MODE=fixture` stays the supported ForwardAuth path (GL-ADR-019). LocalStack Cognito is for resource/SDK smoke only.
  - `live/dev|staging|prod` are placeholders until separately approved real-AWS designs.
- **Alternatives considered:** Keep only `awslocal` bootstrap (drift, no reviewable plan); point Terraform at real Cognito/S3 for “parity” (rejected — billing/GL-ADR-006).
- **Consequences:** Operators must run preflight + reviewed plan; destroy of protected resources requires intentional lifecycle edit; LocalStack Cognito ≠ production Cognito semantics.
- **Validation:** `terraform fmt` / `validate`; preflight against LocalStack health; human-approved local apply later for SNS→SQS / S3 / Cognito pool smoke.
- **Revisit trigger:** LocalStack Cognito feature completeness; introducing real AWS roots; switching state backend.
- **Sources:** Owner LocalStack Terraform plan 2026-10-20; GL-ADR-005/006/011/019.
- **Supersedes:** Resource creation in `deploy/docker/localstack/init/01_bootstrap.sh` as owner of Cognito/SNS/SQS/S3.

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
