# GLITCH — Design & Implement a Premium User Profile and Identity Settings Experience

You are acting as a Principal Product Designer, Creative Director, Senior Interaction Designer, Senior Next.js Engineer, and Accessibility Specialist.

Your mission is to design and build a complete **User Profile & Identity Settings experience** for GLITCH.

This experience must be beautiful, polished, distinctive, human-centered, and visually consistent with the existing GLITCH application.

The design must feel like a real community platform with a strong personal identity system — not a generic administrative settings dashboard.

## CRITICAL SCOPE — UI WITH SAMPLE DATA ONLY

This iteration is strictly FRONTEND-ONLY.

- Use typed, deterministic local sample data.
- Use local React state for all editing and interactive demonstrations.
- Do NOT fetch any real APIs.
- Do NOT create mock HTTP endpoints.
- Do NOT use MSW.
- Do NOT connect to AWS Cognito.
- Do NOT connect to LocalStack S3.
- Do NOT connect to PostgreSQL.
- Do NOT implement or change Identity Service APIs.
- Do NOT create WebSocket connections.
- Do NOT generate fake authentication tokens.
- Do NOT bypass authentication or protected routes.
- Do NOT implement permanent browser storage as a fake backend.
- Do NOT modify Terraform, Docker Compose, Traefik, or backend services.

The objective is a production-quality visual and interactive experience that can later be connected to the real Identity APIs without a major redesign.

---

# 1. Mandatory — Study the GLITCH Project and Design Skill

Before implementation:

1. Read the existing project architecture and UI conventions.
2. Inspect the Next.js application and its authenticated App Shell.
3. Inspect the GLITCH landing page, Register, Login, Onboarding, and Home UI.
4. Inspect installed design skills.
5. Load `make-ui-not-ai` if available, otherwise the best available frontend-design skill.
6. Read the GLITCH architecture, FR/NFR, and Entity/Database Blueprint documents.
7. Inspect the current Identity Service API contracts for future compatibility, but DO NOT call those APIs.
8. Audit existing UI components and avoid unnecessary duplication.

The three major GLITCH documents are:

- GLITCH System Design & Architecture Blueprint.
- GLITCH Features / FR / NFR Specification.
- GLITCH Entities / Enums / Relationships & Indexing Master.

Use the documented Identity model to inform the frontend information architecture.

Do not invent a different identity schema.

Do not claim a design skill was applied if it is not installed.

---

# 2. Product Concept — GLITCH / Your Digital Identity

The Profile experience is more than a page containing account settings.

It should answer:

- Who am I on GLITCH?
- How do others see me?
- What am I interested in?
- How do I personalize my experience?
- Who can interact with me?
- How do I control my privacy?
- How can I review account security?
- How can I manage my account lifecycle?

The Profile Overview must feel expressive and personal.

Settings should remain organized, practical, trustworthy, and easy to navigate.

Do not combine every feature into one extremely long form.

## Product direction

**Your identity. Your interests. Your space.**

Design a profile experience that combines:

- A visually rich personal profile.
- Elegant information architecture.
- Beautiful interest presentation.
- Refined profile editing.
- Thoughtful privacy controls.
- Clear notification preferences.
- Accessible block management.
- Trustworthy security and account controls.

The user should enjoy visiting their profile even when they have no settings to change.

---

# 3. Visual Art Direction

## Aesthetic

Create a premium dark-first social product interface.

Use the existing GLITCH brand colors and typography.

The atmosphere should feel:

- Expressive.
- Confident.
- Sophisticated.
- Personal.
- Modern.
- Slightly unconventional.
- Warm enough to feel human.
- Restrained enough for daily use.

Avoid:

- Generic AI SaaS dashboards.
- Dozens of identical rounded cards.
- Excessive glassmorphism.
- Purple blobs everywhere.
- Giant meaningless icons.
- Arbitrary glowing borders.
- Empty black sections.
- Tiny unreadable text.
- Decorative animations that compete with controls.

## Profile-specific identity

The Profile page can be more expressive than Home.

Introduce a recognizable personal visual composition:

- Cinematic but restrained cover/header artwork.
- Strong profile avatar.
- Beautiful typographic hierarchy.
- Elegant username treatment.
- Meaningful personal metadata.
- Interest-based color and imagery.

