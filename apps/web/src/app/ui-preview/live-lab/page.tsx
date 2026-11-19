"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useTheme } from "next-themes";
import { notFound, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState, useSyncExternalStore } from "react";

import { RailCommunities } from "@/components/app-shell/rail-communities";
import { ThemeToggle } from "@/components/common/theme-toggle";
import { LiveNotificationCenter } from "@/components/notification/live-notification-center";
import { LivePreferencesPanel } from "@/components/notification/live-preferences-panel";
import { LiveBillingView } from "@/components/subscription/live-billing-view";
import { TooltipProvider } from "@/components/ui/tooltip";
import { bffKeys } from "@/lib/bff/query-keys";
import type { ShellDto } from "@/lib/bff/shell-shape";
import type { NotificationPageWire } from "@/lib/notification/live";
import type { BillingWire, PlanWire } from "@/lib/subscription/live";

/**
 * DEV design lab for the live screens: the query cache is seeded with sample
 * data, so nothing calls a backend. Public like the other /ui-preview labs;
 * it never shows real user data. `?view=billing|notifications|settings&theme=light`.
 */

const now = Date.now();
const ago = (min: number) => new Date(now - min * 60_000).toISOString();

const SHELL: ShellDto = {
  me: { id: "u-me", handle: "kai", displayName: "Kai Nguyen", status: "ACTIVE", avatarKind: "DICEBEAR", avatarStyle: "critters", avatarSeed: "aurora", avatarObjectKey: null, onboardingCompleted: true },
  communities: [
    { id: "c1", slug: "pixel-forge", name: "Pixel Forge", memberCount: 1840, iconObjectKey: null, mentions: 3, channelMentions: {} },
    { id: "c2", slug: "signal-lab", name: "Signal Lab", memberCount: 412, iconObjectKey: null, mentions: 0, channelMentions: {} },
    { id: "c3", slug: "orbit-ai", name: "Orbit AI", memberCount: 9020, iconObjectKey: null, mentions: 12, channelMentions: {} },
    { id: "c4", slug: "type-atelier", name: "Type Atelier", memberCount: 77, iconObjectKey: null, mentions: 0, channelMentions: {} },
  ],
  notifications: { unread: 4, capped: false },
  plan: { code: "PLUS", name: "Plus", status: "ACTIVE", tierRank: 10 },
  errors: {},
};

const n = (id: string, type: "MENTION" | "REPLY" | "SYSTEM", actor: string | null, community: string, min: number, preview: string | null, read: boolean, title: string | null = null) => ({
  id, type, community_id: community, channel_id: "ch", actor_user_id: actor, object_type: type === "SYSTEM" ? "community" : "message",
  object_id: "m", object_seq: 4, thread_id: null, title, body_preview: preview, read, read_at: read ? ago(1) : null, created_at: ago(min),
});

const NOTIFS: NotificationPageWire = {
  items: [
    n("n1", "MENTION", "u1", "c1", 3, "@kai can you review the new sprite sheet before tonight's build?", false),
    n("n2", "REPLY", "u2", "c3", 42, "Agreed — the eval numbers look much better with the new prompt.", false),
    n("n3", "MENTION", "u3", "c3", 130, "Shoutout to @kai for the benchmark harness 🎉", false),
    n("n4", "SYSTEM", null, "c2", 60 * 26, null, true, "community.ownership_transferred"),
    n("n5", "REPLY", "u1", "c1", 60 * 30, "Pushed a fix, let me know if the palette still looks off.", true),
    n("n6", "MENTION", "u4", "c4", 60 * 24 * 4, "@kai the kerning on the hero title is perfect now.", true),
  ],
  next_cursor: null,
  profiles: {
    u1: { displayName: "Linh Tran", handle: "linh", avatarSeed: "ember" },
    u2: { displayName: "Marco Diaz", handle: "marco", avatarSeed: "nexus" },
    u3: { displayName: "Aiko Sato", handle: "aiko", avatarSeed: "quartz" },
    u4: { displayName: "Sam Lee", handle: "sam", avatarSeed: null },
  },
};

const plan = (code: string, name: string, rank: number, price: number, trial: number | null, ents: PlanWire["entitlements"]): PlanWire => ({
  code, name, scope: "USER", tier_rank: rank, billing_period: "MONTHLY", price_minor: price, currency: "USD", trial_days: trial, entitlements: ents,
});
const FREE = plan("FREE", "Free", 0, 0, null, [
  { feature: "community.owned_max", enabled: true, limit: 5, period: null },
  { feature: "ai.tokens_month", enabled: false, limit: 0, period: "MONTH" },
]);
const PLUS = plan("PLUS", "Plus", 10, 499, 14, [
  { feature: "community.owned_max", enabled: true, limit: 50, period: null },
  { feature: "ai.tokens_month", enabled: true, limit: 200000, period: "MONTH" },
]);
const PRO = plan("PRO", "Pro", 20, 1299, null, [
  { feature: "community.owned_max", enabled: true, limit: null, period: null },
  { feature: "ai.tokens_month", enabled: true, limit: 2000000, period: "MONTH" },
]);

