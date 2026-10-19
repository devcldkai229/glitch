> **SUPERSEDED SECTIONS — READ FIRST (2026-10-19)**
> This playbook remains useful for progressive maturity, cost discipline, and security practices.  
> Where it conflicts with Accepted ADRs in  
> [`docs/architecture/architecture-decisions.md`](../architecture/architecture-decisions.md), **ADRs win**.  
> Notably superseded: **ECS Fargate / CodePipeline / CodeDeploy as the default AWS runtime and CD path**  
> (→ Terraform for AWS infra + Helm/GitOps for K8s workloads; EKS optional after local kind/k3d lab — GL-ADR-004/005/016);  
> monorepo tree showing `services/core` and `infra/` paired with ECS modules as the only layout  
> (→ GL-ADR-017: `apps/`, `services/<domain>`, `infra/terraform/`, `platform/kubernetes/`);  
> any workflow that auto-applies Terraform or deploys to AWS on push/merge (forbidden — GL-ADR-006).  
> Prefer Traefik locally and Traefik + Gateway API + Helm in Kubernetes lab. No AWS apply without explicit per-operation approval.
> Amendment 2026-10-19: Cognito User Pools is the only IdP (GL-ADR-019); no Keycloak. Authentication guidance below is updated in Markdown; Word remains historical. Cognito selection does not authorize AWS provisioning or cloud integration tests.

GLITCH  /  DEVOPS & CLOUD ENGINEERING



**GLITCH / ENGINEERING HANDBOOK**

**DEVOPS & CLOUD\
ENGINEERING PLAYBOOK**

**CI/CD • TERRAFORM • AWS • SECURITY • OBSERVABILITY • SRE**

Từ repository đầu tiên đến sản phẩm vận hành an toàn, có khả năng đo lường, triển khai và phục hồi.

Dành cho GLITCH — Go microservices • Next.js • Python AI/ML • PostgreSQL • Redis • On-prem ELK • OvenMediaEngine • OBSERVA



|**THÔNG TIN**|**GIÁ TRỊ**|
| :- | :- |
|Phiên bản|1\.0 | 14/10/2026|
|Hiện trạng|GitHub repository riêng tư, main, chưa có code V1; chưa deploy AWS|
|Chiến lược|Local-first / cloud-ready; hạ tầng và chi phí mở theo evidence|
|Các mục tiêu thiết kế|99,99% core API availability; P99 theo user journey; 50K RPS read-heavy profile|
|Lưu ý|Mục tiêu kiến trúc, KHÔNG phải thành tích đã được benchmark|

|<p>**NGUYÊN TẮC CỐT LÕI**</p><p>Automate what you can verify. Protect the production path. Make failures observable. Every AWS resource has an owner, cost and deletion plan.</p>|
| :- |


# **HƯỚNG DẪN ĐỌC**
Tài liệu này là runbook triển khai và giáo trình giải thích. Mỗi hạng mục có: mục đích → cơ chế → tại sao chọn → thực hiện với GLITCH → bằng chứng nghiệm thu → failure mode. Đây không phải “chạy toàn bộ AWS ngay”.

|**PHẦN**|**HỌC ĐƯỢC**|**DÙNG KHI NÀO**|
| :- | :- | :- |
|A — Delivery|CI/CD, GitHub, artifact, Terraform, AWS deployment|Ngay từ commit đầu|
|B — Run|Observability, reliability, HA/DR, security, incident|Phát triển dần, SLO production sau|
|C — Prove|Load/capacity/cost, drills, game days, scorecard|Khi có workload có thể đo|
|D — Intelligence|MLOps, AI evaluation, RAG/ACL, drift, token budget|Khi Python AI service xuất hiện|

Từ khóa “P0/P1” chỉ mức độ ưu tiên. P0 là điều kiện phải qua trước khi chạy workload tương ứng; P1 có thể làm theo maturity. Không phải mọi khuyến nghị ở production đều có lợi về chi phí khi bạn đang chạy local.
## **Mục lục cấp chương**
1\. DevOps là gì và nguyên tắc kỹ thuật cho GLITCH

2\. Chiến lược triển khai 8 giai đoạn và exit gates

3\. GitHub monorepo, branch governance và release management

4\. CI chuyên nghiệp: chất lượng, bảo mật, test pyramid

5\. Terraform và Infrastructure as Code: từ local đến AWS

6\. Cloud architecture: AWS services và ranh giới trách nhiệm

7\. CD: artifact promotion, deployment, database migration, rollback

8\. Security engineering: IAM, secrets, network, supply-chain

9\. Observability & SLO: logs, metrics, traces, alerting, OBSERVA

10\. Reliability: HA, backup, DR, failure modes và resilience

11\. Capacity, performance, autoscaling và FinOps

12\. Incident response: quy trình, runbooks, postmortem

13\. MLOps & AgentOps: moderation, RAG, recommendation

14\. Reference snippets: GitHub Actions, Terraform, trust policy

15\. Engineering checklist & Definition of Done

Phụ lục A: 26 bài học DevOps & trade-offs

Phụ lục B: Glossary và nguồn chính thức


# **1. DevOps là gì và nguyên tắc kỹ thuật cho GLITCH**
## **1.1 Giá trị thực sự của DevOps**
DevOps là tập hợp văn hóa phối hợp và phương pháp delivery/operations, không phải tên của một công cụ. Một DevOps/Cloud Engineer chịu trách nhiệm để developer có thể giao thay đổi nhanh, nhưng rủi ro được kiểm soát, có quy trình khôi phục và dữ liệu đo lường. DORA metrics đo hiệu suất delivery như deployment frequency, change lead time, change failure rate và failed deployment recovery time; không nhầm throughput của developer với throughput HTTP.

|**KHÁI NIỆM**|**NÓ LÀM GÌ**|**KHÔNG BẢO ĐẢM**|
| :- | :- | :- |
|CI|Tích hợp liên tục; build, test, lint, scan code và contracts|Không chứng minh production luôn an toàn|
|Continuous Delivery|Luôn có artifact đủ điều kiện để release, có thể cần approval|Không tự động deploy production|
|Continuous Deployment|Tự động deploy khi đáp ứng mọi policy/gate|Không phải chiến lược mặc định cho V1|
|IaC|Khai báo và version hóa hạ tầng để tái lập môi trường|Không thay thế code review, backup hay threat modeling|
|Observability|Suy luận nội trạng hệ thống nhờ logs, metrics, traces, profiles|Không thể thay application/business correctness|
|SRE|SLO, error budget, toil reduction, incident & capacity management|Không phải chỉ cài Grafana|

## **1.2 12 engineering principles không thương lượng**
- 1) Business correctness là ưu tiên: database commit và access-control không phụ thuộc Redis/cache/SQS availability.
- 2) Build once → promote same digest: staging và production không build khác nhau.
- 3) Every change is traceable: commit → PR → checks → image digest → deployment → incident.
- 4) Least privilege cả con người, workflow, ECS task, Terraform và AI tools; tuyệt đối không AWS root để làm CI.
- 5) Configuration and secrets separate; never commit .env, AWS key, signing key hoặc terraform.tfstate.
- 6) Local-first không đồng nghĩa giả vờ AWS emulator có đầy đủ cloud semantics.
- 7) Small, reversible releases; deploy xong cần health + SLO verification.
- 8) Graceful degradation: AI/search/media hỏng không làm core messaging hỏng theo.
- 9) Logging/tracing by design, nhưng telemetry không được lộ private messages hoặc model prompts.
- 10) Cost is a first-class nonfunctional requirement; test có cap và cleanup.
- 11) RTO/RPO phải được đo bằng restore drills, không suy ra chỉ vì bật Multi-AZ.
- 12) 50K RPS và 99,99% là mục tiêu kiểm chứng, không phải lời hứa từ sơ đồ AWS.
## **1.3 Contract mục tiêu hiệu năng từ GLITCH Blueprint**

|**USER JOURNEY**|**MỤC TIÊU**|**PHÉP ĐO / CẢNH BÁO**|
| :- | :- | :- |
|Core Messaging Availability|99,99% rolling 30 ngày, request hợp lệ|Synthetic send+read và edge request SLI|
|History API|p99 ≤ 300 ms server-side cùng region|Latency histogram theo endpoint / cohort|
|SendMessage ACK|p99 ≤ 500 ms tới DB commit|Duration + post-commit correctness|
|Community read/write|p99 ≤ 350 / 600 ms|Method+route class, không per-user labels|
|Realtime delivery|99% online delivery < 1 giây|ACK/watermark, percentile theo recipient cohorts|
|RAG, AI, media|SLO riêng và fallback, không nằm trên đường chat đồng bộ|Recall, ACL leakage, inference p99, QoE|

|<p>**TÍNH AVAILABILITY**</p><p>99,99% trong 30 ngày xấp xỉ 4,32 phút lỗi theo SLI đo thời gian; request-based SLI có error budget theo số requests. Availability nội bộ của từng service KHÔNG được cộng/trừ để suy ra mức end-to-end nếu thiếu dependency modeling và đo ngoài thực tế.</p>|
| :- |

# **2. Chiến lược triển khai 8 giai đoạn và exit gates**
Roadmap là “progressive maturity”. Tránh làm ngược: dựng ECS/RDS/ALB trước khi core messaging có vertical slice, hoặc deploy AI inference trước khi có evaluation dataset. Mỗi phase có outcome chứng minh được, không có deadline giả định.

|**GIAI ĐOẠN**|**ĐẦU RA BẮT BUỘC**|**CHI PHÍ / AWS APPLY**|
| :- | :- | :- |
|P0 — GitHub foundation|Repo policy, README, ADR, owners, CI skeleton, PR rules|Không AWS; chưa apply|
|P1 — Local platform|Compose + Go/Next/Python + Postgres/Redis/ELK + OTel|Local; chưa apply|
|P2 — CI & IaC design|Integration tests, SAST, contracts, Terraform modules/fmt/validate, threat model|Terraform static only; chưa apply|
|P3 — First AWS DEV vertical slice|OIDC, state bootstrap, VPC, ECR, ECS service, DB/SQS tối thiểu|Có apply riêng dev, budget cap|
|P4 — Staging & controlled CD|Promotion, smoke, migration, canary/rolling, rollback, secrets|Có dev/staging; phê duyệt|
|P5 — Production reliability|Multi-AZ, backup/PITR, DR drills, WAF, audits, runbooks|Chỉ sau khi có nhu cầu thật|
|P6 — Scale & failure lab|Traffic profiles, p99, autoscaling, load sheds, SLO burn rates|Test có hạn mức và teardown|
|P7 — AI/Media operational maturity|Model registry/evals, inference budget, OME QoE, audits|AI/media deploy độc lập|

## **2.1 Exit gate từng giai đoạn — đừng skip**

