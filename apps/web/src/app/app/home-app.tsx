"use client";

import { AppShell } from "@/components/app-shell/app-shell";
import { HomeView } from "@/components/home/home-view";
import { useT } from "@/i18n/provider";

/** Home (GL-ADR-033): live rooms, unread, people, highlights and recommendations. */
export function HomeApp() {
  const t = useT();
  return (
    <AppShell title={t("nav.home")}>
      <HomeView />
    </AppShell>
  );
}