However, the documented Identity database has `avatar_object_key`, not a user-owned profile banner field.

Therefore:

- Use a local illustrative profile cover or generated decorative composition.
- Do not imply that changing and saving a cover image is already a supported backend feature.
- If a cover editor is introduced as an optional frontend experiment, clearly identify it as future functionality.
- Do not extend the backend schema in this task.

---

# 4. Main Information Architecture

The Profile experience must support two major modes:

## A. My Profile

The user's own profile, optimized for viewing, presenting and editing personal identity.

## B. Account Settings

Detailed management of privacy, preferences, blocking, sessions and account lifecycle.

A recommended navigation structure:

```text
GLITCH
  |
  └── My Profile
       |
       ├── Overview
       ├── Edit Profile
       ├── My Interests
       |
       └── Account Settings
            ├── Privacy & Preferences
            ├── Notifications
            ├── Blocked Users
            ├── Sessions & Security
            └── Account Management
```

Use this as a conceptual structure, not necessarily a literal nested route tree.

Prefer a cohesive navigation design:

- Overview and identity-focused sections can use tabs.
- Detailed settings can use a compact settings navigation.
- The existing global App Shell must remain intact.

Avoid a page with ten horizontal tabs crammed together.

Use proper route conventions if implementing nested frontend routes.

Keep the implementation easy to integrate with real API-backed data later.

---

# 5. PROFILE OVERVIEW — The Signature Experience

This is the most visually important part.

Build a user profile with the polish of a mature social/community platform.

## A. Hero / Profile Header

Design a beautiful profile cover occupying a meaningful but controlled vertical area.

The visual should be:

- Rich in atmosphere.
- Consistent with GLITCH.
- Slightly personalized.
- Distinct from ordinary dashboard cards.

Possible art direction:

Deep graphite backdrop with elegant geometric layers, faint luminous line work, and a restrained accent derived from the user's selected interests.

Do not create a giant random gradient banner.

The cover should feel designed, not generated by a default CSS gradient.

### Avatar

A large, prominent avatar overlapping the profile cover boundary.

Use an existing DiceBear sample avatar or an approved local image asset.

Add:
- Subtle border/ring.
- Soft depth/shadow.
- Refined hover interaction.
- Accessible avatar preview.

Do not show fabricated online presence if there is no realtime source.

### Identity

Display:

**Alex Morgan**

`@alexmorgan`

A meaningful sample bio:

**Building things, exploring ideas, and finding good people to create with.**

Support natural multiline bios.

### Metadata

Display only useful supported details:

- Language.
- Timezone when appropriate.
- Member since, derived from sample created_at.
- Public/private profile visibility state where appropriate.

Avoid exposing:
- OIDC subject.
- Internal Cognito identifiers.
- Status reason.
- Database version.
- Session hashes.
- Private email in public preview.

Do not invent:
- Reputation points.
- Followers count.
- Achievement levels.
- Verification badges.
- Social ranking.
- Community contribution score.

These are not part of the current Identity scope.

### Primary actions

**Edit profile**

**View public profile**

The actions must work locally.

The public profile preview must hide private fields.

Do not navigate to an unimplemented real backend route.

## B. About Me

Create an elegant profile description area.

Show:

- Bio.
- Interests summary.
- Preferred language.
- Useful identity metadata.

Do not fill it with technical account fields.

## C. My Interests — Visual Highlight

This is an important GLITCH-specific feature.

The user previously selected topics during onboarding using beautiful draggable Polaroid cards.

Reuse that visual identity in the profile.

Create an editorial-style mini collection of interest cards.

Example:

- Technology.
- Gaming.
- Artificial Intelligence.
- Photography.
- UI/UX Design.

Use the existing topic image assets if available.

Preferred visual treatment:

- Small layered photographic cards.
- Interesting compositions.
- Distinctive topic imagery.
- Subtle overlap or tilt.
- Elegant hover feedback.
- Clear topic captions.

Do not rebuild the full draggable onboarding experience here.

The profile version should be lighter and more compact.

Include:

**Edit interests →**

This opens the dedicated My Interests editor.

If an image asset is missing, use a deliberate local fallback.

Do not hotlink unstable remote image URLs.

