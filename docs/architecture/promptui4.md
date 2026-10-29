# GLITCH — Community Experience 04 (Continuation)
## Community Settings, Invitations, Audit & Ownership Lifecycle

## 10. PAGE G — Community Ownership Transfer

Suggested route:

`/communities/[idOrSlug]/settings/ownership`

This is an advanced, security-sensitive administrative workflow.

Design an elegant but highly deliberate ownership management interface.

The goal is to help community owners understand the consequences of transferring ownership and perform the operation safely.

### A. Current Ownership

Display:

- Community name and icon.
- Current owner's avatar.
- Current owner's display name and handle.
- Ownership status.
- Relevant administrative permissions.
- A short explanation of what ownership means.

Suggested heading:

**Community Ownership**

Supporting copy:

**Ownership gives you ultimate responsibility for this community. Transfer it only to someone you trust.**

Clearly distinguish owner privileges from ordinary community administrator roles.

Do not suggest that holding a role automatically makes someone the community owner.

### B. Transfer Ownership

Create a dedicated ownership transfer flow.

Use:

- Member selection.
- Confirmation dialog.
- Pending transfer state.
- Acceptance state.
- Rejection/cancellation state when supported by the documented contract.

The transfer recipient must be an eligible existing community member.

Use the existing community member fixtures.

Do not allow arbitrary external user IDs.

The UI must not permit transferring ownership to an ineligible member.

### C. Recipient Selection

Create a searchable member selector showing:

- Avatar.
- Display name.
- Username.
- Current community role.
- Eligibility.

Exclude the current owner from selectable recipients.

Clearly indicate ineligible recipients when the documented eligibility rules support such distinctions.

Search and filtering must use local sample data only.

### D. Transfer Confirmation

Use a security-focused `AlertDialog`.

Include:

- Community name.
- Current owner.
- Proposed new owner.
- Explanation of responsibility changes.
- A clear summary of the operation.

Use precise confirmation copy.

Example:

**Transfer ownership of The Workshop?**

**You are proposing to transfer ownership to Maya Chen. This action may change who has final control over community settings, roles, and membership.**

If the actual backend contract requires recipient acceptance, reflect that correctly.

Do not immediately change the owner when the current owner submits a transfer proposal.

Instead, transition to a pending transfer state.

### E. Two-Party Ownership Workflow

Model the frontend state according to the existing documented ownership transfer state machine.

If the planned contract follows proposal and acceptance:

1. Owner selects an eligible recipient.
2. Owner initiates a transfer request.
3. Transfer enters a pending state.
4. Recipient reviews the request.
5. Recipient accepts or declines where supported.
6. Ownership changes only after a successful acceptance transition.
7. Pending transfers may expire or be cancelled according to policy.

Do not invent backend state names without reviewing `community-api-plan.md`.

Use the actual documented state values wherever available.

If the specifications leave acceptance, cancellation, or expiry unresolved, present these as design assumptions and avoid claiming they are confirmed backend behavior.

### F. Pending Transfer UI

Design a clear pending-transfer panel displaying:

- Proposed recipient.
- Initiating owner.
- Requested date.
- Expiration if supported.
- Current transfer state.
- Available permitted actions.

The current owner must not be allowed to initiate multiple conflicting active transfers if the domain permits only one pending transfer.

The prospective recipient should see a separate acceptance/rejection experience when the selected sample persona represents that recipient.

Use a frontend-local persona switcher if necessary to demonstrate permission-dependent UI states.

### G. Successful Transfer Preview

After simulated acceptance:

- Update local owner display.
- Reflect new permission context.
- Update the local ownership status.
- Add an illustrative audit event.
- Ensure the previous owner no longer receives owner-only UI privileges unless their remaining roles explicitly grant them.

This is local sample-state behavior only.

Do not call real APIs.

Do not modify real community ownership.

### H. Safety and Validation

Cover:

