# GLITCH — Community Service API Plan (query-first, index-driven)

> **Status:** PROPOSED · 2026-10-26 · Owner review required
> **Scope:** `services/community` — toàn bộ API public + internal có thể có, kèm query shape, index phục vụ, transaction boundary và phase.
> **Evidence đã đọc:** `services/community/migrations/00002–00006` (DDL thật), GLITCH_03 §02 Community & Access + §5 Indexing + §8 Access Patterns, GLITCH_02 FR-008…FR-020 / F-013…F-016, GL-ADR-002/009/010/020/026, `database/design-review.md` §5, `current-repository-map.md`, `architecture-drift.md`.
> **Trạng thái code (VERIFIED từ repo):** Community = **PARTIAL** — có schema, domain entities, GORM models; `internal/application/features/{createcommunity,evaluatepermission,redeeminvite}` **rỗng**; HTTP chỉ `/health/live`. Chưa có use case, chưa có evaluator.

---

## 0. Nguyên tắc "response cực nhanh" — áp dụng cho mọi endpoint

| # | Nguyên tắc | Lý do (I/O) |
|---|---|---|
| P1 | **Mọi hot read phải có index dẫn đường từ WHERE + ORDER BY**, đọc thẳng leaf pages, không `Sort` node | Sort trên N rows = đọc N heap tuples dù chỉ trả 50 |
| P2 | **Keyset pagination** `(sort_col, id) > ($cursor)` — cấm `OFFSET` | OFFSET 10 000 vẫn đọc 10 050 index entries |
| P3 | **Một round-trip DB / request** — dùng `pgx.Batch` (pipeline) hoặc CTE | Mỗi RTT local ~0.1–0.3 ms; 5 query tuần tự = 5 RTT |
| P4 | **Chọn cột tường minh**, không `SELECT *` (`settings jsonb`, `description text` có thể TOAST) | TOAST fetch = page reads phụ |
| P5 | **Không `COUNT(*)`** trên membership — dùng `communities.member_count` (guarded counter) | Count 50K members = scan 50K index entries |
| P6 | **Không ghi cột "nóng" lên row đọc nhiều** (xem D3, D4) | Mỗi UPDATE tạo tuple mới, clear visibility map → mất Index Only Scan, tăng WAL/vacuum |
| P7 | **Hot path đọc bằng pgx native SQL; CRUD đơn bảng dùng GORM** (GL-ADR-020) | pgx: không reflection, binary protocol, statement cache |
| P8 | **Một transaction = một API** (`pgx.Tx`) — không trộn GORM tx với pgxpool trong cùng use case | GORM tx và pgx tx là 2 connection khác nhau → không atomic |
| P9 | **Lock order cố định:** `invite → membership → communities` (community row **luôn khóa sau cùng**) | Tránh deadlock giữa join / leave / redeem / ban chạy song song |
| P10 | **Không gọi network (Identity, S3, SNS) bên trong transaction** | Giữ row lock trên `communities` ngắn nhất có thể |
| P11 | **ETag/If-None-Match** cho dữ liệu đổi hiếm (community header, channel tree, roles) | 304 = 0 byte body, vẫn 1 PK lookup để lấy version |
| P12 | **Cache chỉ sau khi có EXPLAIN + benchmark**; cache key gắn version (`policy_version`, `permission_version`), fail-closed | GLITCH_03 §5.18; ACL không bao giờ "đoán" khi cache miss/lỗi |

Mỗi index mới phải qua rubric GLITCH_03 §5.20 (query id, QPS dự kiến, EXPLAIN before/after, write amplification).

---

## 1. Index inventory — đã có trong migrations (VERIFIED)

| Table | Index / constraint | Phục vụ query |
|---|---|---|
| communities | PK(id) | get by id, mọi join |
| | `uq_communities_slug_active (slug_normalized) WHERE deleted_at IS NULL` | get by slug, slug availability |
| | `idx_communities_visibility_state_created (visibility, state, created_at DESC)` | discover public |
| community_memberships | `UNIQUE(community_id, user_id)` | **membership check (hot nhất)**, join upsert |
| | `UNIQUE(community_id, id)` | composite FK target |
| | `idx_..._user_status_joined (user_id, status, joined_at DESC)` | my communities (sidebar) |
| | `idx_..._community_status (community_id, status)` | member list / pending / count |
| community_roles | `UNIQUE(community_id, name)`, `UNIQUE(community_id, id)` | tên role không trùng, FK |
| | `idx_..._community_priority (community_id, priority DESC)` | list roles |
| membership_role_grants | `UNIQUE(membership_id, role_id)` | roles của 1 member |
| | `idx_..._role_membership (role_id, membership_id)` | members của 1 role, delete role |
| channel_categories | `idx_..._community_position (community_id, position, id)` | tree |
| channels | `UNIQUE(community_id, slug)`, `UNIQUE(community_id, id)` | slug, FK |
| | `idx_channels_community_category_position (community_id, category_id, position, id)` | tree (DB-AP-03) |
| channel_permission_overrides | `UNIQUE(channel_id, principal_type, principal_id)` | overrides của 1 channel (authz) |
| | `idx_..._community_principal (community_id, principal_type, principal_id)` | **overrides của 1 user trên toàn community** (tree filtering), delete role cleanup |
| community_invites | `UNIQUE(code_hash)` | resolve invite |
| | `idx_..._community_state_expires (community_id, state, expires_at)` | list invites |
| invite_redemptions | `UNIQUE(idempotency_key)`, `UNIQUE(invite_id, redeemer_user_id)` | dedup, audit |
| member_ban_records | `idx_..._community_user_status (community_id, user_id, status)` | ban history |
| | `uq_member_ban_records_active (community_id, user_id) WHERE status='ACTIVE'` | 1 ban active + **list active bans** |
| ownership_transfers | `uq_..._pending (community_id) WHERE state='PENDING'`, `UNIQUE(request_id)` | 1 transfer pending, idempotency |
| access_policy_audit | `(community_id, created_at DESC)`, `(resource_type, resource_id, created_at DESC)` | audit log |
| outbox_events | `idx_community_outbox_due (next_attempt_at, created_at) WHERE published_at IS NULL` | relay |

