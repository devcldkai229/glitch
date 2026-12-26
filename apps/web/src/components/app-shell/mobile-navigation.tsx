"use client";

import { Clapperboard, Compass, Home, MessageSquare, Plus, Sparkles } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { MessagesBadge, useMessagesBadge } from "@/components/social/messages-badge";
import { UserMenu } from "@/components/app-shell/user-menu";
import { NotificationBellPopover } from "@/components/notification/notification-bell-popover";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { CommunityIcon } from "@/components/common/user-avatar";
import { Skeleton } from "@/components/ui/skeleton";
import { useShell as useShellAggregate } from "@/hooks/bff/use-shell";
import { useShellUser } from "@/hooks/use-shell-user";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { useUiStore } from "@/stores/ui-store";
import { useT } from "@/i18n/provider";

export function MobileNavigation() {
  const t = useT();
  const pathname = usePathname();
  const messages = useMessagesBadge();
  const user = useShellUser();
  const communities = useShellAggregate().data?.communities ?? [];
  const sidebarOpen = useUiStore((s) => s.sidebarOpen);
  const setSidebarOpen = useUiStore((s) => s.setSidebarOpen);
  const isHome = pathname === "/app";
  const isMessages = pathname.startsWith("/app/messages");
  const isDiscover = pathname === "/app/discover" || pathname.startsWith("/app/discover/");
  const isGlints = pathname.startsWith("/app/glints");
  const isShop = pathname.startsWith("/app/shop") || pathname.startsWith("/app/profile/decorate");

  return (
    <>
      <nav
        className="fixed inset-x-0 bottom-0 z-40 flex h-14 items-stretch justify-around border-t border-glitch-border bg-glitch-bg/95 px-1 backdrop-blur-md lg:hidden"
        aria-label={t("nav.primary")}
      >
        <Link
          href="/app"
          className={cn(
            "flex flex-1 flex-col items-center justify-center gap-0.5 text-[10px]",
            isHome ? "text-glitch-accent" : "text-glitch-muted",
          )}
          aria-current={isHome ? "page" : undefined}
        >
          <Home className="size-5" aria-hidden />
          {t("nav.home")}
        </Link>
        <Link
          href="/app/discover"
          className={cn(
            "flex flex-1 flex-col items-center justify-center gap-0.5 text-[10px]",
            isDiscover ? "text-glitch-accent" : "text-glitch-muted",
          )}
          aria-current={isDiscover ? "page" : undefined}
        >
          <Compass className="size-5" aria-hidden />
          {t("nav.discover")}
        </Link>
        <Link
          href="/app/glints"
          className={cn(
            "flex flex-1 flex-col items-center justify-center gap-0.5 text-[10px]",
            isGlints ? "text-glitch-accent" : "text-glitch-muted",
          )}
          aria-current={isGlints ? "page" : undefined}
        >
          <Clapperboard className="size-5" aria-hidden />
          {t("nav.glints")}
        </Link>
        <Link
          href="/app/shop"
          className={cn(
            "flex flex-1 flex-col items-center justify-center gap-0.5 text-[10px]",
            isShop ? "text-glitch-accent" : "text-glitch-muted",
          )}
          aria-current={isShop ? "page" : undefined}
        >
          <Sparkles className="size-5" aria-hidden />
          {t("nav.shop")}
        </Link>
        <Link
          href="/app/messages"
          className={cn(
            "flex flex-1 flex-col items-center justify-center gap-0.5 text-[10px]",
            isMessages ? "text-glitch-accent" : "text-glitch-muted",
          )}
          aria-current={isMessages ? "page" : undefined}
        >
          <span className="relative">
            <MessageSquare className="size-5" aria-hidden />
            <MessagesBadge label={messages.label} />
          </span>
          {t("nav.directMessages")}
        </Link>
        <NotificationBellPopover
          showLabel
          label={t("nav.alerts")}
          side="top"
          className="flex flex-1 flex-col items-center justify-center gap-0.5 text-[10px] text-glitch-muted"
          iconClassName="size-5"
        />
      </nav>

      <Sheet open={sidebarOpen} onOpenChange={setSidebarOpen}>
        <SheetContent side="left" className="w-[280px] p-0">
          <SheetHeader className="border-b border-glitch-border">
            <SheetTitle className="font-brand">GLITCH</SheetTitle>
            <SheetDescription>{t("nav.yourCommunities")}</SheetDescription>
          </SheetHeader>
          <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
            <div className="flex items-center justify-between gap-2">
              {user ? <UserMenu user={user} /> : <Skeleton className="h-9 w-32 rounded-lg" />}
              <Link
                href="/app/discover/create"
                aria-label={t("nav.createCommunity")}
                className={cn(
                  buttonVariants({ variant: "outline", size: "icon" }),
                )}
                onClick={() => setSidebarOpen(false)}
              >
                <Plus className="size-4" />
              </Link>
            </div>
            {communities.length > 0 ? (
              <ul className="flex flex-col gap-1" aria-label={t("nav.yourCommunities")}>
                {communities.map((c) => (
                  <li key={c.id}>
                    <Link
                      href={`/app/communities/${encodeURIComponent(c.slug || c.id)}/workspace`}
                      className="flex w-full items-center gap-3 rounded-lg px-2 py-2 text-left hover:bg-glitch-bg focus-visible:ring-2 focus-visible:ring-glitch-accent"
                      onClick={() => setSidebarOpen(false)}
                    >
                      <CommunityIcon name={c.name} size="sm" />
                      <span className="min-w-0">
                        <span className="block truncate text-sm font-medium">{c.name}</span>
                        <span className="block truncate text-xs text-glitch-muted">
                          {t("nav.membersCount", { count: c.memberCount, n: c.memberCount })}
                        </span>
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="text-sm text-glitch-muted">{t("nav.noCommunities")}</p>
            )}
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}
