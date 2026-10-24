# GLITCH — Identity Service P1: User Preferences, Privacy and Consent APIs

Act as a Senior Go Engineer, DDD Architect, PostgreSQL Engineer and Privacy-by-Design Engineer.

Implement these REAL Identity Service APIs:

1. GET /v1/users/me/preferences
2. PATCH /v1/users/me/preferences

Do not implement mocks.

## 1. Read the project first

Read GLITCH's three architecture, requirements and database blueprint documents.

Inspect:
- Identity Service implementation.
- Existing user_preferences migrations and models.
- Current authentication principal resolution.
- Existing consent behavior.
- Existing API conventions.
- Existing PostgreSQL indexes.

Preserve the database blueprint and reuse existing code.

## 2. Database contract

Use the existing identity.user_preferences entity.

Fields documented in the blueprint:

- id
- user_id
- allow_dm
- allow_mentions
- allow_discovery
- allow_behavior_tracking
- allow_ai_features
- allow_model_training
- safety_filter_level
- notify_push
- notify_email
- digest_frequency
- privacy_policy_version
- consent_updated_at
- created_at
- updated_at
- version

Preserve UNIQUE(user_id).

User preferences are a one-to-one relationship with the internal GLITCH user.

Do not create another privacy_settings or notification_preferences table unless existing design requires it.

Do not introduce unnecessary indexes.

The unique user_id index already supports the primary access pattern.

## 3. GET preferences

Implement an authenticated GET endpoint.

Resolve internal user ID from the trusted Cognito identity mapping.

Return only safe, user-facing preference fields.

Do not expose internal database metadata or hidden moderation data.

Ensure a preferences row exists through idempotent provisioning or a clearly defined initialization path.

Avoid performing writes on every GET.

Return a stable response DTO.

Use GORM for a single indexed lookup.

Do not require pgx for this simple read.

## 4. PATCH preferences

Implement partial updates.

CRITICAL:

Distinguish omitted boolean fields from false.

Use pointer-based DTO fields, nullable wrappers, JSON decoding with field-presence tracking, or an equivalent safe mechanism.

Never use struct-based mass updates that accidentally ignore false values or overwrite omitted fields.

Allowlist updateable fields.

Validate:
- safety_filter_level between 0 and 3.
- allowed digest_frequency values.
- locale/timezone rules if the existing preference model incorporates them.
- other enum/range constraints defined in the repository.

Do not permit clients to modify user_id, version or privacy_policy_version arbitrarily.

Record the applicable privacy policy version from trusted server configuration when updating legally relevant consent.

Do not conflate:
- allow_discovery
- allow_behavior_tracking
- allow_ai_features
- allow_model_training

These are independent user decisions.

Selecting a topic must never silently enable behavior tracking or model training.

Behavior tracking and model training must default to false unless a documented policy states otherwise.

## 5. Concurrency and transaction correctness

Use GORM for normal reads and updates.

Use optimistic concurrency based on the existing version column where appropriate.

An update should be conditional on the expected version or use a carefully documented atomic update strategy.

Handle concurrent updates without silent lost writes.

Return a clear conflict when the client edits a stale version, if version preconditions are part of the selected contract.

For consent changes:

- Persist the updated preference state.
- Update consent_updated_at.
- Persist the correct policy version.
- Record an appropriate audit trail where the existing architecture requires it.
- Write an outbox event in the same PostgreSQL transaction if downstream consumers depend on consent changes.

Do not call SNS/SQS directly before committing database state.

Do not invent an event consumer or queue without need.

## 6. Privacy enforcement

The system must not treat changing UI settings as equivalent to disabling downstream processing unless enforcement is connected.

Document how revoking consent affects:
- Discovery personalization.
- Behavioral event ingestion.
- AI processing.
- Model training.
- Notification delivery.

Implement the locally owned guarantees now, and document pending downstream integrations.

For opt-out changes, prefer default-deny behavior when the authoritative preference state is unavailable.

Do not log raw consent payloads with sensitive user context unnecessarily.

Do not leak preferences across accounts.

## 7. Query/index strategy

Primary queries:

- SELECT scoped fields WHERE user_id = ?
- UPDATE ... WHERE user_id = ? AND version = ?

Use the existing unique(user_id) index.

A second index on user_id is redundant.

Native pgx is not justified by default.

Use GORM transactions for atomic preference + audit/outbox writes.

Measure query performance rather than adding speculative indexes.

Avoid unnecessary Preload and SELECT *.

## 8. Test requirements

Include:
- GET default preferences.
- GET unauthorized.
- PATCH one field.
- Explicitly setting boolean false.
- Omitted fields are unchanged.
- Invalid enum.
- Invalid safety filter.
- Stale version/concurrent update.
- Consent opt-in.
- Consent opt-out.
- Model training remains disabled unless explicitly selected.
- Cross-user isolation.
- Rollback on audit/outbox failure.
- Proper idempotent row initialization.

## 9. Restrictions

Do not:
- Modify Cognito configuration.
- Modify frontend UI.
- Modify Community/Messaging services.
- Create new AWS resources.
- Run Terraform apply/destroy.
- Introduce duplicate data models.
- Implement a separate Privacy microservice.

## 10. Final report

Respond in Vietnamese with:

- Actual API contracts.
- GORM repository implementation.
- Transaction semantics.
- Schema/index changes, if any.
- Privacy and consent behavior.
- Test results.
- Any downstream integrations still required.

Success means users can safely read and update preferences without accidental consent changes or lost updates.