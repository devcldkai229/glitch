import type { Metadata } from "next";
import { Suspense } from "react";

import { InviteView } from "@/components/community/invite-view";

type Props = { params: Promise<{ code: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { code } = await params;
  return {
    title: `Invite · ${code}`,
    description: "Invite link preview — fictitious codes only.",
  };
}

async function InvitePageBody({ params }: Props) {
  const { code } = await params;
  return <InviteView code={code} />;
}

export default function InvitePage({ params }: Props) {
  return (
    <Suspense
      fallback={
        <main className="flex min-h-svh items-center justify-center bg-glitch-bg text-sm text-glitch-muted">
          Loading invite…
        </main>
      }
    >
      <InvitePageBody params={params} />
    </Suspense>
  );
}