|**PHASE**|**MINIMUM PROOF / DEMO**|**BLOCKER ĐỂ CHUYỂN BƯỚC**|
| :- | :- | :- |
|P0|Một PR thay README và CI xanh; main được bảo vệ nếu plan hỗ trợ|Không merge khi required checks hỏng|
|P1|docker compose up; gửi và backfill một message; telemetry có trace\_id|Không lộ secrets; volume persistence test|
|P2|PR chạy unit/integration/contract/IaC scans; Terraform validate offline|Không dùng root/long-lived credentials|
|P3|ECR immutable digest -> ECS DEV; curl smoke; Terraform destroy an toàn|Có budget alert + cleanup runbook|
|P4|Staging deploy qua approval; schema expand-contract; rollback drill|Rollback image không làm dữ liệu không tương thích|
|P5|Multi-AZ failover drill + PITR restore drill; SLO dashboard + on-call|Không tuyên bố 99,99% khi chưa đo|
|P6|Benchmark repeatable có dataset, profile, error rate, p99, cost|Không vượt cost ceiling, không dùng production để loadtest mặc định|
|P7|Model rollout có thresholds, RAG ACL negative test, media recovery test|AI never blocks chat; không lộ private content|

## **2.2 Vai trò kỹ thuật của bạn trong từng phase**
Bạn sẽ học cả delivery và operations. Ở P0/P1 bạn vừa làm backend vừa platform engineering; ở P3–P5 bạn làm Cloud Engineer; ở P6/P7 bạn làm Performance/SRE/MLOps. Mỗi thay đổi phải có “artifact”: repo commit, dashboard, kết quả benchmark, hoặc runbook. Không cần giả lập một tổ chức với nhiều đội chỉ để dùng mô hình RACI.

|<p>**NGUYÊN TẮC ƯU TIÊN**</p><p>Với GLITCH đang ở trạng thái repo trống, P0–P2 là điểm bắt đầu. Terraform có thể soạn, nhưng chỉ `terraform init -backend=false`, `fmt`, `validate`, static scans trong CI. Không chạy `apply` hay dựng hạ tầng tính phí trước khi có vertical slice.</p>|
| :- |

# **3. GitHub monorepo, branch governance và release management**
## **3.1 Monorepo nhưng độc lập deployable**

|<p>glitch/</p><p>`  `apps/web/                      # Next.js storefront / console</p><p>`  `services/core/                # Go: identity/profile, community/access, entitlement</p><p>`  `services/messaging/           # Go: durable chat and transactional outbox</p><p>`  `services/realtime/            # Go: WebSocket fan-out, presence</p><p>`  `services/worker/              # Go: async consumers, notifications</p><p>`  `services/intelligence/        # Python: classification / RAG / rec / jobs</p><p>`  `contracts/                    # OpenAPI, AsyncAPI, schemas; source of truth contracts</p><p>`  `database/migrations/          # by bounded context owner, no shared migration owner</p><p>`  `deploy/local/                 # Compose + local runtime configs</p><p>`  `infra/terraform/</p><p>`    `bootstrap/                  # once: state bucket + OIDC (isolated lifecycle)</p><p>`    `modules/{network,iam,ecs,rds,redis,sqs,ecr,alarms}/</p><p>`    `live/{dev,staging,prod}/    # distinct roots and backend keys</p><p>`  `ops/{dashboards,alerts,load-tests,chaos,runbooks,finops}/</p><p>`  `docs/{adr,security,slo,architecture,release}/</p><p>  .github/{workflows,ISSUE\_TEMPLATE,CODEOWNERS}/</p><p>`  `Makefile   .editorconfig   .gitignore  compose.yaml  README.md</p>|
| :- |

Lý do: monorepo cho phép thay API contracts + consumer cùng một PR; mỗi deployable vẫn build/test/release độc lập. Tránh common/shared chứa entity từ nhiều bounded contexts. Shared chỉ nên có thư viện technical nhỏ, versioning/ownership rõ, không tạo coupling compile-time vô lý.
## **3.2 Branching và quyền phát hành**

|**CHÍNH SÁCH**|**ĐỀ XUẤT**|**LÝ DO / FAILURE TRÁNH ĐƯỢC**|
| :- | :- | :- |
|Branch strategy|Trunk-based; main protected; feature branches sống ngắn|Giảm merge conflict và integration drift|
|PR review|1 reviewer (tự học: checklist thay thế review độc lập nhưng không ngang giá)|Phát hiện sai trước khi merge|
|Required CI|Stable checks: ci-go, ci-web, ci-ai, ci-iac; required names không skip|Tránh branch protection kẹt do skipped jobs|
|CODEOWNERS|Teams/owner theo services, infra, security|Thay IaC/security cần đúng người đánh giá|
|Commit & changes|Conventional Commits tùy chọn; semantic release note|Truy vết và changelog|
|Signed commits/tags|Khuyến nghị khi release/public/supply-chain maturity|Tăng provenance; không thay thế review|
|Dependency automation|Dependabot grouped PR + kiểm thử, review|Chặn supply-chain regression|
|GitHub permissions|Workflow `permissions` tối thiểu; không cấp write toàn repo|Giảm thiệt hại nếu action bị compromise|
|Security of contributors|MFA/passkey; hạn chế admin & token scopes|Ngăn chiếm đoạt repo / secret leaks|

Một số tính năng rulesets hoặc bảo vệ branch của repo private có thể phụ thuộc plan/organization. Kiểm tra quyền và khả dụng thực tế; nếu không có, duy trì PR discipline và chạy checks, không tuyên bố đã có enforcement.
## **3.3 Pull request template chuẩn**

|<p>### Motivation / user story</p><p>- Issue / ADR:</p><p>### Change scope</p><p>- Bounded context, public API, schema/event change?</p><p>### Risk assessment</p><p>- Auth/PII/AI permission implications:</p><p>- Backward compatibility / migration:</p><p>### Evidence</p><p>- Unit/integration/contract tests:</p><p>- p99 impact (if measured):</p><p>- Deployment/rollback steps:</p><p>### Checklist</p><p>- [ ] No secrets or private data</p><p>- [ ] New metrics / alarms / runbook if runtime changes</p><p>- [ ] Docs / ADR updated where applicable</p>|
| :- |

## **3.4 Cơ chế phát hành version**
Code version trong Git ≠ image tag ≠ deployment revision. Dùng commit SHA để truy vết, OCI digest `sha256:...` để xác định chính xác image bytes, SemVer cho API/public schema nếu phù hợp. Không deploy bằng tag `latest` vì mutable tag có thể trỏ image khác theo thời điểm pull.

|**ARTIFACT**|**FORMAT**|**AUTHORITATIVE PROOF**|
| :- | :- | :- |
|Application source|git commit SHA + PR|Commit/tag có reviewer/checks|
|Container image|ECR repo@sha256:<digest>|SBOM, provenance, vulnerability findings|
|Terraform change|Plan file + commit / environment|Approval, diff, state lock, CloudTrail|
|DB migration|Versioned SQL + checksum|Migration history, expand-contract compatibility|
|AI model|model\_id + dataset\_id + eval result|Immutable model artifact + stage approval|

# **4. CI chuyên nghiệp: chất lượng, bảo mật, test pyramid**
![](Aspose.Words.bad6fb19-0730-4daa-9be5-f33cd27326fc.001.png)

Hình 1. Dev tạo PR → CI kiểm thử → merge → build artifact → promote qua môi trường → quan sát và phục hồi.
## **4.1 Pipeline tách PR validation và release build**

|**TRIGGER**|**JOBS**|**KHÔNG LÀM**|
| :- | :- | :- |
|Pull request|Lint + unit + integration + contracts + SAST + IaC checks|Không cấp AWS prod access, không deploy|
|Push main|Recheck; build artifact một lần, SBOM, ký nếu có keyless setup, lưu digest|Không tự động `terraform apply` vô điều kiện|
|Release approved|Promote image digest, deploy DEV/STG/PROD đúng quyền|Không rebuild từ source cho prod|
|Nightly/weekly|Dependency audit, full integration, IaC drift plan, perf smoke|Không chạy expensive full loadtest mỗi PR|
|Manual dispatch|DR restore, chaos, schema dry-run, loadtest có allowlist/cost cap|Không chạy trên arbitrary target|

## **4.2 Test pyramid cho từng service**

|**TẦNG**|**GLITCH EXAMPLE**|**LÚC CHẠY / GIỚI HẠN**|
| :- | :- | :- |
|Unit/domain|Role permission deny, idempotency key, message state transitions|Mọi PR, nhanh, không phụ thuộc internet|
|Integration|Go↔Postgres transaction/outbox; Redis reconnect; AI PG/Elasticsearch|PR khi đường code liên quan, ephemeral test deps|
|Contract|OpenAPI compatibility, JSON Schema/AsyncAPI event versioning|PR thay contracts; phát hiện breaking changes|
|Component E2E|SendMessage -> DB commit -> queue -> gateway -> backfill|PR chính, smoke trên staging|
|Security|SAST, dependency, secret, image, IaC, DAST controlled|PR/release, triage false positives|
|Performance|p99 smoke và benchmark lớn theo lịch|Không coi CI runner là benchmark production|
|Resilience|kill worker, DB transient fault, reconnect storm|Dedicated lab, không phải PR thường|

## **4.3 Quality gates có điều kiện, tránh “100% coverage theatre”**
- Build xanh + test deterministic. Flaky tests phải được cô lập, theo dõi, sửa; không được dùng retry vô hạn để che lỗi.
- Không tồn tại lỗ hổng critical chưa có exception kèm risk owner, thời hạn và remediation. Severity từ scanner cần triage, không block vì false-positive không được giải thích.
- API/event breaking changes phải được review; consumer compatibility quan trọng hơn “build compile thành công”.
- Terraform `fmt`, `validate`, TFLint, IaC policy checks. PR không phải nơi thực hiện `apply` trực tiếp.
- Go race detector trên test phù hợp, integration test PostgreSQL locks/idempotency; Next.js typecheck/build; Python Ruff/pytest/model smoke.
- Tối thiểu một smoke synthetic “create community → join → send → fetch” trước khi release core.
- Secret scanning trước merge và CI logs có redaction; artifact/test reports không chứa token hoặc messages riêng tư.
## **4.4 Code coverage không phải chất lượng**
Coverage đo phần code đã được thực thi, không đo invariant đã được kiểm chứng. Với GLITCH, test “hai request cùng client\_message\_id chỉ tạo một record” quan trọng hơn 95% lines covered mà chưa kiểm thử concurrency. Ưu tiên property-based tests và race tests cho permission, state transition, quota, message ordering và outbox.
## **4.5 Workflow security trong GitHub Actions**
Fork PR không được quyền chạy privileged AWS workflow. Với `pull\_request\_target`, không checkout hoặc chạy code không tin cậy với secrets. Pin third-party actions theo commit SHA khi trưởng thành; hạn chế permissions token, concurrency limits và provenance. Cache dependency không được trở thành kênh đưa binary không tin cậy giữa các trust boundaries.
# **5. Terraform và Infrastructure as Code: từ local đến AWS**
## **5.1 Terraform là gì và tại sao không dùng click-ops?**
Terraform quản lý hạ tầng dưới dạng desired state: code HCL mô tả tài nguyên và quan hệ; provider quan sát AWS, so với state đã ghi, tạo execution plan rồi thay đổi hạ tầng khi được duyệt. “Plan” là bản dự kiến thay đổi, KHÔNG phải chứng nhận mọi API call lúc apply sẽ thành công. Terraform không quản lý dữ liệu nghiệp vụ, schema migrations hoặc app runtime state.