## D. Personal Activity — Scope Restriction

Do NOT introduce a fake social profile feed containing independent posts, followers, or invented user content.

GLITCH's current scope is community-first.

A lightweight future-facing section may show community participation placeholders, but only if the frontend already has appropriate concepts.

Identity does not own Community membership or Messaging activity.

Do not invent an Identity API that returns other services' content.

If activity data is not available in the current sample design, prefer a useful interests/about composition instead.

---

# 6. EDIT PROFILE — Full Identity Editing

Create a polished profile editor.

The form should feel integrated into the GLITCH design system, not like an enterprise admin form.

## Editable fields

### Display Name

- Current sample value.
- Editable Unicode text.
- Reasonable length validation.
- Live preview.

### Username / Handle

- Display and edit `@username`.
- Normalize according to documented conventions.
- Local format validation.
- Explain that unique availability is confirmed by the backend only.

Do NOT display a fake "Username available" response.

### Bio

- Multiline textarea.
- Character counter.
- Live preview.
- Good line-height.
- Validation.
- Render as plain text safely.

Do not inject HTML from the bio.

### Language / Locale

Offer a curated set of sample locales appropriate for GLITCH.

For example:
- English.
- Vietnamese.

Use stable BCP47 values.

### Timezone

Offer searchable/selectable IANA timezone identifiers from a sensible local list.

Use actual timezone identifiers rather than arbitrary country labels.

### Profile Visibility

Use the existing documented visibility model.

Do not invent enum values that contradict the current Identity API.

Show the effect of visibility settings in the public preview.

## Form UX

- Edit mode.
- Save Changes.
- Cancel.
- Unsaved changes detection.
- Discard confirmation.
- Inline validation.
- Accessible error messages.
- Live profile preview.
- Stable state when switching panels.

IMPORTANT:

Saving modifies LOCAL DEMO STATE ONLY.

Do not display "Saved to GLITCH" or imply server persistence.

Use a subtle local-preview message such as:

**Preview updated — changes are not saved to your account.**

No network requests.

No mock API calls.

---

# 7. AVATAR MANAGEMENT — Uploaded Avatar and DiceBear

Reuse the design language already established in GLITCH onboarding.

Support two avatar sources.

## A. Upload an image

Allow:

- File selection.
- Drag and drop where appropriate.
- Immediate local preview.
- Type validation.
- Size validation.
- Replace and remove.
- Preview crop.

Use a configurable frontend limit, for example 5 MB if consistent with the existing project.

Use local browser capabilities such as object URLs.

Revoke unused object URLs properly.

Do NOT upload to LocalStack S3.

Do NOT request a presigned URL.

Do NOT call upload-intent or complete APIs.

## B. DiceBear Avatar Gallery

Show a curated collection of deterministic local DiceBear avatars.

Support:

- Selecting a style/seed.
- Clear selected state.
- Keyboard navigation.
- Immediate preview.
- Easy switching between DiceBear and uploaded avatar.

Do not use email addresses as avatar seeds.

Do not persist temporary preview URLs as permanent avatar references.

## Avatar UI behavior

Avatar selection updates the LOCAL profile preview.

The selected avatar must also appear consistently in:

- Profile Overview.
- Edit Profile preview.
- Public Profile preview.
- Any Profile-related local UI state.

If using an unsaved draft, ensure Save/Cancel behavior is consistent.

---

# 8. MY INTERESTS — Edit Topic Preferences

Create a visually delightful dedicated Interests section.

This should be one of the most distinctive features of the Profile experience.

## Heading

**The things that make you, you.**

Supporting text:

**Shape your GLITCH experience around what you love.**

## Data

Use the existing frontend topic catalog and stable keys.

Preserve:

- `tech` — Technology.
- `gaming` — Gaming.
- `tech.ai` — Artificial Intelligence.

Reuse all additional approved topic keys already present in the repository.

Do not create another conflicting taxonomy.

## UI

Show:
- Currently selected topics.
- Browse additional topics.
- Search topics.
- Category filtering.
- Add/remove topic interactions.
- Selected count.
- Save/Cancel.
- A tasteful interest preview.

Use relevant topic image assets.

You may incorporate a compact photographic selection interaction inspired by onboarding.

