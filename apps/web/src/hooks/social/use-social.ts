"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { toast } from "sonner";

import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { MessagingError } from "@/lib/messaging/errors";
import { socialApi, socialKeys, type FriendList } from "@/lib/social/client";
import { toFriend, type DMPageWire, type FriendPageWire, type FriendRelation } from "@/lib/social/types";

/**
 * Freshness: Identity friend events and DM message events arrive on the
 * user's realtime stream and invalidate these keys (RealtimeProvider), so
 * nothing polls. Lists are small (≤100 rows per page) and cached 60s.
 */

export function useFriends(status: FriendList, enabled = true) {
  return useQuery({
    queryKey: socialKeys.friends(status),
    queryFn: () => socialApi.friends(status),
    select: (p: FriendPageWire) => p.items.map(toFriend),
    enabled,
    staleTime: 60_000,
  });
}

export function useFriendSummary() {
  return useQuery({ queryKey: socialKeys.summary, queryFn: socialApi.summary, staleTime: 60_000, retry: 1 });
}

export function useFriendRelation(userId: string | null | undefined) {
  return useQuery({
    queryKey: socialKeys.relation(userId ?? ""),
    queryFn: () => socialApi.relation(userId!),
    enabled: Boolean(userId),
    staleTime: 30_000,
    retry: false,
  });
}

function refreshFriends(qc: QueryClient, userId: string) {
  void qc.invalidateQueries({ queryKey: ["social", "friends"] });
  void qc.invalidateQueries({ queryKey: socialKeys.summary });
  void qc.invalidateQueries({ queryKey: socialKeys.relation(userId) });
}

/** Optimistically drop a user from the cached lists (accept/decline/cancel/unfriend). */
function dropFromLists(qc: QueryClient, userId: string, lists: FriendList[]) {
  for (const l of lists) {
    qc.setQueryData<FriendPageWire>(socialKeys.friends(l), (p) => (p ? { ...p, items: p.items.filter((i) => i.user_id !== userId) } : p));
  }
}

function setRelation(qc: QueryClient, userId: string, relation: FriendRelation) {
  qc.setQueryData(socialKeys.relation(userId), (r: { relation: FriendRelation } | undefined) => (r ? { ...r, relation } : r));
}

function friendError(t: ReturnType<typeof useT>, err: unknown): string {
  const code = err instanceof BffError ? err.code : "";
  if (code === "friend_request_unavailable") return t("social.errUnavailable");
  if (code === "too_many_pending") return t("social.errTooMany");
  if (err instanceof BffError && err.status === 404) return t("social.errGone");
  return t("social.errGeneric");
}

/** Friend actions with instant UI: the cache changes first, the server confirms. */
export function useFriendActions() {
  const qc = useQueryClient();
  const t = useT();
  const request = useMutation({
    mutationFn: (userId: string) => socialApi.request(userId),
    onMutate: (userId) => setRelation(qc, userId, "OUTGOING"),
    onSuccess: (res, userId) => {
      setRelation(qc, userId, res.outcome === "ACCEPTED" || res.outcome === "ALREADY_FRIENDS" ? "FRIENDS" : "OUTGOING");
      toast.success(res.outcome === "ACCEPTED" ? t("social.nowFriends") : t("social.requestSent"));
    },
    onError: (err) => toast.error(friendError(t, err)),
    onSettled: (_r, _e, userId) => refreshFriends(qc, userId),
  });
  const accept = useMutation({
    mutationFn: (userId: string) => socialApi.accept(userId),
    onMutate: (userId) => {
      dropFromLists(qc, userId, ["incoming"]);
      setRelation(qc, userId, "FRIENDS");
    },
    onSuccess: () => toast.success(t("social.nowFriends")),
    onError: (err) => toast.error(friendError(t, err)),
    onSettled: (_r, _e, userId) => refreshFriends(qc, userId),
  });
  const remove = useMutation({
    mutationFn: (userId: string) => socialApi.remove(userId),
    onMutate: (userId) => {
      dropFromLists(qc, userId, ["accepted", "incoming", "outgoing"]);
      setRelation(qc, userId, "NONE");
    },
    onError: (err) => toast.error(friendError(t, err)),
    onSettled: (_r, _e, userId) => refreshFriends(qc, userId),
  });
  return { request, accept, remove };
}

export function useDMInbox() {
  return useInfiniteQuery({
    queryKey: socialKeys.dms,
    queryFn: ({ pageParam }) => socialApi.dms(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last: DMPageWire) => last.next_cursor,
    staleTime: 30_000,
  });
}

export function useDM(id: string | undefined) {
  return useQuery({
    queryKey: socialKeys.dm(id ?? ""),
    queryFn: () => socialApi.dm(id!),
    enabled: Boolean(id),
    staleTime: 30_000,
    retry: (n, err) => !(err instanceof MessagingError && err.status === 404) && n < 1,
  });
}

export function useDMUnread() {
  return useQuery({ queryKey: socialKeys.dmUnread, queryFn: socialApi.dmUnread, staleTime: 30_000, retry: 1 });
}

export function dmDeniedText(t: ReturnType<typeof useT>, reason: string | undefined): string | null {
  switch (reason) {
    case undefined:
    case "OK":
      return null;
    case "BLOCKING":
      return t("social.dmBlocking");
    case "DM_CLOSED":
      return t("social.dmClosed");
    default:
      return t("social.dmUnavailable");
  }
}

/** Opens (or creates) the DM with a user and navigates to it. */
export function useOpenDM() {
  const qc = useQueryClient();
  const router = useRouter();
  const t = useT();
  return useMutation({
    mutationFn: (userId: string) => socialApi.openDM(userId),
    onSuccess: (dm) => {
      qc.setQueryData(socialKeys.dm(dm.id), dm);
      void qc.invalidateQueries({ queryKey: socialKeys.dms });
      router.push(`/app/messages/${dm.id}`);
    },
    onError: (err) => {
      const code = err instanceof MessagingError ? err.code : "";
      toast.error(dmDeniedText(t, code.startsWith("DM_") ? code.slice(3) : "UNAVAILABLE") ?? t("social.errGeneric"));
    },
  });
}
