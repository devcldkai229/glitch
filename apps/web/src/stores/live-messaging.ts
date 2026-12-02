"use client";

/**
 * Live Messaging commands behind the workspace store (DIP): the store keeps its
 * action signatures; in live mode each action runs here instead of the
 * in-memory preview mutations. Pattern: optimistic local change → BFF call →
 * reconcile with the server row, or roll back and surface one error text.
 * Server data (pages, threads, pins) is merged with the pure live-mappers.
 */

import type {
  CommunityWorkspaceBundle,
  SampleMessage,
  ThreadState,
} from "@/data/community/types";
import {
  deleteMessage as deleteMessageMut,
  markRead as markReadMut,
  markSendFailed,
  retrySend as retrySendMut,
  sendMessage as sendMessageMut,
  setPinned as setPinnedMut,
  toggleReactionCap,
} from "@/lib/community/messaging-mutations";
import { isUnauthorized, messagingErrorText } from "@/lib/messaging/errors";
import { onMessageSent } from "@/lib/cosmetics/triggers";
import { messagingApi, newClientMessageId } from "@/lib/messaging/live-client";
import {
  mergeChannelMessages,
  mergeMembers,
  mergeThreadReplies,
  profilesToMembers,
  upsertThread,
  wireToSampleMessage,
  wireToSampleThread,
  wireToThreadReply,
} from "@/lib/messaging/live-mappers";
import type {
  HistoryWire,
  MessageWire,
  PinsWire,
  ProfilesWire,
  ThreadRepliesWire,
  ThreadWire,
} from "@/lib/messaging/wire";

type Bundles = Record<string, CommunityWorkspaceBundle>;

/** The slice of the workspace store this module reads and writes. */
export type LiveStoreSlice = {
  bundles: Bundles;
  lastNotice: string | null;
  conflictNotice: string | null;
  openThreadId: string | null;
  editTargetId: string | null;
  replyTargetId: string | null;
  drafts: Record<string, string>;
  /** Set on a 401 from the BFF; the live hooks redirect to /login. */
  authExpired: boolean;
  ensureBundle: (communityId: string) => CommunityWorkspaceBundle;
};

type Set = (fn: (s: LiveStoreSlice) => Partial<LiveStoreSlice>) => void;
type Get = () => LiveStoreSlice;

const PAGE = 50;

