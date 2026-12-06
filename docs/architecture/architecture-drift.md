# GLITCH — Architecture Drift Report

> Code vs documentation, checked 2026-10-26 at `3ec6fc3`. Read alongside [current-repository-map.md](current-repository-map.md).
> **Nothing here has been fixed.** Each row records what the code does, what the docs say, and who should decide. Agents must not "fix" a row by changing application code or rewriting an ADR without the owner asking; when one is resolved, update or delete the row in the same PR.
>
> Precedence still applies: Accepted ADRs > requirements > curated docs > Word baselines; **code decides what is implemented**.

## 1. Layout and toolchain

| ID | Implemented (evidence) | Documented | Impact | Decide |
|---|---|---|---|---|
| DRIFT-01 | Compose lives in `deploy/docker/`, Traefik in `deploy/gateway/` (GL-ADR-021) | GL-ADR-017, `.cursor/rules/glitch-architecture.mdc`, service-boundaries §8 and system-overview §1 say `deploy/local/` | Agents following the Cursor rule look in a folder that does not exist | Owner: amend ADR-017 or record ADR-021 as superseding the path |
| DRIFT-02 | ~~Compose PG17, integration tests PG16~~ → **RESOLVED (2026-12-06):** every testcontainers helper and the Python suites run `postgres:17-alpine`, same major as Compose. Since 2026-12-06 Compose, the testcontainers helpers and `tools/load/perfdb.py` pin `postgres:17-alpine@sha256:266d3c25…` (multi-arch index) | GL-ADR-018/020 named 16 | Other images (Redis, Traefik, Elasticsearch, LiveKit…) are still tag-pinned | Bump the Postgres digest on purpose (all 14 places at once); pin the other images when they are next touched |
| DRIFT-03 | Every `go.mod` declares `go 1.25` / `1.25.0` | GL-ADR-018 validation line: "`services/*/go.mod` declare `go 1.24`" (the table note already mentions 1.25) | Low; the validation line is stale | Doc fix |
| DRIFT-04 | No `internal/bootstrap/`; wiring lives in `cmd/api/main.go`. No per-service `README.md` (Identity has `BLOCKS.md`, `SESSIONS.md`, `PREFERENCES.md`, `DELETION.md`) | `.cursor/rules/backend-conventions.mdc` and service-boundaries §7 list both | Agents may create empty packages to match the template | Treat the template as "create when needed" (already the stated intent) |
| DRIFT-05 | `tools/ci-affected.mjs` hard-codes the Go project list | Not documented | A new service that is not added there is silently skipped by CI | Any new-service PR must edit this file |

## 2. Implementation status claims

| ID | Implemented | Documented | Impact | Decide |
|---|---|---|---|---|
| DRIFT-06 | Identity serves 30+ feature routes (auth proxy, profile, preferences, blocks, sessions, deletion, onboarding, avatars, internal) | README table: "health APIs … feature handlers not yet" | Understates Identity; overstates nothing else | Doc fix |
| DRIFT-07 | ~~Password login via Cognito `USER_PASSWORD_AUTH`~~ → **RESOLVED (2026-12-05, GL-ADR-065):** Identity stores the password hash and issues the tokens; the custom login UI → password-login BFF is the design ([auth-login.md](auth-login.md)) | — | — | README / `security-standards.mdc` wording about a "Credentials stub" is outdated |
| DRIFT-08 | service-boundaries §8 lists five scaffolds | `subscription` and `gateway-auth` also exist | Low | Doc fix |
| DRIFT-09 | design-review §1/§5 say "ADR-018 vẫn Proposed" | Register marks GL-ADR-018 **Accepted** | Low | Doc fix |
| DRIFT-10 | ~~Traefik routes `/realtime/ws` with ForwardAuth~~ Resolved: `/realtime/ws` uses `realtime-ws-chain` (no `glitch-auth`, no compress); Realtime redeems a one-time ticket | event-backbone §4 / D-B4 | — | Closed when the gateway config is reloaded |

## 3. Architecture invariants partially met

