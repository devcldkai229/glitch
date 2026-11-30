"use client";

import {
  Compass,
  Home,
  MessageSquare,
  Plus,
  Sparkles,
  Brush,
  Clapperboard,
  Radio,
} from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef } from "react";

import { RailCommunities } from "@/components/app-shell/rail-communities";
import { MessagesBadge, useMessagesBadge } from "@/components/social/messages-badge";
import { UserMenu } from "@/components/app-shell/user-menu";
import { Skeleton } from "@/components/ui/skeleton";
import { useShellUser } from "@/hooks/use-shell-user";
import { NotificationBellPopover } from "@/components/notification/notification-bell-popover";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useDesignerMe } from "@/hooks/cosmetics/use-designer";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";
import {
  RAIL_MAX,
  RAIL_MIN,
  readRailWidth,
  saveRailWidth,
  useRailExpanded,
  useUiStore,
} from "@/stores/ui-store";

/** Shared shape of a rail entry: a 44px square, or a full-width row with its label when expanded. */
export function railItemClass(expanded: boolean, active: boolean): string {
  return cn(
    "relative flex h-11 items-center rounded-xl text-glitch-muted transition-colors outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
    expanded ? "w-full justify-start gap-3 px-3" : "w-11 justify-center",
    active
      ? "bg-glitch-surface text-glitch-text"
      : "hover:bg-glitch-surface/70 hover:text-glitch-text",
  );
}

function RailButton({
  label,
  active,
  onClick,
  href,
  children,
}: {
  label: string;
  active?: boolean;
  onClick?: () => void;
  href?: string;
  children: React.ReactNode;
}) {
  const expanded = useRailExpanded();
  const className = railItemClass(expanded, Boolean(active));

  const inner = (
    <>
      {active ? (
        <span
          aria-hidden
          className="absolute top-1/2 left-0 h-5 w-0.5 -translate-y-1/2 rounded-full bg-glitch-accent"
        />
      ) : null}
      {children}
      <span className={expanded ? "truncate text-sm" : "sr-only"}>{label}</span>
    </>
  );

  const trigger = href ? (
    <Link href={href} className={className} aria-current={active ? "page" : undefined} />
  ) : (
    <button type="button" className={className} onClick={onClick} aria-pressed={active} />
  );

  return (
    <Tooltip>
      <TooltipTrigger render={trigger}>{inner}</TooltipTrigger>
      {expanded ? null : <TooltipContent side="right">{label}</TooltipContent>}
    </Tooltip>
  );
}

/**
 * Drag handle on the rail's right edge. Pointer drag resizes, arrow keys step
 * 16px, Home/End jump to the limits, double-click resets.
 */
function RailResizer() {
  const t = useT();
  const width = useUiStore((s) => s.railWidth);
  const setWidth = useUiStore((s) => s.setRailWidth);
  const drag = useRef<{ x: number; w: number } | null>(null);

  function commit(px: number) {
    setWidth(px);
    saveRailWidth(px);
  }

  return (
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label={t("nav.resizeRail")}
      aria-valuemin={RAIL_MIN}
      aria-valuemax={RAIL_MAX}
      aria-valuenow={width}
      tabIndex={0}
      className="absolute top-0 right-0 z-20 h-full w-1.5 translate-x-1/2 cursor-col-resize touch-none outline-none transition-colors hover:bg-glitch-accent/40 focus-visible:bg-glitch-accent/60"
      onPointerDown={(e) => {
        e.currentTarget.setPointerCapture(e.pointerId);
        drag.current = { x: e.clientX, w: width };
      }}
      onPointerMove={(e) => {
        if (drag.current) setWidth(drag.current.w + e.clientX - drag.current.x);
      }}
      onPointerUp={(e) => {
        if (!drag.current) return;
        commit(drag.current.w + e.clientX - drag.current.x);
        drag.current = null;
      }}
      onPointerCancel={() => {
        drag.current = null;
      }}
      onDoubleClick={() => commit(RAIL_MIN)}
      onKeyDown={(e) => {
        const step = { ArrowLeft: -16, ArrowRight: 16 }[e.key];
        if (step) commit(width + step);
        else if (e.key === "Home") commit(RAIL_MIN);
        else if (e.key === "End") commit(RAIL_MAX);
        else return;
        e.preventDefault();
      }}
    />
  );
}