export function createLiveMessaging(set: Set, get: Get) {
  const readTimers = new Map<string, ReturnType<typeof setTimeout>>();
  const readSent = new Map<string, number>();

  function update(communityId: string, fn: (b: CommunityWorkspaceBundle) => CommunityWorkspaceBundle) {
    set((s) => {
      const b = s.bundles[communityId] ?? get().ensureBundle(communityId);
      return { bundles: { ...s.bundles, [communityId]: fn(b) } };
    });
  }

  function fail(err: unknown) {
    if (isUnauthorized(err)) {
      set(() => ({ authExpired: true }));
      return;
    }
    set(() => ({ lastNotice: messagingErrorText(err) }));
  }

  function withProfiles(b: CommunityWorkspaceBundle, profiles: ProfilesWire | undefined): CommunityWorkspaceBundle {
    if (!profiles) return b;
    return { ...b, members: mergeMembers(b.members, profilesToMembers(profiles, b.communityId)) };
  }

  /** Thread summaries on messages keep bundle.threads in step (state comes from #15). */
  function threadsFromSummaries(b: CommunityWorkspaceBundle, items: MessageWire[]): CommunityWorkspaceBundle {
    let threads = b.threads ?? [];
    for (const m of items) {
      if (!m.thread) continue;
      const prev = threads.find((t) => t.rootMessageId === m.id);
      threads = upsertThread(threads, {
        id: m.thread.id,
        channelId: m.channel_id,
        rootMessageId: m.id,
        name: prev?.name ?? "",
        state: prev?.state ?? "OPEN",
        replyCount: m.thread.reply_count,
        lastReplySeq: m.thread.last_reply_seq ?? 0,
        createdById: prev?.createdById,
        version: prev?.version,
      });
    }
    return { ...b, threads };
  }

  function applyMessages(communityId: string, channelId: string, items: MessageWire[], profiles?: ProfilesWire) {
    update(communityId, (b) => {
      const next = withProfiles(b, profiles);
      const merged = mergeChannelMessages(next.messages, channelId, items.map((m) => wireToSampleMessage(m)));
      return threadsFromSummaries({ ...next, messages: merged }, items);
    });
  }

  function replaceLocal(communityId: string, localId: string, server: SampleMessage) {
    update(communityId, (b) => ({
      ...b,
      messages: mergeChannelMessages(
        b.messages.filter((m) => m.id !== localId),
        server.channelId,
        server.threadRootId ? [] : [server],
      ),
      threadReplies: server.threadRootId
        ? [
            ...b.threadReplies.filter((r) => r.id !== localId && r.id !== server.id),
            {
              id: server.id,
              parentMessageId: server.threadRootId,
              authorId: server.authorId,
              body: server.body,
              createdAt: server.createdAt,
              reactions: server.reactions,
              seq: server.seq,
            },
          ]
        : b.threadReplies,
    }));
  }

  // Attachment ids per optimistic message (kept for retries of the same send).
  const attachmentsFor = new Map<string, string[]>();

  async function deliver(communityId: string, local: SampleMessage) {
    const threadRoot = local.threadRootId ?? null;
    try {
      const ids = attachmentsFor.get(local.id);
      const body = {
        client_message_id: local.clientMessageId!,
        body: local.body,
        reply_to_id: local.replyTo?.id ?? null,
        ...(ids && ids.length > 0 ? { attachment_ids: ids } : {}),
        ...(local.sticker ? { sticker_id: local.sticker.id } : {}),
      };
      let res: MessageWire & { profiles?: ProfilesWire };
      if (threadRoot) {
        const threadId = await ensureThreadId(communityId, local.channelId, threadRoot);
        res = await messagingApi.replyInThread(threadId, body);
      } else {
        res = await messagingApi.send(local.channelId, body);
        onMessageSent(local.channelId, res.id);
      }
      update(communityId, (b) => withProfiles(b, res.profiles));
      replaceLocal(communityId, local.id, wireToSampleMessage(res, threadRoot));
      if (threadRoot) void reloadThread(communityId, threadRoot);
    } catch (err) {
      update(communityId, (b) => ({
        ...markSendFailed(b, local.id),
        threadReplies: b.threadReplies.map((r) => (r.id === local.id ? { ...r, sendState: "FAILED" } : r)),
      }));
      fail(err);
    }
  }

  async function ensureThreadId(communityId: string, channelId: string, rootId: string): Promise<string> {
    const existing = get().bundles[communityId]?.threads?.find((t) => t.rootMessageId === rootId);
    if (existing?.id) return existing.id;
    const t = await messagingApi.createThread(channelId, rootId);
    applyThread(communityId, t);
    return t.id;
  }

  function applyThread(communityId: string, t: ThreadWire & { profiles?: ProfilesWire }) {
    update(communityId, (b) => {
      const next = withProfiles(b, t.profiles);
      return { ...next, threads: upsertThread(next.threads, wireToSampleThread(t)) };
    });
  }

  async function reloadThread(communityId: string, rootId: string) {
    const threadId = get().bundles[communityId]?.threads?.find((t) => t.rootMessageId === rootId)?.id;
    if (!threadId) return;
    try {
      applyReplies(communityId, await messagingApi.threadReplies(threadId));
    } catch (err) {
      fail(err);
    }
  }

  function applyReplies(communityId: string, page: ThreadRepliesWire) {
    const rootId = page.thread.root_message_id;
    update(communityId, (b) => {
      const next = withProfiles(b, page.profiles);
      return {
        ...next,
        threads: upsertThread(next.threads, wireToSampleThread(page.thread)),
        threadReplies: mergeThreadReplies(next.threadReplies, rootId, page.items.map((m) => wireToThreadReply(m, rootId))),
        messages: next.messages.map((m) => (m.id === rootId ? { ...m, threadReplyCount: page.thread.reply_count } : m)),
      };
    });
  }

  async function reloadLatest(communityId: string, channelId: string) {
    try {
      const page = await messagingApi.history(channelId, { limit: PAGE });
      applyHistory(communityId, channelId, page, false);
    } catch (err) {
      fail(err);
    }
  }

  function applyHistory(communityId: string, channelId: string, page: HistoryWire, older: boolean) {
    applyMessages(communityId, channelId, page.items, page.profiles);
    // A poll of the newest page only decides has-more once; paging older decides every time.
    if (older || get().bundles[communityId]?.hasMoreBefore?.[channelId] === undefined) {
      update(communityId, (b) => ({
        ...b,
        hasMoreBefore: { ...(b.hasMoreBefore ?? {}), [channelId]: page.items.length >= PAGE },
      }));
    }
  }

  function applyPins(communityId: string, channelId: string, page: PinsWire) {
    update(communityId, (b) => {
      const next = withProfiles(b, page.profiles);
      return {
        ...next,
        pinnedByChannel: {
          ...(next.pinnedByChannel ?? {}),
          [channelId]: page.items.map((it) => ({ ...wireToSampleMessage(it.message), pinned: true })),
        },
      };
    });
  }

  function messageOf(communityId: string, messageId: string): SampleMessage | undefined {
    const b = get().bundles[communityId];
    if (!b) return undefined;
    const loaded = b.messages.find((m) => m.id === messageId);
    if (loaded) return loaded;
    // A pin can be older than the loaded page.
    for (const pins of Object.values(b.pinnedByChannel ?? {})) {
      const hit = pins.find((m) => m.id === messageId);
      if (hit) return hit;
    }
    return undefined;
  }

  async function loadPins(communityId: string, channelId: string) {
    try {
      applyPins(communityId, channelId, await messagingApi.pins(channelId));
    } catch (err) {
      fail(err);
    }
  }

  return {
    /** Server data in (used by the live hooks). */
    applyHistory,
    applyReplies,
    applyPins,
    applyThread,
    setActor(communityId: string, actorId: string) {
      update(communityId, (b) => (b.actorId === actorId ? b : { ...b, actorId }));
    },

    send(
      communityId: string,
      channelId: string,
      body: string,
      opts?: {
        replyToId?: string | null;
        threadRootId?: string | null;
        attachments?: Array<{ assetId: string; fileName: string; sizeBytes: number }>;
        sticker?: SampleMessage["sticker"];
      },
    ): { ok: boolean; message: string; messageId?: string } {
      const bundle = get().ensureBundle(communityId);
      if (!bundle.actorId) return { ok: false, message: "Signing in… try again in a moment." };
      const { bundle: next, message, error } = sendMessageMut(bundle, {
        channelId,
        authorId: bundle.actorId,
        body,
        clientMessageId: newClientMessageId(),
        replyToId: opts?.replyToId,
        threadRootId: opts?.threadRootId,
        sticker: opts?.sticker ?? null,
        pending: true,
        // Shown while sending; the server's message replaces them on ACK.
        attachments: opts?.attachments?.map((a) => ({
          kind: "file" as const,
          filename: a.fileName,
          sizeLabel: `${Math.max(1, Math.round(a.sizeBytes / 1024))} KB`,
          scanState: "PENDING" as const,
        })),
      });
      if (error || !message) return { ok: false, message: error ?? "Send failed." };
      if (opts?.attachments?.length) attachmentsFor.set(message.id, opts.attachments.map((a) => a.assetId));
      // The optimistic seq is a guess; the server assigns the real one on ACK.
      set((s) => ({
        bundles: { ...s.bundles, [communityId]: next },
        // A sticker is sent alongside whatever is being typed: keep the draft.
        drafts: opts?.threadRootId || opts?.sticker ? s.drafts : { ...s.drafts, [channelId]: "" },
        replyTargetId: null,
      }));
      void deliver(communityId, message);
      return { ok: true, message: "Sending…", messageId: message.id };
    },

    retry(communityId: string, messageId: string) {
      const local = messageOf(communityId, messageId);
      if (!local?.clientMessageId) return;
      update(communityId, (b) => retrySendMut(b, messageId));
      // Same client_message_id → the server returns the original if it was stored.
      void deliver(communityId, { ...local, sendState: "PENDING" });
    },

    edit(communityId: string, messageId: string, body: string, expectedVersion: number) {
      const msg = messageOf(communityId, messageId);
      if (!msg) return { ok: false, message: "Message not loaded." };
      set(() => ({ editTargetId: null }));
      void (async () => {
        try {
          const res = await messagingApi.edit(msg.channelId, messageId, body.trim(), expectedVersion);
          applyMessages(communityId, msg.channelId, [res], res.profiles);
        } catch (err) {
          if ((err as { code?: string }).code === "VERSION_CONFLICT") {
            set(() => ({ conflictNotice: messagingErrorText(err) }));
            void reloadLatest(communityId, msg.channelId);
          }
          fail(err);
        }
      })();
      return { ok: true, message: "Saving…" };
    },

    remove(communityId: string, messageId: string) {
      const msg = messageOf(communityId, messageId);
      if (!msg) return;
      update(communityId, (b) => deleteMessageMut(b, messageId));
      void (async () => {
        try {
          const res = await messagingApi.remove(msg.channelId, messageId);
          applyMessages(communityId, msg.channelId, [res], res.profiles);
          if (msg.pinned) void loadPins(communityId, msg.channelId);
        } catch (err) {
          fail(err);
          void reloadLatest(communityId, msg.channelId);
        }
      })();
    },

    react(communityId: string, messageId: string, emoji: string) {
      const msg = messageOf(communityId, messageId);
      if (!msg) return;
      const had = msg.reactions.find((r) => r.emoji === emoji)?.me ?? false;
      const { bundle: next, error } = toggleReactionCap(get().ensureBundle(communityId), messageId, emoji);
      if (error) {
        set(() => ({ lastNotice: error }));
        return;
      }
      update(communityId, () => next);
      void messagingApi.react(msg.channelId, messageId, emoji, !had).catch((err) => {
        fail(err);
        void reloadLatest(communityId, msg.channelId);
      });
    },

    async loadReactors(communityId: string, messageId: string, emoji: string) {
      const msg = messageOf(communityId, messageId);
      if (!msg) return;
      try {
        const page = await messagingApi.reactors(msg.channelId, messageId, emoji);
        update(communityId, (b) => {
          const next = withProfiles(b, page.profiles);
          return {
            ...next,
            messages: next.messages.map((m) =>
              m.id !== messageId
                ? m
                : { ...m, reactions: m.reactions.map((r) => (r.emoji === emoji ? { ...r, reactorIds: page.user_ids } : r)) },
            ),
          };
        });
      } catch (err) {
        fail(err);
      }
    },

    pin(communityId: string, messageId: string, pinned: boolean) {
      const msg = messageOf(communityId, messageId);
      if (!msg) return;
      update(communityId, (b) => setPinnedMut(b, messageId, pinned));
      void (async () => {
        try {
          await messagingApi.pin(msg.channelId, messageId, pinned);
          set(() => ({ lastNotice: pinned ? "Pinned." : "Unpinned." }));
        } catch (err) {
          update(communityId, (b) => setPinnedMut(b, messageId, !pinned));
          fail(err);
        }
        void loadPins(communityId, msg.channelId);
      })();
    },

    loadPins,

    openThread(communityId: string, rootMessageId: string) {
      set(() => ({ openThreadId: rootMessageId }));
      const root = messageOf(communityId, rootMessageId);
      if (!root) return;
      void (async () => {
        try {
          await ensureThreadId(communityId, root.channelId, rootMessageId);
          await reloadThread(communityId, rootMessageId);
        } catch (err) {
          fail(err);
        }
      })();
    },

    reloadThread,

    patchThread(communityId: string, rootMessageId: string, state: ThreadState) {
      const t = get().bundles[communityId]?.threads?.find((x) => x.rootMessageId === rootMessageId);
      if (!t?.id || t.version === undefined) {
        set(() => ({ lastNotice: "Thread is still loading — try again." }));
        return;
      }
      void (async () => {
        try {
          applyThread(communityId, await messagingApi.updateThread(t.id, t.version!, { state }));
        } catch (err) {
          fail(err);
          void reloadThread(communityId, rootMessageId);
        }
      })();
    },

    async loadRevisions(communityId: string, messageId: string) {
      const msg = messageOf(communityId, messageId);
      if (!msg) return;
      try {
        const page = await messagingApi.revisions(msg.channelId, messageId);
        update(communityId, (b) => ({
          ...withProfiles(b, page.profiles),
          messages: b.messages.map((m) =>
            m.id !== messageId
              ? m
              : {
                  ...m,
                  // Oldest first, like the preview: the body each edit replaced.
                  revisions: [...page.items]
                    .reverse()
                    .map((r) => ({ revision: r.revision, body: r.previous_body ?? "", editedAt: r.edited_at })),
                },
          ),
        }));
      } catch (err) {
        fail(err);
      }
    },

    markRead(communityId: string, channelId: string, seq?: number) {
      const b = get().ensureBundle(communityId);
      const server = b.messages.filter((m) => m.channelId === channelId && !m.sendState);
      const target = seq ?? server.reduce((max, m) => Math.max(max, m.seq ?? 0), 0);
      if (target <= 0) return;
      update(communityId, (bb) => markReadMut(bb, channelId, target));
      // Debounce 1s per channel; only forward progress reaches the server.
      if ((readSent.get(channelId) ?? 0) >= target) return;
      clearTimeout(readTimers.get(channelId));
      readTimers.set(
        channelId,
        setTimeout(() => {
          readSent.set(channelId, target);
          void messagingApi.markRead(channelId, target).catch(() => {
            readSent.delete(channelId); // retried on the next read
          });
        }, 1000),
      );
    },

    /** Loads the page around `seq` (#4 around_seq) so a search hit can be shown in context. */
    async loadAround(communityId: string, channelId: string, seq: number) {
      try {
        const page = await messagingApi.history(channelId, { around_seq: seq, limit: PAGE });
        applyMessages(communityId, channelId, page.items, page.profiles);
      } catch (err) {
        fail(err);
      }
    },

    async loadOlder(communityId: string, channelId: string) {
      const b = get().ensureBundle(communityId);
      if (b.hasMoreBefore?.[channelId] === false) {
        set(() => ({ lastNotice: "Beginning of the channel." }));
        return;
      }
      const oldest = b.messages
        .filter((m) => m.channelId === channelId && !m.sendState && !m.threadRootId)
        .reduce((min, m) => Math.min(min, m.seq ?? Number.MAX_SAFE_INTEGER), Number.MAX_SAFE_INTEGER);
      if (oldest === Number.MAX_SAFE_INTEGER) return;
      try {
        applyHistory(communityId, channelId, await messagingApi.history(channelId, { before_seq: oldest, limit: PAGE }), true);
      } catch (err) {
        fail(err);
      }
    },
  };
}

export type LiveMessaging = ReturnType<typeof createLiveMessaging>;