- Transfer to self.
- Transfer to non-member.
- Transfer to banned/inactive member.
- Duplicate pending transfer.
- Concurrent ownership change preview.
- Expired transfer.
- Unauthorized transfer.
- Attempted acceptance by the wrong user.
- Stale version conflict.
- Repeated acceptance.
- Cancellation after completion.

The UI must distinguish:

- Initiating a proposal.
- Accepting a proposal.
- Completing an ownership transfer.

These are not necessarily the same operation.

Use optimistic concurrency concepts consistent with the existing Community API contract.

---

## 11. PAGE H — Archive and Restore Community

Suggested route:

`/communities/[idOrSlug]/settings/advanced`

Design a carefully structured Advanced Settings page.

Include a dedicated section for:

**Archive Community**

and, when the sample community is archived:

**Restore Community**

### A. Archive Community

The interface must explain what archiving means.

Suggested heading:

**Archive this community**

Suggested supporting copy:

**Archive your community when you want to put activity on hold without immediately removing its history.**

However, do not assume specific backend behavior before reviewing the documented community lifecycle.

Check whether archiving affects:

- New memberships.
- Existing memberships.
- Sending messages.
- Channel modification.
- Invite redemption.
- Community visibility.
- Search/discovery eligibility.

Show only semantics supported by the architecture documentation.

If the exact consequences are unresolved, identify them as unresolved instead of silently inventing behavior.

### B. Archive Confirmation

Use `AlertDialog`.

Display:

- Community name.
- Current state.
- Important consequences.
- A clear confirmation action.

Example:

**Archive The Workshop?**

The confirmation button should be visually distinct from ordinary Save Changes.

Do not require a dramatic destructive treatment if archiving is reversible and non-destructive.

### C. Archived State

Show an attractive but clear archived-community presentation.

Include:

- Archived status indicator.
- Read-only or restricted controls according to actual policy.
- Relevant explanatory message.
- Restore action if supported.

Use local state transitions.

Do not simulate deletion of sample messages or members unless that behavior is explicitly defined.

### D. Restore Community

Design a separate restore confirmation flow.

Restoring must follow the documented lifecycle and permissions.

Prevent restoring a community that is already active.

Account for:

- Current actor permissions.
- Version changes.
- State transition conflicts.
- Backend policy restrictions.

Do not assume every archived community can always be restored.

### E. State Integrity

When the community state changes locally:

- Reflect it consistently in General Settings.
- Reflect it in the Advanced Settings page.
- Update relevant badges.
- Update available actions.
- Add a clearly illustrative audit event where supported.

Keep all state changes inside the frontend preview.

Do not fetch or persist remote data.

---

## 12. PAGE I — Delete Community

Design the final section of Advanced Settings as a separate **Danger Zone**.

Community deletion is not equivalent to archiving.

Never present these as interchangeable actions.

### A. Danger Zone

Heading:

**Delete Community**

Supporting copy:

**Deleting a community can affect its channels, membership, and content. Review the consequences carefully before continuing.**

Use a restrained danger treatment:

- Muted red accent.
- Clear explanatory copy.
- Deliberate spacing.
- Strong confirmation hierarchy.

Avoid an oversized bright-red section that overwhelms the entire settings interface.

### B. Deletion Policy

Read the actual GLITCH requirements and `community-api-plan.md`.

Determine whether deletion is:

- Immediate logical deletion.
- Scheduled deletion.
- Soft deletion.
- Recoverable within a window.
- Irreversible after a retention period.

Do not invent a deletion lifecycle.

If deletion is not fully specified, build a clearly labeled frontend-only design preview and document the unresolved contract.

### C. Delete Confirmation Dialog

Use a high-friction confirmation pattern appropriate for a destructive action.

Show:

- Community icon and name.
- The precise affected resource.
- Consequences supported by the actual requirements.
- A typed confirmation field.

Suggested interaction:

Type the exact community name to enable the confirmation button.

The typed value must match according to a clearly defined comparison rule.