Do not rebuild a heavy, full-screen drag playground unless it clearly improves this daily-use editor.

## State behavior

- Click to select.
- Click again to deselect.
- Stable topic IDs.
- No duplicates.
- Preserve ordering where meaningful.
- Update sample profile summary after local save.

Support an empty-interest state.

Don't force topics if the product does not require them.

## Privacy distinction

Selected interests must not automatically opt the user into:

- Behavioral tracking.
- AI processing.
- Model training.

These consents are managed separately.

Do not expose inferred/private behavioral signals as though they were explicit user interests.

---

# 9. PRIVACY & PREFERENCES

Use the documented `user_preferences` fields.

Build a professional Privacy & Preferences panel with grouped controls.

The experience should communicate what each choice actually means.

## Communication

### Allow Direct Messages

Field:
`allow_dm`

Description:
**Control whether other people can contact you directly.**

### Allow Mentions

Field:
`allow_mentions`

Description:
**Choose whether others can mention you in conversations.**

## Discovery

### Appear in Discovery

Field:
`allow_discovery`

Description:
**Allow your profile and interests to help you appear in relevant discovery experiences.**

Do not conflate this with making all private account data public.

## Data & AI

### Activity Tracking Consent

Field:
`allow_behavior_tracking`

Explain that this is a separate decision from explicitly selecting interests.

Default demo value should be false unless intentionally testing an opt-in scenario.

### AI Features

Field:
`allow_ai_features`

Keep separate from training consent.

### Model Training Consent

Field:
`allow_model_training`

This must be an independent, explicit opt-in.

Do not enable it automatically when AI features are enabled.

Default false.

## Safety

### Content Safety Level

Field:
`safety_filter_level`

Use the documented 0–3 range.

Show meaningful labels with explanations, while preserving the actual numeric values.

Do not imply this completely blocks harmful content.

## UI Requirements

- Beautiful, readable settings rows.
- Clear groups.
- Excellent toggle interactions.
- Independent boolean state.
- Good helper text.
- Unsaved changes treatment.
- Local-only save.
- Accessible keyboard controls.
- Mobile-friendly spacing.

Avoid huge repeated cards around every toggle.

Use grouped rows and subtle section dividers.

Never pretend a local toggle has modified server-side privacy enforcement.

---

# 10. NOTIFICATION SETTINGS

Use documented preference fields.

Include:

### Push Notifications

`notify_push`

### Email Notifications

`notify_email`

### Digest Frequency

`digest_frequency`

Use exact enum values from the actual project model.

Do not invent incompatible values.

Design:

- Compact notification preference groups.
- Clear descriptions.
- Independent controls.
- Digest frequency selector.
- Local-only save.
- Easy reset of unsaved changes.

Do not add notification rules not supported by Identity unless presented as optional design-only concepts.

Do not fake push permission requests or email delivery.

Do not create a fake notification service.

---

# 11. BLOCKED USERS MANAGEMENT

Implement a complete local UI for the user-blocking experience.

Use sample data shaped like the documented `user_blocks` entity.

## Screen

Heading:

**Blocked people**

Supporting text:

**Manage who can interact with you on GLITCH.**

## List items

Each blocked user row may display:

- Safe sample avatar.
- Display name.
- Username.
- Blocked since.
- Optional expiration if supported.
- Unblock action.

Do not show sensitive internal reason codes by default.

Do not invent private user information.

## Interactions

Support:

- Search within sample blocked users.
- Open user preview.
- Add a sample user to the local blocked list.
- Unblock a sample user.
- Unblock confirmation where appropriate.
- Empty state.
- Local-only state updates.

The user cannot block themselves.

Prevent duplicate blocks.

Do not imply that a local block stops real messages or notifications.

If implementing a mock block-search interaction, use only preloaded fixture data, not HTTP requests.

No API fetch.

## Design quality

Do not turn this into a large management table.

Use compact, elegant user rows with clear actions.

---

# 12. SESSIONS & SECURITY

Identity's `user_sessions_audit` represents application session audit and revocation hints.

It is NOT a Cognito token storage table.

Build a calm, trustworthy Sessions screen.

## Heading

**Where you're signed in.**

Supporting text:

**Review the devices and sessions associated with your GLITCH account.**

## Sample session list

