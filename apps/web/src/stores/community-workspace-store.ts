"use client";

/**
 * In-memory CE02 workspace state. Lost on full refresh.
 * Not Community Service. Not Messaging.
 */

import { create } from "zustand";

import {
  emptyWorkspaceBundle,
  initialWorkspaceBundle,
  WORKSPACE_BUNDLES,
} from "@/data/community/workspace-fixtures";
import type {
  AttachmentDraft,
  CategoryNode,
  ChannelFormDraft,
  ChannelNode,
  CommunityWorkspaceBundle,
  MessagingConnectionState,
  PermissionBit,
  SampleMessage,
  ThreadState,
  WorkspacePersonaKind,
} from "@/data/community/types";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { nextPosition } from "@/lib/community/channel-tree";
import {
  applyCatchUpEvents,
  buildEventConsistencyDemo,
} from "@/lib/community/connection-catchup";
import {
  connectionBlocksHistory,
  connectionBlocksSend,
} from "@/lib/community/messaging-connection";
import {
  actorMemberId,
  deleteMessage as deleteMessageMut,
  editMessage as editMessageMut,
  markRead as markReadMut,
  openThread as openThreadMut,
  patchThreadState as patchThreadStateMut,
  prependOlderPage as prependOlderPageMut,
  retrySend as retrySendMut,
  sendMessage as sendMessageMut,
  setPinned as setPinnedMut,
  toggleReactionCap,
  validateAttachmentDraft,
} from "@/lib/community/messaging-mutations";
import { channelLastSeq } from "@/lib/community/messaging-normalize";
import { messagesForChannel } from "@/data/community/workspace-fixtures";
import { normalizeCommunitySlug, isValidCommunitySlug } from "@/lib/community/slug";
import { moveStep } from "@/lib/community/reorder";
import { isMessagingLive } from "@/lib/messaging/messaging-data-source";
import { createLiveMessaging, type LiveMessaging } from "@/stores/live-messaging";

function cloneBundles(): Record<string, CommunityWorkspaceBundle> {
  if (isCommunityLive()) return {};
  const map: Record<string, CommunityWorkspaceBundle> = {};
  for (const b of WORKSPACE_BUNDLES) {
    const copy = initialWorkspaceBundle(b.communityId);
    if (copy) map[b.communityId] = copy;
  }
  return map;
}

export type ContextPanelMode = "members" | "pins" | "channel" | null;

