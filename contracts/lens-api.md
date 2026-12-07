# Lens API (AI-9): GL-ADR-066 (Accepted)

Service `services/lens`, port 8095 (metrics: api 9195, worker 9295).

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
| 4 | `POST /v1/channels/{channel_id}/lens/github/start` | — | `200 {authorize_url}`: GitHub user authorization (state, PKCE). The BFF redirects to it |
| 5 | `GET /v1/github/callback` | `code`, `state` (from GitHub, through the BFF) | `302` to the web picker with a one-time `pick` token (60 s, bound to the user and the channel) |
| 6 | `GET /v1/github/pick/{token}/repos` | — | `200 {items: [{repo_id, full_name, private, permission, installation_id\|null}]}`: repos the user can share (filtered by the Q1 rule), each marked as installed or not |
| 7 | `POST /v1/channels/{channel_id}/lens/bindings` | `{pick_token, repo_id, branch, path_globs: [≤10], consent: true}` | `201` binding. `403 github_permission` (sharing right missing), `409 private_repo_public_channel`, `409 app_not_installed`, `422 consent_required` |
| 8 | `POST /v1/channels/{channel_id}/lens/urls` | `{url, consent: true}` | `201` binding. `422 url_rejected` (scheme, host or IP blocked) |
| 9 | `DELETE /v1/lens/bindings/{binding_id}` | — | `202`. Serving stops at once; the purge finishes within 5 min |
| 10 | `POST /v1/lens/bindings/{binding_id}/sync` | — | `202`. Rate limited to one request per 5 min per binding |
| 11 | `POST /v1/channels/{channel_id}/lens/ask` | `{question (≤ 2 000 chars), image_asset_id?}`. JSON, or SSE with `Accept: text/event-stream` | Answer below |
| 12 | `POST /v1/lens/asks/{ask_id}/feedback` | `{rating: 1\|-1, reason?}` | `204` |
| 13 | `POST /v1/github/webhook` | GitHub `push`, `installation`, `installation_repositories` | `204`. HMAC `X-Hub-Signature-256` is required. A webhook only schedules a sync; it never carries content into the index |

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
- **Visibility:** only the asker sees the answer in V1. It is kept for 7 days.

**SSE events:**

| Event | Data |
|---|---|
| `evidence` | Evidence list as soon as it is retrieved |
| `delta` | `{text}` |
| `done` | The full answer above |
| `error` | `{error}` |

The server closes the stream after `done` or `error`.

## Budgets (hard limits, env-configurable)

| Workload | Scope | Default |
|---|---|---|
| `lens.ask` | community, month | 300 000 tokens |
| `lens.ocr` | community, day | 500 pages |
| `lens.parse` | community, day | 200 files |
| `lens.sync` | GitHub installation, hour | 2 000 requests |

When `lens.ask` is exhausted, `ask` answers `429 budget_exceeded`. When any of the other three is exhausted, the job waits for the next period and its state becomes `DEFERRED`.
