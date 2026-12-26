# GLITCH — Design review và điều kiện trước implementation

> **Lịch sử (2026-10-19).** Các phần Cognito-only (§4, DR-07) đã bị GL-ADR-065 thay thế: Identity tự cấp token, Cognito bị xoá 2026-12-05. Token contract hiện hành: [auth-login.md](../architecture/auth-login.md). Các quy tắc kiểm token (access only, `client_id`, issuer, RS256, hạn) vẫn giữ nguyên.

Ngày cập nhật: **2026-10-19**. Discovery baseline: `d2c1a53`. Phạm vi ban đầu: hòa giải tài liệu và Cognito-only. **Bổ sung:** physical schema PR đầu cho Identity / Community / Messaging / Subscription / Notification theo GL-ADR-020 (goose + GORM + pgx).

## 1. Nguồn và trạng thái

- [ADR register](../architecture/architecture-decisions.md): Accepted quyết định hướng đi; ADR-019 thay Keycloak local/Cognito optional bằng Cognito User Pools duy nhất. ADR-018 vẫn Proposed.
- [Architecture baseline](../GLITCH_01_System_Design_Architecture_Blueprint_VI/GLITCH_01_System_Design_Architecture_Blueprint_VI.md): nguyên lý, access patterns; các phần packaging/platform cũ có cảnh báo superseded.
- [Requirements baseline](../GLITCH_02_Features_FR_NFR_Specification_VI/GLITCH_02_Features_FR_NFR_Specification_VI.md): 130 FR, 30 NFR, 45 failure cases; giữ nguyên nội dung các bảng yêu cầu và acceptance criteria.
- [Database candidate](../GLITCH_03_Entities_Enums_Relationships_Indexing_Master_VI/GLITCH_03_Entities_Enums_Relationships_Indexing_Master_VI.md): 98 business entities theo 10 contexts, không phải 98 bảng đã tồn tại. Infra tables là phần riêng.
- [DevOps baseline](../GLITCH_04_DevOps_Cloud_CICD_Terraform_Operations_Playbook_VI/GLITCH_04_DevOps_Cloud_CICD_Terraform_Operations_Playbook_VI.md): roadmap và guardrails; không phải bằng chứng deployment.

Các bản Markdown có amendments được ghi rõ ở đầu file. Bốn file Word giữ nguyên để truy nguyên nguồn; không tuyên bố Markdown mới là bản sao nguyên văn của Word. Chỉ nội dung Accepted ADR và corrections được nêu rõ mới ghi đè baseline; không tự thay FR nghiệp vụ.

## 2. Corrections đã đưa vào tài liệu

