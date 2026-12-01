"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useSyncExternalStore } from "react";
import { Clapperboard, Compass, PanelLeftClose, PanelLeftOpen, Radio, Trophy, UserCheck } from "lucide-react";

import { UserAvatar } from "@/components/common/user-avatar";
import { LiveCard } from "@/components/live/discover/live-card";
import { useLiveDiscover } from "@/hooks/live/use-live";
import { useT } from "@/i18n/provider";
import { rank } from "@/lib/live/discovery";
import type { LiveRefs } from "@/lib/live/types";
import { cn } from "@/lib/utils";

/* Collapsed or not, per device (a convenience, not state anyone else needs). */
const KEY = "glitch.live.sidebar";
const subs = new Set<() => void>();
function read(): boolean {
  try {
    return localStorage.getItem(KEY) === "collapsed";
  } catch {
    return false;
  }
}
export function setSidebarCollapsed(v: boolean) {
  try {
    localStorage.setItem(KEY, v ? "collapsed" : "open");
  } catch {
    /* private mode */
  }
  subs.forEach((s) => s());
}
export function useSidebarCollapsed(): boolean {
  return useSyncExternalStore(
    (l) => {
      subs.add(l);
      return () => subs.delete(l);
    },
    read,
    () => false,
  );
}

/**
 * Live navigation: Discover, Following, Go live, Creator Studio, then who is
 * live now (followed first) and suggested creators. Collapses to an icon
 * rail; the same sidebar sits beside Discovery and the watch page.
 */
export function LiveSidebar({ current, onFollowing, className }: { current?: string; onFollowing?: () => void; className?: string }) {
  const t = useT();
  const path = usePathname();
  const collapsed = useSidebarCollapsed();
  const q = useLiveDiscover();
  const data = q.data;
  const following = new Set(data?.following ?? []);
  const items = data ? rank(data.items, { interests: data.interests, following, now: 0 }) : [];
  const live = items.filter((b) => following.has(b.host_user_id));
  const suggested = items.filter((b) => !following.has(b.host_user_id)).slice(0, 8);
  const refs: LiveRefs = data ?? { profiles: {}, communities: {} };

  const nav = [
    { href: "/app/live", icon: Compass, label: t("live.discover.nav.discover"), on: path === "/app/live" },
    { href: "/app/live?c=following", icon: UserCheck, label: t("live.discover.nav.following"), on: false, onClick: onFollowing },
    { href: "/app/live/leaderboard", icon: Trophy, label: t("live.engage.leaderboard"), on: path === "/app/live/leaderboard" },
    { href: "/app/live/studio", icon: Radio, label: t("live.discover.nav.goLive"), on: false },
    { href: "/app/live/studio?view=manage", icon: Clapperboard, label: t("live.discover.nav.studio"), on: path === "/app/live/studio" },
  ];

  return (
    <aside
      className={cn("flex min-h-0 flex-col gap-4 transition-[width] duration-200", collapsed ? "w-14" : "w-60", className)}
      aria-label={t("live.discover.nav.label")}
      data-testid="live-sidebar"
      data-collapsed={collapsed ? "true" : "false"}
    >
      <div className={cn("flex items-center", collapsed ? "justify-center" : "justify-between px-1")}>
        {collapsed ? null : <span className="font-display text-sm font-semibold text-glitch-text">GLITCH Live</span>}
        <button
          type="button"
          onClick={() => setSidebarCollapsed(!collapsed)}
          aria-label={collapsed ? t("live.discover.nav.expand") : t("live.discover.nav.collapse")}
          title={collapsed ? t("live.discover.nav.expand") : t("live.discover.nav.collapse")}
          aria-expanded={!collapsed}
          className="grid size-8 place-items-center rounded-lg text-glitch-muted outline-none hover:bg-glitch-surface hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent"
          data-testid="live-sidebar-toggle"
        >
          {collapsed ? <PanelLeftOpen className="size-4" aria-hidden /> : <PanelLeftClose className="size-4" aria-hidden />}
        </button>
      </div>

      <nav className="space-y-0.5">
        {nav.map((n) => (
          <Link
            key={n.href}
            href={n.href}
            onClick={(e) => {
              if (n.onClick) {
                e.preventDefault();
                n.onClick();
              }
            }}
            aria-current={n.on ? "page" : undefined}
            title={collapsed ? n.label : undefined}
            className={cn(
              "flex items-center gap-3 rounded-xl px-2.5 py-2 text-sm outline-none transition focus-visible:ring-2 focus-visible:ring-glitch-accent",
              n.on ? "bg-glitch-surface-2 font-semibold text-glitch-text" : "text-glitch-muted hover:bg-glitch-surface hover:text-glitch-text",
              collapsed && "justify-center px-0",
            )}
          >
            <n.icon className="size-[18px] shrink-0" aria-hidden />
            {collapsed ? <span className="sr-only">{n.label}</span> : n.label}
          </Link>
        ))}
      </nav>

      <div className="scroll-quiet min-h-0 flex-1 space-y-4 overflow-y-auto">
        {[
          { id: "live", title: t("live.discover.nav.liveNow"), list: live },
          { id: "suggested", title: t("live.discover.nav.suggested"), list: suggested },
        ].map((g) =>
          g.list.length === 0 ? null : (
            <section key={g.id} aria-label={g.title} data-testid={`live-sidebar-${g.id}`}>
              {collapsed ? (
                <ul className="space-y-1.5">
                  {g.list.map((b) => {
                    const host = refs.profiles[b.host_user_id];
                    return (
                      <li key={b.id} className="flex justify-center">
                        <Link
                          href={`/app/live/${b.id}`}
                          title={host?.displayName}
                          aria-current={b.id === current ? "page" : undefined}
                          className="rounded-full p-0.5 ring-2 ring-glitch-danger outline-none focus-visible:ring-glitch-accent"
                        >
                          <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size="sm" />
                        </Link>
                      </li>
                    );
                  })}
                </ul>
              ) : (
                <>
                  <h2 className="mb-1 px-2 text-[11px] font-semibold tracking-wider text-glitch-muted uppercase">{g.title}</h2>
                  <ul className="space-y-0.5">
                    {g.list.map((b) => (
                      <li key={b.id}>
                        <LiveCard b={b} refs={refs} variant="row" className={b.id === current ? "bg-glitch-surface-2" : undefined} />
                      </li>
                    ))}
                  </ul>
                </>
              )}
            </section>
          ),
        )}
      </div>
    </aside>
  );
}
