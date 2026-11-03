# GLITCH — Design & Implement a Premium Community Messaging Experience

You are a Principal Product Designer, Senior Social Product UI Designer, Creative Frontend Engineer, and Next.js Architect.

Your task is to design and implement the complete GLITCH Messaging user interface based on the project's actual Messaging API Plan and architecture documentation.

This is a HIGH-FIDELITY PRODUCT UI task, NOT a generic chat demo.

**Use local sample data only. No real API integration and no mock HTTP APIs.**

## 1. Mandatory repository and design audit

Before implementation:

1. Read `messaging-api-plan.md`.
2. Read `event-backbone-plan.md`.
3. Read the GLITCH architecture, feature specifications and database overview.
4. Inspect the existing Community UI, Home, App Shell, navigation, Identity/Profile UI and design tokens.
5. Inspect currently available frontend-design skills, especially `make-ui-not-ai` or the equivalent skill that rejects generic AI-generated interfaces.
6. Use the installed skill if available; report the actual skill used.
7. Inspect the current components and routes before creating new ones.

The current Messaging plan uses:

- Durable messages with channel sequencing.
- Message history and reconnect backfill.
- Replies and threads.
- Reactions and emoji counts.
- Pinned messages.
- Attachments.
- Read cursors and unread counts.
- Message editing, deletion and revisions.
- Community-based authorization.
- Realtime delivery through a separate Realtime service.

Do not invent a separate social post domain.

Do not implement backend code.

## 2. Product and visual direction

Creative concept:

**GLITCH / Conversations With Character**

This should feel like a living community workspace.

Combine:

- Clear structured navigation.
- Rich community personality.
- Beautiful avatars and role identities.
- Excellent conversation readability.
- Media-rich discussions.
- Expressive, tactile micro-interactions.
- A calm but sophisticated dark environment.

Take inspiration from the information richness of mature community platforms, but do not clone Discord's pixel-level layout.

Avoid:

- Generic AI chatbot bubbles.
- Huge left/right alternating chat bubbles for channels.
- Endless identical floating cards.
- Excessive glassmorphism.
- Random neon gradients.
- Tiny text and empty expanses.
- Landing-page effects inside everyday messaging.
- A large AI assistant panel.

GLITCH is human-centered and community-first.

## 3. Scope and pages

Implement these UI experiences:

A. Community Channel Workspace.
B. Main Channel Message Timeline.
C. Thread Conversation Panel.
D. Pinned Messages Panel.
E. Message Actions and Reactions.
F. Attachment Preview and Composer.
G. Message Edit/Delete and Revision Preview.
H. Unread and Read-State Presentation.
I. Channel/Thread Empty States.
J. Reconnect, Offline and Catch-up Preview States.

Use existing routing conventions, for example community/channel routes already defined in the repository.

Do not create conflicting route trees.

Direct Messages are not specified by the provided community-channel Messaging API catalog. Do not silently implement full DM behavior using channel endpoints. Reuse an existing DM UI if present; otherwise leave it as a separate integration item.

## 4. Desktop workspace composition

Create an immersive application layout with four conceptual layers.

### Far-left — Global navigation

Reuse the existing GLITCH App Shell.

Show existing community shortcuts and active navigation states.

Do not build another separate server rail.

### Community navigation sidebar

Width approximately 230–270px, adjustable to the existing design.

Display:

- Community cover/header.
- Community icon and identity.
- Member role/context.
- Channel categories.
- Text channels.
- Announcement channels where supported.
- Muted/unread indicators.
- Channel-specific unread counts.
- Selected channel state.
- Collapsible channel categories.
- Quick access to pinned activity where appropriate.

Use distinctive sample community imagery.

The Workshop, Pixel Arcade, Model Lab and Design Commons should have coherent visual identities.

The category and channel tree must feel like a real product, not a list of generic links.

### Main messaging viewport

This is the primary working area.

The message timeline should fill the available height, with its own controlled scroll container.

Display:

- Channel name and type.
- Channel topic.
- Channel-specific tools.
- Rich messages.
- Attachments.
- Reactions.
- Threads.
- Composer anchored at the bottom.

### Contextual panel

Open only when needed.

Use for:

- Thread.
- Pinned messages.
- Channel information.
- Member information if the current frontend supports it.

Avoid permanently occupying a large blank area.

The main conversation must retain comfortable reading width.

## 5. Channel Header

Include:

- Channel icon.
- Channel name.
- Short topic/description.
- Small divider or distinction between name and topic.
- Threads/pins controls when relevant.
- Search trigger if the existing application has one.
- More menu.

Use shadcn Tooltip, Dropdown Menu, Separator and Buttons where appropriate.

Keep the header compact and sticky.

Show a tasteful unread/new-message indicator when needed.

Never use a giant marketing banner in every channel header.

## 6. Main Message Timeline

Use realistic sample message content.

Include diverse message types:

