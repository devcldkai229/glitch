"use client";

import {
  Compass,
  Home,
  MessageSquare,
  Plus,
} from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { useShell } from "@/components/app-shell/shell-context";
import { RailCommunities } from "@/components/app-shell/rail-communities";
import { UserMenu } from "@/components/app-shell/user-menu";
import { Skeleton } from "@/components/ui/skeleton";
import { useShellUser } from "@/hooks/use-shell-user";
import { NotificationBellPopover } from "@/components/notification/notification-bell-popover";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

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
  const className = cn(
    "relative flex size-11 items-center justify-center rounded-xl text-glitch-muted transition-colors outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
    active
      ? "bg-glitch-surface text-glitch-text"
      : "hover:bg-glitch-surface/70 hover:text-glitch-text",
  );

  const inner = (
    <>
      {active ? (
        <span
          aria-hidden
          className="absolute top-1/2 left-0 h-5 w-0.5 -translate-y-1/2 rounded-full bg-glitch-accent"
        />
      ) : null}
      {children}
      <span className="sr-only">{label}</span>
    </>
  );

  return (
    <Tooltip>
      <TooltipTrigger
        render={
          href ? (
            <Link
              href={href}
              className={className}
              aria-current={active ? "page" : undefined}
            />
          ) : (
            <button
              type="button"
              className={className}
              onClick={onClick}
              aria-pressed={active}
            />
          )
        }
      >
        {inner}
      </TooltipTrigger>
      <TooltipContent side="right">{label}</TooltipContent>
    </Tooltip>
  );
}

export function NavigationRail() {
  const pathname = usePathname();
  const { showNotice } = useShell();
  const t = useT();
  const user = useShellUser();
  const isHome = pathname === "/app";
  const isDiscover =
    pathname === "/app/discover/communities" ||
    pathname.startsWith("/app/discover/");

  return (
    <aside
      className="sticky top-0 hidden h-svh w-[72px] shrink-0 flex-col items-center border-r border-glitch-border/80 bg-glitch-bg py-3 lg:flex"
      aria-label={t("nav.primary")}
    >
      <Link
        href="/app"
        className="mb-4 flex size-11 items-center justify-center rounded-xl bg-glitch-surface font-display text-sm font-bold tracking-tight text-glitch-accent ring-1 ring-glitch-border outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        aria-label={t("nav.homeLink")}
      >
        G
      </Link>

      <nav
        className="flex min-h-0 flex-1 flex-col items-center gap-1.5 overflow-y-auto [scrollbar-width:none]"
        aria-label={t("nav.app")}
      >
        <RailButton label={t("nav.home")} href="/app" active={isHome}>
          <Home className="size-5" aria-hidden />
        </RailButton>
        <RailButton
          label={t("nav.discover")}
          href="/app/discover/communities"
          active={isDiscover}
        >
          <Compass className="size-5" aria-hidden />
        </RailButton>
        <RailButton
          label={t("nav.directMessages")}
          onClick={() =>
            showNotice(t("nav.dmSoonTitle"), t("nav.dmSoonBody"))
          }
        >
          <MessageSquare className="size-5" aria-hidden />
        </RailButton>
        <NotificationBellPopover
          className={cn(
            "relative flex size-11 items-center justify-center rounded-xl text-glitch-muted transition-colors outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
            pathname.startsWith("/app/notifications")
              ? "bg-glitch-surface text-glitch-text"
              : "hover:bg-glitch-surface/70 hover:text-glitch-text",
          )}
        />

        <RailCommunities />
      </nav>

      <div className="mt-auto flex flex-col items-center gap-2">
        <Tooltip>
          <TooltipTrigger
            render={
              <Link
                href="/app/discover/create"
                className="inline-flex size-11 items-center justify-center rounded-xl text-glitch-muted transition-colors hover:bg-glitch-surface/70 hover:text-glitch-text outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
                aria-label={t("nav.createCommunity")}
                aria-current={
                  pathname === "/app/discover/create" ? "page" : undefined
                }
              />
            }
          >
            <Plus className="size-5" aria-hidden />
          </TooltipTrigger>
          <TooltipContent side="right">{t("nav.createCommunity")}</TooltipContent>
        </Tooltip>
        {user ? <UserMenu user={user} compact /> : <Skeleton className="size-10 rounded-full" />}
      </div>
    </aside>
  );
}
