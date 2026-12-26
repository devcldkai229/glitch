# GLITCH — Realtime Media & Voice Channels Master Design

**Date:** 27/11/2026 · **Revision:** 3 — repository-verified · **Status:** Proposed target architecture, ready for Phase 1 ADR · **Audience:** Product, Solution Architect, Claude Code

> Đây là master design, không phải báo cáo triển khai hoặc benchmark đã chạy. Tham khảo hai ảnh Discord do owner cung cấp: sidebar voice channel với participant và persistent call dock; màn hình chọn nguồn chia sẻ và quality. Không sao chép artwork/UI Discord. Đối chiếu source, migrations, existing Media/Realtime/Community contracts trước khi chọn tên table, permission bits, endpoint hoặc thay đổi service. Không tạo một media stack trùng lặp với phần đã có. Tài liệu đồng hành: `GLITCH_Store_Cosmetics_Master_Design.md`, `GLITCH_Gaming_Platform_Master_Design.md`. Không provision AWS hoặc dùng dịch vụ trả phí khi chưa được duyệt.

> Revision 2: áp dụng review do owner cung cấp. Chỉ một business deployable mới (Media Control; repo hiện không có Media service); LiveKit là hạ tầng media. Mọi deployable mới cần ADR. Không triển khai Media Reaction service hoặc signaling proxy riêng.
>
> Revision 3: đã đối chiếu repo (27/11/2026), chưa chạy benchmark.
> - **Đã xác nhận trong repo:**
>   - `OpTyping` ở `services/realtime/internal/adapters/inbound/ws/session.go`.
>   - `WS_MAX_SUBS` mặc định 100, cấu hình được.
>   - Traefik ForwardAuth qua `services/gateway-auth` và GL-ADR-031 (DM 1-1, `messaging.direct_conversations`, `dm-eligibility` ở Identity) đều đã có.
>   - Quy ước CHECK `NOT VALID` → `VALIDATE` ở migration sau (Messaging 00014/00015, 00016/00017).
>   - Community channel CHECK hiện là `TEXT | ANNOUNCEMENT | LIVE`; bit quyền `bit(128)` dùng tới `START_LIVE`/`ADMINISTRATOR`.
>   - `AppShell` render trong từng page và `src/app/app/layout.tsx` chỉ trả `children`.
> - **Rev3 sửa bốn điểm:**
>   - mount media provider ở segment layout;
>   - nối DM_CALL với Messaging (internal API, tin SYSTEM do Messaging ghi, glare);
>   - bỏ lời gọi Realtime → Cosmetics trên hot path;
>   - chính sách chặn cho reaction ở v1.

## 1. Product scope và nguyên tắc

GLITCH là community-first realtime platform. Voice channel là địa điểm xã hội tồn tại lâu dài; call/session và media track là tài nguyên tạm thời. Người dùng click voice channel, thấy thành viên thật, nghe/nói, bật camera, share màn hình, xem nhiều stream và thả emoji/VFX bay trên video như livestream. Không yêu cầu Electron/native client cho chức năng web. Giữ trải nghiệm voice liên tục khi browse community, chat, Shop hay Gaming Hub. Không dùng ảnh/video giả thay cho media thật.

- Voice: join/leave/switch, mic mute, deafen, push-to-talk (chỉ khi app có focus trên web), voice activity, device selector, input test, per-user volume, noise suppression/echo cancellation theo khả năng browser. Speaker/listener và server mute độc lập local mute; không tự unmute người khác. Mặc định không tự bật camera/screen. Mic opt-in và nhớ preference an toàn.
- Camera: nhiều người publish cùng lúc, grid, active speaker, pin, spotlight, full screen; xem profile và moderation từ tile. Screen sharing: tab/window/monitor, audio nếu browser hỗ trợ, nhiều người share, xem chọn lọc; camera + screen độc lập. Cho phép xem video trong dock/mini-player; PiP native chỉ khi browser hỗ trợ, floating in-app là fallback.
- Reaction: emoji heart/fire/laugh/custom approved VFX trên một video/camera/screen hoặc stage toàn phòng; gửi nhanh, hiệu ứng bay lên/fade, không chèn vào media frames, không phải persistent message reaction. Hỗ trợ tắt/reduced motion, mute user, rate limit và accessibility; không bắt buộc mua asset để dùng reaction cơ bản.
- Voice channel text chat: dùng chính VOICE channel ID cho Messaging, VIEW_CHANNEL/READ_HISTORY/SEND_MESSAGES theo ACL hiện tại, độc lập CONNECT_VOICE. Không tạo companion channel hoặc chat database thứ hai. DM_CALL 1-1 thuộc phạm vi v1; incoming call toàn app, ringing, missed call, camera/screen/reactions theo quyền. Âm báo join/leave/live có tùy chọn tắt; AFK theo policy; mobile Safari hiển thị cảnh báo khi nền làm gián đoạn capture.
- Channel type `LIVE` hiện có (UI "Live sắp ra mắt", bit `START_LIVE`) giữ nguyên là broadcast một-nhiều, ngoài phạm vi tài liệu này; không đổi nghĩa hoặc tái sử dụng cho VOICE.
- Room status, live badge, member roster, stream preview chỉ khi authorized. Không capture thumbnail màn hình để lưu S3 mặc định. Không recording/transcription/AI analysis mặc định; nếu bổ sung về sau cần consent, storage retention, security và E2EE compatibility. One-to-many broadcast hàng nghìn viewer là workload riêng (LL-HLS/CDN), không đánh đồng với voice channel tương tác.

### Limits và entitlement (đề xuất, không phải quyền lợi đã chốt)

| Policy | Mặc định Free đề xuất | Plus/Community Pro |
|---|---|---|
| Voice room | Tối đa 25 người theo room profile | Có thể tăng sau benchmark, không tự động theo member_limit |
| Camera | 360p/720p30, tối đa 8 camera publishers | HD theo entitlement và capacity |
| Screen | 720p30, 2 simultaneous publishers | 1080p30/60 hoặc 1440p theo thiết bị, entitlement, capacity đã test |
| Reactions | Bộ cơ bản, giới hạn tốc độ | Cosmetic pack nếu có quyền sở hữu, cùng rate limit |
| Active connection | 1 interactive media lease/user toàn app, nhiều tab quan sát | Tương tự, device transfer rõ ràng |

Giới hạn cứng nằm ở server admission + SFU room config nếu hỗ trợ. Entitlement resolver của Subscription là authority; Media lấy snapshot versioned với TTL/invalidation, không hardcode plan names. Nếu SFU không hỗ trợ hard cap theo nguồn/bitrate, phải có publish authorization/enforcement hook hoặc guard cưỡng chế qua RoomService + đo lường và kick/unpublish; không quảng cáo client constraint là security boundary. Lượng người được nhận vào room phải nằm trong tested envelope theo media mix; không bán unlimited video. Không thay đổi Subscription contracts tùy tiện.

## 2. Architecture, ownership và failure isolation

```mermaid
flowchart TB
  U[GLITCH Next.js persistent shell]
  G[Traefik / API gateway / BFF]
  MC[Media Control Go]
  RW[Realtime WS gateway]
  SG[Traefik ForwardAuth RTC route]
  SFU[LiveKit SFU node pool]
  TURN[STUN / TURN]
  RP[(LiveKit Redis)]
  CR[(Control Redis)]
  PG[(Media PostgreSQL)]
  BUS[SNS / SQS lifecycle]
  MW[Media Control reconciliation workers]
  C[Community ACL]
  I[Identity / Cognito]
  S[Subscription]
  M[Messaging DM authz]
  A[Cosmetics / Asset catalog]
  U -->|HTTPS| G --> MC
  U <-->|WSS events| RW
  MC --> C
  MC --> I
  MC --> S
  MC -->|internal DM membership| M
  MC -->|entitled effect ids at join| A
  BUS -->|dm.call.ended| M
  MC --> PG
  MC --> CR
  RW --> CR
  U -->|WSS signaling| SG --> SFU
  SG -->|ForwardAuth /internal/rtc/admit| MC
  U <-->|SRTP UDP preferred| SFU
  U <-->|TURN fallback| TURN --> SFU
  SFU --> RP
  MC -->|RoomService API private| SFU
  SFU -->|signed webhooks| MC
  MC --> BUS --> MW
  MW --> PG
  MC -->|authorized roster projection / lifecycle| RW
```

| Boundary | Owns / responsibility | Không owns |
|---|---|---|
| Community Service (existing Go) | Channel type VOICE, category, ACL, member role, moderation authorization, room settings desired state | SFU connection, media bytes |
| Identity (existing) | User identity, account status, privacy; Cognito auth | Device audio/video sessions |
| Subscription (existing) | Plan and entitlement policy | Stream runtime |
| Media Control (Go) | Logical media session, admission lease, room mapping, effective media grants, moderation execution, join/leave/switch, SDK tokens, verified webhook ingest | RTP, chat persistence, cosmetic prices |
| Traefik ForwardAuth (existing infrastructure) | Forward WSS handshake authorization to Media Control; protect every public RTC signaling route; prevent direct bypass | Existing upgraded sockets, RTP, business authorization truth |
| LiveKit SFU (self-hosted, Go binary) | WebRTC negotiation, track transport, congestion control, subscriptions, active speakers, forwarding | Business ACL source, store, messages |
| Existing Realtime gateway (Go) | Authorized delivery, roster subscriptions, reaction WS op following OpTyping, rate limits, adaptive batching, ephemeral fanout; reads only the Media Control roster projection (membership, fence, allowed effect ids) | Media authority, durable purchases, asset ownership lookups, block graph |
| Messaging (existing Go, GL-ADR-031) | DM conversation membership (new internal read API for Media Control), DM call outcome as one SYSTEM message in the conversation (consumes `dm.call.ended`, idempotent by call id) | Call state, media, ringing |
| Media Control workers (same deployable v1) | Webhook reconciliation, expire reservations, repair orphan seats, ring deadlines, coarse metrics | Hot path RTP; durable billing metering deferred |
| Assets/Cosmetics (existing/proposed) | Approved sticker/emoji/effect assets, ownership/license, manifests, signed/public delivery policy | Media transport |

