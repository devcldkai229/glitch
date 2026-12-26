# Catch-up API (AI-5, without GLITCH Radio)

Service `services/catchup`, port 8089 (metrics: api 9189, worker 9289). The
browser reaches it only through the BFF:

- the gateway `/api/gw/catchup/v1/...` (GET/POST/PUT; `/health/*` and any `internal` segment are refused);
- the SSE proxy `/api/bff/catchup-events?community=<id>` for the streamed catch-up.

There is no Traefik route.

Every route needs an Identity **access** token. The service re-verifies it and
resolves the ACTIVE user through Identity, and the actor is always the
verified user.

- Errors are `{"error": "<code>", "message": "..."}`.
- A community the caller cannot read answers `404`, so its existence does not leak.
- Community unavailable answers `503` (fail closed).
- AI turned off for the community answers `403 ai_disabled`.

GLITCH Radio (§3.4 of the design) is **not** implemented; the owner decided this on 2026-12-06.

## Access and privacy rules

- Scope is the channels the caller can read **now**, per Community `ReadableChannels`, minus the channels with AI turned off.
- Every serve re-checks this, including cached and daily digests:
  - entries from channels the caller lost are dropped;
  - entries citing deleted or hidden messages are dropped;
  - when more than 30% is dropped, the digest is rebuilt.
- Shared segment summaries cover one channel × one fixed 50-seq window. They are reused by every reader of that channel and never hold per-user data.
- Deleted and hidden messages are never sent to the model.
- Turning AI off for a community purges its summaries and digests (warmer).
- Unread positions come from Messaging #32. Catch-up never reads another schema.

## Routes

| # | Method and path | Body / query | Answer |
|---|---|---|---|
| 1 | `GET /v1/communities/{community_id}/catchup` | — | `200` digest (JSON). With `Accept: text/event-stream`, an SSE stream instead (below). Rate limit: 10, then one every 10 s |
| 2 | `GET /v1/me/catchup/overview` | `community_id` repeated, ≤ 50 | `200 {items: [{community_id, unread, channels_with_unread, mentions, ai_enabled, worth_catching_up}]}`. Code only, no model call. Communities the caller cannot read are left out |
| 5 | `GET /v1/me/daily-digest` | `date=YYYY-MM-DD` (default: today in the user's timezone) | `200 {date, state: NONE\|PENDING\|DONE\|SKIPPED\|FAILED, digests: [digest]}` |
| 6a | `GET /v1/me/catchup-settings` | — | `200 {daily_enabled, delivery_local_time, timezone, language, version}`, `ETag: "<version>"`. No row yet: defaults, version `0` |
| 6b | `PUT /v1/me/catchup-settings` | `{daily_enabled, delivery_local_time: "HH:MM" (15-min steps, ≤ 23:45), timezone (IANA), language: vi\|en}`; `If-Match: "<version>"` to update (omit to create) | `200` settings, `ETag`. `412 version_conflict`, `400 invalid_input` |
| 7 | `POST /v1/digests/{digest_id}/feedback` | `{rating: 1\|-1, reason?: INACCURATE\|MISSED_IMPORTANT\|TOO_LONG\|NOT_USEFUL}` (one per user, may change) | `204`. Someone else's digest answers `404` |

Numbers #3 and #4 of the design (Radio) do not exist.

Rate limits are per user (Redis), on catch-up, settings and feedback. Going over answers `429` with `Retry-After`.

## Digest

```json
{
  "community_id": "uuid", "kind": "ON_DEMAND", "digest_id": "uuid",
  "quiet": false, "unread_total": 87, "generated_by": "model",
  "covered": [{"channel_id": "uuid", "from_seq": 2031, "to_seq": 2117}],
  "highlights": [{"title": "Deadline moved to Friday", "why": "Affects everyone", "message_ids": ["uuid"], "channel_id": "uuid"}],
  "for_you": [{"text": "Lan asked you to review the ERD", "message_ids": ["uuid"], "channel_id": "uuid"}],
  "channels": [{"channel_id": "uuid", "unread": 40, "bullets": [{"text": "...", "message_ids": ["uuid"]}]}]
}
```

- **Quiet digest:** below 15 unread messages, no model is called. The answer has `quiet: true` and `digest_id: null`.
- **Citations:**
  - every entry cites at least one message;
  - refs the model invented are dropped;
  - channel ids come from code, never from the model.
- **`generated_by`:** `fallback` means the compose call failed and code ranked the points; no written summary is added.
- **Text language:** text is in the user's language setting. Shared segments use `CATCHUP_SEGMENT_LANGUAGE` (default `vi`).
- **Identity of a digest:** one digest is kept per `(user, community, kind, unread ranges)` for 7 days. Its id stays the same while it is refreshed.

## SSE (route #1 with `Accept: text/event-stream`)

| Event | Data |
|---|---|
| `scope` | `{channels: [{channel_id, unread}], unread_total}` |
| `channel` | `{channel_id, bullets: [{text, message_ids}]}`: points of one channel as its segments are summarised (≤ 5) |
| `digest` | the digest above (last event) |
| `error` | `{error: not_found\|ai_disabled\|unavailable}` (last event) |

- A comment line `: keep-alive` is sent every 15 s.
- The server closes the stream after `digest` or `error`. Clients must close their `EventSource` then, because a reconnect starts a new catch-up.

## Daily digest

- **Settings:** `daily_enabled`, a delivery time (local) and a timezone.
- **Scheduling:** every 5 minutes the worker creates a `PENDING` run for each opted-in user whose 15-minute delivery window is open and who opened Catch-up in the last 14 days. There is one run per `(user, local_date)`.
- **The run:**
  - it takes up to 3 of the user's recently opened communities with the most unread, each with at least 15;
  - it builds one `DAILY` digest per community;
  - it marks the run `DONE` and, in the same transaction, queues `catchup.digest_ready`.
  - With nothing worth reading, the run is `SKIPPED` and no event is sent.
  - After 3 failed attempts, the run is `FAILED`.

## Event `catchup.digest_ready`

- **Delivery:** the outbox relay publishes it to SNS `glitch-local-domain-events` (LocalStack only).
- **Envelope:** `schema_version 1`, `community_id` of the first digest, `channel_id` empty.
- **Payload:**

```json
{"user_id": "uuid", "local_date": "2026-12-07", "digest_ids": ["uuid"], "community_ids": ["uuid"]}
```

- **Consumer:** Notification turns it into one `SYSTEM` row for `user_id`:
  - title `catchup.digest_ready`, object `daily_digest` (the first digest id);
  - preview `{local_date, communities}`; no digest text ever leaves Catch-up.
  - Channel preferences do not apply, because the user opted in.
  - The web opens `/app/catchup/daily?date=<local_date>`.

## Dependencies

| Service | Call |
|---|---|
| Identity | JWKS (token), gRPC user resolve |
| Community | gRPC `ReadableChannels`, `ListChannels`, `Check` (channel type for announcements) |
| Messaging | internal read key: `messages/range` (with `pinned`; `with_reactions: true` adds a `reactions` total per row), `messages/batch-get`, `channels/last-seq`, `users/{uid}/read-states` (#32) |
| Models | `config/ai-profiles.yaml`: `catchup.segment`, `catchup.compose` (Meta first, local Ollama fallback; GL-ADR-063) |
| SNS | outbox relay, LocalStack only |