export function NavigationRail() {
  const pathname = usePathname();
  const t = useT();
  const messages = useMessagesBadge();
  const user = useShellUser();
  const width = useUiStore((s) => s.railWidth);
  const setWidth = useUiStore((s) => s.setRailWidth);
  const expanded = useRailExpanded();
  const isHome = pathname === "/app";
  const isDiscover = pathname === "/app/discover" || pathname.startsWith("/app/discover/");
  const isShop = pathname.startsWith("/app/shop") || pathname.startsWith("/app/profile/decorate");
  // Designer Studio (GL-ADR-035): shown to designers only; Cosmetics enforces the role.
  const isDesigner = useDesignerMe().data === true;

  useEffect(() => {
    const stored = readRailWidth();
    if (stored !== null) setWidth(stored);
  }, [setWidth]);

  return (
    <aside
      style={{ width }}
      className="sticky top-0 hidden h-svh shrink-0 flex-col items-center border-r border-glitch-border/80 bg-glitch-bg py-3 lg:flex"
      aria-label={t("nav.primary")}
    >
      <Link
        href="/app"
        className="mb-4 flex size-11 shrink-0 items-center justify-center rounded-xl bg-glitch-surface font-display text-sm font-bold tracking-tight text-glitch-accent ring-1 ring-glitch-border outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        aria-label={t("nav.homeLink")}
      >
        G
      </Link>

      {/* w-full: a shrink-wrapped scroll box would clip badges that overhang the 44px icons. */}
      <nav
        className={cn(
          "flex min-h-0 w-full flex-1 flex-col gap-1.5 overflow-y-auto [scrollbar-width:none]",
          expanded ? "items-stretch px-3" : "items-center",
        )}
        aria-label={t("nav.app")}
      >
        <RailButton label={t("nav.home")} href="/app" active={isHome}>
          <Home className="size-5 shrink-0" aria-hidden />
        </RailButton>
        <RailButton
          label={t("nav.discover")}
          href="/app/discover"
          active={isDiscover}
        >
          <Compass className="size-5 shrink-0" aria-hidden />
        </RailButton>
        <RailButton label={t("nav.glints")} href="/app/glints" active={pathname.startsWith("/app/glints")}>
          <Clapperboard className="size-5 shrink-0" aria-hidden />
        </RailButton>
        <RailButton label={t("nav.live")} href="/app/live" active={pathname.startsWith("/app/live")}>
          <Radio className="size-5 shrink-0" aria-hidden />
        </RailButton>
        <RailButton label={t("nav.shop")} href="/app/shop" active={isShop}>
          <Sparkles className="size-5 shrink-0" aria-hidden />
        </RailButton>
        {isDesigner ? (
          <RailButton label={t("nav.designer")} href="/app/designer" active={pathname.startsWith("/app/designer")}>
            <Brush className="size-5 shrink-0" aria-hidden />
          </RailButton>
        ) : null}
        <RailButton
          label={messages.label ? `${t("nav.directMessages")} (${messages.label})` : t("nav.directMessages")}
          href="/app/messages"
          active={pathname.startsWith("/app/messages")}
        >
          <MessageSquare className="size-5 shrink-0" aria-hidden />
          <MessagesBadge label={messages.label} />
        </RailButton>
        <NotificationBellPopover
          className={railItemClass(expanded, pathname.startsWith("/app/notifications"))}
          label={t("nav.alerts")}
          showLabel={expanded}
          labelClassName="truncate text-sm"
        />

        <RailCommunities />
      </nav>

      <div className={cn("mt-auto flex w-full flex-col gap-2", expanded ? "items-stretch px-3" : "items-center")}>
        <Tooltip>
          <TooltipTrigger
            render={
              <Link
                href="/app/discover/create"
                className={railItemClass(expanded, false)}
                aria-label={t("nav.createCommunity")}
                aria-current={
                  pathname === "/app/discover/create" ? "page" : undefined
                }
              />
            }
          >
            <Plus className="size-5 shrink-0" aria-hidden />
            {expanded ? <span className="truncate text-sm">{t("nav.createCommunity")}</span> : null}
          </TooltipTrigger>
          {expanded ? null : <TooltipContent side="right">{t("nav.createCommunity")}</TooltipContent>}
        </Tooltip>
        <div className={expanded ? "self-start" : undefined}>
          {user ? <UserMenu user={user} compact /> : <Skeleton className="size-10 rounded-full" />}
        </div>
      </div>

      <RailResizer />
    </aside>
  );
}
