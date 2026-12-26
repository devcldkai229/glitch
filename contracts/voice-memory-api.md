# Voice Memory API (AI-11, GL-ADR-064)

Service `services/voice-memory`, port 8098 (metrics: api 9198, worker 9298).
The browser reaches it only through the BFF: `/api/gw/voicememory/v1/meetings/...`
(JSON) and `/api/bff/meeting-events?session=<id>` (SSE). The gateway refuses
`/v1/meetings/{id}/events`; the SSE route proxies it with the session's token.

Every route needs an Identity **access** token; the service re-verifies it and
resolves the ACTIVE user through Identity. The actor is always the verified
user. Errors are `{"error": "<code>", "message": "..."}`.

## Access rules

| Action | Who |
|---|---|
| Start (`POST /v1/meetings`) | In the voice channel now (Media), `VIEW_CHANNEL` + `CONNECT_VOICE` (Community), AI on for the community and channel |
| Consent | A person in the room (the roster comes from Media) |
| Read while not published | A participant who GRANTED, **only inside their presence intervals**; the meeting-wide summary only when their presence covers the meeting (first join to last leave, 60 s slack) |
| Read after publish | Anyone with `VIEW_CHANNEL` + `READ_HISTORY`, re-checked on every read |
| Stop, publish, delete | The requester, or `MANAGE_CHANNELS` (others withdraw their own consent) |
| Confirm / reject an item | Anyone who can read that item |

A session the caller may not read answers `404 session_not_found` (no
existence leak). Community unavailable answers `503` (fail closed).

## Live control

### `POST /v1/meetings`

`{ "channel_id": "<uuid>", "title": "optional, ≤ 120" }` → `201` (created) or
`200` (a live session already exists in the channel): a **live view**:

```json
{
  "id": "…", "channel_id": "…", "community_id": "…", "title": null,
  "status": "AWAITING_CONSENT", "end_reason": null, "requested_by": "…",
  "visibility": "PRIVATE", "published_at": null, "capture_epoch": 1,
  "policy_version": 1, "created_at": "…", "started_at": null,
  "capture_ended_at": null, "finalized_at": null, "retain_until": null,
  "is_requester": true, "purpose": "MEETING_NOTES", "retention_days": 30,
  "my_decision": "GRANTED",
  "consent": { "granted": 1, "missing": 2, "refused": 0,
               "participants": [{ "user_id": "…", "decision": "GRANTED" }] }
}
```

Statuses: `AWAITING_CONSENT → STARTING → ACTIVE ⇄ PAUSED_CONSENT/DEGRADED →
FINALIZING → READY | PARTIAL | FAILED`, and `DELETING → DELETED`.
End reasons: `STOPPED`, `CONSENT_DECLINED`, `CONSENT_WITHDRAWN`, `ROOM_EMPTY`,
`CAPTURE_FAILED`, `POLICY_DISABLED`, `EXPIRED`, `MAX_DURATION`, `KILL_SWITCH`,
`NO_SPEECH`.

Errors: `403 not_in_voice`, `403 access_denied`, `403 ai_disabled`,
`503 capture_disabled` (kill switch), `429 rate_limited` (5 / min).

### `GET /v1/meetings/channels/{channel_id}/live`

`200 { "session": <live view> | null, "capture_enabled": true }`.

### `POST /v1/meetings/{id}/consent`

`{ "decision": "GRANTED" | "DECLINED" | "WITHDRAWN" }` → live view. A decline
or withdrawal ends capture; a newcomer who has not decided pauses it with a new
`capture_epoch` (audio in that span is never processed).

### `POST /v1/meetings/{id}/stop`

Requester or `MANAGE_CHANNELS` → session (no consent block).

## Reading

### `GET /v1/meetings/channels/{channel_id}?limit=20&before=<cursor>`

Meetings of the channel the caller may open, newest first:
`{ "items": [<session>], "next": "<created_at>|<id>" | null }`.

### `GET /v1/meetings/{id}`

```json
{
  "session": { … },
  "access": { "scope": "FULL" | "PRESENT_ONLY", "summary_visible": true,
              "can_manage": false, "intervals": [{ "from_ms": 0, "to_ms": 754000 }] },
  "participants": [{ "user_id": "…", "label": "S1", "name": "An" }],
  "items": [{
    "id": "…", "kind": "DECISION" | "ACTION" | "TOPIC" | "QUESTION",
    "key": "database-postgresql", "state": "AGREED_IN_TRANSCRIPT",
    "statement": "…", "evidence": ["<segment_id>"], "first_ms": 0, "last_ms": 0,
    "assignee_id": null, "assignee": null, "due_phrase": null,
    "supersedes_id": null, "confirmed": null, "version": 2
  }],
  "report": { "revision": 1, "status": "READY", "model": "meta:muse-spark-1.3",
              "created_at": "…",
              "content": { "title": "…", "summary": "… [E1] …" | null,
                           "citations": { "E1": "<item id>" },
                           "chapters": [{ "window": 0, "start_ms": 0, "end_ms": 300000,
                                          "title": "…", "notes": "…" }] } } | null,
  "coverage": { "segments": 26, "first_ms": 0, "last_ms": 754000, "speech_ms": 610000,
                "gaps": { "STT_ERROR": { "count": 1, "ms": 4000 } } },
  "gaps": [{ "participant_id": null, "start_ms": 0, "end_ms": 0, "reason": "CONSENT_PENDING" }]
}
```

