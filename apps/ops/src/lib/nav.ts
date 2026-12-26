import {
  Activity, BadgeDollarSign, Bot, FileVideo, Gift, HeartPulse, Inbox, LayoutDashboard, LifeBuoy, Radio, ScrollText, Settings, ShieldAlert,
  ShieldCheck, Stamp, UsersRound, type LucideIcon,
} from "lucide-react";

import { APPROVER } from "./actions";

export type NavItem = { href: string; key: string; icon: LucideIcon; any: readonly string[]; group: "work" | "objects" | "business" | "platform" };

const ANYONE = ["case.case.read"];

/** Those who may ask for, decide or read approvals. */
export const APPROVALS = ["identity.staff.read", ...Object.keys(APPROVER), ...Object.values(APPROVER)];

/** Every area, with the permissions that open it. */
export const NAV: NavItem[] = [
  { href: "/", key: "overview", icon: LayoutDashboard, group: "work", any: ANYONE },
  { href: "/inbox", key: "inbox", icon: Inbox, group: "work", any: ANYONE },
  { href: "/access/approvals", key: "approvals", icon: Stamp, group: "work", any: APPROVALS },
  { href: "/support/cases", key: "cases", icon: LifeBuoy, group: "work", any: ANYONE },
  { href: "/users", key: "users", icon: UsersRound, group: "objects", any: ["identity.user.read"] },
  { href: "/communities", key: "communities", icon: Activity, group: "objects", any: ["community.community.read"] },
  { href: "/trust-safety/reports", key: "reports", icon: ShieldAlert, group: "business", any: ["messaging.report.read"] },
  { href: "/live", key: "live", icon: Radio, group: "business", any: ["broadcast.live.read"] },
  { href: "/content", key: "content", icon: FileVideo, group: "business", any: ["publishing.glint.read"] },
  { href: "/billing", key: "billing", icon: BadgeDollarSign, group: "business", any: ["payment.intent.read", "subscription.billing.read", "payment.deadletter.read"] },
  { href: "/commerce", key: "commerce", icon: Gift, group: "business", any: ["commerce.wallet.read", "commerce.deadletter.read", "cosmetics.catalog.read"] },
  { href: "/ai", key: "ai", icon: Bot, group: "business", any: ["ai.usage.read"] },
  { href: "/health", key: "health", icon: HeartPulse, group: "platform", any: ["platform.health.read", "platform.queue.read"] },
  { href: "/config", key: "config", icon: Settings, group: "platform", any: ["platform.config.read"] },
  { href: "/staff", key: "staff", icon: ShieldCheck, group: "platform", any: ["identity.staff.read"] },
  { href: "/audit", key: "audit", icon: ScrollText, group: "platform", any: ["audit.log.read_all", "audit.log.read_own"] },
];

export const GROUPS = ["work", "objects", "business", "platform"] as const;