## 2. Index gaps phát hiện khi map API → query (PROPOSED, migration `00007`)

| ID | Vấn đề (evidence) | Đề xuất | Ưu tiên |
|---|---|---|---|
| IX-1 | Member list cần `ORDER BY joined_at, id` + keyset. `(community_id, status)` không có cột sort → **Sort toàn bộ 50K ACTIVE rows** để lấy 50 | **Thay** bằng `(community_id, status, joined_at, id)` — giữ nguyên left-prefix nên mọi query cũ vẫn dùng được, không tăng số index | C1 — bắt buộc |
| IX-2 | Evaluator cần role `@everyone` mỗi lần check; hiện không có ràng buộc "đúng 1 default role" | `CREATE UNIQUE INDEX uq_community_roles_default ON community_roles (community_id) WHERE is_default` — vừa là invariant vừa là lookup 1-row | C1 — bắt buộc |
| IX-3 | `UNIQUE(community_id, slug)` của channels **không partial** → channel soft-delete (`state='DELETED'`) giữ slug vĩnh viễn, tạo lại `#general` sẽ 409 | Đổi thành `UNIQUE(community_id, slug) WHERE state <> 'DELETED'` (cần quyết định D7) | C1 |
| IX-4 | "Communities tôi sở hữu" (quota tạo community, Identity deletion guard FR-017, ownership UI) không có index → seq scan | `CREATE INDEX idx_communities_owner ON communities (owner_user_id) WHERE deleted_at IS NULL` | C1 (khi CreateCommunity có quota) |
| IX-5 | Discover keyset `(created_at, id) < ($1,$2)`: index thiếu `id` tie-break → Incremental Sort; index đang phủ cả PRIVATE/ARCHIVED rows không bao giờ được query | Thay bằng partial `(created_at DESC, id DESC) WHERE visibility='PUBLIC' AND state='ACTIVE' AND deleted_at IS NULL` — nhỏ hơn, không sort | C2 — **đo trước** |
| IX-6 | Sidebar join `memberships → communities`: index `(user_id,status,joined_at)` không có `community_id` → heap fetch mỗi membership | `INCLUDE (community_id)` để Index Only Scan — **chỉ có giá trị nếu D4 được chấp nhận** (không update `last_active_at` liên tục, nếu không visibility map luôn dirty) | C2 — **đo trước** |

**Cố ý KHÔNG thêm index:** `roles(position)` (≤250 roles/community, sort in-memory rẻ hơn duy trì index), `channels(state)` (low cardinality), `membership_role_grants(community_id)`, `invites(expires_at)` toàn cục (dùng lazy expiry thay worker — xem §5.5).

```sql
-- migrations/00007_api_access_paths.sql  (PROPOSED — chưa áp dụng)
-- +goose Up
DROP INDEX community.idx_community_memberships_community_status;
CREATE INDEX idx_community_memberships_community_status_joined
    ON community.community_memberships (community_id, status, joined_at, id);

CREATE UNIQUE INDEX uq_community_roles_default
    ON community.community_roles (community_id) WHERE is_default;

ALTER TABLE community.channels DROP CONSTRAINT uq_channels_community_slug;
CREATE UNIQUE INDEX uq_channels_community_slug_live
    ON community.channels (community_id, slug) WHERE state <> 'DELETED';

CREATE INDEX idx_communities_owner
    ON community.communities (owner_user_id) WHERE deleted_at IS NULL;

-- Fillfactor để UPDATE status/version/member_count có chỗ làm HOT update trong cùng page
ALTER TABLE community.communities SET (fillfactor = 90);
ALTER TABLE community.community_memberships SET (fillfactor = 90);
-- +goose Down
-- (đảo ngược từng lệnh; khi có data production dùng CREATE INDEX CONCURRENTLY + `-- +goose NO TRANSACTION`)
```

> Lưu ý: chưa có data production → index tạo thường trong goose tx được. Khi có data thật bắt buộc `CONCURRENTLY` + file migration riêng `NO TRANSACTION` (GLITCH_03 §5.13).

---

## 3. API conventions

- **Edge path:** `api.localhost/community/...` (Traefik `community-api`, middleware `community-protected` = ForwardAuth). Service tự version `/v1`. Kiểm tra `StripPrefix` trong `middlewares.yml` khi wire route.
- **Auth:** giống Identity — gateway-auth verify Cognito access token, Community **re-verify** và từ chối header lệch; principal = `(iss, sub)` → `user_id` (xem D2).
- **Errors:** `{error, message}` như Identity. Codes: `NOT_MEMBER`, `FORBIDDEN`, `COMMUNITY_FULL`, `INVITE_INVALID`, `INVITE_EXHAUSTED`, `BANNED`, `VERSION_CONFLICT`, `HIERARCHY_VIOLATION`, `SLUG_TAKEN`.
- **Không lộ tồn tại:** private community/channel mà user không có quyền → **404**, không phải 403 (FR-019, "guessable ID never grants access").
- **Optimistic locking:** `If-Match: "<version>"` trên PATCH/DELETE/move → `412`/`409 VERSION_CONFLICT` (F-016).
- **Idempotency:** header `Idempotency-Key` (UUID) cho create community, join, redeem invite, ownership transfer.
- **Pagination:** `?limit=50&cursor=<opaque base64>` → `{items, next_cursor}`; `limit ≤ 100`.
- **Profile hydration:** Community chỉ trả `user_id`. **BFF** gọi song song Identity `ResolveBatch` (đã có) → không N+1, không cross-schema join (GL-ADR-026).
- **Hard caps (PROPOSED, D9):** 200 communities/user, 500 channels + 50 categories/community, 250 roles/community, 100 overrides/channel, 25 active invites/community. Cap giữ mọi list "nhỏ" → in-memory sort rẻ, response size bị chặn.

---

## 4. API catalog

Phase: **C1** = đủ cho Community Workspace UI · **C2** = moderation/RBAC đầy đủ · **C3** = lifecycle nâng cao.
Perm = permission bit cần (xem §6). `[owner]` = chỉ owner.

