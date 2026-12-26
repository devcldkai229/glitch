import type { Metadata } from "next";

import { StickerCredits } from "@/components/community/sticker-credits";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("stickers.legalTitle") };
}

export default function StickerLegalPage() {
  return <StickerCredits />;
}