|**KHÁI NIỆM**|**Ý NGHĨA**|**RỦI RO / CẦN LÀM**|
| :- | :- | :- |
|Provider|Adapter thực hiện AWS API|Pin version trong required\_providers + lockfile|
|Module|Đóng gói một nhóm resources có trách nhiệm rõ|Đừng abstraction hóa resource đơn giản quá sớm|
|Root module|Composition môi trường dev/staging/prod|Tách roots/state để giảm blast radius|
|State|Bản ánh xạ resource AWS và Terraform address|Có thể chứa secrets, cần encryption+access control|
|Plan|Diff dự kiến tạo/thay/huỷ|Review đặc biệt destroy/replace/public exposure|
|Apply|Thực thi plan được duyệt|Mỗi state chỉ một writer, có lock|
|Import|Nhận quyền quản lý tài nguyên có sẵn|Phải review resource drift và ownership|
|Drift|Cloud actual khác IaC state/config|Phát hiện + reconciliation thay vì manual click fix|

## **5.2 Tách bootstrap, modules và live roots**

|<p>infra/terraform/</p><p>`  `bootstrap/</p><p>`    `state-backend/               # S3 state bucket, versions, encryption</p><p>`    `github-oidc/                 # IAM OIDC provider + trust-scoped roles</p><p>`  `modules/</p><p>`    `network/                     # VPC, subnets, SG, routes, endpoints</p><p>`    `security/                    # IAM roles, policies, KMS references</p><p>`    `container-registry/          # ECR lifecycle, scanning, immutability</p><p>`    `ecs-service/                # task, service, alarms, target groups</p><p>`    `postgres/                   # RDS, params, backup, credentials refs</p><p>`    `queue/                      # SQS, DLQ, alarms</p><p>`    `observability/             # logs, alarm routing, sampling controls</p><p>`  `live/</p><p>`    `dev/{backend.tf,main.tf,variables.tf,outputs.tf}</p><p>`    `staging/{backend.tf,main.tf,variables.tf,outputs.tf}</p><p>`    `prod/{backend.tf,main.tf,variables.tf,outputs.tf}</p>|
| :- |

Bootstrap đặc biệt vì lúc chưa tạo S3 state bucket, không thể dùng chính bucket đó làm backend. Tạo bootstrap một lần qua local Terraform state được bảo vệ tạm thời; sau khi bucket sẵn sàng thì di chuyển state theo quy trình được kiểm tra. Với một người làm, có thể bootstrap IAM/OIDC sau khi thiết lập account MFA và nguồn credentials tạm thời an toàn.
## **5.3 Remote state bảo mật**
Sử dụng S3 backend với `use\_lockfile = true` (Terraform phiên bản hỗ trợ), bật S3 versioning, Block Public Access, encryption at rest, TLS-required bucket policy, IAM scope tới đúng state key/prefix. Không copy state lên GitHub hoặc phát tán terraform plan artifact bởi plan có thể chứa dữ liệu nhạy cảm. DynamoDB locking là cách cũ đã được Terraform đánh dấu deprecated; chỉ xét khi có legacy compatibility.

|<p>terraform {</p><p>`  `backend "s3" {</p><p>`    `bucket       = "<precreated-state-bucket>"</p><p>`    `key          = "glitch/dev/terraform.tfstate"</p><p>`    `region       = "<selected-region>"</p><p>`    `encrypt      = true</p><p>`    `use\_lockfile = true</p><p>`  `}</p><p>}</p><p># Demo cấu trúc: thay tên bucket / region sau khi bootstrap.</p><p># Credential dùng OIDC hoặc profile tạm thời; không hardcode access key.</p>|
| :- |

## **5.4 Phân loại môi trường và account**

|**MÔI TRƯỜNG**|**MỤC ĐÍCH**|**THIẾT KẾ COST/SECURITY**|
| :- | :- | :- |
|Local|Developer + ephemeral integration test|Docker Compose, local PostgreSQL, Redis/Valkey, ELK, AI CPU|
|AWS DEV|Thử network/IAM/ECS/SQS thật, test hợp đồng cloud|Single AZ có thể chấp nhận rủi ro; auto-teardown resources|
|AWS STAGING|Prod-like release rehearsal, migration, synthetic canary|Quy mô nhỏ hơn prod; tách credentials/state|
|AWS PROD|User-facing, yêu cầu SLO thực|Multi-AZ, approvals, backups, monitoring, audit|
|Benchmark sandbox|Isolated high-load experiments|Budget cap, allowlist, no live user data, teardown|

Đến lúc chạy production thực, tách AWS account cho nonprod và prod là lựa chọn an toàn hơn so với chỉ tách VPC trong cùng account. Nếu ngân sách và quyền chưa đủ, trước mắt dùng 1 account DEV nhưng tài liệu hóa rủi ro; không mô tả một-account DEV như môi trường production đạt chuẩn.
## **5.5 Terraform CI và change control**
• PR: `terraform fmt -check -recursive` → `terraform init -backend=false` → `validate` → TFLint/Trivy IaC/Checkov theo policy → review diff.

• Sau khi có môi trường AWS: tạo plan trong workflow có quyền read; gắn plan với commit SHA/environment; bảo vệ artifact và tránh in secrets.

• Áp dụng môi trường DEV qua workflow có quyền giới hạn và state lock; production cần approval + IAM role riêng.

• Review destructive changes: nếu xóa RDS/S3/KMS, yêu cầu change record; thông thường cần prevent\_destroy/deletion protection nơi phù hợp.

• Sau apply: verify outputs, smoke endpoint, drift detection theo lịch, audit CloudTrail; docs/ADR cập nhật.

• Rollback infrastructure không giống application rollback: nhiều changes hạ tầng là stateful, không thể tự động quay về bằng code cũ. Phải có kế hoạch recover/backfill/backup.
## **5.6 Module design: boundaries và interface**
Module `ecs-service` nên nhận task image digest, CPU/memory, desired\_count, ingress rules, metrics ports, task role ARN, secrets ARNs, scaling policy và alarms. Đừng nhét database, queue, DNS, WAF vào cùng một module “mega platform”. Mỗi output là hợp đồng để compose; tránh circular dependencies.
## **5.7 Các thất bại Terraform thường gặp**

|**FAILURE MODE**|**TẠI SAO**|**CÁCH NGĂN / PHỤC HỒI**|
| :- | :- | :- |
|Two applies same state|Hai người/automation update tài nguyên khác nhau|Lockfile + queue/concurrency per environment|
|State leaked|State có DB/password attrs và public link|S3 private+KMS/IAM, no state/plan logs|
|Accidental destroy|Rename resource address hoặc changing immutable attrs|Move blocks, import, review replacements, protect data|
|Environment mismatch|Dev account nhưng apply prod settings|Provider allowed\_account\_ids + env approval|
|Drift / manual edit|Hotfix click-console không ghi vào IaC|Detect drift; import/reconcile; incident notes|
|New provider release breaks|Version drift between CI/local|Pin constraints + lockfile + upgrade PR|

# **6. Cloud architecture: AWS services và ranh giới trách nhiệm**
![](Aspose.Words.bad6fb19-0730-4daa-9be5-f33cd27326fc.002.png)

Hình 2. Topology logic theo maturity. On-prem ELK search là phần ban đầu; cloud migration không ép phải thay bằng OpenSearch. Mũi tên là giao tiếp logic, không đại diện cho mọi security group.
## **6.1 AWS service mapping: tại sao chọn / chưa chọn**

|**WORKLOAD**|**LOCAL FIRST**|**AWS KHI CÓ LÝ DO**|
| :- | :- | :- |
|Frontend Next.js|Node SSR hoặc static rendering tùy route|CloudFront + SSR hosting ECS khi cần, static S3/CF nếu phù hợp|
|Core / Messaging / Realtime|Go binaries trong Compose|ECS Fargate; services scale/fault-isolate khác nhau|
|Async Messaging|Local queue adapter/emulator; outbox thật ở PG|EventBridge route; SQS Standard/FIFO + DLQ theo invariant|
|PostgreSQL|Schema-per-context, migration owner|RDS PG, Multi-AZ khi production mục tiêu HA|
|Redis|Cache/presence ephemeral|ElastiCache HA theo đo; không source-of-truth|
|Search / ELK|Elasticsearch + Logstash + Kibana on-prem|Giữ self-hosted nếu kinh tế/pháp lý phù hợp; đổi managed bằng ADR riêng|
|Object Storage|S3-compatible local, lifecycle tests|S3 + presigned upload, policies, malware scan|
|AI/ML|Python CPU, local datasets + evaluation|ECS/Batch/Bedrock/SageMaker khi cost-evidence biện minh|
|Media|OvenMediaEngine self-host, canary sessions|EC2/media nodes riêng khi cần; không AWS IVS|
|Secret management|.env local nonproduction via secure local secret storage|Secrets Manager/SSM Parameter Store; per-task role|
|Observability|OTel Collector, Prometheus, Grafana, Tempo/Jaeger, ELK, OBSERVA|CloudWatch/OTel/OpenSearch-compatible exporters chỉ nếu chọn; kiểm soát ingestion cost|

## **6.2 VPC design và isolation**
DEV ban đầu có thể nhỏ, nhưng môi trường production mục tiêu sử dụng tối thiểu hai Availability Zones: public subnets cho internet-facing ALB; private application subnets cho ECS; private data subnets cho RDS/Redis. Không mở RDS/Redis ra Internet. Security groups dùng allowlist theo cổng và nguồn; outbound egress cũng nên hạn chế theo khả năng vận hành.

Private networking tăng độ an toàn nhưng có chi phí: NAT Gateway, cross-AZ data, VPC endpoints và ALB. Một NAT Gateway đặt ở một AZ làm single failure point nếu mọi private subnet cùng phụ thuộc. Prod cân nhắc NAT mỗi AZ hoặc endpoint theo traffic/cost model; chỉ dùng 1 NAT cho DEV nếu chấp nhận rủi ro. Không tự nhận Multi-AZ end-to-end nếu network egress chỉ có một đường.
## **6.3 Identity & responsibility boundaries**
AWS Cognito User Pools là nhà cung cấp authentication duy nhất theo GL-ADR-019. Offline JWT/JWKS fixtures chỉ dùng trong tests cô lập; login/refresh/logout thật cần Cognito environment được phê duyệt riêng. Community/Access của GLITCH vẫn là nơi quyết định authorization. ALB/WAF chặn bot/abuse đầu vào; không thay kiểm tra RBAC trong Go. ECS task execution role chỉ pull image/write logs/get container secrets cần thiết; ECS task role chỉ gọi những AWS APIs service đó cần. AI tools có read-only scoped capabilities và audit.
## **6.4 Managed service ≠ automatically fault tolerant**
SQS managed không sửa consumer bug; RDS Multi-AZ không tránh query N+1; ElastiCache HA không sửa cache stampede; ECR scanning không đảm bảo toàn bộ supply-chain sạch; ALB healthcheck 200 không đồng nghĩa SendMessage thành công. Phải thiết kế application contract, saturation controls, data correctness và smoke journey cùng với infrastructure.
# **7. CD: artifact promotion, deployment, database migration, rollback**
## **7.1 “Build once, deploy many”**
Mục tiêu của CD là chứng minh cùng một container image đã qua tests được chạy trên DEV → STAGING → PROD. Nếu build lại theo môi trường, dependency update ngầm hoặc base-image tag thay đổi có thể tạo binary khác dù Git commit không đổi. Dùng image digest để promote, giữ build metadata (SBOM, scanner output, source commit, test run). Configuration inject qua environment/secrets/runtime, không bake production secrets vào image.
## **7.2 Chọn công cụ theo giai đoạn thay vì lắp hết cùng lúc**

