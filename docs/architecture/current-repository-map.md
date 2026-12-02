# GLITCH — Current Repository Map

> **What this is:** a map of the code that exists in this repository, checked against source on 2026-10-26 (branch `feature/fetching-user-profile-apis-to-profile-page`, `3ec6fc3`).
> **Architecture overview (arc42 + C4):** [arc42.md](arc42.md) · risks: [risk-register.md](risk-register.md) · SLOs: [slo.md](slo.md).
> **What this is not:** the target architecture. For targets, see [system-overview.md](system-overview.md), [service-boundaries.md](service-boundaries.md) and the ADR register [architecture-decisions.md](architecture-decisions.md). Where docs and code disagree, see [architecture-drift.md](architecture-drift.md).
>
> Status labels: **IMPLEMENTED** (code and tests exist) · **PARTIAL** (schema/domain only, or not wired) · **SCAFFOLD** (health endpoint only) · **PLANNED** (docs only, no code) · **UNVERIFIED** (code exists but no test or smoke run proves it end to end).
>
> Update this file in the same PR that adds a service, route group, migration or infra root.

## 1. Layout

```text
apps/web/              Next.js UI + BFF                      Nx project: web
services/<name>/       Go deployables, one go.mod each       Nx projects: identity, community, messaging,
                                                             realtime, notification, subscription, gateway-auth
services/search/       Python AI service (uv)                Nx project: search (GL-ADR-029)
libs/py/glitch_ai/     Shared Python AI library (no state)   Nx project: glitch-ai
libs/go/platform/      Shared Go technical module: obs, events, saga (no domain)   Nx project: go-platform (GL-ADR-050)
contracts/openapi|asyncapi/  Checked by tools/contracts-check.mjs (GL-ADR-052)
pyproject.toml uv.lock uv workspace root for the Python projects
contracts/             Hand-written contracts (auth-login.md, search-api.md, events-search.md) + proto/ (gRPC)
deploy/docker/         Compose: postgres, redis, localstack, traefik (+ elasticsearch under --profile ai, Go APIs under --profile apps)
deploy/gateway/        Traefik static + file-provider routes/middlewares
infra/terraform/       live/dev (REAL AWS) · live/local (LocalStack) · modules/{cognito,messaging,storage}
tools/                 CI helpers (Node) + PowerShell host runners for the Go services
docs/                  ADRs, architecture, database, requirements, security, Word baselines (GLITCH_01..04)
.github/workflows/     ci.yml only
.cursor/               Cursor rules + skills (maintained alongside .claude/)
.claude/               Claude Code harness (rules, skills, agents, hooks)
```

Not present: `platform/kubernetes/`, Helm charts, any `packages/` shared JS library. Python lives in a uv workspace (`pyproject.toml`: `libs/py/glitch_ai`, `services/search`). The pnpm workspace contains only `apps/web` ([pnpm-workspace.yaml](../../pnpm-workspace.yaml)); Go services are Nx projects through their own `project.json`.

## 2. Status by component