### 4.1 Communities

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 1 | `POST /v1/communities` | Tạo community + `@everyone` + owner membership + category mặc định + `#general`, `#announcements` | authenticated, quota | 1 tx pgx (§5.1); `uq slug`; `idx_communities_owner` để đếm quota | C1 |
| 2 | `GET /v1/communities/slug-availability?slug=` | Check slug realtime khi gõ | auth | `uq_communities_slug_active` — 1 index probe, có thể Index Only | C1 |
| 3 | `GET /v1/communities/{idOrSlug}` | Header: name, icon, banner, visibility, join_policy, member_count + **my membership + my base permissions** | public nếu PUBLIC, else member | PK / uq slug + `UNIQUE(community_id,user_id)` — **pgx.Batch 1 RTT**; ETag = `version` | C1 |
| 4 | `PATCH /v1/communities/{id}` | name, description, visibility, join_policy, rules | MANAGE_COMMUNITY | PK + `WHERE version=$v`; GORM OK; audit + outbox `community.updated` | C1 |
| 5 | `POST /v1/communities/{id}/assets/upload-url` | Presigned PUT icon/banner (LocalStack S3, pattern như avatar Identity) | MANAGE_COMMUNITY | không DB; finalize = PATCH #4 với object key | C1 |
| 6 | `GET /v1/me/communities` | **Sidebar** — community đang ACTIVE của tôi | auth | `idx_user_status_joined` → nested loop PK (§5.3); cap 200 → không phân trang | C1 |
| 7 | `GET /v1/communities/discover?cursor=` | Public mới nhất (Community-owned, đơn giản) | public | `idx_communities_visibility_state_created` / IX-5; keyset | C1 |
| 8 | `GET /v1/communities/{id}/preview` | Guest preview: header + **chỉ public channels** (FR-019) | public | header + tree query với base perms của `@everyone` | C2 |
| 9 | `POST /v1/communities/{id}/archive` · `/restore` | Archive (read-only) | [owner] | PK + version; bump `policy_version`; event | C3 |
| 10 | `DELETE /v1/communities/{id}` | state `DELETING` → worker async; slug được giải phóng khi `deleted_at` set | [owner] + re-auth | PK; outbox `community.deleting` (Messaging retention, Search purge) | C3 |

### 4.2 Membership & moderation

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 11 | `POST /v1/communities/{id}/join` | OPEN → ACTIVE; APPROVAL → PENDING; INVITE_ONLY → 403 | auth | tx §5.4; `UNIQUE(community_id,user_id)` upsert + guarded `member_count` | C1 |
| 12 | `POST /v1/communities/{id}/leave` | Rời (owner bị chặn, FR-017) | member | tx §5.6 | C1 |
| 13 | `GET /v1/communities/{id}/members?cursor=` | Member list theo `joined_at` | VIEW_CHANNEL (member) | **IX-1** keyset (§5.5) + roles batch `membership_id = ANY($1)` | C1 |
| 14 | `GET /v1/communities/{id}/members/{userId}` | Member card: nickname, joined_at, roles, timeout | member | `UNIQUE(community_id,user_id)` + `UNIQUE(membership_id,role_id)` — 1 batch | C1 |
| 15 | `GET /v1/communities/{id}/me/permissions?channel_id=` | Effective permissions để **UI gating** (ẩn nút) — backend vẫn recheck | member | evaluator §5.2 | C1 |
| 16 | `PATCH /v1/communities/{id}/members/@me` | Đổi nickname riêng | CHANGE_NICKNAME | PK membership + version | C2 |
| 17 | `PATCH /v1/communities/{id}/members/{userId}` | Mod: nickname, **timeout** (`muted_until`) | MANAGE_NICKNAMES / MODERATE_MEMBERS + hierarchy | uq + version; audit; event `member.timed_out` | C2 |
| 18 | `GET /v1/communities/{id}/join-requests?cursor=` | Hàng chờ duyệt | MANAGE_MEMBERS | IX-1 với `status='PENDING'` | C2 |
| 19 | `POST /v1/communities/{id}/join-requests/{userId}/approve` · `/reject` | Duyệt | MANAGE_MEMBERS | PENDING→ACTIVE + guarded `member_count` (tx giống §5.4) | C2 |
| 20 | `POST /v1/communities/{id}/members/{userId}/kick` | Kick | KICK_MEMBERS + hierarchy | tx §5.6 | C2 |
| 21 | `PUT /v1/communities/{id}/bans/{userId}` | Ban (reason, duration) — kể cả user chưa join | BAN_MEMBERS + hierarchy | tx §5.7; `uq_member_ban_records_active` chặn double ban | C2 |
| 22 | `DELETE /v1/communities/{id}/bans/{userId}` | Unban → membership `LEFT` (phải tự join lại) | BAN_MEMBERS | partial unique active → REVOKED | C2 |
| 23 | `GET /v1/communities/{id}/bans?cursor=` | Active bans | BAN_MEMBERS | `uq_member_ban_records_active` (prefix community_id) keyset theo user_id | C2 |
| 24 | `GET /v1/communities/{id}/members/{userId}/ban-history` | "Tiền án" sau unban | BAN_MEMBERS | `idx_ban_records_community_user_status` | C2 |

### 4.3 Roles

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 25 | `GET /v1/communities/{id}/roles` | List roles (≤250) | member | `idx_roles_community_priority`; ETag = `policy_version` | C1 |
| 26 | `POST /v1/communities/{id}/roles` | Tạo role (priority < actor top priority) | MANAGE_ROLES | `UNIQUE(community_id,name)`; bump `policy_version` | C2 |
| 27 | `PATCH /v1/communities/{id}/roles/{roleId}` | Đổi tên/màu/bits — không cấp bit actor không có (FR-015, F-014) | MANAGE_ROLES + hierarchy | PK + version; `is_managed` bất biến; bump `policy_version` | C2 |
| 28 | `DELETE /v1/communities/{id}/roles/{roleId}` | Xoá role + grants + overrides **đồng bộ trong 1 tx** | MANAGE_ROLES + hierarchy | §5.8 — đóng gate "Role deletion" trong design-review | C2 |
| 29 | `PATCH /v1/communities/{id}/roles/order` | Reorder bulk `[{role_id, priority, version}]` | MANAGE_ROLES | 1 tx, mỗi row `WHERE version=$v`; bất kỳ mismatch → rollback 409 | C2 |
| 30 | `PUT /v1/communities/{id}/members/{userId}/roles/{roleId}` | Gán role (tuỳ chọn `expires_at`) | MANAGE_ROLES + hierarchy | `UNIQUE(membership_id,role_id)` ON CONFLICT DO NOTHING (idempotent PUT); bump `roles_version` | C2 |
| 31 | `DELETE /v1/communities/{id}/members/{userId}/roles/{roleId}` | Gỡ role | MANAGE_ROLES + hierarchy | uq; bump `roles_version` | C2 |
| 32 | `GET /v1/communities/{id}/roles/{roleId}/members?cursor=` | Ai đang giữ role (mention @Moderator) | MANAGE_ROLES | `idx_grants_role_membership` keyset theo `membership_id` | C2 |