Không tạo shared write database. PostgreSQL có owner schema/db, credentials độc lập (local có thể cùng instance); không cross-service FK/JOIN. Dùng Redis hiện hữu của Realtime cho reaction, roster projection đọc theo contract do Media Control ghi; tách namespace/budget, không thêm Redis deployment chỉ cho reaction. Không lưu từng emoji vào PG. LiveKit Redis riêng khỏi Realtime/Matchmaking Redis trong production; local có thể namespace nhưng phải load-test isolation. Media Control có bounded worker queues, connection pool, timeout/circuit breaker riêng. SFU và TURN có dedicated node pools, không đặt chung with game runtimes/messaging. Existing Media service nếu đã có phải được mở rộng đúng ownership, không duplicate.

### Data paths

- Signaling: browser SDK qua WSS đến Traefik ForwardAuth rồi SFU; SDP/ICE negotiation. Media: browser capture → encode → DTLS-SRTP/WebRTC → SFU → subscribed receivers → decode/render. SFU forward selected quality layers, thường không transcode. UDP ưu tiên, ICE/TCP hoặc TURN/TLS fallback khi cần. WebRTC audio là Opus; video codec chọn theo compatibility (VP8/H.264 baseline; VP9/AV1/SVC chỉ khi đã verify browser + CPU/GPU). Không RTP qua Next.js, Messaging, DB, SNS/SQS hoặc generic WS.
- Reaction: WebSocket command vào server authenticated; validate current room/track/policy → authorized fanout event; overlay render tại browser. Không đốt CPU GPU server để ghép emoji vào video.
- Durable: outbox events qua SNS/SQS cho lifecycle, ACL updates, reconciliation/lifecycle. Durable usage aggregation deferred. Duplicates/reordering expected, idempotent consumers. No synchronous dependency on billing or reactions during RTP forwarding. Presence projection không phải authority cho admission.

## 3. UI/UX design system

Visual direction: GLITCH dark-first premium, compact chat/voice navigation, expressive art nhưng media content là hero. Không làm dashboard toàn cards. Reuse existing tokens, shadcn components, icons. Proposed fallback values if no token: neutral dark surfaces, active/selected contrast, green for connected, amber reconnecting, red for explicit disconnect/blocked; meaningful status plus text/icon (not color-only). Spacing 4/8/12/16/24 px, 36–44 px control targets (touch >=44), compact participant rows, responsive keyboard focus, tooltip, screen reader labels.

| Surface | Expected UX |
|---|---|
| Channel sidebar | Speaker icon, lock, count/capacity, actual members indented under room, speaking ring, mute/deafen indicators, live camera/share badge. Current room highlight; invite action contextual; private unauthorized rooms absent. Lazy/virtualize large member lists. |
| Persistent voice dock | Connected / Connecting / Reconnecting / Disconnected status, community + channel breadcrumb, network quality button, disconnect; camera, screen share, activity shortcut if available, reaction/sound controls, mic/deafen and device menu. Mounted above route tree, does not remount on navigation. |
| Voice room stage | Adaptive grid or focus mode, hero screen/video tile, camera strip, avatars for audio-only. Active speaker outline, pin local-only; optional moderator spotlight scoped to room. Viewer quality menu, fullscreen, floating mini-player. No layout shift as tiles appear. |
| Screen share setup | Explain source selection; invoke browser picker from click, then preview/quality controls; native capture prompt cannot be replaced or enumerated by custom web UI. Show supported tab audio only when available; no fake toggles. Stop-sharing remains visible. |
| Reaction tray | Hover/click or accessible shortcut, quick emoji, owned effects if supported; targeted stream clearly indicated. Floating animations on video overlay, count bursts as ×N, no blocking controls/subtitles. Reduced motion uses small static emoji and counter. |
| Devices/settings | Input/output devices (output switch where supported), mic level test, camera preview, echo/noise settings, PTT focus warning, video/network info. Stop preview tracks on close. |
| Errors | Actionable mic denied, device missing, autoplay blocked, room full, no network, kicked/banned, share ended by OS; no fake connected state. Offer retry, continue voice-only, lower quality, open device settings. |

Persistent `MediaSessionProvider` / SDK bridge outside page routes; avoid placing room instances in React page components or Redux serialization. **Repo constraint (verified):** `AppShell` is rendered inside each page, so anything mounted in `AppShell` remounts on navigation and would drop the call. Mount `MediaSessionProvider`, the incoming-call modal and the voice dock in `apps/web/src/app/app/layout.tsx` (the `/app` segment layout) or beside the existing `RealtimeProvider`; AppShell only renders a slot/portal target for the dock. Acceptance: navigating community ↔ DM ↔ settings ↔ Shop keeps the same RTC connection (no reconnect event, same participant SID). Local UI state (pin, volume, layout) independent of media room state; SDK state event adapter, batched updates and memoized tiles. Do not update full participant list at 60 Hz for audio levels; throttle and apply CSS classes. Cross-tab coordinator via BroadcastChannel + server lease (server is authority). Logout revokes lease/stops local tracks. Browser close best effort; server timeout/reconciliation handles crashes. Separate selected channel from connected voice channel. When user clicks another voice room, explicit transfer; navigating text rooms never implicitly disconnects. Game Activity can ask Media Control to switch match voice context with consent; never use public voice room for Werewolf secret groups.

## 4. Domain model / state machines

- Channel: `VOICE` is Community channel type, not LIVE broadcast. Camera and screen share are track sources in same room, not new channel types. Use separate `context_type` COMMUNITY_VOICE / DM_CALL / GAME_MATCH / GAME_PRIVATE_GROUP (game contexts enable only after authorization tests). Context id plus generation maps to opaque provider room name; never reuse old room name after close. Private contexts must not leak name, roster or activity to unrelated members.
- Media session: `ALLOCATING → OPEN → DRAINING → CLOSED` with `FAILED` terminal, empty grace 60s proposed; new generation after close. `OPEN` can have zero participants during grace. Room placement is LiveKit node selector/region routing, not custom assignment of live RTP to arbitrary replicas. Persistent row records logical generation; provider SFU room SID can change after crash, recover with explicit new generation.
- Participant admission: `RESERVED → CONNECTING → CONNECTED → RECONNECTING → CONNECTED` or `LEFT/EXPIRED/REVOKED/FAILED`. Each admission generation has immutable lease/fence in provider identity; actual connections have provider participant SID; ignore late event from old lease. `local_mute`, `deafened`, `server_mute` separate. Track: `PENDING → PUBLISHED ↔ MUTED → UNPUBLISHED/FAILED`; screen share ID stable within one share instance, republish after full reconnect may produce new track SID. Reactions attach share instance + track generation; old stream IDs never target new share accidentally.
- User can be admitted to only one interactive context at a time (unless future explicit spectator design). Acquire reservation for target with bounded TTL; mark old lease REVOKING and invalidate old handshakes, verify old participant removed before granting new lease (no overlapping interactive publishing); if target fails, release and offer reconnect to old room. No simultaneous two microphones. Redis fast projection, PG lease row/fence for durable invariant; TTL alone not proof of ownership. Lock order user then room (or deterministic ordered keys); atomic reservation and unique constraints prevent overbooking. Short bounded queues, no cross-service distributed transaction.

## 5. Main workflows

### 5.1 Join voice channel

```mermaid
sequenceDiagram
  participant U as Browser
  participant C as Media Control
  participant ACL as Community/Identity
  participant S as LiveKit
  U->>C: POST join (channel, device, idempotency key)
  C->>ACL: Authorize CONNECT/VIEW + policy version
  ACL-->>C: Effective permissions
  C->>C: Check entitlement/capacity; reserve seat + lease fence
  C->>S: Ensure room generation exists (idempotent)
  C-->>U: Short-lived room-scoped token + admission + RTC URL
  U->>S: WSS via Traefik ForwardAuth; ICE/DTLS
  S-->>U: Connected; publish mic only after consent
  S-->>C: Signed participant webhook
  C->>C: Confirm active lease; outbox event
  C-->>U: Roster update via existing Realtime
```

Use request idempotency, server resolves user from Cognito/BFF, no trust body user ID. Permission check is scoped channel including PRIVATE role overrides, membership/ban, account state. Room creation single-flight and unique open generation; if provider RPC times out after success, query by opaque room name and reuse. Admission reservation 20–30s proposed; only issue token after state committed. SDK connection/UI readiness distinct from webhook arrival; webhook lag must not prevent working audio; reconcile after timeout. Immediately project CONNECTING after committed reservation/join success (not CONNECTED); signed webhook or reconcile confirms CONNECTED, timeout removes pending. Roster from provider/client snapshot for joined room, server projection for sidebar. Voice deltas on rt:ch:{voice_channel_id}, never rt:comm; VIEW_CHANNEL required at subscription and delivery/invalidation, no private room metadata leak. Never expose token/SID to unauthorized client. Permission denied/room full returns typed errors, no empty allocated room leak. Browser mic denial can join listen-only if policy permits. Initial audio playback may need user interaction (autoplay). Join success does not imply mic enabled.

