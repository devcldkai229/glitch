import type { ReactNode } from "react";

import { SettingsSectionGate } from "@/components/community/people/settings-section-gate";

export default function CommunitySettingsLayout({ children }: { children: ReactNode }) {
  return <SettingsSectionGate>{children}</SettingsSectionGate>;
}
