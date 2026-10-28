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
  CategoryNode,
  ChannelFormDraft,
  ChannelNode,
  CommunityWorkspaceBundle,
  PermissionBit,
  WorkspacePersonaKind,
} from "@/data/community/types";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { nextPosition } from "@/lib/community/channel-tree";
import { normalizeCommunitySlug, isValidCommunitySlug } from "@/lib/community/slug";
import { moveStep } from "@/lib/community/reorder";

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

export const useCommunityWorkspaceStore = create<WorkspaceState>((set, get) => ({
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
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          messages: bundle.messages.map((m) => {
            if (m.id !== messageId) return m;
            const existing = m.reactions.find((r) => r.emoji === emoji);
            if (!existing) {
              return {
                ...m,
                reactions: [...m.reactions, { emoji, count: 1, me: true }],
              };
            }
            if (existing.me) {
              const nextCount = existing.count - 1;
              return {
                ...m,
                reactions:
                  nextCount <= 0
                    ? m.reactions.filter((r) => r.emoji !== emoji)
                    : m.reactions.map((r) =>
                        r.emoji === emoji
                          ? { ...r, count: nextCount, me: false }
                          : r,
                      ),
              };
            }
            return {
              ...m,
              reactions: m.reactions.map((r) =>
                r.emoji === emoji
                  ? { ...r, count: r.count + 1, me: true }
                  : r,
              ),
            };
          }),
        },
      },
    }));
  },
  clearChannelUnread: (communityId, channelId) => {
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          channels: bundle.channels.map((c) =>
            c.id === channelId ? { ...c, unread: false } : c,
          ),
        },
      },
    }));
  },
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
}));
