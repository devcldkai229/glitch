"use client";

import { SessionsPanel } from "@/components/profile/settings/sessions-panel";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";

export default function SessionsSettingsPage() {
  return (
    <SettingsLayout title="Sessions & Security">
      <SessionsPanel />
    </SettingsLayout>
  );
}
