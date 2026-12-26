# Search & Ask API (AI-2) — `services/search`

Status: IMPLEMENTED (phase A, GL-ADR-029). Design: [ai-search-ask-service.md](../docs/architecture/ai/ai-search-ask-service.md).
Edge: `api.localhost/search/*` (Traefik ForwardAuth + strip prefix; `/search/internal` blocked). Host port 8090.
Browser access only through the web BFF: `/api/gw/search/v1/*` (search, ask cancel/feedback) and `/api/bff/ask` (SSE).

## Auth

Public routes need an Identity **access** token (`Authorization: Bearer`), verified by Search itself (RS256, issuer, `client_id`, `token_use=access`, expiry). `X-Glitch-*` headers, when present, must match the claims. The user comes from Identity `ResolveByOIDC` (ACTIVE only).

| Case | Status |
|---|---|
| Missing/invalid token, header mismatch | 401 `unauthorized` |
| JWKS unavailable | 503 `auth_unavailable` |
| Profile missing or not ACTIVE | 403 `inactive` |
| Community/Messaging/Identity unavailable | 503 `unavailable` (fail closed) |
| Rate limit | 429 `rate_limited` + `Retry-After` |

Internal routes need `X-Glitch-Internal-Key: <SEARCH_INTERNAL_API_KEY>` (constant-time; empty server key → 503).

## `GET /v1/search`

Query: `q` (1–256), `community_id` (UUID), optional `channel_id`, `author_id`, `from`, `to` (ISO 8601), `has=attachment`, `cursor`, `limit` (1–50, default 20).
Only channels where the caller holds `VIEW_CHANNEL` + `READ_HISTORY` are searched; an unreadable `channel_id` returns an empty page (never 403). AI consent is not required.

```json
{ "items": [{ "message_id": "…", "channel_id": "…", "seq": 881, "author_id": "…", "created_at": "…",
              "thread_root_id": null, "snippet": [{"text": "chốt ", "hl": false}, {"text": "deadline", "hl": true}],
              "score": 3.21 }],
  "next_cursor": "opaque or null" }
```

Snippets are plain-text segments (no HTML). Deleted and non-VISIBLE messages are dropped at hydration.

## `POST /v1/ask` (Server-Sent Events)

Body: `{ "community_id": "…", "question": "1–500 chars", "channel_ids": ["…"]? }`. Response header `X-Ask-Id`.

| Event | Data |
|---|---|
| `meta` | `{ask_id, scope_channels}` |
| `evidence` | `{items: [{id: "E1", message_id, channel_id, seq, created_at, snippet, message_ids}]}` (sent before any token) |
| `delta` | `{text}` (citations outside the evidence set are removed while streaming) |
| `done` | `{state, reason?, citations?, usage?, cached?, fallback_hits?}` |

`state` / `reason`:
- `ANSWERED`: `citations: [{ref, message_id, channel_id, seq}]`, `usage: {in, out}`, `cached` when served from the 10-minute answer cache.
- `ABSTAINED`: `NO_EVIDENCE` (no model call), `NO_CITATION`, `MODEL_ABSTAINED`.
- `DENIED`: `AI_DISABLED` (community consent off).
- `FAILED`: `MODEL_BUSY`, `MODEL_UNAVAILABLE`, `BUDGET_EXCEEDED`, `DEPENDENCY_UNAVAILABLE`.
- `CANCELLED`: client disconnected or `/cancel`.

Every non-ANSWERED end carries `fallback_hits` (lexical, ≤5) when any exist. Limits: 10 asks/min per user, 60/min per community. Monthly token cap per community (`AI_MONTHLY_TOKEN_CAP`).

## `POST /v1/ask/{id}/cancel` → 202 · `POST /v1/ask/{id}/feedback` → 204

Only the asker; anyone else gets 404. Feedback body: `{rating: 1|-1, issue_type?: WRONG|OUTDATED|MISSING_CITATION|UNAUTHORIZED}`.

## `POST /internal/v1/retrieve` (QA, Catch-up)

```json
{ "user_id": "…", "community_id": "…", "query": "…", "channel_ids": ["…"]?,
  "time_range": {"from": "…", "to": "…"}?, "k": 8, "mode": "hybrid|lexical",
  "lens": {"channel_id": "…", "excluded_source_ids": ["…"], "max_sensitivity": "PUBLIC|PRIVATE"}? }
→ { "evidence": [{ "id": "E1", "chunk_id": "…|null", "channel_id": "…", "message_ids": ["…"],
                   "anchor_message_id": "…", "text": "[HH:mm] u:abcd: …", "score": 0.031, "created_at": "…" }],
    "lens_evidence": [{ "id": "L1", "kind": "LENS", "artifact_id": "…", "anchor": "p.4", "sensitivity": "PRIVATE", "text": "…", … }],
    "acl_policy_version": 42, "ai_enabled": true }
```

Evidence has passed both ACL layers and fresh hydration for `user_id`. Callers must not show it to anyone else. `lens_evidence` is filled only when `lens` is given (Lens AI-9, see [events-lens.md](events-lens.md#retrieve-search-internal-extended)). AI consent off → `evidence: []`, `ai_enabled: false`.

## `POST /internal/v1/index/rebuild` → 202

`{community_id, lexical?: bool}`: marks every live channel dirty from seq 0 (backfill). `GET /internal/metrics`: Prometheus.

## Health

`GET /health/live`; `GET /health/ready` (Postgres, Elasticsearch, Redis; 503 when degraded). Public at `/search/health*`.