Use deterministic sample sessions such as:

- Chrome on Windows — Current session.
- Safari on iPhone — Previous session.
- Chrome on Mac — Revoked session.

These are illustrative records only.

Do not imply these are real Cognito device records.

Show supported fields:

- Device label.
- Started at.
- Last activity.
- Status based on sample state.
- Current-session indicator.

Do not expose:

- Session hashes.
- Bearer tokens.
- Refresh tokens.
- Raw IP addresses.
- Raw user agents.

## Local interaction

Allow selecting a session to see its sample details.

Do not implement fake real-session revocation.

If a Revoke Session button is shown, make it an explicit design preview rather than silently changing authentication state.

Do not clear cookies.

Do not log out the real user.

Do not modify existing Auth Gateway or Cognito session behavior.

## Account security

You may provide entry points for:

- Change password.
- Password recovery.
- Sign out.

These operations belong to the established Cognito/Auth Gateway integration.

Do not pretend Identity itself stores passwords.

If real routes already exist, respect them.

If not, display a clear unavailable/future-integration state.

Do not build fake password-change success functionality.

---

# 13. ACCOUNT MANAGEMENT & DELETION REQUEST

Create a careful Account Management panel.

This section must feel serious and trustworthy.

## Account overview

Display:

- Sample account status.
- Member since.
- Visibility state.
- General account information.

Do not show internal suspension reasons or OIDC identifiers.

## Delete account section

Include a visually clear but non-alarmist danger area.

Title:

**Delete your GLITCH account**

Description:

**Request the removal of your account and associated data, subject to applicable retention requirements.**

Primary destructive action:

**Request account deletion**

## Interaction

Clicking opens a confirmation dialog explaining:

- This is an account deletion request.
- Processing may take time.
- Certain content may be anonymized instead of immediately removed.
- Retention exceptions may apply.
- Associated community content may have separate ownership and retention rules.

For this frontend-only prototype:

- Do NOT submit a real deletion request.
- Do NOT mark the account as deleted.
- Do NOT clear the user's profile.
- Do NOT change Cognito authentication.
- Do NOT navigate away as if the account was deleted.

You may demonstrate a local confirmation preview, but do not label it as a real submitted request.

Consider a clearly labeled design-preview state:

**Demo only — no deletion request was submitted.**

If sample deletion-request history exists, show the data read-only with illustrative status labels.

Use the actual deletion_state enum when available.

Do not invent undocumented irreversible operations.

---

# 14. PUBLIC PROFILE PREVIEW

This is an important quality feature.

Allow the user to click:

**View public profile**

Display a realistic preview of how their profile could appear to another user.

Include:

- Avatar.
- Display name.
- Username.
- Bio if visible.
- Appropriate interests if visibility policies allow them.
- Public member-since date when appropriate.

Hide:

- Email.
- Privacy consents.
- Blocked users.
- Sessions.
- OIDC identifiers.
- Internal account flags.
- Account deletion requests.

Apply the local sample visibility policy consistently.

Do not invent backend permission guarantees.

This is only a visual preview.

Make the public profile composition attractive enough to become the foundation of a future public-profile page.

---

# 15. Example Sample Data

Create a single typed fixture module.

Use a consistent fictional GLITCH user.

Suggested fixture:

```ts
const sampleUser = {
  id: "00000000-0000-4000-8000-000000000001",
  displayName: "Alex Morgan",
  handle: "alexmorgan",
  bio: "Building things, exploring ideas, and finding good people to create with.",
  locale: "en",
  timezone: "Asia/Ho_Chi_Minh",
  status: "ACTIVE",
  visibility: "PUBLIC",
  createdAt: "2026-06-14T08:00:00Z",
  interests: [
    "tech",
    "gaming",
    "tech.ai",
    "design.photography"
  ]
};
```

This is illustrative, not a required exact backend DTO.

Adapt naming to the actual API conventions.

Create separate fixture objects for:

- Profile.
- Avatar.
- Preferences.
- Interests.
- Blocked users.
- Session audit.
- Account deletion requests.

Keep all fictional identities consistent across the UI.

## Crucial state architecture

Use separate concepts:

- Persisted sample fixture state (in-memory baseline).
- Editable local draft.
- UI view/selection state.

