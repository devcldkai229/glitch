"use client";

import { useQueryClient, type QueryClient, type QueryKey } from "@tanstack/react-query";
import { getSession } from "next-auth/react";
import { useAppSession } from "@/hooks/use-app-session";
import { useRouter } from "next/navigation";
import { createContext, useContext, useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { toast } from "sonner";

import { tNow } from "@/i18n/now";

import { bffKeys } from "@/lib/bff/query-keys";
import { messagingQueryKeys } from "@/lib/messaging/query-keys";
import { RealtimeConnection, type ConnectionState } from "@/lib/realtime/connection";
import { invalidationKey, routeEvent, routeResync, type EventData, type Invalidation } from "@/lib/realtime/routing";
import { useFxStore } from "@/lib/cosmetics/triggers";
import type { Trigger } from "@/lib/cosmetics/types";
import { onRosterEvent } from "@/lib/voice/controller";
import { QA_SUGGESTION_EVENT } from "@/lib/qa/api";
import type { VoiceParticipantWire } from "@/lib/voice/roster";
import { useTypingStore } from "@/stores/typing-store";
import { useVoiceStore } from "@/stores/voice-store";

type RevokedListener = (channelIds: string[], communityIds: string[]) => void;

type Ctx = {
  connection: RealtimeConnection | null;
  onRevoked: (l: RevokedListener) => () => void;
};

const RealtimeContext = createContext<Ctx>({ connection: null, onRevoked: () => () => {} });

/** Coalescing window: one refetch per query per burst of events. */
const COALESCE_MS = 250;

function keysFor(i: Invalidation): QueryKey[] {
  switch (i.kind) {
    case "history":
      return [messagingQueryKeys.history(i.channelId)];
    case "pins":
      return [messagingQueryKeys.pins(i.channelId)];
    case "thread":
      return [messagingQueryKeys.thread(i.threadId)];
    case "threads":
      return [["messaging", "threads", i.channelId]];
    case "readStates":
      return [["messaging", "read-states"]];
    case "shell":
      return [bffKeys.shell];
    case "notifications":
      return [["notification"]];
    case "workspace":
      // Hydrate is keyed by slug or id; refresh whichever is mounted.
      return [["community", "workspace"]];
    case "members":
      return [["community", "members"], ["community", "members-bff"]];
    case "friends":
      return [["social", "friends"], ["social", "friends-summary"], ["social", "relation"]];
    case "dms":
      return [["social", "dms"], ["social", "dm-unread"], ["social", "dm"]];
  }
}

function makeScheduler(qc: QueryClient) {
  const pending = new Map<string, Invalidation>();
  let timer: ReturnType<typeof setTimeout> | null = null;
  const flush = () => {
    timer = null;
    const work = [...pending.values()];
    pending.clear();
    for (const i of work) for (const queryKey of keysFor(i)) void qc.invalidateQueries({ queryKey });
  };
  return (items: Invalidation[]) => {
    for (const i of items) pending.set(invalidationKey(i), i);
    if (items.length > 0 && !timer) timer = setTimeout(flush, COALESCE_MS);
  };
}

/**
 * A message in the voice channel you are in, while you are on another page:
 * a small toast with a link back (client navigation, so the call stays up).
 * On the channel page itself the viewport shows its own toast / badge.
 */
function voiceChatToast(channelId: string, authorId: string) {
  const v = useVoiceStore.getState();
  const target = v.target;
  if (!target || target.channelId !== channelId || v.status === "idle" || authorId === v.selfId) return;
  const href = `/app/communities/${target.communitySlug}/channels/${target.channelId}`;
  if (typeof window !== "undefined" && window.location.pathname === href) return;
  const name = v.profiles[authorId]?.displayName;
  const title = name
    ? tNow("voice.chatToast.title", { name, channel: target.channelName })
    : tNow("voice.chatToast.titleNoName", { channel: target.channelName });
  toast(title, {
    id: `voice-chat-off-${channelId}`, // one toast per channel, updated by bursts
    description: tNow("voice.chatToast.offPage"),
    action: {
      label: tNow("voice.chatToast.open"),
      onClick: () => window.dispatchEvent(new CustomEvent("glitch:navigate", { detail: href })),
    },
  });
}

/**
 * Owns the tab's Realtime connection while a session exists. Events become
 * coalesced query invalidations (active queries refetch once per burst);
 * idle pages make no requests at all.
 */
export function RealtimeProvider({ children }: { children: React.ReactNode }) {
  const qc = useQueryClient();
  const router = useRouter();
  // Toast actions created outside React navigate through this event.
  useEffect(() => {
    const onNav = (e: Event) => {
      const href = (e as CustomEvent<string>).detail;
      if (typeof href === "string" && href.startsWith("/app/")) router.push(href);
    };
    window.addEventListener("glitch:navigate", onNav);
    return () => window.removeEventListener("glitch:navigate", onNav);
  }, [router]);
  const { status } = useAppSession();
  const [revokedListeners] = useState(() => new Set<RevokedListener>());
  // Built (not started) during render when a session exists; the effect
  // only starts and stops it, so no state is set from an effect.
  const connection = useMemo(() => {
    if (status !== "authenticated") return null;
    const schedule = makeScheduler(qc);
    const conn: RealtimeConnection = new RealtimeConnection({
      refreshSession: () => getSession(),
      defaultUrl: process.env.NEXT_PUBLIC_REALTIME_WS_URL,
      onFrame: (f) => {
        if (f.op === "ev" && f.d) {
          const ev = f.d as EventData;
          const p = (ev.payload ?? {}) as { user_id?: string; author_id?: string };
          if (ev.type === "typing") {
            if (ev.channel_id && p.user_id) useTypingStore.getState().add(ev.channel_id, p.user_id);
            return; // ephemeral: no cache work
          }
          if (ev.type === "cosmetic.trigger") {
            useFxStore.getState().push(ev.payload as Trigger);
            return; // ephemeral effect playback (GL-ADR-034)
          }
          if (ev.type === "voice.state") {
            const v = ev.payload as VoiceParticipantWire | undefined;
            if (ev.channel_id && v?.user_id) {
              useVoiceStore.getState().applyRosterEvent(ev.channel_id, v);
              onRosterEvent(ev.channel_id, v);
            }
            return; // ephemeral roster delta (GL-ADR-032)
          }
          if (ev.type === "qa.suggestion") {
            // Private card for the asker (AI-3); the message list renders it.
            window.dispatchEvent(new CustomEvent(QA_SUGGESTION_EVENT, { detail: { channelId: ev.channel_id, ...(ev.payload ?? {}) } }));
            return;
          }
          if (ev.type === "message.created" && ev.channel_id && p.author_id) {
            useTypingStore.getState().clear(ev.channel_id, p.author_id);
            voiceChatToast(ev.channel_id, p.author_id);
          }
          schedule(routeEvent(ev));
        }
        else if (f.op === "resync" && f.d) schedule(routeResync(f.d as Record<string, unknown>));
        else if (f.op === "revoked" && f.d) {
          const d = f.d as { channel_ids?: string[]; community_ids?: string[] };
          conn.forget(d.channel_ids ?? [], d.community_ids ?? []);
          revokedListeners.forEach((l) => l(d.channel_ids ?? [], d.community_ids ?? []));
          schedule([{ kind: "shell" }]);
        }
      },
    });
    return conn;
  }, [status, qc, revokedListeners]);

  useEffect(() => {
    if (!connection) return;
    connection.start();
    return () => connection.stop();
  }, [connection]);

  const value = useMemo<Ctx>(
    () => ({
      connection,
      onRevoked: (l) => {
        revokedListeners.add(l);
        return () => revokedListeners.delete(l);
      },
    }),
    [connection, revokedListeners],
  );
  return <RealtimeContext.Provider value={value}>{children}</RealtimeContext.Provider>;
}

const noopSubscribe = () => () => {};

/** Live connection state ("idle" when signed out or not started). */
export function useRealtimeState(): ConnectionState {
  const { connection } = useContext(RealtimeContext);
  return useSyncExternalStore(
    connection ? (cb) => connection.onState(() => cb()) : noopSubscribe,
    () => connection?.current ?? "idle",
    () => "idle",
  );
}

/** Follows a channel (and its community) while mounted. */
export function useRealtimeChannel(communityId: string | undefined, channelId: string | undefined) {
  const { connection } = useContext(RealtimeContext);
  useEffect(() => {
    if (!connection || !communityId) return;
    return connection.followCommunity(communityId);
  }, [connection, communityId]);
  useEffect(() => {
    if (!connection || !channelId) return;
    return connection.followChannel(channelId);
  }, [connection, channelId]);
}

/** Called when the server revokes a subscription (kick, role change). */
export function useRealtimeRevoked(listener: RevokedListener) {
  const { onRevoked } = useContext(RealtimeContext);
  useEffect(() => onRevoked(listener), [onRevoked, listener]);
}

/** Returns a function that announces typing in a channel (no-op when offline). */
export function useTypingNotifier(): (channelId: string) => void {
  const { connection } = useContext(RealtimeContext);
  return useMemo(() => (channelId: string) => connection?.typing(channelId), [connection]);
}

/**
 * Follows several channels while mounted (voice rosters in the sidebar).
 * `key` is a stable join of the ids so the effect only re-runs on change.
 */
export function useRealtimeFollow(channelIds: string[]) {
  const { connection } = useContext(RealtimeContext);
  const key = channelIds.join(",");
  useEffect(() => {
    if (!connection || !key) return;
    const offs = key.split(",").map((id) => connection.followChannel(id));
    return () => offs.forEach((off) => off());
  }, [connection, key]);
}
