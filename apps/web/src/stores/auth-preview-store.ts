import { create } from "zustand";

/**
 * In-memory preview only — never persist passwords or OTP.
 * Email is carried across Register → Verify → Onboarding UI previews.
 */
type AuthPreviewState = {
  previewEmail: string | null;
  setPreviewEmail: (email: string) => void;
  clearPreviewEmail: () => void;
};

export const useAuthPreviewStore = create<AuthPreviewState>((set) => ({
  previewEmail: null,
  setPreviewEmail: (email) => set({ previewEmail: email.trim() }),
  clearPreviewEmail: () => set({ previewEmail: null }),
}));

export function maskEmail(email: string): string {
  const [local, domain] = email.split("@");
  if (!domain || !local) return email;
  if (local.length <= 2) return `${local[0] ?? ""}*@${domain}`;
  return `${local.slice(0, 2)}${"*".repeat(Math.min(local.length - 2, 4))}@${domain}`;
}
