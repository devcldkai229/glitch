"use client";

/**
 * In-memory Notification Center preview. Refresh resets.
 * Not Notification Service.
 */

import { create } from "zustand";

import {
  cloneNotifications,
  clonePreferences,
} from "@/data/notification/fixtures";
import type {
  NotificationConnectionState,
  NotificationListFilter,
  NotificationPreference,
  NotificationPresentationFilter,
  PreferenceScopeType,
  SampleNotification,
} from "@/data/notification/types";
import {
  formatUnreadBadge,
  unreadCount,
} from "@/lib/notification/preference-resolve";

type PrefPatch = Partial<
  Pick<
    NotificationPreference,
    | "muteUntil"
    | "mentionsOnly"
    | "deliverInApp"
    | "deliverEmail"
    | "quietHours"
    | "digestMode"
  >
>;

type Store = {
  notifications: SampleNotification[];
  preferences: NotificationPreference[];
  listFilter: NotificationListFilter;
  presentationFilter: NotificationPresentationFilter;
  connectionState: NotificationConnectionState;
  selectedCommunityId: string | null;
  detailId: string | null;
  lastNotice: string | null;
  setListFilter: (f: NotificationListFilter) => void;
  setPresentationFilter: (f: NotificationPresentationFilter) => void;
  setConnectionState: (s: NotificationConnectionState) => void;
  setSelectedCommunityId: (id: string | null) => void;
  setDetailId: (id: string | null) => void;
  clearNotice: () => void;
  markRead: (id: string) => void;
  markAllRead: () => void;
  markCommunityRead: (communityId: string) => void;
  markChannelRead: (channelId: string) => void;
  dismiss: (id: string) => void;
  upsertPreference: (
    scope: PreferenceScopeType,
    ids: { communityId?: string | null; channelId?: string | null },
    patch: PrefPatch,
  ) => void;
  removeOverride: (
    scope: "COMMUNITY" | "CHANNEL",
    ids: { communityId: string; channelId?: string | null },
  ) => void;
  resetFixtures: () => void;
  markAllReadScenario: () => void;
  unreadTotal: () => number;
  unreadBadge: () => string | null;
  visibleNotifications: () => SampleNotification[];
};

function visible(
  items: SampleNotification[],
  listFilter: NotificationListFilter,
  presentation: NotificationPresentationFilter,
): SampleNotification[] {
  return items
    .filter((n) => n.state !== "CANCELLED")
    .filter((n) => (listFilter === "unread" ? n.readAt == null : true))
    .filter((n) => {
      if (presentation === "mentions") return n.type === "MENTION";
      if (presentation === "replies") return n.type === "REPLY";
      if (presentation === "community")
        return n.type === "SYSTEM" || n.type === "INVITE";
      return true;
    })
    .sort(
      (a, b) =>
        new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime(),
    );
}

export const useNotificationPreviewStore = create<Store>((set, get) => ({
  notifications: cloneNotifications(),
  preferences: clonePreferences(),
  listFilter: "all",
  presentationFilter: "all",
  connectionState: "CONNECTED",
  selectedCommunityId: "cw-signal-lab",
  detailId: null,
  lastNotice: null,
  setListFilter: (f) => set({ listFilter: f }),
  setPresentationFilter: (f) => set({ presentationFilter: f }),
  setConnectionState: (s) => set({ connectionState: s }),
  setSelectedCommunityId: (id) => set({ selectedCommunityId: id }),
  setDetailId: (id) => set({ detailId: id }),
  clearNotice: () => set({ lastNotice: null }),
  markRead: (id) => {
    const now = new Date().toISOString();
    set((s) => ({
      notifications: s.notifications.map((n) =>
        n.id === id && n.state !== "CANCELLED"
          ? { ...n, readAt: n.readAt ?? now, state: "READ" }
          : n,
      ),
    }));
  },
  markAllRead: () => {
    const now = new Date().toISOString();
    set((s) => ({
      notifications: s.notifications.map((n) =>
        n.state !== "CANCELLED" && n.readAt == null
          ? { ...n, readAt: now, state: "READ" }
          : n,
      ),
      lastNotice: "Marked all as read (local preview).",
    }));
  },
  markCommunityRead: (communityId) => {
    const now = new Date().toISOString();
    set((s) => ({
      notifications: s.notifications.map((n) =>
        n.communityId === communityId &&
        n.state !== "CANCELLED" &&
        n.readAt == null
          ? { ...n, readAt: now, state: "READ" }
          : n,
      ),
      lastNotice: "Marked community notifications as read (local).",
    }));
  },
  markChannelRead: (channelId) => {
    const now = new Date().toISOString();
    set((s) => ({
      notifications: s.notifications.map((n) =>
        n.channelId === channelId && n.state !== "CANCELLED" && n.readAt == null
          ? { ...n, readAt: now, state: "READ" }
          : n,
      ),
    }));
  },
  dismiss: (id) => {
    set((s) => ({
      notifications: s.notifications.map((n) =>
        n.id === id ? { ...n, state: "CANCELLED" as const } : n,
      ),
      lastNotice: "Dismissed (CANCELLED) — local N2 preview.",
      detailId: s.detailId === id ? null : s.detailId,
    }));
  },
  upsertPreference: (scope, ids, patch) => {
    set((s) => {
      const communityId =
        scope === "GLOBAL" ? null : (ids.communityId ?? null);
      const channelId = scope === "CHANNEL" ? (ids.channelId ?? null) : null;
      const idx = s.preferences.findIndex(
        (p) =>
          p.scopeType === scope &&
          p.communityId === communityId &&
          p.channelId === channelId,
      );
      if (idx >= 0) {
        const next = [...s.preferences];
        const cur = next[idx]!;
        next[idx] = {
          ...cur,
          ...patch,
          version: cur.version + 1,
        };
        return {
          preferences: next,
          lastNotice: `Updated ${scope} preference (local).`,
        };
      }
      const row: NotificationPreference = {
        id: `pref-${scope.toLowerCase()}-${communityId ?? "g"}-${channelId ?? "x"}-${Date.now().toString(36)}`,
        scopeType: scope,
        communityId,
        channelId,
        muteUntil: patch.muteUntil ?? null,
        mentionsOnly: patch.mentionsOnly ?? false,
        deliverInApp: patch.deliverInApp ?? true,
        deliverEmail: patch.deliverEmail ?? false,
        quietHours: patch.quietHours ?? null,
        digestMode: patch.digestMode ?? "OFF",
        version: 1,
      };
      return {
        preferences: [...s.preferences, row],
        lastNotice: `Created ${scope} override (local).`,
      };
    });
  },
  removeOverride: (scope, ids) => {
    set((s) => ({
      preferences: s.preferences.filter(
        (p) =>
          !(
            p.scopeType === scope &&
            p.communityId === ids.communityId &&
            (scope === "COMMUNITY" || p.channelId === (ids.channelId ?? null))
          ),
      ),
      lastNotice: `Removed ${scope} override — inherits parent (local).`,
    }));
  },
  resetFixtures: () =>
    set({
      notifications: cloneNotifications(),
      preferences: clonePreferences(),
      listFilter: "all",
      presentationFilter: "all",
      connectionState: "CONNECTED",
      detailId: null,
      lastNotice: "Fixtures restored.",
    }),
  markAllReadScenario: () => {
    get().markAllRead();
  },
  unreadTotal: () => unreadCount(get().notifications),
  unreadBadge: () => formatUnreadBadge(unreadCount(get().notifications)),
  visibleNotifications: () =>
    visible(
      get().notifications,
      get().listFilter,
      get().presentationFilter,
    ),
}));
