"use client";

import Link from "next/link";
import {
  Ban,
  Bot,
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
  type LucideIcon,
} from "lucide-react";

import type { CommunityWorld, PermissionBit } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { useT } from "@/i18n/provider";

type SettingsLink = {
  href: string;
  key: string;
  icon: LucideIcon;
  /** Shown when the caller holds any of these bits (#15). */
  anyOf: PermissionBit[];
};

/** Settings sections and the bits that open them (the hub and SettingsSectionGate). */
export const SETTINGS_SECTIONS: SettingsLink[] = [
  { href: "general", key: "general", icon: Settings, anyOf: ["MANAGE_COMMUNITY"] },
  { href: "appearance", key: "appearance", icon: ImageIcon, anyOf: ["MANAGE_COMMUNITY"] },
  { href: "rules", key: "rules", icon: ScrollText, anyOf: ["MANAGE_COMMUNITY"] },
  { href: "roles", key: "roles", icon: Shield, anyOf: ["MANAGE_ROLES"] },
  { href: "join-requests", key: "joinRequests", icon: Inbox, anyOf: ["MANAGE_MEMBERS"] },
  { href: "invites", key: "invites", icon: KeyRound, anyOf: ["CREATE_INVITE", "MANAGE_INVITES"] },
  { href: "moderation", key: "moderation", icon: UserCog, anyOf: ["MODERATE_MEMBERS", "KICK_MEMBERS", "MANAGE_MESSAGES", "MANAGE_COMMUNITY"] },
  { href: "bans", key: "bans", icon: Ban, anyOf: ["BAN_MEMBERS"] },
  { href: "audit", key: "audit", icon: ClipboardList, anyOf: ["VIEW_AUDIT_LOG"] },
  { href: "ownership", key: "ownership", icon: Crown, anyOf: ["MANAGE_COMMUNITY"] },
  { href: "ai", key: "ai", icon: Sparkles, anyOf: ["MANAGE_COMMUNITY"] },
  { href: "qa", key: "qa", icon: Bot, anyOf: ["MANAGE_COMMUNITY", "MANAGE_CHANNELS", "MANAGE_MESSAGES"] },
  { href: "membership", key: "membership", icon: WalletCards, anyOf: ["MANAGE_COMMUNITY"] },
  { href: "advanced", key: "advanced", icon: TriangleAlert, anyOf: ["MANAGE_COMMUNITY"] },
];

function HubLink({ href, icon: Icon, label, hint }: { href: string; icon: LucideIcon; label: string; hint: string }) {
  return (
    <Link
      href={href}
      className="flex items-center gap-3 rounded-xl border border-glitch-border/70 px-4 py-3 hover:bg-glitch-surface/40 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
    >
      <Icon className="size-5 text-glitch-accent" aria-hidden />
      <span>
        <span className="block font-medium text-glitch-text">{label}</span>
        <span className="text-xs text-glitch-muted">{hint}</span>
      </span>
    </Link>
  );
}

export function SettingsHub({ community }: { community: CommunityWorld }) {
  const { can } = useLiveCommunityGate();
  const t = useT();
  const base = `/app/communities/${community.slug}/settings`;

  return (
    <div className="mx-auto max-w-2xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">{t("communitySettings.title")}</h1>
      <p className="mt-2 text-sm text-glitch-muted">{t("communitySettings.subtitle", { name: community.name })}</p>
      <ul className="mt-8 space-y-2">
        <li>
          <HubLink
            href={`/app/communities/${community.slug}/members`}
            icon={Users}
            label={t("communitySettings.links.members.label")}
            hint={t("communitySettings.links.members.hint")}
          />
        </li>
        {SETTINGS_SECTIONS.filter((l) => l.anyOf.some((bit) => can(bit))).map((l) => (
          <li key={l.href}>
            <HubLink
              href={`${base}/${l.href}`}
              icon={l.icon}
              label={t(`communitySettings.links.${l.key}.label`)}
              hint={t(`communitySettings.links.${l.key}.hint`)}
            />
          </li>
        ))}
      </ul>
    </div>
  );
}
