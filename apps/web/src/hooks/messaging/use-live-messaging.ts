"use client";

import { useQuery } from "@tanstack/react-query";
import { useSession } from "next-auth/react";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { isUnauthorized, messagingErrorText } from "@/lib/messaging/errors";
import { messagingApi } from "@/lib/messaging/live-client";
import { isMessagingLive } from "@/lib/messaging/messaging-data-source";
import { messagingQueryKeys } from "@/lib/messaging/query-keys";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

/**
 * No realtime WebSocket on the web yet: the newest page is re-read every 4s
 * while the tab is visible (edits, deletes and reactions on recent messages
 * arrive the same way), and mutations reconcile immediately in the store.
 */
const POLL_MS = 4_000;
const PINS_POLL_MS = 30_000;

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
  const enabled = isMessagingLive() && Boolean(channelId);
  const live = useCommunityWorkspaceStore((s) => s.live);
  const { data: session } = useSession();
  const visible = useTabVisible();

  useEffect(() => {
    if (live && session?.userId) live.setActor(communityId, session.userId);
  }, [live, communityId, session?.userId]);

  const history = useQuery({
    queryKey: messagingQueryKeys.history(channelId ?? ""),
    queryFn: () => messagingApi.history(channelId!, { limit: 50 }),
    enabled,
    refetchInterval: visible ? POLL_MS : false,
    staleTime: 0,
    retry: 1,
  });
  const pins = useQuery({
    queryKey: messagingQueryKeys.pins(channelId ?? ""),
    queryFn: () => messagingApi.pins(channelId!),
    enabled,
    refetchInterval: visible ? PINS_POLL_MS : false,
    retry: 1,
  });

  useEffect(() => {
    if (live && channelId && history.data) live.applyHistory(communityId, channelId, history.data, false);
  }, [live, communityId, channelId, history.data]);
  useEffect(() => {
    if (live && channelId && pins.data) live.applyPins(communityId, channelId, pins.data);
  }, [live, communityId, channelId, pins.data]);
  useRedirectOn401(history.error ?? pins.error);

  return {
    enabled,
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
  const enabled = isMessagingLive() && Boolean(threadId);
  const replies = useQuery({
    queryKey: messagingQueryKeys.thread(threadId ?? ""),
    queryFn: () => messagingApi.threadReplies(threadId!),
    enabled,
    refetchInterval: visible ? POLL_MS : false,
    staleTime: 0,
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
