# Broadcast Control + Live lane API (GL-ADR-040 / 041)

Services: `services/broadcast` (:8093, schema `broadcast`) and the Realtime live lane `services/realtime/cmd/live`
(:8095, Redis `redis-live` db 0). Browser access to Broadcast Control only through the BFF gateway
`/api/gw/broadcast/v1/*`; web reads through the BFF aggregate `/api/bff/live/<path>` (GET only, adds host profiles and
community names). `/internal/*` is never routed from the edge.

Status: **IMPLEMENTED (M5, 2026-11-30)**.

## State machine

```
DRAFT ──start──▶ STARTING ──manifest playable──▶ LIVE ◀──▶ RECONNECTING
  │                 │ timeout 90 s / egress error        │         │ grace expired
  └─end─▶ CANCELLED └──────────▶ FAILED (failure_code)   └──end──▶ ENDING ──▶ ENDED
```

- One active broadcast per host (partial unique). `generation` increases on every encoder start; a stale generation
  can neither publish nor flip state (fence).
- `start` requires the host to be seated on the stage (Media `BROADCAST_STAGE`, ≤ 8 seats) and `If-Match: <version>`.
- Broadcast Control only moves STARTING → LIVE after `GET {origin}/live/{key}/index.m3u8` through the edge returns a
  playable manifest; stage health alone never counts. The watcher ticks every 2 s.
- `end` / terminal states stop the Egress, close the stage (Media) and publish an `ended` frame on the live lane.

## Read rule

| Origin | Audience | Who may watch |
|---|---|---|
| PERSONAL | PUBLIC / FOLLOWERS | anyone / accepted followers (Identity) |
| COMMUNITY | PUBLIC / MEMBERS | anyone when the community is PUBLIC / active members (Community) |
| CHANNEL | CHANNEL | VIEW_CHANNEL on that channel now |

Draft, failed and cancelled broadcasts are visible only to the host. Invisible → **404**; authority error → **503**.

## Public routes (verified Identity access token)

| Method | Path | Notes |
|---|---|---|
| POST | `/v1/broadcasts` | `{origin_type, community_id?, channel_id?, title, audience, discoverable, orientation LANDSCAPE\|PORTRAIT, gifts_enabled?, topic_key?}` → 201 DRAFT. `topic_key` is a topic taxonomy key (`gaming`, `gaming.rpg`, ≤ 48 chars), else 400. Gifts exist on PORTRAIT lives only: a LANDSCAPE live is created with gifts off, `ENABLE_GIFTS` on it → 400, and its gift-policy answers `gifts_enabled: false`. COMMUNITY/CHANNEL need `START_LIVE` (bit 23) |
| GET | `/v1/broadcasts/live?limit=` | LIVE/RECONNECTING the viewer may watch; discoverable only |
| GET | `/v1/broadcasts/{id}/thumbnail` | Discovery thumbnail (GL-ADR-044): `image/jpeg` ≤ 200 KiB, `ETag`, `Cache-Control: private, max-age=15`; 404 unless the caller may watch a watchable broadcast that has one |
| GET | `/v1/communities/{id}/broadcasts/live` | same, scoped to a community |
| GET | `/v1/me/broadcasts` | the host's own, any state |
| GET | `/v1/broadcasts/{id}` | `{…, state, version, viewers, topic_key, thumbnail_at, cohosts, role HOST\|COHOST\|VIEWER, failure_code?}` (`cohosts`: active cohost count, for everyone; the role list stays host-only) |
| POST | `/v1/broadcasts/{id}/stage` | `{display_name}` → `{token, url, identity}` (LiveKit, publish grants). Host and accepted cohosts only; others 404 |
| POST | `/v1/broadcasts/{id}/start` | `If-Match` required (428 without); 409 `stage_empty` / `conflict` / `host_busy` |
| POST | `/v1/broadcasts/{id}/end` | host; idempotent |
| POST | `/v1/broadcasts/{id}/playback` | → `{url, grant, expires_at, webrtc?{url, token}}`; grant is a short-lived HS256 JWT (`typ=play`, broadcast + viewer + exp) appended as `?grant=`. `webrtc` (LIVE broadcasts while lane viewers < `LIVE_WEBRTC_MAX_VIEWERS`, default 100) is a hidden, subscribe-only LiveKit token for the stage room — sub-second playback; the client falls back to LL-HLS |
| POST | `/v1/broadcasts/{id}/ticket` | → `{ticket, expires_at, can_chat, ws_url}` (`typ=ticket`) for the live lane |
| POST | `/v1/broadcasts/{id}/shares` | `{channel COPY_LINK\|NATIVE}` → `{share_count}`. Invite a friend: counted per (sharer, channel) with a repeat counter (`broadcast_shares`, migration 00003); only a watchable broadcast the caller may watch (else 404 / 409) |
| POST | `/v1/broadcasts/{id}/cohosts` | `{user_id}` host invites (stage cap 8) |
| POST | `/v1/broadcasts/{id}/cohost-invitation` | `{accept}` invitee answers |
| POST | `/v1/broadcasts/{id}/moderation` | `{action BAN_CHAT\|UNBAN_CHAT\|TIMEOUT_CHAT\|BAN_WATCH\|UNBAN_WATCH\|SLOW_MODE\|DISABLE_GIFTS\|ENABLE_GIFTS, user_id?, seconds?, duration_seconds?}` → 204; audited, published to the lane. `BAN_WATCH` removes a viewer at once: no new grant / ticket / WebRTC seat, HLS reads with an old grant refused (ban list cached ≤ 3 s per instance, edge auth ≤ 5 s), WebRTC connections dropped (Media kick), lane sockets closed with a `removed` frame |

