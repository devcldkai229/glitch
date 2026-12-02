# Flares API (GL-ADR-042): Commerce gift simulator

Service: `services/commerce` (:8094, schema `commerce`) plus the worker `cmd/outbox-relay`. Browser access goes
only through the BFF gateway `/api/gw/commerce/v1/*` (GET and POST only). `/internal/*` is never routed from the edge.

Status: **IMPLEMENTED (M6, 2026-11-30)**.

**Simulated credits only.** Unit `FLARE_CREDIT`, an integer. There is no purchase, payout, withdrawal or conversion
to money.

## Ledger rules

The SQL enforces these rules (migration 00001):

- Double entry: every transaction's entries sum to 0, checked at COMMIT.
- Entries are immutable. A refund is a compensating transaction (`reversal_of`) and is allowed once.
- A USER balance never goes below 0 (CHECK on `balance_cache`, moved in the same transaction as the entries).
- `UNIQUE (actor_id, idempotency_key)`: a retry can never charge twice.
- A send row-locks only the sender's account. The PLATFORM accounts (grant source, gift sink) are never locked.
  Their balance is the sum of their entries.
- Broadcast Control is asked before the transaction, never inside it.

## Public routes (verified Cognito access token)

| Method | Path | Notes |
|---|---|---|
| GET | `/v1/wallet` | `{balance, unit, simulated: true, claimed_today, daily_grant, cap, next_grant_at, vouchers[{gift_sku, uses_left}]}` |
| POST | `/v1/wallet/daily-grant` | Free top-up, once per UTC day: `min(100, 1000 − balance)`. Returns `{granted, balance, already_claimed}` |
| GET | `/v1/gifts` | ACTIVE gifts `{id, sku, name{en,vi}, price, tier, effect{item_id, revision}}` |
| POST | `/v1/broadcasts/{id}/gifts` | Header `Idempotency-Key` (8–128 visible chars) is required; without it → 428. Body `{gift_id, quantity 1..99, use_voucher?}`. With `use_voucher: true` the quantity must be 1 and the send uses one free-gift voucher for that gift: the platform grant account pays, the sender's balance is untouched (409 `no_voucher` when none is left). Returns 201 with the receipt and `balance`. A replay with the same key and request returns 200 `Idempotent-Replayed: true` with the first receipt (even after the broadcast ended). The same key with a different request → 409 `idempotency_conflict` |
| GET | `/v1/me/gift-receipts?cursor=&limit=` | The caller's own sends, newest first (keyset `created_at_id`) |

Send errors:

| Status | Code | Meaning |
|---|---|---|
| 400 | `invalid_input` | Bad quantity or key, or the sender is the host |
| 403 | `inactive` | |
| 404 | `not_found` | Unknown gift, or a broadcast the sender may not watch (drafts included) |
| 409 | `insufficient_credits` | |
| 409 | `not_live` | |
| 409 | `gifts_disabled` | The host turned Flares off: Broadcast moderation `DISABLE_GIFTS` |
| 503 | `unavailable` | Fail closed when Broadcast or Identity cannot answer |

## Coin top-ups (GL-ADR-043, 2026-12-01)

The user-facing name of the unit is **Coin** (ledger unit `FLARE_CREDIT`, unchanged). Packages are fixed
server-side at 380 VND per Coin: `coin-30, coin-70, coin-350, coin-700, coin-1400, coin-3500, coin-7000`.

| Method | Path | Notes |
|---|---|---|
| GET | `/v1/topups/offer` | `{packages[{code, coins, amount_vnd, bonus}], first_topup, bonus_percent, welcome_gift{id, sku, name, effect}?, methods[CARD, PAYOS?], currency: "VND"}`. `bonus` and `welcome_gift` are set only before the first paid top-up |
| POST | `/v1/topups` | Header `Idempotency-Key` required (428). Body `{package, method CARD\|PAYOS, card?{number, cvc, name, expiry "MM/YY"}}`. 201 with the order; same key + request → 200 `Idempotent-Replayed: true` |
| GET | `/v1/topups/{id}` | The caller's own order (others → 404) |
| POST | `/v1/topups/{id}/confirm` | PayOS only: Commerce asks the Payment Service (which asks PayOS; never the return URL) and signals the top-up saga. Returns the order |

Order: `{id, package, coins, bonus_coins, amount_vnd, method, state PENDING|PAID|CANCELLED|EXPIRED|FAILED, first_topup,
card{brand, last4}?, checkout_url? (PENDING only), welcome_gift_sku?, paid_at?, balance? (PAID), created_at}`.

