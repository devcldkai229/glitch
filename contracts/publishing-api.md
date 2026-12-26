# Publishing API (GL-ADR-038) — Glints

Service: `services/publishing` (:8092, schema `publishing`). Browser access only through the BFF gateway
`/api/gw/publishing/v1/*` (session access token attached server-side). Every route needs a verified Identity
access token; `/internal/*` is never routed from the edge (Traefik internal-block + BFF prefix allowlist).

Status: **IMPLEMENTED (M2 backend + M3 web, 2026-11-29)**. Web reads go through the BFF aggregate `/api/bff/glints/<path>` (same paths as below, GET only, plus profile/community/channel names); writes go through `/api/gw/publishing/v1/*`.

## Read rule (decided by Publishing on every response)

| Origin | Audience | Who sees it |
|---|---|---|
| PERSONAL | ONLY_ME / FOLLOWERS / FRIENDS / PUBLIC | author / + accepted followers (Identity) / + friends / everyone |
| COMMUNITY | MEMBERS / PUBLIC | active members (Community) / + anyone when the community is ACTIVE and PUBLIC |
| CHANNEL | CHANNEL | VIEW_CHANNEL + READ_HISTORY on that channel now (Community `authz/check-batch`) |

Always: PUBLISHED, not removed by moderation, not expired; a block in either direction hides it; the author
also sees their own drafts. Pins never widen the rule. An invisible Glint answers **404**, not 403. Any
authority error → **503** (fail closed).

## Composer

| Method | Path | Notes |
|---|---|---|
| POST | `/v1/uploads` `{content_type, size}` | → `{asset_id, upload_url, headers}`; presigned PUT into `glitch-local-uploads` (10 min, size bound). Types: jpeg/png/webp/gif ≤ 20 MiB, mp4/webm/mov ≤ 500 MiB (≤ 180 s), mp3/m4a/ogg/wav/webm ≤ 100 MiB (≤ 600 s) |
| POST | `/v1/uploads/{id}/complete` | HeadObject size check → `UPLOADED`, queues SCAN |
| GET | `/v1/uploads/{id}` | `PENDING_UPLOAD → UPLOADED → PROCESSING → READY` or `FAILED` / `REJECTED` |
| POST | `/v1/glints` | `{origin_type, community_id?, channel_id?, format, title?, caption, audience?, discoverable?, allow_comments?, expires_at?, topics[], media[{asset_id, alt_text?}], poll_options[], publish?}`. The channel's community is resolved by the server; a mismatching `community_id` → 400. Permission: COMMUNITY needs `PUBLISH_GLINTS` (community), CHANNEL needs `VIEW_CHANNEL + PUBLISH_GLINTS` (channel). COMMUNITY + PUBLIC only in a PUBLIC community. `discoverable` only with PUBLIC |
| PATCH | `/v1/glints/{id}` + `If-Match: <version>` | title, caption, topics, discoverable, allow_comments; stale → 409 |
| POST | `/v1/glints/{id}/publish` + `If-Match` | permission re-checked; `PUBLISHED` now, or `PROCESSING` until every asset is READY (the worker publishes it) |
| DELETE | `/v1/glints/{id}` | author → DELETED; `MANAGE_GLINTS` holder (who can see it) → REMOVED; placements invalidated |

Formats: TEXT (caption required), PHOTO (1 image), GALLERY (2–10 images), VIDEO (1 video), AUDIO (1 audio + optional
cover), POLL (2–4 options). Topics ≤ 5 (`^[a-z0-9][a-z0-9_-]{0,63}$`). Signals: `expires_at` 1–72 h ahead.

Media worker (`cmd/transcoder`, host ffmpeg): type from magic bytes (never the extension; SVG/HTML/archives
rejected), ffprobe limits, renditions with metadata stripped — image `display` (≤ 2048 w) + `thumb` (≤ 480 w)
JPEG; video `720p` + `360p` H.264/AAC faststart + poster; audio `aac`. Jobs leased with SKIP LOCKED and a fence.

## Reads

`GET /v1/flow`, `/v1/me/glints?state=draft,published,…`, `/v1/me/bookmarks`, `/v1/users/{id}/glints`,
`/v1/communities/{id}/glints` (News: COMMUNITY origin + `pinned` featured Glints of any origin in the community),
`/v1/channels/{id}/glints` (+ `pinned`), `/v1/communities/{id}/categories/{cat}/glints` (channels of the category
the viewer can read, merged by keyset). `?limit=1..50&cursor=`. Page: `{items, pinned, next_cursor?}`.

`GET /v1/flow?mode=latest|trending` (default `latest`). `trending`: Community Discovery ranks eligible ids
(`GET /internal/v1/discovery/trending-glints`, cached 30 s); Publishing re-checks every id against the viewer
(audience, blocks, hides, state) and returns one page without a cursor. Discovery down or empty → `latest`.
`mode=following`: PERSONAL Glints of up to 500 people the viewer follows (Identity
`GET /internal/users/{id}/following`, cached 30 s), newest first, each re-checked (FOLLOWERS works, blocks win).
Any other `mode` → 400.

## Signature features (M4, design §3.3 / §3.5)