### 4.4 Categories & channels

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 33 | `GET /v1/communities/{id}/channels` | **Channel tree** đã lọc theo quyền của tôi | member (hoặc public preview) | §5.9 — 3 query / 1 RTT; ETag = `policy_version:roles_version` | C1 |
| 34 | `POST /v1/communities/{id}/categories` | Tạo category (position = last + 1024) | MANAGE_CHANNELS | `idx_categories_community_position` lấy max | C1 |
| 35 | `PATCH /v1/communities/{id}/categories/{catId}` | Rename / move (`before_id`/`after_id`) | MANAGE_CHANNELS | fractional position §5.10 | C1 |
| 36 | `DELETE /v1/communities/{id}/categories/{catId}` | Archive category; channels con → `category_id = NULL` | MANAGE_CHANNELS | `idx_channels_community_category_position` (community_id, category_id) | C2 |
| 37 | `POST /v1/communities/{id}/channels` | Tạo TEXT / ANNOUNCEMENT / LIVE | MANAGE_CHANNELS | uq slug (IX-3); outbox `channel.created` (Messaging tạo `channel_sequences`) | C1 |
| 38 | `GET /v1/channels/{channelId}` | Channel detail + my permissions trên channel | VIEW_CHANNEL | PK + evaluator (cùng batch) | C1 |
| 39 | `PATCH /v1/channels/{channelId}` | name, topic, slowmode, nsfw, visibility, retention_days | MANAGE_CHANNELS | PK + version; đổi visibility → bump `permission_version` | C1 |
| 40 | `POST /v1/channels/{channelId}/move` | `{category_id, before_id, after_id}` + If-Match | MANAGE_CHANNELS | §5.10 | C1 |
| 41 | `POST /v1/channels/{channelId}/archive` · `/restore` | Archive = read-only | MANAGE_CHANNELS | PK + version; event | C2 |
| 42 | `DELETE /v1/channels/{channelId}` | Soft delete `state='DELETED'`, slug được tái sử dụng (IX-3) | MANAGE_CHANNELS | outbox `channel.deleted` (Messaging retention, Search purge) | C2 |
| 43 | `GET /v1/channels/{channelId}/permission-overrides` | Xem overrides | MANAGE_ROLES | `UNIQUE(channel_id, principal_type, principal_id)` | C2 |
| 44 | `PUT /v1/channels/{channelId}/permission-overrides/{ROLE\|MEMBER}/{principalId}` | Upsert allow/deny | MANAGE_ROLES + hierarchy | ON CONFLICT trên uq; verify principal cùng community **trong tx** (không có FK đa hình); bump `channels.permission_version` | C2 |
| 45 | `DELETE /v1/channels/{channelId}/permission-overrides/{type}/{principalId}` | Xoá override | MANAGE_ROLES | uq; bump `permission_version` | C2 |

### 4.5 Invites

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 46 | `POST /v1/communities/{id}/invites` | Tạo invite `{max_uses, expires_in, channel_id, require_approval}` → trả **raw code 1 lần duy nhất** | CREATE_INVITE | 128-bit random → base62; lưu `sha256` vào `code_hash` | C1 |
| 47 | `GET /v1/communities/{id}/invites` | Active invites (metadata, không có code) | MANAGE_INVITES (hoặc creator) | `idx_invites_community_state_expires` với `state='ACTIVE' AND (expires_at IS NULL OR expires_at > now())` | C1 |
| 48 | `DELETE /v1/communities/{id}/invites/{inviteId}` | Revoke (FR-010) | MANAGE_INVITES / creator | PK + version | C1 |
| 49 | `GET /v1/invites/{code}` | **Preview** trước khi join: name, icon, member_count, require_approval | public, **rate-limited** | hash → `UNIQUE(code_hash)` → PK communities, 1 batch | C1 |
| 50 | `POST /v1/invites/{code}/redeem` | Join qua invite (Idempotency-Key) | auth | tx §5.5 (F-015) | C1 |
| 51 | `GET /v1/communities/{id}/invites/{inviteId}/redemptions?cursor=` | Forensic: ai vào bằng link nào | MANAGE_INVITES | `UNIQUE(invite_id, redeemer_user_id)` prefix | C3 |

### 4.6 Ownership & audit

| # | Method & path | Mục đích | Perm | Query / index | Phase |
|---|---|---|---|---|---|
| 52 | `POST /v1/communities/{id}/ownership-transfers` | Owner mời người nhận (re-auth: access token `auth_time` ≤ 5 phút) | [owner] | `uq_transfers_pending` chặn 2 transfer; `UNIQUE(request_id)` | C3 |
| 53 | `POST /v1/ownership-transfers/{id}/accept` | Người nhận chấp nhận (phải là ACTIVE member) | recipient | tx: transfer `WHERE state='PENDING' AND expires_at>now() AND version=$v` + `communities SET owner_user_id=to WHERE owner_user_id=from`; audit; event | C3 |
| 54 | `POST /v1/ownership-transfers/{id}/cancel` | Huỷ | [owner] | PK + version | C3 |
| 55 | `GET /v1/communities/{id}/ownership-transfers/pending` | Xem transfer đang mở | [owner] / recipient | partial unique pending — 1 probe | C3 |
| 56 | `GET /v1/communities/{id}/audit-log?resource_type=&cursor=` | Audit (FR-020) | VIEW_AUDIT_LOG | `(community_id, created_at DESC)` keyset `(created_at, id)` | C2 |

