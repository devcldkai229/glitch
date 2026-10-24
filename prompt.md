# GLITCH — Identity Service P0: Avatar Management & Complete User Onboarding

You are a Senior Go Backend Engineer, PostgreSQL Performance Engineer, DDD Architect, AWS S3 Integration Engineer, and Security Engineer.

Implement the complete Avatar and Onboarding API group for GLITCH.

This is a REAL BACKEND IMPLEMENTATION task. Do not create mock APIs.

## 1. Required project analysis

Before coding, read the actual repository and the GLITCH architecture documents:

- GLITCH_01_System_Design_Architecture_Blueprint_VI
- GLITCH_02_Features_FR_NFR_Specification_VI
- GLITCH_03_Entities_Enums_Relationships_Indexing_Master_VI

Focus on Identity & User Profile, FR-002, FR-003, FR-007, storage security, indexing and onboarding.

Inspect:
- Existing Identity Service.
- Database schema and migration history.
- Existing profile, avatar, interests and onboarding implementations.
- GORM and pgx usage.
- Real AWS Cognito authentication.
- Existing LocalStack S3 bucket, endpoint, configuration and ownership.
- Existing Next.js onboarding API contracts.

The current project uses REAL AWS Cognito for authentication and LocalStack S3 for development storage. Do not reintroduce Keycloak because older documents mention it.

Reuse already implemented routes and tables. Do not create duplicates.

## 2. APIs to implement

Implement or complete exactly these eight APIs, using the existing route prefix conventions if they differ:

### Avatar
1. POST /v1/users/me/avatar/upload-intent
2. POST /v1/users/me/avatar/complete
3. PUT /v1/users/me/avatar/dicebear

### Onboarding
4. GET /v1/onboarding/topics
5. PUT /v1/users/me/interests
6. GET /v1/users/me/interests
7. GET /v1/users/me/onboarding
8. POST /v1/users/me/onboarding/complete

For each endpoint define:
- Request DTO.
- Response DTO.
- Authentication requirement.
- Validation.
- Error codes.
- Idempotency semantics.
- Transaction boundary.
- Database queries.
- Index usage.
- Failure and retry behavior.
- Unit/integration tests.

Reuse existing API contracts wherever possible.

## 3. Domain and database ownership

Identity owns user profile and explicit preferences.

Preserve the existing blueprint entities:

- identity.user_profiles
- identity.user_topic_interests

Important user_profiles fields:
- id
- oidc_issuer
- oidc_subject
- handle
- handle_normalized
- display_name
- avatar_object_key
- status
- deleted_at
- version

Important user_topic_interests fields:
- id
- user_id
- topic_key
- weight
- source
- captured_at
- expires_at
- created_at
- updated_at
- version

Preserve these indexes:

- UNIQUE(oidc_issuer, oidc_subject)
- UNIQUE(handle_normalized) WHERE deleted_at IS NULL
- UNIQUE(user_id, topic_key, source)
- INDEX(user_id, weight DESC)

Inspect whether topic_catalog and onboarding_progress tables already exist.

If not, implement the smallest justified schema extension using versioned SQL migrations.

Do not duplicate existing entities.

Do not put user topic preferences in Cognito custom attributes.

Never trust a client-supplied user_id.

Resolve the authenticated actor from the verified Cognito identity and internal GLITCH user mapping.

## 4. Avatar upload flow

Use the EXISTING LocalStack S3 bucket.

Never create a new bucket automatically.

Never fall back to real AWS S3.

Implement an authenticated presigned upload flow.

### Upload intent

POST /v1/users/me/avatar/upload-intent

The endpoint must:

1. Authenticate the user.
2. Verify account status allows profile modifications.
3. Validate proposed MIME type and file size.
4. Generate an unguessable avatar object key.
5. Bind the upload intent to the authenticated GLITCH user.
6. Issue a short-lived presigned upload URL.
7. Return required HTTP method, headers, object reference and expiry.

Do not let clients choose arbitrary object paths.

If upload intents require durable ownership, expiration or replay protection, design the smallest appropriate storage model; do not overload user_profiles with unverified uploads.

### Complete upload

POST /v1/users/me/avatar/complete

The endpoint must:

1. Validate authenticated ownership of the upload intent.
2. Validate the object key and intended bucket.
3. Verify the S3 object exists.
4. Confirm expected content length and content type.
5. Validate actual image content as appropriate, not MIME alone.
6. Reject unsafe or unsupported files.
7. Mark the uploaded avatar as valid.
8. Update the user's avatar reference in PostgreSQL.
9. Return the updated persisted avatar state.

Presigned PUT does not by itself guarantee that an arbitrary uploaded image is safe. Design finalize-time verification and, where required, image re-encoding/sanitization before making an avatar available.

Do not expose unverified uploads to other users.

The S3 operation and PostgreSQL update are not one ACID transaction. Handle partial failures, retries and orphan cleanup explicitly.

Never store an expiring presigned URL as the permanent avatar reference.

### LocalStack networking

Inspect the actual Docker Compose topology.

The backend may use a Docker-internal LocalStack hostname while the browser uses a host-accessible endpoint.

Ensure URLs are signed for the host actually used by the browser.

Do not rewrite hostnames after signing.

Verify S3 path-style addressing and CORS.

Test that uploaded avatars remain accessible after refresh.

### Existing bucket safety