| Component | Status | Evidence |
|---|---|---|
| `apps/web` UI (landing, register, verify, login, forgot-password, onboarding, home, profile/settings) | IMPLEMENTED (UI) | `apps/web/src/app/**`, `apps/web/src/components/**` |
| Web auth: NextAuth Credentials → Identity `/auth/login`; Cognito Hosted UI provider | IMPLEMENTED, Cognito E2E UNVERIFIED in CI | [auth.ts](../../apps/web/src/lib/auth.ts), [password-login route](../../apps/web/src/app/api/auth/password-login/route.ts), [contracts/auth-login.md](../../contracts/auth-login.md) |
| Web home feed | IMPLEMENTED (live) — `live-home.tsx`: your communities with mention badges (shell aggregate), public communities (#7), recent mentions/replies | [home-app.tsx](../../apps/web/src/app/app/home-app.tsx) |
| Web Community CE01–CE04 (discover, workspace, people, admin settings) | IMPLEMENTED (live only; the fixture mode, persona switcher and permission simulator were removed 2026-11-20) — discover #7, preview #8, join #11, invite #50/#51, create #1/#2, every admin screen through `lib/api/community.ts`; `(space)` pages read the workspace hydrate the space layout loads. UI permission checks use the caller's #15 bits only (no bits = no capability; the services re-check). **Messaging:** history/older page, send with optimistic + idempotent retry, edit/delete, reactions + #11 reactor list, threads, pins #18–#20, revisions #8, read cursor #21, attachments #23–#25, sidebar unread #22, typing and member presence over Realtime | `apps/web/src/components/community/**`, `lib/api/community*.ts`, `lib/community/*`, `stores/community-workspace-store.ts`, `stores/live-messaging.ts` |
| Web profile/settings data | IMPLEMENTED (live only) — profile aggregate `/api/bff/profile`; edit incl. `profile_visibility` (PATCH /me) and avatar upload to the presigned URL; interests; privacy preferences; blocked people; device sessions ([SESSIONS.md](../../services/identity/SESSIONS.md)); account deletion; UI language en/vi saved on `/me` (`src/i18n`, cookie `glitch_locale`, default English) and light/dark theme. Billing: plan, usage #11, invoices #9/#10 with Pay, plan activity (transitions) for users and communities | [profile-repository.ts](../../apps/web/src/lib/profile/profile-repository.ts), [lib/subscription/api.ts](../../apps/web/src/lib/subscription/api.ts) |
| `services/gateway-auth` (:8080) | IMPLEMENTED | ForwardAuth `GET/HEAD /forward-auth`; `AUTH_MODE=fixture\|jwks` ([config.go](../../services/gateway-auth/internal/config/config.go)); unit tests only |
| `services/identity` (:8081) | IMPLEMENTED | 30+ routes in [mux.go](../../services/identity/internal/adapters/inbound/http/mux.go); 7 migrations; unit + integration tests |
| `services/community` (:8082) | PARTIAL — 4.1–4.6 #1–#56 + internal #57–#60 IMPLEMENTED | 14 migrations (00007 IX-1–IX-4, 00008 invite code_prefix, 00009–00011 voice, 00012–00014 discovery + `primary_language`, GL-ADR-033); JWT + Identity by-oidc; communities + membership/moderation/bans + roles/grants + channels/overrides + invites + ownership + audit-log; `#57` authz/check + `#58` check-batch (1-RTT `LoadAuthzBatch`, shared by #57) + `#59` internal channel + `#60` memberships; `#61` owned-communities and the outbox relay IMPLEMENTED, `#62` PARTIAL. Pre-fetch audit: [community-api-audit-1-56.md](community-api-audit-1-56.md) |
| `services/messaging` (:8083) | IMPLEMENTED — **message reports + moderation queue (GL-ADR-056, migration 00019, 2026-12-02)**; full plan catalog #1–#28 (M1 + M2 + M3: #12 moderator clear, internal #26 last-seq / #27 batch-get / #28 content deletion + retention-job enqueue behind `MESSAGING_INTERNAL_API_KEY`), moderation redaction, outbox-relay Redis + SNS (LocalStack), asset-scanner stub + purge janitor, `cmd/retention-worker`. Open: D-M1 (P01) and 10M-row EXPLAIN | 10 migrations (00010: `ACCOUNT_DELETION` reason, `PURGE_PENDING/PURGED` assets + `purge_after`, retention lease + one open job per channel); every tombstone path (user/mod delete, #28, retention) wipes body + revision bodies, removes pins, queues attachment objects for purge and emits `message.deleted` in one statement; Traefik blocks `/messaging/internal` (403); 9 migrations before M3 (00009 `assert_true` for the 1-RTT send pipeline; no new index) (00007 skips MX-1: `uq_messages_id` kept because child FKs reference it; 00008 scanner lease); JWT + Identity by-oidc + Community #57 cache; send = ONE pipelined implicit-tx batch (seq+message+mentions+attachments+thread counters+outbox, 1 RTT, invariants via `assert_true`), edit/delete = 1 RTT each; `reply_to` must be in the same channel; threads share the channel seq (MX-5 list keyset, MX-6 replies, creator vs `MANAGE_THREADS`, a reply reopens an ARCHIVED thread, LOCKED refuses), pins capped at exactly 50 via a per-channel advisory xact lock; `cmd/outbox-relay` LISTEN/NOTIFY → Redis `rt:ch:*` (SNS Noop); Redis slowmode + send budget 5 msg / 5s per (user, channel) in one Lua call (`SEND_RATE_LIMIT`/`SEND_RATE_WINDOW`), fail-open; reactions = 1 writable-CTE statement (reaction + count + outbox, namespaced keys `u:`/`c:`/`p:`, v1 Unicode only, cap 20, `rl:react` 30/10s); read cursor = 1 statement (clamped to last_seq, forward-only, HOT, `read_cursor.advanced` → `rt:user`); #22 filtered by Community `#58`; attachments: LocalStack-only S3 (refuses amazonaws.com), presigned PUT bound to type+length, server keys, MIME allowlist (no HTML/SVG), hourly quota in the INSERT, send attaches in the same TX (bad id → rollback incl. seq), presigned GET pins type + disposition, CLEAN-only except uploader; `cmd/asset-scanner` = STUB, NOT antivirus (sniff + allowlist, lease instead of TX across S3); verdict + `attachment.scanned` outbox in one statement (attached → `rt:ch`, unattached → uploader `rt:user`); web BFF `/api/messaging/*` IMPLEMENTED for the routes above incl. uploads #23–#25 |
| `services/notification` (:8085) | IMPLEMENTED N1+N2 (N3 email/push BLOCKED) | 5 migrations; API #1–#10 (inbox keyset, unread ≤100, badges, read one/many, hide, click-through with Community ACL recheck, preferences with If-Match); `cmd/worker --role=consumer` (LocalStack SQS → MENTION/REPLY/SYSTEM with Community #64/#63 + Identity blocks filters, fail closed), `--role=janitor` (90d retention, 30d auto-read); `cmd/outbox-relay` → `rt:user` |
| Friends + 1:1 direct messages (GL-ADR-031) | IMPLEMENTED (2026-11-27), local E2E verified: Identity `/me/friends` (request by id or exact username, accept, decline/cancel/unfriend, lists, relation, summary) + `POST /internal/users/dm-eligibility`; a block ends the friendship. Messaging `/v1/dms` (open, inbox, unread, get, hide) and `dmaccess` (DMs use the channel routes; participants only; sends ask Identity, fail closed). Relay sends DM events to both `rt:user` streams. Notification `FRIEND_REQUEST`/`FRIEND_ACCEPTED` (needs the LocalStack notification filter from `01_bootstrap.sh`); DM messages create no bell rows. Search skips DM events. Web `/app/messages` (inbox, friends, conversation), profile card and member popover actions. DMs also have attachments (no community plan: MaxBytes + hourly quota), pins by either participant, threads (Messaging 00016–00017) and typing (`POST /v1/channels/{id}/typing` → peer's `rt:user`). Private profiles: full for owner and friends, otherwise a locked view (avatar, name, handle) | ADR §3.13 |
| `services/media` (:8087) + LiveKit (GL-ADR-032) | IMPLEMENTED — voice Phase 1 (2026-11-27) and camera + screen share Phase 2 (2026-11-28: publish slots `media_publish_slots`, `POST /v1/voice/publish|unpublish`, caps 8 cameras / 2 screens, SFU source grants, stop-camera/stop-screen moderation, watch-on-demand screens, in-app mini-player); two-account Playwright E2E with fake media 33/33; real devices on two machines NOT RUN | 3 migrations (schema `media`: sessions, fenced user leases, participants, publish slots, moderation audit, webhook inbox); `POST /v1/voice/channels/{id}/join` (Community #57 VIEW_CHANNEL+CONNECT_VOICE, one TX lease→session, seat count vs `user_limit`, LiveKit token TTL 2m mic-only), `leave`, `GET me`, `POST state`, `POST rosters` (#58), moderation mute/deafen/disconnect, `GET /internal/rtc/admit` (Traefik ForwardAuth before LiveKit `/rtc`, fail closed), `POST /internal/livekit/webhook` (signed, inbox dedup), reconciler 10s; roster deltas `voice.state` on `rt:ch:{id}`. LiveKit `livekit/livekit-server:v1.8.4` in Compose (UDP mux 7882). Community: `VOICE` channel type, `user_limit`, bits 25–31 (`STREAM` camera, `SHARE_SCREEN`). Web: VOICE channel page (stage + chat), sidebar rosters, call dock, settings (VAD/PTT, devices), call survives navigation |
| Home & Discover (GL-ADR-033) | IMPLEMENTED (2026-11-28) — Community discovery module (SQS consumer `glitch-local-community-discovery`, hourly buckets + daily HLL, scorer 10 min, `/v1/discovery/*`, `/v1/me/home-index`, community asset stream, `primary_language`), Messaging `POST /v1/feed/channels` (00018 concurrent media index), Media `POST /v1/voice/occupancy` + `GET /v1/voice/live`, BFF `/api/bff/{home,discover,discover/topics/[key]}` + `/api/community-assets/[id]/[kind]`; web Home, Discover hub, directory filters, Topic World. Community discovery integration test NOT WRITTEN; E2E with live rooms NOT RUN | Community 00012–00014; `apps/web/src/lib/discovery/*`, `components/discovery/*`, `components/home/home-view.tsx` |
| `services/cosmetics` (:8091) (GL-ADR-034) | IMPLEMENTED (2026-11-28) — priced packs sold for Coins through Commerce (GL-ADR-057: `price_coins` in the catalog, internal `GET /internal/v1/packs/{slug}/offer` and `POST …/grants`, grants `source_type ORDER`); catalog 9 collections / 63 items / 9 decorated sets (PVFX Foundry CC0 sprites, checksum-verified import), launch-gift claims, inventory, versioned GLOBAL loadout, apply-set, public loadout batch, entrance + first-message triggers (Redis claim → `rt:comm`/`rt:ch` `cosmetic.trigger`). Web: `/app/shop`, `/app/profile/decorate`, decorations in chat, member list and profile popover, global FX layer. Live gift effects (kind `GIFT_EFFECT`, no slot, never in the shop; `GET /v1/gift-effects?refs=`, internal `GET /internal/v1/gift-effects` for Commerce, `COSMETICS_INTERNAL_API_KEY`, 8 launch effects; designer-made gift effects with a Flares price listing, Designer Studio tab “Live gifts”, 2026-11-30; LEGENDARY banner layout `render.banner` designed by drag/4-corner resize, 2026-12-01); two-account E2E 12/12 | 4 migrations (schema `cosmetics`); `tools/cosmetics-import.mjs`; `apps/web/public/cosmetics/pvfx` |
| Designer Studio (GL-ADR-035) | IMPLEMENTED (2026-11-28) — Cosmetics-owned `designer` role (`pnpm cosmetics:designer grant <handle>`), asset library (folder import: PVFX/GLITCH/Aseprite/PNG sequences → LocalStack S3 `cosmetics/assets/<sha256>.png`, manifest in Postgres), designer effects with anchor/offset placement, themed collections, priced packs, atomic publish/retire. Web `/app/designer`; Shop shows list prices (“Coming soon”). Buying NOT STARTED; E2E 22/22 | migration 00002; `apps/web/src/app/api/cosmetics/*` binary BFF routes; `tools/cosmetics-designer.mjs` |
| Premium + voice-join entrances (GL-ADR-036) | IMPLEMENTED (2026-11-28) — `shake`/`cinematic` on LEGENDARY entrance effects (5 launch items), full-screen intro + bounded screen shake (viewer can turn shaking off; reduced motion never shakes); `POST /v1/effects/voice-join` checked against Media `GET /internal/v1/voice/users/{id}` (`MEDIA_INTERNAL_API_KEY`); every pack needs an entrance effect. E2E 16/16 + UI voice join | Media internal route; `components/cosmetics/cinematic.tsx` |
| Scene layers studio (GL-ADR-037) | IMPLEMENTED (2026-11-28) — `render.scene` (16 whitelisted light/shape/sprite layers with blend, animation and A→B motion), scene-only items, ±1.5 offsets, frame layers outside the card; studio rail (animations, light & shapes, nameplate palettes), A/B handles, nested layer list, Delete + undo/redo. E2E 11/11 | `components/cosmetics/scene.tsx`, `domain/cosmetics/scene.go` |
| Glint permissions (GL-ADR-038) | IMPLEMENTED (2026-11-29) — Community bits 32 PUBLISH_GLINTS (on for @everyone, migration 00015) and 33 MANAGE_GLINTS; web catalog + en/vi | `domain/role/bits.go`, `lib/community/permission-catalog.ts` |
| One-way follows (GL-ADR-039) | IMPLEMENTED (2026-11-29) — `identity.user_follows` + trigger counters, private approval, block wins, `/me/follows*`, internal `follows/check` + `following`. Integration `TestFollows`. No web UI yet (M4) | `services/identity/internal/application/follows` |
| Publishing service (GL-ADR-038) | IMPLEMENTED backend (2026-11-29) — :8092, composer (uploads → quarantine → `cmd/transcoder` ffmpeg scan/transcode → READY → auto-publish), server-side origin/audience ACL (Identity blocks/follows/friends, Community channel + community checks, fail closed), lists (profile, community News + featured, channel + pinned, category merge, Flow, studio, bookmarks), reactions, polls, comments, pins (cap 10), not-interested. Contract `contracts/publishing-api.md`. Unit ACL + integration lifecycle; E2E 46/46 (4 accounts). **Web UI IMPLEMENTED (M3)**: BFF `/api/bff/glints/*` (read aggregate: profiles, communities, channels), `/app/glints` Flow, detail `/app/glints/{id}`, composer (upload + processing), comments sheet, own `/app/profile/glints` + public profile section, channel Chat/Glints tab, community News `/glints` (+ category filter, feature), Home/Discover shelves, rail + mobile nav; UI E2E 14/14. **M3b IMPLEMENTED**: `cmd/outbox-relay` → SNS → Community Discovery `discovery_glints` (migration 00016) → `GET /v1/flow?mode=trending` (ACL re-checked, falls back to latest); Flow Trending/Latest switch, trending Home/Discover shelves; E2E trending 10/10. **M4 IMPLEMENTED**: Relay/Remix (grants, depth ≤ 5, remix gate), Signals expiry, Drop-In to voice rooms, Following Flow, Collab/Trail collections (migration 00003), Follow button (Identity follows); E2E M4 36/36 | `services/publishing` |
| Broadcast Control (GL-ADR-040) | IMPLEMENTED (M5, 2026-11-30) — :8093, schema `broadcast` (00002 live runtime): state machine DRAFT→STARTING→LIVE↔RECONNECTING→ENDING→ENDED/FAILED/CANCELLED with generation fence, stage via Media `BROADCAST_STAGE` (≤ 8, internal stage routes), LiveKit Egress RoomComposite → RTMP → MediaMTX LL-HLS (`hls.localhost`), LIVE only after a playable manifest (watcher 2 s, start timeout 90 s), playback grants + live tickets (HS256, `LIVE_GRANT_SECRET`), MediaMTX `/internal/v1/origin/auth` fail-closed, cohosts, moderation, gift-policy for Commerce. Contract `contracts/broadcast-live-api.md`. Egress shares LiveKit's netns (`network_mode: service:livekit`) + embedded TURN. M7 (2026-11-30): HLS edge cache `deploy/hls-edge` (nginx, grant-checked, grant-free cache keys) in front of MediaMTX; ABR 540p/360p encoded by the origin (`mediamtx:1.11.3-ffmpeg`), master built by Broadcast; PORTRAIT composites 720x1280; `LIVE_MAX_CONCURRENT` cap; `BAN_WATCH` (migration 00004) + moderation indexes (00005); replicas :8093/:8193 behind Traefik with health checks + retry. Load harness `tools/load` (k6, Go WS swarm, resource guard, throwaway perf DB). **Community LIVE channels (2026-12-02):** the channel page lists the channel's broadcasts (origin CHANNEL, audience CHANNEL; Broadcast filters by VIEW_CHANNEL) and offers "Go live here" (START_LIVE) into the studio; E2E `e2e_channel_live.py` 9/9. **Phase 1 redesign (GL-ADR-044, 2026-12-01):** `topic_key` on create/DTO, `cohosts` count, discovery thumbnails (migration 00006 `broadcast_thumbnails`, ffmpeg grab in the watcher, `GET /v1/broadcasts/{id}/thumbnail`). Web: Live Discovery `/app/live` (BFF `/api/bff/live/discover`, featured hero with one muted preview, taxonomy categories, editorial sections), adaptive watch page, Glints Live tab opens Discovery. **Phase 2 (GL-ADR-045):** ticket `role`; the live lane keeps chat history (Redis list) and one pin, quotes replies, stamps stage badges; web chat with decorations, replies, @mentions, pins, gift cards, emoji, who is chatting, smart scroll | `services/broadcast`, `deploy/mediamtx`, `deploy/livekit` |
| Commerce / Flares (GL-ADR-042) | IMPLEMENTED (M6, 2026-11-30) — :8094, schema `commerce` (00002 pins Cosmetics gift effects): simulated wallet + daily grant (100/day, cap 1000), gift catalog synced from Cosmetics GIFT_EFFECT items `(item, revision)`, idempotent send (Idempotency-Key, Broadcast gift-policy before the tx, one user row lock), receipts, refund once, reconciliation; `cmd/outbox-relay` → live lane `gift` frames (redis-live). Web: gift tray, overlay, chat gift lines, host toggle. Contract `contracts/flares-api.md`. **Coin top-ups (GL-ADR-043, 2026-12-01):** migration 00004 (`topup_offer`, `topup_orders`, `gift_vouchers`, platform `TOPUP_SOURCE`); since 2026-12-02 collected by the Payment Service through the saga `topup.v1` (GL-ADR-053/054, migration 00009), first top-up +20% and one free welcome-gift send; gifts on PORTRAIT lives only (Broadcast); LEGENDARY frame carries the pinned effect for the designed banner. **Engagement (GL-ADR-046):** live goals (migration 00005 `live_goals`), top supporters, daily / weekly gift leaderboards (Vietnam calendar), `live.goal_changed` → lane `goal` frame. Web: goal bar, top supporters strip, studio goal editor, `/app/live/leaderboard` + Discovery widget. **Leaderboards (GL-ADR-047):** day/week/month/all time on a Redis sorted-set read model rebuilt from `gift_sends`, caller's place and place changes, migration 00007 (`leaderboard_closures`, `leaderboard_winners`, `LEADERBOARD_REWARD`): the relay closes finished windows each minute, pays weekly/monthly top-3 Coin rewards, Hall of Fame + titles. **Packs bought with Coins (GL-ADR-057, 2026-12-02):** migration 00010 `pack_orders`, `SALES_SINK`, saga `packbuy.v1` (debit → Cosmetics grant → complete; refund on refusal), `POST/GET /v1/pack-orders`. **Leaderboard push (GL-ADR-055, 2026-12-02):** relay hint `rt:live:board` → live lane `GET /live/board` (no data, coalesced 1/s) → open pages refetch. **Live moderation (GL-ADR-048):** moderators (Broadcast role + ticket + live socket role), panel API with active bans/timeouts/removals, lane message deletion; web chat line menu and studio panel. **Observability (GL-ADR-049, moved to `libs/go/platform/obs` by GL-ADR-050):** obs in Commerce + Broadcast (JSON logs, OTel traces, Prometheus metrics on loopback, breakers), Commerce outbox dead letters + replay, SLOs in `docs/architecture/slo.md`, compose profile `obs` (Jaeger, Prometheus, Grafana). Web: TikTok-style gift sheet (hover plays in the tile, closes after a send), Coin top-up dialog, `/app/wallet/topup/return` | `services/commerce` |
| Payment Service (GL-ADR-053/058/059) | IMPLEMENTED (2026-12-02) — :8096, schema `payment` (migrations 00001–00003). Internal routes (`X-Glitch-Internal-Key`): intents idempotent on `(owner, owner_ref)` (create / find by owner_ref / read with refresh / cancel), refunds (`Idempotency-Key`, one live per intent, operator retry), card vault (`payment_methods`, holder USER/COMMUNITY), dead letters. Public: only `POST /v1/webhooks/payos` via Traefik (HMAC verified, inbox `provider_events`, 200 at once). Simulated card (test cards …0002 declined, …9995 no funds) and PayOS (`cmd/payos-mock` with fault injection). Worker (`cmd/outbox-relay`): owner callbacks + event bus (SNS → Notification `PAYMENT`), webhook inbox, refunds with backoff, reconciler (unknown links, PSP down, late success). History `intent_transitions`, PSP log `provider_calls`, Prometheus alerts `rules/payment.yml` → Slack (GL-ADR-060). Owners: Commerce top-ups and Subscription invoices | `services/payment` |
| Shared Go platform (GL-ADR-050/051/054) | IMPLEMENTED (2026-12-02) — `libs/go/platform`: `obs` (in all 13 Go deployables), `events` (CloudEvents binary mode + traceparent through the outbox: Broadcast, Commerce, Payment publish; Notification and Community consume with the trace), `saga` (durable orchestrator; Commerce `topup.v1`: attach intent → await payment → credit, reverse compensation; state in `commerce.saga_instances` / `saga_steps`, migration 00009). Fitness functions `tools/arch-check.mjs` + `tools/contracts-check.mjs` in CI (GL-ADR-052) | `libs/go/platform`, `tools/` |
| Live lane (GL-ADR-041) | IMPLEMENTED (M5, 2026-11-30) — separate command `services/realtime/cmd/live` on :8095 over `redis-live` db 0: ticket verify, chat (1/s + slow mode, bans), reactions bucketed 250 ms, approximate viewers (per-node 15 s TTL), `ended` frame closes sockets. M7 (2026-11-30): busy rooms (200+) flush shared `batch` frames every 100 ms; replicas on :8095/:8195 behind Traefik `live.localhost`; `BAN_WATCH` closes the removed viewer's sockets; opt-in pprof `LIVE_PPROF_ADDR`. Baseline `docs/perf/glint-live-baseline.md`. Web `/app/live`, `/app/live/studio`, `/app/live/{id}` (hls.js 1.6.19), Live now shelves | `services/realtime`, `apps/web/src/components/live` |
| `services/subscription` (:8086) | IMPLEMENTED — subscription-api-plan #1–#16: public plan catalogue, billing overview (user/community), subscribe/change-plan/cancel/resume with If-Match, transitions, invoices, usage, payment simulator (flag), internal entitlements resolve + quota reserve/commit/release; `cmd/worker` (lifecycle, reservations), `cmd/outbox-relay` | 7 migrations (00007: one current subscription per subscriber, one open invoice per subscription, due sweeper index, catalogue seed FREE/PLUS/COMMUNITY_FREE/COMMUNITY_PRO); #13–#16 consumed by Community (owned communities, channels, member_limit) and Messaging (attachment size, monthly upload storage), fail closed → 503; payments through the Payment Service since 2026-12-02 (GL-ADR-059): saga `invoicepay.v1` (migration 00009, `saga_instances`), card routes proxied to Payment's vault after authorisation, callback `POST /internal/v1/payment-events`; `cmd/worker` also ticks sagas, renews with derived keys and sweeps orphan attempts (metrics :9286) |
| `services/realtime` (:8084) | PARTIAL — RT1/RT2 core IMPLEMENTED | no DB; `POST /v1/tickets` (Redis `rt:ticket:{sha256}` 30s, GETDEL single-use), `GET /ws` (coder/websocket, ticket-only, origin allowlist), protocol v1 `hello/ping/sub/unsub/ev/resync/reconnect`, Community `#58` batch authz (5s cache), sharded hub with encode-once fan-out, bounded queue → `resync`/4008, Redis reconnect → `resync`, `reauth_required` 60s before token expiry → `reauth {ticket}` (same user) else close 4401, `typing` (subscribed channels, 3s throttle, ephemeral `rt:ch`), presence `pres:u:{uid}` (TTL 75s) + `POST /v1/presence/query` (≤100 ids, unknown when Redis is down), graceful drain, implicit per-user stream `rt:user:{uid}`, community stream `rt:comm:{cid}` via `sub {community_ids}` (Community #65). Not yet: admission, stats |
| Outbox tables (`<schema>.outbox_events`, `consumer_inbox`) | IMPLEMENTED | All five services write in the business TX and run `cmd/outbox-relay` (LISTEN/NOTIFY + poll) to Redis `rt:*` and/or SNS (LocalStack) |
| SNS/SQS/S3 on LocalStack | IMPLEMENTED (local) | Topic + per-service queues with DLQs and `event_type` filter policies (`deploy/docker/localstack/init/01_bootstrap.sh`); relays publish to SNS; Notification, Identity, Messaging, Community and Subscription consume SQS; S3 for avatars, community assets and message attachments |
| Real AWS Cognito | IMPLEMENTED in `live/dev` (applied by the owner) | [modules/cognito](../../infra/terraform/modules/cognito/main.tf); state lives outside the repo |
| Redis | IMPLEMENTED (local) | Compose Redis for Realtime pub/sub (`rt:ch/user/comm:*`), WS tickets, presence `pres:u:*`, typing, slowmode/rate limits; a 6-node Redis Cluster backs the read-through cache (`platform/cachex`) |
| `libs/py/glitch_ai` | IMPLEMENTED (phase A) — capability ports (chat, embedding, speech), Ollama + Fake adapters, `ProviderRegistry` by task profile (timeout, retry before first token, circuit breaker, per-provider concurrency gate, fallback), evidence packing, citation validation, Redis budget + rate limit, Cognito verifier, Community/Identity gRPC + Messaging clients, SQS consumer. Bedrock/Meta/Piper adapters PLANNED | [ai-platform-foundation.md](ai/ai-platform-foundation.md); 33 unit tests |
| `services/search` (:8090) | IMPLEMENTED (phase A, AI-2) — `GET /v1/search` (BM25, ACL via Community `ReadableChannels`, hydrated from Messaging), `POST /v1/ask` (SSE, hybrid BM25 + kNN, two ACL layers, citations, abstain without a model call, fallbacks, caches, budget, audit), cancel/feedback, `POST /internal/v1/retrieve`, `search-indexer` (SQS `glitch-local-search`), `search-chunker` (conversation windows → `int8_hnsw` vectors, consent-gated), `search-cli` (es-init, backfill, chunk-once). Models via native Ollama (`qwen2.5:7b-instruct`, `bge-m3`) | 1 migration (schema `search`); Elasticsearch 8 + ICU (Compose profile `ai`); 34 unit + 8 integration tests (Postgres 17 + Elasticsearch 8 testcontainers); web panel + community AI settings. Eval set and 1M-message benchmark NOT RUN |
| ELK logging, QA (AI-3), Catch-up (AI-5), OME media, Moderation, Recommendation | PLANNED | docs only ([ai/](ai/)) |
| Kubernetes / Helm / Gateway API | PLANNED | no `platform/` tree |

## 3. Request and auth flow (as implemented)

```mermaid
flowchart LR
  B[Browser :3000] -->|"session cookie"| W[Next.js BFF apps/web]
  B -->|"public auth + Bearer calls"| T[Traefik api.localhost]
  W -->|"server-side, IDENTITY_INTERNAL_URL :8081"| I[Identity]
  T -->|"ForwardAuth"| GA[gateway-auth :8080]
  T -->|"/identity strip"| I
  T --> C[community C1 APIs]
  T --> M[messaging M1 messages]
  I -->|"SignUp/InitiateAuth/..."| CG[(AWS Cognito - real)]
  GA -. "JWKS (jwks mode)" .-> CG
  I -. "JWKS re-verify" .-> CG
  I --> PG[(Postgres schema identity)]
  I -->|"avatar presign"| S3[(LocalStack S3 glitch-local-assets)]
```

- **Authentication** = Cognito. Identity proxies `register/verify-email/resend-verification/login/forgot-password/confirm-password-reset` ([mux.go:75-80](../../services/identity/internal/adapters/inbound/http/mux.go#L75-L80)); it never stores passwords.
- **Edge verification** = `gateway-auth` checks the Bearer access token (`token_use=access`, `client_id`, issuer, RS256, expiry) and sets `X-Glitch-Subject/Issuer/Token-Use`. JWKS outage → 503, bad token → 401.
- **Service verification** = Identity re-verifies the same token and rejects mismatching forward-auth headers ([auth.go](../../services/identity/internal/adapters/inbound/http/auth.go)). The principal is `(issuer, subject)` → `identity.user_profiles` (`UNIQUE (oidc_issuer, oidc_subject)`).
- **Authorization** = per-use-case checks in Identity (own profile, ACTIVE status). Community uses `EvaluateBase`/`EvaluateEffective` for MANAGE_COMMUNITY, channel/role mods, invites, VIEW_AUDIT_LOG; ownership transfer is owner/recipient gated with re-auth; Messaging calls Community `#57` (cache TTL 5s, fail-closed on writes). Internal `#58` check-batch and `#60` memberships IMPLEMENTED; `#61/#62` still PARTIAL.
- **Internal APIs** Identity `/internal/users/*` and Community `/internal/v1/authz/check` + `/internal/v1/channels/{id}` use `X-Glitch-Internal-Key` (constant-time compare; 503 when unset). Traefik routes `/identity/internal` publicly without ForwardAuth; Community internal is host-to-host only (not on Traefik public router).
- **Refresh tokens** stay in the NextAuth HttpOnly JWT cookie; the browser session exposes only `accessToken` and onboarding flags.
- Web middleware gates `/onboarding*` and every `/app/*` page ([middleware.ts](../../apps/web/src/middleware.ts)); the fixture bypass is removed. The browser holds no Cognito token: `/api/auth/session` strips it and every API call goes through the BFF (`/api/gw/*`, `/api/bff/*`, `/api/messaging/*`).

## 4. Data ownership

One PostgreSQL instance locally; one schema + `<svc>_migrate` / `<svc>_app` roles per service ([01_schemas_and_roles.sql](../../deploy/docker/postgres/init/01_schemas_and_roles.sql)). No cross-schema FKs exist.

| Schema | Owner | Tables (migrations) |
|---|---|---|
| `identity` | services/identity | user_profiles, user_preferences, user_topic_interests, topic_catalog, user_blocks, user_sessions_audit, account_deletion_requests, outbox_events, consumer_inbox |
| `community` | services/community | communities, community_memberships, community_roles, membership_role_grants, channel_categories, channels, channel_permission_overrides, community_invites, invite_redemptions, member_ban_records, ownership_transfers, access_policy_audit, outbox_events, consumer_inbox |
| `messaging` | services/messaging | channel_sequences, messages, message_revisions, message_idempotency_keys, threads, message_reactions, message_reaction_counts, message_mentions, message_attachments, message_pins, uploaded_assets, read_cursors, message_retention_jobs, outbox_events, consumer_inbox |
| `subscription` | services/subscription | plans, plan_versions, plan_entitlements, subscriptions, subscription_transitions, entitlement_snapshots, usage_periods, usage_reservations, usage_events, invoices, invoice_lines, payment_simulator_events, payment_attempts, saga_instances, saga_steps, outbox_events, consumer_inbox (payment_methods deprecated, GL-ADR-059) |
| `notification` | services/notification | notification_preferences, notifications, notification_deliveries, outbox_events, consumer_inbox |
| `realtime` | (schema created by init SQL; no migrations) | — |
| `media` | services/media | media_sessions, media_user_leases, media_participants, media_publish_slots, media_moderation_actions, media_webhook_inbox |
| `payment` | services/payment | payment_intents, payment_methods, refunds, intent_transitions, provider_calls, provider_events, outbox_events (channels callback / bus) |
| `search` | services/search (Python, goose via `tools/migrate-all.ps1`) | search_projection_ledger, chunk_dirty_channels, knowledge_chunks, search_index_definitions, rag_query_audit, rag_answer_citations, rag_feedback, processed_events. Projections in Elasticsearch: `glitch-messages*`, `glitch-chunks*` |

Persistence pattern (GL-ADR-020), visible in [identity postgres/db.go](../../services/identity/internal/adapters/outbound/postgres/db.go): one `pgxpool` shared with GORM via `stdlib.OpenDBFromPool`; `SkipDefaultTransaction`, `PrepareStmt`; **no AutoMigrate**. goose migrations are embedded (`migrations/embed.go`) and run by `cmd/migrate` with the version table `<schema>.goose_db_version`. Enums are `text + CHECK`. IDs are UUIDv7 generated in Go.

## 5. Go service layout (actual)

```text
services/<svc>/
  cmd/api/main.go                 wiring (no internal/bootstrap package exists)
  cmd/migrate/main.go             goose up|down|status|version  (absent in realtime, gateway-auth)
  internal/config/                env parsing, DefaultPort
  internal/domain/<aggregate>/    entities, enums, invariants — no GORM/HTTP imports
  internal/application/<usecase>/ one package per use case, Handler struct with port fields
  internal/ports/                 repository/Cognito/email interfaces (identity only)
  internal/auth/                  JWT verify + principal context (identity)
  internal/adapters/inbound/http/ ServeMux routes, middleware, JSON errors {error, message}
  internal/adapters/outbound/     postgres (models/, mapper.go, *_repo.go), cognito, s3store, resendmail
  migrations/                     NNNNN_name.sql (+goose Up/Down) + embed.go
  tests/unit/                     package unit_test — in-memory fakes, httptest
  tests/integration/              package integration_test — testcontainers postgres:16-alpine; SKIPS when Docker is unavailable
```

Identity's application packages import `adapters/outbound/postgres` for `ErrNotFound` (see drift report).

## 5c. Membership Studio local preview (EXPERIENCE 05, fixture-only)

| Piece | Path |
|---|---|
| Gateway / personal explore | `/app/membership`, `/app/membership/personal` |
| Personal hub / usage / activity / invoices | `/app/profile/settings/membership/**` |
| Community hub / plans / usage / invoices | `/app/communities/[idOrSlug]/settings/membership/**` |
| Store + fixtures | `stores/subscription-preview-store.ts`, `data/subscription/*` |
| Pure reducers / selectors | `lib/subscription/{mutations,selectors,format,clock,quota,invoice-lab}.ts` |
| UI | `components/subscription/*` |
| Scenario Lab (DEV-only, no app nav) | `/ui-preview/membership-lab` → `components/subscription/lab/*` |

**Scenario Lab (EXPERIENCE 05B) + visual redesign (promptui4):** same Zustand store — clock jumps, quota reserve/commit/release, invoice PAID/VOID with `event_key` idempotency, append-only lab event log, 12 scenarios, deep-links into real hubs. Consumer Personal/Community plans use split live benefit previews + Plan Choice Dialog; lab is a 3-column visual playground (always-on preview, human scenario labels, Advanced inspector collapsed). Lab-only fields (`billing_epoch`, `event_key`, `operation_key`) stay off product pages. Discoverable by URL / Dev Lab footer link only.

**promptui3 fidelity (IMPLEMENTED):** gateway uses For You / For Your Community editorial tabs (membership pass + cover-led community picker); `EntitlementComparison` wired under OwnedSpaces / Capacity previews on personal explore and community plans; DEMO MONTHLY pricing only; no Subscription HTTP.

**Limitations:** in-memory only; DEMO pricing; FREE = no subscription row; `scheduled_plan_version_id` / `next_transition_at` are preview extras for proposed `00007` (not claimed migrated). No Subscription HTTP, Stripe, payment-simulator, or BFF billing routes. Personal Plus never unlocks Community Pro caps (and vice versa). Mock clock has no `setInterval`.

## 5b. Messaging UI local preview (fixture-only handoff)

| Piece | Path |
|---|---|
| Route | `apps/web/src/app/app/communities/[idOrSlug]/(space)/channels/[channelId]/` → `ChannelViewport` |
| Viewport / list / composer / threads / pins | `components/community/workspace/channel-*.tsx`, `message-*.tsx`, `thread-panel.tsx`, `community-context-panel.tsx` |
| Store mutations | `stores/community-workspace-store.ts` (in-memory; refresh resets) |
| Pure mutations + DTO stub | `lib/community/messaging-mutations.ts`, `messaging-normalize.ts`, `messaging-mappers.ts` |
| Fixtures | `data/community/workspace-fixtures.ts` (busy/quiet/private/archived/announce/live shells) |

**Limitations (intentional):** no Messaging Service HTTP, BFF routes, WebSocket, S3, or remote persistence. Unread badges are approximate (`last_seq − last_read_seq`). Live Community hydrate does not replace messaging fixtures. Badge copy: “Local preview” / “SIMULATED CONNECTION”. Connection chrome is a local enum (`CONNECTED`…`ACCESS_REVOKED`) with Dev Lab toggles — not Realtime tickets or seq ACKs.

**promptui4 fidelity (IMPLEMENTED):** shared `components/realtime/*` (ReconnectBanner, SyncProgressNotice, AccessRevokedState, NotificationSyncIndicator, PreviewStateSwitcher); catch-up merge/dedupe by `channel_seq` + §8 event demo; ACCESS_REVOKED hides messages; `/ui-preview/connection-lab` dual-store independence — still no WebSocket/HTTP.

## 5c. Notification UI local preview (fixture-only handoff)

| Piece | Path |
|---|---|
| Center | `/app/notifications` → `components/notification/live-notification-center.tsx` (live, BFF `/api/bff/notifications`) |
| Bell popover | App Shell rail/mobile → `notification-bell-popover.tsx` (live; badge from `/api/bff/shell`) |
| Preferences | `/app/notifications/settings` → `live-preferences-panel.tsx` (#8–#10; Identity `notify_*` separate) |
| Lab | `/ui-preview/notification-lab` (fixtures), `/ui-preview/live-lab` (live screens with seeded cache) |
| Store / resolve | `stores/notification-preview-store.ts`, `lib/notification/preference-resolve.ts` |
| Fixtures | `data/notification/*` (types align with domain enums; Community world IDs) |

**Limitations (intentional):** no Notification HTTP, SNS/SQS, Redis `rt:user`, email, or browser push. Unread badge derives from `read_at` / non-`CANCELLED`. Preference precedence CHANNEL > COMMUNITY > GLOBAL is local only. Click-through ACL is fixture `target.access`, not Community authz.

## 6. Where to look before editing

| Change | Read first |
|---|---|
| Identity endpoint | `services/identity/internal/adapters/inbound/http/mux.go`, the use case under `internal/application/`, `internal/ports/`, matching `tests/unit/*_test.go`, feature notes `services/identity/{BLOCKS,SESSIONS,PREFERENCES,DELETION}.md` |
| New table / index | owning `services/<svc>/migrations/`, `adapters/outbound/postgres/models/`, [database-overview.md](../database/database-overview.md), [design-review.md](../database/design-review.md), GLITCH_03 entity entry |
| Web auth/session | [auth.ts](../../apps/web/src/lib/auth.ts), [cognito-token.ts](../../apps/web/src/lib/cognito-token.ts), [identity-url.ts](../../apps/web/src/lib/identity-url.ts), [contracts/auth-login.md](../../contracts/auth-login.md) |
| Web UI | `apps/web/src/components/ui/` (shadcn base-nova + Aceternity registry), `src/app/globals.css` tokens (`--glitch-*`, fonts Manrope/Syne/Geist Mono), [nextjs-bff.md](nextjs-bff.md), `apps/web/AGENTS.md` (Next.js 16 notice) |
| Edge routing | `deploy/gateway/dynamic/routes.yml`, `middlewares.yml` |
| Terraform | [README Terraform section](../../README.md), `infra/terraform/scripts/tf-dev.ps1`, `.cursor/rules/glitch-aws-change-control.mdc` |
| CI | `.github/workflows/ci.yml`, `tools/ci-affected.mjs` (hard-coded Go project list) |

## 7. Commands (verified to exist)

| Purpose | Command |
|---|---|
| Install | `pnpm install` (pnpm 10.20.0, Node 22 in CI) |
| One Go target | `pnpm exec nx run <svc>:lint\|vet\|test-unit\|test-integration\|build` (gateway-auth has no `test-integration`) |
| Web | `pnpm exec nx run web:lint\|typecheck\|test-unit\|build` |
| Python | `uv sync`, then `pnpm exec nx run glitch-ai:lint\|typecheck\|test-unit` and `search:lint\|typecheck\|test-unit\|test-integration\|build` |
| Search local | `pnpm services:db-ensure` (schema on an existing volume), `docker compose --profile ai up -d elasticsearch`, `pnpm search:es-init`, `pnpm search:backfill <communityId>`; Ollama runs natively (`ollama pull qwen2.5:7b-instruct`, `ollama pull bge-m3`) |
| Web unit tests (not in Nx/CI) | `cd apps/web && node --test --experimental-strip-types src/lib/<path>.test.ts` |
| Affected | `pnpm exec nx show projects --affected --base=main --head=HEAD`; `pnpm run affected:ci` |
| Local infra | `cd deploy/docker && docker compose up -d` |
| Host APIs | `pnpm services:run` / `services:stop` / `services:logs` / `services:migrate` (PowerShell, Windows). `services:run` also starts Messaging workers `outbox-relay` and `asset-scanner` (logs `run-logs/messaging-<worker>.log`; the scanner exits when S3 is unset) |
| Terraform static | `terraform fmt -check -recursive` (in `infra/terraform`), `terraform init -backend=false && terraform validate` per root |

Toolchains pinned: Go `1.25` per `go.mod`, Next 16.4.2, React 19.3, Nx 21.2.3, Terraform 1.9.8 in CI, Postgres 17 in Compose / 16 in tests.

## 8. CI ([ci.yml](../../.github/workflows/ci.yml))

`affected` (Nx) → `web` (lint, typecheck, test-unit, build), `python-services` matrix (ruff, mypy, pytest unit + integration with testcontainers, build; uv pinned) and `go-services` matrix (lint=gofmt, vet, test-unit, test-integration, build) → `terraform-static` (fmt, validate, grep assertions that `live/dev` has no LocalStack settings and `live/local` has no Cognito). No credentials, no plan/apply, no deploy job, no secret scanning, web `*.test.ts` not executed.
