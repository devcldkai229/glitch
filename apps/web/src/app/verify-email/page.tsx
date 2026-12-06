import type { Metadata } from "next";

import { AuthShell } from "@/components/auth/auth-shell";
import { VerifyEmailForm } from "@/components/auth/verify-email-form";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.verify.title"), description: t("meta.verify.description") };
}

export default function VerifyEmailPage() {
  return (
    <AuthShell brand="verify">
      <VerifyEmailForm />
    </AuthShell>
  );
}
