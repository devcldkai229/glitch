"use client";

/**
 * Client state of an open community workspace: the hydrated channel tree
 * (Community), permission bits (#15) and the Messaging cache. Server data
 * comes from the live services; this store only holds UI state and caches.
 */

import { create } from "zustand";

import { emptyWorkspaceBundle } from "@/lib/community/workspace-selectors";
import type {
  AttachmentDraft,
  CategoryNode,
  ChannelNode,
  CommunityWorkspaceBundle,
  MessagingConnectionState,
  PermissionBit,
  ThreadState,
  MessageSticker,
} from "@/data/community/types";
import { validateAttachmentDraft } from "@/lib/community/messaging-mutations";
import { createLiveMessaging, type LiveMessaging } from "@/stores/live-messaging";

export type ContextPanelMode = "members" | "pins" | "channel" | "lens" | null;

type WorkspaceState = {
  collapsed: Record<string, boolean>;
  toggleCollapsed: (categoryId: string) => void;
  drafts: Record<string, string>;
  setDraft: (channelId: string, text: string) => void;
  threadDrafts: Record<string, string>;
  setThreadDraft: (parentMessageId: string, text: string) => void;
  openThreadId: string | null;
  setOpenThreadId: (id: string | null) => void;
  contextPanel: ContextPanelMode;
  setContextPanel: (mode: ContextPanelMode) => void;
  lightboxSrc: string | null;
  setLightboxSrc: (src: string | null) => void;
  bundles: Record<string, CommunityWorkspaceBundle>;
  /** Caller's #15 permission bits for the open community (null before hydrate). */
  livePermissionBits: PermissionBit[] | null;
  setLivePermissionBits: (bits: PermissionBit[] | null) => void;
  hydrateFromApi: (
    communityId: string,
    payload: {
      categories: CategoryNode[];
      channels: ChannelNode[];
      permissions: PermissionBit[];
    },
  ) => void;
  lastNotice: string | null;
  conflictNotice: string | null;
  clearNotices: () => void;
  ensureBundle: (communityId: string) => CommunityWorkspaceBundle;
  getBundle: (communityId: string) => CommunityWorkspaceBundle | undefined;
  toggleReaction: (
    communityId: string,
    messageId: string,
    emoji: string,
  ) => void;
  clearChannelUnread: (communityId: string, channelId: string) => void;
  replyTargetId: string | null;
  setReplyTargetId: (id: string | null) => void;
  editTargetId: string | null;
  setEditTargetId: (id: string | null) => void;
  highlightMessageId: string | null;
  setHighlightMessageId: (id: string | null) => void;
  attachmentDrafts: Record<string, AttachmentDraft[]>;
  addAttachmentDraft: (
    communityId: string,
    channelId: string,
    draft: AttachmentDraft,
  ) => { ok: boolean; message: string };
  removeAttachmentDraft: (channelId: string, draftId: string) => void;
  /** Live uploads report progress, the asset id or an error here. */
  updateAttachmentDraft: (channelId: string, draftId: string, patch: Partial<AttachmentDraft>) => void;
  clearAttachmentDrafts: (channelId: string) => void;
  /** Realtime connection state shown in the channel header. */
  connectionState: MessagingConnectionState;
  setConnectionState: (v: MessagingConnectionState) => void;
  sendMessage: (
    communityId: string,
    channelId: string,
    body: string,
    opts?: {
      clientMessageId?: string;
      replyToId?: string | null;
      threadRootId?: string | null;
    },
  ) => { ok: boolean; message: string; messageId?: string };
  /** Sends a catalog sticker now (the composer draft is left as it is). */
  sendSticker: (
    communityId: string,
    channelId: string,
    sticker: MessageSticker,
    opts?: { threadRootId?: string | null },
  ) => { ok: boolean; message: string; messageId?: string };
  retrySend: (communityId: string, messageId: string) => void;
  editMessage: (
    communityId: string,
    messageId: string,
    body: string,
    expectedVersion: number,
  ) => { ok: boolean; message: string; conflict?: boolean };
  deleteMessage: (communityId: string, messageId: string) => void;
  pinMessage: (communityId: string, messageId: string, pinned: boolean) => void;
  openThreadOnMessage: (communityId: string, rootMessageId: string) => void;
  patchThreadState: (
    communityId: string,
    rootMessageId: string,
    state: ThreadState,
  ) => void;
  markChannelRead: (communityId: string, channelId: string, seq?: number) => void;
  jumpToMessage: (messageId: string) => void;
  /**
   * Jump to a message that may not be loaded yet (pins, old replies): loads the
   * history page around `seq` first, waits for it to render, then jumps.
   */
  revealMessage: (communityId: string, channelId: string, messageId: string, seq?: number) => Promise<void>;
  prependOlderPage: (communityId: string, channelId: string) => void;
  /** Loads the history page around `seq` (jump to a search result). */
  loadAroundMessage: (communityId: string, channelId: string, seq: number) => Promise<void>;
  revisionsMessageId: string | null;
  setRevisionsMessageId: (id: string | null) => void;
  /** Live Messaging commands + server-data appliers. */
  live: LiveMessaging;
  /** Live Messaging got a 401: the session is gone. */
  authExpired: boolean;
};