Do not rely solely on a confirmation checkbox.

### D. Optional Reauthentication

If the product security model requires recent authentication for sensitive community operations, reserve an appropriate UX step.

Do not implement Cognito reauthentication.

Do not invent a password-checking API.

If the real backend does not yet support step-up authentication, document the requirement as a future integration decision.

### E. Preview Behavior

Because this is a frontend-only task:

- No real deletion.
- No backend request.
- No actual data erasure.
- No irreversible changes.
- No fake server success.

A confirmed local preview may show a clearly labeled demonstration state.

Make it possible to reset the fixture state for continued testing.

Do not delete the local fixture files from the repository.

Do not automatically navigate to an authenticated production route as though deletion actually occurred.

### F. Authorization

Only display actionable deletion controls to a persona whose permissions allow the action under the documented policy.

Do not assume `MANAGE_COMMUNITY` always grants the same authority as community ownership.

Verify the actual delete-community permission rule.

If owner-only, enforce owner-only in the local preview.

---

## 13. Permission-Aware Administration Experience

This is a cross-cutting requirement for every page.

Use the existing Community permission fixtures and permission-evaluation helpers.

Do not create an independent permission engine inside this task.

The UI must demonstrate at least:

- Community Owner.
- Community Administrator.
- Moderator.
- Ordinary Member.
- Member with a limited custom role.

Reuse the established permission-bit definitions.

Do not create new permission names without reference to the actual documented permission contract.

### Visibility

A user without permission must not be presented with actionable administrative controls.

However, distinguish:

1. A completely inaccessible page.
2. A page that is readable but not editable.
3. A page where only certain actions are permitted.

These states should feel intentional.

Avoid displaying a fully enabled settings screen and merely disabling Save at the last moment.

### Permission changes

If permissions are changed through an existing local preview:

- Re-evaluate available navigation.
- Re-evaluate buttons.
- Re-evaluate destructive actions.
- Close invalid dialogs.
- Avoid exposing controls that the current sample persona can no longer use.

### Security boundary

Frontend permission checks are presentation behavior only.

Do not claim that hiding a button enforces authorization.

The future Go Community Service must independently enforce all operations.

---

## 14. Settings UX and Local State Architecture

Design the settings area as one coherent product experience, not independent demo pages.

### Shared state

Use a single source of truth for local Community administration fixtures.

Include:

- Community metadata.
- Community lifecycle state.
- Current owner.
- Members.
- Roles and permissions.
- Invitations.
- Ownership transfer state.
- Audit records.
- Current sample persona.

Prefer the existing shared Community fixtures/store.

Do not create multiple conflicting copies of the same community in separate components.

### Draft state versus saved state

For editable settings:

- Keep a local editable draft.
- Compare against the current sample snapshot.
- Show dirty/unsaved state.
- Support Save and Cancel.
- Show unsaved-navigation confirmation.
- Reset correctly.

A local Save updates the in-memory sample state only.

It must not suggest a real backend request succeeded.

### Version conflicts

Implement a frontend-local preview of optimistic concurrency behavior.

Examples:

- Settings edited against a stale version.
- Ownership changed since a dialog opened.
- Invite revoked by another simulated administrator.
- Community archived while a settings form is open.

Show clear recovery actions:

- Review changes.
- Reload sample state.
- Cancel.
- Retry where appropriate.

Do not invent HTTP requests to simulate these conditions.

### Validation

Use typed schemas and existing validation conventions.

Validate:

- Community name and slug.
- Description.
- Visibility.
- Join policy.
- Invite expiry.
- Invite maximum uses.
- Ownership recipient.
- Typed deletion confirmation.

Use the project’s existing validation utilities.

Do not install duplicate form libraries unnecessarily.

---

## 15. Interaction Design and Visual Quality

The entire administration experience should feel premium, deliberate and trustworthy.

Unlike the more expressive Home and Onboarding experiences, Community Settings should emphasize clarity and control.

