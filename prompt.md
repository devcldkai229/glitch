# GLITCH — Identity Service P1: Production-Ready User Blocking APIs

Act as a Senior Go Engineer, PostgreSQL Performance Engineer, DDD Architect and Trust & Safety Engineer.

Implement the complete User Blocks API group:

1. POST /v1/users/me/blocks
2. GET /v1/users/me/blocks
3. DELETE /v1/users/me/blocks/{userId}

These are REAL backend APIs.

## 1. Mandatory audit

Read GLITCH's existing architecture, FR/NFR and Entity/Database Blueprint documents.

Focus on:
- identity.user_blocks
- FR-005 user blocking and content visibility
- Notification/Messaging/Discovery interactions
- privacy and data isolation

Inspect existing schemas, Go packages, repositories, API middleware and migrations before changing them.

Reuse existing functionality.

## 2. Data model and invariants

Preserve identity.user_blocks with:

- id
- blocker_user_id
- blocked_user_id
- reason_code
- expires_at
- created_at
- updated_at
- version

Preserve:

UNIQUE(blocker_user_id, blocked_user_id)

CHECK(blocker_user_id <> blocked_user_id)

The blocker must always be derived from the authenticated server-side principal.

Never trust blocker_user_id from the request.

Do not create cross-service database foreign keys.

If blocked_user_id belongs to Identity's own user_profiles table, follow the existing owner-schema relationship rules.

Define explicit behavior for:
- Blocking an existing user.
- Blocking oneself.
- Blocking an unknown/deleted user.
- Blocking an already-blocked user.
- Re-blocking after expiration.
- Unblocking an active block.
- Unblocking an already-unblocked user.

## 3. POST /blocks

Implement an authenticated block operation.

Validate target UUID and account state.

Ensure only one block record exists per blocker-target pair.

Prefer an atomic PostgreSQL upsert based on the existing unique constraint.

Use GORM OnConflict or parameterized SQL.

Do not perform an unsafe SELECT-then-INSERT without database uniqueness enforcement.

Decide and document:
- Whether blocks are permanent by default.
- Whether expires_at is supported in V1.
- How an expired block is reactivated.
- Whether reason_code is user-supplied or server-controlled.

Do not create multiple historical rows that violate the unique constraint.

If historical block events are necessary, use an appropriate existing audit mechanism rather than silently altering the unique model.

Repeated block requests must have defined idempotency semantics.

A block should become authoritative in Identity immediately after commit.

## 4. GET /blocks

Return only block records owned by the authenticated user.

Use keyset pagination if the list can grow.

Support a bounded page size.

Return safe user-facing information.

Do not return:
- Internal moderation reasons.
- Hidden profile data.
- Private account metadata.

Consider whether the API must show only active blocks or also expired ones.

Define the behavior explicitly.

Do not perform one Identity profile query per blocked user.

If profile data is needed, retrieve it in a single batch query from Identity-owned tables.

Use the existing UNIQUE(blocker_user_id, blocked_user_id) index for direct lookups.

If sorting by created_at DESC with cursor pagination becomes a real requirement, evaluate:

(blocker_user_id, created_at DESC, id DESC)

Do not add this index without checking existing indexes and query plans.

Do not use OFFSET pagination for arbitrarily growing lists.

## 5. DELETE /blocks/{userId}

Implement an idempotent unblock operation.

Use a conditional delete or status/expiration update consistent with the existing domain.

Do not delete records for another blocker.

Return an appropriate HTTP status.

If no matching active block exists, follow a documented idempotent behavior, for example 204.

Do not expose whether another user has blocked the requester.

## 6. Cross-service security

Blocking affects more than the user's block list.

Plan integration contracts for:

- Messaging: suppress prohibited direct interactions.
- Notifications: suppress blocked senders when applicable.
- Discovery: remove blocked identities from relevant suggestions.
- Realtime: avoid disclosing restricted user activity.
- Search: enforce applicable visibility restrictions.

Define directionality clearly.

For example, A blocking B is not automatically equivalent to B blocking A.

Do not assume that blocking revokes unrelated community permissions unless specified by product policy.

Do not join Identity tables directly from other services.

Use authorized APIs or an event-driven projection.

If the existing infrastructure requires publishing block events, use transactional outbox and the existing LocalStack SNS/SQS integration.

Do not publish an event before committing the block state.

Do not implement speculative queues or consumers.

For security-critical checks, stale asynchronous projections must not be treated as indefinitely authoritative.

Document failure behavior and required consistency bounds.

## 7. GORM / SQL strategy

Use:
- GORM for simple list and lookup queries.
- GORM OnConflict or SQL INSERT ... ON CONFLICT for atomic blocks.
- Parameterized SQL for efficient EXISTS checks when useful.
- Conditional updates/deletes for idempotent unblocking.

Native pgx is optional, not mandatory.

Avoid opening a second database pool merely to execute one raw query.

Keep transactions minimal.

Avoid N+1 profile lookups.

## 8. Tests

Implement:
- Successful block.
- Duplicate block.
- Concurrent duplicate blocks.
- Self-block rejection.
- Unknown target.
- Expired block reactivation.
- Unblock success.
- Repeated unblock.
- Cross-user isolation.
- Keyset pagination.
- Query index/constraint integration tests.
- Rollback on relevant transactional failure.
- Event contract tests if event publishing is implemented.

## 9. Scope restrictions

Do not modify Cognito, Terraform, S3 or real AWS resources.

Do not change Messaging/Notification code in this task.

Document required integration contracts instead.

Implement strictly within Identity Service and its owned tests/migrations/contracts.

## 10. Final report

Respond in Vietnamese with:

- API contracts.
- Domain rules.
- GORM versus SQL implementation decisions.
- Database constraints and indexes.
- Pagination strategy.
- Concurrency tests.
- Cross-service integration requirements.
- Files changed and actual test results.

Correct blocking semantics and privacy isolation are more important than prematurely optimizing a three-column lookup.