import type { Metadata } from "next";

import { AuthShell } from "@/components/auth/auth-shell";
import { ForgotPasswordForm } from "@/components/auth/forgot-password-form";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.forgot.title"), description: t("meta.forgot.description") };
}

export default function ForgotPasswordPage() {
  return (
    <AuthShell brand="forgot">
      <ForgotPasswordForm />
    </AuthShell>
  );
}