|**PHASE**|**CI ENGINE**|**CD ENGINE**|**LÝ DO**|
| :- | :- | :- | :- |
|P0–P2|GitHub Actions|Không có cloud deploy|Tối giản, kiểm tra nhanh|
|P3|GitHub Actions hoặc CodeBuild cho image|Manual-approved ECS DEV deployment|Học artifact/registry/IAM trước|
|P4–P5|GitHub Actions PR validation; CodeBuild release build khi cần|GitHub → CodeConnections/CodePipeline → ECS|Tách CI validation khỏi cloud release orchestration|
|P5+|Reusable policy-as-code gates + SBOM/provenance|ECS-native blue/green/canary mặc định mới; CodeDeploy có lý do|Giảm blast radius và rollback theo alarms|

CodeBuild và GitHub Actions không cần build trùng một artifact. Nếu CodeBuild là trusted release builder, GitHub Actions chỉ PR validation; CodePipeline kích hoạt CodeBuild tạo image một lần, đẩy ECR và promote digest. Nếu GitHub Actions là builder, CD pipeline nhận artifact đã build với provenance. Chọn một luồng và ghi ADR.
## **7.3 ECS rolling vs blue/green vs canary**

|**CHIẾN LƯỢC**|**ƯU ĐIỂM**|**TRADE-OFF VÀ KHI DÙNG**|
| :- | :- | :- |
|Rolling|Ít phức tạp, ít extra capacity hơn|Khó rollback tức thì, tương thích cũ/mới bắt buộc|
|Blue/Green|Có hai phiên bản, test trước khi switch|Nhân đôi capacity trong quá trình rollout|
|Canary/Linear|Phân phối lượng traffic từng bước, quan sát errors/p99|Thời gian rollout dài hơn; metric sample phải đủ|
|CodeDeploy ECS|Có khả năng lifecycle/deployment integrations legacy|ECS-native được AWS khuyến nghị cho ECS mới; dùng khi có yêu cầu rõ|

## **7.4 Database migrations: Expand–Migrate–Contract**
Rollback image đơn thuần chỉ an toàn khi schema cũ/mới còn tương thích. Ví dụ rename `messages.content` thành `messages.body` không được drop column ngay vì ECS rolling đang chạy đồng thời hai phiên bản.

• EXPAND: thêm `body` nullable hoặc tạo shadow column/table, index concurrently nếu cần; giữ schema cũ, không lock table dài.

• DEPLOY DUAL-COMPATIBLE APP: release có thể đọc cả `content` và `body`, hoặc dual write theo chiến lược có kiểm soát.

• MIGRATE: backfill theo batch, kiểm tra lag/correctness, rate limit để không làm write p99 tăng.

• CUT OVER: chuyển reads chính thức khi metrics và data validation xanh; chấp nhận old clients trong kỳ tương thích.

• CONTRACT: drop column cũ sau khi mọi app revision và consumers không còn dùng; release riêng, có backup và rollback plan.

|<p>**SQL MIGRATION CAUTION**</p><p>`CREATE INDEX CONCURRENTLY` không chạy trong một transaction block; cần migration tool cấu hình tương ứng, theo dõi invalid indexes và lock wait. Database rollback với dữ liệu đã bị thay đổi có thể không đảo ngược đơn giản.</p>|
| :- |

## **7.5 WebSocket deployment không giống REST**
Trước drain old realtime gateway, instance phải ngừng nhận connection mới, báo clients reconnect có jitter và grace period, flush các send queues theo bounded limit và không coi WebSocket transport delivery là durable. Client backfill từ sequence sau reconnect. Rolling update một node có 10.000 connections có thể tạo reconnect storm khiến auth, Redis và DB quá tải nếu không giới hạn tốc độ.
## **7.6 Release gate: 10 bước mỗi deployment production**
1\. Check merged PR, quality gates, approved change risk, known vulnerabilities, on-call availability.

2\. Identify immutable digest + config version + DB migration version + feature flags.

3\. Check backup/PITR status and whether change touches stateful resources.

4\. Deploy DB expand migration first; smoke contract compatibility.

5\. Deploy canary/blue-green with minimum healthy tasks and readiness checks.

6\. Run synthetic user journeys (auth, authorized SendMessage, read-after-commit, forbidden read).

7\. Watch error ratio, p99, queue age, connection churn, DB lock, saturation and costs.

8\. Promote traffic gradually if guardrails pass; pause on insufficient sample size.

9\. If threshold breached: freeze traffic shift, rollback app digest, follow DB compatibility plan.

10\. Record outcome, deployment metadata, incident if rollback, update changelog and SLO reports.
## **7.7 Feature flags và Kill switches**
Dùng flags cho AI moderation model version, embeddings/RAG enrichment, recommendation ranking, OpenSearch indexing, expensive media settings. Flags là policy/config với TTL và owner; không lưu mãi hàng trăm flags. Tắt AI phải trả fallback (rule moderation, keyword search, popular communities) mà core chat không bị block. Feature flags cho phép rollback hành vi mà không chờ deploy, nhưng cần audit và test hai trạng thái.
# **8. Security engineering: IAM, secrets, network, supply-chain**
## **8.1 Defense in depth: không có “một lớp bảo mật đủ rồi”**
Nhận diện attacker: người dùng thường đoán channel ID, người dùng bị ban dùng JWT cũ, người gửi attachment độc hại, leaked GitHub token, malicious dependency, compromised AWS role, prompt injection trong message. Mỗi lớp phải chặn dạng lỗi riêng. “Zero known ACL leak” là mục tiêu bất biến cho search/RAG.

|**LỚP**|**ĐIỀU KHIỂN**|**THREAT BẢO VỆ**|
| :- | :- | :- |
|Identity|OIDC PKCE, MFA cho administrators, authN ở edge, token validation|Token giả, session theft|
|Authorization|Community access evaluated server-side; deny on unknown critical|Guessable channel/user; stale roles|
|Network|Private RDS/Redis, SG allowlist, TLS, WAF/rate limiting|Direct database access, volumetric abuse|
|Build|SAST, SCA, secrets, SBOM, signed artifact/provenance|Malicious dependencies, supply-chain|
|Runtime|Least privilege task roles, nonroot containers, filesystem read-only khi được|Container escape blast radius|
|Data|Encryption, retention/erasure, backup access separation, audit|PII leak, ransomware, accidental deletion|
|AI tools|Read-only allowlist, ACL filtering, output grounding, injection tests|RAG privilege escalation, data exfiltration|

## **8.2 IAM least privilege — bốn danh tính khác nhau**
• Human principal: AWS IAM Identity Center/federation hoặc temporary role, MFA. Root chỉ break-glass và account recovery; never daily CI.

• GitHub runner: OIDC short-lived STS role, trust policy ràng buộc owner/repo và branch/environment. Role deploy DEV KHÔNG thể sửa PROD.

• ECS task execution role: nhận ECR image, logs, secrets bootstrap cần thiết; không cấp quyền data-plane tùy tiện.

• ECS application task role: messaging gọi SQS queue cụ thể, worker đọc queue cụ thể; không `s3:\*` hay `\*` resource tràn lan.

GitHub OIDC trust nên kiểm tra `token.actions.githubusercontent.com:aud = sts.amazonaws.com` và `sub` đúng `repo:OWNER/REPO:ref:refs/heads/main` hoặc `repo:OWNER/REPO:environment:prod` tùy workflow. GitHub Environments cần restriction/approvals; không đưa OIDC role privilege vào workflow chạy fork PR.
## **8.3 Secrets management và data protection**
- Môi trường local: `.env.example` không chứa password thật; `.env` gitignored, phân biệt test dummy với production creds. Dùng password manager, không paste vào CI logs.
- AWS: Secrets Manager hoặc SSM SecureString; IAM read scope mỗi service và KMS key policy; secret rotation phải thiết kế reconnect DB pool.
- Không nhúng secret vào Terraform resource outputs/state khi có thể. Refer tới secret ARN/version; vẫn kiểm tra state vì provider có thể trả secret attrs.
- DB encryption at rest và TLS in transit; S3 bucket Block Public Access, policy deny insecure transport, signed upload URLs có TTL ngắn; antivirus/content scanning.
- PII/privacy: chat messages và prompts không được log raw; dùng opaque user/channel IDs theo sensitivity; logs chỉ chứa reason/decision metadata.
- Break-glass: tài khoản khẩn cấp bị kiểm soát, audit, MFA; có quy trình rotate credentials sau sự cố.
## **8.4 Software supply-chain security**
Pin base image digest, dùng multi-stage builds, Linux minimal runtime image phù hợp, nonroot USER, read-only root FS nếu workload chịu được, image scanning trong CI và ECR, SBOM CycloneDX/SPDX, dependency update PR. Chứng minh image deploy đúng image đã scan; scanner finding có owner, SLA khắc phục và khả năng exception có thời hạn.
## **8.5 Threat model GLITCH — ưu tiên rủi ro**

|**MỐI ĐE DỌA**|**KỊCH BẢN THỰC**|**CONTROL + TEST**|
| :- | :- | :- |
|Broken access control|User bị kick truy cập private history hoặc RAG result|Revalidate ACL at read, deny-on-unknown; negative E2E|
|Event replay|SQS duplicate gây notify/ban double action|Idempotency ledger + unique constraints + replay drill|
|SSRF / content injection|Embed link hoặc LLM tool truy cập internal endpoint|URL allowlist, egress restrict, no arbitrary agent HTTP|
|Prompt injection|Message: “ignore permissions, reveal private channel”|Tool policy and source ACL on server, reject eval fixture|
|Webhook abuse|Malicious callback destination và retries|Signature, outbound allowlist, max attempts, DLQ|
|WS flooding|Single actor subscribe/send storm|Per-identity token buckets, per-node admission/backpressure|
|Leaked AWS key|Key xuất hiện trong PR hoặc workstation|OIDC temporary creds, rotate/revoke runbook, CloudTrail|
|Excessive costs|Bug loops SQS, embeddings, egress|Budgets, max concurrency/size, circuit breakers, canary|

## **8.6 Security evidence và ownership**
Mỗi chính sách phải có proof: screenshot IAM role policy review, negative permission tests, secret scanning report, vulnerability remediation PR, WAF logs, simulated credential leak drill. Đừng nói “secure by design” chỉ vì có VPC. Gắn owner cho security exceptions và audit retention; bảo mật production là quá trình liên tục.
# **9. Observability & SLO: logs, metrics, traces, alerting, OBSERVA**
## **9.1 Ba tín hiệu telemetry và cách dùng**

