# GLITCH — Integrate REAL Authentication, Onboarding APIs & LocalStack S3 Avatar Upload

Act as a **Senior Go Backend Engineer, Next.js Engineer, AWS Cognito Integration Specialist, and Security-Focused Platform Engineer**.

Your task is to connect the COMPLETED GLITCH frontend registration, email verification, and three-step onboarding experience to REAL APIs and persistence.

**This is an API INTEGRATION task, NOT a UI redesign task.**

The existing Register, Verify Email and User Onboarding screens are already implemented and visually approved.

Preserve their design, layouts, animations, Aceternity effects, transitions, interactions and responsive behavior.

Your responsibility is to make the entire experience work end-to-end with the existing architecture.

---

## 1. Current GLITCH infrastructure

The architecture uses:

**REAL AWS**
- AWS Cognito User Pools for registration, email verification and authentication.

**LocalStack**
- Amazon S3 for avatar storage.
- Amazon SNS/SQS for asynchronous events when justified.
- S3 and SQS resources have ALREADY been created.
- Inspect and reuse existing resources.
- Do not create duplicate buckets, queues or topics.

**Local backend**
- Go Identity Service.
- Go Auth Gateway / Traefik ForwardAuth where implemented.
- PostgreSQL.
- GORM + pgx.
- Versioned SQL migrations.

**Frontend**
- Next.js.
- Existing Register page.
- Existing Verify Email page.
- Existing three-step User Onboarding.
- DiceBear avatar selection.
- Image upload.
- Draggable interest cards.
- Dynamic Comet Card profile summary.

Do not introduce Keycloak or an additional authentication provider.

Do not replace Cognito with mock authentication.

---

## 2. MANDATORY — Audit the repository before implementation

Inspect the current codebase carefully.

Read the existing GLITCH architecture, requirements and database documentation.

Determine:

1. Which registration APIs already exist.
2. Which email verification APIs already exist.
3. How Cognito login and authenticated sessions currently work.
4. How access tokens are validated.
5. Whether Traefik ForwardAuth protects the relevant routes.
6. Which Identity Service profile APIs already exist.
7. Whether onboarding and topic preference endpoints are implemented.
8. Which PostgreSQL migrations are already present.
9. How the existing onboarding wizard stores frontend state.
10. How uploaded images and DiceBear avatars are represented.
11. Which LocalStack S3 bucket already exists.
12. Which SNS/SQS resources already exist and whether they are relevant.
13. Which environment variables and Docker network endpoints are already configured.

Create a short integration matrix with:

- Frontend action.
- Existing backend API.
- Request/response contract.
- Authentication requirements.
- Persistence destination.
- Implementation status.
- Missing work.

Do not invent APIs that already exist under a different name.

Do not blindly implement new routes before inspecting the backend.

---

## 3. Preserve the existing frontend

This is a strict requirement.

DO NOT redesign:

- Register.
- Verify Email.
- Onboarding Step 1.
- Onboarding Step 2.
- Onboarding Step 3.
- Avatar Picker.
- Draggable Polaroid Topic Cards.
- Comet Card.
- Navigation and transitions.
- Branding and typography.

You may change internal data flow, hooks, API clients, form submission handlers, loading indicators, and necessary error messages.

Do not replace the existing interactive UI with simpler forms or ordinary cards.

Do not remove animations or change layouts merely to simplify API integration.

The existing wizard should remain visually identical unless a change is strictly necessary for correct validation or error handling.

---

# 4. Register — REAL AWS Cognito

Connect the existing registration form to the approved Cognito authentication flow.

Requirements:

- Use the existing real Cognito User Pool and App Client.
- Follow the authentication mechanism already selected for GLITCH.
- Do not introduce a second competing authentication system.
- Validate email and password fields.
- Handle Cognito registration errors safely.
- Handle duplicate accounts and unconfirmed users.
- Preserve entered email across Register → Verify Email.
- Do not expose sensitive Cognito errors unnecessarily.
- Do not store or log plaintext passwords.
- Do not place AWS administrative credentials in the frontend.

Upon successful registration:

- Recognize the account as pending verification.
- Navigate to the Verify Email screen.
- Do not falsely mark the user as authenticated.

If registration fails, preserve user-entered form state and show an appropriate error.

