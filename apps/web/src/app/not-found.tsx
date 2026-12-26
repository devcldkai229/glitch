import type { Metadata } from "next";

import { NotFoundView } from "@/components/common/page-fallbacks";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("pageErrors.notFoundTitle") };
}

export default function NotFound() {
  return <NotFoundView />;
}
