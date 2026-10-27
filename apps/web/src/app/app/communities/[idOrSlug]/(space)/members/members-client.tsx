"use client";

import { MemberDirectory } from "@/components/community/people/member-directory";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function MembersClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <MemberDirectory community={community} />;
}
