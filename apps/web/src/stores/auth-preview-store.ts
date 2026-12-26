import { create } from "zustand";

/**
 * In-memory only — never persist passwords, OTP or the verification ticket.
 * Carries the email (and the ticket that binds the emailed code to this
 * registration) from Register to Verify, and the onboarding summary.
 */
type AuthPreviewState = {
  previewEmail: string | null;
  verificationTicket: string | null;
  setPreviewEmail: (email: string, ticket?: string | null) => void;
  clearPreviewEmail: () => void;
};

export const useAuthPreviewStore = create<AuthPreviewState>((set) => ({
  previewEmail: null,
  verificationTicket: null,
  setPreviewEmail: (email, ticket = null) =>
    set({ previewEmail: email.trim(), verificationTicket: ticket }),
  clearPreviewEmail: () => set({ previewEmail: null, verificationTicket: null }),
}));

export function maskEmail(email: string): string {
  const [local, domain] = email.split("@");
  if (!domain || !local) return email;
  if (local.length <= 2) return `${local[0] ?? ""}*@${domain}`;
  return `${local.slice(0, 2)}${"*".repeat(Math.min(local.length - 2, 4))}@${domain}`;
}
