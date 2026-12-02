import type { Metadata } from "next";

import { OnboardingWizard } from "@/components/onboarding/onboarding-wizard";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.onboarding.title"), description: t("meta.onboarding.description") };
}

export default function OnboardingPage() {
  return <OnboardingWizard />;
}
