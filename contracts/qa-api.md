# Q&A API (AI-3)

Service `services/qa`, port 8088 (metrics: api 9188, worker 9288). The
browser reaches it only through the BFF gateway: `/api/gw/qa/v1/...`
(GET/POST/PUT/PATCH; `/health/*` and any `internal` segment are refused).
There is no Traefik route.

Every route needs an Identity **access** token. The service re-verifies it and
resolves the ACTIVE user through Identity; the actor is always the verified
user. Errors are `{"error": "<code>", "message": "..."}`. A resource the caller
may not see answers `404` (no existence leak). Community unavailable answers
`503` (fail closed).

## Access rules

| Action | Who |
|---|---|
| Read / change a channel's mode | `MANAGE_CHANNELS` on that channel. Turning a mode on also needs AI on for the community and the channel |
| Read a suggestion | The asker; once it is a public reply (`bot_message_id` set), anyone who can read the channel |
| Feedback | Anyone who can read the suggestion |
| Promote to the channel | The asker, mode `SUGGEST`, every source in the question's channel |
| Retract | The asker or `MANAGE_MESSAGES` on the channel |
| Resolve a question | Its author or `MANAGE_THREADS`; AI on for the community and channel |
| Library (published cards) | Members; only cards whose channel they can read |
| Library (other statuses), edit a card | `MANAGE_MESSAGES` (community-wide to list, on the card's channel to edit) |
| Stats | `MANAGE_COMMUNITY`; non-members get 404 |

## Routes

| # | Method and path | Body / query | Answer |
|---|---|---|---|
| 1 | `GET /v1/channels/{channel_id}/qa-config` | — | `200` config, `ETag: "<version>"`. No row yet: mode `OFF`, version `0` |
| 2 | `PUT /v1/channels/{channel_id}/qa-config` | `{mode: OFF\|SUGGEST\|PUBLIC_REPLY, min_confidence: 0.30–0.99, public_delay_s: 0–3600}`; `If-Match: "<version>"` to update (omit to create) | `200` config. `412 version_conflict`, `409 ai_disabled`, `422` invalid body |
| 3 | `GET /v1/messages/{message_id}/qa-suggestion` | `message_id` = the question | `200` suggestion with `is_asker` |
| 3b | `GET /v1/channels/{channel_id}/qa-suggestions/mine` | — | `200 {items}`: the caller's private cards (DELIVERED, not public) from the last 24 h, newest first, at most 20 |
| 4 | `POST /v1/suggestions/{id}/feedback` | `{verdict: HELPFUL\|NOT_HELPFUL\|WRONG}` (one vote per user, may change) | `204`. Three negative votes move the cited cards to `NEEDS_REVIEW` |
| 5 | `POST /v1/suggestions/{id}/promote` | — | `200` suggestion (`PROMOTED`, `bot_message_id`); idempotent. `409 not_public_safe`, `409 invalid_state` |
| 6 | `POST /v1/suggestions/{id}/retract` | — | `200` suggestion (`RETRACTED`); removes the public reply through Messaging |
| 7 | `POST /v1/questions/{message_id}/resolve` | `{answer_message_ids: [≤20 uuids in the same channel]}` | `202 {message_id, curation_queued}`; the curator writes or merges a knowledge card |
| 8 | `GET /v1/communities/{id}/knowledge-cards` | `status`, `q` (≤100), `cursor`, `limit` 1–50 | `200 {items, next_cursor}` (keyset by `updated_at, id`) |
| 9 | `PATCH /v1/knowledge-cards/{id}` | `{title?, answer_md?, tags?(≤8), status?: DRAFT\|PUBLISHED\|ARCHIVED}`; `If-Match` **required** | `200` card, `ETag`. `428` without If-Match, `412` stale |
| 10 | `GET /v1/communities/{id}/qa-stats` | `from`, `to` (ISO 8601; default last 30 days) | `200 {questions, suggested, answered_by_human, resolved, skipped, public_replies, helpful, not_helpful, cards_published, cards_review}` |

Rate limits per user (Redis): config, feedback, promote, retract, resolve and
card edits; `429` with `Retry-After`.

## Shapes

Suggestion:

```json
{
  "id": "uuid", "message_id": "uuid", "channel_id": "uuid",
  "mode": "SUGGEST", "answer_md": "Đổi port [E1].", "confidence": 0.81,
  "sources": [{"ref": "E1", "message_id": "uuid", "channel_id": "uuid"}],
  "card_ids": [], "bot_message_id": null, "state": "DELIVERED",
  "created_at": "2026-12-06T10:00:00+00:00", "is_asker": true
}
```

`answer_md` keeps the model's `[E#]`/`[K#]` markers; the web removes them and
shows the sources as chips. Sources are ids only, never other users' text.

## Realtime

The answer worker publishes `qa.suggestion` to the asker's `rt:user:{id}`
stream only (Realtime envelope; `channel_id` set):

```json
{"message_id": "uuid", "suggestion_id": "uuid", "answer_md": "…",
 "sources": [{"ref": "E1", "message_id": "uuid", "channel_id": "uuid"}],
 "confidence": 0.81, "mode": "SUGGEST"}
```

## Public replies

`PUBLIC_REPLY` and promote post through Messaging
`POST /internal/v1/bot-messages` (header `X-Glitch-Internal-Key` =
`MESSAGING_BOT_KEY`, separate from the read key) as `kind=BOT`, author
`01930000-0000-7000-8000-00000000a551` (GLITCH Assistant), replying to the
question. Retract uses `DELETE /internal/v1/channels/{cid}/bot-messages/{mid}`
(404 counts as already removed).

## Scope notes

- Public evidence scope (Q5): the question's channel plus the channels **every
  active member can read** (Community gRPC `MemberReadableChannels`: no role and
  no member is denied `VIEW_CHANNEL` or `READ_HISTORY`), where AI is on. Checked
  again just before the reply is posted (`scope_changed`) and on promote.
- Detection runs in pull mode (Messaging `range` every `QA_POLL_INTERVAL_S`)
  until the `glitch-local-qa` queue exists.
- Card staleness is checked when a card is used: a deleted or hidden source
  marks it `STALE`. Edits to a source are not detected yet.