type WorkspaceState = {
  persona: WorkspacePersonaKind;
  setPersona: (p: WorkspacePersonaKind) => void;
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
  /** When set (live hydrate), shell gates prefer these bits over persona. */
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
  /** Messaging local preview (not Messaging Service). */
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
  /** Local connection chrome only — not Realtime / WebSocket. */
  connectionState: MessagingConnectionState;
  setConnectionState: (v: MessagingConnectionState) => void;
  /** Local catch-up / §8 event-consistency demo (fixture merge by seq). */
  runCatchUpDemo: (communityId: string, channelId: string) => void;
  runEventConsistencyDemo: (communityId: string, channelId: string) => void;
  sendMessage: (
    communityId: string,
    channelId: string,
    body: string,
    opts?: {
      clientMessageId?: string;
      replyToId?: string | null;
      threadRootId?: string | null;
      forceFail?: boolean;
    },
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
  prependOlderPage: (communityId: string, channelId: string) => void;
  revisionsMessageId: string | null;
  setRevisionsMessageId: (id: string | null) => void;
  /** Live Messaging commands + server-data appliers (null in fixture mode). */
  live: LiveMessaging | null;
  /** Live Messaging got a 401: the session is gone. */
  authExpired: boolean;
  createCategory: (communityId: string, name: string) => { ok: boolean; message: string };
  renameCategory: (
    communityId: string,
    categoryId: string,
    name: string,
  ) => { ok: boolean; message: string };
  archiveCategory: (
    communityId: string,
    categoryId: string,
  ) => { ok: boolean; message: string };
  createChannel: (
    communityId: string,
    draft: ChannelFormDraft,
  ) => { ok: boolean; message: string; channel?: ChannelNode };
  updateChannel: (
    communityId: string,
    channelId: string,
    draft: ChannelFormDraft,
  ) => { ok: boolean; message: string };
  moveChannelStep: (
    communityId: string,
    channelId: string,
    direction: "up" | "down",
  ) => { ok: boolean; message: string };
  setChannelCategory: (
    communityId: string,
    channelId: string,
    categoryId: string | null,
  ) => { ok: boolean; message: string };
  archiveChannel: (communityId: string, channelId: string) => { ok: boolean; message: string };
  restoreChannel: (communityId: string, channelId: string) => { ok: boolean; message: string };
  softDeleteChannel: (
    communityId: string,
    channelId: string,
  ) => { ok: boolean; message: string };
};

function newChannelId(): string {
  return `ch-demo-${Math.random().toString(36).slice(2, 10)}`;
}

function newCategoryId(): string {
  return `cat-demo-${Math.random().toString(36).slice(2, 10)}`;
}

export const useCommunityWorkspaceStore = create<WorkspaceState>((set, get) => {
  // Live Messaging runs behind the same actions (DIP); fixture mode keeps the preview mutations.
  const live = isMessagingLive() ? createLiveMessaging(set, get) : null;
  return {
  live,
  authExpired: false,
  persona: "member",
  setPersona: (persona) => set({ persona }),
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
  bundles: cloneBundles(),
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
    // Live: empty shell only (hydrateFromApi fills tree). Never invent cw-* seed data.
    const seeded = emptyWorkspaceBundle(communityId);
    set((s) => ({ bundles: { ...s.bundles, [communityId]: seeded } }));
    return seeded;
  },
  getBundle: (communityId) => get().bundles[communityId],
  toggleReaction: (communityId, messageId, emoji) => {
    if (live) return live.react(communityId, messageId, emoji);
    const bundle = get().ensureBundle(communityId);
    const { bundle: next, error } = toggleReactionCap(bundle, messageId, emoji);
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: error ?? s.lastNotice,
    }));
  },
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
    return { ok: true, message: "Attached (local preview)." };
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
  runCatchUpDemo: (communityId, channelId) => {
    const bundle = get().ensureBundle(communityId);
    const channelMsgs = messagesForChannel(bundle, channelId);
    const maxSeq = Math.max(
      channelLastSeq(bundle.messages, channelId),
      ...channelMsgs.map((x) => x.seq ?? 0),
    );
    const authorId = actorMemberId(bundle, get().persona);
    const events = buildEventConsistencyDemo(
      channelId,
      Math.max(maxSeq, 1),
      authorId,
    );
    const merged = applyCatchUpEvents(bundle.messages, events);
    set((s) => ({
      connectionState: "CATCHING_UP",
      bundles: {
        ...s.bundles,
        [communityId]: { ...bundle, messages: merged },
      },
      lastNotice:
        "Catch-up demo applied (local seq merge / dedupe). Not a server backfill.",
    }));
    if (typeof window !== "undefined") {
      window.setTimeout(() => {
        if (get().connectionState === "CATCHING_UP") {
          set({ connectionState: "CONNECTED" });
        }
      }, 1200);
    }
  },
  runEventConsistencyDemo: (communityId, channelId) => {
    get().runCatchUpDemo(communityId, channelId);
    set({
      lastNotice:
        "Event consistency demo: out-of-order, duplicate seq, gap, stale edit, tombstone (local).",
    });
  },
  sendMessage: (communityId, channelId, body, opts) => {
    if (live) {
      const ready = (get().attachmentDrafts[channelId] ?? []).filter((d) => d.assetId && !d.error);
      const res = live.send(communityId, channelId, body, {
        ...opts,
        attachments: ready.map((d) => ({ assetId: d.assetId!, fileName: d.fileName, sizeBytes: d.sizeBytes })),
      });
      if (res.ok && !opts?.threadRootId) get().clearAttachmentDrafts(channelId);
      return res;
    }
    const bundle = get().ensureBundle(communityId);
    if (connectionBlocksSend(get().connectionState) && !opts?.forceFail) {
      // Scenario B — keep draft; do not insert FAILED / delivered rows.
      set({
        lastNotice:
          "Send blocked (SIMULATED CONNECTION) — draft kept. Not delivered.",
      });
      return {
        ok: false,
        message: "Connection blocked — draft preserved (local preview).",
      };
    }
    if (opts?.forceFail) {
      const clientMessageId =
        opts?.clientMessageId ??
        `cli-fail-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
      const authorId = actorMemberId(bundle, get().persona);
      const drafts = get().attachmentDrafts[channelId] ?? [];
      const attachments: SampleMessage["attachments"] = drafts
        .filter((d) => d.progress >= 100)
        .map((d) =>
          d.mime.startsWith("image/")
            ? {
                kind: "image" as const,
                src: d.objectUrl,
                alt: d.fileName,
                scanState: d.scanState,
              }
            : {
                kind: "file" as const,
                filename: d.fileName,
                sizeLabel: `${Math.round(d.sizeBytes / 1024)} KB`,
                scanState: d.scanState,
              },
        );
      const { bundle: next, message, error } = sendMessageMut(bundle, {
        channelId,
        authorId,
        body,
        clientMessageId,
        replyToId: opts?.replyToId,
        threadRootId: opts?.threadRootId,
        attachments,
        fail: true,
      });
      if (error || !message) {
        return { ok: false, message: error ?? "Send failed." };
      }
      set((s) => ({
        bundles: { ...s.bundles, [communityId]: next },
        lastNotice: "Send failed (simulated). Retry when ready.",
        replyTargetId: null,
      }));
      get().clearAttachmentDrafts(channelId);
      return { ok: false, message: "Failed (local preview).", messageId: message.id };
    }
    const clientMessageId =
      opts?.clientMessageId ??
      `cli-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
    const authorId = actorMemberId(bundle, get().persona);
    const drafts = get().attachmentDrafts[channelId] ?? [];
    if (drafts.some((d) => d.progress < 100)) {
      return {
        ok: false,
        message: "Wait for simulated upload to finish.",
      };
    }
    const attachments: SampleMessage["attachments"] = drafts.map((d) =>
      d.mime.startsWith("image/")
        ? {
            kind: "image" as const,
            src: d.objectUrl,
            alt: d.fileName,
            scanState: d.scanState,
          }
        : {
            kind: "file" as const,
            filename: d.fileName,
            sizeLabel: `${Math.round(d.sizeBytes / 1024)} KB`,
            scanState: d.scanState,
          },
    );
    const { bundle: next, message, error } = sendMessageMut(bundle, {
      channelId,
      authorId,
      body,
      clientMessageId,
      replyToId: opts?.replyToId,
      threadRootId: opts?.threadRootId,
      attachments,
    });
    if (error || !message) {
      return { ok: false, message: error ?? "Send failed." };
    }
    set((s) => ({
      drafts: { ...s.drafts, [channelId]: "" },
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: "Sent — local preview only (not Messaging Service).",
      replyTargetId: null,
    }));
    get().clearAttachmentDrafts(channelId);
    get().markChannelRead(communityId, channelId, message.seq);
    return { ok: true, message: "Sent.", messageId: message.id };
  },
  retrySend: (communityId, messageId) => {
    if (live) return live.retry(communityId, messageId);
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: retrySendMut(bundle, messageId),
      },
      lastNotice: "Retry succeeded (local preview).",
    }));
  },
  editMessage: (communityId, messageId, body, expectedVersion) => {
    if (live) return live.edit(communityId, messageId, body, expectedVersion);
    const bundle = get().ensureBundle(communityId);
    const result = editMessageMut(bundle, messageId, body, expectedVersion);
    if (result.error) {
      set({
        conflictNotice: result.conflict ? result.error : null,
        lastNotice: result.error,
      });
      return {
        ok: false,
        message: result.error,
        conflict: result.conflict,
      };
    }
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: result.bundle },
      editTargetId: null,
      drafts: {
        ...s.drafts,
        // leave channel draft alone
      },
      lastNotice: "Edited (local preview).",
    }));
    return { ok: true, message: "Edited." };
  },
  deleteMessage: (communityId, messageId) => {
    if (live) return live.remove(communityId, messageId);
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: deleteMessageMut(bundle, messageId),
      },
      lastNotice: "Message deleted (tombstone kept in timeline).",
    }));
  },
  pinMessage: (communityId, messageId, pinned) => {
    if (live) return live.pin(communityId, messageId, pinned);
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: setPinnedMut(bundle, messageId, pinned),
      },
      lastNotice: pinned ? "Pinned (local)." : "Unpinned (local).",
    }));
  },
  openThreadOnMessage: (communityId, rootMessageId) => {
    if (live) return live.openThread(communityId, rootMessageId);
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: openThreadMut(bundle, rootMessageId),
      },
      openThreadId: rootMessageId,
    }));
  },
  patchThreadState: (communityId, rootMessageId, state) => {
    if (live) return live.patchThread(communityId, rootMessageId, state);
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: patchThreadStateMut(bundle, rootMessageId, state),
      },
      lastNotice: `Thread ${state.toLowerCase()} (local).`,
    }));
  },
  markChannelRead: (communityId, channelId, seq) => {
    if (live) return live.markRead(communityId, channelId, seq);
    const bundle = get().ensureBundle(communityId);
    const target = seq ?? channelLastSeq(bundle.messages, channelId);
    const prev = bundle.lastReadSeq?.[channelId] ?? 0;
    if (target <= prev) return;
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: markReadMut(bundle, channelId, target),
      },
    }));
  },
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
  prependOlderPage: (communityId, channelId) => {
    if (live) {
      void live.loadOlder(communityId, channelId);
      return;
    }
    if (connectionBlocksHistory(get().connectionState)) {
      set({
        lastNotice: `SIMULATED CONNECTION ${get().connectionState} — history backfill blocked (local).`,
      });
      return;
    }
    const bundle = get().ensureBundle(communityId);
    const authorId = actorMemberId(bundle, get().persona);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: prependOlderPageMut(bundle, channelId, authorId),
      },
      lastNotice: "Older page prepended (local fixture).",
    }));
  },
  revisionsMessageId: null,
  setRevisionsMessageId: (id) => set({ revisionsMessageId: id }),
  createCategory: (communityId, name) => {
    const trimmed = name.trim();
    if (!trimmed) return { ok: false, message: "Category name required." };
    const bundle = get().ensureBundle(communityId);
    const category: CategoryNode = {
      id: newCategoryId(),
      communityId,
      name: trimmed,
      position: nextPosition(bundle.categories),
    };
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          categories: [...bundle.categories, category],
        },
      },
      lastNotice: `Category “${trimmed}” created (preview).`,
    }));
    return { ok: true, message: "Created." };
  },
  renameCategory: (communityId, categoryId, name) => {
    const trimmed = name.trim();
    if (!trimmed) return { ok: false, message: "Name required." };
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          categories: bundle.categories.map((c) =>
            c.id === categoryId ? { ...c, name: trimmed } : c,
          ),
        },
      },
      lastNotice: "Category renamed (preview).",
    }));
    return { ok: true, message: "Renamed." };
  },
  archiveCategory: (communityId, categoryId) => {
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          categories: bundle.categories.map((c) =>
            c.id === categoryId ? { ...c, archived: true } : c,
          ),
          channels: bundle.channels.map((ch) =>
            ch.categoryId === categoryId ? { ...ch, categoryId: null } : ch,
          ),
        },
      },
      lastNotice: "Category archived; channels moved to uncategorized.",
    }));
    return { ok: true, message: "Archived." };
  },
  createChannel: (communityId, draft) => {
    const name = draft.name.trim();
    const slug = normalizeCommunitySlug(draft.slug || name);
    if (!name) return { ok: false, message: "Name required." };
    if (!isValidCommunitySlug(slug)) {
      return { ok: false, message: "Invalid slug format." };
    }
    const bundle = get().ensureBundle(communityId);
    if (bundle.channels.some((c) => c.slug === slug && c.state !== "DELETED")) {
      return { ok: false, message: "Slug already used in this community preview." };
    }
    const siblings = bundle.channels.filter(
      (c) => c.categoryId === draft.categoryId && c.state !== "DELETED",
    );
    const channel: ChannelNode = {
      id: newChannelId(),
      communityId,
      categoryId: draft.categoryId,
      name,
      slug,
      channelType: draft.channelType,
      visibility: draft.visibility,
      topic: draft.topic.trim(),
      slowmodeSeconds: draft.slowmodeSeconds,
      nsfw: draft.nsfw,
      retentionDays: draft.retentionDays,
      state: "ACTIVE",
      position: nextPosition(siblings),
      unread: false,
      version: 1,
    };
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          channels: [...bundle.channels, channel],
        },
      },
      lastNotice: `#${slug} created (preview — not on Community Service).`,
    }));
    return { ok: true, message: "Created.", channel };
  },
  updateChannel: (communityId, channelId, draft) => {
    const bundle = get().ensureBundle(communityId);
    const slug = normalizeCommunitySlug(draft.slug || draft.name);
    if (!isValidCommunitySlug(slug)) {
      return { ok: false, message: "Invalid slug format." };
    }
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          channels: bundle.channels.map((c) =>
            c.id === channelId
              ? {
                  ...c,
                  name: draft.name.trim(),
                  slug,
                  channelType: draft.channelType,
                  categoryId: draft.categoryId,
                  topic: draft.topic.trim(),
                  visibility: draft.visibility,
                  slowmodeSeconds: draft.slowmodeSeconds,
                  nsfw: draft.nsfw,
                  retentionDays: draft.retentionDays,
                  version: c.version + 1,
                }
              : c,
          ),
        },
      },
      lastNotice: "Channel updated (preview).",
    }));
    return { ok: true, message: "Updated." };
  },
  moveChannelStep: (communityId, channelId, direction) => {
    const bundle = get().ensureBundle(communityId);
    const target = bundle.channels.find((c) => c.id === channelId);
    if (!target) return { ok: false, message: "Channel not found." };
    const siblings = bundle.channels.filter(
      (c) => c.categoryId === target.categoryId && c.state !== "DELETED",
    );
    const result = moveStep(
      siblings.map((c) => ({
        id: c.id,
        position: c.position,
        version: c.version,
      })),
      channelId,
      direction,
      target.version,
    );
    if (!result.ok) {
      set({
        lastNotice: result.reason,
        conflictNotice: result.conflict ? result.reason : null,
      });
      return { ok: false, message: result.reason };
    }
    const posMap = new Map(result.items.map((i) => [i.id, i]));
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          channels: bundle.channels.map((c) => {
            const next = posMap.get(c.id);
            return next
              ? { ...c, position: next.position, version: next.version }
              : c;
          }),
        },
      },
      lastNotice: `Moved #${target.slug} ${direction}.`,
      conflictNotice: null,
    }));
    return { ok: true, message: "Moved." };
  },
  setChannelCategory: (communityId, channelId, categoryId) => {
    const bundle = get().ensureBundle(communityId);
    const siblings = bundle.channels.filter(
      (c) => c.categoryId === categoryId && c.state !== "DELETED",
    );
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          channels: bundle.channels.map((c) =>
            c.id === channelId
              ? {
                  ...c,
                  categoryId,
                  position: nextPosition(siblings),
                  version: c.version + 1,
                }
              : c,
          ),
        },
      },
      lastNotice: "Channel moved to category (preview).",
    }));
    return { ok: true, message: "Moved." };
  },
  archiveChannel: (communityId, channelId) => {
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          channels: bundle.channels.map((c) =>
            c.id === channelId
              ? { ...c, state: "ARCHIVED" as const, version: c.version + 1 }
              : c,
          ),
        },
      },
      lastNotice: "Channel archived (read-only).",
    }));
    return { ok: true, message: "Archived." };
  },
  restoreChannel: (communityId, channelId) => {
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          channels: bundle.channels.map((c) =>
            c.id === channelId
              ? { ...c, state: "ACTIVE" as const, version: c.version + 1 }
              : c,
          ),
        },
      },
      lastNotice: "Channel restored.",
    }));
    return { ok: true, message: "Restored." };
  },
  softDeleteChannel: (communityId, channelId) => {
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          channels: bundle.channels.map((c) =>
            c.id === channelId
              ? { ...c, state: "DELETED" as const, version: c.version + 1 }
              : c,
          ),
        },
      },
      lastNotice: "Channel soft-deleted (hidden from tree).",
    }));
    return { ok: true, message: "Deleted." };
  },
};
});