---

# 5. Verify Email — REAL Cognito Confirmation

Connect the existing verification screen to Cognito confirmation.

Requirements:

- Submit the entered verification code using the existing authentication integration.
- Handle incorrect codes.
- Handle expired codes.
- Handle already-confirmed accounts.
- Support resend verification code through a real API.
- Prevent duplicate submissions.
- Display genuine loading and error states.
- Never accept a hardcoded verification code.
- Never simulate a successful verification.

IMPORTANT:

Successful `ConfirmSignUp` does not automatically imply a usable authenticated session.

After successful confirmation, follow the existing Cognito authentication flow to obtain valid tokens.

If the current integration cannot establish a session automatically, redirect the user to Sign In and resume onboarding after authentication.

Do not invent an authenticated session.

---

# 6. Authenticated Session and User Provisioning

Before entering protected onboarding APIs:

1. Ensure the user has a valid authenticated session.
2. Validate the Cognito access token.
3. Verify issuer, signature/JWKS, expiration, token_use and App Client identity.
4. Resolve the user from Cognito issuer + subject.
5. Find or idempotently create the GLITCH internal user profile.

Use the existing Identity Service contract.

The stable identity mapping must be based on:

- `oidc_issuer`
- `oidc_subject`

Do not use email as the immutable primary user identity.

Do not trust a user ID supplied by the browser.

Use the internal GLITCH user ID for application resources.

Respect the existing Traefik ForwardAuth trust boundary.

Public registration and verification endpoints must remain accessible without an authenticated session.

Protected onboarding endpoints must require proper authorization.

Do not trust client-supplied identity headers.

Preserve the application's existing secure token/session strategy. Do not introduce localStorage token persistence merely for convenience.

---

# 7. Onboarding Step 1 — Profile and Avatar

Connect the existing Step 1 profile form to the Identity Service.

Fields:

- Display Name.
- Username/handle.
- Avatar selection.

Use existing validation conventions.

Server-side validation must enforce username normalization and uniqueness.

Handle username conflicts gracefully.

Do not claim a username is available based only on frontend validation.

## 7.1 Avatar Selection — DiceBear

The user can select a generated DiceBear avatar.

Requirements:

- Preserve the current DiceBear picker and preview behavior.
- Store a deterministic avatar reference such as approved style and seed, or an equivalent existing backend representation.
- Do not store temporary browser object URLs in PostgreSQL.
- Do not upload every DiceBear avatar to S3 unnecessarily.
- Do not use sensitive email addresses as avatar seeds.
- Ensure the selected avatar renders consistently after refresh and re-login.

If the existing data model cannot represent DiceBear avatars, propose the smallest compatible schema/API extension.

Keep the solution consistent with the existing `avatar_object_key` design for uploaded avatars.

## 7.2 Avatar Upload — LocalStack S3

This is a CRITICAL requirement.

The user can upload a custom avatar using the existing file-upload interface.

**The uploaded image must be stored in the EXISTING LocalStack S3 bucket.**

Do not upload to real AWS S3.

Do not create a new bucket automatically.

Do not put S3 credentials into the Next.js browser bundle.

### Required upload architecture

Use an authenticated backend-authorized upload flow.

Preferred approach:

1. The user selects an image.
2. The frontend validates file type and size.
3. The existing local preview updates immediately.
4. The frontend requests upload authorization from the backend.
5. The backend verifies the authenticated GLITCH user.
6. The backend generates a safe, unique S3 object key.
7. The backend generates a short-lived presigned upload URL for the existing LocalStack bucket.
8. The browser uploads the file directly to LocalStack S3 using the signed URL.
9. The frontend calls a finalize/confirm endpoint.
10. The backend verifies the uploaded object exists and satisfies the expected constraints.
11. The backend stores the final avatar object key in the Identity-owned PostgreSQL profile.
12. The frontend refreshes the profile using the actual persisted avatar reference.

Use the existing upload service if one is already implemented and correctly owned.

Do not create a second upload system unnecessarily.

### Suggested API contracts

Use existing routes if present.

If missing, design the smallest suitable equivalent of:

- `POST /v1/users/me/avatar/upload-intent`
- `POST /v1/users/me/avatar/complete`
- `GET /v1/users/me/avatar/access` when private avatar access requires a signed read URL.

