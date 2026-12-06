"use client";

import { AppShell } from "@/components/app-shell/app-shell";
import { LiveHome } from "@/components/home/live-home";
import { useT } from "@/i18n/provider";

/** Home: continue chatting, discover and recent activity from the live services. */
export function HomeApp() {
  const t = useT();
  return (
    <AppShell title={t("nav.home")}>
      <LiveHome />
    </AppShell>
  );
}
