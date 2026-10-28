"use client";

/**
 * CE04 community admin — settings, invites, ownership, lifecycle, audit.
 * Lost on refresh. Not Community Service authority.
 */

import { create } from "zustand";

import {
  ADMIN_BUNDLES,
  emptyAdminBundle,
  initialAdminBundle,
  OWNER_IDS,
} from "@/data/community/admin-fixtures";
import type {
  AuditEvent,
  CommunityAdminBundle,
  CommunitySettingsDraft,
  ManagedInvite,
  OwnershipTransfer,
} from "@/data/community/types";
import {
  applyDraftToMeta,
  isStaleVersion,
  validateSettingsDraft,
} from "@/lib/community/admin-settings";
import {
  createManagedInvite,
  refreshInviteStatus,
  revokeInvite,
} from "@/lib/community/invites-admin";
import {
  canArchive,
  canDelete,
  canRestore,
} from "@/lib/community/lifecycle";
import {
  acceptTransfer,
  cancelTransfer,
  canProposeTransfer,
  findPendingTransfer,
  proposeTransfer,
} from "@/lib/community/ownership";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";

function cloneBundles(): Record<string, CommunityAdminBundle> {
  if (isCommunityLive()) return {};
  const map: Record<string, CommunityAdminBundle> = {};
  for (const b of ADMIN_BUNDLES) {
    const copy = initialAdminBundle(b.meta.communityId);
    if (copy) map[b.meta.communityId] = copy;
  }
  return map;
}

