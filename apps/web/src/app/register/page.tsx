import type { Metadata } from "next";

import { AuthShell } from "@/components/auth/auth-shell";
import { RegisterForm } from "@/components/auth/register-form";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.register.title"), description: t("meta.register.description") };
}

export default function RegisterPage() {
  return (
    <AuthShell brand="register">
      <RegisterForm />
    </AuthShell>
  );
}