### 4.7 Internal (service-to-service, **không** route qua public router — DRIFT-15)

| # | Method & path | Consumer | Mục đích | Query | Phase |
|---|---|---|---|---|---|
| 57 | `POST /internal/v1/authz/check` | Messaging (send/read/edit), Media | `{user_id, channel_id, required:[...]}` → `{allowed, missing, community_id, policy_version, permission_version, muted_until, slowmode_seconds}` | evaluator §5.2 | C1 |
| 58 | `POST /internal/v1/authz/check-batch` | Realtime subscribe nhiều channel (≤100) | Trả allowed per channel | 1 membership + roles + **1 query overrides `channel_id = ANY($1)`** | C1 |
| 59 | `GET /internal/v1/channels/{id}` | Messaging | community_id, type, state, slowmode, retention_days, permission_version | PK | C1 |
| 60 | `GET /internal/v1/users/{userId}/memberships` | Realtime auto-subscribe, Notification | community_ids ACTIVE | `idx_user_status_joined` (Index Only nếu IX-6) | C1 |
| 61 | `GET /internal/v1/users/{userId}/owned-communities` | Identity deletion guard (FR-017) | Có community đang sở hữu? | `idx_communities_owner` (IX-4) | C2 |
| 62 | `POST /internal/v1/communities/{id}/members/check` | Notification mention fan-out | `{user_ids:[...]}` → ai là ACTIVE member | `WHERE community_id=$1 AND user_id = ANY($2)` trên `UNIQUE(community_id,user_id)` | C2 |
| 63 | `GET /internal/v1/communities/{cid}/roles/{rid}/members?limit=≤500` | Notification @role fan-out | ACTIVE member ids của role, `truncated` khi vượt trần (đọc cap+1, không COUNT) | `idx_membership_role_grants_role_membership` (role_id, membership_id) → memberships PK. IMPLEMENTED | C2 |
| 64 | `POST /internal/v1/authz/check-users` `{channel_id, user_ids[≤500], need}` | Notification (lọc người nhận) | `{community_id, items:[{user_id, allowed}]}` theo §5.2 cho từng user; thay #62 cho mention theo channel | 2 RTT: channel + mọi override (`uq_channel_permission_overrides_channel_principal` prefix), rồi 1 batch: community PK, `uq_community_memberships_community_user` với `user_id = ANY`, default role, grants. Override lọc theo principal của từng user trong Go. Có integration test đối chiếu oracle của #57. IMPLEMENTED | C2 |
| 65 | `POST /internal/v1/authz/community-check` `{user_id, community_id, need, target_user_id?}` | Subscription (billing của community), Media (kiểm duyệt voice), các check cấp community khác | `{allowed, is_owner, member_status, bits, missing, policy_version, can_moderate?}`; community không tồn tại → `allowed:false` (che sự tồn tại). `can_moderate` chỉ có khi gửi `target_user_id`: false nếu target là owner hoặc có role ≥ role cao nhất của actor (2026-12-06) | cùng loader với #64, không có channel. IMPLEMENTED | C2 |

**Settings (`communities.settings` jsonb):** `rules`, `ai` (GL-ADR-029) và `topic_keys` (tối đa 3 key trong taxonomy 49 topic, key đầu là chủ đề chính; Community giữ allowlist riêng, unit test đối chiếu catalog web). Create/PATCH nhận `topic_keys`; header, preview, discover trả về. ETag preview = `policy_version-version`. IMPLEMENTED 2026-11-27.

**Domain events (outbox, GL-ADR-011):** `community.created|updated|archived|deleting`, `member.joined|left|kicked|banned|unbanned|timed_out`, `role.created|updated|deleted`, `member.roles_changed`, `channel.created|updated|archived|deleted`, `channel.permissions_changed`, `community.policy_changed`, `community.ownership_transferred`. Payload chứa `community_id`, `aggregate_version`, `policy_version` để consumer fence cache. Relay **chưa tồn tại** (DRIFT-12) — Realtime revoke subscription phụ thuộc relay.

---

## 5. Hot paths — query chi tiết

### 5.1 Create community (1 transaction, pgx)

```
BEGIN
  INSERT communities (... member_count=1, member_limit=<snapshot>)         -- uq slug → 409 SLUG_TAKEN
  INSERT community_roles (@everyone, is_default=true, allow=DEFAULT_BITS)  -- IX-2
  INSERT community_memberships (owner, ACTIVE, joined_at=now())
  INSERT channel_categories ("Chung", position 1024)
  INSERT channels (#general TEXT 1024, #announcements ANNOUNCEMENT 2048)
  INSERT access_policy_audit, outbox_events (community.created, channel.created x2)
COMMIT
```
Owner **không** cần grant row: evaluator coi `owner_user_id` = mọi quyền. Quota: `SELECT count(*) FROM communities WHERE owner_user_id=$1 AND deleted_at IS NULL` (IX-4, ≤ vài rows). Có thể dùng `pgx.Batch` gửi cả 8 statement trong 1 RTT.

### 5.2 Permission evaluator (DB-AP-04 / ARCH-AP-03 CanUserSend) — hot nhất

**Một `pgx.Batch`, 4 query index-only-lookup, 1 RTT:**

```sql
-- Q1 membership + community (cùng batch)
SELECT m.id, m.status, m.banned_until, m.muted_until, m.roles_version,
       c.owner_user_id, c.state, c.policy_version
FROM community.community_memberships m
JOIN community.communities c ON c.id = m.community_id          -- PK
WHERE m.community_id = $1 AND m.user_id = $2;                  -- UNIQUE(community_id,user_id)

-- Q2 roles: default + granted chưa hết hạn
SELECT r.id, r.allow_bits, r.deny_bits, r.priority
FROM community.community_roles r
WHERE r.community_id = $1 AND r.is_default                     -- IX-2 (1 row)
UNION ALL
SELECT r.id, r.allow_bits, r.deny_bits, r.priority
FROM community.community_memberships m
JOIN community.membership_role_grants g ON g.membership_id = m.id   -- UNIQUE(membership_id,role_id)
JOIN community.community_roles r ON r.id = g.role_id                -- PK
WHERE m.community_id = $1 AND m.user_id = $2
  AND (g.expires_at IS NULL OR g.expires_at > now());

-- Q3 channel
SELECT id, community_id, visibility, state, channel_type, permission_version, slowmode_seconds
FROM community.channels WHERE id = $3;                          -- PK

-- Q4 overrides của channel (thường < 10 rows) — lọc principal trong Go
SELECT principal_type, principal_id, allow_bits, deny_bits
FROM community.channel_permission_overrides
WHERE channel_id = $3;                                          -- UNIQUE(channel_id,...) prefix
```

