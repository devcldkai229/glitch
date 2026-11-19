import Link from "next/link";
import type { ReactNode } from "react";

import { getT } from "@/i18n/server";
import { cn } from "@/lib/utils";

export type AuthBrand = "default" | "login" | "register" | "verify" | "forgot";

/** Server component: brand copy comes from the request's language. */
export async function AuthShell({
  children,
  brand = "default",
  className,
}: {
  children: ReactNode;
  brand?: AuthBrand;
  className?: string;
}) {
  const t = await getT();
  const brandTitle = t(`auth.brand.${brand}Title`);
  const brandSupport = t(`auth.brand.${brand}Support`);
  return (
    <div
      className={cn(
        "relative min-h-svh overflow-hidden bg-glitch-bg text-glitch-text",
        className,
      )}
    >
      {/* Atmosphere — restrained geometry, not a second landing hero */}
      <div
        className="pointer-events-none absolute inset-0 opacity-40"
        aria-hidden
      >
        <div className="absolute -top-32 -left-24 h-96 w-96 rounded-full bg-glitch-accent/10 blur-3xl" />
        <div className="absolute right-0 bottom-0 h-[28rem] w-[28rem] translate-x-1/3 translate-y-1/3 rounded-full bg-glitch-accent/5 blur-3xl" />
        <div
          className="absolute inset-0 opacity-[0.07]"
          style={{
            backgroundImage:
              "linear-gradient(to right, var(--glitch-border) 1px, transparent 1px), linear-gradient(to bottom, var(--glitch-border) 1px, transparent 1px)",
            backgroundSize: "48px 48px",
            maskImage:
              "radial-gradient(ellipse 70% 60% at 20% 40%, black, transparent)",
          }}
        />
      </div>

      <div className="relative z-10 mx-auto grid min-h-svh w-full max-w-6xl lg:grid-cols-2">
        {/* Brand panel */}
        <aside className="hidden flex-col justify-between border-r border-glitch-border/50 p-10 lg:flex lg:p-14">
          <Link
            href="/"
            className="font-display text-2xl font-semibold tracking-tight text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
          >
            GLITCH
          </Link>
          <div className="max-w-sm space-y-4 pb-8">
            <p className="font-display text-3xl font-semibold leading-tight tracking-tight text-glitch-text">
              {brandTitle}
            </p>
            <p className="text-base leading-relaxed text-glitch-muted">
              {brandSupport}
            </p>
          </div>
          <p className="text-xs text-glitch-muted/70">
            {t("auth.secured")}
          </p>
        </aside>

        {/* Form column */}
        <main className="flex flex-col px-5 py-10 sm:px-10 sm:py-14 lg:px-14">
          <div className="mb-10 flex items-center justify-between lg:hidden">
            <Link
              href="/"
              className="font-display text-xl font-semibold text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              GLITCH
            </Link>
          </div>
          <div className="mx-auto flex w-full max-w-md flex-1 flex-col justify-center">
            {children}
          </div>
        </main>
      </div>
    </div>
  );
}