function appendAudit(
  bundle: CommunityAdminBundle,
  partial: Omit<AuditEvent, "id" | "communityId" | "createdAt"> & {
    createdAt?: string;
  },
): CommunityAdminBundle {
  const ev: AuditEvent = {
    id: `aud-${bundle.meta.communityId}-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
    communityId: bundle.meta.communityId,
    createdAt: partial.createdAt ?? new Date().toISOString(),
    actorId: partial.actorId,
    actorLabel: partial.actorLabel,
    action: partial.action,
    resourceType: partial.resourceType,
    resourceId: partial.resourceId,
    summary: partial.summary,
  };
  return { ...bundle, audit: [ev, ...bundle.audit] };
}

function syncPreviewMeta(bundle: CommunityAdminBundle) {
  const { meta } = bundle;
  useCommunityPreviewStore.setState((s) => ({
    worlds: s.worlds.map((w) =>
      w.id === meta.communityId
        ? {
            ...w,
            name: meta.name,
            slug: meta.slug,
            description: meta.description,
            visibility: meta.visibility,
            joinPolicy: meta.joinPolicy,
            rules: [...meta.rules],
            coverImage: meta.coverImage,
            iconImage: meta.iconImage,
          }
        : w,
    ),
  }));
}

type AdminState = {
  bundles: Record<string, CommunityAdminBundle>;
  lastNotice: string | null;
  ensureBundle: (communityId: string) => CommunityAdminBundle;
  getBundle: (communityId: string) => CommunityAdminBundle | undefined;
  saveSettings: (
    communityId: string,
    draft: CommunitySettingsDraft,
    actorLabel: string,
  ) => { ok: boolean; message: string };
  bumpVersionForStaleDemo: (communityId: string) => void;
  createInvite: (
    communityId: string,
    opts: {
      maxUses: number | null;
      expiresAt: string | null;
      requireApproval: boolean;
      creatorId: string;
      actorLabel: string;
    },
  ) => { ok: boolean; message: string; rawCode?: string; inviteId?: string };
  revokeInvite: (
    communityId: string,
    inviteId: string,
    actorLabel: string,
  ) => { ok: boolean; message: string };
  clearRevealedCode: (communityId: string, inviteId: string) => void;
  proposeOwnership: (
    communityId: string,
    toUserId: string,
    actorLabel: string,
  ) => { ok: boolean; message: string };
  acceptOwnership: (
    communityId: string,
    actorUserId: string,
    actorLabel: string,
  ) => { ok: boolean; message: string };
  cancelOwnership: (
    communityId: string,
    actorUserId: string,
    actorLabel: string,
  ) => { ok: boolean; message: string };
  archiveCommunity: (
    communityId: string,
    isOwner: boolean,
    actorLabel: string,
  ) => { ok: boolean; message: string };
  restoreCommunity: (
    communityId: string,
    isOwner: boolean,
    actorLabel: string,
  ) => { ok: boolean; message: string };
  deleteCommunity: (
    communityId: string,
    isOwner: boolean,
    confirmName: string,
    actorLabel: string,
  ) => { ok: boolean; message: string };
  resetBundle: (communityId: string) => void;
};

export const useCommunityAdminStore = create<AdminState>((set, get) => ({
  bundles: cloneBundles(),
  lastNotice: null,

  ensureBundle: (communityId) => {
    const existing = get().bundles[communityId];
    if (existing) return existing;
    if (!isCommunityLive()) {
      const fromSeed = initialAdminBundle(communityId);
      if (fromSeed) {
        set((s) => ({
          bundles: { ...s.bundles, [communityId]: fromSeed },
        }));
        return fromSeed;
      }
    }
    const world = useCommunityPreviewStore.getState().getById(communityId);
    const empty = emptyAdminBundle(communityId, {
      name: world?.name ?? "Community",
      slug: world?.slug ?? communityId,
      description: world?.description ?? "",
      coverImage: world?.coverImage ?? "/topics/tech.programming.webp",
      ownerUserId: isCommunityLive()
        ? ""
        : (OWNER_IDS[communityId] ?? `wm-owner-${communityId.slice(-4)}`),
    });
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: empty },
    }));
    return empty;
  },

  getBundle: (communityId) => get().bundles[communityId],

  saveSettings: (communityId, draft, actorLabel) => {
    const bundle = get().ensureBundle(communityId);
    const validation = validateSettingsDraft(draft);
    if (!validation.ok) {
      const msg =
        validation.nameError ?? validation.slugError ?? "Invalid settings.";
      set({ lastNotice: msg });
      return { ok: false, message: msg };
    }
    if (isStaleVersion(draft, bundle.meta)) {
      const msg =
        "Settings changed elsewhere (stale version). Reload draft and try again.";
      set({ lastNotice: msg });
      return { ok: false, message: msg };
    }
    const nextMeta = applyDraftToMeta(bundle.meta, draft);
    let next = { ...bundle, meta: nextMeta };
    next = appendAudit(next, {
      actorId: nextMeta.ownerUserId,
      actorLabel,
      action: "community.settings_updated",
      resourceType: "community",
      resourceId: communityId,
      summary: `Updated general settings (v${nextMeta.version})`,
    });
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: "Settings saved (local preview).",
    }));
    syncPreviewMeta(next);
    return { ok: true, message: "Settings saved (local preview)." };
  },

  bumpVersionForStaleDemo: (communityId) => {
    const bundle = get().ensureBundle(communityId);
    const next = {
      ...bundle,
      meta: { ...bundle.meta, version: bundle.meta.version + 1 },
    };
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: "Version bumped (stale-conflict demo).",
    }));
  },

  createInvite: (communityId, opts) => {
    const bundle = get().ensureBundle(communityId);
    const { invite, rawCode } = createManagedInvite({
      communityId,
      creatorId: opts.creatorId,
      maxUses: opts.maxUses,
      expiresAt: opts.expiresAt,
      requireApproval: opts.requireApproval,
    });
    let next: CommunityAdminBundle = {
      ...bundle,
      invites: [invite, ...bundle.invites],
      revealedCodes: { ...bundle.revealedCodes, [invite.id]: rawCode },
    };
    next = appendAudit(next, {
      actorId: opts.creatorId,
      actorLabel: opts.actorLabel,
      action: "invite.created",
      resourceType: "invite",
      resourceId: invite.id,
      summary: `Created invite ${invite.codePrefix}…`,
    });
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: "Invite created — copy the code now; it won’t be shown again.",
    }));
    return {
      ok: true,
      message: "Invite created.",
      rawCode,
      inviteId: invite.id,
    };
  },

  revokeInvite: (communityId, inviteId, actorLabel) => {
    const bundle = get().ensureBundle(communityId);
    const inv = bundle.invites.find((i) => i.id === inviteId);
    if (!inv) {
      return { ok: false, message: "Invite not found." };
    }
    if (inv.status !== "ACTIVE") {
      return { ok: false, message: "Invite is not active." };
    }
    const updated = revokeInvite(inv);
    let next: CommunityAdminBundle = {
      ...bundle,
      invites: bundle.invites.map((i) => (i.id === inviteId ? updated : i)),
    };
    next = appendAudit(next, {
      actorId: bundle.meta.ownerUserId,
      actorLabel,
      action: "invite.revoked",
      resourceType: "invite",
      resourceId: inviteId,
      summary: `Revoked invite ${inv.codePrefix}…`,
    });
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: "Invite revoked.",
    }));
    return { ok: true, message: "Invite revoked." };
  },

  clearRevealedCode: (communityId, inviteId) => {
    const bundle = get().ensureBundle(communityId);
    const rest = { ...bundle.revealedCodes };
    delete rest[inviteId];
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: { ...bundle, revealedCodes: rest },
      },
    }));
  },

  proposeOwnership: (communityId, toUserId, actorLabel) => {
    const bundle = get().ensureBundle(communityId);
    const people = useCommunityPeopleStore.getState().ensureBundle(communityId);
    const recipient = people.members.find((m) => m.id === toUserId);
    const eligibility = canProposeTransfer({
      actorIsOwner: true,
      recipient,
      ownerUserId: bundle.meta.ownerUserId,
      transfers: bundle.transfers,
    });
    if (!eligibility.ok) {
      const msg =
        eligibility.reason === "pending_exists"
          ? "A pending transfer already exists."
          : eligibility.reason === "self"
            ? "Cannot transfer to yourself."
            : eligibility.reason === "banned"
              ? "Recipient is banned."
              : eligibility.reason === "not_active"
                ? "Recipient must be an ACTIVE member."
                : "Recipient is not eligible.";
      set({ lastNotice: msg });
      return { ok: false, message: msg };
    }
    const xfer = proposeTransfer({
      communityId,
      fromUserId: bundle.meta.ownerUserId,
      toUserId,
      version: bundle.meta.version,
    });
    let next: CommunityAdminBundle = {
      ...bundle,
      transfers: [xfer, ...bundle.transfers],
    };
    next = appendAudit(next, {
      actorId: bundle.meta.ownerUserId,
      actorLabel,
      action: "ownership.proposed",
      resourceType: "ownership_transfer",
      resourceId: xfer.id,
      summary: `Proposed ownership transfer to ${recipient?.displayName ?? toUserId}`,
    });
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: "Ownership transfer proposed (PENDING).",
    }));
    return { ok: true, message: "Ownership transfer proposed." };
  },

  acceptOwnership: (communityId, actorUserId, actorLabel) => {
    const bundle = get().ensureBundle(communityId);
    const pending = findPendingTransfer(bundle.transfers);
    if (!pending) {
      return { ok: false, message: "No pending transfer." };
    }
    const result = acceptTransfer(pending, actorUserId);
    if (!result.ok) {
      const msg =
        result.reason === "not_recipient"
          ? "Only the recipient can accept."
          : result.reason === "expired"
            ? "Transfer expired."
            : "Transfer is not pending.";
      set({ lastNotice: msg });
      return { ok: false, message: msg };
    }
    let next: CommunityAdminBundle = {
      ...bundle,
      meta: { ...bundle.meta, ownerUserId: actorUserId, version: bundle.meta.version + 1 },
      transfers: bundle.transfers.map((t) =>
        t.id === pending.id ? result.transfer : t,
      ),
    };
    next = appendAudit(next, {
      actorId: actorUserId,
      actorLabel,
      action: "ownership.accepted",
      resourceType: "ownership_transfer",
      resourceId: pending.id,
      summary: "Ownership transfer accepted",
    });
    // Flip isOwner on people members
    useCommunityPeopleStore.setState((s) => {
      const pb = s.bundles[communityId];
      if (!pb) return s;
      return {
        bundles: {
          ...s.bundles,
          [communityId]: {
            ...pb,
            members: pb.members.map((m) => ({
              ...m,
              isOwner: m.id === actorUserId,
            })),
          },
        },
      };
    });
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: "Ownership transferred (local preview).",
    }));
    return { ok: true, message: "Ownership transferred." };
  },

  cancelOwnership: (communityId, actorUserId, actorLabel) => {
    const bundle = get().ensureBundle(communityId);
    const pending = findPendingTransfer(bundle.transfers);
    if (!pending) {
      return { ok: false, message: "No pending transfer." };
    }
    const result = cancelTransfer(pending, actorUserId);
    if (!result.ok) {
      const msg =
        result.reason === "not_initiator"
          ? "Only the initiator can cancel."
          : "Transfer is not pending.";
      set({ lastNotice: msg });
      return { ok: false, message: msg };
    }
    let next: CommunityAdminBundle = {
      ...bundle,
      transfers: bundle.transfers.map((t) =>
        t.id === pending.id ? result.transfer : t,
      ),
    };
    next = appendAudit(next, {
      actorId: actorUserId,
      actorLabel,
      action: "ownership.cancelled",
      resourceType: "ownership_transfer",
      resourceId: pending.id,
      summary: "Ownership transfer cancelled",
    });
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: "Transfer cancelled.",
    }));
    return { ok: true, message: "Transfer cancelled." };
  },

  archiveCommunity: (communityId, isOwner, actorLabel) => {
    const bundle = get().ensureBundle(communityId);
    const result = canArchive(bundle.meta.lifecycleState, isOwner);
    if (!result.ok) {
      const msg =
        result.reason === "not_owner"
          ? "Only the owner can archive."
          : "Cannot archive from current state.";
      set({ lastNotice: msg });
      return { ok: false, message: msg };
    }
    let next: CommunityAdminBundle = {
      ...bundle,
      meta: { ...bundle.meta, lifecycleState: result.next },
    };
    next = appendAudit(next, {
      actorId: bundle.meta.ownerUserId,
      actorLabel,
      action: "community.archived",
      resourceType: "community",
      resourceId: communityId,
      summary: "Community archived (read-only preview)",
    });
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: "Community archived.",
    }));
    return { ok: true, message: "Community archived." };
  },

  restoreCommunity: (communityId, isOwner, actorLabel) => {
    const bundle = get().ensureBundle(communityId);
    const result = canRestore(bundle.meta.lifecycleState, isOwner);
    if (!result.ok) {
      const msg =
        result.reason === "not_owner"
          ? "Only the owner can restore."
          : "Cannot restore from current state.";
      set({ lastNotice: msg });
      return { ok: false, message: msg };
    }
    let next: CommunityAdminBundle = {
      ...bundle,
      meta: { ...bundle.meta, lifecycleState: result.next },
    };
    next = appendAudit(next, {
      actorId: bundle.meta.ownerUserId,
      actorLabel,
      action: "community.restored",
      resourceType: "community",
      resourceId: communityId,
      summary: "Community restored to ACTIVE",
    });
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: "Community restored.",
    }));
    return { ok: true, message: "Community restored." };
  },

  deleteCommunity: (communityId, isOwner, confirmName, actorLabel) => {
    const bundle = get().ensureBundle(communityId);
    const result = canDelete(
      bundle.meta.lifecycleState,
      isOwner,
      confirmName,
      bundle.meta.name,
    );
    if (!result.ok) {
      const msg =
        result.reason === "not_owner"
          ? "Only the owner can delete."
          : result.reason === "confirm_mismatch"
            ? "Type the exact community name to confirm."
            : "Cannot delete from current state.";
      set({ lastNotice: msg });
      return { ok: false, message: msg };
    }
    let next: CommunityAdminBundle = {
      ...bundle,
      meta: { ...bundle.meta, lifecycleState: result.next },
    };
    next = appendAudit(next, {
      actorId: bundle.meta.ownerUserId,
      actorLabel,
      action: "community.deleting",
      resourceType: "community",
      resourceId: communityId,
      summary: "Delete requested — local DELETING demo state (no erase)",
    });
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: next },
      lastNotice: "Community marked DELETING (demo — use Reset fixture).",
    }));
    return { ok: true, message: "Marked DELETING." };
  },

  resetBundle: (communityId) => {
    const fresh = initialAdminBundle(communityId);
    if (!fresh) return;
    set((s) => ({
      bundles: { ...s.bundles, [communityId]: fresh },
      lastNotice: "Admin fixtures reset for this community.",
    }));
    syncPreviewMeta(fresh);
  },
}));

export function listInvitesFresh(
  invites: ManagedInvite[],
  now?: Date,
): ManagedInvite[] {
  return invites.map((i) => refreshInviteStatus(i, now));
}

export function getPendingTransfer(
  transfers: OwnershipTransfer[],
): OwnershipTransfer | undefined {
  return findPendingTransfer(transfers);
}
