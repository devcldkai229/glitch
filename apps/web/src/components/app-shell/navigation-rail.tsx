"use client";

import {
  Compass,
  Home,
  MessageSquare,
  Plus,
} from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useMemo } from "react";

import { useShell } from "@/components/app-shell/shell-context";
import { RailCommunities } from "@/components/app-shell/rail-communities";
import { UserMenu } from "@/components/app-shell/user-menu";
import { NotificationBellPopover } from "@/components/notification/notification-bell-popover";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useShell as useShellAggregate } from "@/hooks/bff/use-shell";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { dicebearPreviewUrl } from "@/lib/dicebear";
import {
  communityAccentClass,
  communityUnreadDotClass,
} from "@/lib/home/community-accent";
import { cn } from "@/lib/utils";
import { useFeedUiStore } from "@/stores/feed-ui-store";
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
  const { dataset, showNotice } = useShell();
  const t = useT();
  const setCommunityPreviewId = useFeedUiStore(
    (s) => s.setCommunityPreviewId,
  );
  const shellData = useShellAggregate().data;
  const liveUser = useMemo(() => {
    const me = shellData?.me;
    if (!me) return null;
    return {
      ...dataset.user,
      id: me.id,
      displayName: me.displayName,
      username: me.handle,
      avatar: me.avatarSeed ? dicebearPreviewUrl(me.avatarSeed) : dataset.user.avatar,
    };
  }, [shellData?.me, dataset.user]);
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

        {isCommunityLive() ? (
          <RailCommunities />
        ) : dataset.communities.length > 0 ? (
          <div
            className="mt-3 flex flex-col items-center gap-1.5 border-t border-glitch-border/60 pt-3"
            aria-label={t("nav.yourCommunities")}
          >
            {dataset.communities.slice(0, 4).map((c) => (
              <Tooltip key={c.id}>
                <TooltipTrigger
                  render={
                    <button
                      type="button"
                      className={cn(
                        "relative flex size-10 items-center justify-center overflow-hidden rounded-xl font-display text-sm font-semibold outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                        !c.coverImage && communityAccentClass(c.accent),
                      )}
                      onClick={() => setCommunityPreviewId(c.id)}
                      aria-label={
                        c.unreadCount
                          ? t("nav.unreadCount", { name: c.name, count: c.unreadCount })
                          : c.name
                      }
                    />
                  }
                >
                  {c.coverImage ? (
                    <Image
                      src={c.coverImage}
                      alt=""
                      fill
                      sizes="40px"
                      className="pointer-events-none object-cover"
                    />
                  ) : (
                    c.lettermark
                  )}
                  {(c.unreadCount ?? 0) > 0 ? (
                    <span
                      aria-hidden
                      className={cn(
                        "absolute top-0.5 right-0.5 size-2 rounded-full ring-2 ring-glitch-bg",
                        communityUnreadDotClass(c.accent),
                      )}
                    />
                  ) : null}
                </TooltipTrigger>
                <TooltipContent side="right">{c.name}</TooltipContent>
              </Tooltip>
            ))}
          </div>
        ) : null}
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
        <UserMenu user={liveUser ?? dataset.user} compact />
      </div>
    </aside>
  );
}