Do not hardcode these endpoint names without checking existing API conventions.

### Upload security

- Authenticated users only.
- Restrict allowed image types, for example JPEG, PNG and WebP.
- Use a configurable maximum avatar file size; 5 MB is a reasonable initial limit.
- Validate input on the frontend and backend.
- Do not trust MIME type or extension alone.
- Validate object metadata and actual file content as appropriate before finalizing.
- Reject invalid, oversized or unsupported images.
- Do not accept arbitrary client-provided S3 object keys.
- Namespace objects by an internal user identifier.
- Use unique object keys to avoid overwriting unrelated objects.
- Keep the bucket private.
- Use short-lived presigned URLs.
- Do not expose arbitrary object deletion APIs.
- Do not persist incomplete uploads as valid profile avatars.
- Handle expired URLs and upload retries.
- Avoid leaving unnecessary orphaned objects.
- Use consistent avatar replacement behavior.

If presigned PUT cannot enforce the required upload constraints in the current setup, implement additional server-side checks or select a safer supported upload mechanism. Do not assume browser validation alone is sufficient.

### Critical LocalStack networking

The Go backend may run inside Docker while the browser runs on Windows.

Distinguish:

- Internal LocalStack endpoint, for example `http://localstack:4566`.
- Host/browser-accessible LocalStack endpoint, for example `http://localhost:4566`.

Verify the actual Compose networking.

Presigned URLs must be generated using a hostname accessible to the browser AND compatible with signature validation.

Never rewrite the hostname of an already-signed URL.

Use path-style S3 addressing where appropriate.

Verify CORS configuration for the actual frontend origin.

The URL returned to the browser must work without requiring the user to manually edit it.

Do not silently fall back to real AWS S3 if LocalStack is unavailable.

### Read-back and persistence

After upload, verify that:

- The object exists in LocalStack.
- It belongs to the authenticated user.
- It is stored in the correct bucket/prefix.
- The profile has the correct object key.
- The avatar remains visible after page refresh and a new login.

Do not store an expiring presigned URL as the permanent avatar reference.

Store a stable object key or an approved persistent avatar descriptor.

Resolve a fresh read URL when needed.

### Timing

Do not upload a new object every time the user changes an avatar preview.

Upload only when the user confirms the chosen image as part of the real profile-save or onboarding-completion flow.

Keep the existing preview fast and local.

---

# 8. Onboarding Step 2 — Save Real Interest Preferences

The existing UI contains interactive draggable Polaroid topic cards.

Do not change the visual design.

Connect selected topics to the Identity Service.

Requirements:

- Load available topics from the authoritative backend catalog if such an API exists.
- Preserve the existing frontend topic presentation and image mappings.
- Persist selected topic keys.
- Support selecting and deselecting topics.
- Prevent duplicate selections.
- Reject unknown or inactive topics server-side.
- Preserve selected topics across refresh and re-login.
- Use idempotent updates.
- Do not treat dragging a card as selecting it.

Respect the existing database blueprint:

- `identity.user_topic_interests`
- `topic_key`
- `source`
- `weight`
- `captured_at`
- `version`

Explicit onboarding selections must use the appropriate explicit-source value.

Do not create duplicate interest tables.

### Critical catalog compatibility

The frontend may contain an expanded proposed catalog of approximately 49 topics.

The backend may currently support fewer topics.

Audit and reconcile the exact keys.

Do not silently send unsupported topic keys.

Do not silently drop user selections.

If backend catalog entries are missing, implement or propose an idempotent, versioned seed migration in the Identity-owned schema, subject to the project's established data ownership and migration workflow.

Do not modify Terraform or provision cloud infrastructure to populate a topic catalog.

### Suggested APIs

Reuse existing routes where available.

Otherwise implement the appropriate equivalents of:

- `GET /v1/onboarding/topics`
- `GET /v1/users/me/interests`
- `PUT /v1/users/me/interests`

The PUT operation must replace the user's EXPLICIT interest set atomically, without deleting interests belonging to other sources.

---

# 9. Onboarding Step 3 — Real Review and Completion

The existing summary screen uses Aceternity Comet Card.

