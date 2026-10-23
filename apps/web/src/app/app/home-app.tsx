"use client";

import { useSearchParams } from "next/navigation";

import { AppShell } from "@/components/app-shell/app-shell";
import { HomePage } from "@/components/home/home-page";
import { getHomeDataset } from "@/data/home/home-fixtures";

/**
 * Client Home entry so `?view=new` can switch fixtures without blocking
 * static prerender of the /app segment.
 */
export function HomeApp() {
  const searchParams = useSearchParams();
  const view = searchParams.get("view") === "new" ? "new" : "returning";
  const dataset = getHomeDataset(view);

  return (
    <AppShell dataset={dataset} title="Home">
      <HomePage dataset={dataset} />
    </AppShell>
  );
}
