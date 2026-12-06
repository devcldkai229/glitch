# Interpreter API (AI-10, GL-ADR-062)

Service `services/interpreter`, port 8097. The browser reaches it only through
the BFF: `/api/gw/interpreter/...` (JSON) and `/api/bff/captions` (SSE).
Every route needs an Identity **access** token; the service re-verifies it and
resolves the ACTIVE user through Identity. Errors are
`{"error": "<code>", "message": "..."}`.

## Message translation

### `GET /v1/translate/languages`

`200 {"supported": ["vi", "en"], "profile_language": "vi" | "en" | null}`.

### `POST /v1/translate`

```json
{ "channel_id": "<uuid>", "message_id": "<uuid>", "target_language": "vi" }
```

`target_language` is optional. Without it, the target is the `locale` of the
caller's profile.

`200`:

```json
{
  "message_id": "…", "message_version": 3,
  "source_language": "en", "target_language": "vi",
  "translation": "…", "same_language": false,
  "quality_flags": ["NUMBER_MISMATCH"], "model": "ollama:qwen2.5:latest",
  "ai_generated": true, "cached": false
}
```

**Authorization.** The message is read from Messaging with the caller's own
token. If the caller cannot read the message, the answer is `404 not_found`,
and the message's existence is not revealed. For a community channel,
Community must allow AI there: `ai_enabled` must be on and the channel must
not be opted out. Otherwise the answer is `403 ai_disabled`.

**Behaviour.**

- Deleted, redacted and non-`VISIBLE` messages are not translated.
- The service caches a translation for 24 h, keyed by message version, target
  language, model and prompt version.
- When the source is already in the target language, `same_language: true`
  and the text comes back unchanged.
- A suspect model output is never returned. That covers an obeyed instruction
  in the message, an echo of the source, and a wrong script. The service
  retries once and then answers `503 translation_unavailable`.

**Errors.**

| Status | Code |
|---|---|
| 400 | `invalid_input` |
| 401 | `missing_token` / `invalid_token` |
| 403 | `inactive`, `ai_disabled` |
| 404 | `not_found` |
| 413 | `message_too_long` (more than 4000 characters) |
| 422 | `language_unsupported` (profile language is not vi or en) |
| 429 | `rate_limited` (with `Retry-After`; about 30/min per user) |
| 503 | `translation_unavailable`, `unavailable` |

Read aloud is done in the browser with `speechSynthesis`; this service has no
TTS.

## Live voice sessions

A session belongs to one voice channel. A channel has at most one live
session.

**Consent rule.** Capture runs only while every participant in the room has
`GRANTED`:

- A `DECLINED` or `WITHDRAWN` decision ends the session.
- A newcomer with no decision pauses it (`PAUSED_CONSENT`, new
  `capture_epoch`).
- Nothing said is stored.

### Session view

Every route below that returns a session returns this shape:

```json
{
  "id": "…", "channel_id": "…",
  "status": "AWAITING_CONSENT|STARTING|ACTIVE|PAUSED_CONSENT|DEGRADED|STOPPING|ENDED|FAILED",
  "end_reason": null,
  "requested_by": "<user id>", "capture_epoch": 1, "policy_version": 1,
  "started_at": null, "created_at": "…",
  "my_decision": "GRANTED|DECLINED|WITHDRAWN|null",
  "consent": {
    "granted": 2, "missing": 1, "refused": 0,
    "participants": [{"user_id": "…", "decision": "GRANTED"}]
  },
  "purposes": ["LIVE_CAPTION", "LIVE_TRANSLATION"], "retention": "NONE"
}
```

`end_reason` is one of `STOPPED`, `CONSENT_DECLINED`, `CONSENT_WITHDRAWN`,
`ROOM_EMPTY`, `ROOM_CHANGED`, `CAPTURE_FAILED`, `POLICY_DISABLED` or
`EXPIRED`.

### `POST /v1/speech/sessions` `{ "channel_id": "<uuid>" }`

- **Who may call:** a caller connected to that voice channel (Media says so)
  who has `VIEW_CHANNEL` and `CONNECT_VOICE`. The community must allow AI on
  the channel.
- **Responses:**
  - `201` creates the session. The request counts as the caller's own
    `GRANTED`.
  - `200` returns the session that is already live.
- **Errors:** `403 not_in_voice`, `403 access_denied`, `403 ai_disabled`,
  `429 rate_limited`.

### `GET /v1/speech/channels/{channel_id}/session`

- **Who may call:** a caller connected to that channel.
- **Response:** `200 {"session": <view> | null}`. The web polls this every
  4 s to show the consent prompt.

### `GET /v1/speech/sessions/{id}`

- **Who may call:** a participant while the session is live. After it ends,
  only the requester.
- **Errors:** anyone else gets `404 session_not_found`.

### `POST /v1/speech/sessions/{id}/consent` `{ "decision": "GRANTED" | "DECLINED" | "WITHDRAWN" }`

- **Who may call:** someone in the room.
- **Effect:** writes an append-only receipt and applies the consent rule at
  once.

### `POST /v1/speech/sessions/{id}/stop`

- **Who may call:** only the requester. Everyone else withdraws instead.
- **Effect:** the session moves to `ENDED` with `STOPPED`.

### `GET /v1/speech/sessions/{id}/captions?mode=original|translated[&lang=vi|en]`

Server-sent events. To listen, the caller must be in the room, the session
must be live, and the caller's own decision must be `GRANTED`. Without
`lang`, the translated mode uses the caller's profile language.

On connect, the stream replays the last 30 s, but never anything from before
the listener granted. It re-checks room membership and consent every 15 s.

Events:

- `status`: `{status, language?, mode?}`.
- `caption`:
  - For a segment: `{type:"segment", segment_id, participant_id,
    capture_epoch, start_ms, end_ms, language, text, …}`.
  - For a translation: `{type:"translation", segment_id, participant_id,
    target_locale, source_language, original, text, quality_flags, …}`.
  - The `TRANSLATION_UNAVAILABLE` flag means `text` is the original.
- `end`: `{reason}`. The stream then closes.
- `: ping`: a keep-alive comment.

## Internal: Media (called by Interpreter)

Both routes need `X-Glitch-Internal-Key`.

- `GET /internal/v1/voice/channels/{id}/roster` returns
  `{room, participants: [{user_id, identity, state, can_speak, self_mute, server_mute}]}`.
- `POST /internal/v1/voice/channels/{id}/ai-capture`
  `{speech_session_id, purpose: "interpreter"}` returns
  `{url, token, room, identity, participants}`.
  - The token is hidden and subscribe-only, and lasts 10 minutes. Its identity
    is `ai:interpreter:<session>`.
  - `url` is the SFU on the loopback.
  - When the channel has no open room, the answer is `404`.
