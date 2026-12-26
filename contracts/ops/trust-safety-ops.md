# Trust & Safety ops API

GL-ADR-068 (**Proposed**). Status: **IMPLEMENTED** (2026-12-11). Services `community`, `messaging`, `broadcast`, `media`, `publishing`. Closes DRIFT-34.

Common rules: [ops-auth.md](ops-auth.md), [ops-audit.md](ops-audit.md). Lists answer `{items, next_cursor}` (keyset). Every write is T2 unless noted and writes the service's `ops_audit` row in the same transaction.

| Service | Route | Permission |
|---|---|---|
| community | `GET /ops/v1/communities?q=&filter=held\|delisted\|ai_disabled&state=` | `community.community.read` |
| community | `GET /ops/v1/communities/{id}` → `{community, channels}` | `community.community.read` |
| community | `GET /ops/v1/communities/{id}/members` | `community.member.read` |
| community | `POST /ops/v1/communities/{id}/takedown`, `/restore` | `community.community.takedown`, `.restore` |
| community | `POST /ops/v1/communities/{id}/delist`, `/relist` | `community.discovery.delist` |
| community | `POST /ops/v1/communities/{id}/ai-disable`, `/ai-enable` | `community.community.ai_disable` |
| messaging | `GET /ops/v1/reports?state=&community_id=` | `messaging.report.read` |
| messaging | `GET /ops/v1/reports/{id}` → `{report, evidence, reports}`. **Audited as a read**; clients must not poll it | `messaging.report.read` |
| messaging | `POST /ops/v1/reports/{id}/resolve` `{state: "ACTIONED"\|"DISMISSED"}` | `messaging.report.resolve` |
| messaging | `POST /ops/v1/messages/{id}/remove` | `messaging.message.remove` |
| broadcast | `GET /ops/v1/broadcasts?state=`, `GET /ops/v1/broadcasts/{id}` → `{broadcast, moderation}` | `broadcast.live.read` |
| broadcast | `POST /ops/v1/broadcasts/{id}/terminate` | `broadcast.live.terminate` |
| media | `GET /ops/v1/voice-sessions`, `GET /ops/v1/voice-sessions/{id}` → `{session, participants}` | `broadcast.live.read` |
| media | `POST /ops/v1/voice-channels/{id}/disconnect` `{user_ids?}` (none: everyone) | `media.voice.disconnect` |
| publishing | `GET /ops/v1/glints?state=&author=&community=`, `GET /ops/v1/glints/{id}` | `publishing.glint.read` |
| publishing | `POST /ops/v1/glints/{id}/takedown` | `publishing.glint.takedown` |

Suspending accounts: [identity-ops.md](identity-ops.md). How long evidence is kept (D9) waits for the owner; the default is 180 days.