### 5.2 Publish camera / share screen

1. User explicitly chooses camera or Share screen, UI checks effective permission and capability; reserve publisher slot/source if hard caps require it. On screen click use `getDisplayMedia` directly in user-activation flow (if reservation awaits network first, preserve activation via preflight or second explicit click). Browser owns picker: tab/window/monitor and optional audio. HTTPS secure context except localhost dev. No enumerate other applications with arbitrary JS, no automatic capture/resume without consent. A Discord desktop-style preview grid of open applications isn't generally implementable on web.
2. Once selected, preview or publish through LiveKit SDK with source `CAMERA`, `SCREEN_SHARE`, `SCREEN_SHARE_AUDIO`; `MICROPHONE` independent. SDK `getUserMedia`/`getDisplayMedia` tracks; avoid double capture. Use source-specific permissions; screen audio requires screen video plus rights. Handle cancelled picker → release reservation. Screen content preset (text/detail vs gaming/motion), actual available quality shown, adaptive subscription. Screen video stop from OS `ended` event → unpublish screen video and related audio, free slot, notify roster. Camera can remain on. No screen media storage by default.
3. Subscriber explicitly Watch or auto-subscribe visible tiles according to policy; initially audio-only in sidebar, no hidden HD decodes. Pin one screen at high layer, thumbnail others; quality adaptation can reduce resolution/frame rate. UI shows actual received quality from stats, not requested tier. On network issue preserve audio first, reduce offscreen/screen secondary video, then suspend nonessential video. Stop tracks on explicit leave/logout; when switching devices replace track safely; release old camera/mic resources.

### 5.3 Leave, disconnect, kick, ban, switch

- Normal leave: client stops publishing/disconnects; Media marks lease LEFT idempotently; removes projection, frees seat, closes room after empty grace. Browser killed: provider disconnect webhook, periodic reconcile, TTL cleanup. Do not mark user LEFT based on single lost heartbeat during grace.
- Reconnect: SDK attempts resume/ICE restart; UI shows Reconnecting, no duplicate join/entrance. If full reconnect needs new authorization, ForwardAuth verifies active lease, Media issues token only after policy check; reconnect replaces stale participant SID, dedup lifecycle (future usage). After grace (30s proposed) issue fresh join if authorized; no auto-restart screen capture when browser ended stream. On SFU crash, connected calls on node interrupted; allocate new generation and have authorized clients rejoin; cannot promise transparent migration or no lost frames.
- Server mute: Community authorizes moderator, Media updates allowed publish sources/track permissions and stops existing microphone publication as needed. Server mute cannot be undone by local toggles; remote unmute disabled unless explicit consent. Kick removes participant and revokes admission, may allow rejoin according to policy; ban/block access updates policy fence and denies admission. Track/room snapshot reconcile verifies actual provider state, retry with bounded backoff. Moderation audited.
- Security caveat: LiveKit self-hosted `RemoveParticipant`/permission update does not invalidate already issued tokens (and SDK can refresh tokens). Short TTL alone is not strict revocation. For private rooms, reuse Traefik ForwardAuth on every public RTC signaling handshake, invoking Media Control /internal/rtc/admit; verify signed token and stable provider identity → participant/lease/fence binding on all join/resume/full reconnect handshakes, including refreshed tokens; block direct public signaling/alternate paths; keep provider administrative API private. Validate pinned SDK/protocol integration with tests. Existing live connection revocation needs RoomService update/remove and reconcile. If ForwardAuth coverage cannot be implemented or verified, do not claim strict revocation or launch sensitive rooms (e.g. Werewolf secrets); document residual window and alternative such as isolated room generation/key rotation. ForwardAuth fail-closed on missing ACL/lease truth for new joins, no stale positive decision after known revocation. Healthy existing calls continue if policy services unavailable except explicitly restricted sessions or expired policy deadline. No promise instantaneous revocation.

### 5.4 RTC admission enforcement — integration gate

- Route public WSS signaling `/rtc` (and any additional signaling/versioned paths in pinned SDK) via existing Traefik router + ForwardAuth; private `/internal/rtc/admit` uses service authentication and trusted proxy headers. Audit actual SDK paths, token transport (query/header), redirects, ICE restart and reconnect. Validate JWT signature, algorithm, issuer, expiry, roomJoin, room, subject and immutable identity mapped to active participant + device + lease fence. Do not rely on custom JWT claims surviving refresh; bind fence to provider identity, verify refreshed subject/room against database. Reject missing/ambiguous identity and stale fence. Do not log query strings/tokens in Traefik, traces or app. ForwardAuth timeout/error must deny new handshake.
- PG primary/strongly consistent lease read is security authority. Redis cache may help negative decisions/roster, never grant admission from stale positive cache. For ACL changes, invalidate durable grants before acknowledging moderation completion; re-evaluate ACL freshness for new handshakes. Ensure no direct public signaling endpoint, alternate routes, server API or unauthenticated bypass. UDP/TURN remain media transport, not alternative join route.
- ForwardAuth sees new HTTP upgrade requests, not frames on existing upgraded sockets. Kick/ban/transfer: revoke old lease first, remove/update participant via private RoomService; verify termination, retry bounded and alert. Race handshake already admitted before revoke: provider join webhook and reconciliation must remove stale identity; do not claim zero time window. Strict no-overlap transfer waits old provider removal and resolves outstanding handshake race (bounded admission ticket/handshake deadline + reconcile; if cannot verify fail closed for new session). For sensitive game/DM use cases, release only after test proves required security; otherwise isolate room generation and rotate keys where applicable. A live connection cannot be terminated by ForwardAuth alone.
- Benchmark separate ForwardAuth p95/availability and PG pool; reuse gateway-auth trust conventions, no new signaling proxy. Test initial, refreshed token, fast resume/full reconnect, old fence, expired token, concurrent transfer, kick during upgrade, spoofed forwarded header, direct SFU bypass and outage. Confirm actual behavior against pinned versions before claiming complete coverage.

### 5.5 DM voice/video call (v1)

`DM_CALL` is a distinct context, bound to DM call ID, not a public channel or shared community room. Only two authorized DM members may join. Call state `RINGING → ACCEPTED / DECLINED / MISSED / CANCELLED`; ACCEPTED → ENDED/FAILED. Ring TTL 35s proposed (30–45s configurable). No SFU room or seat during ringing. Caller/callee check current DM participant membership, blocks, allow_dm, account status and abuse limits at initiate and accept. No call notification to a blocked/unauthorized user; follow GL-ADR-031 and existing DM policy semantics, including allow_dm exceptions if any. Media Control creates call row; outbox → Realtime rt:user:{recipient} (private, authorized) → persistent incoming modal on any route. All devices get state update; first valid CAS accept/decline wins, others stop ringing. Caller can cancel, callee decline; deadline worker and accept lock same call row, late accept denied. Offline/missed call notification via existing Notification Service; one Messaging system entry keyed call ID + outcome, idempotent, no new message when duplicate. Never persist private audio or ring details in public stream.

- Authority wiring (Rev3):
  - **Who is in the DM.** Messaging owns this. Media Control reads it through a new internal route, e.g. `GET /internal/v1/dms/{conversationId}` → `{user_low_id, user_high_id}`, behind an internal key. The pair is immutable, so it can be cached.
  - **May they reach each other.** Identity owns this, through the existing `POST /internal/users/dm-eligibility` (blocks both ways, `allow_dm` with the friends bypass, account status). Media Control calls it at ring and at accept. Identity unavailable → refuse (fail closed). Media never reads either schema.
- **Missed/ended call line in the DM.** Media Control writes `dm.call.ended {call_id, conversation_id, outcome, duration_s, caller_id}` to its outbox (durable, SNS). Messaging consumes it and inserts one `kind = SYSTEM` message in the conversation through its normal send pipeline. `client_message_id` is derived from `call_id`, so a redelivered event is a no-op. The DM inbox, unread badge and realtime fan-out then work unchanged. Media Control never writes Messaging data.
- **Ring delivery.** Ringing, accept/decline and call state go to `rt:user:{id}` of both participants (the same private stream DMs use). Reactions during a DM call also go to both `rt:user` streams: a DM has no subscribable `rt:ch`.
- **Glare.** If B rings A while A's ring to B is still active, the partial unique index on `(conversation_id)` for RINGING/ACCEPTED holds. The second request returns the existing call and accepts it on B's behalf (as Messenger and Discord do), instead of `BUSY` or an error.
  - Same conversation, same caller, repeated ring → idempotent: the existing call is returned.

On acceptance, reserve both users' leases with deterministic user-ID lock order and short reservation TTL; if busy, show explicit switch/decline, no silent disconnection. Do not hold locks while calling provider. If transfer needed, complete revocation before issuance; on partial failure release reservations, mark FAILED with reason and tell both. Only one room generation per call; issue separate scoped tokens to each party after committed grants. Realtime private updates to both, connect with camera off unless explicit consent; screen share, reaction overlay and mute same semantics. End either side → terminate call, revoke both grants, remove room and persist final outcome; transient reconnect grace does not count as missed call. Recheck block/policy on reconnect and active invalidation. No auto-answer or automatic camera enable. Busy state privacy: return generic unavailable if not entitled to presence details.

