import type { Metadata } from "next";
import type { ReactNode } from "react";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.profile.title"), description: t("meta.profile.description") };
}

/**
 * Profile segment layout — pages supply AppShell via ProfileShell.
 * Profile state lives in the client zustand store (no provider needed).
 */
export default function ProfileLayout({ children }: { children: ReactNode }) {
  return children;
}
