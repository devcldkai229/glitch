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
2. Index the chunks in `glitch-lens-chunks` with fields `channel_id`, `community_id`, `artifact_id`, `artifact_version`, `source`, `anchor`, `sensitivity` and BM25 text, plus the chunk's embedding in a model-named field (`emb_bge_m3_1024`, GL-ADR-067, IMPLEMENTED 2026-12-10). The consumer embeds the chunk text from Lens; if the embedder is down the chunk is indexed without a vector and a backfill loop adds it later, so an outage never delays BM25 or blocks the queue. A purge or supersede deletes the document, vector included. Retrieval fuses BM25 and kNN with RRF and falls back to BM25 (`LENS_HYBRID=off` turns the vector side off). The event itself is unchanged: ids only.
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
- Lens checks every Lens hit Search returns against the source's state in Postgres (`sources_info`: serving, same channel). A stopped source is dropped even while its chunks are still indexed.

## Retrieve (Search internal, extended)

`POST /internal/v1/retrieve` gains three optional fields:

- `lens: {channel_id, excluded_source_ids: [...], max_sensitivity: "PUBLIC"|"PRIVATE"}`.
- With these fields, Search also returns hits from `glitch-lens-chunks` for that channel, minus the excluded sources, and only `PUBLIC` ones when `max_sensitivity` is `PUBLIC`.
- `excluded_source_ids` (at most 500) lists the sources Lens has stopped (`PAUSED`, `ERROR`, `REVOKED`, `REMOVING`) and, in a guest-visible channel, private repos and URLs. It only saves result slots: Lens re-checks every hit, so a list past 500 costs recall, never safety (scale review S2).
- `active_source_ids` (a whitelist, at most 500) is still accepted for older callers. Lens stopped sending it, because the request grew with the number of sources and the list was cut at 500.
- Hits come back in a **separate list `lens_evidence`** (ids `L1…`), so existing callers that read only `evidence` are unchanged. Each hit carries `kind: "LENS"`, `artifact_id`, `artifact_version`, `source_id`, `source`, `channel_id`, `title`, `path`, `commit`, `anchor`, `sensitivity`, `text` and `score`.
- An empty `active_source_ids` (when sent), a channel the user cannot read, or AI off for the channel → `lens_evidence: []`.
- ACL stays the same: the caller must be able to read the channel (`ReadableChannels`).

## Events Lens consumes (S1)

Lens no longer finds new files only by polling. Queue `glitch-local-lens-ingest` (provisioned by `deploy/docker/localstack/init/01_bootstrap.sh`) subscribes to the domain-events topic. Its filter is these `event_type` values; the worker role `events` reads it.

| Event (producer) | Fields used | Lens action |
|---|---|---|
| `message.created` (Messaging) | `channel_id`, `community_id`, `attachment_ids` | With attachments, the channel's scan runs now. The scan keeps its own checks (`CLEAN`, size, format); the event carries no file. DMs (no `community_id`) are ignored. |
| `message.deleted` (Messaging) | `id` | Attachment sources of that message go to `REMOVING` (`ASSET_DELETED`) at once; the purge follows within 5 minutes. |
| `message.author_purged` (Messaging) | `channel_id` | The channel's files are re-checked at the next pass. |
| `channel.deleted` (Community) | `channel_id` | Lens turns off for the channel and purges. |
| `community.deleting` (Community) | `community_id` | Lens turns off for every channel of the community and purges. |
| `community.ai_settings_changed` (Community) | `community_id` | The community's channels are scanned next pass, which re-reads the AI switches. |

- Every action is idempotent (SQS is at-least-once). One batch is a few set-based statements, revocations first. Ids that are not UUIDs are ignored.
- A handler error retries the whole batch; after the queue's `maxReceiveCount` it goes to the DLQ.
- Polling stays as a slow reconciliation: `LENS_DISCOVERY_RECONCILE_S`, 900 s with the queue and 60 s without it. A failed scan is retried after 60 s.
- Metrics: `lens_events_total{event_type,outcome}` and `lens_discovery_lag_seconds`.
