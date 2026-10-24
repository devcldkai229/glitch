# GLITCH — Identity Service P2: Application Session Audit and Session History

Act as a Senior Go Backend Engineer, Authentication Architect, PostgreSQL Engineer and Security Engineer.

Implement:

GET /v1/users/me/sessions

This is a REAL Identity Service API.

IMPORTANT: GLITCH uses AWS Cognito for authentication. This endpoint is for GLITCH application session audit, not for inventing a custom Cognito token store.

## 1. Mandatory audit

Read GLITCH architecture, functional specifications and Database Blueprint.

Inspect:

- Existing Auth Gateway.
- Real Cognito authentication integration.
- Session creation and logout logic.
- Refresh behavior.
- Session identifiers.
- Traefik authentication boundaries.
- Existing session audit writes.
- identity.user_sessions_audit.
- Existing migrations and indexes.

First determine whether GLITCH currently has a meaningful application-level session concept.

Do not invent session history if the system does not record it.

If session records are not being created, document the missing lifecycle integration and implement only the valid foundation.

## 2. Existing database model

Use the blueprint table:

identity.user_sessions_audit

Documented fields:

- id
- user_id
- session_hash
- device_label
- started_at
- last_active_at
- revoked_at
- revocation_reason
- ip_prefix
- user_agent_hash
- created_at
- updated_at
- version

Indexes:

UNIQUE(session_hash)

INDEX(user_id, started_at DESC)

Never store:
- Raw bearer tokens.
- Raw Cognito access tokens.
- Raw refresh tokens.
- Plaintext session secrets.
- Complete unnecessary personal fingerprinting data.

A session hash is not a token itself.

Choose a safe, documented hash/identifier strategy that matches the actual session architecture.

## 3. API semantics

GET /v1/users/me/sessions must:

- Require authentication.
- Resolve internal GLITCH user ID.
- Return only that user's application sessions.
- Use cursor pagination.
- Bound the page size.
- Return stable ordering.
- Return safe device/session display fields.
- Distinguish active, revoked and expired sessions where the real lifecycle supports this distinction.

Do not fabricate activity or active-session status.

If Cognito does not expose the exact device/session information needed, clearly state the limitation.

Do not claim a JWT is revoked merely because the local UI has removed its session card.

## 4. Safe response fields

Prefer a safe response projection such as:

- id
- device_label
- started_at
- last_active_at
- current_session
- revoked_at
- session_status

Only include fields supported by actual data.

Do not expose session_hash.

Do not expose raw IP addresses or raw user agents.

Use carefully minimized user-facing device information.

An ambiguous session status should be represented as unknown rather than incorrectly active.

## 5. Query strategy

Primary access pattern:

SELECT selected columns
FROM identity.user_sessions_audit
WHERE user_id = ?
ORDER BY started_at DESC, id DESC
LIMIT ?;

Use keyset pagination.

The blueprint contains:

(user_id, started_at DESC)

Evaluate whether this existing index is sufficient.

If stable keyset pagination materially benefits from an additional id column, consider an extended index:

(user_id, started_at DESC, id DESC)

Do not automatically create both indexes when one can replace the other.

Do not add another index to user_id if the composite index already covers the lookup.

GORM with explicit Select, Where, Order and Limit is appropriate.

A raw SQL projection is also acceptable if clearer.

Native pgx is not required merely to list sessions.

## 6. Correctness and security

Validate:

- Only own sessions are returned.
- Current session identification uses a trusted server-side session identifier.
- Revocation status is not inferred incorrectly.
- Expired app sessions are handled according to actual session semantics.
- Session hashes are never returned.
- Sensitive metadata is minimized.
- Query response is bounded.
- Session audits honor the project's retention policy.

If there is no application session registry and the system only validates stateless Cognito JWTs, do not create misleading records.

Document the required Auth Gateway integration instead.

## 7. Tests

Include:

- Unauthorized access.
- Empty session history.
- Multiple sessions.
- Cursor pagination.
- Stable ordering for equal started_at timestamps.
- Cross-user isolation.
- Revoked session display.
- Current session identification.
- No session hashes in JSON.
- No raw tokens in logs.
- No fabricated session records.
- Proper behavior when audit storage is unavailable.

## 8. Restrictions

Do not:

- Replace AWS Cognito session management.
- Create a new authentication provider.
- Build an unnecessary session microservice.
- Modify real AWS infrastructure.
- Run Terraform apply/destroy.
- Invent a "revoke all Cognito sessions" API in this task.
- Add fake data to production session tables.

Only implement the requested read endpoint and the minimum necessary owned persistence integration if the actual architecture already supports it.

## 9. Final report

Respond in Vietnamese with:

- Actual session architecture found.
- What the API can truthfully return.
- GORM/SQL query implementation.
- Index review.
- Security/privacy decisions.
- Test results.
- Any missing Auth Gateway integration.

SUCCESS means accurate, privacy-conscious session visibility, not merely a JSON array of invented login records.