| ID | Evidence / vị trí | Correction và lý do | Giới hạn kiểm chứng |
|---|---|---|---|
| DR-01 | Requirements §21/22 còn ECS/CodePipeline default; Database §0 và phần role deletion còn packaging cũ | Thêm precedence notice; Community là owner channel/member/RBAC, independent services theo ADR-001/002; platform theo ADR-004/005/008/016/017 | Không tạo hạ tầng hoặc đổi FR |
| DR-02 | Database §3 `outbox_events` thiếu `created_at`, §6 index polling lại dùng cột đó | Bổ sung candidate `created_at timestamptz NOT NULL`, ghi khi INSERT và giữ nguyên qua retry; `occurred_at` là business event time | Không thêm SQL migration; timestamp không chứng minh commit order |
| DR-03 | Database §2, context 08, `media_sessions` khai báo `session_state` nhưng index dùng `state` | Sửa index thành `(media_channel_id, session_state, started_at DESC)` | Candidate column/index nhất quán; chưa chạy SQL |
| DR-04 | Identity index narrative và messaging history có claims RAM, I/O, sub-ms và P99 chưa đo | Thay bằng điều kiện/giả thuyết; yêu cầu runtime pin, EXPLAIN và benchmark. Rút gọn so sánh index thiếu bằng chứng | Không coi tài liệu PostgreSQL là benchmark GLITCH |
| DR-05 | Architecture §7.2 và Database §8 trùng AP numbers nhưng khác nghĩa | Alias theo nguồn trong §3 dưới đây; sửa Discovery reference nhầm DB-AP-01 | Không đổi ID gốc trong bảng hoặc FR IDs |
| DR-06 | Footer Database tham chiếu Word có hậu tố `(1)` không có trong tree | Dùng link tới tên Word thực tế | Word gốc không sửa |
| DR-07 | README, architecture, Word-derived Markdown và Cursor guidance mặc định Keycloak local | Đồng bộ Cognito-only theo ADR-019, tách offline tests khỏi real Cognito integration | Chưa tạo pool/client, chưa xác nhận AWS environment tồn tại |
| DR-08 | Catalogue `subscription_status` thiếu GRACE dù FR-101 có | Physical DDL thêm `GRACE` + cột `grace_until`; ghi trong ADR-020 deviations | Enum text+CHECK; transition tests còn thiếu |
| DR-09 | Catalogue gắn `updated_at`/`version` trên mọi bảng kể cả append-only | Bỏ hai cột trên: `message_revisions`, `subscription_transitions`, `usage_events`, `access_policy_audit`, `invite_redemptions`, `payment_simulator_events`, `plan_versions` | Khớp quy tắc “mutable aggregates only” |
| DR-10 | Candidate indexes trùng UNIQUE trên messages/revisions | Không tạo `INDEX(channel_id,channel_seq DESC) INCLUDE(...)` hay `INDEX(message_id,revision DESC)` ở migration đầu; UNIQUE đủ cho AP-05/06 | Thêm INCLUDE chỉ sau EXPLAIN |
| DR-11 | Cross-row tenant mismatch (channel vs category, role vs membership) | Composite FK `(community_id, id)` trong cùng schema Community | Không thay cross-context logical IDs |
| DR-12 | `schema_migrations` trong catalogue §3 | goose dùng `<schema>.goose_db_version` làm bảng version | Một tool identity per owning schema |

Các lỗi trên được xác nhận bằng đọc file; sửa tài liệu không chứng minh các invariant đã được thực thi. Không tuyên bố đây là audit đầy đủ mọi candidate index trong 98 entities.

## 3. Access-pattern aliases theo nguồn

`ARCH-AP-nn` nghĩa là `AP-nn` trong bảng Architecture §7.2; `DB-AP-nn` nghĩa là `AP-nn` trong bảng Database §8. Khi review PR, ghi alias + use case + source. **Hai cột cùng hàng dưới đây không phải mapping tương đương nghiệp vụ.** Giữ các ID gốc để đọc ngược baseline.

| Số gốc | Alias Architecture — request | Alias Database — request |
|---|---|---|
| 01 | ARCH-AP-01 — GetCommunity | DB-AP-01 — OIDC subject |
| 02 | ARCH-AP-02 — ListMyCommunities | DB-AP-02 — My active communities |
| 03 | ARCH-AP-03 — CanUserSend | DB-AP-03 — Channel tree |
| 04 | ARCH-AP-04 — ListChannels | DB-AP-04 — Permission check |
| 05 | ARCH-AP-05 — FetchMessages | DB-AP-05 — Channel history latest |
| 06 | ARCH-AP-06 — Backfill | DB-AP-06 — Backfill after cursor |
| 07 | ARCH-AP-07 — GetReplies | DB-AP-07 — Send message dedup |
| 08 | ARCH-AP-08 — SendMessage | DB-AP-08 — Thread replies |
| 09 | ARCH-AP-09 — ActiveUsers | DB-AP-09 — Active subscription |
| 10 | ARCH-AP-10 — PendingNotifications | DB-AP-10 — Quota claim |
| 11 | ARCH-AP-11 — Search | DB-AP-11 — Open reports |
| 12 | ARCH-AP-12 — RAGAsk | DB-AP-12 — Search channel history |
| 13 | ARCH-AP-13 — ModerationQueue | DB-AP-13 — RAG evidence |
| 14 | ARCH-AP-14 — GetEffectiveEntitlement | DB-AP-14 — Rec candidates |
| 15 | ARCH-AP-15 — AcquireQuota | DB-AP-15 — Rec serving |
| 16 | ARCH-AP-16 — DiscoverCommunities | DB-AP-16 — Training exports |
| 17 | ARCH-AP-17 — CreateMediaSession | DB-AP-17 — Due notifications |
| 18 | ARCH-AP-18 — ReconcileOutbox | DB-AP-18 — Active media session |
| 19 | ARCH-AP-19 — DeleteUserContent | DB-AP-19 — Publisher token |
| 20 | ARCH-AP-20 — CollectBehaviorEvents | DB-AP-20 — Outbox relay |

