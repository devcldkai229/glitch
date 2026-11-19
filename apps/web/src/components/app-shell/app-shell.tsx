"use client";

import type { ReactNode } from "react";

import { AppTopBar } from "@/components/app-shell/app-top-bar";
import { CommandSearch } from "@/components/app-shell/command-search";
import { MobileNavigation } from "@/components/app-shell/mobile-navigation";
import { NavigationRail } from "@/components/app-shell/navigation-rail";
import { ShellNoticeDialog } from "@/components/app-shell/shell-notice-dialog";
import { ShellProvider } from "@/components/app-shell/shell-context";
import { DeletionBanner } from "@/components/profile/settings/account-deletion";
import { TooltipProvider } from "@/components/ui/tooltip";
import { isProfileLive } from "@/lib/profile/profile-client";
import type { HomeDataset } from "@/data/home/types";

type AppShellProps = {
  dataset: HomeDataset;
  title?: string;
  children: ReactNode;
};

/**
 * Authenticated application chrome for Home (and later Discover, DMs, etc.).
 * Presentation fixtures only — does not replace JWT session identity.
 */
export function AppShell({ dataset, title, children }: AppShellProps) {
  return (
    <ShellProvider dataset={dataset}>
      <TooltipProvider delay={200}>
        <div className="flex h-svh overflow-hidden bg-glitch-bg text-glitch-text">
          <NavigationRail />
          <div className="flex min-h-0 min-w-0 flex-1 flex-col pb-14 lg:pb-0">
            {isProfileLive() ? <DeletionBanner /> : null}
            <AppTopBar title={title} />
            <div className="flex min-h-0 flex-1 overflow-hidden">
              {children}
            </div>
          </div>
          <MobileNavigation />
          <CommandSearch />
          <ShellNoticeDialog />
        </div>
      </TooltipProvider>
    </ShellProvider>
  );
}
