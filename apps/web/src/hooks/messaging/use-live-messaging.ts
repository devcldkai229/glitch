"use client";

import { useQuery } from "@tanstack/react-query";
import { useAppSession } from "@/hooks/use-app-session";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";

import { onCommunityOpened } from "@/lib/cosmetics/triggers";
import { isUnauthorized, messagingErrorText } from "@/lib/messaging/errors";
import { messagingApi } from "@/lib/messaging/live-client";
import { messagingQueryKeys } from "@/lib/messaging/query-keys";
import { useRealtimeChannel, useRealtimeRevoked, useRealtimeState } from "@/providers/realtime-provider";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

/**
 * Freshness comes from the Realtime socket: channel events invalidate these
 * queries (coalesced, see RealtimeProvider), so an idle channel makes no
 * requests. Only while the socket is down does a slow fallback poll run,
 * and only for a visible tab. Mutations reconcile immediately in the store.
 */
const FALLBACK_POLL_MS = 30_000;

function useTabVisible(): boolean {
  const [visible, setVisible] = useState(true);
  useEffect(() => {
    const sync = () => setVisible(document.visibilityState === "visible");
    sync();
    document.addEventListener("visibilitychange", sync);
    return () => document.removeEventListener("visibilitychange", sync);
  }, []);
  return visible;
}

/** A 401 from a query or a store command means the session is gone. */
function useRedirectOn401(error: unknown) {
  const router = useRouter();
  const expired = useCommunityWorkspaceStore((s) => s.authExpired);
  const gone = expired || isUnauthorized(error);
  useEffect(() => {
    if (gone) router.push("/login");
  }, [gone, router]);
}

/** Loads and keeps fresh one channel's newest page and pins (live mode only). */
export function useLiveChannel(communityId: string, channelId: string | undefined) {
  const enabled = Boolean(channelId);
  const live = useCommunityWorkspaceStore((s) => s.live);
  const { data: session } = useAppSession();
  const visible = useTabVisible();
  const rt = useRealtimeState();
  const poll = visible && rt !== "open" ? FALLBACK_POLL_MS : false;
  useRealtimeChannel(enabled ? communityId : undefined, enabled ? channelId : undefined);
  // Entrance effect (GL-ADR-034): asked once per community per tab session; the server dedups.
  useEffect(() => {
    if (communityId) onCommunityOpened(communityId);
  }, [communityId]);

  useEffect(() => {
    if (live && session?.userId) live.setActor(communityId, session.userId);
  }, [live, communityId, session?.userId]);

  const history = useQuery({
    queryKey: messagingQueryKeys.history(channelId ?? ""),
    queryFn: () => messagingApi.history(channelId!, { limit: 50 }),
    enabled,
    refetchInterval: poll,
    staleTime: 30_000,
    retry: 1,
  });
  const pins = useQuery({
    queryKey: messagingQueryKeys.pins(channelId ?? ""),
    queryFn: () => messagingApi.pins(channelId!),
    enabled,
    refetchInterval: poll,
    staleTime: 5 * 60_000,
    retry: 1,
  });

  // Real connection state drives the existing connection UI. Sends go over
  // HTTP, so only a browser that is offline blocks the composer; a socket
  // that is reconnecting does not.
  const setConnectionState = useCommunityWorkspaceStore((s) => s.setConnectionState);
  const [revokedChannel, setRevokedChannel] = useState<string | null>(null);
  const revoked = Boolean(channelId) && revokedChannel === channelId;
  useRealtimeRevoked(
    useCallback(
      (channels: string[], communities: string[]) => {
        if (channelId && (channels.includes(channelId) || communities.includes(communityId))) setRevokedChannel(channelId);
      },
      [channelId, communityId],
    ),
  );
  useEffect(() => {
    if (!enabled) return;
    setConnectionState(revoked ? "ACCESS_REVOKED" : rt === "offline" ? "OFFLINE" : "CONNECTED");
  }, [enabled, rt, revoked, setConnectionState]);

  useEffect(() => {
    if (live && channelId && history.data) live.applyHistory(communityId, channelId, history.data, false);
  }, [live, communityId, channelId, history.data]);
  useEffect(() => {
    if (live && channelId && pins.data) live.applyPins(communityId, channelId, pins.data);
  }, [live, communityId, channelId, pins.data]);
  useRedirectOn401(history.error ?? pins.error);

  return {
    enabled,
    realtime: rt,
    loading: enabled && history.isPending,
    error: history.error ? messagingErrorText(history.error) : null,
    retry: () => void history.refetch(),
  };
}

/** Keeps an open thread's replies fresh (live mode only). */
export function useLiveThread(communityId: string, rootMessageId: string | null) {
  const live = useCommunityWorkspaceStore((s) => s.live);
  const threadId = useCommunityWorkspaceStore((s) =>
    rootMessageId
      ? s.bundles[communityId]?.threads?.find((t) => t.rootMessageId === rootMessageId)?.id
      : undefined,
  );
  const visible = useTabVisible();
  const rt = useRealtimeState();
  const enabled = Boolean(threadId);
  const replies = useQuery({
    queryKey: messagingQueryKeys.thread(threadId ?? ""),
    queryFn: () => messagingApi.threadReplies(threadId!),
    enabled,
    refetchInterval: visible && rt !== "open" ? FALLBACK_POLL_MS : false,
    staleTime: 30_000,
    retry: 1,
  });
  useEffect(() => {
    if (live && replies.data) live.applyReplies(communityId, replies.data);
  }, [live, communityId, replies.data]);
  useRedirectOn401(replies.error);
  return {
    loading: enabled && replies.isPending,
    error: replies.error ? messagingErrorText(replies.error) : null,
  };
}