export const useCommunityWorkspaceStore = create<WorkspaceState>((set, get) => {
  const live = createLiveMessaging(set, get);
  return {
  live,
  authExpired: false,
  collapsed: {},
  toggleCollapsed: (categoryId) =>
    set((s) => ({
      collapsed: {
        ...s.collapsed,
        [categoryId]: !(s.collapsed[categoryId] ?? false),
      },
    })),
  drafts: {},
  setDraft: (channelId, text) =>
    set((s) => ({ drafts: { ...s.drafts, [channelId]: text } })),
  threadDrafts: {},
  setThreadDraft: (parentMessageId, text) =>
    set((s) => ({
      threadDrafts: { ...s.threadDrafts, [parentMessageId]: text },
    })),
  openThreadId: null,
  setOpenThreadId: (id) => set({ openThreadId: id }),
  contextPanel: null,
  setContextPanel: (mode) => set({ contextPanel: mode }),
  lightboxSrc: null,
  setLightboxSrc: (src) => set({ lightboxSrc: src }),
  bundles: {},
  livePermissionBits: null,
  setLivePermissionBits: (bits) => set({ livePermissionBits: bits }),
  hydrateFromApi: (communityId, payload) => {
    const prev = get().bundles[communityId];
    set({
      livePermissionBits: payload.permissions,
      bundles: {
        ...get().bundles,
        [communityId]: {
          communityId,
          categories: payload.categories,
          channels: payload.channels,
          members: prev?.members ?? [],
          messages: prev?.messages ?? [],
          threadReplies: prev?.threadReplies ?? [],
        },
      },
    });
  },
  lastNotice: null,
  conflictNotice: null,
  clearNotices: () => set({ lastNotice: null, conflictNotice: null }),
  ensureBundle: (communityId) => {
    const existing = get().bundles[communityId];
    if (existing) return existing;
    // Empty shell; hydrateFromApi fills the tree and Messaging fills messages.
    const seeded = emptyWorkspaceBundle(communityId);
    set((s) => ({ bundles: { ...s.bundles, [communityId]: seeded } }));
    return seeded;
  },
  getBundle: (communityId) => get().bundles[communityId],
  toggleReaction: (communityId, messageId, emoji) => live.react(communityId, messageId, emoji),
  clearChannelUnread: (communityId, channelId) => {
    get().markChannelRead(communityId, channelId);
  },
  replyTargetId: null,
  setReplyTargetId: (id) => set({ replyTargetId: id, editTargetId: null }),
  editTargetId: null,
  setEditTargetId: (id) => set({ editTargetId: id, replyTargetId: null }),
  highlightMessageId: null,
  setHighlightMessageId: (id) => set({ highlightMessageId: id }),
  attachmentDrafts: {},
  addAttachmentDraft: (communityId, channelId, draft) => {
    const bundle = get().ensureBundle(communityId);
    const current = get().attachmentDrafts[channelId] ?? [];
    const err = validateAttachmentDraft(bundle, draft, current.length);
    if (err) return { ok: false, message: err };
    set((s) => ({
      attachmentDrafts: {
        ...s.attachmentDrafts,
        [channelId]: [...current, draft],
      },
    }));
    return { ok: true, message: "" };
  },
  updateAttachmentDraft: (channelId, draftId, patch) => {
    set((s) => ({
      attachmentDrafts: {
        ...s.attachmentDrafts,
        [channelId]: (s.attachmentDrafts[channelId] ?? []).map((d) => (d.id === draftId ? { ...d, ...patch } : d)),
      },
    }));
  },
  removeAttachmentDraft: (channelId, draftId) => {
    set((s) => {
      const list = s.attachmentDrafts[channelId] ?? [];
      const target = list.find((d) => d.id === draftId);
      if (target?.objectUrl) URL.revokeObjectURL(target.objectUrl);
      return {
        attachmentDrafts: {
          ...s.attachmentDrafts,
          [channelId]: list.filter((d) => d.id !== draftId),
        },
      };
    });
  },
  clearAttachmentDrafts: (channelId) => {
    set((s) => {
      for (const d of s.attachmentDrafts[channelId] ?? []) {
        if (d.objectUrl) URL.revokeObjectURL(d.objectUrl);
      }
      const next = { ...s.attachmentDrafts };
      delete next[channelId];
      return { attachmentDrafts: next };
    });
  },
  connectionState: "CONNECTED",
  setConnectionState: (v) => set({ connectionState: v }),
  sendMessage: (communityId, channelId, body, opts) => {
    const ready = (get().attachmentDrafts[channelId] ?? []).filter((d) => d.assetId && !d.error);
    const res = live.send(communityId, channelId, body, {
      ...opts,
      attachments: ready.map((d) => ({ assetId: d.assetId!, fileName: d.fileName, sizeBytes: d.sizeBytes })),
    });
    if (res.ok && !opts?.threadRootId) get().clearAttachmentDrafts(channelId);
    return res;
  },
  sendSticker: (communityId, channelId, sticker, opts) =>
    live.send(communityId, channelId, "", {
      sticker,
      threadRootId: opts?.threadRootId ?? null,
      replyToId: opts?.threadRootId ? null : get().replyTargetId,
    }),
  retrySend: (communityId, messageId) => live.retry(communityId, messageId),
  editMessage: (communityId, messageId, body, expectedVersion) =>
    live.edit(communityId, messageId, body, expectedVersion),
  deleteMessage: (communityId, messageId) => live.remove(communityId, messageId),
  pinMessage: (communityId, messageId, pinned) => live.pin(communityId, messageId, pinned),
  openThreadOnMessage: (communityId, rootMessageId) => live.openThread(communityId, rootMessageId),
  patchThreadState: (communityId, rootMessageId, state) => live.patchThread(communityId, rootMessageId, state),
  markChannelRead: (communityId, channelId, seq) => live.markRead(communityId, channelId, seq),
  jumpToMessage: (messageId) => {
    set({ highlightMessageId: messageId });
    if (typeof document !== "undefined") {
      document.getElementById(`msg-${messageId}`)?.scrollIntoView({
        behavior: "smooth",
        block: "center",
      });
    }
    window.setTimeout(() => {
      if (get().highlightMessageId === messageId) {
        set({ highlightMessageId: null });
      }
    }, 2500);
  },
  revealMessage: async (communityId, channelId, messageId, seq) => {
    const present = () => typeof document !== "undefined" && document.getElementById(`msg-${messageId}`);
    if (present()) {
      get().jumpToMessage(messageId);
      return;
    }
    if (seq && seq > 0) await live.loadAround(communityId, channelId, seq);
    // The page renders after the store update: poll briefly for the row.
    for (let i = 0; i < 30; i++) {
      await new Promise((r) => window.setTimeout(r, 60));
      if (present()) {
        get().jumpToMessage(messageId);
        return;
      }
    }
    set({ lastNotice: null });
  },
  prependOlderPage: (communityId, channelId) => {
    void live.loadOlder(communityId, channelId);
  },
  loadAroundMessage: (communityId, channelId, seq) => live.loadAround(communityId, channelId, seq),
  revisionsMessageId: null,
  setRevisionsMessageId: (id) => set({ revisionsMessageId: id }),
};
});