Ví dụ đối chiếu theo hành trình: ARCH-AP-08 ↔ DB-AP-07 cho send/dedup; ARCH-AP-07 ↔ DB-AP-08 cho replies; ARCH-AP-18 ↔ DB-AP-20 cho outbox. Hai nguồn mô tả ở mức khác nhau, nên vẫn phải đọc query/invariant thay vì nối theo số.

## 4. Cognito-only và local-first

Provider đã được owner chọn: **AWS Cognito User Pools**. Identity giữ business profile và `(issuer, subject)`; Community giữ RBAC và quyền truy cập channel. Không dựng Keycloak, không tạo một local IdP thay thế, không xem Credentials stub hiện tại là authentication hoàn chỉnh.

| Chế độ | Có thể chứng minh | Không được suy ra |
|---|---|---|
| Offline unit/contract tests | Signature, expiry, issuer/client/token-use validation, key rotation/failure fixtures và application authorization | Login, refresh, logout thực tế với Cognito đã hoạt động |
| App local + Cognito environment được duyệt | Luồng đăng nhập qua provider thật, callback/session và token lifecycle | Được quyền tạo pool/client/test users hoặc chạy AWS tests ngoài scope approval |

Fixtures phải cô lập trong test harness; runtime không tin test issuer/keys và không có `skip verification` fallback. Chưa có cloud approval thì chỉ hoàn tất phần offline và báo Cognito E2E chưa kiểm chứng. Chọn provider không xác nhận account, region, pool, app client, domain hay người dùng nào đã tồn tại.