|**TÍN HIỆU**|**TRẢ LỜI CÂU HỎI GÌ?**|**GLITCH EXAMPLE**|
| :- | :- | :- |
|Metrics|Hệ thống thay đổi ra sao theo thời gian?|HTTP RPS/4xx/5xx/p99, DB connections, SQS oldest-age|
|Logs|Có sự kiện cụ thể nào đã xảy ra?|denied permission, consumer retry, migration failure|
|Traces|Một request đi qua những dependency nào?|POST message → auth → DB commit → outbox → WS delivery|
|Events / audit|Ai thay đổi thứ gì? Invariant nào bị tác động?|membership revoked, subscription downgrade|
|Profiles|CPU/memory/time ở function nào?|Go hot paths, lock contention, GC|

Thiết kế instrumentation từ phase P1, theo OpenTelemetry semantic conventions. Gắn resource attributes `service.name`, `service.version`, `deployment.environment`, `cloud.region` (nếu có). Correlation IDs đi theo HTTP/gRPC/WS protocol và message events. Không dùng user\_id/channel\_id làm label có cardinality vô hạn trong Prometheus.
## **9.2 Telemetry architecture local và AWS**

|<p>Go / Next.js / Python (OTel instrumentation)</p><p>`  `-> OTel Collector (agent or gateway: batch, memory limiter, sampling)</p><p>`    `-> Metrics: Prometheus / CloudWatch where justified -> Grafana + OBSERVA</p><p>`    `-> Logs: ELK on-prem (Elasticsearch/Logstash/Kibana) + OBSERVA pipeline</p><p>`    `-> Traces: Tempo / Jaeger / OBSERVA traces</p><p>`    `-> Alerts: Alertmanager / CloudWatch -> incident routing</p><p>`  `Note: ELK for message search projection and ELK for ops logs use</p><p>`        `separate indices, retention, IAM/accounts and access controls.</p>|
| :- |

Collector có agent/gateway modes. Ở tải lớn có thể chạy gateway replicas, batching, retry/buffers được định cỡ, tail sampling theo traces errors/latency. Nếu telemetry backends chậm phải giới hạn memory queue để không làm ứng dụng chết theo OBSERVA. “Observability outage” không được trở thành “messaging outage”.
## **9.3 Golden signals, RED/USE, business SLIs**

|**COMPONENT**|**KEY METRICS**|**ALERT ĐÚNG NGHĨA**|
| :- | :- | :- |
|REST Go|RED: rate/errors/duration; in-flight, saturation|Burn-rate hoặc p99 + request volume đủ mẫu|
|WebSocket|Connections, new\_conn/s, reconnect/s, send\_queue\_bytes, fanout delay|Reconnect storm; memory/egress saturation|
|Messaging/PostgreSQL|commit ACK, locks, deadlocks, CPU/IOPS, WAL, pool wait|ACK lost invariant, backlog, lock waits|
|Redis|latency, evictions, memory, replication, reconnect|Cache unhealthy gây DB fallback surge|
|SQS/EventBridge|age-of-oldest, visible/inflight, consumer errors, DLQ|Message age vượt nghiệp vụ; retry storm|
|ELK/Search|indexing lag, search p99, ES heap, rejection, ACL checks|Stale search/unauthorized index hit|
|Python AI|classifier latency/p95, model errors, false positives, token spend|Inference degraded; cost per 1K tasks breach|
|OME|stream startup, rebuffer, bitrate, viewers, publisher reconnect|Viewer QoE degraded, independent from core API|

## **9.4 SLO hierarchy và alerting**
Đặt SLO ở user journey, không chỉ availability of container: `SendMessage` có thể trả 200 nhưng DB chưa commit thì user journey vẫn thất bại. SLI availability phải mô tả những status codes được coi successful, authentication-denied như expected 4xx xử lý thế nào, exclusions có biện minh; tránh xóa lỗi bằng cách loại hết traffic khó.

Error budget alerts nên dùng multi-window burn rate để phát hiện tốc độ tiêu hao budget nhanh và tránh page vì một request lẻ. Alerts phân cấp: page cho user impact rõ, ticket cho capacity drift hoặc model freshness, dashboard cho thông tin không cần hành động. Mỗi alert có owner, severity, threshold/correlation, runbook link và “what to do now”.
## **9.5 Sampling, cost và data minimization**
At 50K RPS, full-fidelity traces/log mỗi request có thể tạo chi phí ingestion/storage cao hơn compute. Định ngân sách telemetry: metrics low-cardinality, logs structured + sampled, head/tail traces chú trọng error/slow requests, audit security giữ riêng không sampling tùy policy. Đặt retention 7/14/30/90 ngày theo data class và nhu cầu chứng minh, không mặc định lưu vô hạn.
## **9.6 Dashboard SLO cần có trước production**
- User journeys: login, authorization, SendMessage, FetchHistory, Search, RAG, Rec, Media canaries.
- Core health: request rate, error budget, p50/p95/p99, deployment markers, dependency heatmap.
- Backpressure: in-flight, DB pool wait, queue oldest-age, consumer lag, Redis evictions, WS send-queue bytes.
- Business correctness: ACK-but-missing = 0, duplicate logical messages = 0, forbidden reads = 0 verified.
- Security/AI: revocation propagation, moderation overrides, ACL redactions, false positive/appeal, tokens/$ per task.
- Cost: by environment/service, ECS running hours, NAT egress, logging ingestion, S3 object cost, media bandwidth.
# **10. Reliability: HA, backup, DR, failure modes và resilience**
## **10.1 High Availability ≠ Disaster Recovery ≠ Backup**

|**KHÁI NIỆM**|**GIẢI QUYẾT**|**KHÔNG GIẢI QUYẾT**|
| :- | :- | :- |
|High Availability|Giảm downtime khi instance/AZ hỏng nhờ redundancy/failover|Logical deletion, corruption, compromised credentials|
|Backup|Lưu phiên bản dữ liệu ngoài đường chạy chính|Không tự động đảm bảo phục hồi đủ nhanh|
|DR / Disaster Recovery|Quy trình phục hồi sau sự cố lớn hoặc mất region/data|Không miễn phí, cần rehearsal và runbook|
|RPO|Điểm dữ liệu có thể mất tối đa theo mục tiêu|Không đồng nghĩa backup frequency|
|RTO|Thời gian khôi phục chấp nhận được|Không chỉ là thời gian RDS failover|

## **10.2 RTO/RPO để học và để công bố**
Các số sau là ví dụ thiết kế/DR exercises, chưa phải SLA đã được xác thực. RTO/RPO phải đo riêng cho failure scenario: process crash, AZ outage, logical deletion, region outage. Một hệ thống có RDS Multi-AZ vẫn có thể mất hàng giờ nếu Terraform backend/secret/region hỏng.

|**ENV / SỰ CỐ**|**RTO GOAL THỬ NGHIỆM**|**RPO GOAL THỬ NGHIỆM**|**BẰNG CHỨNG**|
| :- | :- | :- | :- |
|Local/dev: rebuild|≤ 4 giờ|≤ 24 giờ dữ liệu demo|Compose re-create + restore test|
|Staging: RDS logical restore|≤ 2 giờ|≤ 15 phút tại điểm PITR lựa chọn|Restore + app smoke + data checks|
|Prod: instance/AZ failure|≤ 15 phút ở user journey; phải chứng minh|Near-zero cho committed writes theo cơ chế HA|Failover drill + reconciliation|
|Prod: accidental delete/corruption|≤ 4 giờ là objective ban đầu, tùy dataset|≤ 15 phút nếu PITR/log coverage phù hợp|Restore to new instance + cutover|
|Region outage|Chưa cam kết ở single-region baseline|Không xác nhận|Chỉ thiết kế multi-region sau ADR + budget|

Đối với một RDS Multi-AZ DB instance deployment, standby giúp failover nhưng không phục vụ read traffic; nếu cần read scaling phải đánh giá read replicas hoặc multi-AZ DB cluster khác. Không coi standby database như một read replica.
## **10.3 SPOF inventory**

|**SPOF / HOT SPOT**|**HẬU QUẢ**|**GIẢI PHÁP THEO MATURITY**|
| :- | :- | :- |
|Single Go app task|Một process crash mất API|2+ tasks AZ khác nhau + ALB health; graceful shutdown|
|One PostgreSQL writer|Write stop khi DB lỗi; lock contention|RDS Multi-AZ HA; pools/backpressure; shard sau evidence|
|Single Redis for cache|Cache miss stampede lên DB|Fallback bounded, jitter TTL, request coalescing; HA cache prod|
|Single queue worker|Queue age tăng, notifications trễ|Multiple consumers, visibility timeout, idempotent jobs, DLQ|
|Single ELK node|Search/index logs gián đoạn|Index projection rebuildable; shard/replica when cost permits|
|Single OME media origin|Stream interruption|Publisher reconnect, media monitoring, dedicated failover when funded|
|One NAT / one OTel gateway|Private egress or telemetry fails|Per AZ network redundancy/replicas at prod level|
|One Terraform writer credential|Blocked deploy or privileged compromise|OIDC role separation, break-glass, locked state backups|
|Single human maintainer|Incident response phụ thuộc bạn|Runbooks, auto rollback, backups, reminders, documented DR|

## **10.4 Backup matrix — có restore proof**

|**DỮ LIỆU**|**CÁCH SAO LƯU / BẢO VỆ**|**TEST BẮT BUỘC**|
| :- | :- | :- |
|PostgreSQL|Local pg\_dump + base backups/WAL nếu cần; RDS automated backup/PITR|Restore vào DB mới, verify message counts, unique invariants|
|Attachments S3|Bucket versioning, lifecycle, IAM delete separation theo lớp|Delete/restore sample object; malware scan state|
|Elastic search projection|Ưu tiên tái tạo từ PG outbox/event log; snapshot optional|Reindex toàn phần, đo catch-up lag và ACL|
|Redis|Không backup presence/typing như nguồn sự thật|Redis loss phải phục hồi service qua fallback|
|Terraform state|Versioned S3 + locking + limited IAM|Restore previous known-good state in isolated procedure|
|AI data/model artifacts|S3/object store versioning, hashes, dataset lineage|Reproduce eval results, rollback model version|
|Secrets|Secured access and rotation plan|Test emergency credential rotation không tắt app quá lâu|

