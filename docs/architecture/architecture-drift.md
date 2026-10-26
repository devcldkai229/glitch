# GLITCH — Architecture Drift Report

> Code vs documentation, checked 2026-10-26 at `3ec6fc3`. Read alongside [current-repository-map.md](current-repository-map.md).
> **Nothing here has been fixed.** Each row records what the code does, what the docs say, and who should decide. Agents must not "fix" a row by changing application code or rewriting an ADR without the owner asking; when one is resolved, update or delete the row in the same PR.
>
> Precedence still applies: Accepted ADRs > requirements > curated docs > Word baselines; **code decides what is implemented**.

## 1. Layout and toolchain

| ID | Implemented (evidence) | Documented | Impact | Decide |
|---|---|---|---|---|
| DRIFT-01 | Compose lives in `deploy/docker/`, Traefik in `deploy/gateway/` (GL-ADR-021) | GL-ADR-017, `.cursor/rules/glitch-architecture.mdc`, service-boundaries §8 and system-overview §1 say `deploy/local/` | Agents following the Cursor rule look in a folder that does not exist | Owner: amend ADR-017 or record ADR-021 as superseding the path |
| DRIFT-02 | Compose runs `postgres:17-alpine`; integration tests use `postgres:16-alpine` (`services/*/tests/integration/schema_helper_test.go`) | GL-ADR-018 "postgres:16 (pin digest)"; ADR-020 validation "PostgreSQL 16"; README "PostgreSQL 17" | Tests do not run on the dev database version; images are not digest-pinned | Owner: pick one major version for both |
| DRIFT-03 | Every `go.mod` declares `go 1.25` / `1.25.0` | GL-ADR-018 validation line: "`services/*/go.mod` declare `go 1.24`" (the table note already mentions 1.25) | Low; the validation line is stale | Doc fix |
| DRIFT-04 | No `internal/bootstrap/`; wiring lives in `cmd/api/main.go`. No per-service `README.md` (Identity has `BLOCKS.md`, `SESSIONS.md`, `PREFERENCES.md`, `DELETION.md`) | `.cursor/rules/backend-conventions.mdc` and service-boundaries §7 list both | Agents may create empty packages to match the template | Treat the template as "create when needed" (already the stated intent) |
| DRIFT-05 | `tools/ci-affected.mjs` hard-codes the Go project list | Not documented | A new service that is not added there is silently skipped by CI | Any new-service PR must edit this file |

## 2. Implementation status claims

| ID | Implemented | Documented | Impact | Decide |
|---|---|---|---|---|
| DRIFT-06 | Identity serves 30+ feature routes (auth proxy, profile, preferences, blocks, sessions, deletion, onboarding, avatars, internal) | README table: "health APIs … feature handlers not yet" | Understates Identity; overstates nothing else | Doc fix |
| DRIFT-07 | Web password login is NextAuth Credentials → Identity `POST /auth/login` → Cognito `USER_PASSWORD_AUTH` (GL-ADR-025, [contracts/auth-login.md](../../contracts/auth-login.md)) | README "Credentials auth stub, not production OIDC"; `security-standards.mdc` "Do not treat email/password Credentials stubs as the production design" | Contradictory guidance on whether the Credentials path is the design | Owner: README and the Cursor rule predate ADR-025 |
| DRIFT-08 | service-boundaries §8 lists five scaffolds | `subscription` and `gateway-auth` also exist | Low | Doc fix |
| DRIFT-09 | design-review §1/§5 say "ADR-018 vẫn Proposed" | Register marks GL-ADR-018 **Accepted** | Low | Doc fix |
| DRIFT-10 | Traefik routes `/realtime/ws` with ForwardAuth | `services/realtime` has no WebSocket handler | Route is a placeholder | None until Realtime lands |

## 3. Architecture invariants partially met

| ID | Implemented | Intended | Impact | Decide |
|---|---|---|---|---|
| DRIFT-11 | 22 packages under `services/identity/internal/application/*` import `internal/adapters/outbound/postgres`, mostly for `postgres.ErrNotFound` | service-boundaries §7: dependencies point inward; application talks to ports | Use cases are coupled to the GORM adapter; swapping or faking persistence means faking the adapter's error | Owner. A fix would move the sentinel into `internal/ports` or the domain. Do not refactor as a side effect of another task |
| DRIFT-12 | `outbox_events` exists in all five schemas; Identity and Community write rows in the same TX (incl. `community.archived`/`restored`/`deleting`); **no relay or publisher exists**; no Go code uses SNS/SQS | GL-ADR-009/011: outbox → relay → SNS/SQS with consumers + inbox dedup | Rows accumulate unpublished; Community soft-delete finalizes in-API (no worker) but downstream never sees events until a relay exists | Planned work; the relay needs its own design (P10) |
| DRIFT-13 | `QueryClientProvider` is mounted but no component uses `useQuery`/`useMutation`; profile data comes from `fakeIdentityClient` unless `NEXT_PUBLIC_IDENTITY_PROFILE_MODE=live` | GL-ADR-026 / nextjs-bff.md: TanStack Query for client reads, BFF aggregation | Expected for the current fixture stage | Adopt with the first live data screen |
| DRIFT-14 | Web middleware matches `/onboarding*` only; `/app/*` (home, profile, settings) is not session-gated | security-standards: no auth bypass; this branch wires live profile APIs | Once `/app/profile` calls live Identity, an unauthenticated visitor reaches the page shell (the API still returns 401) | Gate `/app/:path*` before live mode ships |
| DRIFT-15 | Traefik `identity-internal` routes `/identity/internal/*` publicly without ForwardAuth; protection is only `X-Glitch-Internal-Key` | Internal APIs are service-to-service | A leaked internal key is usable from the edge | Owner: keep off the public router in non-local environments |

## 4. Tests and verification

| ID | Fact | Impact |
|---|---|---|
| DRIFT-16 | Integration tests call `t.Skipf` when Docker is unavailable | `nx run <svc>:test-integration` can "pass" with nothing executed. Always check for `SKIP` in output |
| DRIFT-17 | `apps/web/src/**/*.test.ts` use `node:test`, are not an Nx target and are not run in CI; `validation.test.ts` copies helpers instead of importing them | Web logic tests can rot silently and may not test the shipped code |
| DRIFT-18 | CI has no secret scanning, SBOM or dependency audit | `devsecops-review` skill expects these gates; currently unmet |

## 5. Stale environment notes

| ID | Fact | Documented |
|---|---|---|
| DRIFT-19 | LocalStack `SERVICES: sqs,sns,s3` | `deploy/docker/.env.example` comment: "LocalStack (SQS / SNS / S3 / Cognito IdP emulator)" |
| DRIFT-20 | Object storage is LocalStack S3 (GL-ADR-022/024) | `.cursor/skills/glitch-database-design/SKILL.md` and GLITCH_01/03 mention MinIO |
| DRIFT-21 | Word baselines GLITCH_01..04 still mention Keycloak, ECS, `glitch-core`, MinIO | Historical; superseded by GL-ADR-001/005/019/022. Never use them as implementation truth |
| DRIFT-22 | README "Contributing" refers to a PR template | No `.github/pull_request_template.md` exists |

## 6. Sensitive identifiers in committed docs

`contracts/auth-login.md` names a real AWS account ID, region and Cognito pool ID. These are identifiers, not credentials, but they say which real account the `live/dev` root manages. The harness does not copy them anywhere. Whether they stay in the contract is the owner's call.
