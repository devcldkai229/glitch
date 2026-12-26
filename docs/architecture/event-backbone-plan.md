# GLITCH — Event backbone & cross-service prerequisites (P0)

> **Status:** PROPOSED · 2026-11-02 · Owner review required
> **Vì sao có file này:** Messaging, Realtime, Notification, Subscription đều phụ thuộc 3 thứ **chưa tồn tại** trong repo. Làm API của 4 module trước 3 thứ này thì sẽ ra "API chạy được nhưng không có gì đến tay người dùng".
> **Evidence (VERIFIED tại `963cdfd`, 2026-11-02):**
> - `services/{community,messaging,notification}/cmd/outbox-relay/` — thư mục **rỗng** (0 file Go). `subscription` không có thư mục này.
> - Community mux: **không có route `/internal/...`** (audit `community-api-audit-1-56.md`: "Internal #57–62: MISSING").
> - Không service nào import Redis client (`grep redis services/**/*.go` = 0).
> - Traefik `realtime-ws` dùng chain `realtime-protected` → `glitch-auth` (ForwardAuth Bearer). Browser `WebSocket` **không gắn được `Authorization` header**.
> - Terraform `live/local`: 1 SNS topic `glitch-local-domain-events`, 4 queue `glitch-local-{realtime,search,moderation,notification}` + DLQ.

---

## 1. Bức tranh tổng thể

```mermaid
flowchart LR
  subgraph Write side
    C[Community] -->|tx: row + outbox| CO[(community.outbox_events)]
    M[Messaging] -->|tx: row + outbox| MO[(messaging.outbox_events)]
  end
  CO --> CR[community relay]
  MO --> MR[messaging relay]
  CR -->|PUBLISH rt:*| RD[(Redis Pub/Sub)]
  MR -->|PUBLISH rt:*| RD
  CR -->|PublishBatch| SNS[(SNS domain-events)]
  MR -->|PublishBatch| SNS
  SNS -->|filter policy| QN[[SQS notification]]
  SNS -->|filter policy| QS[[SQS search / moderation - later]]
  RD --> RT1[Realtime node 1]
  RD --> RT2[Realtime node N]
  QN --> N[Notification worker]
  N -->|PUBLISH rt:user:*| RD
  RT1 -->|WS| B[Browser]
  B -->|gap → HTTP backfill| M
```

**Hai đường, hai mục đích — không trộn:**

| Đường | Dùng cho | Đảm bảo | Vì sao |
|---|---|---|---|
| **Redis Pub/Sub** (`rt:ch:{channel_id}`, `rt:user:{user_id}`, `rt:comm:{community_id}`) | Fan-out realtime tới **mọi** Realtime node | Best-effort, mất thì client tự backfill bằng `channel_seq` | SQS là **competing consumers** → 1 message chỉ tới 1 node, không broadcast được (design-review gate P10 đã cảnh báo). Pub/Sub broadcast tới mọi node, latency ~ms |
| **SNS → SQS** | Side effect bền: Notification, Search, Moderation | At-least-once, retry, DLQ, consumer idempotent | Cần durable + redrive; latency vài trăm ms chấp nhận được |

**Hệ quả:** queue `glitch-local-realtime` **không cần** cho message fan-out. Đề xuất giữ nguyên (không đổi Terraform) nhưng không dùng ở v1 — xem D-B2.

---

## 2. Outbox relay (một binary mỗi service, `cmd/outbox-relay`)

### 2.1 Thuật toán

```sql
-- claim batch (1 relay instance/service ở v1 → giữ thứ tự theo created_at)
BEGIN;
SELECT event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
       schema_version, occurred_at, payload, headers, traceparent
  FROM <schema>.outbox_events
 WHERE published_at IS NULL AND next_attempt_at <= now()
 ORDER BY next_attempt_at
 LIMIT 100
 FOR UPDATE SKIP LOCKED;
-- publish: Redis PUBLISH (nếu event realtime) + SNS PublishBatch (10 msg/call)
UPDATE <schema>.outbox_events SET published_at = now(), attempts = attempts + 1
 WHERE event_id = ANY($ok_ids);
UPDATE <schema>.outbox_events
   SET attempts = attempts + 1,
       next_attempt_at = now() + least(interval '5 min', interval '1 s' * 2 ^ least(attempts, 8)),
       failure_code = $code
 WHERE event_id = ANY($failed_ids);
COMMIT;
```