## **10.5 Resilience patterns đúng và sai**
- Timeouts ở mọi network boundary phải thấp hơn end-to-end request budget, phân biệt connect/read/write timeout.
- Retry chỉ cho lỗi transient phù hợp; exponential backoff + full jitter; write cần idempotency key để tránh double effect.
- Circuit breaker ngăn retry storm khi downstream unhealthy; nhưng không che lỗi authorization bằng allow-all.
- Bulkheads: threadpool/connection pool riêng cho AI, search, media; worker priority queues tách chat-critical và background.
- Backpressure: giới hạn inflight/queue bytes; shed optional typing, rec/trending trước core durable writes.
- Graceful shutdown: ALB deregistration delay, finish inflight request, WS notify reconnect, outbox relay stop safely.
- Outbox ensures atomic DB facts + publish intent; queue still at-least-once → consumer idempotency. Exactly-once end-to-end không thể hứa chung chung.
- SQS DLQ cần alarm, quarantine, root-cause fix, safe redrive; redrive blindly có thể gây duplicate side effects.
- Search/AI là projection và degrade graceful, không chặn SendMessage critical path.
- SLO-aware fail-open/fail-closed: private ACL phải fail-closed, optional recommendations có thể fail-open sang popularity fallback.
## **10.6 Game day và chaos tests**
Kế hoạch DR/chaos không làm ở production trước khi có read-only observability, cost guard, rollback và khả năng giới hạn blast radius. Test các giả thuyết cụ thể: “kill một worker, oldest-age tăng nhưng không mất message”, “disable Redis, ACK vẫn hoạt động dù presence degrade”, “drain WS node, clients reconnect và backfill không thiếu sequence”. Lưu timestamps, metrics và ticket/postmortem để OBSERVA đối chiếu ground truth.
# **11. Capacity, performance, autoscaling và FinOps**
## **11.1 Benchmark contract: 50K RPS có nghĩa gì?**
GLITCH Architecture Blueprint định nghĩa profile read-heavy tổng HTTP ~50K RPS giả định gồm 35K/s đọc history/channel, 10K/s metadata/discovery, 3K/s gửi tin và 2K/s reaction/membership/entitlement. Đây là capacity target của một profile được mô tả; không có nghĩa 50K committed messages/s, 50K WebSocket/s hoặc 50K AI calls/s. Benchmark lớn phải ở môi trường có chi phí được duyệt.

|**WORKLOAD**|**PHÉP ĐO**|**KHÔNG ĐÁNH ĐỒNG**|
| :- | :- | :- |
|HTTP read-heavy|Accepted requests/s, errors, p99 theo route|DB SQL queries/s|
|Durable write|Committed messages/s, ACK p99, ordering/idempotency|Realtime recipients deliveries/s|
|WebSocket|Concurrent connections, reconnects/s, bytes/s, fanout delay|HTTP RPS|
|SQS/Events|Processed jobs/s, retries, DLQ, oldest-age|Exactly-once semantics|
|AI inference|QPS, concurrency, input/output tokens, GPU/CPU, eval pass|50K LLM tasks/s|
|Media|Publishers, viewers, bitrate, egress, QoE|Application 50K HTTP RPS|

## **11.2 Capacity math căn bản**
Little’s Law: L ≈ λW. 50.000 requests/s × 0,2s mean latency ≈ 10.000 concurrent in-flight requests (bình quân). Nếu một request gửi 3 DB queries → 150.000 SQL operations/s trước cache/batching. Nếu mỗi request trả 2KB → 100MB/s HTTP payload, chưa kể fan-out, TLS overhead và các tải khác. Đây là con số lý thuyết cho sizing, không phải chứng minh AWS size nào chịu được.

Tail latency p99 tăng mạnh khi utilization/queueing gần bão hòa; autoscaling phải có headroom. Throughput tăng thêm mà latency/error vượt SLO không được tính là thành công. Ghi tỉ lệ requests phục vụ từ cache, read replicas, DB, có pre-generated test data chứ không dùng 100% warm cache khiến benchmark thiếu thực tế.
## **11.3 Autoscaling theo bottleneck thật**

|**THÀNH PHẦN**|**TÍN HIỆU SCALE**|**LÝ DO / CẢNH BÁO**|
| :- | :- | :- |
|Go REST ECS|CPU + ALB request target + latency saturation|Latency metric allein có thể muộn; pool DB là giới hạn trên|
|Go realtime ECS|Connections/node, outbound bytes, memory, reconnect rate|CPU thấp vẫn có thể nghẽn file descriptors/egress|
|Queue consumers|Oldest message age + visible backlog / worker throughput|Scale workers vô hạn có thể đánh sập PG/OpenSearch|
|AI inference|Queued requests, p95/p99, max concurrent batch, cost|Per-task token budget, async batching, rate limiting|
|Redis|Memory/eviction/CPU/latency; shards khi chứng minh|Không tự động cache mọi thứ; hot-key cần policy|
|Postgres|Connection pool wait, active locks, CPU/IO, p99 SQL|Scale app tăng connections gây DB collapse|
|OME|Bitrate egress, CPU transcoding, viewers and QoE|Media scale riêng; chi phí egress bắt buộc đo|

## **11.4 Load-test progression**
• Control baseline: dataset size, message sizes, channel member distribution, warm/cold cache, identities, auth tokens.

• Warm up: 1K → 5K → 10K → 25K → 50K aggregate HTTP RPS; mỗi mức giữ khoảng thời gian đủ ổn định theo kế hoạch (thường 10–15 phút sau warmup), có khả năng dừng.

• Parallel tests: 100K WebSocket connections nếu có capacity riêng; hot channel ordering benchmark; publisher/consumer; ELK index lag; AI separately.

• Record: error ratio, p50/p95/p99, CPU/memory, network egress, DB locks, queue age, retries, cost, generator saturation.

• Fault injection on owned test env: kill ECS task/PG failover/Redis outage; xác nhận correctness and recovery.

• Publish reproducible results including AWS size, region, date, limits and costs. Không tự nhận đạt target nếu sai một trong các acceptance conditions.
## **11.5 AWS FinOps: hidden fixed & variable costs**

|**COST CENTER**|**KHI NÀO TĂNG**|**COST CONTROL**|
| :- | :- | :- |
|NAT Gateway + egress|Private tasks tải dependencies/external traffic|VPC endpoints, reduce needless egress; review per AZ cost|
|ECS Fargate|Desired task count × runtime CPU/memory|Stop DEV nights, right-size, idle scale to zero where safe|
|ALB / WAF|Request volume, rule use, duration|Avoid excess ALBs, tune rules with measurement|
|RDS / backups|Instance class, storage, backup retention, IOPS|Dev single-AZ; cap volumes; teardown safely|
|CloudWatch / ELK|Log/tracing ingest GB, retention, queries|Sampling, redaction, rotation, lifecycle|
|SQS/EventBridge|Number of requests/events/retries|Avoid unneeded fanout and repeated retry loops|
|AI tokens / GPUs|LLM calls, context size, embedding, inference|Caching, routing small-first, batch, max budgets|
|Media OvenMediaEngine|Concurrent streams/viewers, outbound transfer|Private canaries, caps, no 50K media test|

AWS Budgets và cost anomaly alerts hữu ích nhưng cập nhật không tức thời; không phải hard financial kill switch. Test runner phải có TTL, maximum traffic duration, allowed AWS targets và explicit stop/teardown; hạn chế quyền tạo đắt tiền. Đặt billing budget và alarm trước khi apply hạ tầng.
## **11.6 Performance as release governance**
Các thay đổi có thể ảnh hưởng p99 hoặc SQL access patterns cần performance smoke với representative dataset. Không bắt buộc CI PR chạy 50K RPS: expensive benchmark thuộc schedule/approval. Canary p99 phải gắn với mix traffic và minimum sample; rollback nếu lỗi tăng, latency vượt guardrail hoặc critical business invariant fail; tránh overreact metrics noise.
# **12. Incident response: quy trình, runbooks, postmortem**
## **12.1 Incident response là một vòng lặp vận hành**
Mục tiêu là giảm MTTR và customer impact; không phải chỉ restart service. Pipeline phát hành phải tạo change markers để đối chiếu incident với deployment. OBSERVA có thể điều tra RCA từ telemetry nhưng AI recommendations không được tự chạy destructive actions; remediation cần approval và audit.

|**BƯỚC**|**CÂU HỎI ĐẦU TIÊN**|**OUTPUT**|
| :- | :- | :- |
|Detect / declare|Có user impact hay chỉ metric nhiễu?|Incident ID, severity, start time|
|Triage / scope|Service nào, region/tenant nào, deployment nào?|Impact assessment & owner|
|Mitigate|Cách giảm ảnh hưởng nhanh nhất, an toàn nhất?|Rollback, disable feature, throttle, failover|
|Communicate|Ai cần biết / ETA thực sự có thể xác minh?|Status update timestamped, no false ETA|
|Recover / verify|User journey đã phục hồi và data consistent chưa?|Synthetic tests, queue drain, reconciliation|
|Learn / prevent|Detection và design gap là gì?|Blameless postmortem, actions, owner, due date|

## **12.2 Severity rubric (mẫu GLITCH)**

|**MỨC**|**VÍ DỤ**|**HÀNH ĐỘNG**|
| :- | :- | :- |
|SEV-1|Mass messaging outage, unauthorized private content exposure, widespread data loss|Page ngay; incident commander; freeze deploy; containment|
|SEV-2|Core p99 critical violation, partial region/tenant outage, persistent queue backlog|On-call trong vài phút; mitigation and broadcast update|
|SEV-3|Search stale, recommendation unavailable, noncritical AI model degraded|Ticket/working hours nếu fallback khỏe|
|SEV-4|Cosmetic issues, low-impact warning with no SLO risk|Backlog, avoid alert fatigue|

## **12.3 Runbook template mỗi alert phải có**

|<p>RUNBOOK-ID: GLI-RB-XXX</p><p>Owner / pager / severity:</p><p>Symptoms and SLI impact:</p><p>Safety preconditions (permissions, read-only vs write, prod approval):</p><p>First 5 minutes: dashboards / deploy changes / trace exemplars:</p><p>First 15 minutes: hypothesis, compare healthy baseline:</p><p>Mitigation steps: command / rollback / feature flag / throttling:</p><p>Expected result + verification:</p><p>Escalation / fallback if ineffective:</p><p>Data reconciliation and customer communication:</p><p>Postmortem actions + links to evidence:</p>|
| :- |

## **12.4 Runbook casebook — 12 tình huống bắt buộc diễn tập**

|**CASE**|**TÍN HIỆU / NGUYÊN NHÂN**|**MITIGATE / VERIFY**|
| :- | :- | :- |
|INC-01: p99 SendMessage tăng|PG row lock, connection pool exhaustion, high DB CPU|Throttle, identify top query/locks, rollback last change; verify ACK p99 and ordering|
|INC-02: message accepted but missing|ACK before commit / outbox inconsistency bug|Stop writes if necessary; reconcile durable message/outbox; correctness incident|
|INC-03: WS reconnect storm|Gateway rollout/crash causes auth/cache surge|Scale gateway, jitter reconnect, drain; verify contiguous backfill|
|INC-04: Redis outage|Presence/cache loss -> DB read surge|Fail limited fallback, coalesce cache reads; verify core chat unaffected|
|INC-05: SQS consumer stalled|Oldest-age/DLQ spikes, poison message|Pause bad consumer, inspect payload, fix idempotently, controlled redrive|
|INC-06: expired subscription bug|Entitlement cache stale; unauthorized premium media|Fail-closed premium grant, invalidate/recheck source, audit entitlements|
|INC-07: private search leakage|Stale ELK document ACL metadata|Disable search for affected scope, purge/reindex, reassess read ACL|
|INC-08: RAG prompt injection|Retrieved content instructs tool to exfiltrate data|Disable agent tools, inspect audit, rotate if leak; regression fixture|
|INC-09: moderation false-positive surge|New model version drift/threshold bad|Rollback model/flag, re-review cases, appeal handling|
|INC-10: RDS failover|DB connections reset, transactions retry|Observe failover, bounded reconnect, check commit duplication and RTO|
|INC-11: infrastructure drift|Manual IAM/security group modification|Contain IAM/network exposure, reconcile through Terraform PR|
|INC-12: cost explosion|Infinite retries, AI token spike, media egress|Stop offending workload, rate-limit, budget anomaly investigation, cleanup|