Errors: `400 invalid_input`, `403 forbidden|inactive`, `404 not_found`, `409 host_busy|stage_empty|conflict`,
`428 precondition_required`, `503 unavailable`, `503 capacity` (start: `LIVE_MAX_CONCURRENT` broadcasts already on air, `Retry-After: 60`).

`playback.url` is the ABR master `…/live/{key}/master.m3u8` (source + 540p + 360p renditions); the player adds
`?grant=` to every playlist and segment request. `ticket.ws_url` defaults to `ws://live.localhost/live/ws`
(Traefik spreads viewers over the live-lane replicas).

## Internal routes

| Method | Path | Caller | Notes |
|---|---|---|---|
| POST | `/internal/v1/origin/auth` | MediaMTX `authHTTPAddress` | publish: path = stream key of a STARTING/LIVE broadcast and password = publish secret of the current generation (SHA-256 at rest); a rendition path `live/{key}/540p\|360p` only from loopback (the origin's own ffmpeg). read: `grant` query must verify for that path or its renditions; RTMP read of the source from loopback (ffmpeg). Anything else → 401 (fail closed) |
| GET | `/internal/v1/edge/auth` | HLS edge `auth_request` (`X-Original-URI`) | 204 when the viewer's grant reads that stream, else 401 |
| GET | `/internal/v1/edge/master` | HLS edge (`X-Original-URI` …/master.m3u8) | the multivariant master (no grant in the body; the edge caches it 2 s) |
| GET | `/internal/v1/broadcasts/{id}/gift-policy?sender_id=` | Commerce (internal key) | `{live, gifts_enabled, may_watch, generation, host_user_id}` |
| POST | Media `/internal/v1/stage/{id}/join` · `GET /internal/v1/stage/{id}` · `POST /internal/v1/stage/{id}/watch` · `POST /internal/v1/stage/{id}/kick` · `POST /internal/v1/stage/{id}/close` | Broadcast → Media | stage seats, room + seat count, viewer token (`{user_id}` → `{url, token, room}`, 404 when no stage), drop a viewer's connections and refuse its open tokens, close every seat |

## Live lane WebSocket (`ws_url`, `?ticket=`)

Client → server: `{"type":"chat","text":"…","nonce":"…","reply_to"?:"<message id>"}` (≤ 300 chars, 1 msg/s per
user plus slow mode), `{"type":"react","key":"…"}`, and for the stage only (ticket `role` HOST or COHOST)
`{"type":"pin","id":"<message id>"}` / `{"type":"unpin"}` (GL-ADR-045).

Server → client: `hello {can_chat, slow, viewers, role, history[], pinned}` (history: the last 50 chat frames,
oldest first; pinned: the pinned message or null), `chat {id, user_id, text, at, role?, reply?{id, user_id, text}}`
(`role` is the author's stage role from the ticket; `reply` quotes the answered message as the lane keeps it, ≤ 80
chars; an unknown `reply_to` gives no quote), `pinned {message|null, by}`, `reactions {counts}` (250 ms
buckets), `viewers {n}` (per-node heartbeat, 15 s TTL, approximate), `error {code: rate_limited|slow_mode|banned|…}`,
`ended` (then the socket closes), `removed` (this viewer was removed; then the socket closes). Errors add
`not_allowed` (a viewer tried to pin) and `not_found` (pin of a message no longer in the history).

The ticket (Broadcast `POST /v1/broadcasts/{id}/ticket`) carries `role` = HOST | COHOST | empty; the lane ignores
any other value. Chat history is a capped Redis list per broadcast on `redis-live` (`rt:live-hist:{id}`, 100 frames,
12 h TTL) and the pin one key (`rt:live-pin:{id}`, 12 h TTL), shared by every lane node. Gift frames (M6) are
never sampled. A room with 200+ viewers on a node sends `{"type":"batch","frames":[…]}` every 100 ms instead
of one message per frame; clients unpack it.

## Video path (local)

Host browser → LiveKit stage room → Egress RoomComposite (`network_mode: service:livekit`, embedded TURN 3478) →
RTMP `mediamtx:1935/live/{key}` (720x1280 for PORTRAIT) → origin ffmpeg renditions `live/{key}/540p|360p` →
LL-HLS → HLS edge cache (`deploy/hls-edge`) → Traefik `hls.localhost/live/{key}/master.m3u8?grant=`.

## Events and friend notifications

`cmd/outbox-relay` publishes `broadcast.started` and `broadcast.ended` to the domain-events SNS topic. The payload
carries ids, the title, the audience and the state.

Notification consumes `broadcast.started` and notifies the host's accepted friends with a `LIVE_STARTED` row
(migration 00009). It reads the friend list from Identity `GET /internal/users/{id}/friends`, in keyset pages.

Rules:

- **PUBLIC broadcasts only.** A friend who may not watch never learns about the broadcast.
- Blocked pairs and users with in-app notifications off are skipped.
- Events older than 15 min are skipped, so a relay catching up never pages anyone.
- A row expires after 24 h.
- A redelivered event inserts nothing.

The web bell shows "{who} is live now". Clicking it opens `/app/live/{id}`.

## Watch page (web)

- **Controls on the player:** invite friends (native share sheet, else copy the link), the gift button (opens the
  Flares tray over the player) and full screen.
- **Full screen** covers the whole stage (player and live chat), so the realtime chat stays on the right.
- **Gift position:** each gift effect plays where its designer placed it (`render.offset` from the centre, a fraction
  of the player).


## Moderation (GL-ADR-048, 2026-12-01)

| Method | Path | Notes |
|---|---|---|
| GET | `/v1/broadcasts/{id}/moderation` | Host or active moderator (else 404): `{slow_mode_seconds, gifts_enabled, gifts_allowed, moderators[user_id], restricted[{user_id, kind: CHAT\|WATCH, action: BAN_CHAT\|TIMEOUT_CHAT\|BAN_WATCH, until?, by, at}]}` |
| POST | `/v1/broadcasts/{id}/moderators` | Host only (else 404): `{user_id, active}`; max 20; not the host (400). Lane frame `{"type":"moderation","action":"MODERATOR","user_id","active"}` |

Live lane client frame `{"type":"delete","id"}` (HOST, COHOST, MODERATOR; else `error not_allowed`, unknown id `not_found`) → everyone gets `{"type":"deleted","id","by"}`; a pinned copy is unpinned. Tickets may carry `role: MODERATOR`.