| ID | Implemented | Intended | Impact | Decide |
|---|---|---|---|---|
| DRIFT-11 | 22 packages under `services/identity/internal/application/*` import `internal/adapters/outbound/postgres`, mostly for `postgres.ErrNotFound` | service-boundaries §7: dependencies point inward; application talks to ports | Use cases are coupled to the GORM adapter; swapping or faking persistence means faking the adapter's error | Owner. A fix would move the sentinel into `internal/ports` or the domain. Do not refactor as a side effect of another task |
| DRIFT-12 | `outbox_events` in all five schemas, written in TX. Relays (`cmd/outbox-relay`, LISTEN/NOTIFY + poll) exist for **Messaging** (`rt:ch:*`, `rt:user:*`; SNS LocalStack for `message.*`/`thread.*`), **Community** (`rt:comm:*`; SNS for member/ownership/lifecycle), **Subscription** (`rt:user:*`/`rt:comm:*`; SNS for entitlement/subscription changes) and **Notification** (`rt:user:*` only). Realtime subscribes `rt:ch:*`/`rt:user:*`/`rt:comm:*` and fans out to WS; Notification consumes SQS `glitch-local-notification` | GL-ADR-009/011: outbox → relay → Redis + SNS/SQS | **Identity** relay added with the erasure saga (`cmd/outbox-relay`, SNS for `identity.user.deletion_*`); all five services now relay | Closed by the erasure saga (2026-11-19) |
| DRIFT-13 | ~~QueryClient unused / profile fake-only~~ → **RESOLVED (2026-10-28):** TanStack Query used for Community live + Identity home/me/preview/sessions; profile live uses session accessToken | GL-ADR-026 | Live screens ship; fixture mode still available | Keep fixture path for offline UI |
| DRIFT-14 | ~~Middleware `/onboarding*` only~~ → **RESOLVED (2026-10-28):** matcher includes `/app/:path*` + onboarding; unauthenticated → `/login?callbackUrl=`. 2026-11-19: the temporary fixture-preview bypass is removed and the browser session no longer carries the access token | security-standards | Guest discover/preview still public at Traefik Community GET (by design) | Cognito E2E manual checklist in community-api-audit |
| DRIFT-15 | ~~`/identity/internal/*` routed publicly~~ → **RESOLVED (2026-12-06):** Traefik denies `/identity/internal`, `/cosmetics/internal` and `/realtime/internal` with `glitch-deny-edge` like every other service; `tools/arch-check.mjs` rule 8 fails CI when a routed service serves `/internal/*` without an edge deny; the BFF sends `IDENTITY_INTERNAL_KEY` only to Identity's own port | Internal APIs are service-to-service | — | — |

## 4. Tests and verification

| ID | Fact | Impact |
|---|---|---|
| DRIFT-16 | ~~Integration tests skip without Docker~~ → **RESOLVED (2026-12-06):** `libs/go/platform/testenv.Unavailable` skips on a developer machine but fails when `CI=true` or `GLITCH_REQUIRE_DOCKER=1`; search's conftest does the same | Locally, still read the output for `SKIP` |
| DRIFT-17 | ~~web node tests not run~~ → **RESOLVED (2026-11-20):** `nx run web:test-unit` (`node --test --experimental-strip-types "src/**/*.test.ts"`) runs in CI; `validation.test.ts` / `mappers-logic.test.ts` still copy helpers instead of importing them | Those two can drift from the shipped code | Import the real helpers when they lose their `@/` imports |
| DRIFT-18 | ~~No secret scanning, SBOM or dependency audit~~ → **RESOLVED (2026-12-06):** CI job `supply-chain` (gitleaks over history, `pnpm audit --prod --audit-level=high`, pip-audit over `uv.lock`, CycloneDX SBOM) and `govulncheck` per Go module. Go 1.26.11 toolchain. nx 22.7.12 since 2026-12-06 with overrides for its axios, brace-expansion and smol-toml; only moderate dev-only `minimatch` advisories under eslint remain (fix is a major bump) | Bump eslint tooling when Next ships it |

## 5. Stale environment notes

