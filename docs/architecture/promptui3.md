# GLITCH — Community Experience 03: Members, Roles, Permissions & Moderation Console

Act as a Principal Product Designer, Security-Aware Product Engineer, Senior Next.js Engineer, and Professional Admin Interface Designer.

Design and implement the complete Community People, Roles, Permissions and Moderation frontend for GLITCH.

These pages should feel like a sophisticated, trustworthy community-management workspace.

Not a generic admin dashboard.

Not a Discord clone.

Not a collection of endless basic tables.

## 1. Documentation requirements

Read:
- community-api-plan.md
- nextjs-bff.md
- GLITCH architecture and database design.

Focus on:
- Community API Plan sections 4.2, 4.3 and 4.4.
- Permission bit definitions.
- Role hierarchy.
- Member moderation.
- Ban history.
- Channel permission overrides.
- Failure cases around privilege escalation.
- Pending product decisions.

Reuse the Community App Shell, community fixtures and shared components from previous Community UI tasks.

## 2. Frontend-only scope

Use typed local sample data.

No:
- Real backend requests.
- Mock HTTP APIs.
- S3 uploads.
- Database changes.
- Cognito changes.
- Identity Service modifications.
- New authentication flows.

Do not replace the real User Profile page.

A community member preview card is NOT a separate User Profile implementation.

## 3. Design concept — Control without complexity

The design should communicate trust, precision and clarity.

Create strong hierarchy through:
- Clean typography.
- Excellent spacing.
- Thoughtful data density.
- Role colors.
- Visible permission effects.
- Clear selected states.
- Elegant side panels.
- Helpful explanations.

Use existing GLITCH brand tokens and community colors.

Avoid a giant spreadsheet-like experience for every screen.

Use shadcn components:
- Data Table.
- Dialog.
- Sheet.
- Checkbox.
- Switch.
- Badge.
- Command.
- Tabs.
- AlertDialog.
- Tooltip.
- Popover.
- DropdownMenu.
- ScrollArea.
- Select.

Only add animations that improve comprehension.

## 4. PAGE A — Community Members Directory

Suggested route:
`/communities/[idOrSlug]/members`

Show:
- Community identity.
- Active member count from fixtures.
- Search/filters within local sample data.
- Role filters.
- Membership status where allowed.
- User avatar.
- Display name.
- Community nickname.
- Role badges.
- Join date.
- Member detail action.

Support:
- Member list.
- Member detail drawer.
- Assign role entry point.
- Moderation actions where permitted.

The API Plan initially lists members by joined_at with cursor pagination.

Do not imply backend name search or sorted-by-display-name support exists.

For local preview, searching fixture members is allowed, but document that server-side member search requires later architecture work.

Avoid large fake membership statistics.

## 5. PAGE B — Member Detail Drawer

Click a member to open a polished side panel.

Show:
- Identity/avatar.
- Display name.
- @handle from fixtures.
- Community nickname.
- Membership date.
- Assigned community roles.
- Moderation status.
- Allowed actions.

Possible actions:
- Manage roles.
- Change nickname.
- Timeout.
- Kick.
- Ban.

Only display actionable controls based on the preview persona's permissions.

The owner cannot be kicked or banned by an ordinary moderator.

Use clear confirmation for destructive actions.

Do not create a second editable Identity profile page.

## 6. PAGE C — Join Requests

Suggested route:
`/communities/[idOrSlug]/settings/join-requests`

This applies to communities using APPROVAL join policy.

Show:
- Pending requests.
- Applicant identity.
- Submission time.
- Relevant membership context.
- Approve.
- Reject.

Support local-only actions and state transitions.

Approval must update preview membership state and member count coherently.

Rejecting a request must not produce a fake successful backend response.

If there are no pending requests, show a beautiful but quiet empty state.

## 7. PAGE D — Roles Management

Suggested route:
`/communities/[idOrSlug]/settings/roles`

Design a premium role manager.

Left:
- Role list.
- Color indicators.
- Role priority.
- Default/managed status.
- Approximate member count from fixtures.

Right:
- Selected role details.
- Role name.
- Color.
- Permissions.
- Role metadata.
- Save and delete actions.

Support local:
- Create role.
- Edit role.
- Reorder roles.
- Delete role.
- Assign/revoke role from members.

Important:
- @everyone is the default role.
- Managed/system roles cannot be arbitrarily changed or deleted.
- Role priority matters.
- Users cannot edit higher/equal roles.
- Users cannot grant permissions they do not hold.

Include a read-only explanatory preview when a role is above the actor's authority.

Do not present the owner as simply another removable role grant.

## 8. PAGE E — Permission Matrix

This must be one of the best-designed screens.

Use the documented GLITCH permission vocabulary.

Group permissions meaningfully:

GENERAL
- VIEW_CHANNEL.
- READ_HISTORY.

MESSAGING
- SEND_MESSAGES.
- SEND_IN_THREADS.
- CREATE_THREADS.
- ADD_REACTIONS.
- ATTACH_FILES.
- EMBED_LINKS.
- MENTION_EVERYONE.

MODERATION
- MANAGE_MESSAGES.
- MANAGE_THREADS.
- MODERATE_MEMBERS.
- KICK_MEMBERS.
- BAN_MEMBERS.
- MANAGE_MEMBERS.

COMMUNITY MANAGEMENT
- CREATE_INVITE.
- MANAGE_INVITES.
- CHANGE_NICKNAME.
- MANAGE_NICKNAMES.
- MANAGE_CHANNELS.
- MANAGE_ROLES.
- MANAGE_COMMUNITY.
- VIEW_AUDIT_LOG.

