# Events and internal calls added for Search (2026-11-22)

Envelope unchanged (`event_id`, `event_type`, `schema_version` 1, `aggregate_*`, `community_id`, `channel_id`, `occurred_at`, `payload`), SNS raw delivery to SQS. All changes are additive.

## Events

| Event | Producer | Change | Payload |
|---|---|---|---|
| `message.edited` | Messaging | **fields added** | `id`, `channel_id`, `community_id`, `seq`, `author_id`, `content_revision`, `body` (null when not VISIBLE) |
| `community.ai_settings_changed` | Community | **new, durable (SNS)** | `community_id`, `enabled`, `disabled_channel_ids[]`, `version` |
| `channel.deleted` | Community | **now durable (SNS)**; was Redis only | `community_id`, `channel_id`, `slug` |

Consumed by `glitch-local-search` (no filter policy; Search acknowledges and skips unknown types): `message.created|edited|deleted`, `message.author_purged`, `channel.deleted`, `community.ai_settings_changed`, `community.deleting`, `identity.user.deleted`.

## gRPC `glitch.community.v1.AuthzService` (contracts/proto)

| RPC | Request | Response |
|---|---|---|
| `ReadableChannels` | `user_id`, `community_id`, `need[]` (default `VIEW_CHANNEL`, `READ_HISTORY`) | `channel_ids[]` (sorted), `policy_version`, `ttl_ms`, `ai_enabled`, `ai_disabled_channel_ids[]`. Non-member, banned, community not ACTIVE → empty |
| `ListChannels` | `community_id` | `community_state`, `channels[{id, state}]` (not DELETED), `ai_enabled`, `ai_disabled_channel_ids[]`; unknown → NOT_FOUND |

## REST

- Community `PATCH /v1/communities/{id}` accepts `ai: {enabled, disabled_channel_ids[]}` (MANAGE_COMMUNITY or owner, `version`/If-Match; stale → 412). `GET` responses include `ai` (default `{enabled: false, disabled_channel_ids: []}`).
- Messaging `POST /internal/v1/messages/range` (read key `MESSAGING_INTERNAL_API_KEY`): `{channel_id, after_seq ≥ 0, before_seq?, limit ≤ 500 (default 200)}` → `{items: [{id, community_id, channel_id, seq, kind, body (null if deleted), deleted, content_revision, moderation_state, has_attachment, created_at, author_id, thread_root_id}], next_after_seq}`; keyset on `uq_messages_channel_seq`.