Q4 cố ý lấy **toàn bộ** overrides của channel thay vì lọc theo role ids: Q4 không phụ thuộc kết quả Q2 nên chạy chung batch được, và số override/channel bị cap (D9). Dự kiến tổng cộng ~4 index probes + vài heap pages — **phải xác nhận bằng `EXPLAIN (ANALYZE, BUFFERS)`** trên seed data, không phải số đã đo.

**Thuật toán (Go, `[2]uint64`, deterministic — FR-014/016):**
1. Không có membership / `status != ACTIVE` / banned chưa hết hạn / community `state != ACTIVE` / channel `community_id != $1` hoặc `DELETED` → **deny (fail-closed)**, trả 404 cho client.
2. `owner_user_id == user` → ALL.
3. `base = OR(allow của mọi role) &^ OR(deny của mọi role)` — deny thắng allow ở cấp role (cho phép role "Muted").
4. `ADMINISTRATOR ∈ base` → ALL (trừ khi channel DELETED).
5. Channel: `@everyone` override (`&^deny | allow`) → các role override gộp (`&^ OR(deny) | OR(allow)`) → member override (`&^deny | allow`).
6. `visibility=PRIVATE` mà không có VIEW_CHANNEL từ override → deny. `visibility=INHERIT` = base permission của community (D1).
7. `muted_until > now()` → bỏ SEND_MESSAGES, SEND_IN_THREADS, ADD_REACTIONS, START_LIVE.
8. `ANNOUNCEMENT` → SEND_MESSAGES chỉ khi có MANAGE_MESSAGES hoặc override allow tường minh.

**Cache (C2, chỉ sau benchmark):** in-process LRU (ristretto) key `acl:{cid}:{uid}:{policy_version}:{roles_version}:{channel_id}:{permission_version}`. Bài toán cần nhớ: muốn biết version thì vẫn phải đọc — nên cache chỉ có lợi khi các version được giữ trong Redis (`INCR` khi thay đổi, 1 `MGET`) hoặc được đẩy qua event. Redis lỗi → bỏ cache, đọc DB; **không bao giờ allow theo cache cũ** (F-011, F-013). Enforcement bound của ban = TTL cache + độ trễ của relay (gate P10).

### 5.3 My communities (sidebar, DB-AP-02)

```sql
SELECT c.id, c.slug, c.name, c.icon_object_key, c.member_count, m.joined_at, m.nickname
FROM community.community_memberships m
JOIN community.communities c ON c.id = m.community_id      -- PK nested loop
WHERE m.user_id = $1 AND m.status = 'ACTIVE' AND c.state = 'ACTIVE'
ORDER BY m.joined_at DESC
LIMIT 200;                                                -- cap D9, không cần cursor
```
Plan mong đợi: Index Scan `idx_user_status_joined` → Nested Loop → Index Scan `communities_pkey`. Không Sort node. Unread badge **không** lấy ở đây — BFF ghép từ Messaging (`channel_sequences.last_seq` so với `read_cursors`).

### 5.4 Join (OPEN/APPROVAL) — F-015-safe, không cần `SELECT FOR UPDATE` riêng

```sql
BEGIN;
-- 1. membership upsert (khóa row membership)
INSERT INTO community.community_memberships (id, community_id, user_id, status, joined_at)
VALUES ($id, $cid, $uid, $status /* ACTIVE | PENDING */, CASE WHEN $status='ACTIVE' THEN now() END)
ON CONFLICT (community_id, user_id) DO UPDATE
   SET status = EXCLUDED.status, joined_at = EXCLUDED.joined_at, left_at = NULL,
       banned_until = NULL, version = community_memberships.version + 1, updated_at = now()
 WHERE community_memberships.status IN ('LEFT','KICKED','INVITED')
    OR (community_memberships.status = 'BANNED'
        AND community_memberships.banned_until IS NOT NULL
        AND community_memberships.banned_until <= now())
RETURNING id;
-- 0 rows → đã ACTIVE (200 idempotent) / PENDING (202) / BANNED (403): đọc status rồi ROLLBACK

-- 2. guarded counter (khóa community row — luôn sau cùng, P9)
UPDATE community.communities
   SET member_count = member_count + 1
 WHERE id = $cid AND state = 'ACTIVE'
   AND (member_limit IS NULL OR member_count < member_limit)
RETURNING member_count;
-- 0 rows → ROLLBACK, 409 COMMUNITY_FULL (CHECK constraint là lưới an toàn thứ hai)

-- 3. outbox member.joined
COMMIT;
```
Một atomic conditional UPDATE thay cho cặp `SELECT … FOR UPDATE` rồi `UPDATE`: cùng khóa row đó nhưng bớt được 1 statement và 1 RTT. PENDING thì bỏ bước 2.

### 5.5 Redeem invite (F-015) + lazy expiry

```
(ngoài tx) hash(code) → SELECT id, community_id, require_approval, channel_id FROM community_invites WHERE code_hash=$1  -- reject sớm
(ngoài tx) đã ACTIVE member? → trả 200 luôn, không tốn lượt
BEGIN
  1. INSERT invite_redemptions (invite_id, redeemer, idempotency_key, 'ACCEPTED')
       ON CONFLICT DO NOTHING RETURNING id        -- trùng → trả kết quả cũ (same user / retry)
  2. UPDATE community_invites SET used_count = used_count + 1
       WHERE id=$1 AND state='ACTIVE'
         AND (expires_at IS NULL OR expires_at > now())
         AND (max_uses IS NULL OR used_count < max_uses)
       RETURNING id                               -- 0 rows → 410 INVITE_EXHAUSTED/expired
  3. membership upsert (§5.4 bước 1)              -- PENDING nếu require_approval
  4. guarded member_count (§5.4 bước 2)           -- chỉ khi ACTIVE
  5. outbox member.joined {via_invite_id}
COMMIT
```
**Lazy expiry:** điều kiện `expires_at > now()` có sẵn trong mọi query → không cần worker quét `EXPIRED`, cũng không cần index toàn cục trên `expires_at`. Trạng thái `EXPIRED` chỉ là dữ liệu hiển thị, ghi lazily khi admin xem danh sách.

