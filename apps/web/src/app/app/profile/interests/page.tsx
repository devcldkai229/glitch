"use client";

import { TopicEditor } from "@/components/profile/topic-editor";
import { ProfileShell } from "@/components/profile/profile-shell";

export default function ProfileInterestsPage() {
  return (
    <ProfileShell title="profile.nav.interests">
      <TopicEditor />
    </ProfileShell>
  );
}
