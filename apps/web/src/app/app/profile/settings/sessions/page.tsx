"use client";

import { LiveSessionsPanel } from "@/components/profile/settings/live-sessions-panel";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { useT } from "@/i18n/provider";

export default function SessionsSettingsPage() {
  const t = useT();
  return (
    <SettingsLayout title={t("sessions.title")}>
      <LiveSessionsPanel />
    </SettingsLayout>
  );
}
