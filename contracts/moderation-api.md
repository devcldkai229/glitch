# Moderation API (AI-1)

Service `services/moderation`, port 8101 (metrics: api 9201, worker 9301).
The browser reaches it only through the BFF gateway: `/api/gw/moderation/v1/...`
(`/health/*`, `/ops/*` and any `internal` segment are refused). No Traefik route.

Every route needs an Identity **access** token and the community permission
`MANAGE_COMMUNITY`. A member without it gets `403`; everyone else gets `404`.
Community unavailable answers `503` (fail closed). Errors are
`{"error": "<code>", "message": "..."}`.

| # | Method and path | Body / query | Answer |
|---|---|---|---|
| 1 | `GET /v1/communities/{id}/moderation` | — | `200` settings, `ETag: "<version>"`. Never saved: mode `OFF`, version `0` |
| 2 | `PUT /v1/communities/{id}/moderation` | `{mode, categories, blocked_words, blocked_domains}`; `If-Match: "<version>"` **required** (`"0"` the first time) | `200` settings. `428` without If-Match, `412` stale, `400` invalid |
| 3 | `GET /v1/communities/{id}/moderation/findings` | `cursor`, `limit` 1–50 | `200 {items, next_cursor}`, newest first; no message text |
| 4 | `POST /v1/communities/{id}/moderation/try` | `{text}` (1–2000) | `200 {finding: null \| {stage, category, score, action}}`: what the saved settings would do. The text is neither stored nor logged. Up to 45 s while a model loads |

- `mode`: `OFF` (default) \| `FLAG` (put it in the report queue) \| `AUTO_HIDE`.
- `categories`: of `spam`, `insult`, `harassment`, `threat`. Hate speech and
  sexual content are not offered: the model has not been tested on them.
- `blocked_words`, `blocked_domains`: at most 200 each.
- Settings carry `available_categories` and `ai_enabled`: false while the
  community has AI switched off; the lists and flood limits still work then.
- Writes and tries are rate limited per user (`429`, `Retry-After`).

## Messaging routes it relies on

| Method and path | Caller | Answer |
|---|---|---|
| `POST /internal/v1/channels/{cid}/messages/{mid}/moderation` `{content_revision, action: FLAG\|HIDE, reason, category, confidence?, note?}` | Moderation only: header `X-Glitch-Internal-Key` = `MESSAGING_MODERATION_KEY`, a key no other route accepts | `200 {filed, hidden, stale}`. `stale`: the message was edited since, nothing was done. Idempotent: one automatic report per message |
| `POST /v1/channels/{cid}/messages/{mid}/appeal` `{note?}` | The author of a message hidden this way | `204`. Adds the note to the open report, for a person to read |

Queue items and reports of Messaging carry
`ai: null \| {category, confidence, appeal_note, appealed_at}`.

## Events

Consumed from queue `glitch-local-moderation`: `message.created`,
`message.edited`, `message.deleted`, `message.report_resolved`,
`message.author_purged`, `community.deleting`, `community.ai_settings_changed`.
Direct messages are ignored.

Messaging emits:

| Event | When | Payload (besides the envelope) |
|---|---|---|
| `message.moderated` | A message was hidden or shown again | `id`, `community_id`, `channel_id`, `thread_id`, `seq`, `author_id`, `content_revision`, `moderation_state`; ids and state only, never the text |
| `message.report_resolved` | A moderator closed an automatic report | `id`, `community_id`, `channel_id`, `user_id` (who decided), `content_revision`, `state` (`ACTIONED` \| `DISMISSED`) |