"Save" should update the in-memory demo profile where appropriate.

"Cancel" should discard unsaved changes.

"Reset demo" should restore fixtures.

Do not persist fake server results.

Do not create mock HTTP APIs.

Do not add network delays to simulate API latency.

Do not mutate global authentication state.

---

# 16. Signature Visual Interactions

The page must have a small number of distinctive interactions.

## Effect A — Profile Cover Atmosphere

Create a subtle, premium atmospheric visual across the cover.

Possible ideas:

- Slow-moving light texture.
- Fine geometric line work.
- Controlled interactive lighting responding gently to pointer position.

No massive glowing blob.

No continuous heavy WebGL.

## Effect B — Avatar Focus

Hovering or clicking the avatar opens a beautiful local preview with smooth depth/scale transitions.

## Effect C — Interest Photo Collection

Interest cards should have subtle overlapping layers and a small physical lift interaction.

Reuse existing onboarding visual assets.

Do not duplicate heavy drag interactions unnecessarily.

## Effect D — Smooth Settings Navigation

Transition between sections with a short crossfade or small directional movement.

Do not animate large page layouts aggressively.

## Effect E — Live Preview

When editing profile fields, display a polished live preview of the future profile.

Make the preview feel connected to the main profile page.

## Effect F — Meaningful Feedback

- Small toggle feedback.
- Clean confirmation dialogs.
- Inline validation.
- Elegant unsaved-changes indicator.
- Tactile but restrained action feedback.

Honor prefers-reduced-motion.

Do not make the entire screen constantly move.

---

# 17. Responsive Layout

Design deliberately for:

- 1440px desktop.
- 1024px laptop.
- 768px tablet.
- 390px mobile.
- 320px narrow mobile.

## Desktop

- Reuse the existing global App Shell.
- Wide expressive profile header.
- Main content with comfortable reading width.
- A compact internal settings navigation.
- Optional live preview column where useful.

Do not constrain the entire page to a narrow strip.

## Mobile

- Profile cover remains attractive.
- Avatar correctly overlaps cover.
- Identity text does not overflow.
- Edit action remains discoverable.
- Settings navigation collapses into an accessible pattern.
- No horizontal tab overflow.
- Forms use comfortable touch targets.
- Interests are visually readable.
- Dialogs remain usable.
- No giant empty spaces.

Do not simply scale the desktop layout down.

---

# 18. Future API Contract Alignment

The backend Identity APIs already exist or are being completed.

The frontend UI should be shaped for later integration with endpoints equivalent to:

### Profile
- GET /v1/users/me
- PATCH /v1/users/me

### Avatar
- POST /v1/users/me/avatar/upload-intent
- POST /v1/users/me/avatar/complete
- PUT /v1/users/me/avatar/dicebear

### Interests
- GET /v1/onboarding/topics
- GET /v1/users/me/interests
- PUT /v1/users/me/interests

### Preferences
- GET /v1/users/me/preferences
- PATCH /v1/users/me/preferences

### Blocks
- POST /v1/users/me/blocks
- GET /v1/users/me/blocks
- DELETE /v1/users/me/blocks/{userId}

### Sessions
- GET /v1/users/me/sessions

### Account Lifecycle
- POST /v1/users/me/deletion-requests

Use existing repository contracts where their actual paths differ.

Do not create new API routes.

Do not fetch any endpoint yet.

Do not create a FakeIdentityService or runtime mock HTTP client.

Prepare the UI as typed presentational components with explicit data and callbacks.

Avoid coupling JSX directly to future HTTP details.

The internal batch-user-resolution and account-status APIs do not require user-facing settings screens.

The public profile preview must not leak private Identity fields.

---

# 19. Suggested Frontend Component Organization

Adapt to the actual repository layout.

Conceptually:

```text
apps/web/
  features/
    profile/
      components/
        ProfileHeader
        ProfileAvatar
        ProfileOverview
        ProfileIdentityCard
        InterestCollection
        ProfileEditor
        AvatarPicker
        TopicEditor
        PublicProfilePreview

      settings/
        PreferencesPanel
        NotificationSettingsPanel
        BlockedUsersPanel
        SessionHistoryPanel
        AccountManagementPanel

      data/
        profile-fixtures

      hooks/
        useProfileDraft

      types/
        profile-types
```