### 5.6 AFK, mobile and audio cues

- AFK configurable, default proposal 15min alone/idle with no active watching or publishing, warning before disconnect (60s), explicit keep connected; do not equate silence/muted mic with inactivity. Optional AFK channel move only if authorized and enabled; do not move DM or match secret groups. Server uses coarse activity signals with grace/TTL, no raw input telemetry. Timer worker idempotent, validates lease fence before leave; user activity cancels pending action.
- Join/leave/share-start sounds local, respect user settings, deafen, autoplay and accessibility; dedup by transition/event ID; no repeated sound on reconnect or initial roster sync. Incoming call sound respects DND and notification settings.
- iOS Safari/background behavior varies by version/OS; detect visibility, track ended/mute and RTC health, warn when capture suspended, retry on foreground with permission; never promise background mic. No forced auto screen recapture. Test mobile Safari actual device, headset routing and permissions.

## 6. Live reaction design — Realtime WS op, independent overlay

### Contract and routing

Authenticated WSS through existing Realtime gateway; new op (following `OpTyping` in `services/realtime/internal/adapters/inbound/ws/session.go`, verified) validates fresh Media Control roster projection including membership and lease fence, `REACT_IN_VOICE`, target room generation + share instance exists and visible, approved `emoji_id/effect_id`, room restrictions and max payload.

- **Ownership (Rev3).** Realtime never calls Cosmetics/Assets per reaction.
  - Basic emoji are a static allowlist shipped with Realtime config.
  - Premium effects are resolved once, by Media Control at join (and on `EntitlementChanged`), into `allowed_effect_ids` on the participant's roster projection.
  - The reaction op checks set membership in memory/Redis only. A stale projection fails closed for premium effects; basic emoji keep working.
- **Blocks (Rev3, v1).**
  - Private rooms and DM calls never admit two users with an active block between them. Media Control checks this at admission through Identity.
  - In community voice rooms, reaction bursts carry no sender identity (emoji + count only), so no per-recipient block filtering is needed. Realtime holds no block graph.
  - Named sender hints are a later feature: they then need per-recipient suppression from an Identity-owned projection.

Don't trust user_id, coordinates, count or timestamp supplied by client. Provider `canPublishData` false for ordinary users if not otherwise needed; no unvalidated client data channel bypass. LiveKit lossy data packets are an alternative for trusted ephemeral transport, but do not grant unrestricted publishData when server moderation/rate control required. Never use reliable transport backlog for stale reaction animation.

```mermaid
sequenceDiagram
  participant A as Viewer
  participant R as Realtime WS reaction op
  participant P as Media lease/track projection
  participant W as Realtime authorized fanout
  participant B as Other viewers
  A->>R: reaction command(client_event_id, target, emoji_id)
  R->>P: Check active membership/target/policy
  R->>R: Rate-limit + dedup + batch
  R-->>A: Accepted or rate-limited
  R->>W: ReactionBurst(room, generation, target, counts, expiry)
  W-->>B: Deliver only authorized watching recipients
  B->>B: Render overlay locally, expire after TTL
```

`ReactionCommand`: client_event_id UUID, context_session_id, generation, target_type ROOM/STREAM, target_share_id?, target_track_generation?, emoji_id (allowlist), optional client_seq. Server derives sender. `ReactionBurst`: event_id, session_id, generation, target_share_id, emoji_id, count, server_ts, expires_at (v1: no sender identity, see Blocks above). Routing: community voice → `rt:ch:{voice_channel_id}`; DM call → `rt:user` of both participants. No free-form HTML/URL/JS, no untrusted custom coordinates. Max command < 1 KiB proposed. Adaptive batching: send immediately for quiet rooms; enable 50–100ms batching only under measured burst threshold, with hysteresis and bounded queues. TTL 2s for transport; animation lifetime 1.5–3s. Sender optimistic local animation after local gate, reconcile accepted/rejected without duplicate echo. Ignore event after TTL, generation/target mismatch or duplicate. No replay after reconnect. Optional aggregate count for analytics in worker, not personal permanent history by default.

### Scale, abuse and client rendering

- Token bucket proposed 3 events/sec/user, burst 5, room 60/sec (profile-specific); atomic Redis script per shard, per-target budget; global rate limiter by user/device and gateway coarse IP cap. Redis or stale/missing roster → temporarily disable reactions, not calls; fail closed on ACL invalidation. Large room batching by `(target,emoji)` with counts, max event frame size. Bounded queues; drop oldest expired reaction burst when slow client, never block RTC or important ACL/control events. Realtime priority lanes, distinct send budgets; disconnect persistently stalled websocket, resync control snapshot on reconnect.
- Shard room fanout by session id, local connection subscription maps; Redis pub/sub or equivalent ephemeral routing across WS nodes, no durable queue for each reaction. Enforce authorization on subscribe and on invalidation/version mismatch; rt:ch:{voice_channel_id} roster routing; reaction audiences further narrowed to actual current members/viewers, no community-wide spam. Anonymous counted bursts in v1 make block partitioning unnecessary (see Contract). Batches must not leak private activity. Metrics sampled with bounded cardinality.
- Browser overlay anchored to stream tile with clipping, pointer-events none, coordinates randomized client-side (or seeded), CSS transform/opacity or Canvas 2D for dense effects. Max 12–20 simultaneous sprites per tile, merge overflow count, stop offscreen, pause hidden tab, reduced-motion static indicator, high contrast. PVFX Foundry use approved manifest, asset variants and local renderer, not full sprite atlas per event. Cache/preload only quick tray, sprite quality budget; premium visual effects not allowed to harm performance or reveal hidden room. Reaction overlay is not part of source capture and not recorded by default; if user shares the GLITCH tab itself it can of course appear in capture.

## 7. Data model — proposed entities, fields, indexes

Naming/type conventions adapt to existing migrations. UUID (existing generator), timestamptz UTC, bigint version, enum/check constraints per repo, JSONB only extensible policy/metadata not core query fields. Soft-delete only where lifecycle requires, never store raw access tokens, audio/video, SDP/ICE credentials or per-frame data. FKs within owner schema only; cross-service IDs logical references. All tenant scope derived from community/context; no new tenant concept without source check.

| Owner / entity | Core fields | Constraints / indexes |
|---|---|---|
| Community `channels` (existing) | `id, community_id, category_id, channel_type, visibility, permission_version, position, ...`; add VOICE type if absent | Existing ACL indexes; `(community_id,category_id,position)`; migrate enum without breaking TEXT/ANNOUNCEMENT/LIVE |
| Community `voice_channel_settings` | `channel_id PK, capacity, max_camera_publishers, max_screen_publishers, region_preference?, reaction_enabled, afk_timeout_sec?, afk_channel_id?, version, updated_at` | Local FK channel; capacity >0; source caps <= capacity; AFK target authorized within community; no companion channel |
| Media quality profile (v1 config, not DB table) | Versioned deployment config: profile_key, max_participants, camera/screen caps, bitrate/fps/resolution, max tiles | Validated against benchmark and entitlement resolver; persist applied profile snapshot in session; revisioned table deferred |
| Media `media_sessions` | `id, context_type, context_id, community_id?, generation, provider_cluster_id, provider_room_name, provider_room_sid?, region, state, quality_profile_key, quality_profile_snapshot jsonb, acl_version, entitlement_version?, opened_at?, last_empty_at?, closed_at?, close_reason?, version, created_at` | UQ `(context_type,context_id,generation)`; partial UQ `(context_type,context_id)` WHERE state IN ALLOCATING/OPEN/DRAINING (allow only after previous closed or explicitly separate handover state); UQ `(provider_cluster_id,provider_room_name)`; IX `(state,last_empty_at)` for cleanup; IX `(community_id,opened_at DESC)` for authorized audit |
| Media `media_user_leases` | `user_id PK, active_session_id?, active_participant_id?, device_session_id?, fence bigint, state, reserved_until?, updated_at, version` | Sole exclusive interactive lease authority. Persistent monotonically increasing fence (retain idle row); row lock/CAS, IX `(state,reserved_until)` for expiry; active pointers set atomically with participant; no separate participant active-user unique |
| Media `media_dm_calls` | `id PK, conversation_id, caller_user_id, callee_user_id, state, media_session_id?, ring_expires_at, accepted_at?, ended_at?, end_reason?, version, created_at, idempotency_key, request_hash` | UQ `(caller_user_id,idempotency_key)` within retry retention; partial UQ `(conversation_id)` WHERE state IN RINGING/ACCEPTED; IX `(state,ring_expires_at)` for ring expiry; IX `(caller_user_id,created_at DESC)`, `(callee_user_id,created_at DESC)`; caller != callee |
| Media `media_participants` (admission merged) | `id PK, session_id, user_id, device_session_id, lease_fence, provider_identity, provider_participant_sid?, state, idempotency_key, request_hash, effective_sources_mask, policy_version, reserved_until?, issued_at?, joined_at?, reconnect_deadline?, left_at?, leave_reason?, last_verified_at, effective_role, server_muted, version` | UQ `(user_id,lease_fence)`; UQ `(user_id,idempotency_key)` within documented retry retention; UQ `(session_id,provider_identity)`; IX `(session_id,state,joined_at)`, `(user_id,joined_at DESC)`, `(state,reserved_until)` for cleanup; fence identity immutable; no raw JWT; no partial active-user UQ (lease is authority) |
| Media `media_publish_reservations` | `id, session_id, participant_id, source, share_instance_id?, generation, state, reserved_until, created_at, version` | Partial UQ `(participant_id,source)` for active reserved/published; IX `(session_id,source,state,reserved_until)`; capacity counter atomic transaction or row lock, not COUNT-only race |
| Media `media_moderation_actions` | `id, session_id, actor_user_id, target_user_id, action, reason_code, reason_text?, permission_version, action_status, created_at, applied_at?, correlation_id` | IX `(session_id,created_at DESC)`, `(target_user_id,created_at DESC)`; restrict audit access; immutable audit record or append transition events |
| Media `media_webhook_inbox` | `provider_cluster_id, event_id, event_type, room_name, payload_hash, received_at, processed_at?, state, attempts, next_attempt_at?` | PK `(provider_cluster_id,event_id)`; IX pending `(next_attempt_at)`; retain limited sanitized payload if needed; verify signature on raw body first |
| Media `outbox_events` | `event_id PK, aggregate_id, aggregate_version, event_type, payload, created_at, published_at?, attempts,next_attempt_at` | partial IX `(next_attempt_at,created_at)` WHERE published_at IS NULL; event envelope version; consumers dedup in inbox |

