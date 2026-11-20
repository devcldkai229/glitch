import type { ReactNode } from "react";

export const metadata = {
  title: "Profile",
  description: "Your GLITCH identity and account settings.",
};

/**
 * Profile segment layout — pages supply AppShell via ProfileShell.
 * Profile state lives in the client zustand store (no provider needed).
 */
export default function ProfileLayout({ children }: { children: ReactNode }) {
  return children;
}
