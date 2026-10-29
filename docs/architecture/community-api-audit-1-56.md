# Community API audit — catalog #1–56 + frontend (pre-fetch)

> **Date:** 2026-10-28 · **Phase:** verify only (logic / query). **No fetch / BFF / TanStack Query / internal #57–62.**
> **Code authority:** `services/community` mux + ports. Plan header in `community-api-plan.md` (“HTTP chỉ /health”) is **stale**.

## 1. Backend catalog (#1–56)

| # | Status | Gap (one line) |
|---|---|---|
| 1 | PARTIAL | No `Idempotency-Key` on create |
| 2 | IMPLEMENTED | — |
| 3 | IMPLEMENTED | ETag = version |
| 4 | PARTIAL | No `rules` field (FE rules editor ahead of API) |
| 5 | IMPLEMENTED | Presign only; finalize via #4 |
| 6 | IMPLEMENTED | Cap 200 |
| 7 | IMPLEMENTED | Guest + optional Bearer (`OptionalAccessToken`); Traefik public GET; IX-5 not shipped |
| 8 | IMPLEMENTED | Guest + optional Bearer; Traefik public GET preview PathRegexp |
| 9 | IMPLEMENTED | — |
| 10 | PARTIAL | Immediate `DELETED`+`deleted_at` (plan: `DELETING` + async worker / relay) |
| 11 | PARTIAL | `Idempotency-Key` optional (plan: required) |
| 12–24 | IMPLEMENTED | — |
| 13 | IMPLEMENTED | ListMembers 1 SQL (CTE + grants); IX-1 keyset |
| 25–32 | IMPLEMENTED | — |
| 33–45 | IMPLEMENTED | — |
| 46–51 | IMPLEMENTED | — |
| 52–56 | IMPLEMENTED | — |

**Internal #57–62:** MISSING (evaluator exists for public `#15` only).  
**Outbox relay:** MISSING (writes exist; no publisher).  
**Indexes:** 00007 IX-1…IX-4 + 00008 `code_prefix` present. IX-5 / IX-6 deferred until measured.

### Hot-path EXPLAIN (this phase)

| Path | Coverage |
|---|---|
| §5.2 LoadAuthzSnapshot Q1–Q4 | Integration EXPLAIN (Index Scan; membership may use `uq_community_memberships_community_user` or `idx_community_memberships_user_status_joined` on small seed; channel PK + override unique) |
| §5.3 sidebar, slug, quota, discover, member list IX-1, channel tree | Existing suite |
| Full DoD `EXPLAIN (ANALYZE, BUFFERS)` on 50K-member seed | **Not** this phase |

## 2. Frontend readiness (fixtures / zustand — no fetch)

| API group | Surfaces | Status | Why |
|---|---|---|---|
| #7 discover | discover-view | Needs adapter | Fixture worlds; keyset + snake_case |
| #1 create | create-wizard | Needs adapter | No idempotency / #2 / S3 |
| #2 slug | create-wizard | Blocked | No call site |
| #3 / #8 header+preview | detail / space shell | Needs adapter | Bitstring perms; drop persona |
| #4 PATCH | general-settings | Needs adapter | `rules` not in API; If-Match |
| #5 assets | appearance | Blocked | No upload-url flow |
| #6 sidebar | home fixtures | Blocked | No Community my-memberships store |
| #9–10 lifecycle | lifecycle-settings | Needs adapter | Logic OK; persona owner |
| #11 join | join-action-bar | Needs adapter | Semantics OK |
| #12 leave | — | Blocked | No UI |
| #13–14 members | member-directory | Needs adapter | Identity ResolveBatch |
| #15 permissions | persona caps | Blocked | Wrong authority until #3/#15 fetch |
| #16–24 mod | people panels | Needs adapter | Path/id shape mismatches |
| #25–31 roles | role-manager | Needs adapter | bitstring + deny_bits |
| #32 role members | — | Blocked | No UI |
| #33–45 channels | workspace / manage / overrides | Needs adapter | DTO / ETag / before-after |
| #46–51 invites | invite UI + admin | Needs adapter | `expires_in`, `used_count`, Identity labels |
| #52–55 ownership | ownership panel | Needs adapter | Missing re-auth UX |
| #56 audit | audit timeline | Needs adapter | actor hydration + cursor |
| Messages / unread | channel viewport | Blocked | **Messaging**, not Community #33 |

### P0 fixed this phase

