# GLITCH — Community Experience 02: Immersive Workspace, Channel Navigation & Channel Management

Act as a Principal Product Designer, Senior Interaction Designer, and Senior Next.js Frontend Engineer.

Implement the complete Community Workspace frontend experience for GLITCH.

The purpose is to make joining and navigating a community feel immersive, rich, clear and enjoyable.

The UI should be original and production-quality, not a Discord clone.

## 1. Required audit

Read:
- `community-api-plan.md`
- `nextjs-bff.md`
- Existing GLITCH architecture and frontend design conventions.

Focus on Community API Plan:
- 4.1 community detail.
- 4.2 membership permissions.
- 4.4 categories and channels.
- 5.2 permission evaluator.
- 5.9 channel tree.
- 5.10 reorder strategy.
- 6 permission bits.
- 7 unresolved domain decisions.

Reuse the existing shared Community UI, fixture types and App Shell from the discovery implementation if available.

Do not duplicate shared layout components.

## 2. Scope restrictions

FRONTEND UI + local sample data only.

No:
- API requests.
- Mock HTTP endpoints.
- WebSockets.
- Real message sending.
- S3 uploads.
- Community database changes.
- Backend route changes.
- Authentication changes.

Preserve the working Identity-powered User Profile page.

Do not fabricate backend success.

## 3. Creative direction — Inside a community world

The GLITCH Community Workspace should communicate a strong sense of place.

Each community has a distinctive:
- Cover and visual identity.
- Color accent.
- Icon.
- Channel organization.
- Activity tone.
- Member culture.

Combine:
- Discord-level usability.
- Slack-level information clarity.
- Premium creative product art direction.
- GLITCH's own dark-first aesthetic.

Avoid overwhelming users with decorative effects.

The primary goal is comfortable daily usage, not a cinematic landing page.

## 4. Global workspace composition

Desktop:

LEFTMOST:
Existing GLITCH global navigation rail.

LEFT:
Community navigation panel with:
- Community header.
- Current community identity.
- Channel tree.
- Category groups.
- Community-specific actions.
- Member/role shortcuts when appropriate.

CENTER:
Primary channel content viewport.

OPTIONAL RIGHT:
Contextual member/thread/info panel.

TOP:
Channel title, type icon, channel topic, and relevant actions.

Use resizable/collapsible panels if the existing system supports them.

Preferred shadcn building blocks:
- Sidebar.
- Resizable.
- ScrollArea.
- Collapsible.
- DropdownMenu.
- Dialog.
- Sheet.
- ContextMenu.
- Tooltip.
- Command.
- Tabs.

Keep navigation usable on mobile.

Do not reproduce Discord's pixel layout.

## 5. PAGE A — Community Overview

Suggested route:
`/communities/[idOrSlug]/overview`

When opening a community without a selected channel, show a distinctive community home.

Include:
- Beautiful community cover.
- Community description.
- Rules or short welcome note.
- Featured public/authorized announcements.
- Channel entry points.
- Member summary.
- Getting Started checklist for new members.
- Quick access to #general and #announcements.

For owners:
- Community setup completion.
- Invite Members CTA.
- Manage Channels CTA.
- Configure Roles CTA when permitted.

For normal members:
- Browse Channels.
- Invite Friends when allowed.
- View Members.

For a new community:
- A purposeful empty/setup state.

Do not render an empty analytics dashboard.

Use engaging sample announcements and media, but ensure every item is tied to an authorized community/channel.

Do not invent an independent social-post model.

## 6. PAGE B — Channel Workspace

Suggested route:
`/communities/[idOrSlug]/channels/[channelId]`

Design a rich channel experience for these documented channel types:

- TEXT.
- ANNOUNCEMENT.
- LIVE.

Use the actual repository enum values and existing API contract. Do not invent conflicting types.

### TEXT channel

Show:
- Channel name and topic.
- Description/welcome state.
- Sample authored messages.
- Avatar.
- Display name.
- Timestamp.
- Reactions.
- Attachment previews.
- Thread context.
- Composer UI preview.

Important:
This is sample data, not real Messaging integration.

The composer may allow typing a local draft, but must not claim a real message has been published.

Do not implement a fake backend or persistent message database.

Do not pretend the sample messages are streaming in real time.

### ANNOUNCEMENT channel

Design a visually distinctive announcement-reading experience.

Include:
- Strong author hierarchy.
- Rich formatted text.
- Link previews.
- Image attachments.
- Reaction controls.
- Pinned/important visual treatment.
- Follow or notification affordance only when supported by current application design.

The reference Discord community screenshot can inspire information density and media richness, but do not copy its styling.

Only users with appropriate permissions may see publishing controls.

The Community API Plan restricts posting in announcement channels.

### LIVE channel

Create a tasteful future-compatible live channel UI shell.

Show:
- Channel identity.
- Scheduled/idle preview states if these states are part of sample presentation.
- Feature availability clearly indicated.

Do not fabricate real active streams, participants or media sessions.

Do not implement OME/SFU streaming in this task.

## 7. Channel Navigation Tree

Build a premium, interactive channel sidebar.

Support:
- Expand/collapse categories.
- Channel icons by type.
- Selected channel.
- Unread indicators from fixtures.
- Channel topic tooltip.
- Hidden/private channel rules.
- Context menus.
- Keyboard navigation.
- Quick channel switcher.

Category examples:

WELCOME
- #general
- #announcements

DEVELOPMENT
- #build-in-public
- #code-review

DISCUSSIONS
- #ideas
- #off-topic

Use community-specific fixture trees.

Do not show every sample community with the same exact channel structure.

Private channels must not appear at all for a persona without VIEW_CHANNEL.

Do not merely render them disabled with a lock icon if the future API intentionally omits unauthorized resources.

