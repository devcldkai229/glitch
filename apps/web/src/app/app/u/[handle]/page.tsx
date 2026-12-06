import type { Metadata } from "next";
import { Suspense } from "react";

import { PublicUserByHandle } from "@/components/profile/public-user-by-handle";
import { getT } from "@/i18n/server";

type Props = { params: Promise<{ handle: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { handle } = await params;
  return {
    title: `@${handle}`,
    description: (await getT())("meta.userDescription"),
  };
}

async function PublicUserBody({ params }: Props) {
  const { handle } = await params;
  return <PublicUserByHandle handle={handle} />;
}

export default function PublicUserPage({ params }: Props) {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-svh items-center justify-center bg-glitch-bg text-sm text-glitch-muted">
          Loading profile…
        </div>
      }
    >
      <PublicUserBody params={params} />
    </Suspense>
  );
}
