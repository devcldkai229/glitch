# GLITCH — Design the Realtime Connection, Synchronization and Recovery UX

Act as a Senior Realtime Product UX Designer, Frontend Reliability Engineer, and Principal Next.js Engineer.

Your task is to design and implement the USER-FACING connection and synchronization states for GLITCH.

Read `event-backbone-plan.md`, `messaging-api-plan.md`, and `notification-api-plan.md`.

This is a frontend-only preview using deterministic local state.

Do not implement an event bus, network client, WebSocket, authentication ticket or backend API.

## 1. Understand the architecture

GLITCH uses separate delivery patterns:

- Durable messages are owned by Messaging and committed to PostgreSQL.
- Redis Pub/Sub supports best-effort realtime fan-out.
- SNS/SQS handles durable side effects such as notifications.
- Realtime Service owns WebSocket connections and subscriptions.
- A client reconnects and backfills missed messages using channel sequences.
- Notifications remain durable in their own inbox.
- Community Service is the authority for channel visibility and permissions.

The frontend must not visually imply guarantees stronger than the architecture provides.

For example, a WebSocket reconnect does not automatically prove that every missed message has been retrieved.

## 2. No unnecessary operations dashboard

Do NOT create a normal user page displaying:

- SNS topics.
- SQS queues.
- Redis keys.
- Outbox event IDs.
- Worker retry counts.
- DLQs.
- PostgreSQL transactions.

These are infrastructure implementation details.

GLITCH users care whether their conversations are available and synchronized.

Expose useful UX statuses, not the underlying event plumbing.

## 3. Connection state model

Implement a typed local state model:

- CONNECTED
- RECONNECTING
- CATCHING_UP
- OFFLINE
- SYNC_INTERRUPTED
- ACCESS_REVOKED

Map these into clear human-facing language.

Suggested labels:

CONNECTED:
No persistent banner required.

RECONNECTING:
**Reconnecting…**

CATCHING_UP:
**Catching up on messages…**

OFFLINE:
**You're offline. Your messages aren't being sent.**

SYNC_INTERRUPTED:
**Couldn't finish syncing. Try again.**

ACCESS_REVOKED:
**You no longer have access to this channel.**

Do not use a giant full-screen loading animation for ordinary reconnects.

## 4. Component design

Create reusable, lightweight components:

- ConnectionStatusIndicator.
- ReconnectBanner.
- OfflineDraftNotice.
- SyncProgressNotice.
- NewMessagesIndicator.
- AccessRevokedState.
- NotificationSyncIndicator.
- PreviewStateSwitcher, development-only.

Reuse existing App Shell, Messaging and Notification components.

Do not create a second global notification system for connection warnings.

## 5. Visual language

GLITCH should communicate connection state subtly.

Use:

- Compact status dots.
- Small understated banners.
- Clear typography.
- Soft transitions.
- Purposeful accent colors.

Connected:
No unnecessary green "Connected!" badge everywhere.

Reconnecting:
Subtle amber/neutral motion.

Catching up:
Small determinate progress only if progress can actually be measured; otherwise use an indeterminate indicator.

Offline:
Clear warning with preserved local draft.

Access revoked:
Neutral but unmistakable restricted state.

Avoid flashing red warnings, large glowing indicators or fake network speed meters.

## 6. Messaging recovery preview

Demonstrate the following local fixture scenarios:

### Scenario A — Normal conversation

Messages appear in stable sequence order.

No persistent connection banner.

### Scenario B — Temporary disconnect

A small reconnect banner appears.

Existing message history remains visible where authorized.

The user can retain an unsent draft.

The composer must not claim the message has been delivered.

### Scenario C — Catch-up after reconnect

The interface enters a catching-up state.

Missing message fixtures are reconciled into sequence order.

Duplicate message fixtures must not appear twice.

The "New messages" indicator updates coherently.

### Scenario D — Failed catch-up

Display a recoverable sync problem.

Provide a local preview Retry action.

Do not invent a successful backend backfill.

### Scenario E — Access revoked

The current channel becomes inaccessible in the sample permission state.

Remove unauthorized channel content from the visible protected view.

Show an appropriate unavailable state.

Do not rely only on a disabled composer while leaving restricted private content openly visible.

## 7. Notifications recovery preview

When the fixture simulates notification synchronization being unavailable:

- Keep the last known inbox presentation, where appropriate.
- Do not claim it is current.
- Show a subtle stale/sync status.
- Do not fabricate fresh mentions.
- Allow a local retry preview.
- Preserve read/dismiss state coherently in the preview.

Do not directly couple Notification Center availability to message sending.

The system's Notification worker may fail while Messaging continues functioning.

## 8. Event consistency demonstration

Create a local preview sequence illustrating:

- Out-of-order events.
- Duplicate message event.
- Missing message gap.
- Reconnect.
- History catch-up.
- Edited message with an older duplicate update.
- Deleted message tombstone.

Use the documented `channel_seq` and message revision concepts.

Demonstrate correct presentation ordering.

Do not make the UI responsible for implementing server-side sequence allocation.

Do not create fake transport guarantees.

## 9. Preview architecture

Use TypeScript fixtures and a small isolated local state controller.

No network calls.

No mock WebSocket server.

No browser authentication ticket exchange.

No real service connection.

A development-only preview control may switch between connection states.

Keep that control out of normal production-facing navigation.

Do not add runtime authentication bypasses.

## 10. Accessibility and motion

- Connection messages must be screen-reader accessible.
- Avoid repeated live-region announcements during frequent state changes.
- Respect reduced motion.
- Do not block keyboard navigation during reconnect.
- Preserve focus and scroll position where practical.
- Ensure banners do not obscure the message composer.
- Keep mobile alerts compact.

## 11. Scope restrictions

Do not modify:

- Go Realtime Service.
- Messaging Service.
- Notification Service.
- Community Service.
- Redis.
- SNS/SQS.
- LocalStack.
- Traefik.
- Cognito.
- Terraform.
- Database migrations.

Do not implement new realtime infrastructure.

Only implement reusable UI states and local visual demonstrations.

## 12. Acceptance tests

Verify:

1. All connection states render.
2. Offline draft is preserved.
3. No false message-delivered indication.
4. Catch-up merges fixtures in sequence order.
5. Duplicate fixture events do not duplicate UI items.
6. Deleted-message tombstones are preserved.
7. Access revoked hides restricted content.
8. Notification failure does not make chat appear unavailable.
9. Mobile status banners do not block controls.
10. No real network connection is initiated.

Run lint, typecheck, build and relevant tests.

Visually inspect actual desktop and mobile screens.

Report in Vietnamese:
- Components implemented.
- State model.
- Interaction scenarios.
- Accessibility decisions.
- Files modified.
- Tests performed.
- Remaining real transport integration requirements.

**Success means GLITCH feels trustworthy during connectivity problems, without exposing backend infrastructure or pretending a local preview is real realtime delivery.**