1. Short casual chat.
2. Longer technical discussion.
3. Code snippet with syntax styling.
4. Image attachment.
5. Multiple-image attachment gallery.
6. File attachment card.
7. Reply referencing a previous message.
8. Message with mentions.
9. Message with several emoji reactions.
10. Edited message.
11. Deleted-message tombstone.
12. Announcement-style channel message.
13. Thread root with reply count.
14. Pinned message.

### Visual hierarchy

Each message should display relevant:

- Author avatar.
- Display name.
- Role-based accent color.
- Timestamp.
- Message content.
- Reply context.
- Attachments.
- Reactions.
- Edited/deleted state.
- Thread indicator.

Group adjacent messages by the same author when appropriate.

Do not repeat the avatar and full name unnecessarily for every consecutive message.

Use subtle hover backgrounds rather than heavy cards around every message.

A selected/hovered message may reveal a compact floating action toolbar.

### Rich content

Support readable sample representations of:

- Bold/italic text.
- Inline code.
- Code blocks.
- Links.
- Mentions.
- Emoji.
- Quoted replies.
- Image and document attachments.

Render content safely. Do not use unsafe raw HTML.

The user should recognize the difference between a message and a thread reply.

### Message tone

Use believable conversations involving developers, gamers, designers and AI enthusiasts.

No lorem ipsum.

No repeated marketing copy.

## 7. Composer — Core interaction

Build a polished bottom message composer.

Features:

- Multiline auto-resizing textarea.
- Enter to send in local preview mode.
- Shift+Enter for newline.
- Attach file control.
- Emoji picker.
- Mention autocomplete using local members.
- Reply context.
- Visible length guidance where needed.
- Disabled/readonly states.
- Escape to dismiss popovers or reply context.

Use a maximum of 4,000 characters for the demo validation, as defined in the Messaging plan.

### Local-only send behavior

The user can type and interact with the composer.

A sample message can be inserted into the current local preview timeline, but it must be explicitly understood as LOCAL PREVIEW CONTENT.

Do not pretend a message was committed to PostgreSQL.

Do not mark it as server-delivered.

Do not create artificial API delays.

Do not fabricate server acknowledgments or channel sequence numbers as if they were authoritative.

Use local temporary IDs and distinguish locally authored previews from server-backed messages.

Provide a safe reset/clear-preview action where useful.

## 8. Message action toolbar

On hover/focus, show a compact action toolbar.

Actions:

- Add reaction.
- Reply.
- Start/open thread.
- Copy message link in a preview-safe manner.
- Edit own message.
- Delete own message.
- Pin/unpin if permitted.
- More menu.

All controls must have meaningful local interactions.

Sample permission fixtures should drive which actions appear.

Do not show moderator-only actions to an ordinary member.

Do not treat frontend permission checks as real security.

### Editing

Allow editing local sample content in a controlled state.

Indicate `(edited)` after the local change.

Keep a small revision-history preview for moderator fixtures.

### Delete

Use a confirmation where appropriate.

Display a tombstone such as:

**This message was deleted.**

Preserve message position and sequence context in the visual model.

Do not remove the row and leave a confusing gap.

## 9. Reactions

Implement functional local reaction toggles.

Features:

- Existing emoji reaction pills.
- React/unreact.
- Active state for the current user.
- Count changes derived from local state.
- Small, tasteful feedback animation.
- Emoji picker.
- Reactor list popover/drawer.
- Distinct handling of reaction permission restrictions.

Follow the Messaging plan semantics:

- Idempotent addition/removal concept.
- Up to 20 distinct emojis per message for demo validation.
- Differentiate reaction summary from who reacted.

Do not display fabricated global engagement claims.

## 10. Thread panel

Create a beautiful thread experience.

When clicking a thread:

- Open a contextual side panel.
- Show the root message clearly.
- Show reply count.
- Show replies ordered consistently.
- Provide a thread reply composer.
- Allow local reply interactions.
- Display thread name and state.
- Support OPEN, LOCKED and ARCHIVED preview states.
- Show a disabled composer for locked/archived threads.
- Allow sample moderator actions where the user has permissions.

Do not turn a thread into a separate social post.

Replies belong to the parent channel's structured conversation model.

The UI should preserve the relationship between the root message and thread replies.

Ensure the panel is closable without losing channel scroll position.

## 11. Pinned Messages

Create a Pinned Messages panel or drawer.

Display:

- Pinned message preview.
- Original author.
- Pin timestamp.
- Attachment thumbnail where relevant.
- Source channel context.
- Jump-to-message action in the local fixture timeline.

Allow pin/unpin in local preview according to sample roles.

Support an empty state.

The plan caps pins at 50 per channel.

Do not show a public community feed here.

## 12. Attachments

Design meaningful attachment types:

- Single image.
- Multi-image gallery.
- PDF/document preview card.
- Text/code file.
- Generic download card.

Use verified local assets or locally generated sample illustrations.

No broken remote image URLs.