**Member list (IX-1):**
```sql
SELECT id, user_id, nickname, joined_at, muted_until
FROM community.community_memberships
WHERE community_id = $1 AND status = 'ACTIVE'
  AND (joined_at, id) > ($2, $3)
ORDER BY joined_at, id
LIMIT 50;
-- + batch: SELECT membership_id, role_id FROM membership_role_grants WHERE membership_id = ANY($ids)
```
Sắp theo tên **không làm được** trong Community vì display name thuộc Identity (xem D5b).

### 5.6 Leave / Kick

```
BEGIN
  SELECT status, id FROM community_memberships WHERE community_id=$1 AND user_id=$2 FOR UPDATE
  (kick) hierarchy: actor top priority > target top priority; target != owner
  UPDATE community_memberships SET status='LEFT'|'KICKED', left_at=now(), roles_version=roles_version+1, version=version+1
  DELETE FROM membership_role_grants WHERE membership_id=$mid      -- UNIQUE(membership_id,role_id) prefix
  UPDATE communities SET member_count = member_count - 1 WHERE id=$1   -- sau cùng
  audit (kick) + outbox member.left|kicked
COMMIT
```
Grants bị xoá khi rời → join lại sẽ không "hồi sinh" role cũ (privilege hygiene).

### 5.7 Ban

Giống §5.6, khác ở chỗ: upsert membership `BANNED` (kể cả user chưa từng join), `INSERT member_ban_records(ACTIVE)` (partial unique chặn double ban → 409), chỉ giảm `member_count` khi trạng thái trước đó là ACTIVE. Event `member.banned` → Realtime đóng subscription, Messaging bỏ cache. Temp ban hết hạn: lazy — join check `banned_until <= now()` (§5.4); record chuyển `EXPIRED` lazily.

### 5.8 Delete role — đồng bộ, đóng design-review gate

```
BEGIN
  SELECT priority, is_managed, is_default FROM community_roles WHERE id=$r AND community_id=$c FOR UPDATE
  guard: !is_default, !is_managed, actor top priority > priority
  DELETE FROM channel_permission_overrides WHERE community_id=$c AND principal_type='ROLE' AND principal_id=$r  -- idx community_principal
  DELETE FROM membership_role_grants WHERE role_id=$r                                                          -- idx role_membership
  DELETE FROM community_roles WHERE id=$r
  UPDATE communities SET policy_version = policy_version + 1 WHERE id=$c
  audit + outbox role.deleted {policy_version}
COMMIT
```
Bump **`policy_version`** của community thay vì `roles_version` của từng member → không phải UPDATE 50K memberships. Evaluator đọc trong cùng snapshot nên không bao giờ thấy trạng thái nửa vời. Role rất lớn (≥ 50K grants) → DELETE nặng nhưng hiếm, vẫn chấp nhận được; đo khi seed.

### 5.9 Channel tree (DB-AP-03)

```sql
-- pgx.Batch, 1 RTT
SELECT id, name, position FROM community.channel_categories
 WHERE community_id = $1 AND state = 'ACTIVE' ORDER BY position, id;          -- idx_categories_community_position

SELECT id, category_id, name, slug, channel_type, visibility, topic, position,
       slowmode_seconds, nsfw, state, permission_version
  FROM community.channels
 WHERE community_id = $1 AND state <> 'DELETED'
 ORDER BY category_id, position, id;                                           -- idx_channels_community_category_position

SELECT channel_id, principal_type, principal_id, allow_bits, deny_bits
  FROM community.channel_permission_overrides
 WHERE community_id = $1 AND principal_type = 'ROLE' AND principal_id = ANY($role_ids)
UNION ALL
SELECT channel_id, principal_type, principal_id, allow_bits, deny_bits
  FROM community.channel_permission_overrides
 WHERE community_id = $1 AND principal_type = 'MEMBER' AND principal_id = $membership_id;  -- idx community_principal
```
`$role_ids` lấy từ evaluator Q1/Q2 → hai bước, mỗi bước 1 batch. Ghép tree và lọc VIEW_CHANNEL trong Go (≤ 500 channels). Không trả channel bị ẩn (FR-019).

**Cache C2:** phần *cấu trúc* tree giống nhau với mọi member → cache theo `ctree:{cid}:v{policy_version}` (1 lần đọc DB cho mỗi version, dù 50K member cùng mở). Chỉ lọc theo user là làm riêng. Đây là cache có tỉ lệ lợi ích/rủi ro tốt nhất của service. Quy ước: **mọi thay đổi cấu trúc channel/category đều bump `policy_version`** — chấp nhận việc ACL cache bị invalidate theo (sự kiện hiếm).

### 5.10 Reorder (fractional position, F-016)

Client gửi `before_id` / `after_id`, **không gửi số position** (server là authority). Server đọc position của 2 neighbor (PK) → `new = (a+b)/2` → `UPDATE … WHERE id=$1 AND version=$v`. Nếu `b - a < 0.000002` (hết độ chính xác của `numeric(18,6)`, khoảng 20 lần chèn liên tiếp vào cùng một khe) → rebalance category đó trong cùng tx (đánh số lại bước 1024, ≤ 500 rows). Bump `policy_version` (tree ETag).

---

## 6. Permission bits v1 (PROPOSED — constants trong `internal/domain/role`)

