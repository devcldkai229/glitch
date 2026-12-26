# GLITCH — Realtime Service Plan (WebSocket gateway, stateless)

> **Status:** PROPOSED · 2026-11-02 · Owner review required
> **Scope:** `services/realtime` (:8084, edge `api.localhost/realtime`): WS connection, subscribe ACL, fan-out, typing, presence.
> **Evidence:** GLITCH_02 FR-035…FR-046, NFR-07/08, F-009…F-011, F-013, F-019; `service-boundaries.md` ("Realtime không phải bounded context nghiệp vụ"); `system-overview.md` §4.3; `deploy/gateway/dynamic/{routes,middlewares}.yml`.
> **Trạng thái code (VERIFIED `963cdfd`):** SCAFFOLD, mới có `/health/live`. Không có `migrations/` (schema `realtime` do init SQL tạo nhưng đang rỗng). Không có Redis client. Route WS hiện bị chặn bởi ForwardAuth (xem event-backbone §4).
> **Phụ thuộc:** [event-backbone-plan.md](event-backbone-plan.md) §2 (relay publish Redis), §3 (#58, #60), §4 (ticket), §5 (Redis).

---

## 0. Nguyên tắc

| # | Nguyên tắc | Lý do |
|---|---|---|
| R1 | **Không có PostgreSQL.** Realtime không giữ state bền nào | Connection và presence là trạng thái tạm. Message là của Messaging. Nếu có DB, mỗi lần connect hay heartbeat sẽ thành một lần ghi, tức hàng chục nghìn lần ghi mỗi giây chỉ để lưu trạng thái tạm |
| R2 | **Push là best-effort; nguồn sự thật là `channel_seq` + backfill HTTP** | GL-ADR-009, FR-040: không cần push hoàn hảo |
| R3 | **Mỗi connection có hàng đợi gửi giới hạn**; nếu tràn thì gửi `resync` rồi đóng | FR-041, F-010: 10K socket chậm không được làm gateway OOM |
| R4 | **Mọi subscribe đều phải qua ACL** (Community #58), và recheck mỗi khi ACL thay đổi | FR-036, FR-044 |
| R5 | **Mỗi node chỉ subscribe Redis channel mà node đó có client cần** | Tránh việc N node đều nhận toàn bộ traffic |

---

## 1. Kiến trúc trong 1 node

```mermaid
flowchart LR
  subgraph Node["Realtime node (Go)"]
    H[HTTP: /v1/tickets, /ws] --> CM[Conn manager]
    CM -->|"per conn: reader + writer goroutine, send queue 256"| C1((conn))
    CM --> SR[Subscription registry<br/>channel_id → set conn]
    SR -->|first local sub / last unsub| PS[Redis SUBSCRIBE / UNSUBSCRIBE]
    PS -->|message| FO[Fan-out: encode 1 lần<br/>→ enqueue tới N conn]
    FO --> C1
    AZ[Authz client + cache 5s] --> CM
  end
  PS <--> R[(Redis Pub/Sub)]
  AZ --> CO[Community #58]
```

- Thư viện WS: `github.com/coder/websocket`, hỗ trợ `context`, đang được maintain, API gọn hơn gorilla. Nếu đã quen gorilla thì vẫn dùng được, nhưng phải tự quản lý hàng đợi ghi.
- **Encode 1 lần cho mỗi event.** Payload JSON được serialize một lần thành `[]byte` rồi dùng chung cho mọi connection, không marshal lại theo từng connection.
- Mỗi connection có 2 goroutine (reader, writer). 100K connection tương đương 200K goroutine, cỡ vài trăm MB stack. Đây là ước lượng, **phải đo khi load test NFR-08**.

---

## 2. HTTP API

| # | Method & path | Auth | Mục đích | Phase |
|---|---|---|---|---|
| 1 | `POST /v1/tickets` | Bearer (ForwardAuth) | Cấp ticket dùng 1 lần, TTL 30s → `{ticket, ws_url, expires_at}` (event-backbone §4) | RT1 |
| 2 | `GET /ws?ticket=…` | ticket (**không** qua ForwardAuth) | Upgrade WS | RT1 |
| 3 | `POST /v1/presence/query` `{user_ids:[≤100]}` | Bearer | Ai đang online (member list, profile card) → Redis `MGET pres:u:*` | RT2 |
| 4 | `GET /internal/v1/stats` | internal key | Số connection, subscription, độ sâu queue, số lần drop (dùng cho metrics/debug) | RT1 |

**Sửa Traefik (PROPOSED):**

- Tách route `realtime-ws` sang chain `realtime-ws-chain` gồm `glitch-secure-headers` và `glitch-rate-limit`. Chain này **bỏ `glitch-auth` và `glitch-compress`**.
- Route `realtime-api` (`/realtime/v1/*`) giữ nguyên chain `realtime-protected`.

---

## 3. WS protocol v1 (JSON text frame)

Mọi frame có dạng `{"op": "...", "d": {...}, "ref": "client-generated id?"}`.

**Client → server**

| op | d | Ghi chú |
|---|---|---|
| `sub` | `{channel_ids:[≤100], community_id}` | Server gọi Community #58 một lần cho cả batch, trả `sub_ok {ok:[…], denied:[…]}`. Channel bị từ chối **không được tiết lộ lý do** |
| `unsub` | `{channel_ids}` | |
| `focus` | `{community_id}` | Subscribe `rt:comm:{cid}` (cây channel và ACL thay đổi). Tối đa 1 community focus mỗi connection |
| `typing` | `{channel_id}` | Server throttle 1 lần mỗi 3s cho mỗi cặp (user, channel), không ghi DB (FR-038) |
| `reauth` | `{ticket}` | Gia hạn khi access token sắp hết hạn |
| `ping` | `{}` | Client heartbeat (mặc định 30s) |

**Server → client**

| op | d | Ghi chú |
|---|---|---|
| `hello` | `{conn_id, heartbeat_ms:30000, max_subs:100, resume_hint_ms}` | |
| `ev` | `{type, channel_id?, seq?, payload}` | `type` ∈ catalog ở event-backbone §6 |
| `typing` | `{channel_id, user_id}` | Client tự ẩn sau 6s |
| `resync` | `{channel_id?}` | Server đã drop event (queue tràn, Redis reconnect) → client backfill `after_seq` |
| `revoked` | `{channel_ids}` | Mất quyền: client xoá cache channel đó |
| `reauth_required` | `{deadline}` | Gửi trước khi access token hết hạn 60s |
| `pong`, `error {code}` | | |

**Gap detection phía client (FR-045, F-019):**

- Giữ `last_contiguous_seq` cho mỗi channel.
- Nếu `ev.seq > last + 1`: buffer event đó tối đa 2s. Nếu vẫn còn lỗ thì gọi `GET messages?after_seq=last`.
- Nếu `ev.seq ≤ last`: bỏ qua (duplicate).

---

## 4. Luồng chính

### 4.1 Connect

1. `GETDEL rt:ticket:{sha256(ticket)}` lấy `{user_id, token_exp}`. Không có thì trả 401 và đóng.
2. Kiểm soát admission (FR-042): token bucket cho kết nối mới trên mỗi node (ví dụ 500/s). Nếu vượt thì đóng với code `4429` và gợi ý `retry_after` có jitter.
3. Gửi `hello`. `SET pres:u:{uid} {count} EX 75` (dùng `INCR` cho multi-device, `DECR` khi disconnect, kèm TTL làm lưới an toàn khi crash).
4. Subscribe ngầm `rt:user:{uid}` để nhận notification và read-sync. **IMPLEMENTED:** hub đếm số connection local theo user; connection đầu tiên của user trên node thì `SUBSCRIBE`, connection cuối cùng thì `UNSUBSCRIBE`. Redis lỗi khi register thì đóng 1011. Event trên stream user bị drop (queue đầy hoặc Redis reconnect) thì gửi `{op:"resync", d:{scope:"user"}}`, client gọi lại Messaging #22. Không cần authz vì stream thuộc về chính người giữ ticket.
5. Hẹn giờ gửi `reauth_required` tại `token_exp - 60s`. Nếu tới `token_exp` mà client chưa `reauth` thì đóng với code `4401`.

### 4.2 Subscribe (FR-036)

```
sub {channel_ids, community_id}
  → authz cache hit? dùng luôn
  → miss: Community POST /internal/v1/authz/check-batch {user_id, channel_ids}  (1 call, 1 RTT DB phía Community)
  → allowed: registry.add(channel, conn); nếu là local subscriber đầu tiên → Redis SUBSCRIBE rt:ch:{id}
  → trả sub_ok
```

- Giới hạn 100 subscription mỗi connection. Client chỉ subscribe các channel của community đang mở. Badge unread của community khác lấy qua HTTP #22 (Messaging) và `rt:user`.
- Channel không có quyền: trả trong `denied`, giống hệt channel không tồn tại (FR-019).

### 4.3 Fan-out

```
Redis message on rt:ch:{id}
  → payload []byte (đã có sẵn từ relay)
  → for conn in registry[id]: conn.queue <- frame   (non-blocking select)
       queue đầy → drop, đánh dấu conn.needsResync[id]
  writer goroutine: gom frame (≤ 32 frame hoặc 5ms) → ghi socket
  needsResync → gửi resync {channel_id}; drop quá 3 lần trong 30s → đóng 4008 (slow consumer)
```

**Redis reconnect:** khi subscription tới Redis bị đứt, gửi `resync` cho **mọi** channel đang subscribe trên node, vì không biết đã mất event nào.

### 4.4 Thu hồi quyền (FR-044, F-013)

Nguồn sự kiện là `rt:comm:{cid}` (node chỉ nghe community mà có connection đang focus) và `rt:user:{uid}`.

| Event | Hành động trên node |
|---|---|
| `member.kicked/banned/left {user_id}` | Gỡ mọi subscription của user đó trong community, gửi `revoked`, xoá cache authz |
| `member.roles_changed {user_id}`, `channel.permissions_changed {channel_id}`, `community.policy_changed` | Xoá cache authz liên quan, rồi **recheck theo batch** (#58) các subscription bị ảnh hưởng. Debounce 500ms để gộp nhiều thay đổi liên tiếp |
| `channel.deleted/archived` | Gửi `revoked` cho channel đó |

Lưới an toàn: cứ 5 phút recheck toàn bộ subscription của mỗi connection (phân tán ngẫu nhiên). Vì vậy kể cả khi Redis làm mất event, quyền vẫn bị thu hồi trong ≤ 5 phút. **Enforcement bound** chính thức là ≤ 5s, tính bằng TTL cache cộng độ trễ event (D-B3).

### 4.5 Presence (FR-039)

- Chỉ có **presence cấp user**: `pres:u:{uid}` (đếm số connection, TTL 75s, gia hạn mỗi 30s bằng heartbeat theo batch, pipeline nhiều key).
- **Không** duy trì tập "online theo community". Member list hỏi #3 với 50 user_id đang hiển thị → 1 lệnh `MGET`. Cách này giữ được số thao tác Redis tỉ lệ với số connection, không nhân với số community mà user tham gia.
- Redis down (F-011): presence trả "unknown", chat vẫn chạy bình thường.

### 4.6 Graceful drain (F-009)

Khi nhận SIGTERM: ngừng nhận connection mới, gửi `{op:"reconnect", d:{after_ms: rand(0..10000)}}` cho từng connection, chờ tối đa 15s rồi đóng. Client reconnect có jitter, nên tránh được auth storm khi gateway restart.

---

## 5. Cấu hình mặc định (đo rồi chỉnh, không phải số đã chứng minh)

| Tham số | Mặc định |
|---|---|
| Send queue mỗi connection | 256 frame |
| Max frame vào | 16 KB (FR-046: chặn tấn công bộ nhớ) |
| Heartbeat client | 30s; server đóng nếu im lặng quá 75s |
| Max subscription mỗi connection | 100 channel + 1 community + 1 user |
| Typing throttle | 1 lần / 3s / (user, channel) |
| Authz cache TTL | 5s (lấy theo `ttl_ms` từ Community) |
| Admission | 500 connection mới / s / node |

---

## 6. Quyết định cần owner chốt

| ID | Câu hỏi | Đề xuất |
|---|---|---|
| D-R1 | Ticket thay cho Bearer khi connect WS | Đồng ý (event-backbone D-B4) |
| D-R2 | Thư viện WS | `coder/websocket` |
| D-R3 | Presence "online trong community" | Không làm ở v1 (§4.5), chỉ trả lời theo danh sách user_id |
| D-R4 | Nén WS (`permessage-deflate`) | Tắt cho tới khi có benchmark CPU/egress (FR-046) |

## 7. Thứ tự build

1. Redis client, ticket #1, upgrade #2, `hello`/`ping`, presence counter.
2. `sub`/`unsub` + authz client (Community #58) + registry + Redis fan-out.
3. Relay Messaging publish `rt:ch:*` → end-to-end: gửi message xong thì client khác nhận được `ev`.
4. Typing, `rt:user` (read-sync, notification). — `rt:user` IMPLEMENTED; typing chưa làm.
5. `rt:comm` + thu hồi quyền, drain, admission.

## 8. Definition of done

- **Test tích hợp:** 2 node Realtime + 1 Redis. Client A ở node 1 gửi message, client B ở node 2 nhận được `ev` với seq đúng.
- **F-013:** ban user trong lúc user đang subscribe → nhận `revoked` trong ≤ 5s, và các lần `sub` sau đều bị từ chối.
- **F-010:** client không đọc socket → bộ nhớ của node không tăng tuyến tính; client nhận `resync` hoặc bị đóng 4008.
- **F-009:** restart node có 10K connection giả lập → client reconnect rải đều theo jitter, Community #58 không bị dồn quá X req/s (đặt ngưỡng khi đo).
- **F-011:** kill Redis → gửi message vẫn trả ACK. Realtime gửi `resync` khi Redis sống lại.
- **Metrics:** số connection, subscription, độ sâu queue p99, số event drop, độ trễ fan-out (relay `occurred_at` → lúc ghi socket), phục vụ NFR-07.

## Implementation notes — rt:comm and revocation (2026-11-19, IMPLEMENTED)

- **Protocol (differs from `focus` above):** community streams use the existing `sub`/`unsub` ops with `{"community_ids": [...]}` next to `channel_ids`. `sub_ok` adds `communities_ok` and `communities_denied`. There can be up to 10 communities per connection. Membership is checked through Community #65 with an empty `need`, so any active member passes. The check is not cached.
- **Revocation:**
  - Events that affect one user (`member.kicked`, `member.banned`, `member.left`, `member.roles_changed`, `member.timed_out`, matched on `payload.user_id`) re-check only that user's connections.
  - Events that affect the whole community (`role.updated`, `role.deleted`, `role.reordered`, `channel.permissions_changed`, `channel.archived`, `channel.deleted`, `community.archived`, `community.deleting`) re-check every connection subscribed to that community.
  - The re-check clears the user's authz cache, runs #58 on every channel subscription, and runs #65 when the event is a removal. Anything denied is unsubscribed, and the client receives `{"op":"revoked","d":{"channel_ids":[…],"community_ids":[…]}}`.
  - If Community is down during a re-check, the socket closes with 1011 (fail closed). The client reconnects and every `sub` is checked again.
  - At most 64 re-checks run concurrently per node.
- **Resync:** an event dropped from a community stream produces `{"op":"resync","d":{"scope":"community","community_id":…}}`.
- **Limitation:** a connection hears a kick only while it is subscribed to that community's stream. The web client subscribes to the community on screen together with its channels. Delivering `member.*` on `rt:user` from Community's relay would remove this dependency (not done).
- `reauth`, `typing` and presence were done later (see the repository map).

### Admission and stats (IMPLEMENTED 2026-12-06)

- **Admission (FR-042):** a token bucket per node, `WS_ADMISSION_RATE` new connections per second (default 500, burst = rate). It runs **before** the ticket is redeemed, so a rejected client keeps its ticket and a reconnect storm never reaches Redis. Over the rate, the handshake is accepted and closed with `4429` and reason `retry_after=<s>` (bucket wait + up to 2 s jitter): the browser cannot read a handshake status. The web client waits at least that long, plus its own backoff. Metric `realtime_ws_admission_rejected_total`, alert `RealtimeAdmissionRejecting` (P3).
- **Stats:** `GET /internal/v1/stats` with `X-Glitch-Internal-Key` (`REALTIME_INTERNAL_API_KEY`, empty = 503): `connections`, `users`, `channels`, `queued_frames`, `max_queue_depth`, `dropped_events`, `admission_rejected`, `draining`. Counts only, no IDs. Traefik denies `/realtime/internal` (DRIFT-15).