OTHER
- START_LIVE.
- ADMINISTRATOR.

Use the real documented bit names as the contract.

Render a categorized, understandable permissions interface.

Do not show raw 128-bit bitsets to users.

Every permission needs:
- Human-readable name.
- Concise description.
- Current state.
- Clear interaction.
- Optional tooltip.

The UI should show why the permission matters.

No generic wall of 30 checkboxes without hierarchy.

Support an advanced matrix view for comparing several roles.

Default to a simpler role-editing view.

## 9. PAGE F — Channel Permission Overrides

Suggested entry from Channel Settings:
Permissions tab.

Support role/member-specific allow/deny/inherit behavior.

Represent:
- INHERIT / Neutral.
- ALLOW.
- DENY.

Use a three-state control, not a basic boolean switch.

Show:
- Selected channel.
- Applicable roles.
- Member-specific exceptions.
- Permission categories.
- Effective permission preview for selected persona.

Preserve the distinction between:
- Role base permission.
- Channel-level override.
- Effective permission.

Do not invent category-level overrides that do not exist in the database plan.

For the current prototype, use the documented v1 inheritance assumption only as an explicit preview rule.

Do not let the frontend's permissions evaluator become an authentication authority in production.

## 10. Permission simulator — signature experience

Add a focused, beautiful preview utility:

**View as member**

Choose one local persona:
- Owner.
- Moderator.
- Member.
- Restricted member.

Choose a channel.

Preview:
- Visible channels.
- Available actions.
- Denied actions.
- Why an action is unavailable.

This should demonstrate the community's access model.

Keep this simulator isolated to sample data.

It must never grant privileges or modify real auth state.

Do not pretend the simulator is a production server permission check.

## 11. PAGE G — Moderation & Bans

Suggested routes:
- `/communities/[idOrSlug]/settings/moderation`
- `/communities/[idOrSlug]/settings/bans`

Support:
- Member timeout.
- Kick.
- Ban.
- Unban.
- Active ban list.
- Ban history for a selected member.
- Reason input.
- Duration selection when appropriate.

Actions should use suitable confirmation dialogs.

Local state must reflect:
- Timeout expiry.
- Ban state.
- Member removal.
- No duplicate active ban.
- Unban does NOT automatically rejoin the user.
- Owner is protected from subordinate moderation.

Explain destructive consequences clearly.

Use visual urgency sparingly: red only for genuinely destructive actions or warnings.

Do not make every moderation section look alarming.

## 12. Local consistency rules

The same member data must be reflected in:
- Member directory.
- Role assignments.
- Permission simulator.
- Join requests.
- Ban list.
- Community member count.

When the user changes sample roles, the permission UI should update accordingly.

When a member is banned, remove them from active membership in preview state.

When a role is deleted, remove its mock grants and mock channel overrides consistently.

Do not create independent unrelated local state stores for every screen.

Reuse typed fixtures and a single coherent preview store.

## 13. Permission semantics

Align with the Community API Plan's authorization model.

Must represent:
- Default role.
- Role allow/deny.
- Role hierarchy.
- Administrator capability.
- Owner special authority.
- Channel overrides.
- Muted member restrictions.
- Private channel access.
- Archived channel behavior.

The UI preview may implement a pure client-side permission evaluator for demonstration.

However, it must be explicitly test-only/presentation logic and must not replace future server-side authorization.

When real APIs are connected, the UI must consume effective permissions from Community Service.

## 14. Motion and visual design

Use subtle transitions:
- Role selection.
- Permission state changes.
- Drawer opening.
- Role reorder.
- Modal entrance.
- Selected-member highlight.
- Successful local edit feedback.

Avoid:
- Glowing permission matrices.
- Animated background particles.
- Heavy 3D effects.
- Generic bento analytics sections.
- Large gradient cards everywhere.

Aim for precision and elegance.

## 15. Accessibility

- Keyboard role selection.
- Accessible permission state.
- Keyboard role reorder alternative.
- Proper dialog focus traps.
- Clear destructive confirmation.
- Error validation.
- WCAG-oriented contrast.
- Reduced-motion support.
- Accessible tables on mobile.

## 16. Responsive behavior

Desktop:
- Role list and permission inspector.
- Member table and detail panel.
- Moderation settings.

Tablet:
- Collapse secondary panels.

Mobile:
- Role editor as a dedicated detail screen.
- Accessible permission groups.
- Member rows/cards.
- No massive unscrollable matrix.
- No horizontal overflow.

## 17. Testing

Test at least:
- Owner permissions.
- Member permissions.
- Restricted member.
- Role hierarchy.
- Cannot edit higher role.
- Cannot grant unavailable bit.
- Default role protected.
- Role deletion consistency.
- Private channel visibility.
- Channel allow/deny/inherit.
- Timeout behavior.
- Kick behavior.
- Ban/unban state.
- Join approval/rejection.
- No cross-community state leakage.

Run frontend checks and visually inspect key screens.

## 18. Completion criteria

The result must:
- Look professional and distinctive.
- Explain permissions clearly.
- Respect domain hierarchy.
- Support real interactions with shared local state.
- Remain frontend-only.
- Preserve Identity and existing authentication.
- Prepare for Community API integration later.

At the end, respond in Vietnamese with:
- Implemented pages.
- UI components.
- Local permission simulation.
- Data consistency strategy.
- Tests run.
- Design verification.
- Files modified.
- Integration points for future Community APIs.