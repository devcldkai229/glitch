import { redirect } from "next/navigation";

type Props = { params: Promise<{ idOrSlug: string }> };

/** CE01 Join/Create linked here — redirect into CE02 overview. */
export default async function WorkspaceRedirectPage({ params }: Props) {
  const { idOrSlug } = await params;
  redirect(`/app/communities/${idOrSlug}/overview`);
}
