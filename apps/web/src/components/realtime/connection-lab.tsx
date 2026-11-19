"use client";

import Link from "next/link";

import { PreviewStateSwitcher } from "@/components/realtime/preview-state-switcher";
import { NotificationSyncIndicator } from "@/components/realtime/notification-sync-indicator";
import { ReconnectBanner } from "@/components/realtime/reconnect-banner";
import { SyncProgressNotice } from "@/components/realtime/sync-progress-notice";
import { AccessRevokedState } from "@/components/realtime/access-revoked-state";
import { ConnectionStatusIndicator } from "@/components/realtime/connection-status-indicator";
import { Button, buttonVariants } from "@/components/ui/button";
import { MESSAGING_CONNECTION_STATES } from "@/lib/community/messaging-connection";
import type { NotificationConnectionState } from "@/data/notification/types";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useNotificationPreviewStore } from "@/stores/notification-preview-store";

const NOTIF_STATES: NotificationConnectionState[] = [
  "CONNECTED",
  "RECONNECTING",
  "OFFLINE",
];

const DEMO_COMMUNITY = "cw-signal-lab";
const DEMO_CHANNEL = "ch-sl-general";

/** DEV-only dual-store connection playground — no app nav link. */
export function ConnectionLab() {
  const msgState = useCommunityWorkspaceStore((s) => s.connectionState);
  const setMsgState = useCommunityWorkspaceStore((s) => s.setConnectionState);
  const runCatchUp = useCommunityWorkspaceStore((s) => s.runCatchUpDemo);
  const runConsistency = useCommunityWorkspaceStore(
    (s) => s.runEventConsistencyDemo,
  );
  const msgNotice = useCommunityWorkspaceStore((s) => s.lastNotice);
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);

  const notifState = useNotificationPreviewStore((s) => s.connectionState);
  const setNotifState = useNotificationPreviewStore(
    (s) => s.setConnectionState,
  );

  return (
    <div className="mx-auto max-w-3xl space-y-8 px-4 py-10">
      <header className="space-y-2">
        <p className="text-[11px] tracking-[0.14em] text-glitch-muted uppercase">
          Connection Lab · local preview
        </p>
        <h1 className="font-display text-3xl font-semibold text-glitch-text">
          Realtime chrome without a transport
        </h1>
        <p className="max-w-xl text-sm text-glitch-muted">
          Messaging and Notification connection states are independent stores.
          No WebSocket, tickets, or fake delivery claims. Open a channel
          viewport for full Scenario A–E.
        </p>
        <div className="flex flex-wrap gap-2 pt-2">
          <Link
            href="/app/communities/signal-lab/channels/ch-sl-general"
            className={cn(buttonVariants({ size: "sm" }), "h-8")}
          >
            Open Signal Lab #general
          </Link>
          <Link
            href="/app/notifications"
            className={cn(
              buttonVariants({ variant: "outline", size: "sm" }),
              "h-8",
            )}
          >
            Notification center
          </Link>
        </div>
      </header>

      <section className="space-y-3 rounded-2xl border border-glitch-border/70 bg-glitch-surface p-5">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="font-display text-lg text-glitch-text">Messaging</h2>
          <ConnectionStatusIndicator state={msgState} />
        </div>
        <PreviewStateSwitcher
          label="Messaging Dev Lab"
          states={MESSAGING_CONNECTION_STATES}
          value={msgState}
          onChange={(s) => {
            ensureBundle(DEMO_COMMUNITY);
            if (s === "CATCHING_UP") {
              runCatchUp(DEMO_COMMUNITY, DEMO_CHANNEL);
            } else {
              setMsgState(s);
            }
          }}
        />
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 text-[11px]"
            onClick={() => {
              ensureBundle(DEMO_COMMUNITY);
              runCatchUp(DEMO_COMMUNITY, DEMO_CHANNEL);
            }}
          >
            Run catch-up
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 text-[11px]"
            onClick={() => {
              ensureBundle(DEMO_COMMUNITY);
              runConsistency(DEMO_COMMUNITY, DEMO_CHANNEL);
            }}
          >
            §8 event consistency
          </Button>
        </div>
        <ReconnectBanner
          state={msgState}
          onRetry={() => setMsgState("CONNECTED")}
        />
        <SyncProgressNotice state={msgState} />
        {msgState === "ACCESS_REVOKED" ? (
          <AccessRevokedState channelName="general" className="min-h-[12rem] py-10" />
        ) : null}
        {msgNotice ? (
          <p className="text-[11px] text-glitch-muted" role="status">
            {msgNotice}
          </p>
        ) : null}
      </section>

      <section className="space-y-3 rounded-2xl border border-glitch-border/70 bg-glitch-surface p-5">
        <h2 className="font-display text-lg text-glitch-text">Notifications</h2>
        <p className="text-xs text-glitch-muted">
          Independent of messaging — worker can be offline while chat stays
          CONNECTED.
        </p>
        <PreviewStateSwitcher
          label="Notification Dev Lab"
          states={NOTIF_STATES}
          value={notifState}
          onChange={setNotifState}
        />
        <NotificationSyncIndicator
          state={notifState}
          onRetry={() => setNotifState("CONNECTED")}
        />
        <p className="text-[11px] text-glitch-muted">
          Messaging: <strong className="text-glitch-text">{msgState}</strong>
          {" · "}
          Notifications:{" "}
          <strong className="text-glitch-text">{notifState}</strong>
        </p>
      </section>
    </div>
  );
}