### Composer attachment handling

Allow selecting a local file and previewing it in the composer.

Use local browser object URLs and clean them up correctly.

Do not upload to S3.

Do not generate fake presigned URLs.

Do not claim malware scanning succeeded.

Support local validation such as file type, size and count, but clearly separate frontend validation from future server validation.

The future backend flow is upload intent → upload → complete → attach to message, according to the API plan.

For preview states, distinguish:

- Selected locally.
- Invalid file.
- Pending future upload.
- Attachment available in fixture data.
- Attachment unavailable or restricted.

Use a refined image lightbox.

## 13. Channel unread and navigation

Implement local unread presentation based on fixture read cursors.

Display:

- Unread channels.
- Small unread indicators.
- Approximate count labels.
- A "New messages" divider in the timeline.
- Jump to latest.
- Return to last read position.
- Scroll-to-bottom affordance.
- Pinned/date separators where relevant.

Important:

Messaging unread counts and Notification mention counts are different concepts.

Do not use a Notification count as the entire message unread count.

Never imply exact read receipts; the plan does not include per-user message read receipts.

## 14. Connection and recovery states

Design visible but subtle UI for:

- Connected.
- Reconnecting.
- Catching up.
- Offline.
- Synchronization interrupted.
- Access revoked.

Use LOCAL fixture toggles only.

Do not open a WebSocket.

Do not create an authentication ticket.

Do not simulate server-delivered message events.

When disconnected, the user may keep a local unsent draft, but the UI must not claim the draft was delivered.

Show a meaningful retry affordance in preview states.

## 15. Sample data structure

Use one central fixture graph with stable IDs:

- Users and public profiles.
- Communities.
- Channel categories.
- Channels.
- Membership roles and permission sets.
- Messages with channel_seq.
- Thread roots and replies.
- Attachments.
- Reactions.
- Pins.
- Read cursors.

Keep relationships internally consistent.

Do not make a message reference a channel or author absent from the fixtures.

Use discriminated unions where they improve type safety.

Keep frontend presentation DTOs close to the documented backend response shape, but do not introduce a runtime API client in this task.

## 16. Aceternity and shadcn suggestions

Investigate and selectively use:

- shadcn Scroll Area.
- shadcn Resizable.
- shadcn Tooltip.
- shadcn Popover.
- shadcn Dropdown Menu.
- shadcn Context Menu.
- shadcn Dialog and Sheet.
- shadcn Command for mentions.
- shadcn Avatar and Separator.

Aceternity may be used for:
- Subtle Animated Tabs.
- Carefully restrained hover effects.
- One tasteful media/detail reveal.

Do not add Card Spotlight, giant 3D cards or glow effects to every message.

Favor native-feeling interaction.

## 17. Accessibility and performance

Requirements:

- Keyboard-accessible menus and message actions.
- Visible focus states.
- Correct focus restoration for thread dialogs.
- Accessible emoji picker.
- Screen reader labels for reactions and unread counts.
- Proper scroll anchoring.
- No sudden jumping while appending messages.
- Efficient image sizing and lazy loading.
- Stable message keys.
- Memoization where useful.
- Avoid unnecessary global rerenders on typing.
- Mobile-specific navigation.

Build for 1440px, 1024px, tablet, 390px and 320px widths.

On mobile, channel sidebar and thread panel should become accessible drawers or views.

## 18. No fake APIs or backend modifications

STRICTLY FORBIDDEN:

- fetch.
- axios.
- TanStack Query requests.
- MSW.
- Local mock HTTP endpoints.
- Real WebSocket.
- Cognito calls.
- S3 uploads.
- Redis/SNS/SQS interaction.
- Go service changes.
- Database changes.
- Terraform changes.
- Fake protected-session bypasses.

Use local TypeScript fixtures and component state only.

Preserve existing Login, Onboarding, Home, Identity and Community functionality.

## 19. Verification

Use browser tools to inspect actual screens.

Required previews:

- Full messaging workspace.
- Image-rich channel.
- Announcement channel.
- Thread open.
- Pinned messages.
- Message hover toolbar.
- Reaction picker.
- Composer attachment preview.
- Deleted message.
- Reconnecting state.
- Mobile workspace.

Run lint, typecheck, build and relevant component tests.

Verify that UI controls work, and that sample interactions never imply actual persistence.

Deliver a short API integration map for future M1/M2/M3 work, but do not wire APIs now.

## FINAL ACCEPTANCE

The result must feel like a complete GLITCH community messaging environment.

It should be visually rich, highly functional, fast, readable and distinct from generic chat applications.

It must respect the Community authorization model and Messaging API concepts without pretending sample data is authoritative.

Do not consider the task complete after producing only one chat screen.

Report in Vietnamese:
- Pages/views built.
- Main visual decisions.
- Interactive components.
- Fixture models.
- Files changed.
- Screenshots inspected.
- Tests executed.
- Future API integration boundaries.