"use client";

import {
  Bell,
  Compass,
  Home,
  MessageSquare,
  Plus,
} from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { useShell } from "@/components/app-shell/shell-context";
import { UserMenu } from "@/components/app-shell/user-menu";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { CommunityBrandBadge } from "@/components/home/community-brand-badge";
import { cn } from "@/lib/utils";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { useUiStore } from "@/stores/ui-store";

export function MobileNavigation() {
  const pathname = usePathname();
  const { dataset, showNotice } = useShell();
  const setCommunityPreviewId = useFeedUiStore(
    (s) => s.setCommunityPreviewId,
  );
  const sidebarOpen = useUiStore((s) => s.sidebarOpen);
  const setSidebarOpen = useUiStore((s) => s.setSidebarOpen);
  const isHome = pathname === "/app" || pathname.startsWith("/app/");

  return (
    <>
      <nav
        className="fixed inset-x-0 bottom-0 z-40 flex h-14 items-stretch justify-around border-t border-glitch-border bg-glitch-bg/95 px-1 backdrop-blur-md lg:hidden"
        aria-label="Mobile"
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
          Home
        </Link>
        <button
          type="button"
          className="flex flex-1 flex-col items-center justify-center gap-0.5 text-[10px] text-glitch-muted"
          onClick={() =>
            showNotice(
              "Discover coming soon",
              "Community discovery will live here.",
            )
          }
        >
          <Compass className="size-5" aria-hidden />
          Discover
        </button>
        <button
          type="button"
          className="flex flex-1 flex-col items-center justify-center gap-0.5 text-[10px] text-glitch-muted"
          onClick={() =>
            showNotice(
              "Direct messages coming soon",
              "DMs are not available in this preview.",
            )
          }
        >
          <MessageSquare className="size-5" aria-hidden />
          Messages
        </button>
        <button
          type="button"
          className="flex flex-1 flex-col items-center justify-center gap-0.5 text-[10px] text-glitch-muted"
          onClick={() =>
            showNotice(
              "Notifications coming soon",
              "See Recent activity on Home for samples.",
            )
          }
        >
          <Bell className="size-5" aria-hidden />
          Alerts
        </button>
      </nav>

      <Sheet open={sidebarOpen} onOpenChange={setSidebarOpen}>
        <SheetContent side="left" className="w-[280px] p-0">
          <SheetHeader className="border-b border-glitch-border">
            <SheetTitle className="font-display">GLITCH</SheetTitle>
            <SheetDescription>Your communities and account</SheetDescription>
          </SheetHeader>
          <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
            <div className="flex items-center justify-between gap-2">
              <UserMenu user={dataset.user} />
              <Button
                variant="outline"
                size="icon"
                aria-label="Create community"
                onClick={() => {
                  setSidebarOpen(false);
                  showNotice(
                    "Create community coming soon",
                    "Community creation is not available in this preview.",
                  );
                }}
              >
                <Plus className="size-4" />
              </Button>
            </div>
            {dataset.communities.length > 0 ? (
              <ul className="flex flex-col gap-1" aria-label="Your communities">
                {dataset.communities.map((c) => (
                  <li key={c.id}>
                    <button
                      type="button"
                      className="flex w-full items-center gap-3 rounded-lg px-2 py-2 text-left hover:bg-glitch-bg focus-visible:ring-2 focus-visible:ring-glitch-accent"
                      onClick={() => {
                        setCommunityPreviewId(c.id);
                        setSidebarOpen(false);
                      }}
                    >
                      <CommunityBrandBadge community={c} size="sm" />
                      <span className="min-w-0">
                        <span className="block truncate text-sm font-medium">
                          {c.name}
                        </span>
                        <span className="block truncate text-xs text-glitch-muted">
                          {c.category}
                        </span>
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="text-sm text-glitch-muted">
                Join a community to pin shortcuts here.
              </p>
            )}
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}