- **Collected by the Payment Service (GL-ADR-053), driven by the saga `topup.v1` (GL-ADR-054)** since 2026-12-02.
  Commerce writes the order (PENDING), asks Payment for an intent (`owner=commerce`, `owner_ref=<order id>`, idempotent)
  and runs the saga: `attach_intent` → `await_payment` (up to 20 min) → `credit_coins`. A payment that never comes
  is compensated (intent cancelled, order CANCELLED/EXPIRED); a payment that cannot be credited is refunded. Payment
  also calls back `POST /internal/v1/payment-events` (CloudEvent), so an order is credited even when the buyer
  never returns; a repeated event credits once.
- **CARD is simulated** (in Payment): number (Luhn), CVC (3–4 digits), name and expiry (`12/26` = valid through the
  end of December 2026). A good card is charged and credited in the same request; a refused card closes the order
  FAILED (422). Only the brand and the last four digits are stored; the number and CVC are never stored or logged.
- **PAYOS** (in Payment): the order carries the checkout URL. The return page `/app/wallet/topup/return?order=<id>`
  calls `confirm`. Locally PayOS is the loopback mock (`services/subscription/cmd/payos-mock`); without PayOS in
  Payment the method is not offered (503 `payos_unavailable`).
- **Settlement** (one transaction, order row `FOR UPDATE`, then the user account lock): a `TOP_UP` ledger transaction
  moves the bought Coins from the platform `TOPUP_SOURCE` account; the first paid top-up adds `bonus_percent`
  (20%) of the package from the grant account and one voucher for the welcome gift (`commerce.topup_offer`,
  launch value `Khỉ Nhà Giàu`). "First" is decided under the lock, so two concurrent first top-ups get one bonus.
  Outbox `coin.topped_up`.

| Status | Code | Meaning |
|---|---|---|
| 400 | `invalid_input` | Unknown package or method |
| 422 | `card_invalid` / `card_expired` | |
| 409 | `idempotency_conflict` | Same key, different request |
| 503 | `payos_unavailable` | PayOS not configured or not answering |
| 503 | `payments_unavailable` | The Payment Service is not configured or its breaker is open |

## Live goals, top supporters, leaderboards (GL-ADR-046, 2026-12-01)

All derive from `gift_sends` (committed only: a refunded gift never counts). Coins = `total_units`.

