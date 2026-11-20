"use client";

import { ProfileOverview } from "@/components/profile/profile-overview";
import { ProfileShell } from "@/components/profile/profile-shell";

export default function ProfileOverviewPage() {
  return (
    <ProfileShell title="profile.nav.overview">
      <ProfileOverview />
    </ProfileShell>
  );
}
