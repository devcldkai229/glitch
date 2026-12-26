import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { ShopView } from "@/components/cosmetics/shop-view";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("cosmetics.shop.title"), description: t("cosmetics.shop.subtitle") };
}

/** Cosmetics shop (GL-ADR-034). */
export default function ShopPage() {
  return (
    <CommunityShell title="nav.shop">
      <ShopView />
    </CommunityShell>
  );
}
