"use client";

import { LiveSessionsPanel } from "@/components/profile/settings/live-sessions-panel";
import { SessionsPanel } from "@/components/profile/settings/sessions-panel";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { useT } from "@/i18n/provider";
import { isProfileLive } from "@/lib/profile/profile-client";

export default function SessionsSettingsPage() {
  const t = useT();
  return (
    <SettingsLayout title={t("sessions.title")}>
      {isProfileLive() ? <LiveSessionsPanel /> : <SessionsPanel />}
    </SettingsLayout>
  );
}