Item states. Decision: `PROPOSED`, `CONTESTED`, `AGREED_IN_TRANSCRIPT`,
`NEEDS_CONFIRMATION`, `REVOKED`, `SUPERSEDED`, `CONFIRMED_BY_USER`. Action:
`CANDIDATE`, `CONFIRMED`, `REJECTED`, `SUPERSEDED`. Topic: `NOTED`. Question:
`OPEN`, `ANSWERED`. Silence is never agreement. Speaker labels (`S1`) are
rendered to display names at read time; stored text keeps the labels.

### `GET /v1/meetings/{id}/transcript?from_ms=0&limit=200`

`{ "segments": [{ "segment_id", "participant_id", "speaker", "start_ms",
"end_ms", "language": "vi" | "en", "text" }], "next_from_ms": 123 | null }`,
cut to the caller's presence intervals.

### `POST /v1/meetings/{id}/ask`

`{ "question": "≤ 500 chars", "include_chat": false }` →
`{ "answer": "… [E1]", "abstained": false, "citations": [...], "model": "…" }`.
Citations are `segment` (`segment_id`, `start_ms`, `end_ms`, `speaker`,
`text`), `item` (`item_id`, `kind`, `start_ms`) or, with `include_chat`,
`message` (`channel_id`, `message_ids`, `created_at`, `text`, retrieved from
Search with the caller's own ACL). Every claim must cite valid evidence; no
valid citation means `abstained: true` and an empty answer. The answer is
private to the caller. `429` at 10 / min; `503 answer_unavailable`.

### `POST /v1/meetings/{id}/catch-up`

`{ "since_ms": 0 }` → same shape as Ask, built from windows, items and
segments after `since_ms` that the caller may see.

## Changes

### `POST /v1/meetings/{id}/briefing/audio`

`{ "language": "vi" | "en" | null }` → `audio/wav` (16-bit mono), `Cache-Control:
no-store`, header `X-Briefing-Language`. The briefing (title, summary when the
caller may see it, open decisions and action items) is built from what
`GET /v1/meetings/{id}` shows this caller and synthesized locally with Piper
per request; neither text nor audio is stored or sent to a provider. Language
defaults to a guess from the notes. `503 tts_unavailable` (voices missing or
`VOICE_MEMORY_TTS_ENABLED=false`): the web falls back to the browser voice.
Web proxy: `POST /api/bff/meeting-briefing?session=<id>&lang=` (the generic
gateway forwards text only and refuses this path).

### `POST /v1/meetings/{id}/items/{item_id}/confirm`

`{ "state": "CONFIRMED_BY_USER" | "REVOKED" | "CONFIRMED" | "REJECTED",
"expected_version": 2, "assignee_id": "<participant>" | null }` → the item.
`409 conflict` (stale version), `409 invalid_transition`,
`422 assignee_invalid` (not a participant, or not an action),
`404 item_not_found` (not visible to the caller).

### `POST /v1/meetings/{id}/items/{item_id}/done`

Follow-up of a confirmed action item (owner decision 2026-12-03: tracked
inside Voice Memory; there is no Task service). `{ "done": true | false,
"expected_version": 3 }` → the item with `done`. Only the assignee or the
person who confirmed it: `403 not_trackable` otherwise, and for any item that
is not a `CONFIRMED` `ACTION`. `409 conflict` (stale version), `404
item_not_found` (not visible to the caller). History: `item_events` rows
`DONE` / `REOPENED`.

### `GET /v1/meetings/me/action-items?status=open|done&limit=20&cursor=<opaque>`

Confirmed action items assigned to the caller across meetings, newest
confirmation first: `{ "items": [item + "confirmed_at" + "session": {id,
channel_id, community_id, title, started_at}], "next_cursor": … }`. Each
meeting's access rules are applied again on every read (channel access now,
presence window before publication); items the caller can no longer see are
left out. `400 invalid_cursor`.

### `POST /v1/meetings/{id}/publish`

Requester or `MANAGE_CHANNELS`, session `READY`/`PARTIAL` → session with
`visibility: "CHANNEL"`. Not reversible in V1 (delete instead).

### `DELETE /v1/meetings/{id}`

`202 { "id", "status": "DELETING" }`. The worker purges segments, items,
windows and artifacts, then moves the session to `DELETED`.

## Live notes stream (SSE)

`GET /v1/meetings/{id}/events` (through `/api/bff/meeting-events`). Metadata
only, never meeting text:

```
event: notes
data: {"status":"ACTIVE","end_reason":null,"segments":12,"items_changed":2}

event: end
data: {"reason":"READY" | "PARTIAL" | "FAILED" | "DELETED" | "ACCESS_ENDED"}
```

Polled every 3 s, `: ping` otherwise; access re-checked every 15 s. Clients
refetch `GET /v1/meetings/{id}` on `notes`.

## Events (outbox → SNS `domain-events`, LocalStack only in dev)

Envelope as in `contracts/asyncapi` (`event_id`, `event_type`,
`community_id`, `channel_id`, `occurred_at`, `traceparent`, `payload`).
Payloads carry ids only, never meeting text.

| `event_type` | Payload | Consumer |
|---|---|---|
| `voice_memory.report.ready` | `session_id`, `status` (`READY`/`PARTIAL`), `participant_ids` | Notification: `MEETING_NOTES` to each participant who still has `VIEW_CHANNEL` |
| `voice_memory.action_item.confirmed` | `session_id`, `item_id`, `assignee_id`, `confirmed_by` | Notification: `MEETING_NOTES` to the assignee (not on self-confirm) |
| `voice_memory.report.published` | `session_id`, `published_by`, `status` | None in V1. Notification does not fan out to whole channels yet (like `@everyone`, deferred to Notification phase N3); members find published notes in the channel's meeting history |