Do not create unnecessary files for one-line components.

Reuse:
- Existing GLITCH form controls.
- Existing avatar picker.
- Existing DiceBear utilities.
- Existing topic image assets.
- Existing dialogs.
- Existing App Shell.
- Existing motion utilities.

Do not duplicate components already maintained elsewhere in the project.

---

# 20. Testing and Visual Verification

This is mandatory.

Test all important local interactions.

### Profile
- Correct sample avatar/name/handle.
- Open Edit Profile.
- Edit Display Name.
- Edit Username.
- Edit Bio.
- Cancel changes.
- Save local demo changes.
- Public Profile Preview.

### Avatar
- Choose DiceBear.
- Upload local image.
- Reject invalid file.
- Replace avatar.
- Cancel avatar change.
- Ensure object URL cleanup.

### Interests
- Add topic.
- Remove topic.
- Search topics.
- Filter categories.
- Save local changes.
- Return to Overview and verify selected topics.

### Preferences
- Toggle each independent flag.
- Toggle boolean true to false.
- Edit content safety level.
- Save/Cancel.
- Verify consents do not auto-enable other consents.

### Notifications
- Push/email toggles.
- Digest selection.
- Local save and reset.

### Blocks
- Display sample blocked users.
- Block sample user locally.
- Reject duplicate/self-block.
- Unblock locally.
- Empty state.

### Sessions
- Display sample session audit.
- Current-session label.
- Session details.
- No fake token/session mutation.

### Account
- Open deletion confirmation.
- Cancel deletion.
- Confirm demo-only interaction without destructive action.

### Visual review

Capture screenshots for:

1. Profile Overview desktop.
2. Edit Profile desktop.
3. My Interests desktop.
4. Privacy Settings desktop.
5. Blocked Users desktop.
6. Sessions and Account Management.
7. Profile Overview mobile.
8. Edit Profile mobile.
9. Interests mobile.

Verify visual quality, not just functional correctness.

Run lint, typecheck, build and relevant component tests.

If screenshot tooling is unavailable, report the limitation.

---

# 21. Strict Scope and Safety

Do not modify:

- Go Identity Service.
- Community Service.
- Messaging Service.
- Auth Gateway.
- AWS Cognito.
- LocalStack.
- S3 buckets.
- SQS queues.
- Terraform.
- PostgreSQL.
- Database migrations.
- Real authentication middleware.
- Existing login/logout behavior.

Do not change the existing Home visual design except for minimal navigation needed to reach the Profile page.

Use an isolated frontend branch/worktree when appropriate.

Do not expose runtime development fixtures as genuine account data in production.

Keep sample profile content isolated to an explicitly designated frontend preview or development context.

If a real session exists, do not overwrite or impersonate its identity using the sample user.

---

# 22. Acceptance Criteria

The implementation is successful only when:

- The Profile Overview is beautiful and memorable.
- The profile feels like a social/community identity rather than an admin panel.
- Avatar, display name, username and bio are prominent.
- Interest imagery is integrated elegantly.
- Profile editing works with local state.
- Avatar upload preview and DiceBear selection work.
- Interest selection works with the existing topic catalog.
- Privacy settings cover the documented fields.
- Notification preferences work locally.
- Blocked-user management works locally.
- Sessions are represented accurately as illustrative data.
- Account deletion is clearly non-destructive.
- Public Profile Preview excludes private information.
- All pages match GLITCH branding and the authenticated App Shell.
- Desktop and mobile look professionally designed.
- No real APIs are fetched.
- No mock HTTP APIs are created.
- No backend or cloud infrastructure is modified.
- No fake authentication sessions are created.

## Final Deliverables

Respond in Vietnamese with:

1. Existing components reused.
2. Final design direction.
3. Profile pages and sections implemented.
4. Sample data architecture.
5. Local interactions implemented.
6. Visual effects used.
7. Files created/modified.
8. Screenshots reviewed.
9. Tests performed.
10. Remaining future API integration points.

**The ultimate goal: Create a distinctive GLITCH personal identity experience that users enjoy visiting, while providing professional control over every Identity feature documented in the project.**

Do not stop at a generic profile header followed by form cards. Deliver the full polished experience.