**Thay đổi schema nhỏ, quan trọng (migration mỗi service, PROPOSED):**

```sql
-- next_attempt_at luôn có giá trị → query khớp đúng thứ tự index idx_<svc>_outbox_due (next_attempt_at, created_at)
UPDATE <schema>.outbox_events SET next_attempt_at = created_at WHERE next_attempt_at IS NULL;
ALTER TABLE <schema>.outbox_events ALTER COLUMN next_attempt_at SET DEFAULT now(),
                                   ALTER COLUMN next_attempt_at SET NOT NULL;
```
Hiện tại `next_attempt_at` nullable → query phải viết `(next_attempt_at IS NULL OR next_attempt_at <= now()) ORDER BY created_at` → planner không đọc thẳng theo index order, phải sort. Với NOT NULL + DEFAULT now(): **Index Scan theo đúng thứ tự, dừng sau 100 rows**.

### 2.2 Latency: LISTEN/NOTIFY thay vì poll dày

- Use case ghi outbox thì gọi thêm `SELECT pg_notify('<schema>_outbox', '')` **trong cùng transaction**. PostgreSQL chỉ phát notify khi COMMIT, rollback thì không phát.
- Relay giữ 1 connection riêng để `LISTEN`. Khi có notify thì claim ngay; nếu không có notify thì vẫn poll mỗi 500ms để chắc chắn không sót event.
- Ước lượng: commit → relay → Redis → node → socket chỉ tốn vài ms đến chục ms. Đây là con số **cần đo**, chưa phải số đã có. Nếu đúng như vậy thì đáp ứng được NFR-07 (99% tin nhắn tới client trong vòng dưới 1 giây).

### 2.3 Thứ tự & nhân bản

- v1 chạy **1 relay instance mỗi service**. Thứ tự event giữ theo `next_attempt_at`, tức gần đúng commit order. Nếu có reorder thì client đã xử lý được qua cơ chế buffer + gap fetch (FR-045, F-019).
- Khi cần scale: chia theo `hashtext(aggregate_id) % N` với advisory lock cho mỗi shard. Việc này **chỉ làm khi có số đo** cho thấy 1 relay không theo kịp.

### 2.4 Dọn dẹp

`DELETE … WHERE event_id IN (SELECT event_id FROM outbox_events WHERE published_at < now() - interval '24 hours' LIMIT 5000)`, chạy mỗi phút.
Nhưng index `idx_outbox_due` là partial `WHERE published_at IS NULL`, nên query dọn dẹp này không dùng được nó. Đề xuất **BRIN `(created_at)`** cho bảng outbox: bảng append-only, `created_at` tăng tương quan với thứ tự ghi nên BRIN chỉ tốn vài page. Không thêm B-tree.

### 2.5 Envelope (SNS message + Redis payload)

```json
{
  "event_id": "uuidv7", "event_type": "message.created", "schema_version": 1,
  "aggregate_type": "message", "aggregate_id": "…", "aggregate_version": 1,
  "community_id": "…", "channel_id": "…", "occurred_at": "RFC3339",
  "traceparent": "00-…", "payload": { }
}
```
SNS `MessageAttributes`: `event_type`, `community_id`. SQS subscription dùng **filter policy theo `event_type`**, để Notification không phải nhận reaction/typing.

### 2.6 Code sharing (cần owner quyết — D-B1)

Relay khoảng 250 dòng, sẽ có ở **4 service** (community, messaging, notification, subscription). Có 2 cách:

| Phương án | Trade-off |
|---|---|
| **A. `libs/go/outbox` (module infra thuần, không chứa domain) + `replace` trong go.mod** ← đề xuất | Viết 1 lần, test 1 lần. Cần ADR mới vì GL-ADR-003 cấm shared module *business*; module này là infra nên không vi phạm tinh thần ADR, nhưng phải ghi rõ |
| B. Copy vào `internal/relay` của từng service | Không cần ADR, nhưng 4 bản sẽ lệch nhau theo thời gian |

---

## 3. Community internal authz (#57–#62) — **chặn Messaging/Realtime**

Evaluator đã có sẵn (`domain/role/effective.go`, port `LoadAuthzSnapshot`). Việc cần làm chỉ là expose qua HTTP internal.

