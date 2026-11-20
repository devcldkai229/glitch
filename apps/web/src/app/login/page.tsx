import type { Metadata } from "next";

import { AuthShell } from "@/components/auth/auth-shell";
import { LoginForm } from "@/components/auth/login-form";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.login.title"), description: t("meta.login.description") };
}

export default function LoginPage() {
  return (
    <AuthShell brand="login">
      <LoginForm />
    </AuthShell>
  );
}