**Token contract (API path — landed for Identity):** Edge + Identity verify Cognito **access** tokens only (`token_use=access`, `client_id`, issuer, RS256, expiry). Identity maps `(iss, sub)` → `user_profiles` via `GET /me` (lazy sync) / `POST /me/sync`. ID token `aud` binding and NextAuth session JWT remain out of API auth; do not treat NextAuth JWT as an API access token. Không lấy issuer/JWKS URL từ token không tin cậy. Nguồn: [AWS — Verify JWTs](https://docs.aws.amazon.com/cognito/latest/developerguide/amazon-cognito-user-pools-using-tokens-verifying-a-jwt.html).

Giữ Authorization Code + PKCE theo FR-001; cấu hình callback/logout URLs và cách web giữ session/token cần review riêng. Cognito có authorization endpoint hỗ trợ code flow/PKCE; không cần tự dựng form xử lý mật khẩu trong backend GLITCH. [AWS — Authorization endpoint](https://docs.aws.amazon.com/cognito/latest/developerguide/authorization-endpoint.html).

Offline signature validation không chứng minh token chưa bị revoke. Ban/suspension ứng dụng và logout/refresh ở Cognito là hai cơ chế phải phối hợp, với enforcement bound được chấp nhận ở decision gates dưới đây. Không tự thêm RPC Cognito vào mỗi message request.

## 5. Decision gates còn mở

| Gate / owner | Vấn đề và lựa chọn cần phê duyệt | Điều kiện trước implementation |
|---|---|---|
| ADR-018 / backend-platform | Go version/router/driver/migration tool/ID strategy/image pins còn Proposed. Dòng Keycloak đã được thay theo ADR-019, không đồng nghĩa cả ADR-018 Accepted | Bảng lựa chọn cụ thể được owner chấp nhận trước Go service đầu tiên |
| Identity contract / Identity + Web | **Partial:** API access-token verify + GetMe/SyncProfile landed. Still open: web session ↔ Cognito token, callbacks, NextAuth provider, token storage | Web OIDC PR; keep rejecting NextAuth JWT as API token |
| Username lifecycle / Identity | Normalization/casefold/collation, tái sử dụng handle sau deletion; partial unique index không tự quyết định policy | Chốt policy trước migration; concurrency tests và xử lý normalized collisions |
| GRACE / Subscription | FR-101 và state machine có GRACE, `subscription_status` trong Database §4 chưa có | **Closed for DDL:** `GRACE` + `grace_until` trong Subscription migrations (DR-08). Transition/expiry product policy và retry tests vẫn open |
| Role deletion / Community | **Closed:** sync TX §5.8 (`DeleteRole`) xóa ROLE overrides + grants + role rồi bump `policy_version` trong cùng transaction — không async stale grants (Community API #28) | Integration: delete role → overrides/grants = 0; `LoadAuthzSnapshot` không còn role id; outbox `role.deleted` |
| P10 revocation / Identity + Community + Messaging + Realtime | JWT còn hạn, cached policy và authz RPC trước commit có thể gặp ban giữa hai bước; sync check không tạo distributed transaction | Chốt thời điểm quyết định quyền, TTL/enforcement bound và dependency failure; test ban trong send/subscribe/reconnect |
| P01 history / Community + Messaging | Private history từ khi tạo channel hay từ lúc join | Owner chốt trước history/backfill; negative tests bảo vệ nội dung trước join theo policy được duyệt |
| P10 delivery / Messaging + Realtime | Local transport/emulator, lease/retry/DLQ, inbox/dedup retention, backlog cap và fan-out tới nhiều WS nodes | Contract delivery được review; crash sau publish trước mark, duplicate/reorder, slow consumers; không dùng competing consumers để giả định broadcast tới mọi node |

Các gate trên là backlog chưa triển khai. ADR-019 chỉ chốt provider, không đóng P01/P10 hay tự phê duyệt quyết định khác. Retention, consent, entitlement scope và cloud operations tiếp tục theo ADR register.

## 6. Validation và giới hạn bàn giao

Validation cho thay đổi tài liệu: diff/whitespace, local links, requirement table parity với baseline, đủ FR/NFR/F IDs, AP aliases 01–20 cho cả hai nguồn, candidate columns/indexes khớp và không còn hướng dẫn Keycloak như provider hiện hành. Bốn Word binaries và runtime code giữ nguyên.

Kết quả kiểm tra local ngày 2026-10-19: đủ **130 FR / 30 NFR / 45 F**, **321 dòng bảng yêu cầu** giữ nguyên; **98 entity headings** và enum catalogue giữ nguyên; hai bảng AP gốc cùng đủ 20 rows và alias tương ứng; outbox/media field-index consistency đạt; **43 local Markdown links** trong docs/README đã sửa đều tồn tại; bốn Word files so sánh SHA-256 với HEAD không đổi. `git diff --check` đạt. Phạm vi mở rộng từ bốn file ban đầu sang **16 file tài liệu/guidance** để đồng bộ quyết định Cognito-only của owner, không có runtime code.

Chưa chạy migration, SQL/EXPLAIN, benchmark, Cognito login, cloud integration tests hoặc deployment. CI hiện hữu tiếp tục áp dụng khi PR chạy trên remote; kiểm tra tài liệu không thay thế kết quả CI. Hoàn tác các amendments Markdown không cần data migration; thay provider sau khi đã triển khai sẽ cần ADR/migration plan riêng.
