import { cacheLife } from "next/cache";
import type { ReactNode } from "react";

import { LivingUniverse } from "@/components/auth/living-universe";
import { seasonalTheme } from "@/lib/auth/universe-themes";
import { cn } from "@/lib/utils";

/** The season's theme, prerendered and refreshed daily (no per-request clock). */
async function seasonTheme() {
  "use cache";
  cacheLife("days");
  return seasonalTheme(new Date(), process.env.AUTH_UNIVERSE_THEME);
}

/**
 * Sign-in, sign-up, verification and password reset: the Living Universe
 * on the left (a short band on small screens), the form on the right. The
 * scene follows the season; `AUTH_UNIVERSE_THEME` pins one for a cosmetic
 * collection launch. The universe carries the brand, the form carries the
 * task, so the two sides never repeat each other.
 */
export async function AuthShell({ children, className }: { children: ReactNode; className?: string }) {
  const initial = await seasonTheme();
  return (
    <div className={cn("min-h-svh bg-glitch-bg text-glitch-text lg:grid lg:grid-cols-[minmax(0,1.12fr)_minmax(0,1fr)]", className)}>
      <LivingUniverse initial={initial} className="h-56 sm:h-64 lg:sticky lg:top-0 lg:h-svh" />
      <main className="flex flex-col px-5 py-10 sm:px-10 sm:py-14 lg:px-14">
        <div className="mx-auto flex w-full max-w-md flex-1 flex-col justify-center">{children}</div>
      </main>
    </div>
  );
}
