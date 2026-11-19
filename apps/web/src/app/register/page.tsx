import type { Metadata } from "next";

import { AuthShell } from "@/components/auth/auth-shell";
import { RegisterForm } from "@/components/auth/register-form";

export const metadata: Metadata = {
  title: "Create account",
  description: "Create your GLITCH account — frontend preview.",
};

export default function RegisterPage() {
  return (
    <AuthShell brand="register">
      <RegisterForm />
    </AuthShell>
  );
}