- **Relay / Remix**: `POST /v1/glints` takes `parent_glint_id`, `relay_kind` (`RELAY` default | `REMIX`),
  `allow_relay`, `allow_remix` (`PATCH` can change both). The parent must be PUBLISHED and visible to the author
  (else 404); someone else's parent needs `allow_relay` (and `allow_remix` for a REMIX) → 403; depth ≤ 5 → 400.
  The link is immutable, so cycles cannot form. A REMIX is visible only while the viewer may see the parent and
  the parent still allows remixes (the remix author always sees their own). Views carry `parent` (embedded only
  when visible) and `parent_unavailable` (true when there is a parent the viewer may not see: no metadata).
  `GET /v1/glints/{id}/relays` (keyset; 404 when the parent is not visible).
- **Signals**: `expires_at` 1..72 h ahead; expired Glints are invisible at once and the relay moves them to
  `EXPIRED` each minute (`glint.updated`, placements invalidated).
- **Drop-In**: `cta: {type: "VOICE_CHANNEL", target_id}` only on COMMUNITY / CHANNEL Glints, for a channel of the
  same community the author may `VIEW_CHANNEL` + `CONNECT_VOICE` (else 403); PERSONAL or `BROADCAST` → 400 (Live
  is M5). Joining is still decided by Community / Media.
- **Collections** (`COLLAB` | `TRAIL`, visibility `PUBLIC` | `FOLLOWERS` | `ONLY_ME`):
  `POST /v1/collections`, `GET|PATCH(If-Match)|DELETE /v1/collections/{id}`, `GET /v1/users/{id}/collections`,
  `GET /v1/me/collections` → `{owned, joined, invites}`, `POST /v1/collections/{id}/contributors {user_id}`
  (Collab owner; ≤ 20 invited + active), `POST /v1/collections/{id}/invitation {accept}`,
  `DELETE /v1/collections/{id}/contributors/me` (leave: their items leave too), `DELETE …/contributors/{userId}`
  (owner), `POST /v1/collections/{id}/items {glint_id, milestone?}` (own PUBLISHED Glint; owner → APPROVED,
  contributor → PENDING; ≤ 50 items under a row lock), `PATCH …/items/{glintId} {approve, milestone,
  clear_milestone, position}` (owner), `DELETE …/items/{glintId}` (owner or the adder). A viewer gets 404 for a
  collection they may not see, sees only items they may read (pending ones: owner and submitter only) and no
  totals; items keep their own ACL.

A Glint: `{id, author_user_id, origin_type, community_id, channel_id, format, title, caption, audience, discoverable,
allow_comments, state, published_at, expires_at, reaction_count, comment_count, version, topics, media[{position,
asset_id, kind, state, alt_text, width, height, duration_ms, urls{profile: signed URL (15 min)}, poster_url}], poll[{position,
label, votes}], my_reactions, bookmarked, my_vote, placement, can_manage}`. Names (author, channel, community)
are resolved by the BFF/web from Identity and Community.

## Interactions

| Method | Path | Notes |
|---|---|---|
| PUT/DELETE | `/v1/glints/{id}/reactions/{key}` | keys `like fire laugh wow sad clap`; idempotent; → `{reaction_count}` |
| PUT/DELETE | `/v1/glints/{id}/bookmark` | private |
| POST | `/v1/glints/{id}/vote` `{position}` | one vote per user |
| POST | `/v1/glints/{id}/not-interested` `{author}` | hides the Glint (or its author) from this viewer's lists |
| GET/POST | `/v1/glints/{id}/comments[?parent=]` | depth ≤ 1, ≤ 2000 chars, oldest first; comments by users in a block with the viewer are omitted |
| DELETE | `/v1/comments/{id}` | comment author → DELETED; Glint author or manager → REMOVED |
| PUT/DELETE | `/v1/communities/{id}/featured/{glintId}` | `MANAGE_GLINTS` in the community; source inside the community |
| PUT/DELETE | `/v1/channels/{id}/pinned/{glintId}` | `MANAGE_GLINTS` on the channel; source in the channel |
| PUT/DELETE | `/v1/users/{me}/pinned/{glintId}` | own PERSONAL Glints |

At most 10 active placements per surface (serialized on `placement_surfaces`).

## Events (outbox → SNS, `event_type`)

`glint.published`, `glint.updated`, `glint.removed`, `glint.placement_changed`, `glint.asset_ready`,
`glint.asset_failed`, `glint.engagement`. Payload: ids, origin, audience, discoverable, state, topics, version — never
the caption or media URLs. `glint.engagement` `{glint_id, reactions, comments, observed_at}`: emitted by the relay at
most once a minute per discoverable PUBLIC Glint of the last 7 days whose totals changed (`publishing.engagement_marks`).

Relay: `services/publishing/cmd/outbox-relay` (FOR UPDATE SKIP LOCKED, backoff 1 s·2^n ≤ 256 s, LocalStack-only SNS
guard). Consumer: Community Discovery (`glitch-local-community-discovery` filter includes `glint.published|updated|
removed|engagement`) → `community.discovery_glints` (versioned; a removal is a tombstone a replay cannot undo).

## Dependencies (internal key)

Identity: `GET /internal/users/by-oidc`, `POST /internal/users/blocks/check`, `POST /internal/users/follows/check`,
`POST /internal/users/dm-eligibility` (`friends`). Community: `POST /internal/v1/authz/check-batch`,
`POST /internal/v1/authz/community-check`, `POST /internal/v1/channels/readable`, `POST /internal/v1/communities/public`.
Decisions cached ≤ 5 s (public communities 30 s, user resolution 60 s).
