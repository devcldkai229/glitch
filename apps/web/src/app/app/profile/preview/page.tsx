"use client";

import { PublicProfilePreview } from "@/components/profile/public-profile-preview";
import { ProfileShell } from "@/components/profile/profile-shell";

export default function ProfilePreviewPage() {
  return (
    <ProfileShell title="profileView.publicProfile">
      <PublicProfilePreview />
    </ProfileShell>
  );
}
