# GLITCH — Design & Implement a Premium Notification Center and Notification Preferences Experience

Act as a Principal Product Designer, Senior Social UX Designer and Senior Next.js Frontend Engineer.

Implement the complete GLITCH Notification user interface using deterministic local sample data only.

Read the supplied `notification-api-plan.md` and `event-backbone-plan.md` before implementation.

This is a production-quality visual and interaction design task, not a backend integration task.

## 1. Product direction

Creative concept:

**GLITCH / Stay in the Loop**

Notifications help users stay connected to people, conversations and communities that matter to them.

The experience should feel:

- Personal.
- Contextual.
- Calm.
- Social.
- Clear.
- Premium.
- Easy to scan.

Avoid generic admin notification dashboards, huge data tables, excessive bell illustrations and meaningless badges.

Do not copy Facebook's notification panel pixel-for-pixel.

Use GLITCH's existing dark-first design system, community-specific visual identities, typography and App Shell.

Read the installed `make-ui-not-ai` or equivalent frontend design skill and apply it.

## 2. Scope and pages

Implement these screens:

1. Global Notification Center.
2. Compact Notification Bell Popover.
3. Notification Details / Activity Preview.
4. Global Notification Preferences.
5. Community Notification Overrides.
6. Channel Notification Overrides.
7. Empty, unread, muted, restricted and disconnected states.

Follow current Next.js routing conventions.

Prefer a dedicated Notifications page and a compact shared notification popover accessible from the navigation.

Do not implement an unrelated moderation dashboard.

## 3. Notification Center layout

Create a sophisticated content-focused inbox.

### Header

Title:
**Your activity**

Subtitle:
**The conversations and updates that matter to you.**

Actions:
- Mark all as read.
- Notification settings.
- Optional lightweight filter controls.

### Inbox navigation

Primary tabs:
- All
- Unread

Optional compact filters:
- Mentions
- Replies
- Community updates

Any additional filters are frontend presentation filters over the documented notification types. Do not imply they are separate backend contracts unless actually defined.

### Activity timeline

Group items by date:

- Today.
- Yesterday.
- Earlier.

Use clean vertical rhythm and restrained visual separators.

Each notification should have:

- Actor avatar or community icon.
- Community identity.
- Clear action statement.
- Source channel/context.
- Short content preview.
- Relative timestamp.
- Unread state.
- Appropriate action/target affordance.

Do not wrap each notification in a giant elevated card.

Use a polished list-based layout with occasional richer preview cards for meaningful announcements.

## 4. Notification types and sample content

Create realistic fixtures covering the actual planned types.

### Mention

**Maya mentioned you in #build-in-public**

Show the short allowed preview.

### Reply

**Noah replied to your message in #game-room**

Show the reply excerpt.

### Thread activity

**New replies in your discussion**

Show thread title/context and participant avatars.

Do not invent a full independent follower-feed system.

### Community system notification

Examples:
- Join request approved.
- Ownership transfer requested.
- Member removed/banned notification where appropriate.
- Subscription renewal/grace warning, if represented as planned N2.

Use visually distinct but understated SYSTEM styling.

### Important notification rules

- Do not generate separate personal inbox notifications for `@everyone` as though the plan mandates them.
- Role mention behavior must reflect the plan's bounded fan-out concept.
- Distinguish message unread counts from notification mention/reply counts.
- Do not show private message text in a notification that the demo user's permissions do not permit.
- Never invent global trending notification types.

## 5. Bell popover

Build a highly polished compact popover.

Requirements:

- Bell icon with capped unread badge, e.g. `99+`.
- Latest 4–6 notifications.
- Compact sender/community identity.
- Unread dots.
- Mark individual notification as read.
- Open Notification Center action.
- Notification Settings shortcut.
- Empty inbox presentation.

Use shadcn Popover, Scroll Area, Tooltip and Avatar.

A subtle notification-enter animation is welcome.

Avoid constantly pulsing or ringing bells.

Do not render a giant second dashboard inside the popover.

The popover should work with keyboard and touch.

## 6. Notification detail and click-through

When a user clicks a notification, demonstrate its destination in local preview mode.

Examples:

- Mention → original message context.
- Reply → thread preview.
- System alert → related community detail.

Use a preview drawer when the real target page is not available.

Important:

The actual backend contract requires a target lookup and ACL revalidation.

In this frontend-only task, use a clearly defined local permission fixture.

Show appropriate restricted states:

**This conversation is no longer available to you.**

Do not reveal private content after the fixture simulates membership loss.

Do not treat local ACL filtering as real backend authorization.

Never show a successful deep link to a nonexistent protected destination.

## 7. Reading and dismissing notifications

Implement local interactions for:

- Mark one as read.
- Mark all as read.
- Mark all as read within a community.
- Mark relevant channel notifications as read.
- Filter unread.
- Dismiss a notification where N2 functionality is represented.
- Restore initial fixture state for preview.

Use stable IDs and local React state.

Unread counts must derive from actual local notification states.

Do not hardcode badge counts independently from the notifications array.

Dismiss is different from mark-read.

Do not pretend read state is synchronized across devices.

No network requests.

## 8. Notification Settings design

This must be a sophisticated member-facing settings experience, not an admin form.

Heading:

**Stay connected, on your terms.**

Supporting line:

**Choose what reaches you and when.**

Build three scopes:

### Global

Default notification behavior for the account.

Include:
- In-app notifications.
- Email notifications.
- Mentions only.
- Quiet hours.
- Digest mode where planned.

### Community

Show a list of joined communities with icons and their notification behavior.

Allow:
- Inherit global settings.
- Customize this community.
- Mute community until a chosen time.
- Mentions-only behavior.
- In-app/email settings.

### Channel

When a community is selected, show its accessible channels.

Allow:
- Inherit community settings.
- Customize this channel.
- Mute channel.
- Mention preferences.
- Remove override.

## 9. Critical inheritance behavior

The backend plan defines precedence:

**CHANNEL > COMMUNITY > GLOBAL**

The UI must make this understandable.

For each setting, distinguish:

- Inherited value.
- Explicit override.
- Effective value.

Examples:

**Inherited from Global**

**Customized for Pixel Arcade**

**Muted until tomorrow**

Removing an override must return the setting to its parent scope, not reset it to an unrelated default.

Build a small visually elegant "Effective notifications" summary.

Demonstrate the behavior with local fixture state.

### Defaults

The plan's starting point is:

- In-app enabled.
- Email disabled unless configured.

Do not create a second conflicting preference system owned by Identity.

Identity has broader account preferences; Notification owns scoped delivery preferences.

Reuse the current Settings design conventions.

## 10. Quiet hours and digest

Quiet hours and digest modes are planned capabilities.

Provide a polished, clearly labeled frontend preview for these states.

Use:
- Time selectors.
- Timezone display.
- Quiet hours range.
- Digest selection.

Do not actually schedule notifications.

Do not claim email is sent.

Do not silently implement browser Notification permissions or Push API in this task.

N3 external email/web push capabilities must remain clearly distinguished from N1 in-app notifications.

## 11. Visual design

Use a compact and rich visual language.

Examples:

- Violet accents for Pixel Arcade.
- Teal accents for Model Lab.
- Steel blue for The Workshop.
- Warm coral for Design Commons.

Make notification priority readable through:

- Typography.
- Avatar identity.
- Community icon.
- Small colored context marker.
- Unread dot.
- Contextual preview.

Avoid full-width bright-colored notification blocks.

Avoid blue glow effects behind the entire page.

The content should be the center of attention.

### Suggested components

Use shadcn:
- Tabs.
- Popover.
- Scroll Area.
- Dropdown Menu.
- Switch.
- Select.
- Radio Group.
- Dialog.
- Sheet.
- Tooltip.
- Separator.

Optional Aceternity:
- Subtle animated tabs.
- Restrained hover treatment for selected community settings.

Do not use large 3D effects or cinematic backgrounds on this daily-use inbox.

## 12. Local fixture design

Create a typed dataset for:

- Current user.
- Communities.
- Channels.
- Notification events.
- Notification target permissions.
- Global preferences.
- Community overrides.
- Channel overrides.
- Read/dismissed state.

Include meaningful sample states:

- Zero unread.
- Several mentions.
- Several replies.
- System notification.
- Community muted.
- Channel override.
- Restricted target.
- Expired/unavailable target.
- Many notifications for scrolling/pagination preview.

Notification previews should reference real IDs in the shared frontend fixture graph.

Do not duplicate inconsistent users or communities across the GLITCH modules.

## 13. Edge states and trust

Implement UI previews for:

- No notifications.
- All caught up.
- No unread notifications.
- Notification dismissed.
- Channel muted.
- Community muted.
- Restricted destination.
- Deleted source message.
- Reconnecting/offline.
- Retention-expired notification.

Do not display misleading `DELIVERED` badges for in-app notifications; the plan intentionally uses durable inbox state and read timestamps.

Do not show a notification being retried from SQS in a member-facing UI.

## 14. Responsive behavior

Desktop:
- Comfortable inbox width.
- Compact filter rail or toolbar.
- Preferences layout with community selector and detail panel.

Tablet:
- Condensed layout.
- Settings panes can stack.

Mobile:
- Full-width inbox.
- Bottom sheet for filters.
- Accessible preference controls.
- No horizontal overflow.
- Good touch targets.

## 15. Strict frontend-only requirements

Do not implement:
- Real Notification APIs.
- Mock HTTP endpoints.
- WebSocket.
- SQS consumers.
- Redis subscriptions.
- Email sending.
- Browser push subscriptions.
- Backend permissions.
- Database migrations.
- Cognito changes.

Only local fixtures and UI state.

Keep future API integration points documented, not connected.

## 16. Verification

Test:

- Bell badge accuracy.
- All/unread tabs.
- Mark one/read all.
- Dismiss behavior.
- Restricted click-through.
- Preference inheritance.
- Override creation and removal.
- Muted states.
- Quiet hours preview.
- Mobile popover.
- Keyboard and screen reader interactions.

Run frontend lint, typecheck, build and existing relevant tests.

Visually inspect desktop and mobile screenshots.

Final output in Vietnamese must include the implemented pages, UI decisions, fixture data, interaction behavior, files changed and future API mapping.

**Success means the GLITCH Notification Center feels like a thoughtful, community-centered activity experience, not a generic bell icon connected to a table of alerts.**