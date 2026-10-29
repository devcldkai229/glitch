"use client";

/**
 * In-memory Community CE01 state. Survives client navigations; lost on full refresh.
 * Not Identity session. Not Community Service.
 */

import { create } from "zustand";

import {
  COMMUNITY_WORLDS,
  INITIAL_MEMBERSHIP,
} from "@/data/community/fixtures";
import type {
  CommunityWorld,
  CreateCommunityDraft,
  MembershipStatus,
} from "@/data/community/types";
import { attemptInviteRedeem, attemptJoin } from "@/lib/community/membership";
import { inviteByCode } from "@/data/community/fixtures";
import { isValidCommunitySlug, normalizeCommunitySlug } from "@/lib/community/slug";

type CommunityPreviewState = {
  worlds: CommunityWorld[];
  membership: Record<string, MembershipStatus>;
  lastMessage: string | null;
  clearMessage: () => void;
  membershipOf: (communityId: string) => MembershipStatus;
  getBySlug: (slug: string) => CommunityWorld | undefined;
  getById: (id: string) => CommunityWorld | undefined;
  join: (communityId: string) => { ok: boolean; message: string };
  redeemInvite: (code: string) => { ok: boolean; message: string; communityId?: string };
  createCommunity: (draft: CreateCommunityDraft) => { ok: boolean; message: string; community?: CommunityWorld };
};

function newId(): string {
  return `cw-demo-${Math.random().toString(36).slice(2, 10)}`;
}

export const useCommunityPreviewStore = create<CommunityPreviewState>((set, get) => ({
  worlds: COMMUNITY_WORLDS.map((c) => ({ ...c })),
  membership: { ...INITIAL_MEMBERSHIP },
  lastMessage: null,
  clearMessage: () => set({ lastMessage: null }),
  membershipOf: (communityId) => get().membership[communityId] ?? "NONE",
  getBySlug: (slug) => get().worlds.find((c) => c.slug === slug),
  getById: (id) => get().worlds.find((c) => c.id === id),
  join: (communityId) => {
    const community = get().getById(communityId);
    if (!community) {
      return { ok: false, message: "Community not found." };
    }
    const current = get().membershipOf(communityId);
    const outcome = attemptJoin(community, current);
    if (!outcome.ok) {
      set({ lastMessage: outcome.reason });
      return { ok: false, message: outcome.reason };
    }
    set((s) => ({
      membership: { ...s.membership, [communityId]: outcome.next },
      worlds: s.worlds.map((w) =>
        w.id === communityId && outcome.next === "ACTIVE"
          ? { ...w, memberCount: w.memberCount + 1 }
          : w,
      ),
      lastMessage: outcome.message,
    }));
    return { ok: true, message: outcome.message };
  },
  redeemInvite: (code) => {
    const invite = inviteByCode(code);
    if (!invite) {
      const msg = "Unknown invite code.";
      set({ lastMessage: msg });
      return { ok: false, message: msg };
    }
    const community = get().getById(invite.communityId);
    if (!community) {
      const msg = "Invite points to a missing community.";
      set({ lastMessage: msg });
      return { ok: false, message: msg };
    }
    const current = get().membershipOf(community.id);
    const outcome = attemptInviteRedeem(invite, community, current);
    if (!outcome.ok) {
      set({ lastMessage: outcome.reason });
      return { ok: false, message: outcome.reason };
    }
    set((s) => ({
      membership: { ...s.membership, [community.id]: outcome.next },
      worlds: s.worlds.map((w) =>
        w.id === community.id && outcome.next === "ACTIVE"
          ? { ...w, memberCount: w.memberCount + 1 }
          : w,
      ),
      lastMessage: outcome.message,
    }));
    return { ok: true, message: outcome.message, communityId: community.id };
  },
  createCommunity: (draft) => {
    const slug = normalizeCommunitySlug(draft.slug || draft.name);
    if (!draft.name.trim()) {
      return { ok: false, message: "Name is required." };
    }
    if (!isValidCommunitySlug(slug)) {
      return {
        ok: false,
        message: "Slug must be 2–48 chars: lowercase letters, numbers, hyphens.",
      };
    }
    if (get().worlds.some((w) => w.slug === slug)) {
      return {
        ok: false,
        message: "That slug is already used in this preview session.",
      };
    }
    const id = newId();
    const community: CommunityWorld = {
      id,
      slug,
      name: draft.name.trim(),
      description: draft.description.trim() || "A new GLITCH community (preview).",
      lettermark: draft.name.trim().charAt(0).toUpperCase() || "G",
      accent: "workshop",
      visibility: draft.visibility,
      joinPolicy: draft.joinPolicy,
      memberCount: 1,
      memberLimit: null,
      topicKeys: ["tech"],
      topicCategory: "technology",
      coverImage: draft.coverPreview || "/topics/tech.webp",
      iconImage: draft.iconPreview || undefined,
      rules: ["Be kind.", "Stay on topic.", "Owners set the rest later."],
      publicChannels: [
        { id: `${id}-general`, name: "general", slug: "general", channelType: "TEXT" },
        {
          id: `${id}-announce`,
          name: "announcements",
          slug: "announcements",
          channelType: "ANNOUNCEMENT",
        },
      ],
      demoCreated: true,
    };
    set((s) => ({
      worlds: [community, ...s.worlds],
      membership: { ...s.membership, [id]: "ACTIVE" },
      lastMessage: "Community created in preview memory (not persisted).",
    }));
    return { ok: true, message: "Created.", community };
  },
}));
