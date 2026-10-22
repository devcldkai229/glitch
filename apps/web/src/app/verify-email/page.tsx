import type { Metadata } from "next";

import { AuthShell } from "@/components/auth/auth-shell";
import { VerifyEmailForm } from "@/components/auth/verify-email-form";

export const metadata: Metadata = {
  title: "Verify email",
  description: "Verify your GLITCH email — frontend preview.",
};

export default function VerifyEmailPage() {
  return (
    <AuthShell
      brandTitle="Almost there."
      brandSupport="One code. Then you shape how you show up in GLITCH."
    >
      <VerifyEmailForm />
    </AuthShell>
  );
}
