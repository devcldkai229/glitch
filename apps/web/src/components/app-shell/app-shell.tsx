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
import { VoiceDock } from "@/components/voice/voice-dock";
import { VoiceMiniPlayer } from "@/components/voice/voice-mini-player";

type AppShellProps = {
  title?: string;
  children: ReactNode;
};

/**
 * Authenticated application chrome. Data comes from the shell aggregate
 * (GET /api/bff/shell); identity is the NextAuth session, never this UI.
 */
export function AppShell({ title, children }: AppShellProps) {
  return (
    <ShellProvider>
      <TooltipProvider delay={200}>
        <div className="flex h-svh overflow-hidden bg-glitch-bg text-glitch-text">
          <NavigationRail />
          <div className="flex min-h-0 min-w-0 flex-1 flex-col pb-14 lg:pb-0">
            <DeletionBanner />
            <AppTopBar title={title} />
            <div className="flex min-h-0 flex-1 overflow-hidden">
              {children}
            </div>
            <VoiceDock />
          </div>
          <MobileNavigation />
          <CommandSearch />
          <ShellNoticeDialog />
          <VoiceMiniPlayer />
        </div>
      </TooltipProvider>
    </ShellProvider>
  );
}
