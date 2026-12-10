# Lens API (AI-9): GL-ADR-066 (Accepted)

Service `services/lens`, port 8100 (metrics: api 9195, worker 9295).

**How the browser reaches it.** Only through the BFF:

- gateway `/api/gw/lens/v1/...` (GET, POST, PUT, DELETE);
- SSE proxy `/api/bff/lens-ask` for answers;
- browser redirects for the GitHub flow (`/api/bff/lens-github/*`).

There is no Traefik route. The GitHub webhook is the only unauthenticated route. It is mounted only when `LENS_GITHUB_WEBHOOK_SECRET` is set, and it is verified by HMAC.

**Identity and errors.**

- Every other route needs an Identity **access** token. The service re-verifies it, and the actor is always the verified user.
- Errors use the shape `{"error": "<code>", "message": "..."}`.
- A channel the caller cannot read answers `404`.
- If Community is unavailable, the answer is `503` (fail closed).
- If AI is off for the community or the channel, the answer is `403 ai_disabled`.
- If Lens is off for the channel, the answer is `409 lens_disabled`.
- If a hard budget is exhausted, the answer is `429 budget_exceeded`, with `Retry-After` when the period is known.

## Access rules

| Action | Who |
|---|---|
| Read channel Lens settings and resources | `VIEW_CHANNEL` + `READ_HISTORY` on the channel |
| Enable or disable Lens, change `cloud_for_private` | `MANAGE_CHANNELS` on the channel. The body carries the consent version shown |
| Connect a GitHub repo | `MANAGE_CHANNELS` on the channel, plus a valid GitHub sharing right: `admin` or `maintain` for a private repo, read for a public repo. A private repo may only be bound to a channel that is not guest-visible |
| Add or remove a public URL | `MANAGE_CHANNELS` |
| Remove any binding | `MANAGE_CHANNELS`, or the user who granted it |
| Ask | `VIEW_CHANNEL` + `READ_HISTORY`; Lens on; AI on |

## Routes

