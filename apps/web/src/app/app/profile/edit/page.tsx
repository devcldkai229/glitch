"use client";

import { ProfileEditor } from "@/components/profile/profile-editor";
import { ProfileShell } from "@/components/profile/profile-shell";

export default function ProfileEditPage() {
  return (
    <ProfileShell title="profile.nav.edit">
      <ProfileEditor />
    </ProfileShell>
  );
}