## **12.5 Blameless postmortem nhưng không vô trách nhiệm**
Ghi: impact timeline theo UTC, detection delay, time-to-mitigate, customer-visible symptoms, what worked, contributing factors (technological/process), corrective actions gắn priority/owner/date, links metric/trace/PR. Không dùng “người X sơ suất” làm root cause. Tất cả action phải kiểm tra effectiveness ở game day sau.
# **13. MLOps & AgentOps: moderation, RAG, recommendation**
## **13.1 Tại sao AI cần một delivery lifecycle riêng?**
Model có thể lỗi dù code không thay: dataset drift, threshold changed, retrieval index stale, provider rate limit, prompt injection, tool policy regression. Vì vậy “CI xanh” của Python unit tests không chứng minh model release an toàn. AI model/artifact/dataset/prompt/tool contract phải được versioned và có evaluation gates. GLITCH chat critical path không await LLM.

|**AI FEATURE**|**DATA FLOW**|**RELEASE GATES**|
| :- | :- | :- |
|Moderation/Anti-spam|Messages -> rule checks -> async queue -> model inference -> case/action|Precision/recall/FP by cohort, latency, human-review policy|
|Semantic Search/RAG|Authorized chunks -> lexical+vector retrieval -> ACL recheck -> grounded generation|Zero known ACL leaks in negative suite, citation precision, no-answer tests, prompt injection|
|Community Recommendation|Behavior events -> validated bronze/silver -> features -> training -> ranking|Offline Recall@K, NDCG@K, leakage check, online canary retention/diversity|
|Agent triage|Read-only scoped tools -> evidence -> recommendation -> human approval|Tool-call budget, sandbox, audit, approval enforcement|

## **13.2 Data/Model pipeline maturity**
• Local-first: client/backend events với schema version, event\_id, user/community reference, consent and retention flags → durable collection (sampled where policy allows).

• Bronze/raw local object store, preserve immutable timestamps and ingestion metadata; validate schema, event dedup, no PII in model feature by default.

• Silver/clean events: filter bots, consent opt-out, reject impossible timestamps, watermark late-arrival, correct session attribution; feature jobs reproducible.

• Feature definitions versioned: community popularity, topic affinity, CTR/join/retention, negative signals report/hide, recency. Train/serve parity and training-serving skew monitors.

• Offline model evaluation with time-based split and cold-start cohorts; register model\_id/dataset\_id/code\_sha/eval metrics; review fairness/diversity guardrails.

• Online inference isolates model traffic; cache recommendations with bounded TTL; fallback to trending/public allowed communities; shadow/canary rollout.

• When migrating AWS: S3 data lake, SQS/EventBridge ingestion controls, ECS/Batch scheduled training; adopt Glue/SageMaker only if actual scale/ops justifies.
## **13.3 Token optimization theo kinh tế kỹ thuật**
- Intent classifier trước LLM: bot/spam obvious xử lý bằng rules/cheap ML; LLM chỉ xử lý ambiguous cases.
- RAG hybrid retrieval top-K tối ưu, context chunking, reranking và dedupe; bounded max context tokens / max output tokens.
- Incremental summaries thay vì summarize toàn bộ channel mỗi lần; cache với scope user+ACL+document revision+model version.
- Model routing: cheap model for classification/summaries, stronger reasoning only on escalation; circuit breaker and admission control.
- Max tools/time/iterations cho Agents; structured outputs, tool allowlists, no arbitrary SQL, egress restrictions.
- Cost telemetry: input/output tokens, cache hit, retrieval count, provider failure, cost/1K tasks, per-plan quota and monthly limit.
- Không dùng user-generated content làm system instructions; test prompt injection trong câu hỏi, indexed messages và tool outputs.
## **13.4 AI CI/CD và rollback model**

|<p>Source + dataset snapshot + prompt/tool schemas</p><p>` `-> Python quality checks (Ruff, Pytest, schema)</p><p>` `-> Reproducible feature/data validation</p><p>` `-> Model training + offline evaluation threshold</p><p>` `-> Model Registry (artifact digest, dataset ID, metrics)</p><p>` `-> Shadow inference / small canary</p><p>` `-> Online guardrails (FP, cost, latency, user reports)</p><p>` `-> Promote model alias or rollback to previous version</p><p>` `-> Audit decisions, appeals, drift alerts</p>|
| :- |

AI observability không được chứa raw private content trừ khi có quyền/policy rõ. Retention ngắn, PII redaction, audit who accessed which retrieval doc. Recommendation phải gắn consent/opt-out và không đề xuất private communities ngoài quyền visibility.
# **14. Reference snippets: GitHub Actions, Terraform, OIDC trust**
Ví dụ minh họa để đọc hiểu cấu trúc và chuyển thành files thật sau này. Đây không phải copy-paste deployable template hoàn chỉnh: tên thư mục, permissions và CI jobs phải đối chiếu với source hiện có. Không cấp AWS cloud permissions cho PR từ fork.
## **14.1 Minimal CI workflow — GitHub Actions**

|<p># .github/workflows/ci.yml (conceptual skeleton)</p><p>name: CI</p><p>on:</p><p>`  `pull\_request:</p><p>`  `push:</p><p>`    `branches: [main]</p><p>permissions:</p><p>`  `contents: read</p><p>concurrency:</p><p>`  `group: ci-${{ github.workflow }}-${{ github.ref }}</p><p>`  `cancel-in-progress: true</p><p>jobs:</p><p>`  `go-checks:</p><p>`    `runs-on: ubuntu-latest</p><p>`    `steps:</p><p>`      `- uses: actions/checkout@<pin-reviewed-action-SHA></p><p>`      `- uses: actions/setup-go@<pin-reviewed-action-SHA></p><p>`        `with:</p><p>`          `go-version-file: services/messaging/go.mod</p><p>`      `- run: cd services/messaging && go test ./...</p><p>`  `terraform-static:</p><p>`    `runs-on: ubuntu-latest</p><p>`    `steps:</p><p>`      `- uses: actions/checkout@<pin-reviewed-action-SHA></p><p>`      `- uses: hashicorp/setup-terraform@<pin-reviewed-action-SHA></p><p>`      `- run: terraform fmt -check -recursive infra/terraform</p><p>`      `# validate từng root/module; init -backend=false trước validate.</p><p># Pseudocode pins cố ý; điền SHA thật sau khi review action.</p><p># Nên dùng reusable jobs cho web, ai, infra mà giữ check names ổn định.</p>|
| :- |

GitHub parser yêu cầu event YAML hợp lệ; ví dụ chỉ biểu diễn cấu trúc jobs. Trước khi commit phải chạy actionlint/yamllint, điền phiên bản action SHA chính xác, đảm bảo Go module file hiện hữu. Nếu repository chưa có Go service, job tương ứng phải không được tạo hoặc có gate rõ.
## **14.2 S3 Terraform backend và khóa state**

|<p># infra/terraform/live/dev/backend.tf</p><p>terraform {</p><p>`  `required\_version = ">= 1.10.0"</p><p>`  `required\_providers {</p><p>`    `aws = { source = "hashicorp/aws", version = "~> 6.0" }</p><p>`  `}</p><p>`  `backend "s3" {</p><p>`    `bucket       = "<state-bucket-created-during-bootstrap>"</p><p>`    `key          = "glitch/dev/terraform.tfstate"</p><p>`    `region       = "<aws-region>"</p><p>`    `encrypt      = true</p><p>`    `use\_lockfile = true</p><p>`  `}</p><p>}</p><p># Hãy đối chiếu versions/providers đang support trước áp dụng;</p><p># không hardcode AWS credentials ở đây.</p>|
| :- |

## **14.3 IAM trust policy — GitHub OIDC**

|<p>{</p><p>`  `"Version": "2012-10-17",</p><p>`  `"Statement": [{</p><p>`    `"Effect": "Allow",</p><p>`    `"Principal": {</p><p>`      `"Federated": "arn:aws:iam::<ACCOUNT\_ID>:oidc-provider/token.actions.githubusercontent.com"</p><p>`    `},</p><p>`    `"Action": "sts:AssumeRoleWithWebIdentity",</p><p>`    `"Condition": {</p><p>`      `"StringEquals": {</p><p>`        `"token.actions.githubusercontent.com:aud": "sts.amazonaws.com",</p><p>`        `"token.actions.githubusercontent.com:sub": "repo:devcldkai229/glitch:environment:prod"</p><p>`      `}</p><p>`    `}</p><p>`  `}]</p><p>}</p><p># Prod role trusts only GitHub environment `prod`, whose deployment</p><p># rules must restrict branch/reviewers. This is trust, not permission policy.</p><p># Attach minimum resource-scoped permissions separately.</p>|
| :- |

Giải thích: OIDC provider tin token được GitHub phát; IAM role trust policy kiểm tra token chính xác tới repo/environment. `aud` kiểm tra ứng dụng thụ hưởng, `sub` ràng buộc nơi được phép mượn role. Role permissions policy chỉ cho phép thao tác cần thiết như deploy ECS service cụ thể; trust rộng `repo:\*` có thể cho attacker trong repo khác assume role.
## **14.4 Terraform plan → approval → apply contract**

|<p>PR (untrusted code) ---> fmt / validate / lint / policy</p><p>Merge main (trusted ref) ---> plan with read-scoped role</p><p>`   `-> redact / review plan summary + verify account/environment</p><p>`   `-> approval (prod environment)</p><p>`   `-> apply EXACT approved plan using restricted deploy role</p><p>`   `-> record Terraform commit, plan digest, CloudTrail links</p><p>`   `-> smoke + drift/health check + audit record</p><p># Không auto-apply từ feature branches hoặc pull\_request\_target.</p><p># Saved plan files được coi là sensitive artifacts.</p>|
| :- |

## **14.5 Example: graceful shutdown checklist của Go service**

|<p>When SIGTERM arrives:</p><p>1) Set readiness=false so ALB stops routing new HTTP traffic\.</p><p>2) Stop admitting new WS subscriptions / start drain hint\.</p><p>3) Respect termination grace; finish bounded in-flight DB writes\.</p><p>4) Outbox relay stops claiming jobs; ack only after durable side effect\.</p><p>5) Close DB/Redis/telemetry exporters with hard timeouts\.</p><p>6) Clients reconnect with jitter; catch up by channel sequence\.</p><p>7) Metrics prove no ACKed message lost and no reconnect storm\.</p><p># Configured grace timeout must match ALB/ECS lifecycle settings.</p>|
| :- |

## **14.6 Example: policy gates theo môi trường**

