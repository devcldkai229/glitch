"use client";

import Link from "next/link";
import {
  Ban,
  ClipboardList,
  Crown,
  ImageIcon,
  Inbox,
  KeyRound,
  ScrollText,
  Settings,
  Shield,
  Sparkles,
  TriangleAlert,
  UserCog,
  Users,
  WalletCards,
} from "lucide-react";

import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import {
  canBanMembers,
  canCreateInvite,
  canManageCommunity,
  canManageInvites,
  canManageMembersBit,
  canManageRoles,
  canModerateMembers,
  canViewAuditLog,
} from "@/lib/community/permissions";

const LINKS = [
  {
    href: "general",
    label: "General",
    hint: "Name, slug, visibility",
    icon: Settings,
    gate: "manage" as const,
  },
  {
    href: "appearance",
    label: "Appearance",
    hint: "Cover & icon preview",
    icon: ImageIcon,
    gate: "manage" as const,
  },
  {
    href: "rules",
    label: "Rules",
    hint: "Guidelines editor",
    icon: ScrollText,
    gate: "manage" as const,
  },
  {
    href: "roles",
    label: "Roles & permissions",
    hint: "Hierarchy, bits, compare",
    icon: Shield,
    gate: "roles" as const,
  },
  {
    href: "join-requests",
    label: "Join requests",
    hint: "APPROVAL queue",
    icon: Inbox,
    gate: "members" as const,
  },
  {
    href: "invites",
    label: "Invites",
    hint: "Create, revoke, redemptions",
    icon: KeyRound,
    gate: "invites" as const,
  },
  {
    href: "simulator",
    label: "Permission simulator",
    hint: "View as member",
    icon: Sparkles,
    gate: "simulator" as const,
  },
  {
    href: "moderation",
    label: "Moderation",
    hint: "Timeout & kick",
    icon: UserCog,
    gate: "mod" as const,
  },
  {
    href: "bans",
    label: "Bans",
    hint: "Active + history",
    icon: Ban,
    gate: "ban" as const,
  },
  {
    href: "audit",
    label: "Audit log",
    hint: "Chronological events",
    icon: ClipboardList,
    gate: "audit" as const,
  },
  {
    href: "ownership",
    label: "Ownership",
    hint: "Transfer propose / accept",
    icon: Crown,
    gate: "owner" as const,
  },
  {
    href: "membership",
    label: "Membership",
    hint: "Plans, usage, invoices (preview)",
    icon: WalletCards,
    gate: "owner" as const,
  },
  {
    href: "advanced",
    label: "Advanced",
    hint: "Archive & danger zone",
    icon: TriangleAlert,
    gate: "owner" as const,
  },
];

export function SettingsHub({ community }: { community: CommunityWorld }) {
  const { live, can, persona, liveBits } = useLiveCommunityGate();
  const base = `/app/communities/${community.slug}/settings`;
  const isOwnerLive =
    live &&
    Boolean(liveBits?.length) &&
    can("MANAGE_COMMUNITY") &&
    can("MANAGE_ROLES") &&
    can("BAN_MEMBERS");

  function allowed(gate: (typeof LINKS)[number]["gate"]) {
    if (gate === "simulator") return !live;
    if (live) {
      if (gate === "owner") return isOwnerLive || can("MANAGE_COMMUNITY");
      if (gate === "manage") return can("MANAGE_COMMUNITY");
      if (gate === "roles") return can("MANAGE_ROLES");
      if (gate === "members") return can("MANAGE_MEMBERS");
      if (gate === "mod") return can("MODERATE_MEMBERS");
      if (gate === "ban") return can("BAN_MEMBERS");
      if (gate === "invites")
        return can("CREATE_INVITE") || can("MANAGE_INVITES");
      if (gate === "audit") return can("VIEW_AUDIT_LOG");
      return false;
    }
    if (persona === "owner") return true;
    if (gate === "owner") return false;
    if (gate === "manage") return canManageCommunity(persona);
    if (gate === "roles") return canManageRoles(persona);
    if (gate === "members") return canManageMembersBit(persona);
    if (gate === "mod") return canModerateMembers(persona);
    if (gate === "ban") return canBanMembers(persona);
    if (gate === "invites")
      return canCreateInvite(persona) || canManageInvites(persona);
    if (gate === "audit") return canViewAuditLog(persona);
    return false;
  }

  return (
    <div className="mx-auto max-w-2xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Community settings
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        Admin, people, and lifecycle for {community.name}
        {live ? " — live permissions from Community." : " — local preview."}
      </p>
      <ul className="mt-8 space-y-2">
        <li>
          <Link
            href={`/app/communities/${community.slug}/members`}
            className="flex items-center gap-3 rounded-xl border border-glitch-border/70 px-4 py-3 hover:bg-glitch-surface/40"
          >
            <Users className="size-5 text-glitch-accent" aria-hidden />
            <span>
              <span className="block font-medium text-glitch-text">Members</span>
              <span className="text-xs text-glitch-muted">Directory & detail</span>
            </span>
          </Link>
        </li>
        {LINKS.filter((l) => allowed(l.gate)).map((l) => (
          <li key={l.href}>
            <Link
              href={`${base}/${l.href}`}
              className="flex items-center gap-3 rounded-xl border border-glitch-border/70 px-4 py-3 hover:bg-glitch-surface/40"
            >
              <l.icon className="size-5 text-glitch-accent" aria-hidden />
              <span>
                <span className="block font-medium text-glitch-text">
                  {l.label}
                </span>
                <span className="text-xs text-glitch-muted">{l.hint}</span>
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}