User device preferences (input/output IDs browser-local and origin scoped, do not upload unnecessarily), local volume/pin/layout in browser storage; cross-device preferences (show reactions, reduced motion, default mute) Identity user_preferences or existing owner. No `media_nodes` DB hot metrics; LiveKit node registry/health is operational state, Prometheus for statistics; durable deployment inventory only if necessary. Reuse earlier media_channels/media_sessions/media_stream_grants/media_usage_intervals if present rather than parallel entities. Deferred tables: media_tracks, media_usage_intervals, media_usage_rollups, media_quality_policies and revisioned reaction policies only when audit/billing/product demand justifies. v1 tracks and source state from provider + bounded Redis projection; retain publish reservations for hard caps. No per-frame storage. Track durable audit optional; for large rooms use Redis/projected provider roster and store only required lifecycle/usage. Room counters not hot per frame. PostgreSQL partial unique constraints for active session per context and active DM call per conversation must match state machine; exclusive user access enforced solely by locked lease row + fence. In same local transaction participant creation/state update + lease pointer + outbox; idempotency replay revalidates current lease and request hash (never reissue revoked grant). Index query plans test with EXPLAIN ANALYZE and realistic cardinality.

### Redis keys / TTL (illustrative, cluster hash slot aware)

`media:{roomId}:roster` active snapshot/version with lease fence, ACL version, expiry, context generation, participant state and `allowed_effect_ids` (written by Media Control only; Realtime reads); `media:{roomId}:tracks` stream target map; `media:{roomId}:seat-reservations` sorted expiry; `media:{userId}:lease` cached fence, TTL <= auth freshness; `rx:{roomId}:bucket`, `rx:{roomId}:dedup`, `rx:{roomId}:batch` bounded; user rate bucket separately sharded and checked before room cap (no multi-slot Lua pretend atomic). Seat truth remains PG or a clearly fenced single room owner with durable reconciliation; do not use Redis TTL alone to authorize. PG outage fail closed new admission, existing media transport independent. Redis reaction outage drop reactions. Redis LiveKit outage is separate fault domain, test signaling/new room behavior and recover with official topology; do not assume existing media always unaffected.

### Repository migration and roster subscription

- Existing state (verified): `services/community/migrations/00004_channels.sql` constrains `channel_type IN ('TEXT','ANNOUNCEMENT','LIVE')`; role bits are `bit(128)` with names in `services/community/internal/domain/role/permission_names.go` up to `START_LIVE` and `ADMINISTRATOR`. Messaging already authorizes any Community channel id through the Community ACL, so VOICE text chat needs only Community to return VIEW/READ/SEND for VOICE channels.
- Add VOICE to existing TEXT/ANNOUNCEMENT/LIVE CHECK via new named superset constraint `NOT VALID`; remove old restrictive CHECK in same controlled migration after new constraint exists, then VALIDATE in a subsequent migration. NOT VALID still enforces new writes; rehearse on copy, lock_timeout, expand/contract application compatibility (all consumers understand VOICE before enabling writes). Rollback must not restore old restriction while VOICE rows exist. Verify actual schema/check names and migration convention.
- Audit used bit(128) including START_LIVE/ADMINISTRATOR; append free bits, do not renumber existing bits. Confirm defaults for @everyone, private override resolution and admin bypass semantics. VOICE text chat shares same channel id, Messaging uses normal ACL; CONNECT_VOICE is not SEND_MESSAGES.
- Sidebar clients subscribe `rt:ch:{voice_channel_id}` only for VIEW_CHANNEL-authorized channels, using existing subscription gate. The cap is `WS_MAX_SUBS` (default 100, configurable; verified in `services/realtime/internal/config/config.go`); for large communities prioritize visible/expanded channels and connected room, unsubscribe offscreen with bounded paging/snapshot. Never increase cap blindly or fall back to rt:comm. Channel ACL invalidation removes unauthorized subscriptions promptly; version/gap resync via authorized snapshot, stale permission deny. CONNECTING counts visible pending, not active connected. DM state via rt:user private stream, never public channel. No unauthorized metadata in initial channel tree, counts, push or roster cache.

## 8. Permission model, security and privacy