### Visual direction

Use:

- GLITCH dark-first design language.
- Strong editorial headings.
- Clear section hierarchy.
- Subtle bordered surfaces.
- Restrained color accents.
- Beautiful community artwork.
- Compact metadata.
- Meaningful spacing.
- Precise input and table styling.

Avoid:

- Generic enterprise admin dashboards.
- Giant empty cards.
- Repetitive bento grids.
- Excessive gradients.
- Decorative glassmorphism.
- Redundant hero sections.
- Long paragraphs everywhere.
- Overuse of floating UI.

### Signature interactions

Include polished, purposeful transitions for:

- Settings navigation.
- Unsaved-changes bar.
- Invite creation dialog.
- One-time invite code reveal.
- Copy feedback.
- Audit detail expansion.
- Ownership transfer wizard.
- Archive confirmation.
- Delete confirmation.

Use animation conservatively.

These are security-sensitive administrative screens.

Motion must never make consequences ambiguous.

Honor `prefers-reduced-motion`.

---

## 16. Responsive Design

Explicitly support:

- Desktop 1440px+.
- Laptop 1024–1439px.
- Tablet 768–1023px.
- Mobile 375–767px.
- Narrow mobile around 320px.

### Desktop

Use a two-region settings layout:

- Persistent settings navigation.
- Main editor/detail area.

Allow generous width for complex invitation and audit tables without creating extremely long text lines.

### Tablet

Use collapsible settings navigation.

Keep forms comfortable.

### Mobile

Use:

- Compact settings navigation or Sheet.
- Single-column forms.
- Accessible dialogs.
- Readable invite metadata.
- Responsive audit record presentations.
- Bottom-aligned actions where appropriate.

Do not horizontally compress complex tables until they become unreadable.

Use card/list representations on mobile where necessary.

Destructive confirmation dialogs must remain fully usable with mobile keyboards.

---

## 17. Accessibility and Security UX

Target WCAG 2.2 AA where applicable.

Requirements:

- Semantic headings and landmarks.
- Correct label/input associations.
- Keyboard-accessible forms.
- Visible focus indicators.
- Correct Dialog and AlertDialog semantics.
- Focus trap and focus restoration.
- Accessible validation messages.
- Correct destructive-action announcements.
- Keyboard-operable tables, filters and pagination.
- Screen-reader-friendly state labels.
- Appropriate color contrast.
- Reduced-motion support.
- Touch-friendly interactive controls.

Sensitive values:

- Never display raw invite codes from existing invite metadata.
- Never expose authentication tokens.
- Never render internal secrets.
- Never expose unapproved private member details.
- Never include real account identifiers in demo fixtures.
- Never use working production invite URLs.

Use fictional sample content only.

---

## 18. Component Architecture

Follow the existing GLITCH Next.js conventions.

Do not reorganize the entire application.

Suggested meaningful component boundaries:

- `CommunitySettingsLayout`
- `SettingsNavigation`
- `GeneralSettingsForm`
- `CommunityAppearanceEditor`
- `CommunityRulesEditor`
- `InviteManagement`
- `CreateInviteDialog`
- `InviteOneTimeCodeDialog`
- `InviteRedemptionsView`
- `CommunityAuditTimeline`
- `AuditEventDetails`
- `OwnershipTransferPanel`
- `OwnershipTransferDialog`
- `PendingOwnershipTransfer`
- `CommunityLifecycleSettings`
- `ArchiveCommunityDialog`
- `DeleteCommunityDialog`
- `UnsavedChangesGuard`

These are conceptual component names.

Reuse already implemented shared components and existing Community UI infrastructure.

Do not duplicate Members, Roles, Moderation or Bans implementations.

Do not create a component merely to wrap one line of JSX.

Keep local sample state, permissions, presentation, and form validation appropriately separated.

---

## 19. Future API Integration Readiness

The current work is frontend-only, but it must align with the existing Community API Plan.

