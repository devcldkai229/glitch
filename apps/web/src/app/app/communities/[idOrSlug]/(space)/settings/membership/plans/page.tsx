import { redirect } from "next/navigation";

export default async function CommunityMembershipPlansPage({ params }: { params: Promise<{ idOrSlug: string }> }) {
  const { idOrSlug } = await params;
  redirect(`/app/communities/${encodeURIComponent(idOrSlug)}/settings/membership`);
}
