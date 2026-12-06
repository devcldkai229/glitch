import type { Metadata } from "next";

import { AuthShell } from "@/components/auth/auth-shell";
import { ForgotPasswordForm } from "@/components/auth/forgot-password-form";

export const metadata: Metadata = {
  title: "Forgot password",
  description: "Reset your GLITCH password with a verification code.",
};

export default function ForgotPasswordPage() {
  return (
    <AuthShell brand="forgot">
      <ForgotPasswordForm />
    </AuthShell>
  );
}