For every relevant UI interaction, identify the planned backend operation.

Examples:

- General Settings → community update.
- Appearance → community asset upload/update workflow.
- Invite creation → create invite.
- Invite revocation → revoke invite.
- Audit Log → list audit events.
- Ownership transfer → propose/accept/cancel according to documented contract.
- Archive/Restore → documented community lifecycle operations.
- Delete → documented deletion workflow.

Do not assume every proposed endpoint already exists.

Do not invent a new API solely because a screen needs an interaction.

Record contract gaps in the final implementation report.

### Important

Do not implement:

- HTTP clients.
- TanStack Query fetching.
- Next.js server actions calling backend services.
- BFF routes.
- MSW handlers.
- Axios requests.
- Fetch requests.
- WebSocket updates.
- Artificial loading timers pretending to represent network requests.

This task uses only synchronous local fixtures and frontend state.

The UI should remain easy to connect later using the existing `nextjs-bff.md` architecture.

---

## 20. Testing Requirements

Create meaningful frontend tests.

### General Settings
- View initial data.
- Edit fields.
- Save local changes.
- Cancel changes.
- Unsaved changes guard.
- Invalid slug/name.
- Read-only persona.
- Stale version preview.

### Appearance
- Upload local preview.
- Replace preview.
- Invalid image type.
- Oversized image.
- Object URL cleanup.
- Accent color preview.
- No network calls.

### Invites
- Create local invite.
- One-time raw code visibility.
- Copy newly generated demo link.
- Dismiss code.
- Cannot reveal dismissed code from metadata.
- Revoke invite.
- Expired invite.
- Exhausted invite.
- Unauthorized create/revoke.
- Pagination and filtering.

### Invite Redemptions
- Correct invite filtering.
- Stable ordering.
- Missing redemption history.
- Read-only view.
- No sensitive telemetry leakage.

### Audit Log
- Chronological sorting.
- Actor filtering.
- Action filtering.
- Resource filtering.
- Expandable event details.
- Redacted sensitive data.
- Read-only behavior.

### Ownership
- Valid recipient selection.
- Self-transfer rejected.
- Ineligible recipient rejected.
- Pending transfer.
- Recipient acceptance.
- Recipient rejection where supported.
- Invalid actor acceptance.
- Duplicate pending transfer.
- Stale ownership state.
- Permission change after completion.

### Archive / Restore
- Valid archive preview.
- Restore preview.
- Unauthorized action.
- Invalid state transition.
- Status consistency across settings.
- No destructive data mutation.

### Delete
- Owner-only access when required.
- Confirmation text validation.
- Invalid confirmation.
- Cancel.
- Preview-only completion.
- No real destructive action.
- No authentication bypass.

### Cross-cutting
- Role-based navigation.
- Responsive settings shell.
- Keyboard navigation.
- Dialog accessibility.
- No API requests.
- No fixture state leakage across unrelated tests.

Use existing test tooling where possible.

Do not add a second competing test framework.

---

## 21. Mandatory Visual Verification

Do not consider the task complete merely because the components compile.

Render the actual pages and inspect them.

Required screenshots:

1. General Settings.
2. Appearance editor.
3. Community Rules.
4. Invite Management.
5. One-time invite code dialog.
6. Invite Redemptions.
7. Audit Log.
8. Expanded audit record.
9. Ownership Transfer.
10. Pending transfer.
11. Advanced Settings.
12. Archive confirmation.
13. Delete confirmation.
14. Mobile Settings navigation.
15. Mobile Invite Management.

Verify:

- The screens feel cohesive.
- Navigation hierarchy is understandable.
- Community branding is visible but restrained.
- Forms are readable.
- Tables are not overcrowded.
- Dangerous actions are visually distinguishable.
- Confirmations are explicit.
- There are no dead controls.
- Dialogs do not overflow.
- Mobile layouts work.
- No empty unused regions dominate the page.
- Previous Community pages remain visually consistent.