Preserve its visual composition and 3D interaction.

The card must display:

- Selected avatar.
- Display Name.
- Username.
- Selected interests.
- Other existing approved profile information.

Make the summary reflect the actual onboarding state.

On the final **Go →** action:

1. Validate required profile information.
2. Complete any pending custom-avatar upload and verification.
3. Persist the profile through the real Identity API.
4. Persist selected interests through the real API.
5. Mark onboarding completed through the backend.
6. Retrieve the updated persisted user state.
7. Navigate to the real GLITCH application only after success.

Use the current backend contracts and avoid duplicate writes.

### Important consistency rules

Do not assume that profile persistence, S3 upload and interests updates form a single distributed ACID transaction.

Design safe retries and explicit handling of partial success.

Make onboarding completion idempotent.

If avatar upload succeeds but profile save fails, display a recoverable error without falsely marking onboarding complete.

If interests saving fails, preserve the selections and allow retry.

Do not redirect to the application when backend completion has failed.

Do not create a fake success response.

If the GLITCH app dashboard route is not implemented, report the missing destination rather than inventing a protected route.

---

# 10. Loading, Error and Recovery UX

Preserve the existing visual layout while adding reliable states.

Support:

- Register submitting.
- Register failed.
- Verification submitting.
- Invalid or expired verification code.
- Resend code failed.
- Session expired.
- Username conflict.
- Avatar upload progress.
- Avatar upload failed.
- Network disconnected.
- Topic save failed.
- Onboarding completion failed.
- Retry of an idempotent operation.
- Successful backend-persisted completion.

Avoid blocking unrelated form interactions unnecessarily.

Never clear an image selection or topic selection merely because an API request fails.

Display understandable errors without exposing raw stack traces or internal AWS details.

Prevent duplicate submissions where appropriate.

Do not use arbitrary artificial delays.

---

# 11. API Client Architecture

Follow existing project conventions.

Create or reuse an API integration layer with:

- Typed request/response DTOs.
- Centralized error normalization.
- Configurable API base URL.
- Proper authentication handling.
- Request cancellation.
- Bounded timeouts.
- Appropriate retry policy for safe/idempotent operations.
- Consistent loading states.

Avoid directly placing complex fetch logic inside large UI components.

Use a small number of focused hooks/services.

Do not add another state-management library without a clear need.

Do not bypass Traefik or expose private service endpoints unnecessarily.

Use the existing authentication/session mechanism.

No runtime mock APIs.

Unit-test doubles are allowed for isolated tests, but production and development application paths must call real configured APIs.

---

# 12. Database and Domain Requirements

Follow the existing GLITCH database blueprint.

Identity Service owns:

- User profiles.
- User preferences.
- Explicit user topic interests.
- Onboarding progress if implemented in the Identity domain.

Use the real Cognito issuer and subject as external identity references.

Maintain internal UUIDs for GLITCH users.

Preserve GORM + pgx architecture.

Use:

- GORM for ordinary persistence operations.
- Native SQL/pgx when concurrency, atomic updates, or complex queries justify it.
- Versioned SQL migrations for schema changes.

Do not use GORM AutoMigrate in production.

Do not introduce cross-service database foreign keys.

Do not store passwords, verification codes, raw tokens, or temporary browser avatar URLs in PostgreSQL.

---

# 13. Existing LocalStack S3 and SQS Resources

IMPORTANT:

LocalStack S3 and SQS resources ALREADY EXIST.

Inspect the existing Terraform state, configuration outputs, environment variables and local resources before making assumptions.

For S3:

- Identify the existing bucket.
- Verify endpoint.
- Verify permissions and CORS.
- Reuse the existing bucket.
- Validate actual upload/download behavior.

For SQS:

- Identify the existing queues.
- Do not create duplicates.
- Do not publish messages merely because queues exist.
- Only integrate asynchronous events where an existing architectural requirement justifies them.

A basic avatar upload does not require SQS.

If an existing asynchronous avatar-processing pipeline is already implemented, evaluate it. Otherwise keep the first avatar-upload integration simple.

Do not introduce an unnecessary event-processing architecture into this task.

---

# 14. Strict Cloud Safety Rules

Real AWS Cognito exists and must be preserved.

LocalStack S3/SQS must remain local.

