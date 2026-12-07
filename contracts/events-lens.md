# Lens events (AI-9): GL-ADR-066 (Accepted)

The producer is `services/lens`, through its outbox relay. Events go to SNS topic `glitch-local-domain-events` (LocalStack only) and use the standard envelope (`schema_version 1`, CloudEvents attributes, `traceparent`).

The consumer is Search, on queue `glitch-local-lens`, filtered by `event_type` prefix `lens.`. The owner provisions this queue.

**Events carry ids and versions only, never document text.** Search reads the chunks through Lens `POST /internal/v1/artifacts/chunks`, using the internal key `LENS_INTERNAL_API_KEY`. So a replayed or late event can never bring back content that was purged.

## `lens.artifact.ready`

```json
{"artifact_id": "uuid", "channel_id": "uuid", "community_id": "uuid",
 "source": "ATTACHMENT|GITHUB|URL", "source_id": "uuid", "artifact_version": 3,
 "supersedes": ["uuid"], "sensitivity": "PUBLIC|PRIVATE", "chunks": 42}
```

Search takes the following steps:

1. Fetch the chunks with `artifact_id` and `artifact_version`. A `404` (purged) or `409 superseded` means the event is stale; Search acks and skips. The chunks response must name the same `community_id` and `channel_id` as the event, or nothing is indexed.
2. Index the chunks in `glitch-lens-chunks` with fields `channel_id`, `community_id`, `artifact_id`, `artifact_version`, `source`, `anchor`, `sensitivity` and BM25 text. **V1 is BM25 only** (IMPLEMENTED); an embedding field is PLANNED and will be added with a new index version behind the `glitch-lens-chunks` alias.
3. Delete the chunks of the `supersedes` ids.

Processing is idempotent on `(artifact_id, artifact_version)`. An older version arriving after a newer one is ignored.

## `lens.artifact.deleted`

```json
{"source_id": "uuid", "channel_id": "uuid", "artifact_ids": ["uuid"]}
```

The GitHub sync found files removed upstream (or no longer matching the binding). Lens has already deleted those artifacts; Search deletes their chunks by `artifact_id`. The event never carries paths or text.

## `lens.source.removed`

```json
{"source_id": "uuid", "channel_id": "uuid", "reason": "UNBOUND|LENS_DISABLED|AI_DISABLED|REVOKED|ASSET_DELETED"}
```

Search deletes every chunk of `source_id` with delete-by-query. When `source_id` is null and the reason is `LENS_DISABLED` or `AI_DISABLED`, it deletes every chunk of `channel_id`.

The Q3 promise is to stop serving at once and purge within 5 minutes. It holds even if this event is late, for two reasons:

- Lens checks binding and channel state on every ask.
- Search's internal retrieve takes `active_source_ids` from Lens and filters on them.

## Retrieve (Search internal, extended)

`POST /internal/v1/retrieve` gains three optional fields:

- `lens: {channel_id, active_source_ids: [...], max_sensitivity: "PUBLIC"|"PRIVATE"}`.
- With these fields, Search also returns hits from `glitch-lens-chunks` for that channel, limited to the active sources and to `PUBLIC` when `max_sensitivity` is `PUBLIC`.
- Hits come back in a **separate list `lens_evidence`** (ids `L1…`), so existing callers that read only `evidence` are unchanged. Each hit carries `kind: "LENS"`, `artifact_id`, `artifact_version`, `source_id`, `source`, `channel_id`, `title`, `path`, `commit`, `anchor`, `sensitivity`, `text` and `score`.
- Empty `active_source_ids`, a channel the user cannot read, or AI off for the channel → `lens_evidence: []`.
- ACL stays the same: the caller must be able to read the channel (`ReadableChannels`).