If browser/screenshot tools are unavailable, state the limitation accurately.

Do not fabricate visual verification results.

---

## 22. Performance and Maintainability

Optimize frontend behavior without premature complexity.

Requirements:

- Avoid unnecessarily large client components.
- Avoid copying entire fixture collections into component-local state.
- Avoid expensive rerenders when editing individual settings.
- Memoize only when there is a measurable or clear benefit.
- Use stable IDs and keys.
- Ensure search/filtering performs well for larger fixture datasets.
- Keep complex tables paginated.
- Keep audit detail rendering bounded.
- Avoid heavy motion effects in long audit lists.
- Clean up object URLs for image previews.
- Keep state transitions deterministic.
- Do not add extra state-management libraries without justification.

Preserve the existing project architecture.

---

## 23. Execution Workflow

### Phase A — Audit

Inspect the existing Community UI implementation and the required documents.

Identify:

- Existing settings routes.
- Existing permission helpers.
- Existing shared fixtures.
- Existing design components.
- Existing API contract definitions.
- Missing administration screens.
- Documented versus unresolved backend behavior.

### Phase B — Information Architecture

Define the Settings navigation and the relationship between existing Community pages and the new administrative screens.

Avoid duplicate routes.

### Phase C — Implementation

Implement:

1. Settings navigation and General Settings.
2. Appearance.
3. Community Rules.
4. Invite Management.
5. Invite Redemptions.
6. Audit Log.
7. Ownership Transfer.
8. Archive/Restore.
9. Delete Community preview.

Reuse the established components and sample state.

### Phase D — Verification

Run:

- TypeScript typecheck.
- ESLint.
- Next.js build.
- Relevant frontend tests.

Visually inspect desktop and mobile.

### Phase E — Refinement

Improve:

- Typography.
- Spacing.
- Navigation.
- Interaction clarity.
- Dialog layouts.
- Permission states.
- Error and conflict states.
- Responsive behavior.

Do not stop after the first functional implementation.

---

## 24. Final Acceptance Criteria

The Community Administration frontend is complete only when:

- General Settings work with local draft/save/cancel behavior.
- Appearance previews are visually polished.
- Community Rules can be edited and previewed.
- Invite creation supports expiry, usage limits and appropriate policy fields.
- Raw invite codes are treated as one-time secrets.
- Invite history is readable and privacy-conscious.
- Audit Log clearly represents important domain actions.
- Ownership transfers have an explicit guarded lifecycle.
- Archive and Restore follow documented state rules.
- Delete Community requires deliberate confirmation.
- All administrative actions are permission-aware.
- Shared sample state remains consistent across screens.
- Existing Members/Roles pages are reused rather than duplicated.
- The entire experience works on desktop and mobile.
- No API calls are made.
- No HTTP mocks are created.
- No AWS/Cognito/Terraform/database operations occur.
- Existing authentication and User Profile screens remain unchanged.

## 25. Final Report

Respond in Vietnamese with:

1. Documents reviewed.
2. Screens created or completed.
3. Existing components reused.
4. Routes created.
5. Permission-aware behavior implemented.
6. Local sample-state architecture.
7. Ownership transfer workflow.
8. Archive/Restore/Delete preview semantics.
9. Files created and modified.
10. Tests executed and results.
11. Desktop/mobile visual verification.
12. Unresolved Community API contract decisions.
13. Future backend integration mapping.

Do not claim unsupported features are already implemented in the Go backend.

Do not claim a real community was updated, archived, deleted or transferred.

**FINAL DESIGN OBJECTIVE:**

Build a beautifully designed, professional Community Administration experience that gives GLITCH community owners confidence and control.

The result must combine premium product design, clear permission boundaries, deliberate destructive-action UX, and a coherent lifecycle experience.

It must feel like a serious community platform ready to grow — not a generic admin template.

Implement the frontend experience using local sample data only. Preserve all existing working GLITCH functionality.