NEVER:

- Run Terraform apply/destroy.
- Replace Cognito User Pools.
- Change Cognito App Clients.
- Provision new real AWS infrastructure.
- Create real AWS S3 buckets.
- Create real AWS SQS queues.
- Use real AWS credentials for LocalStack operations.
- Modify existing Terraform state.
- Delete existing LocalStack buckets or queues.
- Delete persistent Docker volumes.

Use explicit endpoint configuration and fail closed if LocalStack is unavailable.

Do not silently switch LocalStack S3 requests to AWS public endpoints.

You may implement and execute approved local-only application/integration tests against existing LocalStack resources.

Any operation involving real AWS infrastructure changes, paid services, or destructive data changes requires separate explicit approval.

Do not create real Cognito test accounts or trigger authentication emails as part of automated tests without separate approval.

---

# 15. Testing Requirements

Implement meaningful tests for the actual integration.

### Authentication

- Registration validation.
- Registration API success/failure handling.
- Verification errors.
- Resend handling.
- Authentication/session required before onboarding.
- Protected endpoints reject unauthenticated requests.

### Identity

- Idempotent profile provisioning.
- Username uniqueness.
- Profile update and read-back.
- Unauthorized profile modification rejected.

### S3 / LocalStack

- Existing bucket reused.
- Correct local-only endpoint.
- Successful image upload.
- Invalid file rejected.
- Oversized image rejected.
- Expired presigned URL handling.
- Upload finalization.
- Incorrect object key rejected.
- Avatar persisted correctly.
- Avatar available after profile reload.
- Failed upload recoverable.

### Interests

- Valid topic selection.
- Multiple topics.
- Duplicate topics.
- Invalid topic.
- Replacing previous selections.
- Backend/frontend taxonomy consistency.
- Persistence across new sessions.

### Completion

- Profile and interests saved.
- Completion state persisted.
- Repeated submission is safe.
- Partial failure handled.
- No redirect after failed completion.
- Successful user returns to GLITCH with the correct persisted profile.

### Visual regression

Confirm all approved UI remains intact:

- Register.
- Verify Email.
- Onboarding Identity step.
- Draggable topic collection.
- Comet Card summary.

Run the project's existing lint, typecheck, unit tests, backend tests, and build.

Run only local integration tests that are safe and explicitly configured for LocalStack.

Report which tests were executed and which could not run.

---

# 16. Execution Plan

## Phase A — Audit and Contract Mapping

Inspect the repository and existing services.

Report:

- Existing APIs.
- Missing APIs.
- Actual current auth flow.
- Current persistence.
- Existing S3 bucket and endpoint.
- Existing queues.
- Frontend data requirements.
- Required environment variables.
- Any unresolved contract differences.

## Phase B — Authentication Integration

Wire Register, Verify Email and authenticated session transitions to the real Cognito-backed authentication flow.

## Phase C — Profile and S3 Integration

Wire Display Name, Username, DiceBear and avatar upload.

Use existing LocalStack S3 resources.

## Phase D — Interests Integration

Load the supported topic catalog and persist selected interests.

## Phase E — Complete Onboarding

Wire the Comet Card's Go action to real persistence, completion and navigation.

## Phase F — Verification

Run safe tests.

Visually verify the existing frontend.

Check data persistence and actual S3 objects.

---

# 17. Final Deliverables

Respond in Vietnamese with:

1. Existing APIs reused.
2. New APIs implemented, if any.
3. Exact frontend files modified.
4. Exact backend files modified.
5. Updated or added SQL migrations.
6. Actual S3 bucket and endpoint used.
7. S3 upload architecture.
8. Cognito authentication flow.
9. Onboarding persistence flow.
10. How DiceBear avatars are persisted.
11. How selected topics are persisted.
12. Tests passed/failed.
13. Known integration limitations.
14. Remaining work, if any.

**Success means that a real authenticated user can register, verify email, complete their profile, upload a custom avatar to the existing LocalStack S3 bucket, select interests, confirm their onboarding, refresh the page, and still see their saved profile and selected topics.**

Do not declare completion based only on frontend success animations.

Start by auditing the actual repository. Then implement the integration incrementally without redesigning the approved UI or modifying cloud infrastructure.