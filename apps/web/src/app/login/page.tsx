import type { Metadata } from "next";

import { AuthShell } from "@/components/auth/auth-shell";
import { LoginForm } from "@/components/auth/login-form";

export const metadata: Metadata = {
  title: "Sign In",
  description: "Sign in to GLITCH — pick up where you left off.",
};

export default function LoginPage() {
  return (
    <AuthShell
      brandTitle="Welcome back."
      brandSupport="Pick up where you left off — your communities are waiting."
    >
      <LoginForm />
    </AuthShell>
  );
}