| ID | Fact | Documented |
|---|---|---|
| DRIFT-19 | LocalStack `SERVICES: sqs,sns,s3` | `deploy/docker/.env.example` comment: "LocalStack (SQS / SNS / S3 / Cognito IdP emulator)" |
| DRIFT-20 | Object storage is **real Amazon S3** since 2026-12-04 (`S3_MODE=aws`; GL-ADR-022/024 said LocalStack S3). The `S3_MODE=localstack` path remains in code | `.cursor/skills/glitch-database-design/SKILL.md` and GLITCH_01/03 mention MinIO; older plans say LocalStack S3 |
| DRIFT-21 | Word baselines GLITCH_01..04 still mention Keycloak, ECS, `glitch-core`, MinIO | Historical; superseded by GL-ADR-001/005/019/022. Never use them as implementation truth |
| DRIFT-22 | README "Contributing" refers to a PR template | No `.github/pull_request_template.md` exists |
| DRIFT-24 | Search covers messages from the moment the indexer runs; older content needs `pnpm search:backfill <communityId>` (no automatic full backfill of every community). `message.edited` events emitted before 2026-11-22 lack `community_id` and are skipped by the indexer | search §3 assumes continuous indexing | Existing local data is not searchable until backfilled | Run the backfill per community after deploying Search |
| DRIFT-25 | Search ACL follows Community `READ_HISTORY` at query time; GL-ADR-P01 (history visibility from join time) is still Open | ai-search-ask-service §6 | If P01 decides "from join", Community must expose it and Search needs no change beyond the bits | Owner decides P01 |
| DRIFT-26 | ~~Payment refunds are simulated locally~~ → **RESOLVED (2026-12-06):** `PAYOS_REFUND_MODE` (`mock` for a loopback PayOS URL, else `manual`). In manual mode a PayOS refund fails at once with `MANUAL_REQUIRED` (alert `PaymentRefundFailed`, P1); the operator transfers the money and records it with `POST /internal/v1/refunds/{id}/manual-settle` (`bank_reference`, idempotent, source `operator`). Cards stay simulated | GL-ADR-058 | Procedure: [runbooks.md#payment-refund-failed](../observability/runbooks.md#payment-refund-failed) | Owner signs off the procedure (R-17) before real money |
| DRIFT-27 | `subscription.payment_methods` and `payment_attempts.order_code` are no longer written (cards live in `payment.payment_methods`, GL-ADR-059) | Subscription migration 00008 and older docs describe the Subscription vault | Local test cards saved before 2026-12-02 must be added again | Drop the table in a later corrective migration once nothing reads it |
| DRIFT-28 | ~~Docs describe Cognito as the IdP~~ → **RESOLVED (2026-12-06):** README, arc42, system-overview, system-design, `.cursor/rules`, `.cursor/skills` and the `.claude` agents/rules/skills describe Identity as the token issuer (GL-ADR-065). What still names Cognito is history on purpose: the ADR register, `design-review.md` (banner), `auth-cutover-runbook.md`, `accountmigrate` (owner-run, deleted after the migration), migration 00011 comments, old UI prompts/handoffs and the Word baselines | — | — | `AGENTS.md` is owner-edited: its Security section still says "verified Cognito **access** token" and "Authentication (Cognito)"; the owner replaces "Cognito" with "Identity-issued" there |
| DRIFT-29 | **Security review 2026-12-06 (IDOR round 2), fixed:** Community channel management checks the channel's effective permission (hidden channel → 404), MEMBER overrides and role reorder respect the hierarchy, PRIVATE join without invite → 404, someone else's ownership transfer → 404; Realtime re-checks every subscription every 2 min and after reauth; Media voice moderation asks Community `can_moderate` (#65 `target_user_id`); voice-memory decisions need participant or manager; Identity `GET /users/*` returns a public projection and 404 to a blocked viewer; Broadcast moderators need `mayWatch` and cannot act on cohosts/moderators | — | Left as designed: presence lookups ignore blocks (P3); auth mail is sent synchronously, so response time can differ (documented in auth-login.md) | Revisit presence + blocks with the social graph work |
| DRIFT-30 | Q&A (AI-3) public replies cite only the question's channel; the design (Q5) also allows channels `@everyone` can read. Detection polls Messaging `range` (pull mode) because the `glitch-local-qa` queue does not exist yet; card staleness is checked lazily when a card is used | ai-qa-agent-service §1 Q5, §3.1 | Public answers find less evidence than designed; a question is seen within `QA_POLL_INTERVAL_S` (10 s) instead of at once; an edited source does not mark its card stale | Community RPC for `@everyone`-readable channels; the owner provisions the LocalStack queue `glitch-local-qa`, then the detector switches to SQS |
| DRIFT-23 | ~~Mixed-language UI~~ → **RESOLVED (2026-11-20):** every live screen, page title and validation message renders from `src/i18n` (en/vi, parity checked by `messages.test.ts`); the web runs on live services only (no fixture mode) | — | — | Keep new copy in the dictionaries (landing demo content included) |

## 6. Sensitive identifiers in committed docs

Until 2026-12-05 `docs/architecture/auth-login.md` named a real AWS account ID, region and Cognito pool ID (git history still has them; the current contract and the cutover runbook use placeholders). These are identifiers, not credentials, but they say which real account the `live/dev` root manages. The harness does not copy them anywhere. Whether they stay in the contract is the owner's call.
