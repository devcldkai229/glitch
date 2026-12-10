import type { Metadata } from "next";

import { LensGithubPicker } from "@/components/lens/lens-github-picker";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.lensGithub"), referrer: "no-referrer" };
}

/** Lens GitHub repo picker (AI-9 C1). The pick token arrives in the URL fragment. */
export default function LensGithubPage() {
  return <LensGithubPicker />;
}
