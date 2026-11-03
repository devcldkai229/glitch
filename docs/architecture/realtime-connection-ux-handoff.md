# Realtime Connection UX — Handoff (promptui4)

Fixture-only connection / sync / recovery chrome. Không WebSocket, ticket, SNS/SQS, hoặc HTTP Realtime.

## 1. Components

`apps/web/src/components/realtime/`:

- `ConnectionStatusIndicator` — chấm trạng thái (CONNECTED = ẩn)
- `ReconnectBanner` — banner + Retry
- `SyncProgressNotice` — CATCHING_UP indeterminate
- `OfflineDraftNotice` — composer; draft giữ, không claim delivered
- `AccessRevokedState` — ẩn nội dung kênh khi ACCESS_REVOKED
- `NewMessagesIndicator` — jump / last-read shell
- `NotificationSyncIndicator` — inbox stale + Retry
- `PreviewStateSwitcher` — Dev Lab chips
- `ConnectionLab` — `/ui-preview/connection-lab`

## 2. State model

**Messaging** (6): `CONNECTED | RECONNECTING | CATCHING_UP | OFFLINE | SYNC_INTERRUPTED | ACCESS_REVOKED` — `lib/community/messaging-connection.ts`, store `community-workspace-store`.

**Notifications** (3, độc lập): `CONNECTED | RECONNECTING | OFFLINE` — `notification-preview-store`.

Copy §3: “You're offline…”, “Couldn't finish syncing…”, “You no longer have access…”.

## 3. Scenarios

| Scenario | Hành vi local |
|---|---|
| A | CONNECTED — không banner |
| B | OFFLINE/RECONNECTING — draft giữ; send blocked, không FAILED row |
| C | CATCHING_UP / Run catch-up — merge theo `seq`, dedupe |
| D | SYNC_INTERRUPTED + Retry → CONNECTED |
| E | ACCESS_REVOKED — `AccessRevokedState` thay message list |
| §8 | `buildEventConsistencyDemo` — OOO, dup seq, gap, stale edit, tombstone |

## 4. A11y

`role="status"` + `aria-live="polite"` trên banner; không spam live region khi CONNECTED; `motion-safe` / `motion-reduce`; banner không full-screen.

## 5. Files chính

- `components/realtime/*`, `channel-viewport.tsx`, `channel-header.tsx`, `message-composer.tsx`
- `notification-center.tsx`, `notification-lab.tsx`
- `lib/community/connection-catchup.ts` (+ test), `messaging-connection.ts`, `message-layout.ts` (sort by seq)
- `stores/community-workspace-store.ts` (`runCatchUpDemo`, `runEventConsistencyDemo`)
- `app/ui-preview/connection-lab/page.tsx`
- `current-repository-map.md` §5b

## 6. Tests / verify

- `nx run web:lint|typecheck|build` — pass
- Unit: `messaging-connection`, `connection-catchup`, `message-layout`
- Cognito / Realtime WS / Messaging HTTP — **không chạy**

## 7. Future transport (không wire)

Reconnect + ticket; subscribe channel; backfill by `channel_seq`; client dedupe `(channel_id, seq)`; Notification inbox sync riêng khỏi Messaging send path.