| # | Method and path | Body / query | Answer |
|---|---|---|---|
| 1 | `GET /v1/channels/{channel_id}/lens` | — | `200 {channel_id, lens_enabled, cloud_for_private, guest_visible, ai_enabled, consent_version, accepted_consent_version, resources: {attachments, bindings}, budgets: {ask_used, ask_cap}, version}`, with `ETag`. `consent_version` is the text to show now; `accepted_consent_version` is what the channel accepted (null before). Version `0` means no settings row yet |
| 2 | `PUT /v1/channels/{channel_id}/lens` | `{lens_enabled, cloud_for_private, consent_version}`; `If-Match` to update (omit only to create) | `200` settings (same body as #1). `412 version_conflict`, `400 consent_outdated`, `400 invalid_input` (`cloud_for_private` without Lens), `403 ai_disabled` (enabling while AI is off). Disabling stops serving in the same transaction and starts the purge |
| 3 | `GET /v1/channels/{channel_id}/lens/sources` | `cursor`, `limit` 1–50 | `200 {items: [{id, kind: ATTACHMENT\|GITHUB\|URL, title, state, sensitivity, artifacts, last_synced_at, error_code}], next_cursor}` |
| 4 | `POST /v1/channels/{channel_id}/lens/github/start` | — | `200 {authorize_url}`: GitHub user authorization (state + PKCE S256, kept 10 min in Redis as a hash, bound to the user and the channel). The BFF redirects to it. Needs Lens on (`409 lens_disabled`); `503 github_unconfigured` when the App is not set up |
| 5 | `POST /v1/github/callback` | `{code, state}` (GitHub sends them to the BFF callback, which posts them here with the user's token) | `200 {pick_token, channel_id, expires_in: 600}`; the BFF redirects to the picker. The state is single-use and must belong to the caller (`400 invalid_state` otherwise, also for a bad code). Lens exchanges the code, lists the shareable repos, then **revokes the user token**; only the repo list is kept behind the pick token (10 min, bound to the user and the channel) |
| 6 | `GET /v1/github/pick/{token}/repos` | — | `200 {channel_id, items: [{repo_id, full_name, private, permission, installation_id, default_branch, allowed_here}], install_url}`: repos where the App is installed and the user may share them (Q1). `allowed_here: false` marks a private repo when the channel is guest-visible (Q2). `install_url` lets the user add the App to more repos. Another user's token → `404` |
| 7 | `POST /v1/channels/{channel_id}/lens/bindings` | `{pick_token, repo_id, branch, path_globs: [≤10], consent: true}` | `201` binding (source, state `PENDING` until the first sync). Q2 holds for the binding's life: a private repo whose channel later becomes guest-visible is never served there (Ask filters it at once) and the next sync pass revokes it (`REVOKED`, purged within 5 min). Files whose content holds a credential (cloud keys, provider tokens, private keys, JWTs) are not indexed; generic `password=`/`api_key:` values and URL passwords are stored as `[REDACTED]`. `403 github_permission` (sharing right missing), `409 private_repo_public_channel`, `409 app_not_installed`, `409 already_bound`, `409 binding_limit` (10 GitHub bindings per channel), `422 consent_required`, `400 invalid_input` (branch or glob). The pick must come from this channel (`404`) |
| 8 | `POST /v1/channels/{channel_id}/lens/urls` | `{url, consent: true}` | `201` binding (kind `URL`, sensitivity `PUBLIC`, fetched within a minute, then every 24 h with ETag / Last-Modified). `422 url_rejected` with `reason` (`scheme`, `credentials` (user info, or a signature/token/key in the query), `port`, `ip_literal`, `host`, `invalid_url`, `unreachable` (does not resolve, or resolves to a non-global address: one code, so the answer reveals no internal host name)), `422 consent_required`, `409 already_bound`, `409 binding_limit` (20 URLs per channel), `409 lens_disabled`. Later fetch failures show on the source as `error_code` `url_gone`, `url_forbidden`, `url_robots_disallowed`, `url_content_type`, `url_too_large`, `url_blocked_address` (the URL stops serving) or `url_unavailable` (retried in an hour) |
| 9 | `DELETE /v1/lens/bindings/{binding_id}` | — | `202`. Serving stops at once; the purge finishes within 5 min |
| 10 | `POST /v1/lens/bindings/{binding_id}/sync` | — | `202`: the GitHub or URL binding is polled at the next worker pass. `MANAGE_CHANNELS` or the user who granted it (`403`); attachments and unknown ids `404`. Rate limited to one request per 5 min per binding (`429`), counted only after authorization |
| 11 | `POST /v1/channels/{channel_id}/lens/ask` | `{question (≤ 2 000 chars), image_asset_id?}`. JSON, or SSE with `Accept: text/event-stream` | Answer below; `X-Ask-Id` header. Checked before the stream starts: `404` (cannot read), `409 lens_disabled`, `403 ai_disabled`, `400 invalid_input`, `429 rate_limited` (10 a minute per user), `429 budget_exceeded`, `503` (Search or Community down). `image_asset_id` is PLANNED: `400 image_not_supported` for now. JSON mode answers `503` when the model is unavailable |
| 12 | `POST /v1/lens/asks/{ask_id}/feedback` | `{rating: 1\|-1, reason?: INACCURATE\|MISSING_SOURCE\|NOT_USEFUL\|WRONG_CITATION}` | `204` (upsert). Only the asker, while the ask is kept (7 days); anyone else `404` |
| 13 | `POST /v1/github/webhook` | GitHub `push`, `installation`, `installation_repositories` | `204`. HMAC `X-Hub-Signature-256` is required (`401` otherwise), body ≤ 1 MB. A webhook only schedules a sync; it never carries content into the index. `404` when `LENS_GITHUB_WEBHOOK_SECRET` is unset |
| 14 | `GET /v1/channels/{channel_id}/lens/audit` | `cursor` (an event id), `limit` 1–100 (default 50) | `200 {items: [{id, at, actor_type: USER\|SYSTEM, actor_id, action, target_type: CHANNEL\|SOURCE, target_id, reason, details}], next_cursor}`, newest first, `Cache-Control: no-store`. `MANAGE_CHANNELS` only (`403`); a channel the caller cannot read `404`. Actions: `LENS_ENABLED`, `LENS_DISABLED`, `SETTINGS_CHANGED`, `SOURCE_ADDED`, `SOURCE_REMOVED`, `SOURCE_REVOKED`, `SOURCE_PURGED`, `SYNC_REQUESTED`. `details` holds only `kind`, `sensitivity`, `cloud_for_private`, `consent_version`, `sources_removed`, GitHub `repo_id`/`repo_private` (no `installation_id`, since 2026-12-10) and a URL's `host`: never titles, paths, full URLs or question text. Rows are written in the same transaction as the change and cannot be edited or deleted (`lens.audit_events`, migration 00006); they are kept 30 days, then the janitor deletes them (migration 00007, owner decision 2026-12-10) |

## Ask answer

```json
{
  "ask_id": "uuid", "answer_md": "The handler checks the signature [E1] ...",
  "status": "ANSWERED",
  "evidence": [
    {"ref": "E1", "kind": "GITHUB", "title": "api/webhook.go", "anchor": "L40-L58",
     "commit": "abc123", "url": "https://github.com/o/r/blob/abc123/api/webhook.go#L40-L58"},
    {"ref": "E2", "kind": "MESSAGE", "message_id": "uuid", "channel_id": "uuid"},
    {"ref": "E3", "kind": "ATTACHMENT", "asset_id": "uuid", "title": "spec.pdf", "anchor": "p.4"}
  ],
  "model_scope": "local", "limitations": "Only the main branch is connected."
}
```

- **`status`:**
  - `ANSWERED`;
  - `INSUFFICIENT_EVIDENCE`: no answer is invented;
  - `REFUSED`: the question asked for secrets, or for data from another channel.
- **Citations:** every `[E#]` maps to evidence the caller can read now. Unknown refs are removed, while streaming too.
- **`model_scope`:**
  - `cloud`: public evidence only;
  - `local`: there is private evidence and `cloud_for_private` is off;
  - `cloud_private`: there is private evidence and `cloud_for_private` is on.
- **Visibility:** only the asker sees the answer in V1. It is kept for 7 days (the question as a SHA-256 hash only) and deleted at once when Lens or AI is turned off for the channel.
- **Evidence:** Lens chunks of sources serving *now* and channel messages, both from Search under the asker's channel ACL. Search scopes Lens chunks to the channel and skips the sources Lens sends as excluded. Lens then checks every hit against the source's state in Postgres, so a removed binding is dropped even if Search still has it. Up to 6 Lens items and 4 messages, packed as escaped data blocks. `done.evidence` lists only the cited items; each item carries `sensitivity`.
- **Order of checks:** the channel read check comes first. Lens settings, the AI flags, guest visibility and the exclusions are then read in parallel. The API reuses Community's channel directory (AI flags) for up to 10 s; Search checks AI again on every ask.
- **Model routing (Q4):** profile `lens.ask.local` (Ollama only) when `model_scope` is `local`, otherwise `lens.ask` (Meta first).

**SSE events:**

| Event | Data |
|---|---|
| `evidence` | Evidence list as soon as it is retrieved |
| `delta` | `{text}` |
| `done` | The full answer above |
| `error` | `{error: "model_unavailable"}` |

The server closes the stream after `done` or `error`.

## Budgets (hard limits, env-configurable)

| Workload | Scope | Default |
|---|---|---|
| `lens.ask` | community, month | 300 000 tokens |
| `lens.ocr` | community, day | 500 pages |
| `lens.parse` | community, day | 200 files |
| `lens.sync` | GitHub installation, hour | 2 000 requests |

When `lens.ask` is exhausted, `ask` answers `429 budget_exceeded`. When any of the other three is exhausted, the job waits for the next period and its state becomes `DEFERRED`.