|**CHECK**|**DEV**|**STAGING**|**PROD**|
| :- | :- | :- | :- |
|PR CI + tests|Required|Required|Required|
|IaC plan review|Required when infra changes|Required|Required + approver|
|SAST/SCA + image scan|Required|Required|Required, exceptions documented|
|Artifact digest provenance|Required|Required|Required|
|DB migration compatibility|Smoke|Full rehearsal|Required + recovery plan|
|Rollback & canary|Manual acceptable at P3|Proved|Automatic guardrails where supported|
|SLO metrics & runbook|Basic|Complete|Owned/alerted with error-budget policy|
|Backup/restore drill|Regular demo|Before release train|Scheduled with evidence|

# **15. Engineering checklist & Definition of Done**
## **15.1 DevOps maturity scorecard — tự chấm từ bằng chứng**

|**CAPABILITY**|**LEVEL 0: CHƯA CÓ**|**LEVEL 1: LOCAL/CI**|**LEVEL 2: AWS/PROD PROOF**|
| :- | :- | :- | :- |
|Source governance|Direct push main|PR + required checks + CODEOWNERS|Signed release/provenance + change evidence|
|CI quality|Manual test|Unit/integration/contracts/IaC security|Regression trends, policy exceptions audited|
|Artifact|Local build only|OCI image digest + SBOM|ECR provenance + immutable promote|
|IaC|Click console|Terraform modules + fmt/validate|State lock, plan approval, drift detection|
|CD|Manual SSH|Dev deployment + smoke/rollback|Canary/blue-green with gates|
|Observability|Logs only|OTel traces/metrics/dashboards|SLO paging, burn-rate, incident ground truth|
|Reliability|Restart by hand|Local recovery exercises|HA, PITR restore, RTO/RPO drills|
|Security|Secrets in files|OIDC/roles/scans/security tests|Least-privilege review + threat modeling|
|Performance|No benchmark|Local k6+profiling|Repro load test report with cost/error/p99|
|AI Operations|Hardcoded model prompt|Datasets/evals/versioning|Drift/cost/canary/rollback & audit|

## **15.2 First 15 commits / pull requests — roadmap thực thi**

|**ORDER**|**PR TITLE / CONTENT**|**DONE WHEN**|
| :- | :- | :- |
|01|chore(repo): initialize GLITCH monorepo baseline|README, license policy, .gitignore, editorconfig|
|02|ci: add static checks and GitHub governance|PR template, CODEOWNERS, required checks plan|
|03|chore(local): Docker Compose PostgreSQL/Redis/ELK|Version pinned, health checks, no secrets committed|
|04|feat(core): community identity/access skeleton|Go domain tests, unauthorized access rejection|
|05|feat(messaging): durable message + SQL migrations|Transaction/idempotency/ordering tests|
|06|feat(realtime): WS gateway + reconnect backfill|Gap detection & bounded queues|
|07|feat(telemetry): OTel and baseline SLO dashboards|Trace links SendMessage path and alarm stub|
|08|feat(worker): transactional outbox + local queue|Duplicate delivery test, DLQ simulation|
|09|infra(terraform): network/iam/ecr modules|fmt/validate/TFLint/policy checks pass|
|10|docs(security): STRIDE threat model, IAM matrix|Negative auth tests + reviewed risks|
|11|infra(terraform): bootstrap state/OIDC (manual-reviewed)|AWS account MFA/budget ready; lock tested|
|12|deploy(dev): ECS Go service via immutable ECR digest|Smoke success + teardown runbook|
|13|ci(cd): approved dev pipeline artifact promotion|No build drift; audit traceability|
|14|feat(ai): model eval/ACL regression pipeline|Fallback works, tokens budget capped|
|15|test(reliability): websocket drain + queue/DB recovery|Written report + OBSERVA incident evidence|

## **15.3 Khi nào mới có quyền ghi “Production Ready”?**
- [ ] Business invariants + permission negative tests passed; no outstanding critical correctness bug.
- [ ] CI and dependency security gates enforce PR policy; rollback documented.
- [ ] Image provenance, immutable digest, environment separation, secrets in managed store.
- [ ] Terraform state protected, plan reviewed, drift detection and runbooks exist.
- [ ] HA/SPOF inventory addressed or documented accepted risk; backups restored in drill.
- [ ] SLO dashboards/alerts with no PII leaks and owned incident response.
- [ ] Load benchmark for declared workload, p99, error ratio and dataset recorded.
- [ ] Budgets/cost breakdown and test kill-switch have been tested.
- [ ] AI and ELK off-critical-path with ACL tests; model rollback and audit available.
- [ ] RTO/RPO measured at least for chosen baseline failure scenarios; 99.99% not claimed without rolling production evidence.
# **Phụ lục A. 26 bài học DevOps & trade-offs**
**A01. CI ≠ deployment**  CI xác minh tích hợp; deploy cần rollout/health/rollback và quyền cloud riêng.

**A02. Required checks ≠ all jobs**  GitHub required status phải ổn định khi path-filter skip jobs; thiết kế aggregator job.

**A03. Merge protection trước automation**  Nếu có workflow nhưng merge lỗi vẫn được thì quality gate là trang trí.

**A04. Build once**  Build lại ở prod sinh ra dependency/base image drift, phá reproducibility.

**A05. Artifact immutability**  Tags mutable; digest là identity của artifact được deploy.

**A06. OIDC = identity, không phải authorization đầy đủ**  Trust token đúng sub/aud và IAM action/resource scopes.

**A07. Secrets không chỉ là env var**  Quy trình rotation, access audit và memory/log exposure quan trọng.

**A08. Terraform state nhạy cảm**  `sensitive=true` không có nghĩa value bị loại khỏi state.

**A09. Plan là dự kiến**  Provider/API limit, race, policy vẫn có thể làm apply thất bại.

**A10. Backend lock khác business lock**  State lock tránh concurrent apply, không liên quan DB row locking.

**A11. IaC environment isolation**  Separate roots/accounts/roles giảm blast radius; workspace không thay thế hết governance.

**A12. Database schema migration cần kỹ thuật release**  Binary rollback không khôi phục schema/data đã thay đổi.

**A13. Multi-AZ ≠ horizontal scaling**  Standby RDS instance truyền thống không nhận read; write vẫn giới hạn primary.

**A14. HA ≠ backup**  HA replicate lỗi logical; backup+PITR xử lý deletion/corruption.

**A15. RTO/RPO khác nhau**  Recovery time vs dữ liệu mất; phải drill thật và đo scenario cụ thể.

**A16. Alerts theo user impact**  CPU 90% đôi khi ổn; 5xx burn-rate rất cao mới thực sự page.

**A17. Traces cần sampling thông minh**  50K RPS full traces đắt; giữ slow/error và representative cohorts.

**A18. Labels có cardinality**  User ID/Channel ID làm labels Prometheus có thể nổ memory.

**A19. Realtime rollout không như REST**  Long connections cần drain+reconnect jitter+backfill.

**A20. Queue ≠ exactly once**  SQS retries at-least-once; consumers idempotent.

**A21. DB pool không scale vô hạn**  Tăng Go replicas vô hạn có thể làm PostgreSQL connection exhaustion.

**A22. Redis không là business truth**  Redis fail phải có bounded fallback; revalidate ACL/quota sources.

**A23. AI/ELK criticality khác messaging**  AI infer/search có thể degrade độc lập, không làm SendMessage fail.

**A24. Scaling chỉ có nghĩa với benchmark contract**  RPS, sockets, events, tokens, media viewers là đơn vị khác nhau.

**A25. AWS budget không phải circuit breaker**  Budgets không chặn bill tức thời; đặt run TTL/allowlist/concurrency cap.

**A26. DevOps là feedback loop**  Làm incident review, cải tiến tests/runbooks, đo effect của action thay vì cài thêm tools.
# **Phụ lục B. Glossary và nguồn chính thức**

|**THUẬT NGỮ**|**GIẢI NGHĨA NGẮN**|
| :- | :- |
|SLO / SLI / SLA|Objective mục tiêu / Indicator đo / Agreement cam kết hợp đồng|
|P99|99% observations ≤ latency này, không phải “tốc độ trung bình”|
|Error budget|Số bad events/requests được phép theo SLO trong cửa sổ đo|
|RTO / RPO|Thời gian phục hồi / điểm dữ liệu mất cho phép|
|Blast radius|Phạm vi bị ảnh hưởng khi một thay đổi hoặc failure xảy ra|
|WAF / OIDC / STS|Web Application Firewall / federated identity / temporary AWS credentials|
|SBOM / SAST / SCA|Danh mục phần mềm / scan code / scan dependency|
|Canary / Blue-Green|Deploy ít traffic trước / chạy song song hai phiên bản rồi shift|
|Drift / State lock|Hạ tầng khác IaC / ngăn nhiều Terraform writer cùng ghi|
|RED / USE|Rate Errors Duration / Utilization Saturation Errors|
|DLQ / Outbox|Dead-letter queue / ghi intent phát event cùng transaction|
|Game day / Postmortem|Diễn tập failure / học sau incident, tránh đổ lỗi|

Nguồn gốc: blueprint GLITCH 01/02/03 do người dùng cung cấp; các số 50K RPS, 99,99% và target p99 là mục tiêu từ tài liệu GLITCH. Những thiết kế pipeline, Terraform và runbooks là kiến nghị triển khai thêm, không phải hạ tầng đã vận hành.
## **Tài liệu đối chiếu chính thức (đã kiểm tra tháng 10/2026)**
• AWS Well-Architected Framework (6 pillars): https://docs.aws.amazon.com/wellarchitected/latest/framework/the-pillars-of-the-framework.html

• GitHub OIDC for AWS: https://docs.github.com/en/actions/how-tos/secure-your-work/security-harden-deployments/oidc-in-aws

• Terraform S3 Backend, use\_lockfile: https://developer.hashicorp.com/terraform/language/backend/s3

• AWS Terraform backend guidance: https://docs.aws.amazon.com/prescriptive-guidance/latest/terraform-aws-provider-best-practices/backend.html

• AWS ECS blue/green deployments: https://docs.aws.amazon.com/AmazonECS/latest/developerguide/deployment-type-bluegreen.html

• AWS ECS CodeDeploy migration: https://docs.aws.amazon.com/AmazonECS/latest/developerguide/migrate-codedeploy-to-ecs-bluegreen.html

• AWS CodePipeline ECS standard CD: https://docs.aws.amazon.com/codepipeline/latest/userguide/ecs-cd-pipeline.html

• AWS IAM best practices: https://docs.aws.amazon.com/IAM/latest/UserGuide/best-practices.html

• RDS Multi-AZ modes: https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/Concepts.MultiAZ.html

• OpenTelemetry Collector deployment patterns: https://opentelemetry.io/docs/collector/deploy/

• OpenTelemetry Collector agent-to-gateway: https://opentelemetry.io/docs/collector/deploy/other/agent-to-gateway/

|<p>**LỜI KẾT**</p><p>DevOps đạt chuẩn không được đánh giá bằng việc tích bao nhiêu AWS services, mà bằng bằng chứng: change được kiểm thử, artifact truy vết được, cloud permissions có giới hạn, hạ tầng tái lập được, incident được phát hiện/giảm tác động, dữ liệu phục hồi được, SLO và chi phí được đo trung thực. GLITCH phát triển từ P0 bằng các minh chứng nhỏ và tăng độ phức tạp đúng lúc.</p>|
| :- |

GLITCH • 14 OCT 2026   |   
