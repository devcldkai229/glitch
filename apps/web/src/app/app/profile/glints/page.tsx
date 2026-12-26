"use client";

import { ProfileShell } from "@/components/profile/profile-shell";
import { OwnGlints } from "@/components/glints/profile-glints";

export default function ProfileGlintsPage() {
  return (
    <ProfileShell title="profile.nav.glints">
      <OwnGlints />
    </ProfileShell>
  );
}