- `ALL_PERMISSION_BITS` index order aligned with Go `bits.go` §6 (required before bitstring codecs).
- Wire DTOs + mappers landed: `apps/web/src/lib/api/community-types.ts`, `lib/community/bitstring.ts`, `lib/community/mappers.ts`.
- **Fetch Phase 1 (workspace hydrate):** `CommunityClient` live/fake, BFF `GET /api/community/workspaces/[idOrSlug]` (+ `/members`), `NEXT_PUBLIC_COMMUNITY_DATA_SOURCE=fixture|live`, Identity ResolveBatch server-only.
- **Fetch Phase 2a (admin + entry):** browser → Traefik `/community/v1` via `liveCommunityClient` + Bearer `session.accessToken` (no per-mutation BFF). Live-wired: discover `#7`, create/slug `#1`–`#2`, join `#11`, settings PATCH `#4` (omit `rules`), lifecycle `#9`–`#10`, roles `#25`–`#31`, join-requests/bans/kick `#16`–`#24` (timeout needs membership version), invites `#46`–`#51` (+ redeem), ownership `#52`–`#55` (accept 403 → re-login message), audit `#56`. Fixture mode unchanged.
- **Fetch Phase 2b core:** GET `#14` returns `version`+`status`; FE `getMember`; live mute/ban/grant-revoke/nickname; channel manage `#34`–`#42` (`LiveManageView`); upload `#5` + appearance PATCH keys; leave `#12` (settings Advanced); sidebar `#6` via `useHomeDatasetLive` on Home + CommunityShell. Fixture unchanged. Out: overrides `#43`–`#45`, guest `#8`, redemptions `#51`, Messaging, Traefik public discover, `rules` field.
- **Fetch Phase 2c gaps:** client + UI for channel overrides `#43`–`#45`, invite redemptions `#51`, authenticated preview `#8` (guest Traefik still deferred), role members `#32` (role-manager Members tab), live members directory opens detail sheet. Fixture unchanged. Still out: Messaging, Traefik public discover/preview, `rules` write.
- **Fetch Phase 2d polish:** PATCH/GET/preview `#4`/`#3`/`#8` persist `rules` in `communities.settings` jsonb + bump `rules_version`; tree `#33` returns category `version`; FE rules editor live save; LiveManageView rename OCC from tree.
- **Identity + Community full live (no Messaging):** middleware `/app/*`; profile live session token (no `PROFILE_MOCK_TOKEN`); home `/me` overlay; handle availability; topics catalog fallback; public `/app/u/[handle]`; Cognito Hosted UI login; sessions list (revoke disabled); Community live: hide persona + simulator, settings-hub `#15`, preview sheet `#8`, zustand empty when live; Traefik guest GET discover/preview/invite + mux `OptionalAccessToken`; Cognito step-up `reauthForSensitiveAction` on ownership accept + delete 403.

### Phase 2a verify (2026-10-28)

Code-path review: live branches present for discover/create/join/settings/lifecycle/roles/join-requests/kick/bans/invites/ownership/audit + BFF hydrate/members. **Cognito + Traefik live smoke not run in this session** (manual checklist still required with `NEXT_PUBLIC_COMMUNITY_DATA_SOURCE=live`).

### Manual Cognito / Traefik checklist (not CI)

1. `NEXT_PUBLIC_COMMUNITY_DATA_SOURCE=live` + `NEXT_PUBLIC_IDENTITY_PROFILE_MODE=live`; compose Traefik + host Go APIs.
2. Guest (no Bearer): `GET api.localhost/community/v1/communities/discover`, `…/{slug}/preview`, `…/invites/{code}` → 200 without ForwardAuth.
3. Cognito Hosted UI sign-in → `/app` gated; profile `/me` + avatar access; home user overlay.
4. Ownership accept / community delete with stale `auth_time` → 403 → **Confirm identity** (`prompt=login`) → retry succeeds.
5. Session revoke: still unavailable (Identity list-only). Messaging UI: out of scope.

### Still deferred

- Workspace sample messages / unread must not hydrate from channel-tree `#33` (Messaging).
- IX-5 / IX-6; internal `#57–62`; outbox relay.
- Cognito E2E in CI (manual only).
- Identity session revoke write API.

## 3. Explicit non-goals (audit / Phase 1 baseline)

No IX-5/IX-6 migration, no internal authz, no outbox relay, no Messaging UI. Phase 2a does **not** add BFF proxies for mutations.