| # | Route | Consumer | Request → Response |
|---|---|---|---|
| 57 | `POST /internal/v1/authz/check` | Messaging (send/read/edit/react), Notification | `{user_id, channel_id, need:["SEND_MESSAGES"]}` → `{allowed, bits:"<hex128>", community_id, channel_type, channel_state, slowmode_seconds, muted_until, policy_version, permission_version, roles_version, ttl_ms}` |
| 58 | `POST /internal/v1/authz/check-batch` | Realtime subscribe (≤100 channel), Notification fan-out | `{user_id, channel_ids:[…]}` → `{items:[{channel_id, allowed, bits, …}]}`. Load membership + roles **1 lần**, overrides bằng `channel_id = ANY($1)` |
| 59 | `GET /internal/v1/channels/{id}` | Messaging | `{community_id, channel_type, state, slowmode_seconds, retention_days}` |
| 60 | `GET /internal/v1/users/{id}/memberships` | Realtime (auto-subscribe `rt:comm:*`) | `[community_id]` ACTIVE |
| 61 | `GET /internal/v1/users/{id}/owned-communities` | Identity deletion guard | `idx_communities_owner` |
| 62 | `POST /internal/v1/communities/{id}/members/check` | Notification (mention) | `{user_ids}` → ACTIVE subset |
| 63 *(mới)* | `GET /internal/v1/roles/{roleId}/members?limit=500` | Notification (@role) | `idx_membership_role_grants_role_membership` |
| 64 *(mới)* | `POST /internal/v1/authz/check-users` | Notification (lọc người nhận mention) | `{channel_id, user_ids[≤500], need}` → các user được phép. `UNIQUE(community_id,user_id)` với `user_id = ANY` + grants `membership_id = ANY` + overrides của channel, 1 batch |
| Identity *(mới)* | `POST /internal/users/blocks/check` | Notification (FR-005) | `{actor_id, user_ids}` → các user đã block actor. Dùng `uq_user_blocks (blocker_user_id, blocked_user_id)` với `blocker_user_id = ANY`, không cần index mới |

**Quy tắc:**

- Xác thực bằng header `X-Glitch-Internal-Key`, giống pattern Identity. Route `/internal` **không được đưa lên public router của Traefik** (DRIFT-15).
- Mỗi lần check ở phía Community là 1 `pgx.Batch` gồm Q1–Q4, tức 1 RTT xuống DB.

**Cache phía consumer** (Messaging, Realtime), copy pattern từ `identityclient/resolver.go` (singleflight + TTL):

- Key cache: `(user_id, channel_id)`. TTL lấy theo `ttl_ms` do Community trả về, mặc định **5s**. Như vậy enforcement bound cho F-013 (ban/kick) là **≤ 5s + độ trễ event**.
- Khi có event `member.banned|kicked|left`, `member.roles_changed`, `channel.permissions_changed`, `community.policy_changed` đi qua Redis `rt:comm:{cid}` thì xoá cache của community đó ngay, không đợi hết TTL.
- Community không gọi được (timeout, lỗi 5xx): **fail-closed** cho thao tác ghi. Thao tác đọc được dùng tiếp entry còn hạn; không có entry thì trả 503.

---

## 4. WebSocket auth — vấn đề với route hiện tại

Route `/realtime/ws` hiện chạy qua ForwardAuth, mà ForwardAuth đòi `Authorization: Bearer`. Browser API `new WebSocket(url)` **không cho set header** nên route này sẽ không bao giờ connect được từ web.

**Đề xuất (chuẩn ticket):**

1. Client gọi `POST /realtime/v1/tickets` qua HTTP kèm Bearer. Route này vẫn đi qua ForwardAuth như bình thường.
2. Realtime trả về `ticket`: 32 byte random, lưu ở Redis `rt:ticket:{sha256}` với giá trị `{user_id, exp_of_access_token}`, TTL 30s, dùng 1 lần (`GETDEL`).
3. Client mở `wss://api.localhost/realtime/ws?ticket=…`.
4. Route Traefik `/realtime/ws` dùng chain **không có `glitch-auth`**. Realtime tự kiểm tra ticket. Bỏ luôn `glitch-compress` khỏi route WS: nén ở tầng HTTP vô nghĩa với WebSocket, và FR-046 yêu cầu chỉ bật nén WS khi đã có benchmark.
5. Ticket hết hạn rất nhanh và chỉ dùng được 1 lần, nên kể cả khi URL bị ghi vào access log thì cũng không dùng lại được.

---

## 5. Redis — lần đầu đưa vào code

