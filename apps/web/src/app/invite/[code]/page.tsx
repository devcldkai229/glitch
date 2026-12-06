import type { Metadata } from "next";
import { Suspense } from "react";

import { InviteView } from "@/components/community/invite-view";
import { getT } from "@/i18n/server";

type Props = { params: Promise<{ code: string }> };

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.invite"), description: t("meta.inviteDescription") };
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