| Method | Path | Notes |
|---|---|---|
| GET | `/v1/broadcasts/{id}/board?limit=` | `{goal: {id, title, target_coins \| null, progress_coins, items: [{gift_id, sku, quantity, progress}], started_at, reached} \| null, supporters: [{rank, user_id, coins, gifts}]}` (top 10, max 20). 404 unless the caller may watch (Broadcast gift-policy) |
| PUT | `/v1/broadcasts/{id}/goal` | Host only (others 404). `{title 1..60 chars, one line, target_coins? 1..10 000 000, items?: [{gift_id, quantity 1..100 000}] ≤ 5, each gift once, offered now}` — Coins, gifts or both (at least one); the broadcast must be live (409 `not_live`). Replaces the active goal; progress counts gifts from now (an item's progress is the quantity of that gift; it may exceed the target). `reached` = every part met |
| DELETE | `/v1/broadcasts/{id}/goal` | Host only; 204 (also when there was none) |
| GET | `/v1/leaderboards?period=day\|week\|month\|all&side=creators\|supporters&limit=` | Creators by Coins received, supporters by Coins sent, in the current Vietnam day / week (Monday) / month or all time (GL-ADR-047). `{period, side, from, to, items[{rank, prev_rank, user_id, coins, gifts}], me}` (20, max 50). `prev_rank` is the place in the previous window (0 = not ranked; always 0 for `all`). `me {rank, coins, gifts, to_next, beyond}` is the caller (rank 0 = no gift; `to_next` = Coins to pass the place above; `beyond` past 10 000); `me` is `null` when the Redis read model is down (ranking then comes from Postgres) |
| GET | `/v1/leaderboards/hall?period=day\|week\|month&side=&windows=` | Hall of Fame: top 3 of the latest closed windows (default 4, max 12), newest first: `{items[{period, side, window_start, rank, user_id, coins, gifts, reward_coins}], rewards{week[3], month[3]}}` |
| GET | `/v1/leaderboards/titles?user_ids=a,b` | Up to 50 people's three latest wins (same item shape), for badges |

A goal change writes `live.goal_changed` to the outbox; the relay publishes `{"type":"goal"}` on `rt:live:{broadcast}`
(no numbers); viewers refetch the board on `goal` and `gift` frames. Voucher (free) gifts count at their price.

## Internal routes (`X-Glitch-Internal-Key`)

| Method | Path | Notes |
|---|---|---|
| POST | `/internal/v1/gift-sends/{id}/refund` | `{operator_id}`. Compensating entries sink → sender, once (concurrent calls are serialized). The send becomes `REFUNDED` |
| GET | `/internal/v1/reconciliation` | `{accounts, mismatches[], imbalance}`. The relay worker also logs this every 5 min |

## Catalog and effects

- Gifts are defined in `internal/catalog/gifts.json` (sku, names, price, tier, Cosmetics effect slug).
- Every minute, starting at start-up, Commerce reads Cosmetics `GET /internal/v1/gift-effects` and pins
  `(effect_item_id, effect_revision)` into `gift_definitions`.
- A price change bumps `price_revision`.
- A gift whose effect is not published is skipped.
- Each send copies the pin, so a receipt replays exactly what was sent.
- Clients draw an effect with Cosmetics `GET /v1/gift-effects?refs=<item>:<rev>,…` (at most 50). Revisions are
  immutable and cacheable. Revoked effects are left out.

## Designer-made gifts (Cosmetics Designer Studio, designer role)

A designer authors a gift effect and lists it for a price in Flares. Cosmetics holds the listing
(`cosmetics.gift_effect_listings`, migration 00004). Commerce stays the ledger authority.

| Method | Path (Cosmetics, `/api/gw/cosmetics`) | Notes |
|---|---|---|
| GET | `/v1/designer/gift-effects` | The designer's gift effects in any status: `{item_id, slug, status, rarity, name, revision, render, price, tier, version}` |
| POST | `/v1/designer/gift-effects` | `{rarity, name{en,vi}, render (asset, optional `offset` [x,y] from the player centre, −0.5..0.5), price 1..100000, tier}` creates a `DRAFT` (slug `dz-…`). Render is whitelisted: a library asset (READY) or a bundled PVFX sheet. No shake, no cinematic |
| PUT | `/v1/designer/gift-effects/{slug}` | Same body plus `expected_version` (stale → 409). See the edit rules below |
| POST | `/v1/designer/gift-effects/{slug}/publish` | `{expected_version}`. DRAFT or RETIRED → PUBLISHED |
| POST | `/v1/designer/gift-effects/{slug}/retire` | `{expected_version}`. PUBLISHED → RETIRED |

Editing a gift effect:

- A draft is edited in place.
- On a published effect, a render change creates a new immutable revision.
- A price or tier change updates the listing.

The non-designer → 403 `NOT_DESIGNER` check runs on every call. Every change is audited.

Commerce syncs every minute and:

- reads `GET /internal/v1/gift-effects` (`origin`, `price`, `tier`);
- adds each PUBLISHED designer effect as gift `sku = slug` at the designer's price;
- bumps `price_revision` when the price changes (earlier receipts keep their price);
- retires every gift that is no longer offered (sending it → 404).

Old receipts still render their pinned revision.

## SVGA gift effects (designer role)

A gift effect may draw an **SVGA 2.x** movie instead of a sprite: `render.asset = "svga/<uuid>"`. Only gift effects
may use one.

| Method | Path (Cosmetics; uploads via `/api/cosmetics/designer/animations`) | Notes |
|---|---|---|
| POST | `/v1/designer/animations` | Multipart: `meta {name, license, attribution}` plus the `svga` file (≤ 16 MB). Returns `{id, key, width, height, fps, frames, duration_ms, has_audio}`. The same bytes return the existing row |
| GET | `/v1/designer/animations` | The designer's SVGA library |
| GET | `/v1/animations/{id}/movie.svga` | The movie bytes (web: `/api/cosmetics/animations/{id}`). Designers can always read them; anyone else only once a published item draws the movie. Immutable, ETag |

Checks on upload:

- zlib inflate is capped at 64 MB.
- The protobuf is walked with bounds checks.
- Version must be 2.x.
- Canvas 1..4096 px, 1..60 fps, 1..3600 frames.
- Embedded images must be PNG.
- SVGA 1.x (zip) is refused.

The web player (`svga` 2.1.1, MIT) draws frames only and fails on MP3 bytes in the image map, so on upload:

- the movie is stored as a frame-only copy;
- each embedded MP3 is stored as its own object (`GET /v1/animations/{id}/audio/{n}`, web
  `/api/cosmetics/animations/{id}/audio/{n}`), with its timing (`start_ms` on the movie timeline, `offset_ms` in the
  file) returned by `GET /v1/animations/{id}`, migration 00006.

The overlay plays the sounds on the movie's timeline only while the viewer has the live sound on. The player starts
muted, and "tap to unmute" is the gesture browsers require.

`render.box` = `[width, height]` as fractions of the player (0.05..1.5), set by dragging the four corners in the
Designer preview. The movie is stretched to fill the box.

The overlay sizes an SVGA as a share of the player height per tier (35 / 55 / 75 / 96 %), at the designer's offset,
and plays it once.

## Transparent video gift effects (designer role, 2026-11-30)

- `POST /v1/designer/animations` multipart: `meta` + `video` (a WebM, VP8/VP9 **with alpha**, ≤ 15 s, ≤ 4096 px,
  ≤ 48 MB; sound allowed). Cosmetics probes it (ffprobe) and refuses an opaque or oversized file (400 with the
  reason), then makes with ffmpeg: a 540x960-class VP9+alpha WebM (constrained quality, ~2.3 Mbit/s), a
  "stacked" H.264 MP4 (colour above, alpha below, twice the height) and a poster PNG. Format `VIDEO`, render key
  `video/<id>`, `variants {mp4, poster, duration_ms, enc}` (migration 00007). The same file again returns the
  same animation; a file stored with older encoder settings is re-encoded in place.
- `GET /v1/animations/{id}/file/{movie.webm|alpha.mp4|poster.png}`: same visibility as SVGA movies (designers,
  or anyone once a published gift draws it); Range requests answered with 206 (Safari needs them).
- Players: Chromium and Firefox play the WebM with its alpha; WebKit (Safari, every iOS browser) draws the
  stacked MP4 through a WebGL shader. Sound plays only once the viewer turned the live sound on.
- A video key draws Live gift effects only (regular cosmetics refuse it, like SVGA).

## Live lane delivery

The outbox relay polls every 250 ms. For each `gift.sent` row it publishes this frame on Redis `redis-live`
channel `rt:live:{broadcast}`:

```json
{"type":"gift","gift_send_id":"…","sender_id":"…","sku":"firework","tier":"MEDIUM","quantity":3,
 "effect":{"item_id":"…","revision":1},"at":"…"}
```

- Frames carry no prices and no balances.
- The lane never samples gift frames, and drops duplicates by `gift_send_id` (512 per room).
- Web overlay (`components/live/gift-overlay.tsx`):
  - plays the pinned sprite once and shows a "who sent what" banner;
  - shows a chat line for the gift;
  - viewers can hide effects (stored per device);
  - follows reduced motion and the cosmetics "play effects" preference.

A LEGENDARY gift is also announced on every live through `rt:live:global`:

```json
{"type":"legendary","gift_send_id":"…","broadcast_id":"…","sender_id":"…","recipient_id":"…","sku":"…",
 "quantity":1,"gift":{"en":"…","vi":"…"},"effect":{"item_id":"…","revision":1},"at":"…"}
```

The web banner (`components/live/legendary-banner.tsx`) reads the designed layout from the pinned effect's
`render.banner` (Cosmetics, below) and falls back to the default layout.

## Legendary banner layout (Cosmetics render spec, 2026-12-01)

A LEGENDARY gift effect may carry `render.banner = {asset, box, text, font}`, set by the designer in Designer Studio
("Live gifts" → banner, drag and stretch from the four corners):

- `asset`: an uploaded animation key of the designer (`svga/…` or a video key); empty = the default banner art.
- `box [x, y, w, h]`: where the banner sits on the player, fractions of the player (0..1, inside the frame).
- `text [x, y, w, h]`: where the running line sits inside the banner, fractions of the banner.
- `font`: 0.5..2, a multiple of the default size. The line is centred vertically in its area.

Cosmetics refuses a banner on a non-LEGENDARY gift and an asset that is not an uploaded animation.

Designers can also lay the banner out on a real live (web `components/live/live-banner-editor.tsx`, shown to the
designer role only): the player of that live is the stage, a sample line runs, and Save writes `render.banner` through
`PUT /v1/designer/gift-effects/{slug}` (a published gift gets a new revision; Commerce pins it on its next sync, so
new sends use it while earlier receipts keep theirs).