Chỉ dùng cho dữ liệu **ephemeral**. Redis sập thì realtime và presence suy giảm, nhưng chat vẫn gửi được (F-011).

| Key / channel | Owner | TTL | Dùng cho |
|---|---|---|---|
| `rt:ch:{channel_id}` (pub/sub) | relay Messaging/Community | — | message/reaction/thread/typing events |
| `rt:comm:{community_id}` (pub/sub) | relay Community | — | membership/ACL/channel tree changes |
| `rt:user:{user_id}` (pub/sub) | Notification, Messaging | — | notification mới, read-sync multi-device |
| `rt:ticket:{hash}` | Realtime | 30s | WS ticket |
| `pres:u:{user_id}` | Realtime | 75s | presence (heartbeat 30s) |
| `slow:{channel_id}:{user_id}` | Messaging | = slowmode | slowmode `SET NX EX` |
| `rl:send:{user_id}` | Messaging | 10s | rate limit gửi tin |

Client: `github.com/redis/go-redis/v9`. Pub/Sub dùng 1 connection subscribe riêng cho mỗi node.

---

## 6. Event catalog v1 (các event thật sự cần)

| Event | Producer | Redis | SNS → consumer |
|---|---|---|---|
| `message.created` (kèm mentions, reply_to_author) | Messaging | `rt:ch` | Notification |
| `message.edited` / `message.deleted` | Messaging | `rt:ch` | (Search, sau này) |
| `reaction.changed` (emoji, count) | Messaging | `rt:ch` | — |
| `thread.created` / `thread.updated` | Messaging | `rt:ch` | Notification (reply) |
| `message.pinned` / `unpinned` | Messaging | `rt:ch` | — |
| `read_cursor.advanced` | Messaging | `rt:user` | — (sync giữa các thiết bị) |
| `typing` | Realtime (không qua DB) | `rt:ch` | — |
| `member.joined/left/kicked/banned`, `member.roles_changed` | Community | `rt:comm` | Notification (kicked/banned; `member.joined` có `status=PENDING` là yêu cầu tham gia, kèm `approver_user_ids` = owner + người có `MANAGE_MEMBERS`, tối đa 25, Notification tạo SYSTEM `member.join_requested` cho từng người duyệt — IMPLEMENTED 2026-11-27) |
| `channel.created/updated/archived/deleted`, `channel.permissions_changed`, `community.policy_changed` | Community | `rt:comm` | — |
| `community.ownership_transfer_requested` | Community | — | Notification |
| `notification.created` | Notification | `rt:user` | — |
| `entitlement.changed` | Subscription | `rt:comm`/`rt:user` | Community (member_limit), sau này |

**Trong code Community hiện tại thiếu** `member.left|kicked|banned|unbanned`, `member.roles_changed`, `role.*`, `community.policy_changed`. Code đã phát `channel.*`, `community.*` và `member.joined`. Phải bổ sung các event còn thiếu thì Realtime mới thu hồi được subscription khi user bị ban hay kick.

---

## 7. Quyết định cần owner chốt

| ID | Câu hỏi | Đề xuất |
|---|---|---|
| D-B1 | Shared `libs/go/outbox` hay copy | Shared lib + ADR-027 |
| D-B2 | Queue `glitch-local-realtime` | Không dùng ở v1, giữ nguyên để không phải apply lại Terraform. Xoá sau khi có ADR |
| D-B3 | Enforcement bound của ban/kick (gate P10) | ≤ 5s (TTL cache authz) + độ trễ event; định nghĩa thành SLO và đưa vào test F-013 |
| D-B4 | WS ticket thay cho ForwardAuth trên `/realtime/ws` | Đồng ý; cần sửa `routes.yml` và `middlewares.yml` |

## 8. Thứ tự làm (P0 → trước mọi module)

1. Migration outbox: `next_attempt_at NOT NULL DEFAULT now()` và BRIN `created_at` cho 4 schema.
2. `libs/go/outbox` (hoặc copy theo D-B1), gồm relay, LISTEN/NOTIFY, publisher SNS và Redis.
3. Community: route internal #57–#60 và bổ sung các event `member.*`, `role.*`, `policy_changed`.
4. Redis client và config dùng chung (`REDIS_URL`).
5. Test: F-004 (relay crash giữa lúc publish → event vẫn được gửi lại), F-005 (SQS giao trùng → chỉ có 1 side effect), F-006 (poison event → vào DLQ, không chặn các event khác).