Proposed Community permission names (allocate unused bits after audit existing bit(128), don't overwrite 0–24): CONNECT_VOICE, SPEAK, PUBLISH_CAMERA, SHARE_SCREEN, SHARE_SCREEN_AUDIO, REACT_IN_VOICE, VIEW_VOICE_PARTICIPANTS (or VIEW_CHANNEL mapping), MUTE_MEMBERS, DISCONNECT_MEMBERS, MOVE_MEMBERS, MANAGE_VOICE. START_LIVE remains broadcast permission, not voice. Server ACL resolver computes user/role/member override semantics existing; MEDIA token receives minimal `roomJoin`, `room`, `canSubscribe`, allowed publish sources, no admin/record/roomList. Do not equate UI disabled button with security. Separate auth for SDK, RoomService API key stored server-side, scoped gateway admission, never reuse Cognito bearer in embedded game or media token. TTL proposal 60–120s initial join token, test SDK refresh and reconnect; log no JWT. Use WSS/TLS and WebRTC SRTP by default. v1 transport encryption only, not E2EE; server can access media, disclose clearly. Prioritize DM E2EE after v1, add LiveKit E2EE with authorized client key distribution/rotation, verify browser support and recording tradeoffs; don't claim default E2EE. No unauthorized recording; screen sharing displays consent/privacy notice and OS indicator. Minimize telemetry personal IDs; redact room names, TURN secrets, captured content; role-based admin access, retention proposal 30 days raw diagnostic traces, 90 days lifecycle audit subject to privacy requirements; deletion/anonymization flow. Verify webhook signatures using official SDK/raw body, replay protection + dedup; private admin endpoints, service auth/mTLS as appropriate. Separate game match voice authority with session roster and secret subgroup admission, no access across phases. Block/hide rules explicitly distinguish not seeing private room from local muting; block alone cannot imply ejection from shared public room without policy.

## 9. API / events (semantic contracts, not final route names)

| Method | Endpoint proposal | Behavior |
|---|---|---|
| POST | `/media/voice/channels/{id}/join` | Idempotent admission, effective capabilities, provider URL/token, lease/session id |
| POST | `/media/sessions/{id}/reconnect` | Recheck authorization/fence, issue fresh scoped grant if needed |
| POST | `/media/sessions/{id}/leave` | Idempotent release; no client-supplied identity |
| GET | `/media/sessions/{id}/snapshot` | Authorized roster, stream metadata, limits, snapshot/version |
| POST | `/media/sessions/{id}/publish-reservations` | Reserve camera/screen slot if needed; capability enforcement |
| DELETE | `/media/sessions/{id}/publish-reservations/{reservationId}` | Release canceled/ended share |
| POST | `/media/sessions/{id}/moderation/actions` | Server mute/kick/move; auth + idempotent execution; audit |
| POST | `/internal/media/livekit/webhook` | Signed provider event ingest; persist/dedup; async processing |
| WS | `media.reaction.send` | Validated ephemeral command, ACK/rate limit |
| WS | `media.roster.delta`, `media.reaction.burst`, `media.policy.changed` | Authorized subscription; versions/gap resync for durable roster, no reaction replay |

Response includes stable error codes `VOICE_FORBIDDEN`, `ROOM_FULL`, `ROOM_DRAINING`, `DEVICE_IN_USE`, `PUBLISH_LIMIT`, `POLICY_CHANGED`, `TOKEN_EXPIRED`, `CAPACITY_UNAVAILABLE`, `RATE_LIMITED`, `SOURCE_UNSUPPORTED`; distinguish browser permission errors client-side. HTTP 409 conflict/429 rate limit/503 capacity with retry-after/jitter as appropriate. No blind retry on 403. API auth/instrumentation use existing conventions. Event envelope `event_id,type,schema_version,producer,aggregate_id,aggregate_version,occurred_at,correlation_id,payload`. `MediaSessionOpened/Closed`, `VoiceParticipantConnected/Left/Revoked`, `MediaPublishStarted/Ended` (coarse lifecycle only), `MediaUsageFinalized (future)`, `VoicePolicyChanged` and existing `CommunityMembershipChanged/ChannelPermissionsChanged/EntitlementChanged/AccountRestricted`. Outbox same transaction as durable transitions, idempotent replay with version checks; webhooks best effort with retries, periodic ListRooms/ListParticipants reconcile under rate budget, no every-second global polling. Do not treat duplicate provider event as duplicate usage. No messages for individual audio frames, speaking ticks or reactions on SNS/SQS. Cosmetics CommunityEntrance/FirstMessageEffect use Store contract: voice presence can feed entrance eligibility but must not re-trigger on reconnect; reaction separate from paid arrival effect.

DM call API additions: POST `/media/dm/{conversationId}/calls` (ring), POST `/media/dm/calls/{id}/accept|decline|cancel|end` (semantic routes, adapt to repo), GET `/media/dm/calls/{id}` authorized snapshot, private WS `dm.call.changed` with version; no bearer credentials in event. `BUSY`, `RING_EXPIRED`, `CALL_ALREADY_RESOLVED`, `DM_FORBIDDEN` typed errors without disclosing blocked status (one code for "blocked you" and "unavailable", as in GL-ADR-031). Ring on a conversation already ringing from the other side returns the existing call as accepted (glare). New internal dependencies: Messaging `GET /internal/v1/dms/{conversationId}` (participants), Identity `POST /internal/users/dm-eligibility` (exists). Durable event `dm.call.ended {call_id, conversation_id, outcome, duration_s, caller_id}` consumed by Messaging (SYSTEM message) and Notification (missed call). Internal POST/GET `/internal/rtc/admit` follows Traefik method and trusted forwarded URI; 2xx only on verified allow, no cached positive authorization. Voice roster WS event remains on rt:ch, reactions use Realtime op; durable DM call state via outbox.

## 10. Performance design / SLO (P50, P90, P95, P99)

**Targets below are proposed acceptance objectives, not observed performance or LiveKit guarantees.** Measure each region/browser/network cohort; separate control latency from user consent time and actual media playout. P95 is percentile of eligible observations (95% at or below threshold), not average and not a guarantee for every call. Use merged histogram buckets across instances, never average per-pod percentiles. Retain p99, sample count, errors, timeout rate and quality guardrails; a service can meet latency target only by rejecting traffic, so report success/availability alongside latency. Baseline cohort: browser supported, same-region RTC, RTT client–SFU <=80ms, packet loss <=1%, no CPU throttling, 25 members/room or less, declared media mix and load envelope. TURN/TCP, cross-region, high loss and low-end devices separately reported; never exclude all slow traffic from global user experience metrics.

| SLI | P50 | P90 | P95 | P99 guardrail | Measurement |
|---|---:|---:|---:|---:|---|
| Join control API (auth+seat+token, warm room) | 60ms | 150ms | 250ms | 600ms | Client request → response; cold room separate, p95 <=600ms |
| Click join → RTC connected | 500ms | 1.2s | 2s | 4s | Excludes explicit permission waiting; includes signaling/ICE, client timers |
| Join → first audible remote audio | 700ms | 1.5s | 2.5s | 5s | Synthetic remote publisher already sending test audio; silence not failure |
| Audio mouth-to-ear | 150ms | 230ms | 300ms | 500ms | Lab audio time marker/loopback; WebRTC RTT alone NOT one-way latency |
| Camera glass-to-glass | 225ms | 350ms | 500ms | 850ms | Timestamped test pattern/optical comparison, clock sync/calibration |
| Screen share → first rendered frame | 500ms | 1s | 1.8s | 3.5s | After browser grants capture and target subscriber requests; also report total UX time |
| Screen glass-to-glass | 180ms | 320ms | 500ms | 900ms | Synthetic changing image/timecode, measure receiver render |
| Reaction send → authorized recipient renders | 100ms | 180ms | 300ms | 600ms | Distinct recipient, time sync/trace; includes batching/WS + UI frame; loss separately |
| Roster pending after join commit | 100ms | 250ms | 500ms | 1s | Commit → authorized sidebar CONNECTING, not actual RTC connection |
| Roster confirmed after RTC connection | 400ms | 1s | 2s | 5s | Provider connection → authorized sidebar CONNECTED; includes webhook delay, reconcile fallback measured separately |
| ForwardAuth (warm) | 30ms | 80ms | 150ms | 350ms | Gateway auth request → allow/deny; DB primary, load measured |
| DM ring event delivery | 100ms | 250ms | 500ms | 1.5s | Ring commit → online recipient modal; offline/push separate |
| Soft reconnect after network usable | 1s | 3s | 5s | 10s | Existing room/provider recovery; full reconnect/node failure separate |
| Known ban → media revoked | 300ms | 1s | 2s | 5s | Event committed → provider remove/update verified; blocked future handshake test separately |

These thresholds require owner review and benchmark adjustment. Hard security invariant: revoked lease cannot newly admit; not just percentile. Proposed monthly control availability 99.95% valid eligible join/control requests; join success >=99.9% in baseline cohort (exclude deliberate deny/cancel, report those separately); established-session transport availability 99.9% session-seconds with connected audio under supported conditions; measure node-failure minutes and user affected count. Reaction delivery >=99% unexpired bursts on healthy connection, intentionally lossy under overload; never cause audio QoE decline. Video freeze fraction p95 <=2% in supported baseline, audio concealment ratio p95 <=2%, post-recovery stale roster p95 <=2s. Define exact denominator (active expected media playout, exclude intentionally muted/paused tracks, report policy suspension separately). Screen text readability measured via actual resolution/fps and human/synthetic check, not solely latency. Render budget 60 FPS target (16.7ms/frame), p95 client frame duration <=33ms on named reference hardware; interaction latency monitor, long tasks and dropped frames. Measure WAN/relay cohort p95 with own envelope and publish differences. Do not make commercial SLA until measured sustained.

Error budget: 99.95% monthly ≈ 21.6 minutes per 30-day month for time-based availability; request-based availability uses eligible request count rather than minutes. Multiwindow burn-rate alerts (fast/slow) and pause risky rollouts if budget exhausted. Monitor SLO and errors by media mode, region, network path, release, client class, room size. Use counters + histograms with bounded labels; no user_id/room_id as Prometheus labels. Sample high-cardinality debugging traces separately with access/retention controls.

## 11. Capacity model / why SFU scales

P2P mesh of N participants would require each publisher to upload to N-1 peers; SFU typically receives one stream or several simulcast layers per publisher and forwards selected layers. Client upload grows with its own tracks/layers rather than peer count. But SFU outbound still grows with subscriptions: for all-to-all audio N*(N-1) forwarded edges; for video, `sum over subscribed source-receiver edges (selected layer bitrate)`. Video publisher ingress = sum of simulcast layers; forwarding packets, encryption and kernel overhead matter in addition to bits/s. SFU per-room CPU, NIC/PPS and client decode budgets matter more than simple CCU.

Illustrative conservative mixed room, not a benchmark: 25 participants, all 25 mic streams at 40 kbps payload budget, 4 camera publishers at 450 kbps selected receiver layer, 1 screen at 2 Mbps; assume all other 24 participants subscribe to each. Outbound estimate: audio 25*24*0.04 = 24 Mbps; camera 4*24*0.45 = 43.2 Mbps; screen 1*24*2 = 48 Mbps; total 115.2 Mbps before protocol/retransmit overhead, ~138 Mbps with illustrative 20% margin. Actual audio DTX, different layers, screen bitrate spikes, TURN relay, packetization and RTX alter this. 400 such rooms / 10,000 connected participants could need ~55 Gbps aggregate SFU outbound at this scenario, before further capacity reserve; not a single-node target. If every camera 720p/1080p subscribed, much more. Do not infer server count from NIC nominal speed alone. TURN relays add their own ingress/egress and CPU, price cross-AZ/internet egress separately. For large viewers only one screen with no camera, estimate fanout by actual subscribers, cap audience.

Capacity planning parameters:

| Profile | Participants / room | Typical publish mix | Stress test |
|---|---:|---|---|
| V25 voice | 25 | 25 mic pubs; DTX / 3–6 active talkers | All mics active, joins/leaves burst |
| H25 hybrid | 25 | 25 audio, 4 camera, 1 screen | 8 cameras, 2 screens, relay-heavy |
| G8 game party | 8 | 8 audio, optional 4 camera | Concurrent game client CPU/GPU |
| S50 stage (optional profile) | 50 | limited speaker/camera slots, audience subscribe | 50 viewers watching 1 HD share; explicit admission only after tested |

Proposed platform capacity milestones (not rollout feature cuts): test 100, 1k, then 10k concurrent connected participants with independent generators, mixed profiles and N-1 node loss; target 10k as load-test design point, not claimed support. Increase to higher CCU only with budget/capacity evidence. Distribute load across many room IDs and regions; separately test maximum single-room envelope. For a benchmarked safe node limit `R_safe` rooms at representative mix, target nodes >= ceil(peak_rooms/R_safe)+failure reserve; also size by max of CPU, NIC, PPS, memory, connection/room counts; keep 25–35% measured headroom. Room may consume uneven resources: weighted admission uses estimated publisher/subscriber edges/bitrate and LiveKit measured load. Reserve extra capacity for existing room expansion; never move live room merely to balance. If no safe node exists, reject new rooms with retry or suggest lower profile, not oversell. Scale-up warm nodes in advance for demand spikes; same room cannot automatically split across self-hosted SFUs. Large interactive stage beyond measured room cap requires architecture evaluation (cascaded SFU or broadcast mode), not more replicas alone.

### Adaptation and resource budgets

- Simulcast multiple camera quality layers; adaptiveStream select visible tile size, dynacast pauses unused layers. Screen quality preset prioritize text readability vs frame rate; use screen-specific layers only if codec/browser SDK supports and tested. Subscribe audio and visible tiles, pause hidden/offscreen; max high-quality focus tile, 4–8 medium thumbnails depending on client. No decoding dozens of 1080p streams. Device network/CPU constraint events feed quality adaptation; manual quality cap is upper preference, not guarantee. Audio priority and bandwidth reserve, use congestion control, avoid application retry storms. Lower secondary videos first, then thumbnails, then pause camera; never silently drop active screen audio if user expects it (show degradation).
- SDK stats: inbound/outbound bitrate, RTT, jitter, packet loss, jitter-buffer delay, frames decoded/dropped/frozen, quality limitation, audio concealment, candidate pair relay/direct, connect phases. Collect aggregates every 5–15s jittered, avoid every-frame telemetry. Redact private network addresses. Metrics pipeline independent bounded batches; client flush best effort only.
- Reactions: per-room event budget and local max overlays; user-visible animation no media compositing. For 60 raw reactions/sec and 25 recipients, raw 1500 deliveries/sec/room before batching. Batch by target+emoji where privacy permits, count bursts; capacity test concurrent popular rooms, not only normal usage. Drop expired before delivery. Message/chat QoS protected by separate lane or dedicated WS gateway pool if needed.

## 12. AWS / local infrastructure and scale-out

Local Docker Compose: LiveKit self-hosted + separate Redis for provider, Media Control, existing Realtime, PostgreSQL, LocalStack (S3/SNS/SQS for durable assets/events only), Traefik. Windows Docker Desktop: prefer single UDP mux `rtc.udp_port: 7882`, publish 7882/udp plus required signaling/ICE TCP ports; avoid mapping 50000–60000 unless measured need. Set `rtc.node_ip` to reachable host LAN IP where appropriate (verify config for pinned version, firewall and NAT); do not hardcode one developer IP. Configure advertised ICE address reachable by browser on host or LAN, don't advertise container-only 172.x IP. `localhost` is secure-context exception for dev; LAN/remote access needs trusted HTTPS. Test real two-device LAN + outside network, not only two tabs. Pin LiveKit and JS/server SDK versions. TURN/TLS needs trusted cert in production; local test config scoped to dev. Self-hosted LiveKit is real media server, LocalStack does not emulate it.

Production recommendation: region-based media pools (start ap-southeast-1 (Singapore) for Vietnam audience, validate RTT from actual Vietnam ISPs; extend when measured RTT/volume justifies), Go services on ECS/EKS/EC2 per existing infra, media SFU dedicated compute/network optimized EC2 or EKS dedicated node group. Follow official LiveKit networking/Helm guidance; direct UDP ports commonly 50000–60000 or configured UDP mux 7882, ICE/TCP commonly 7881, signaling 7880 behind TLS ingress, TURN/TLS configured external 443/5349 depending topology. Actual ports verify against pinned config, no broad open admin API. HTTPS/WSS gateway to signaling, public media ICE reachable per node, UDP/TURN route with compatible L4/NLB or direct advertised IP; generic HTTP ingress/Traefik must not proxy SRTP as HTTP. In EKS host networking/required ports may constrain one SFU pod/node; dedicate node pool, anti-affinity and subnet/IP capacity. API gateway cannot bypass admission on alternate provider URL. Secure RoomService private network and webhook endpoint; restrict inbound and egress, use IAM roles/secrets manager for production creds, no static API key frontend. LiveKit regional placement and Redis distributed config follow official supported topology; avoid one remote Redis latency bottleneck for all regions, plan independent regional clusters and control directory, test recovery. Existing room sticks to assigned region, late join uses actual session region, do not independently move each user to nearest SFU room. Use region selection based on participants and RTT, data residency and cost; allow explicit region preference for room before open. Multi-AZ for service pools/DB/Redis as supported, no claim live call survives node/AZ loss transparently.

Autoscale control services by request rate, p95 latency, queue lag, CPU; Realtime existing replicas/shards by accepted commands and fanout bytes/send lag; SFU by measured CPU + network in/out + packet rate + room load, node headroom, not only CPU or HPA replica count. TURN by concurrent allocations/throughput, connection failures. Separate SFU/TURN/Media Control autoscaling groups and quotas from Messaging/Game. Realtime shared pool protects chat/control via priority lanes and reaction-specific budgets; dedicated pool only with evidence + ADR. Scale-out with warm capacity, cooldown and hysteresis; scale-in only draining nodes that no longer accept new rooms, wait until sessions end; enforce maximum drain time with planned notification/rejoin if necessary. Use preStop/terminationGracePeriod and orchestration lifecycle hooks appropriate for SFU; don't assume K8s eviction or Spot interruption waits for rooms. Keep N+1 capacity, use on-demand for active calls. Rollout canary per region/new rooms first, avoid restarting active SFU pods, test version compatibility and rollback. Backup PG and restore; Redis/cache rebuild from authority; live RTP not backed up. S3/CDN for approved emoji/cosmetics assets, not active stream chunks. Track cost: instance hours, TURN relay and internet egress, cross-AZ, logs; meter per participant-minute and forwarded GiB, not fake unlimited free. Production provisioning only after owner approval.

## 13. Resilience / unhappy paths

| Failure | Behavior | Recovery / invariant |
|---|---|---|
| Duplicate join / double click / same user two tabs | Same idempotency request returns same admission; new device requires transfer | Locked user lease row + fence; old admission cannot reconnect |
| Room capacity race / 100 join at last seat | Only remaining seats reserved | Atomic counter/row lock, TTL + reconciliation; no overbook |
| Community ACL unavailable | New private joins fail closed unless explicitly validated safe policy; existing room continues within policy freshness bound | Recheck on recovery; known revoked always blocked |
| PG outage | No unsafe new admissions or ownership updates; connected RTP independent | Reconcile provider vs durable state, restore, bounded retries |
| LiveKit Redis outage | New allocations/signaling may degrade, existing behavior depends on topology | Isolate, restore, test; no unsupported guaranteed continuity |
| Realtime Redis / WS outage | Disable/drop reactions, no queue accumulation | Audio/video remain; show lightweight unavailable indication; reconnect no replay |
| Webhook duplicate/out-of-order/lost | Verify signature, idempotent state machine + fence | Periodic reconciliation, never reopen terminal old generation |
| Provider createRoom timeout | State remains allocating with bounded retry | Query by deterministic opaque room name; avoid orphan session |
| SFU node crash | Affected sessions lose transport | Reallocate new generation; clients rejoin, no duplicate usage; other nodes unaffected if dependencies healthy |
| Network switch / packet loss | SDK reconnect, quality drop, UI shows state | Grace period; full auth if needed; don't auto-restart ended screen track |
| TURN failure / UDP blocked | Try available supported transport; show connection error if no viable path | Redundant TURN nodes, probe UDP/TCP/TLS, monitor relay share |
| Browser closes or permission revoked | Stop relevant track, remaining media may continue | Release publisher slot, no stuck live badge; server detects expiry |
| Slow receiver / reaction spam | Drop expired/merge reaction frames, suspend hidden video | Backpressure; preserve control/voice; rate limit and moderator action |
| User banned while sharing | Block new admission immediately by fence; revoke sources/remove current participant | Verify actual provider state, retry and alert if not applied; audit |
| Subscription downgrade mid-call | Snapshot policy change, graceful quality reduction or enforce next publish; define explicitly | No silent unauthorized premium renewal; basic voice unaffected if permitted |
| Game runtime failure | Voice and chat unaffected | Gaming service independent; secret Werewolf group closes securely according to match policy |

Use deadline/timeouts, bounded concurrency, bulkhead pools, exponential backoff+jitter, retry only idempotent operations, DLQ for durable events and reconciliation for orphan state. Alert on stuck revocations/lease split-brain. Never use circuit breaker that grants access on security uncertainty. QoE fail-soft vs authorization fail-closed.

## 14. Observability and performance validation

OTel trace request→ACL→seat→provider create→token; include correlation IDs with sampled sanitized provider event identifiers, not content. Prometheus/Grafana dashboards: join/ICE outcomes p50/p90/p95/p99, time-to-first-audio/frame, reconnect distribution, voice packet loss/jitter/RTT, screen freeze and delivered layer, active rooms/participants/publishers/subscribers, track edges, bytes/PPS by node, SFU CPU/memory/GC/NIC drops, TURN ratio/allocation errors, reaction command rate/drop/fanout delay/expiry, webhook queue lag, revocation lag, stale seats, per-region saturation, usage rollup lag (future). Black-box synthetic call probes from regional networks with continuous test audio/video and periodic join. No raw speech/screen samples from real users. Separate telemetry budget so logs/metrics do not saturate media workload. Distinguish client FPS vs network delay; WebRTC getStats is diagnostic, not substitute for end-to-end latency instrumentation.

### Test matrix (evidence required)

| Layer | Test method | Acceptance |
|---|---|---|
| Control APIs | k6 ramp/spike/soak, warm/cold join, ACL cache miss, leave/switch/refresh | SLO at declared RPS; no seat duplicate, no unbounded queues; errors tracked |
| RTC media | Official LiveKit CLI load tools (`lk load-test`/`lk perf` depending pinned version), native SDK bots publish actual audio/video | Mixed V25/H25/G8, per-room limit, per-node saturation curve, packet loss and bitrate; generators not bottleneck |
| Browser UX | Playwright Chromium/Firefox/WebKit where supported; fake test media for automation + real capture devices manually | Two+ accounts/contexts, actual audio playback, camera, screen/window/tab, audio support, OS stop, permissions, fullscreen and PiP fallback |
| Latency | Synthetic audio marker and screen timecode, synchronized clocks, receive render instrumentation | Measured end-to-end p50/p90/p95/p99; sample count, cohort, confidence/variance |
| Network | tc/netem or equivalent on isolated test hosts; RTT 20/80/150/250ms, loss 0/1/3/5%, jitter, UDP blocked, TURN/TLS, bandwidth caps | Adaptive degradation, reconnect, actual QoE, no fake universal SLO |
| Reaction | Scripted WS users across room shards, 60/s cap stress, bursts and slow consumers | No unauthorized target, expiry/drop, UI FPS, audio SLO remains; rate-limit abuse |
| Security | Private room guess, forged identity, expired/replayed/refreshed tokens, bypass direct signaling, old fence after kick, webhook signature and duplicates | Zero unauthorized admission/track visibility; critical release blocker |
| Chaos | Kill SFU/Redis/control node, deploy drain, DB failover, network partition, worker backlog | Report affected rooms, recovery p95, no cross-room leak, no duplicate seats or active leases, other services protected |
| Mixed load | Concurrent Messaging, Store effects, game runtime, voice+camera+screen+reactions | No shared-resource starvation; compare baseline messaging latency/error SLO |
| Soak | 2h initial + 24h representative peak/variable load, repeated tab navigation/device switching | No growing memory/handles/RTC connections, stable GC and queues, no orphan leases; usage accurate when metering is implemented |

Proposed ramp: 100 participants → 1,000 → 10,000 across representative rooms; step increments until safety threshold, hold steady 15–30min per step, spike 2x join rate, N-1 node loss, recovery. Set offered traffic model (joins/sec, average duration, concurrent publishers, subscribers, bitrate, TURN %, geography), publish real hardware/instance type, versions, network, scenario mix and observed resource headroom. Use independent load generators in multiple machines/regions; calibrate generator saturation. k6 HTTP success alone does NOT prove SFU capacity. Use actual WebRTC tracks, not empty WS clients. For browser QoE test representative low/mid/high device profiles and concurrent Gaming Hub. Record p50/p90/p95/p99 + error rate + connection drop and quality for every run, not cherry-picked best case. Verify capacity targets before setting service limits or pricing. Define pass/fail gates and tune room profiles based on measured results. No claims of 10k/100k CCU without executed load evidence.

## 15. Handoff / acceptance deliverables

Claude must map target design to actual repo before implementation: existing Media/Upload, Community ACL and channel enum, Identity, Subscription, Realtime gateway, outbox/inbox, Game Activity SDK, Shop asset registry. Reuse contracts where possible, propose explicit migration/backfill and rollout plan; don't overwrite working code or add unrelated services. Confirm product defaults (DM ring 35s, AFK 15min alone/idle, Singapore region, 25 seats, 8 camera publishers/2 screen publishers, device exclusivity, tier quality policy, screen reaction rights, E2EE scope, privacy retention, regional rollout). Treat these as proposals not owner-approved prices/quotas. Deliver schema diff with constraints/indexes, API/WS contracts, sequence diagrams, service isolation config, real UI screenshots and video of two users, test/chaos/load results, SLO dashboard, runbook with scaling thresholds and incident response. No UI mockup substituting media, no AWS provisioning, no AI training. Security tests for strict revocation and secret voice groups must pass before enabling those use cases. If SDK cannot enforce desired feature, state limitation and propose alternative rather than fake functionality.

### Delivery phases (Rev3)

| Phase | Scope | Exit gate |
|---|---|---|
| 0. ADR | GL-ADR for Media Control (new deployable, schema `media`, roles, port, Traefik routes incl. `/rtc` ForwardAuth), pinned LiveKit + SDK versions, local Compose with UDP mux 7882 | ADR accepted; LiveKit reachable from two real devices on LAN |
| 1. Community voice | VOICE channel type + permission bits (Community migrations), Media Control: sessions, user leases, participants, publish reservations, moderation, webhook inbox, outbox; join/leave/switch, mute/deafen, camera, screen share; ForwardAuth admission; roster on `rt:ch`; provider + dock in `/app` layout; text chat on the same channel id | Security matrix (bypass, stale fence, refreshed token, private roster), navigation keeps the call, two-account Playwright with fake media + manual real devices |
| 2. DM calls, reactions, AFK | `media_dm_calls`, ringing on `rt:user`, glare, Messaging internal DM read + `dm.call.ended` consumer, Notification missed call; Realtime reaction op with projection-only checks; AFK and audio cues; mobile Safari handling | Rev2/Rev3 DM and reaction blockers; chat p95/p99 stable under reaction spam |
| 3. Scale and entitlement | Quality profiles by entitlement, usage metering design (deferred tables), load 100 → 1k → 10k, chaos, multi-region plan | Measured SLO table per cohort; capacity `R_safe` per node; no CCU claim without evidence |

### Revision 2 acceptance additions (release blockers)

- One business deployable at most; existing Realtime op and Redis, existing Traefik ForwardAuth, no new reaction service or custom signaling proxy. ADR for any new deployable; prove chat p95/p99 stable under reaction spam and shed reactions first.
- Validate VOICE migration and existing chat on same channel ID; unauthorized private roster subscriptions/snapshots/push forbidden, ACL revoke while subscribed, 100-channel cap/paging behavior. Role-bit migration tested for old channels and admin/overrides.
- Exercise dual-device join/transfer, provider race, stale/refreshed token and upgrade bypass; no two active leases, no successful unauthorized fresh handshake; actual revoke lag reported independently. Reconciliation must not resurrect terminal participant. Check exact pinned SDK paths, not just one `/rtc` test.
- DM ring accept/decline/cancel/expiry races, offline and multi-device, busy transfer, block mid-ring/mid-call, one missed message/notification, private state visibility, reconnect, failure between two reservations, hangup both, no autoplay camera. Test real devices including mobile Safari background and foreground recovery. AFK warning/cancel while listening and alone, sounds toggle/dedup.
- Run revised SLO table by cohort and retain failure rate. No production-readiness claim until load/chaos/security gates executed. Deferred audit/metering tables not release requirements; no paid quota accounting until explicitly designed and verified.

### Revision 3 acceptance additions (release blockers)

- **Persistent call across navigation.** Join voice, then move community → DM → settings → Shop → another community. Same LiveKit participant SID, no reconnect event, dock always visible. The provider lives in the `/app` segment layout, never inside `AppShell`.
- **DM authority boundaries.**
  - Media Control resolves DM membership only through the Messaging internal API, and reachability only through Identity `dm-eligibility`.
  - Either dependency down → ring/accept refused (fail closed); established calls keep running.
  - Tests: stranger ring, blocked either way, `allow_dm=false` with the friends bypass, non-ACTIVE account.
- **Call outcome message.**
  - Exactly one SYSTEM line per call in the DM after redelivery, duplicate and out-of-order `dm.call.ended`; it is written by Messaging.
  - Missed-call notification exactly once.
  - The DM inbox preview and unread badge reflect it.
- **Glare.** Simultaneous rings from both sides yield one ACCEPTED call and one room generation; no `BUSY` for either side.
- **Reaction hot path.**
  - Zero calls from Realtime to Cosmetics/Identity per reaction (verify with traces).
  - A premium effect sent without the effect id in the projection is refused; basic emoji keep working while the projection is stale.
  - Community bursts carry no sender identity.
  - DM-call reactions reach only the two `rt:user` streams.

## 16. Technical references (official documentation, consulted 27/11/2026)

- Traefik ForwardAuth: https://doc.traefik.io/traefik/reference/routing-configuration/http/middlewares/forwardauth/
- LiveKit SFU architecture / single-room limitation: https://docs.livekit.io/reference/internals/livekit-sfu/
- Distributed setup, Redis, regional routing, draining: https://docs.livekit.io/transport/self-hosting/distributed/
- Self-hosted benchmark methodology: https://docs.livekit.io/transport/self-hosting/benchmark/
- CLI performance/load tooling: https://docs.livekit.io/reference/developer-tools/livekit-cli/perf/
- Deployment / firewall / Kubernetes: https://docs.livekit.io/transport/self-hosting/deployment/ ; https://docs.livekit.io/transport/self-hosting/ports-firewall/ ; https://docs.livekit.io/transport/self-hosting/kubernetes/
- Track subscription and adaptive stream: https://docs.livekit.io/transport/media/subscribe/ ; https://docs.livekit.io/transport/media/advanced/
- Screen sharing: https://docs.livekit.io/transport/media/screenshare/ ; https://developer.mozilla.org/en-US/docs/Web/API/MediaDevices/getDisplayMedia
- Token grants / self-hosted revocation caveat: https://docs.livekit.io/frontends/reference/tokens-grants/
- Webhooks: https://docs.livekit.io/intro/basics/rooms-participants-tracks/webhooks-events/
- Data packets: https://docs.livekit.io/transport/data/packets/
- E2EE/key distribution: https://docs.livekit.io/transport/encryption/

All GLITCH-specific tables, endpoints, limits, latency targets and deployment choices in this document are proposed engineering design decisions, not claims about Discord internals or benchmark results.