const BILLING: BillingWire = {
  scope: "USER",
  overview: {
    subscription: {
      id: "s1", status: "ACTIVE", plan: PLUS, current_period_end: new Date(now + 12 * 86_400_000).toISOString(), trial_end: null,
      grace_until: null, cancel_at_period_end: false, version: 4, scheduled_plan: null, open_invoice: null,
    },
    plan: PLUS,
    usage: [
      { feature: "ai.tokens_month", consumed: 128400, reserved: 2000, limit: 200000, period_end: "" },
      { feature: "community.owned_max", consumed: 3, reserved: 0, limit: 50, period_end: "" },
    ],
  },
  plans: { items: [FREE, PLUS, PRO] },
  invoices: {
    items: [
      { id: "i1", number: "INV-202611-0000123", status: "PAID", period_start: ago(60 * 24 * 18), period_end: ago(-60 * 24 * 12), total_minor: 499, currency: "USD", issued_at: ago(60 * 24 * 18), due_at: null, paid_at: ago(60 * 24 * 17) },
      { id: "i2", number: "INV-202610-0000088", status: "PAID", period_start: ago(60 * 24 * 48), period_end: ago(60 * 24 * 18), total_minor: 499, currency: "USD", issued_at: ago(60 * 24 * 48), due_at: null, paid_at: ago(60 * 24 * 47) },
    ],
  },
  errors: {},
};

function Seed({ children }: { children: React.ReactNode }) {
  const qc = useQueryClient();
  const [ready] = useState(() => {
    qc.setQueryData(bffKeys.shell, SHELL);
    for (const limit of [20, 30, 8]) qc.setQueryData([...bffKeys.notifications("all"), limit], { pages: [NOTIFS], pageParams: [""] });
    qc.setQueryData([...bffKeys.notifications("unread"), 30], { pages: [{ ...NOTIFS, items: NOTIFS.items.filter((i) => !i.read) }], pageParams: [""] });
    qc.setQueryData(bffKeys.billing("USER"), BILLING);
    qc.setQueryData(bffKeys.notificationPrefs(), {
      items: [{ scope: "COMMUNITY", community_id: "c3", channel_id: null, mute_until: new Date(now + 8 * 3_600_000).toISOString(), mentions_only: true, deliver_in_app: true, deliver_email: false, digest_mode: "OFF", version: 2 }],
      defaults: { deliver_in_app: true, mentions_only: false },
    });
    return true;
  });
  return ready ? <>{children}</> : null;
}

function Lab() {
  const params = useSearchParams();
  const view = params.get("view") ?? "notifications";
  const { setTheme } = useTheme();
  const theme = params.get("theme");
  useEffect(() => {
    if (theme === "light" || theme === "dark") setTheme(theme);
  }, [theme, setTheme]);
  return (
    <TooltipProvider delay={200}>
      <div className="flex min-h-svh bg-glitch-bg text-glitch-text">
        <aside className="flex w-[72px] shrink-0 flex-col items-center border-r border-glitch-border/80 py-3">
          <span className="mb-1 grid size-11 place-items-center rounded-xl bg-glitch-surface font-display text-sm font-bold text-glitch-accent ring-1 ring-glitch-border">G</span>
          <RailCommunities />
        </aside>
        <main className="min-w-0 flex-1 overflow-y-auto">
          <div className="flex justify-end p-2">
            <ThemeToggle />
          </div>
          {view === "billing" ? (
            <div className="mx-auto max-w-5xl px-4 pb-10 sm:px-6">
              <LiveBillingView scope="USER" />
            </div>
          ) : view === "settings" ? (
            <div className="mx-auto max-w-3xl px-4 pb-10 sm:px-6">
              <LivePreferencesPanel />
            </div>
          ) : (
            <LiveNotificationCenter />
          )}
        </main>
      </div>
    </TooltipProvider>
  );
}

const noop = () => () => {};

export default function LiveLabPage() {
  // Client only: sample timestamps are relative to "now" (no SSR mismatch).
  const mounted = useSyncExternalStore(noop, () => true, () => false);
  // A design lab, not a product page: absent from production builds.
  if (process.env.NODE_ENV === "production") notFound();
  if (!mounted) return null;
  return (
    <Seed>
      <Suspense fallback={null}>
        <Lab />
      </Suspense>
    </Seed>
  );
}