- No Terraform apply/destroy.
- No AWS S3 provisioning.
- No bucket deletion.
- No existing object deletion except safe cleanup of verified test objects.
- No AWS credentials in the browser.

## 5. DiceBear avatar selection

PUT /v1/users/me/avatar/dicebear

Persist an allowlisted DiceBear style and a safe deterministic seed or an equivalent approved avatar descriptor.

Do not store blob URLs or base64 image contents as the permanent representation.

Do not use user email as the seed.

Check the current schema first. If avatar_object_key cannot safely represent both S3 and DiceBear, propose the smallest compatible avatar descriptor extension.

Do not overwrite valid existing avatar values without explicit user action.

Validate style names, seed lengths and encoding.

Avoid uploading generated DiceBear SVGs to S3 unnecessarily.

## 6. Topic catalog

GET /v1/onboarding/topics

Return active, selectable topics in stable display order.

The frontend currently has an expanded proposed taxonomy.

Do not assume all frontend topic keys already exist in PostgreSQL.

Reconcile actual keys with the current catalog.

If seed data is missing, add an idempotent, versioned seed migration.

Do not modify keys already referenced by users.

Consider parent-child taxonomy relationships, but preserve independent selection of Technology and Artificial Intelligence.

Use GORM for simple catalog reads.

Only add catalog indexes justified by filters, ordering and actual access patterns.

Avoid a separate index that duplicates an existing primary-key or unique index.

## 7. Save and retrieve interests

PUT /v1/users/me/interests

This is a full replacement operation for the user's EXPLICIT topic selections.

Required behavior:

- Validate all keys against the authoritative active catalog.
- Reject unknown keys.
- Deduplicate input without silently losing meaningful selections.
- Enforce configured maximum selection count.
- Preserve imported or non-explicit interests.
- Serialize concurrent replacements for the same user.
- Update onboarding progress consistently.
- Return the persisted result.

Use one database transaction.

Choose either:
- GORM transaction with native SQL through tx.Exec/Raw.
- Or a complete pgx transaction.

Do not mix independent transaction connections.

Prefer an explicit serialization strategy such as locking the user's existing profile/progress row, because locking an initially empty interest set does not prevent competing first writes.

Do not implement unsafe delete-all-then-insert outside one transaction.

Do not automatically update user consent flags when interests are selected.

GET /v1/users/me/interests

Return the appropriate explicit interests and metadata without N+1 topic lookups.

Use one batch query or an efficient join when necessary.

Review the unique index and the `(user_id, weight DESC)` index against actual read patterns.

Avoid SELECT *.

## 8. Onboarding progress

GET /v1/users/me/onboarding

Return real persisted progress, not frontend-only assumptions.

POST /v1/users/me/onboarding/complete

Requirements:

- Authenticated user only.
- Verify required profile data.
- Verify username constraints.
- Verify the selected avatar is valid.
- Ensure pending invalid S3 objects cannot become active.
- Respect whether interests are optional.
- Prevent completion for suspended/deletion-pending accounts.
- Make completion idempotent.
- Use optimistic versioning or a transaction where appropriate.
- Do not make completing onboarding depend on unrelated services.

If onboarding_progress already exists, reuse its state machine.

If it does not exist, design the smallest coherent representation rather than inventing multiple conflicting status fields.

## 9. GORM versus native SQL

Preferred choices:

- GET topics: GORM.
- GET interests: GORM or a narrowly selected SQL projection.
- GET onboarding state: GORM.
- DiceBear update: GORM with optimistic locking where needed.
- Avatar completion: GORM transaction for profile state.
- Interest replacement: transaction + conditional SQL/batch operations.
- Onboarding completion: conditional state transition via SQL when concurrency requires it.

Use pgx native only when justified by batching, lock behavior, native PostgreSQL capability or measured performance.

No unnecessary extra connection pool.

## 10. Performance and database testing

Document each important query's:
- WHERE clauses.
- Expected indexes.
- Cardinality.
- ORDER BY.
- Number of round trips.
- Concurrency strategy.

Use EXPLAIN (ANALYZE, BUFFERS) against safe seeded test data where applicable.

Do not claim query optimization without execution evidence.

Test:

- Upload intent authorization.
- Wrong user finalizing an upload.
- Invalid file.
- Oversized image.
- Missing object.
- Presigned URL expiry behavior.
- Retry after upload completion.
- Concurrent avatar replacements.
- DiceBear selection.
- Unknown topic.
- Duplicate topics.
- Concurrent interest replacement.
- Skipped interests.
- Onboarding resumed after login.
- Repeated complete calls.
- Account suspended or pending deletion.

## 11. Scope and cloud safety

Do not modify:
- Community Service.
- Messaging Service.
- AWS Cognito Terraform.
- Real AWS resource settings.
- Root infrastructure orchestration.

S3 and SQS resources already exist.

SQS is NOT required merely to save an avatar.

Use events only if an existing consumer has a clear architectural need.

Do not run terraform apply/destroy.

## 12. Deliverables

Implement the real backend APIs.

Report in Vietnamese:

- Existing implementation reused.
- Endpoints added/modified.
- Entities and migrations changed.
- GORM vs pgx decisions for each endpoint.
- SQL/index decisions.
- S3 upload security design.
- Transaction and retry strategy.
- Tests run and results.
- Remaining frontend integration steps.

Do not redesign the approved onboarding UI.

Start with a repository/document audit, then implement and test each endpoint incrementally.