| Bit | Name | `@everyone` default |
|---|---|---|
| 0 | VIEW_CHANNEL | ✓ |
| 1 | READ_HISTORY | ✓ |
| 2 | SEND_MESSAGES | ✓ |
| 3 | SEND_IN_THREADS | ✓ |
| 4 | CREATE_THREADS | ✓ |
| 5 | ADD_REACTIONS | ✓ |
| 6 | ATTACH_FILES | ✓ |
| 7 | EMBED_LINKS | ✓ |
| 8 | MENTION_EVERYONE | |
| 9 | MANAGE_MESSAGES (delete/pin của người khác) | |
| 10 | MANAGE_THREADS | |
| 11 | CREATE_INVITE | ✓ |
| 12 | MANAGE_INVITES | |
| 13 | CHANGE_NICKNAME | ✓ |
| 14 | MANAGE_NICKNAMES | |
| 15 | MODERATE_MEMBERS (timeout) | |
| 16 | KICK_MEMBERS | |
| 17 | BAN_MEMBERS | |
| 18 | MANAGE_MEMBERS (approve join) | |
| 19 | MANAGE_CHANNELS | |
| 20 | MANAGE_ROLES | |
| 21 | MANAGE_COMMUNITY | |
| 22 | VIEW_AUDIT_LOG | |
| 23 | START_LIVE | |
| 24 | ADMINISTRATOR | |
| 25–127 | reserved | |

Quy tắc chống leo thang đặc quyền (FR-015, F-014): actor chỉ được grant/sửa role có `priority < actor_top_priority` **và** chỉ được bật những bit actor đang có. Owner được miễn trừ. Test bảng chân trị bắt buộc.

---

## 7. Quyết định cần owner chốt (không tự chốt)

| ID | Câu hỏi | Đề xuất của mình | Ảnh hưởng nếu không chốt |
|---|---|---|---|
| D1 | Doc nói `INHERIT` kế thừa "từ category hoặc server", nhưng **không có bảng category overrides** | `INHERIT` = base permission của community; không làm category permission sync ở v1 | Evaluator không deterministic |
| D2 | Mỗi request cần map `(iss, sub)` → `user_id`; gọi Identity mỗi request = thêm 1 hop trên hot path | Mapping bất biến → cache in-process TTL dài + singleflight qua Identity internal; trạng thái suspend lấy từ event `user.suspended` (cần relay), tạm thời gọi `GetUserStatus` cache 30–60s = enforcement bound | Hoặc chậm, hoặc user bị suspend vẫn thao tác được |
| D3 | `channels.message_count` / `last_message_id` mà Messaging cập nhật theo từng message → write-hot row nằm trong service khác | **Không cập nhật theo message.** Last message / unread do BFF lấy từ Messaging. Giữ cột cho projection debounce sau này hoặc drop | WAL/vacuum trên bảng authz, coupling ghi xuyên service |
| D4 | `memberships.last_active_at` / `last_read_at` nếu ghi theo mỗi hoạt động sẽ làm bẩn visibility map của bảng hot nhất | Read state thuộc `messaging.read_cursors`; `last_active_at` throttle ≥ 15 phút hoặc bỏ | Mất Index Only Scan (IX-6), bloat |
| D5 | Discovery theo interests (Home): topics thuộc context 07 Discovery, chưa có service | C1: discover = "public mới nhất". C3: hoặc thêm `topic_keys text[]` (≤5, lấy từ `identity.topic_catalog`) + GIN partial cho public/active trong Community, **hoặc** chờ Discovery projection | Home chưa match được interests |
| D5b | Search/sort member theo tên (tên nằm ở Identity) | v1: list theo `joined_at`. Sau: denormalize `display_name_snapshot` qua event `user.profile_updated` + `pg_trgm`, hoặc Search projection | Không có member search |
| D6 | Chỉ lưu `code_hash` → admin **không xem lại được code** sau khi tạo | Chấp nhận (FR-010 leak-safe): chỉ hiện code 1 lần + lưu `code_prefix` 4 ký tự để nhận diện | UX "copy lại link" |
| D7 | Slug channel tái sử dụng sau soft delete | Partial unique (IX-3) | 409 khi tạo lại `#general` |
| D8 | Gate P01: channel private đọc history từ lúc tạo hay từ lúc join | Owner chốt trước Messaging history | — |
| D9 | Hard caps (§3) | Dùng giá trị đề xuất, enforce ở application + test | List không bị chặn → response/latency không ổn định |

---

## 8. Roadmap triển khai (vertical slices)

**C1 — Workspace UI chạy được** (thứ tự build):
1. Migration `00007` (IX-1…IX-4) + permission bits + evaluator thuần Go (unit test bảng chân trị).
2. Auth middleware (copy pattern Identity) + principal resolution (D2).
3. #1, #2, #3, #6 → sidebar + header.
4. #33, #34, #35, #37, #38, #39, #40 → tree + CRUD channel.
5. #11, #12, #13, #14, #15 → membership.
6. #46–#50 → invites.
7. #57–#60 internal authz → mở đường cho Messaging.

**C2:** roles/grants/overrides (#25–#32, #43–#45), moderation (#16–#24), audit (#56), preview (#8), IX-5/IX-6 sau khi đo, cache tree + ACL.
**C3:** ownership transfer, archive/delete lifecycle, discovery topics, member search, redemptions forensic.

## 9. Definition of done cho mỗi endpoint

- Integration test trên `postgres` (không được SKIP — DRIFT-16) + unit test domain.
- **Concurrency tests bắt buộc:** F-015 (50 concurrent redeem vào slot cuối), join khi gần `member_limit`, F-016 (reorder song song → 1 thắng, 1 nhận 409), F-014 (tự nâng quyền bị chặn), F-013 (ban trong lúc đang check quyền), delete role song song với check quyền.
- `EXPLAIN (ANALYZE, BUFFERS)` cho mọi hot query trên seed: 10K communities, 1 community 50K members, 1 user 200 memberships, 500 channels, 250 roles. Ghi lại plan node, `shared hit/read` và p95 vào PR. **Cấm Seq Scan / Sort node** trên §5.2, §5.3, §5.5, §5.9.
- Mọi lệnh thay đổi quyền ghi `access_policy_audit` + `outbox_events` **trong cùng tx**.
- Cập nhật `current-repository-map.md` (Community PARTIAL → IMPLEMENTED theo từng route group).
