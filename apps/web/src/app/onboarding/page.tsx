import type { Metadata } from "next";

import { OnboardingWizard } from "@/components/onboarding/onboarding-wizard";

export const metadata: Metadata = {
  title: "Onboarding",
  description: "Shape your GLITCH identity — frontend preview.",
};

export default function OnboardingPage() {
  return <OnboardingWizard />;
}