## 8. PAGE C — Channel and Category Management

Provide owner/moderator UI for:
- Create category.
- Rename category.
- Move category.
- Archive/delete category where the documented phase supports it.
- Create channel.
- Edit channel.
- Move channel.
- Reorder channels.
- Archive/restore channel.
- Soft-delete channel where appropriate.

Channel form fields must reflect actual proposed Community API design:
- Name.
- Slug.
- Type.
- Category.
- Topic.
- Visibility.
- Slowmode.
- NSFW.
- Retention days when supported.

Do not add unrelated form fields.

The creation UI must clearly differentiate:
- Text.
- Announcement.
- Live.

Use contextual, explanatory UI instead of huge forms.

For reordering:
- Drag-and-drop where appropriate.
- Keyboard-accessible move alternative.
- Local state reorder.
- Display conflict preview state.
- Do not expose internal numeric position values as editable fields.

The API plan expects before_id / after_id and optimistic version checks.

Keep the frontend interactions compatible with that future contract.

## 9. Permissions and role-aware UI

Create a typed sample permissions capability layer.

Example capabilities:
- VIEW_CHANNEL.
- READ_HISTORY.
- SEND_MESSAGES.
- MANAGE_CHANNELS.
- CREATE_INVITE.
- MANAGE_ROLES.
- ADMINISTRATOR.

Use actual bit names documented by Community API Plan.

Provide local preview personas:
- Owner.
- Moderator.
- Regular member.
- Restricted member.
- Visitor.

Each persona should result in a meaningful difference in visible actions.

Examples:
- Regular members cannot see Edit Channel actions.
- Moderators can manage channels only when granted.
- Restricted members may have composer disabled.
- Private channel names disappear for unauthorized users.
- Owners can access community settings.

Do not trust UI controls as proof of authorization.

The real Community Service will enforce every permission later.

## 10. Important domain rules

Respect:
- Community owner has top authority.
- Role grants and overrides influence effective permissions.
- Channel visibility may be PUBLIC, PRIVATE or INHERIT depending on actual enum.
- Muted users cannot perform restricted actions.
- Archived channels are read-only.
- Deleted channels are not selectable.
- Private resources are not discoverable by guessed IDs.
- Announcement publishing is restricted.

One unresolved design decision states that category-level permission overrides are not modeled in the current schema.

Do not invent full category permission inheritance UI.

Use a clear v1 description consistent with the documented community-level base permission behavior, while leaving future extensions possible.

## 11. Sample content design

Create believable, visually rich examples.

Technology:
- A pinned implementation guide.
- A programming discussion.
- Screenshots of a UI prototype.

Gaming:
- Playtest announcement.
- Community event artwork.
- Patch notes discussion.

Artificial Intelligence:
- Experiment notes.
- Benchmark discussion.
- Illustrated result comparison.

Design:
- Before/after UI images.
- Feedback thread.
- Creative resources.

Use verified local images.

Avoid broken remote media.

Distinguish announcements and conversations visually.

## 12. Interaction and animation

Use expressive but restrained motion.

Appropriate:
- Animated active channel indicator.
- Smooth category collapsing.
- Subtle unread reveal.
- Media lightbox.
- Context panel slide-in.
- Elegant channel switch transition.
- Image hover depth.

Avoid:
- Giant gradients.
- Constant glowing backgrounds.
- Heavy 3D effects.
- Rebuilding the UI on every selection.
- Frequent bouncing animations.

Use shadcn primitives as the interaction foundation.

Aceternity is acceptable for special community artwork and occasional visual highlights, not for every operational control.

## 13. Shared frontend data

Consume the same typed community fixtures as Prompt 1.

Do not duplicate conflicting community details.

Add:
- Categories.
- Channels.
- Members.
- Effective permissions.
- Sample announcement/message previews.
- Channel-specific state.

Keep presentation models separate from future API DTOs.

Only local state mutations.

No network requests.

## 14. Future integration architecture

Read `nextjs-bff.md`.

The real integration later should:
- Load community metadata and authorized channel tree efficiently.
- Reuse Identity ResolveBatch for authors/member profiles through Next.js BFF.
- Load message history separately from Messaging.
- Use Suspense for slow history/media.
- Revalidate permissions server-side.
- Avoid N+1 profile calls.
- Avoid requesting all channels when only one is required for a hot path.

Do not implement these fetches yet.

Do not allow a sample permission flag to become a production authorization shortcut.

## 15. Responsive experience

Desktop:
- Distinct global rail.
- Community tree.
- Main channel view.
- Optional contextual panel.

Tablet:
- Collapsible channel tree.
- Full usable channel area.

Mobile:
- Channel navigation in a Sheet/drawer.
- Full-width channel content.
- Clear channel switching.
- Accessible touch actions.
- No horizontal overflow.

Ensure channel names and message content remain readable.

## 16. Visual acceptance tests

Verify:
- Community overview.
- Different community themes.
- Tree expansion.
- Channel switching.
- Announcement presentation.
- Text-channel preview.
- Channel creation/editing.
- Category and channel reordering.
- Role-gated controls.
- Hidden private channels.
- Archived channel state.
- Mobile navigation.

Capture:
- Desktop community overview.
- Desktop text channel.
- Desktop announcement channel.
- Channel management view.
- Mobile community workspace.

Run lint, typecheck, build and available frontend tests.

## 17. Completion criteria

The Workspace must feel:
- Distinctively GLITCH.
- Rich and active.
- Organized.
- Comfortable for long sessions.
- Consistent with Community Service permissions.
- Ready for real API integration later.

Do not modify any backend services.

Do not fetch APIs.

Do not replace real Identity/Profile functionality.

Report final changes in Vietnamese.